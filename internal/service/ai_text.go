package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"publikasi-ai/internal/models"
)

// TextService produces narrative summaries. It calls an external language
// model when AI_TEXT_API_URL is configured; otherwise it derives an
// Indonesian summary directly from the table's numeric patterns.
type TextService struct {
	APIURL string
	APIKey string
	Model  string
	Client *http.Client
}

func NewTextService(apiURL, apiKey, model string) *TextService {
	return &TextService{
		APIURL: apiURL,
		APIKey: apiKey,
		Model:  model,
		Client: &http.Client{Timeout: 20 * time.Second},
	}
}

func (s *TextService) Summarize(ctx context.Context, title, instructions string, content models.TableContent) (string, error) {
	if s.APIURL != "" {
		text, err := s.summarizeRemote(ctx, title, instructions, content)
		if err == nil && strings.TrimSpace(text) != "" {
			return text, nil
		}
		if err != nil {
			log.Printf("ai text: remote provider failed, using local analysis: %v", err)
		}
	}
	return buildLocalSummary(title, instructions, content), nil
}

func (s *TextService) summarizeRemote(ctx context.Context, title, instructions string, content models.TableContent) (string, error) {
	prompt := buildSummaryPrompt(title, instructions, content)
	payload := map[string]interface{}{
		"prompt":       prompt,
		"instructions": instructions,
		"table_title":  title,
		"headers":      content.Headers,
		"rows":         content.Rows,
	}
	if s.Model != "" {
		payload["model"] = s.Model
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.APIURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.APIKey)
	}

	resp, err := s.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("provider status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var decoded map[string]interface{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&decoded); err != nil {
		return "", err
	}
	for _, key := range []string{"summary_text", "summary", "text", "content", "output"} {
		if v, ok := decoded[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), nil
		}
	}
	if choices, ok := decoded["choices"].([]interface{}); ok {
		for _, c := range choices {
			if obj, ok := c.(map[string]interface{}); ok {
				if msg, ok := obj["message"].(map[string]interface{}); ok {
					if v, ok := msg["content"].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v), nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("provider response did not contain summary text")
}

func buildSummaryPrompt(title, instructions string, content models.TableContent) string {
	var b strings.Builder
	b.WriteString("Anda adalah analis data yang menulis ringkasan publikasi formal dalam Bahasa Indonesia.\n")
	fmt.Fprintf(&b, "Judul tabel: %s\n", title)
	if instructions != "" {
		fmt.Fprintf(&b, "Arahan gaya: %s\n", instructions)
	}
	b.WriteString("Data tabel:\n")
	b.WriteString(strings.Join(content.Headers, " | "))
	b.WriteString("\n")
	for _, row := range content.Rows {
		b.WriteString(strings.Join(row, " | "))
		b.WriteString("\n")
	}
	b.WriteString("Tulis 2 paragraf ringkas yang menyoroti kecenderungan, perbandingan antarbaris, serta implikasinya. Jangan mengarang angka di luar data.")
	return b.String()
}

func buildLocalSummary(title, instructions string, content models.TableContent) string {
	if len(content.Headers) == 0 || len(content.Rows) == 0 {
		return "Tabel ini belum memiliki data yang cukup untuk dianalisis. Tambahkan baris dan kolom terlebih dahulu, lalu buat ulasan kembali."
	}

	labelCol := 0
	type colStat struct {
		Name     string
		Values   []float64
		TopLabel string
		TopValue float64
		LowLabel string
		LowValue float64
		Mean     float64
	}
	stats := make([]colStat, 0)
	for col := 0; col < len(content.Headers); col++ {
		if col == labelCol {
			continue
		}
		values, ok := NumericColumn(content, col)
		if !ok || len(values) == 0 {
			continue
		}
		stat := colStat{Name: content.Headers[col], Values: values}
		for i, row := range content.Rows {
			if col >= len(row) {
				continue
			}
			v, ok := ParseNumber(row[col])
			if !ok {
				continue
			}
			label := fmt.Sprintf("baris %d", i+1)
			if labelCol < len(row) && strings.TrimSpace(row[labelCol]) != "" {
				label = strings.TrimSpace(row[labelCol])
			}
			if stat.TopLabel == "" || v > stat.TopValue {
				stat.TopValue = v
				stat.TopLabel = label
			}
			if stat.LowLabel == "" || v < stat.LowValue {
				stat.LowValue = v
				stat.LowLabel = label
			}
		}
		var sum float64
		for _, v := range values {
			sum += v
		}
		stat.Mean = sum / float64(len(values))
		stats = append(stats, stat)
		if len(stats) >= 3 {
			break
		}
	}

	if len(stats) == 0 {
		return fmt.Sprintf("Tabel “%s” memuat %d baris dan %d kolom, namun belum terdapat kolom angka yang dapat dianalisis. Data ini tetap dapat ditampilkan sebagai tabel pendukung publikasi. %s",
			title, len(content.Rows), len(content.Headers), strings.TrimSpace(instructions))
	}

	var p1 strings.Builder
	fmt.Fprintf(&p1, "Berdasarkan data “%s” yang memuat %d baris, ", title, len(content.Rows))
	for i, stat := range stats {
		if i > 0 {
			p1.WriteString("; ")
		}
		fmt.Fprintf(&p1, "kolom %s memiliki nilai tertinggi pada %s sebesar %s dan nilai terendah pada %s sebesar %s (rata-rata %s)",
			stat.Name, stat.TopLabel, FormatNumberID(stat.TopValue), stat.LowLabel, FormatNumberID(stat.LowValue), FormatNumberID(stat.Mean))
	}
	p1.WriteString(". ")

	var p2 strings.Builder
	top := stats[0]
	if len(top.Values) > 1 {
		spread := top.TopValue - top.LowValue
		fmt.Fprintf(&p2, "Rentang pada kolom %s mencapai %s, menunjukkan perbedaan yang perlu dibaca secara hati-hati antarbaris. ", top.Name, FormatNumberID(spread))
	}
	if top.TopValue != 0 {
		gap := (top.TopValue - top.Mean) / top.TopValue * 100
		fmt.Fprintf(&p2, "Nilai tertinggi berada sekitar %s%% di atas rata-rata, sehingga %s menjadi titik yang paling menonjol. ", FormatNumberID(gap), top.TopLabel)
	}
	p2.WriteString("Temuan ini dapat menjadi dasar untuk membandingkan kondisi antarwilayah sekaligus menentukan prioritas penyajian data pada publikasi. ")
	if strings.TrimSpace(instructions) != "" {
		p2.WriteString("Ulasan disusun dengan memperhatikan arahan penyuntingan yang diberikan.")
	}

	return strings.TrimSpace(p1.String()) + "\n\n" + strings.TrimSpace(p2.String())
}

// Rewrite produces an editable draft paragraph. It uses the configured LLM
// when available, then falls back to a data-based summary or a local rewrite.
func (s *TextService) Rewrite(ctx context.Context, text, instruction string, content *models.TableContent) (string, string, error) {
	if s.APIURL != "" {
		rewritten, err := s.rewriteRemote(ctx, text, instruction, content)
		if err == nil && strings.TrimSpace(rewritten) != "" {
			return strings.TrimSpace(rewritten), "remote", nil
		}
		if err != nil {
			log.Printf("ai text: rewrite provider failed, using local fallback: %v", err)
		}
	}
	if content != nil && len(content.Headers) > 0 && len(content.Rows) > 0 {
		return buildLocalSummary("Data pendukung bagian ini", instruction, *content), "local", nil
	}
	return buildLocalRewrite(text), "local", nil
}

func (s *TextService) rewriteRemote(ctx context.Context, text, instruction string, content *models.TableContent) (string, error) {
	var b strings.Builder
	b.WriteString("Anda adalah editor publikasi statistik yang menulis dalam Bahasa Indonesia formal dan mengalir.\n")
	b.WriteString("Tulis ulang paragraf berikut tanpa mengubah fakta. Pertahankan istilah teknis yang ada.\n")
	if instruction != "" {
		fmt.Fprintf(&b, "Arahan penyuntingan: %s\n", instruction)
	}
	if content != nil && len(content.Headers) > 0 {
		b.WriteString("Konteks data pendukung:\n")
		b.WriteString(strings.Join(content.Headers, " | "))
		b.WriteString("\n")
		limit := len(content.Rows)
		if limit > 6 {
			limit = 6
		}
		for _, row := range content.Rows[:limit] {
			b.WriteString(strings.Join(row, " | "))
			b.WriteString("\n")
		}
	}
	b.WriteString("Paragraf asli:\n")
	b.WriteString(strings.TrimSpace(text))
	b.WriteString("\nKembalikan hanya paragraf hasil perbaikan, tanpa penjelasan tambahan.")

	payload := map[string]interface{}{
		"prompt":       b.String(),
		"text":         text,
		"instructions": instruction,
	}
	if s.Model != "" {
		payload["model"] = s.Model
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.APIURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.APIKey)
	}

	resp, err := s.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("provider status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var decoded map[string]interface{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&decoded); err != nil {
		return "", err
	}
	for _, key := range []string{"text", "rewritten_text", "content", "output", "summary_text", "summary"} {
		if v, ok := decoded[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), nil
		}
	}
	if choices, ok := decoded["choices"].([]interface{}); ok {
		for _, c := range choices {
			if obj, ok := c.(map[string]interface{}); ok {
				if msg, ok := obj["message"].(map[string]interface{}); ok {
					if v, ok := msg["content"].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v), nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("provider response did not contain rewritten text")
}

func buildLocalRewrite(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "Bagian ini belum memiliki teks. Tambahkan ulasan berdasarkan data pada tabel yang tersedia."
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "berdasarkan") || strings.HasPrefix(lower, "pada bagian ini") {
		return text
	}
	runes := []rune(text)
	if len(runes) > 0 {
		runes[0] = []rune(strings.ToLower(string(runes[0])))[0]
	}
	return "Pada bagian ini, " + string(runes) + " Uraian tersebut dapat diperkuat dengan data pada tabel pendukung."
}
