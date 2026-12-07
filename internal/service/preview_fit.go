package service

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-pdf/fpdf"
)

// fitPDFLinks scales linked PDFs into their frame boxes. CoreIdml places PDF
// pages at their native size, which crops wide charts inside portrait frames;
// this rewrites each link to a frame-sized PDF with the page fitted inside.
func (r *PreviewRenderer) fitPDFLinks(data []byte, cacheDir string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return data, err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return data, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range zr.File {
		rc, err := entry.Open()
		if err != nil {
			return data, err
		}
		content, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return data, err
		}

		if strings.HasSuffix(strings.ToLower(entry.Name), ".xml") &&
			(strings.HasPrefix(entry.Name, "Spreads/") || strings.HasPrefix(entry.Name, "MasterSpreads/")) {
			text := string(content)
			text = pageItemBlockRe.ReplaceAllStringFunc(text, func(block string) string {
				sub := pageItemBlockRe.FindStringSubmatch(block)
				if len(sub) < 5 || sub[1] != "PDF" {
					return block
				}
				width, height := graphicBounds(sub[3])
				if width <= 0 || height <= 0 {
					return block
				}
				link := linkURIRe.FindStringSubmatch(sub[3])
				if len(link) < 2 {
					return block
				}
				parsed, err := url.Parse(link[1])
				if err != nil || parsed.Scheme != "file" {
					return block
				}
				source := parsed.Path
				if source == "" && parsed.Opaque != "" {
					source = strings.TrimPrefix(parsed.Opaque, "file:")
				}
				if source == "" {
					return block
				}
				if info, err := os.Stat(source); err != nil || info.IsDir() {
					return block
				}
				imagesRoot, _ := filepath.Abs(filepath.Join(r.Storage.Root, "images"))
				sourceAbs, _ := filepath.Abs(source)
				if strings.HasPrefix(sourceAbs, imagesRoot+string(os.PathSeparator)) {
					return block
				}
				fitted, err := fitPDFToFrame(source, width, height, cacheDir)
				if err != nil {
					return block
				}
				local := (&url.URL{Scheme: "file", Path: fitted}).String()
				body := linkURIRe.ReplaceAllString(sub[3], `LinkResourceURI="`+local+`"`)
				return "<" + sub[1] + sub[2] + ">" + body + "</" + sub[4] + ">"
			})
			content = []byte(text)
		}

		writer, err := zw.Create(entry.Name)
		if err != nil {
			return data, err
		}
		if _, err := writer.Write(content); err != nil {
			return data, err
		}
	}
	if err := zw.Close(); err != nil {
		return data, err
	}
	return buf.Bytes(), nil
}

func fitPDFToFrame(source string, width, height float64, cacheDir string) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s|%d|%d|%.2f|%.2f", source, info.ModTime().UnixNano(), info.Size(), width, height)
	sum := sha256.Sum256([]byte(key))
	hash := hex.EncodeToString(sum[:])
	target := filepath.Join(cacheDir, "fit-"+hash+".pdf")
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}

	imagePath := source
	temporary := make([]string, 0, 2)
	defer func() {
		for _, file := range temporary {
			_ = os.Remove(file)
		}
	}()

	switch strings.ToLower(filepath.Ext(source)) {
	case ".pdf":
		pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
		if pdftoppm == "" {
			return "", fmt.Errorf("pdftoppm tidak tersedia")
		}
		prefix := filepath.Join(cacheDir, "fit-"+hash+"-page")
		output, err := exec.Command(pdftoppm, "-png", "-f", "1", "-l", "1", "-singlefile", "-r", "120", source, prefix).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("render PDF: %v %s", err, strings.TrimSpace(string(output)))
		}
		imagePath = prefix + ".png"
		temporary = append(temporary, imagePath)
	case ".svg":
		converter := resolveBinary("RSVG_BIN", "rsvg-convert", "")
		if converter == "" {
			return "", fmt.Errorf("rsvg-convert tidak tersedia")
		}
		prefix := filepath.Join(cacheDir, "fit-"+hash+"-svg")
		output, err := exec.Command(converter, "-w", "1600", "-o", prefix+".png", source).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("render SVG: %v %s", err, strings.TrimSpace(string(output)))
		}
		imagePath = prefix + ".png"
		temporary = append(temporary, imagePath)
	}

	file, err := os.Open(imagePath)
	if err != nil {
		return "", err
	}
	config, format, err := image.DecodeConfig(file)
	file.Close()
	if err != nil {
		return "", fmt.Errorf("baca gambar PDF: %w", err)
	}
	imageType := ""
	switch strings.ToLower(format) {
	case "jpeg":
		imageType = "JPG"
	case "png":
		imageType = "PNG"
	case "gif":
		imageType = "GIF"
	default:
		return "", fmt.Errorf("format %s tidak dapat dimasukkan ke PDF", format)
	}

	aspect := float64(config.Width) / float64(config.Height)
	fitWidth, fitHeight := width, width/aspect
	if fitHeight > height {
		fitHeight = height
		fitWidth = height * aspect
	}
	x := (width - fitWidth) / 2
	y := (height - fitHeight) / 2

	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: width, Ht: height}})
	pdf.SetMargins(0, 0, 0)
	pdf.AddPage()
	pdf.ImageOptions(imagePath, x, y, fitWidth, fitHeight, false, fpdf.ImageOptions{ImageType: imageType}, 0, "")

	tmpTarget := target + ".tmp"
	if err := pdf.OutputFileAndClose(tmpTarget); err != nil {
		return "", err
	}
	if err := os.Rename(tmpTarget, target); err != nil {
		return "", err
	}
	return target, nil
}
