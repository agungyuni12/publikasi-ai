package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// ImageService generates cover/divider artwork. When AI_IMAGE_API_URL is
// configured it proxies to that provider; otherwise it renders a deterministic
// local SVG placeholder so the pipeline keeps working without external keys.
type ImageService struct {
	APIURL  string
	APIKey  string
	Model   string
	Storage *Storage
	Client  *http.Client
}

func NewImageService(apiURL, apiKey, model string, storage *Storage) *ImageService {
	return &ImageService{
		APIURL:  apiURL,
		APIKey:  apiKey,
		Model:   model,
		Storage: storage,
		Client:  &http.Client{Timeout: 8 * time.Second},
	}
}

type ImageResult struct {
	RelPath string
	Format  string
	Source  string
}

func (s *ImageService) Generate(ctx context.Context, prompt, kind, aspectRatio string) (ImageResult, error) {
	if s.APIURL != "" {
		res, err := s.generateRemote(ctx, prompt, kind, aspectRatio)
		if err == nil {
			return res, nil
		}
		log.Printf("ai image: remote provider failed, using local renderer: %v", err)
	}
	return s.generateLocal(prompt, kind, aspectRatio)
}

func (s *ImageService) generateLocal(prompt, kind, aspectRatio string) (ImageResult, error) {
	width, height := aspectDimensions(aspectRatio)
	label := "SAMPUL PUBLIKASI"
	if kind == "divider" {
		label = "PEMBATAS BAB"
	}
	lines := wrapText(prompt, 38)
	var textLines strings.Builder
	y := float64(height)*0.58 + 44
	for _, line := range lines {
		if y > float64(height)-60 {
			break
		}
		fmt.Fprintf(&textLines, `<text x="%d" y="%.0f" font-family="Georgia, serif" font-size="22" fill="#fffaf3" opacity="0.92">%s</text>`,
			int(float64(width)*0.08), y, html.EscapeString(line))
		y += 30
	}

	w := float64(width)
	h := float64(height)
	sunX, sunY, sunR := w*0.76, h*0.20, w*0.11
	backPath := fmt.Sprintf(`M0 %.0f C %.0f %.0f, %.0f %.0f, %.0f %.0f L %.0f %.0f L 0 %.0f Z`,
		h*0.64, w*0.14, h*0.50, w*0.46, h*0.58, w*0.70, h*0.66, w, h, h)
	frontPath := fmt.Sprintf(`M0 %.0f C %.0f %.0f, %.0f %.0f, %.0f %.0f L %.0f %.0f L 0 %.0f Z`,
		h*0.74, w*0.30, h*0.62, w*0.62, h*0.70, w*0.82, h*0.80, w, h, h)

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img">
<defs>
 <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1">
  <stop offset="0%%" stop-color="#f4c79b"/>
  <stop offset="55%%" stop-color="#df9a6a"/>
  <stop offset="100%%" stop-color="#b9754d"/>
 </linearGradient>
 <linearGradient id="hillBack" x1="0" y1="0" x2="1" y2="1">
  <stop offset="0%%" stop-color="#9aa585"/>
  <stop offset="100%%" stop-color="#6f806c"/>
 </linearGradient>
 <linearGradient id="hillFront" x1="0" y1="0" x2="1" y2="1">
  <stop offset="0%%" stop-color="#806a55"/>
  <stop offset="100%%" stop-color="#5a4a3c"/>
 </linearGradient>
</defs>
<rect width="%d" height="%d" fill="url(#sky)"/>
<circle cx="%.0f" cy="%.0f" r="%.0f" fill="#fff3df" opacity="0.85"/>
<path d="%s" fill="url(#hillBack)"/>
<path d="%s" fill="url(#hillFront)"/>
<text x="%.0f" y="%.0f" font-family="Helvetica, Arial, sans-serif" font-size="14" letter-spacing="3" fill="#fffaf3" opacity="0.85">%s</text>
<text x="%.0f" y="%.0f" font-family="Georgia, serif" font-size="34" fill="#fffaf3">Ruang Publikasi</text>
%s
<text x="%.0f" y="%.0f" font-family="Helvetica, Arial, sans-serif" font-size="12" letter-spacing="2" fill="#fffaf3" opacity="0.75">DOMPU · NUSA TENGGARA BARAT</text>
</svg>`,
		width, height, width, height,
		width, height,
		sunX, sunY, sunR,
		backPath,
		frontPath,
		w*0.08, h*0.12, html.EscapeString(label),
		w*0.08, h*0.20,
		textLines.String(),
		w*0.08, h-32,
	)

	rel, err := s.Storage.SaveBytes("ai", ".svg", []byte(svg))
	if err != nil {
		return ImageResult{}, err
	}
	return ImageResult{RelPath: rel, Format: "svg", Source: "local"}, nil
}

func (s *ImageService) generateRemote(ctx context.Context, prompt, kind, aspectRatio string) (ImageResult, error) {
	payload := map[string]interface{}{
		"prompt":       prompt,
		"type":         kind,
		"aspect_ratio": aspectRatio,
	}
	if s.Model != "" {
		payload["model"] = s.Model
	}
	body, _ := json.Marshal(payload)

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.APIURL, bytes.NewReader(body))
	if err != nil {
		return ImageResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.APIKey)
	}

	resp, err := s.Client.Do(req)
	if err != nil {
		return ImageResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return ImageResult{}, fmt.Errorf("provider status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var decoded map[string]interface{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 20<<20)).Decode(&decoded); err != nil {
		return ImageResult{}, fmt.Errorf("decode provider response: %w", err)
	}

	imageURL, base64Data := extractImage(decoded)
	if base64Data != "" {
		data, err := base64.StdEncoding.DecodeString(stripDataURI(base64Data))
		if err != nil {
			return ImageResult{}, fmt.Errorf("decode base64 image: %w", err)
		}
		rel, err := s.Storage.SaveBytes("ai", ".png", data)
		if err != nil {
			return ImageResult{}, err
		}
		return ImageResult{RelPath: rel, Format: "png", Source: "remote"}, nil
	}
	if imageURL != "" {
		return s.download(imageURL)
	}
	return ImageResult{}, fmt.Errorf("provider response did not contain image data")
}

func (s *ImageService) download(imageURL string) (ImageResult, error) {
	req, err := http.NewRequest(http.MethodGet, imageURL, nil)
	if err != nil {
		return ImageResult{}, err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return ImageResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ImageResult{}, fmt.Errorf("download image status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		return ImageResult{}, err
	}
	ext := ".png"
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") {
		ext = ".jpg"
	} else if strings.Contains(ct, "webp") {
		ext = ".webp"
	} else if strings.Contains(ct, "svg") {
		ext = ".svg"
	} else if u, err := url.Parse(imageURL); err == nil {
		if e := path.Ext(u.Path); e != "" {
			ext = e
		}
	}
	rel, err := s.Storage.SaveBytes("ai", ext, data)
	if err != nil {
		return ImageResult{}, err
	}
	return ImageResult{RelPath: rel, Format: strings.TrimPrefix(ext, "."), Source: "remote"}, nil
}

func extractImage(m map[string]interface{}) (imageURL, base64Data string) {
	for _, key := range []string{"image_url", "url", "image"} {
		if v, ok := m[key].(string); ok && v != "" {
			if strings.HasPrefix(v, "data:") {
				return "", v
			}
			if looksLikeBase64(v) {
				return "", v
			}
			return v, ""
		}
	}
	for _, key := range []string{"b64_json", "data"} {
		if v, ok := m[key].(string); ok && v != "" {
			return "", v
		}
	}
	if arr, ok := m["data"].([]interface{}); ok {
		for _, item := range arr {
			if obj, ok := item.(map[string]interface{}); ok {
				if u, b := extractImage(obj); u != "" || b != "" {
					return u, b
				}
			}
		}
	}
	return "", ""
}

func looksLikeBase64(s string) bool {
	if len(s) < 256 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '+' && r != '/' && r != '=' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}

func stripDataURI(s string) string {
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i >= 0 {
		return s[i+1:]
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", ""), "\r", "")
}

func aspectDimensions(ratio string) (int, int) {
	switch strings.TrimSpace(ratio) {
	case "16:9":
		return 1280, 720
	case "1:1":
		return 900, 900
	case "4:5":
		return 800, 1000
	case "3:4":
		return 900, 1200
	default:
		return 1000, 1000
	}
}

func wrapText(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	lines := []string{}
	var current string
	for _, w := range words {
		if current == "" {
			current = w
			continue
		}
		if len([]rune(current))+1+len([]rune(w)) <= width {
			current += " " + w
		} else {
			lines = append(lines, current)
			current = w
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
