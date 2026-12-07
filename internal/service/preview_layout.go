package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"publikasi-ai/internal/models"
)

type PreviewPage struct {
	Index    int     `json:"index"`
	ImageURL string  `json:"image_url"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
}

type PreviewLine struct {
	BlockKey string  `json:"block_key"`
	Page     int     `json:"page"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Text     string  `json:"text"`
}

type PreviewLayout struct {
	Pages []PreviewPage `json:"pages"`
	Lines []PreviewLine `json:"lines"`
}

type PreviewLayoutResult struct {
	PDF    PreviewPDFResult
	Layout PreviewLayout
}

type bboxWord struct {
	XMin float64 `xml:"xMin,attr"`
	YMin float64 `xml:"yMin,attr"`
	XMax float64 `xml:"xMax,attr"`
	YMax float64 `xml:"yMax,attr"`
	Text string  `xml:",chardata"`
}

type bboxPage struct {
	Width  float64    `xml:"width,attr"`
	Height float64    `xml:"height,attr"`
	Words  []bboxWord `xml:"word"`
}

type bboxDoc struct {
	Pages []bboxPage `xml:"body>doc>page"`
}

type layoutLine struct {
	page int
	x0   float64
	y0   float64
	x1   float64
	y1   float64
	text string
	norm string
	key  string
}

var pageNumberRe = regexp.MustCompile(`(\d+)`)

// RenderLayout returns a visual, clickable representation of one chapter:
// page images plus text line boxes mapped to editable paragraph blocks.
func (r *PreviewRenderer) RenderLayout(ctx context.Context, projectID string, tpl models.Template, tables []models.Table, overrides []models.ContentOverride, images []models.ImageOverride, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate, force bool) (PreviewLayoutResult, error) {
	pdfResult, err := r.RenderChapter(ctx, projectID, tpl, tables, overrides, images, extras, deletions, duplicates, force)
	if err != nil {
		return PreviewLayoutResult{}, err
	}

	pdfPath := filepath.Join(r.Storage.Root, "previews", projectID+"-"+tpl.ID+".pdf")
	layoutDir := filepath.Join(pdfPath[:len(pdfPath)-4] + "-pages")
	sigPath := filepath.Join(layoutDir, "layout.sig")
	layoutPath := filepath.Join(layoutDir, "layout.json")

	chapterTables := make([]models.Table, 0)
	for _, table := range tables {
		if table.SourceTemplateID == tpl.ID {
			chapterTables = append(chapterTables, table)
		}
	}
	chapterOverrides := make([]models.ContentOverride, 0)
	for _, item := range overrides {
		if item.TemplateID == tpl.ID {
			chapterOverrides = append(chapterOverrides, item)
		}
	}
	signature := previewSignature([]models.Template{tpl}, r.LinksDirs, chapterTables, chapterOverrides, images, extras, deletions, duplicates)

	if !force {
		if cached, err := os.ReadFile(sigPath); err == nil && strings.TrimSpace(string(cached)) == signature {
			if data, err := os.ReadFile(layoutPath); err == nil {
				var layout PreviewLayout
				if json.Unmarshal(data, &layout) == nil && len(layout.Pages) > 0 {
					return PreviewLayoutResult{PDF: pdfResult, Layout: layout}, nil
				}
			}
		}
	}

	layout, err := r.buildLayout(ctx, tpl, pdfPath, layoutDir, overrides)
	if err != nil {
		return PreviewLayoutResult{PDF: pdfResult}, err
	}
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		return PreviewLayoutResult{PDF: pdfResult}, err
	}
	if data, err := json.Marshal(layout); err == nil {
		_ = os.WriteFile(layoutPath, data, 0o644)
	}
	_ = os.WriteFile(sigPath, []byte(signature), 0o600)
	return PreviewLayoutResult{PDF: pdfResult, Layout: layout}, nil
}

