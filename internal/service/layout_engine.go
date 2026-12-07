package service

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"publikasi-ai/internal/models"
)

// LayoutEngine composes project artifacts into a paginated HTML document.
type LayoutEngine struct {
	Storage *Storage
	BaseURL string
}

func NewLayoutEngine(storage *Storage, baseURL string) *LayoutEngine {
	return &LayoutEngine{Storage: storage, BaseURL: baseURL}
}

type PreviewResult struct {
	HTML       string `json:"html_content"`
	TotalPages int    `json:"total_pages"`
}

type layoutPage struct {
	Class   string
	Content string
}

func (e *LayoutEngine) Render(project models.Project, templates []models.Template, tables []models.Table, assets []models.AIAsset) PreviewResult {
	pages := make([]layoutPage, 0)

	var coverImage string
	for _, a := range assets {
		if a.AssetType == "cover" && a.Content != "" {
			coverImage = a.Content
		}
	}

	var cover strings.Builder
	cover.WriteString(`<div class="cover">`)
	if coverImage != "" {
		fmt.Fprintf(&cover, `<img class="cover-image" src="%s" alt="Ilustrasi sampul"/>`, html.EscapeString(e.assetURL(coverImage)))
	}
	cover.WriteString(`<div class="cover-overlay"></div><div class="cover-body">`)
	fmt.Fprintf(&cover, `<span class="cover-kicker">%s</span>`, html.EscapeString(strings.ToUpper(project.Category)))
	fmt.Fprintf(&cover, `<h1>%s</h1>`, html.EscapeString(project.Title))
	if project.Description != "" {
		fmt.Fprintf(&cover, `<p>%s</p>`, html.EscapeString(project.Description))
	}
	cover.WriteString(`<span class="cover-footer">RUANG PUBLIKASI · STUDIO AI</span></div></div>`)
	pages = append(pages, layoutPage{Class: "page-cover", Content: cover.String()})

	for _, a := range assets {
		if a.AssetType != "summary" || strings.TrimSpace(a.Content) == "" {
			continue
		}
		var b strings.Builder
		b.WriteString(`<div class="section"><span class="section-label">ULASAN NARATIF</span><h2>Ringkasan data</h2>`)
		for _, para := range strings.Split(a.Content, "\n\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(para))
		}
		b.WriteString(`</div>`)
		pages = append(pages, layoutPage{Class: "page-text", Content: b.String()})
	}

	for _, a := range assets {
		if a.AssetType != "divider" || a.Content == "" {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<div class="divider"><img src="%s" alt="Pembatas bab"/><span>PEMBATAS BAB</span></div>`, html.EscapeString(e.assetURL(a.Content)))
		pages = append(pages, layoutPage{Class: "page-cover", Content: b.String()})
	}

	for _, t := range tables {
		content, err := models.Decode(t.ContentJSON)
		if err != nil {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<div class="section"><span class="section-label">DATA TABEL</span><h2>%s</h2>`, html.EscapeString(t.Title))
		b.WriteString(`<table class="data-table"><thead><tr>`)
		for _, h := range content.Headers {
			fmt.Fprintf(&b, `<th>%s</th>`, html.EscapeString(h))
		}
		b.WriteString(`</tr></thead><tbody>`)
		for _, row := range content.Rows {
			b.WriteString(`<tr>`)
			for i := range content.Headers {
				cell := ""
				if i < len(row) {
					cell = row[i]
				}
				fmt.Fprintf(&b, `<td>%s</td>`, html.EscapeString(cell))
			}
			b.WriteString(`</tr>`)
		}
		b.WriteString(`</tbody></table>`)
		fmt.Fprintf(&b, `<p class="source">Sumber: %s · %d baris data</p></div>`, html.EscapeString(t.Title), len(content.Rows))
		pages = append(pages, layoutPage{Class: "page-table", Content: b.String()})
	}

	for _, a := range assets {
		if a.AssetType != "chart" || a.MetadataJSON == "" {
			continue
		}
		var meta models.ChartMetadata
		if err := json.Unmarshal([]byte(a.MetadataJSON), &meta); err != nil || meta.SVG == "" {
			continue
		}
		var b strings.Builder
		b.WriteString(`<div class="section"><span class="section-label">VISUAL DATA</span><h2>Grafik statistik</h2>`)
		fmt.Fprintf(&b, `<div class="chart-wrap">%s</div>`, meta.SVG)
		b.WriteString(`</div>`)
		pages = append(pages, layoutPage{Class: "page-chart", Content: b.String()})
	}

	if len(templates) > 0 {
		var b strings.Builder
		b.WriteString(`<div class="section"><span class="section-label">KOMPOSISI PUBLIKASI</span><h2>Urutan template</h2><ol class="template-list">`)
		for _, t := range templates {
			fmt.Fprintf(&b, `<li><strong>%s</strong><span>%s · %s</span></li>`,
				html.EscapeString(t.FileName), html.EscapeString(strings.ToUpper(strings.TrimPrefix(t.FileType, "."))), formatBytes(t.FileSize))
		}
		b.WriteString(`</ol></div>`)
		pages = append(pages, layoutPage{Class: "page-text", Content: b.String()})
	}

	var doc strings.Builder
	doc.WriteString(`<!DOCTYPE html><html lang="id"><head><meta charset="utf-8"/><title>`)
	doc.WriteString(html.EscapeString(project.Title))
	doc.WriteString(`</title><style>` + previewCSS + `</style></head><body>`)
	for i, page := range pages {
		fmt.Fprintf(&doc, `<section class="pub-page %s" data-page="%d">%s<div class="page-number">%02d</div></section>`, page.Class, i+1, page.Content, i+1)
	}
	doc.WriteString(`</body></html>`)

	return PreviewResult{HTML: doc.String(), TotalPages: len(pages)}
}

