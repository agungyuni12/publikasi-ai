package service

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Storage manages files on local disk. All persisted paths are relative to Root
// and are exposed to clients under the /files/ URL prefix.
type Storage struct {
	Root string
}

func NewStorage(root string) (*Storage, error) {
	for _, sub := range []string{"templates", "ai", "exports", "previews"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create storage dir %s: %w", sub, err)
		}
	}
	return &Storage{Root: root}, nil
}

// SaveMultipart stores an uploaded multipart file under subdir and returns the
// relative path, file size, and normalised extension (e.g. ".docx").
func (s *Storage) SaveMultipart(subdir string, fh *multipart.FileHeader, maxBytes int64) (string, int64, string, error) {
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	src, err := fh.Open()
	if err != nil {
		return "", 0, ext, err
	}
	defer src.Close()
	return s.SaveReader(subdir, ext, src, maxBytes)
}

// SaveBytes stores an in-memory payload.
func (s *Storage) SaveBytes(subdir, ext string, data []byte) (string, error) {
	r := bytes.NewReader(data)
	rel, _, _, err := s.SaveReader(subdir, ext, r, int64(len(data))+1)
	return rel, err
}

// SaveReader copies at most maxBytes from r into subdir using a random file
// name. It errors when the payload exceeds maxBytes.
func (s *Storage) SaveReader(subdir, ext string, r io.Reader, maxBytes int64) (string, int64, string, error) {
	ext = strings.ToLower(ext)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	name := randomName() + ext
	rel := filepath.Join(subdir, name)
	abs := filepath.Join(s.Root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", 0, ext, err
	}

	f, err := os.Create(abs)
	if err != nil {
		return "", 0, ext, err
	}

	limited := io.LimitReader(r, maxBytes+1)
	n, copyErr := io.Copy(f, limited)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(abs)
		return "", 0, ext, copyErr
	}
	if closeErr != nil {
		os.Remove(abs)
		return "", 0, ext, closeErr
	}
	if n > maxBytes {
		os.Remove(abs)
		return "", 0, ext, ErrTooLarge
	}
	return filepath.ToSlash(rel), n, ext, nil
}

// Abs resolves a stored relative path to an absolute path, guarding against
// directory traversal.
func (s *Storage) Abs(rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", errors.New("invalid storage path")
	}
	abs := filepath.Join(s.Root, clean)
	rootAbs, err := filepath.Abs(s.Root)
	if err != nil {
		return "", err
	}
	absFull, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absFull, rootAbs+string(os.PathSeparator)) && absFull != rootAbs {
		return "", errors.New("invalid storage path")
	}
	return absFull, nil
}

func (s *Storage) Delete(rel string) error {
	abs, err := s.Abs(rel)
	if err != nil {
		return err
	}
	err = os.Remove(abs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Read returns the stored file contents.
func (s *Storage) Read(rel string) ([]byte, error) {
	abs, err := s.Abs(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(abs)
}

// NormalizeImage prepares a replacement file for an Image or PDF page item.
func (s *Storage) NormalizeImage(rel, kind string, width, height, scale, offsetX, offsetY float64) (string, error) {
	abs, err := s.Abs(rel)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(abs))
	kind = strings.ToUpper(strings.TrimSpace(kind))

	if kind == "PDF" {
		switch ext {
		case ".pdf":
			return rel, nil
		case ".svg":
			return s.svgToPDF(abs, width, height, scale, offsetX, offsetY)
		default:
			return s.rasterToPDF(abs, width, height, scale, offsetX, offsetY)
		}
	}

	switch ext {
	case ".svg":
		return s.svgToPNG(abs)
	case ".pdf":
		return s.pdfToPNG(abs)
	default:
		return rel, nil
	}
}

func (s *Storage) svgToPNG(abs string) (string, error) {
	converter := resolveBinary("RSVG_BIN", "rsvg-convert", "")
	if converter == "" {
		return "", fmt.Errorf("konverter SVG tidak tersedia")
	}
	tmp, err := os.CreateTemp("", "publikasi-image-*.png")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)
	output, err := exec.Command(converter, "-w", "1600", "-o", tmpPath, abs).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("konversi SVG: %v %s", err, strings.TrimSpace(string(output)))
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	return s.SaveBytes("images", ".png", data)
}

func (s *Storage) svgToPDF(abs string, width, height, scale, offsetX, offsetY float64) (string, error) {
	converter := resolveBinary("RSVG_BIN", "rsvg-convert", "")
	if converter == "" {
		return "", fmt.Errorf("konverter SVG tidak tersedia")
	}
	tmp, err := os.CreateTemp("", "publikasi-image-*.pdf")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)
	args := []string{"-f", "pdf"}
	if width > 0 && height > 0 {
		sw, sh := svgDimensions(abs)
		if sw <= 0 || sh <= 0 {
			sw, sh = width, height
		}
		aspect := sw / sh
		fitW, fitH := width, width/aspect
		if fitH > height {
			fitH = height
			fitW = height * aspect
		}
		if scale <= 0 {
			scale = 1
		}
		fitW *= scale
		fitH *= scale
		x := (width-fitW)/2 + offsetX
		y := (height-fitH)/2 + offsetY
		args = append(args,
			"-w", fmt.Sprintf("%.2fpt", fitW),
			"-h", fmt.Sprintf("%.2fpt", fitH),
			"--page-width", fmt.Sprintf("%.2fpt", width),
			"--page-height", fmt.Sprintf("%.2fpt", height),
			"--left", fmt.Sprintf("%.2fpt", x),
			"--top", fmt.Sprintf("%.2fpt", y),
			"-b", "white",
		)
	}
	args = append(args, "-o", tmpPath, abs)
	output, err := exec.Command(converter, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("konversi SVG ke PDF: %v %s", err, strings.TrimSpace(string(output)))
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	return s.SaveBytes("images", ".pdf", data)
}

func (s *Storage) pdfToPNG(abs string) (string, error) {
	converter := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	if converter == "" {
		return "", fmt.Errorf("pdftoppm tidak tersedia")
	}
	tmp, err := os.CreateTemp("", "publikasi-image-*")
	if err != nil {
		return "", err
	}
	tmpPrefix := tmp.Name()
	tmp.Close()
	_ = os.Remove(tmpPrefix)
	defer os.Remove(tmpPrefix + ".png")
	output, err := exec.Command(converter, "-png", "-f", "1", "-l", "1", "-singlefile", "-r", "150", abs, tmpPrefix).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("konversi PDF ke gambar: %v %s", err, strings.TrimSpace(string(output)))
	}
	data, err := os.ReadFile(tmpPrefix + ".png")
	if err != nil {
		return "", err
	}
	return s.SaveBytes("images", ".png", data)
}