func (r *PreviewRenderer) buildLayout(ctx context.Context, tpl models.Template, pdfPath, layoutDir string, overrides []models.ContentOverride) (PreviewLayout, error) {
	pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	pdftotext := resolveBinary("PDFTOTEXT_BIN", "pdftotext", "")
	if pdftoppm == "" || pdftotext == "" {
		return PreviewLayout{}, fmt.Errorf("pdftoppm/pdftotext tidak tersedia")
	}

	if err := os.RemoveAll(layoutDir); err != nil {
		return PreviewLayout{}, err
	}
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		return PreviewLayout{}, err
	}

	if output, err := runCapture(ctx, pdftoppm, "-png", "-r", "96", pdfPath, filepath.Join(layoutDir, "page")); err != nil {
		return PreviewLayout{}, fmt.Errorf("render halaman: %v %s", err, trimCommandOutput(output))
	}
	images, err := filepath.Glob(filepath.Join(layoutDir, "page-*.png"))
	if err != nil || len(images) == 0 {
		return PreviewLayout{}, fmt.Errorf("gambar halaman tidak dihasilkan")
	}
	sort.Slice(images, func(i, j int) bool { return pageNumber(images[i]) < pageNumber(images[j]) })

	stdout, stderr, err := runCaptureSplit(ctx, pdftotext, "-bbox", pdfPath, "-")
	if err != nil {
		return PreviewLayout{}, fmt.Errorf("baca teks PDF: %v %s", err, trimCommandOutput(append(stdout, stderr...)))
	}
	var doc bboxDoc
	if err := xml.Unmarshal([]byte(sanitizeXMLText(string(stdout))), &doc); err != nil {
		return PreviewLayout{}, fmt.Errorf("parse teks PDF: %w", err)
	}

	lines := make([]layoutLine, 0)
	for pageIndex, page := range doc.Pages {
		lines = append(lines, groupPageLines(pageIndex, page.Words)...)
	}

	blocks, err := r.TemplateBlocks(ctx, tpl)
	if err != nil {
		return PreviewLayout{}, err
	}
	textByKey := make(map[string]string, len(blocks))
	for _, block := range blocks {
		textByKey[block.Key] = block.Text
	}
	for _, override := range overrides {
		if override.TemplateID == tpl.ID {
			textByKey[override.BlockKey] = override.EditedText
		}
	}
	matchBlocks(lines, blocks, textByKey)

	pages := make([]PreviewPage, 0, len(images))
	for index, imagePath := range images {
		width, height := 419.5276, 595.2756
		if index < len(doc.Pages) {
			if doc.Pages[index].Width > 0 {
				width = doc.Pages[index].Width
			}
			if doc.Pages[index].Height > 0 {
				height = doc.Pages[index].Height
			}
		}
		rel := filepath.ToSlash(filepath.Join("previews", filepath.Base(layoutDir), filepath.Base(imagePath)))
		pages = append(pages, PreviewPage{
			Index:    index,
			ImageURL: r.Storage.URL(r.BaseURL, rel),
			Width:    width,
			Height:   height,
		})
	}

	resultLines := make([]PreviewLine, 0)
	for _, line := range lines {
		if line.key == "" {
			continue
		}
		width, height := 419.5276, 595.2756
		if line.page < len(doc.Pages) {
			if doc.Pages[line.page].Width > 0 {
				width = doc.Pages[line.page].Width
			}
			if doc.Pages[line.page].Height > 0 {
				height = doc.Pages[line.page].Height
			}
		}
		resultLines = append(resultLines, PreviewLine{
			BlockKey: line.key,
			Page:     line.page,
			X:        line.x0 / width,
			Y:        line.y0 / height,
			W:        (line.x1 - line.x0) / width,
			H:        (line.y1 - line.y0) / height,
			Text:     strings.TrimSpace(line.text),
		})
	}

	return PreviewLayout{Pages: pages, Lines: resultLines}, nil
}

