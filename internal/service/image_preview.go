package service

import (
	"context"
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// cacheSlotPreview renders a small preview for an original template image and
// stores it under previews/slots/<template>/<slot> so the studio can show a
// thumbnail without re-rendering the template on every request.
func (r *PreviewRenderer) cacheSlotPreview(tplID, slotKey, sourcePath string) string {
	if strings.TrimSpace(tplID) == "" || strings.TrimSpace(slotKey) == "" || sourcePath == "" {
		return ""
	}
	directory := filepath.Join(r.Storage.Root, "previews", "slots", tplID)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return ""
	}
	safe := safeSlotKey(slotKey)
	if matches, _ := filepath.Glob(filepath.Join(directory, safe+".*")); len(matches) > 0 {
		return r.slotPreviewURL(matches[0])
	}
	data, extension, err := previewImageFile(sourcePath)
	if err != nil {
		return ""
	}
	target := filepath.Join(directory, safe+"."+extension)
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return ""
	}
	return r.slotPreviewURL(target)
}

func (r *PreviewRenderer) cacheSlotPreviewBytes(tplID, slotKey string, data []byte, extension string) string {
	if strings.TrimSpace(tplID) == "" || strings.TrimSpace(slotKey) == "" || len(data) == 0 {
		return ""
	}
	directory := filepath.Join(r.Storage.Root, "previews", "slots", tplID)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return ""
	}
	safe := safeSlotKey(slotKey)
	if matches, _ := filepath.Glob(filepath.Join(directory, safe+".*")); len(matches) > 0 {
		return r.slotPreviewURL(matches[0])
	}
	converted, outExtension, err := previewImageBytes(data, extension)
	if err != nil {
		return ""
	}
	target := filepath.Join(directory, safe+"."+outExtension)
	if err := os.WriteFile(target, converted, 0o644); err != nil {
		return ""
	}
	return r.slotPreviewURL(target)
}

func (r *PreviewRenderer) slotPreviewURL(path string) string {
	rel, err := filepath.Rel(r.Storage.Root, path)
	if err != nil {
		return ""
	}
	return r.Storage.URL(r.BaseURL, filepath.ToSlash(rel))
}

func safeSlotKey(key string) string {
	var builder strings.Builder
	for _, char := range key {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '.', char == '_', char == '-':
			builder.WriteRune(char)
		default:
			builder.WriteRune('_')
		}
	}
	safe := strings.Trim(builder.String(), "_")
	if safe == "" {
		safe = "slot"
	}
	if len(safe) > 70 {
		safe = safe[:70]
	}
	sum := sha1.Sum([]byte(key))
	return fmt.Sprintf("%s-%x", safe, sum[:4])
}

func previewImageFile(path string) ([]byte, string, error) {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch extension {
	case "pdf", "tif", "tiff", "emf", "wmf":
		if extension == "pdf" {
			data, err := convertPDFPreview(path)
			if err == nil {
				return data, "png", nil
			}
		}
		if converted, err := convertOfficePreview(path); err == nil {
			return converted, "png", nil
		}
		return nil, "", fmt.Errorf("pratinjau %s tidak dapat dikonversi", extension)
	default:
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		return previewImageBytes(data, extension)
	}
}

func previewImageBytes(data []byte, extension string) ([]byte, string, error) {
	extension = strings.ToLower(strings.TrimPrefix(extension, "."))
	switch extension {
	case "png", "jpg", "jpeg", "gif", "svg", "webp":
		return data, extension, nil
	case "pdf":
		tempDir, err := os.MkdirTemp("", "publikasi-slot-pdf-*")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(tempDir)
		input := filepath.Join(tempDir, "source.pdf")
		if err := os.WriteFile(input, data, 0o600); err != nil {
			return nil, "", err
		}
		converted, err := convertPDFPreview(input)
		if err != nil {
			return nil, "", err
		}
		return converted, "png", nil
	case "tif", "tiff", "emf", "wmf":
		tempDir, err := os.MkdirTemp("", "publikasi-slot-office-*")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(tempDir)
		input := filepath.Join(tempDir, "source."+extension)
		if err := os.WriteFile(input, data, 0o600); err != nil {
			return nil, "", err
		}
		converted, err := convertOfficePreview(input)
		if err != nil {
			return nil, "", err
		}
		return converted, "png", nil
	}
	return nil, "", fmt.Errorf("format gambar %s tidak didukung untuk pratinjau", extension)
}

func convertPDFPreview(path string) ([]byte, error) {
	tempDir, err := os.MkdirTemp("", "publikasi-slot-pdftoppm-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	if pdftoppm == "" {
		return nil, fmt.Errorf("pdftoppm tidak tersedia")
	}
	prefix := filepath.Join(tempDir, "preview")
	if _, err := runCapture(context.Background(), pdftoppm, "-png", "-r", "110", "-f", "1", "-l", "1", "-singlefile", path, prefix); err != nil {
		return nil, err
	}
	return os.ReadFile(prefix + ".png")
}

func convertOfficePreview(path string) ([]byte, error) {
	soffice := resolveBinary("SOFFICE_BIN", "soffice", "")
	if soffice == "" {
		return nil, fmt.Errorf("LibreOffice tidak tersedia")
	}
	tempDir, err := os.MkdirTemp("", "publikasi-slot-office-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	profile := filepath.ToSlash(filepath.Join(tempDir, "profile"))
	if _, err := runCapture(context.Background(), soffice,
		"--headless", "--norestore", "--convert-to", "png",
		"--outdir", tempDir,
		"-env:UserInstallation=file://"+profile,
		path,
	); err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return os.ReadFile(filepath.Join(tempDir, base+".png"))
}