var svgWidthRe = regexp.MustCompile(`width="([0-9.]+)`)
var svgHeightRe = regexp.MustCompile(`height="([0-9.]+)`)
var svgViewBoxRe = regexp.MustCompile(`viewBox="[^"]*?([0-9.]+)[ ,]+([0-9.]+)"`)

func svgDimensions(abs string) (float64, float64) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return 0, 0
	}
	text := string(data)
	width, _ := strconv.ParseFloat(firstMatch(svgWidthRe, text), 64)
	height, _ := strconv.ParseFloat(firstMatch(svgHeightRe, text), 64)
	if width > 0 && height > 0 {
		return width, height
	}
	match := svgViewBoxRe.FindStringSubmatch(text)
	if len(match) == 3 {
		w, _ := strconv.ParseFloat(match[1], 64)
		h, _ := strconv.ParseFloat(match[2], 64)
		return w, h
	}
	return 0, 0
}

func firstMatch(re *regexp.Regexp, text string) string {
	match := re.FindStringSubmatch(text)
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

func (s *Storage) rasterToPDF(abs string, width, height, scale, offsetX, offsetY float64) (string, error) {
	file, err := os.Open(abs)
	if err != nil {
		return "", err
	}
	defer file.Close()
	config, format, err := image.DecodeConfig(file)
	if err != nil {
		return "", fmt.Errorf("baca gambar: %w", err)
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
		return "", fmt.Errorf("format %s belum didukung untuk slot PDF", format)
	}
	frameW, frameH := width, height
	if frameW <= 0 || frameH <= 0 {
		frameW = 595.0
		frameH = frameW * float64(config.Height) / float64(config.Width)
		if frameH <= 0 {
			frameH = frameW
		}
	}
	imageAspect := float64(config.Width) / float64(config.Height)
	fitW, fitH := frameW, frameW/imageAspect
	if fitH > frameH {
		fitH = frameH
		fitW = frameH * imageAspect
	}
	if scale <= 0 {
		scale = 1
	}
	fitW *= scale
	fitH *= scale
	x := (frameW-fitW)/2 + offsetX
	y := (frameH-fitH)/2 + offsetY
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: frameW, Ht: frameH}})
	pdf.SetMargins(0, 0, 0)
	pdf.AddPage()
	pdf.ImageOptions(abs, x, y, fitW, fitH, false, fpdf.ImageOptions{ImageType: imageType}, 0, "")
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return "", err
	}
	return s.SaveBytes("images", ".pdf", buf.Bytes())
}

// URL builds the public download URL for a stored path.
func (s *Storage) URL(baseURL, rel string) string {
	return strings.TrimRight(baseURL, "/") + "/files/" + strings.TrimPrefix(filepath.ToSlash(rel), "/")
}

func randomName() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand should not fail; fall back to a timestamp-safe panic-free value.
		return fmt.Sprintf("file-%d", os.Getpid())
	}
	return hex.EncodeToString(b)
}

var ErrTooLarge = errors.New("file exceeds maximum allowed size")