func groupPageLines(page int, words []bboxWord) []layoutLine {
	if len(words) == 0 {
		return nil
	}
	sorted := append([]bboxWord(nil), words...)
	sort.Slice(sorted, func(i, j int) bool {
		yi := (sorted[i].YMin + sorted[i].YMax) / 2
		yj := (sorted[j].YMin + sorted[j].YMax) / 2
		if absFloat(yi-yj) > 1.5 {
			return yi < yj
		}
		return sorted[i].XMin < sorted[j].XMin
	})

	lines := make([]layoutLine, 0)
	current := layoutLine{page: page}
	for _, word := range sorted {
		yCenter := (word.YMin + word.YMax) / 2
		currentY := (current.y0 + current.y1) / 2
		if current.text == "" {
			current = layoutLine{page: page, x0: word.XMin, y0: word.YMin, x1: word.XMax, y1: word.YMax, text: strings.TrimSpace(word.Text)}
			continue
		}
		if absFloat(yCenter-currentY) <= 2.5 && word.XMin-current.x1 <= 28 {
			current.x0 = minFloat(current.x0, word.XMin)
			current.y0 = minFloat(current.y0, word.YMin)
			current.x1 = maxFloat(current.x1, word.XMax)
			current.y1 = maxFloat(current.y1, word.YMax)
			current.text += " " + strings.TrimSpace(word.Text)
			continue
		}
		current.norm = normalizeLayoutText(current.text)
		lines = append(lines, current)
		current = layoutLine{page: page, x0: word.XMin, y0: word.YMin, x1: word.XMax, y1: word.YMax, text: strings.TrimSpace(word.Text)}
	}
	if current.text != "" {
		current.norm = normalizeLayoutText(current.text)
		lines = append(lines, current)
	}
	return lines
}

func matchBlocks(lines []layoutLine, blocks []IDMLBlock, textByKey map[string]string) {
	matched := make([]bool, len(lines))
	for _, block := range blocks {
		text := normalizeLayoutText(textByKey[block.Key])
		if len(text) < 6 {
			continue
		}
		prefixes := []int{48, 32, 20, 12, 8}
		assigned := false
		for _, size := range prefixes {
			if len(text) < size && size > 8 {
				continue
			}
			prefix := text
			if len(prefix) > size {
				prefix = prefix[:size]
			}
			for i := range lines {
				if matched[i] {
					continue
				}
				window := lines[i].norm
				for j := i + 1; j < len(lines) && j < i+3 && lines[j].page == lines[i].page; j++ {
					window += " " + lines[j].norm
				}
				if strings.Contains(window, prefix) {
					matched[i] = true
					lines[i].key = block.Key
					assigned = true
					break
				}
			}
			if assigned {
				break
			}
		}
	}

	// Fallback: map remaining lines that clearly belong to a block.
	for i := range lines {
		if lines[i].key != "" || len(lines[i].norm) < 10 {
			continue
		}
		for _, block := range blocks {
			blockNorm := normalizeLayoutText(textByKey[block.Key])
			if len(blockNorm) < 10 {
				continue
			}
			if strings.Contains(blockNorm, lines[i].norm) {
				lines[i].key = block.Key
				break
			}
		}
	}

	// Extend each matched paragraph across its following visual lines so every
	// line of the paragraph is clickable, not just the first one.
	for i := 0; i < len(lines); i++ {
		if lines[i].key == "" {
			continue
		}
		blockNorm := normalizeLayoutText(textByKey[lines[i].key])
		previous := i
		for j := i + 1; j < len(lines) && j <= i+8; j++ {
			if lines[j].page != lines[i].page || lines[j].key != "" {
				break
			}
			if lines[j].y0-lines[previous].y1 > 20 {
				break
			}
			lineNorm := lines[j].norm
			if len(lineNorm) < 4 {
				break
			}
			needle := lineNorm
			if len(needle) > 16 {
				needle = needle[:16]
			}
			if !strings.Contains(blockNorm, lineNorm) && !strings.Contains(blockNorm, needle) {
				break
			}
			lines[j].key = lines[i].key
			previous = j
		}
	}
}

func normalizeLayoutText(value string) string {
	value = strings.ToLower(value)
	var b strings.Builder
	previousSpace := true
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			previousSpace = false
		} else if !previousSpace {
			b.WriteByte(' ')
			previousSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func pageNumber(path string) int {
	match := pageNumberRe.FindString(filepath.Base(path))
	number, _ := strconv.Atoi(match)
	return number
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