func (e *LayoutEngine) assetURL(content string) string {
	if strings.HasPrefix(content, "http://") || strings.HasPrefix(content, "https://") || strings.HasPrefix(content, "/files/") {
		return content
	}
	return e.Storage.URL(e.BaseURL, content)
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

const previewCSS = `
*{box-sizing:border-box}
body{margin:0;background:#e9e2d7;font-family:Georgia,'Times New Roman',serif;color:#3f342b}
.pub-page{position:relative;width:210mm;min-height:297mm;margin:0 auto 14mm;background:#fffaf4;padding:26mm 22mm 22mm;box-shadow:0 12px 40px rgba(63,52,43,.16);page-break-after:always;overflow:hidden}
.page-number{position:absolute;right:22mm;bottom:14mm;font-family:Helvetica,Arial,sans-serif;font-size:11px;color:#a08d78}
.page-cover{padding:0}
.cover{position:relative;min-height:297mm;display:flex;flex-direction:column;justify-content:flex-end;background:linear-gradient(160deg,#f4c79b,#b9754d)}
.cover-image{position:absolute;inset:0;width:100%;height:100%;object-fit:cover}
.cover-overlay{position:absolute;inset:0;background:linear-gradient(180deg,rgba(60,40,26,.05),rgba(50,32,20,.72))}
.cover-body{position:relative;z-index:2;padding:26mm 22mm;color:#fffaf3}
.cover-kicker{font-family:Helvetica,Arial,sans-serif;font-size:12px;letter-spacing:3px;opacity:.85}
.cover-body h1{font-size:52px;line-height:1.05;margin:14px 0 18px;font-weight:normal}
.cover-body p{font-family:Helvetica,Arial,sans-serif;font-size:14px;line-height:1.7;max-width:120mm;opacity:.9}
.cover-footer{margin-top:26px;font-family:Helvetica,Arial,sans-serif;font-size:11px;letter-spacing:2px;opacity:.75}
.divider{position:relative;min-height:297mm}
.divider img{width:100%;height:297mm;object-fit:cover;display:block}
.divider span{position:absolute;left:22mm;bottom:20mm;color:#fffaf3;font-family:Helvetica,Arial,sans-serif;letter-spacing:3px;font-size:12px}
.section{max-width:100%}
.section-label{font-family:Helvetica,Arial,sans-serif;font-size:11px;letter-spacing:3px;color:#c07a4e;display:block;margin-bottom:10px}
.section h2{font-size:32px;font-weight:normal;margin:0 0 18px;line-height:1.15}
.section p{font-size:14px;line-height:1.85;margin:0 0 14px;text-align:justify}
.data-table{width:100%;border-collapse:collapse;font-family:Helvetica,Arial,sans-serif;font-size:11px;margin-top:8px}
.data-table th{background:#f3e7d8;text-align:left;padding:9px 10px;border-bottom:2px solid #d9b894;color:#7a5a3e;font-weight:600}
.data-table td{padding:8px 10px;border-bottom:1px solid #efe2d2;color:#4b3e33}
.data-table tr:nth-child(even) td{background:#fdf7ef}
.source{font-family:Helvetica,Arial,sans-serif;font-size:10px;color:#9a8772;margin-top:12px}
.chart-wrap{margin-top:10px}
.chart-wrap svg{width:100%;height:auto;border:1px solid #efe2d2;border-radius:10px;background:#fffaf4}
.template-list{padding-left:20px;font-family:Helvetica,Arial,sans-serif;font-size:13px}
.template-list li{margin-bottom:14px}
.template-list strong{display:block;color:#3f342b}
.template-list span{color:#9a8772;font-size:11px}
@media print{body{background:#fff}.pub-page{margin:0;box-shadow:none}}
`
