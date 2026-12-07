package service

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"publikasi-ai/internal/models"
)

var (
	docxParagraphRe = regexp.MustCompile(`(?s)<w:p\b[^>]*>.*?</w:p>`)
	docxTableOpenRe = regexp.MustCompile(`<w:tbl[\s>]`)
	docxTableClose  = `</w:tbl>`
	docxTextRe      = regexp.MustCompile(`(?s)<w:t\b[^>]*>(.*?)</w:t>`)
	docxBreakRe     = regexp.MustCompile(`<w:(?:br|cr)\b[^>]*/>`)
	docxTabRe       = regexp.MustCompile(`<w:tab\b[^>]*/>`)
	docxPPRRe       = regexp.MustCompile(`(?s)<w:pPr\b.*?</w:pPr>`)
	docxRunRe       = regexp.MustCompile(`(?s)<w:r\b[^>]*>.*?</w:r>`)
	docxRPRRe       = regexp.MustCompile(`(?s)<w:rPr\b.*?</w:rPr>`)
	docxOpenRe      = regexp.MustCompile(`(?s)^<w:p\b[^>]*>`)
	docxCellOpenRe  = regexp.MustCompile(`(?s)^<w:tc\b[^>]*>`)
	docxRelRe       = regexp.MustCompile(`(?s)<Relationship\b([^>]*)/>`)
	docxBlipRe      = regexp.MustCompile(`(?s)<(?:a:blip|v:imagedata)\b[^>]*\b(?:r:embed|r:id)="([^"]+)"`)
	docxAttrRe      = regexp.MustCompile(`\b([A-Za-z:]+)="([^"]*)"`)
	docxTableRe     = regexp.MustCompile(`(?s)<w:tbl\b.*?</w:tbl>`)
	docxRowRe       = regexp.MustCompile(`(?s)<w:tr\b.*?</w:tr>`)
	docxCellRe      = regexp.MustCompile(`(?s)<w:tc\b.*?</w:tc>`)
	docxTCPRRe      = regexp.MustCompile(`(?s)<w:tcPr\b.*?</w:tcPr>`)
	docxParRe       = regexp.MustCompile(`(?s)<w:p\b.*?</w:p>`)
)

// ExtractDOCXBlocks returns prose paragraphs from a Word document. Table cells
// and image-only paragraphs are excluded so the Studio editor only lists body
// text that can be edited safely.
func ExtractDOCXBlocks(data []byte) ([]IDMLBlock, error) {
	document, err := readZipEntry(data, "word/document.xml")
	if err != nil {
		return nil, err
	}
	text := string(document)
	blocks := make([]IDMLBlock, 0)
	paragraphIndex := 0
	tableDepth := 0
	position := 0
	for _, match := range docxParagraphRe.FindAllStringIndex(text, -1) {
		tableDepth += countDocxTables(text[position:match[0]])
		if tableDepth == 0 {
			blockText := docxParagraphText(text[match[0]:match[1]])
			if strings.TrimSpace(blockText) != "" {
				blocks = append(blocks, IDMLBlock{
					Key:     fmt.Sprintf("docx:%d", paragraphIndex),
					StoryID: "docx",
					Index:   paragraphIndex,
					Text:    blockText,
				})
			}
			paragraphIndex++
		}
		position = match[1]
	}
	return blocks, nil
}

func docxParagraphText(paragraph string) string {
	normalized := docxBreakRe.ReplaceAllString(paragraph, "<w:t>\n</w:t>")
	normalized = docxTabRe.ReplaceAllString(normalized, "<w:t>\t</w:t>")
	var builder strings.Builder
	for _, match := range docxTextRe.FindAllStringSubmatch(normalized, -1) {
		if len(match) == 2 {
			builder.WriteString(html.UnescapeString(match[1]))
		}
	}
	return builder.String()
}

// ApplyDOCXOverrides replaces editable paragraph text while keeping paragraph
// and run formatting from the first run of each paragraph.
func ApplyDOCXOverrides(data []byte, overrides map[string]string) ([]byte, error) {
	if len(overrides) == 0 {
		return data, nil
	}
	document, err := readZipEntry(data, "word/document.xml")
	if err != nil {
		return nil, err
	}
	text := string(document)
	var builder strings.Builder
	builder.Grow(len(text))
	paragraphIndex := 0
	tableDepth := 0
	position := 0
	changed := false
	for _, match := range docxParagraphRe.FindAllStringIndex(text, -1) {
		segment := text[position:match[0]]
		builder.WriteString(segment)
		tableDepth += countDocxTables(segment)
		paragraph := text[match[0]:match[1]]
		if tableDepth == 0 {
			if replacement, ok := overrides[fmt.Sprintf("docx:%d", paragraphIndex)]; ok {
				paragraph = rewriteDOCXParagraph(paragraph, replacement)
				changed = true
			}
			paragraphIndex++
		}
		builder.WriteString(paragraph)
		position = match[1]
	}
	builder.WriteString(text[position:])
	if !changed {
		return data, nil
	}
	return replaceZipEntries(data, map[string][]byte{"word/document.xml": []byte(builder.String())})
}

func rewriteDOCXParagraph(paragraph, text string) string {
	open := docxOpenRe.FindString(paragraph)
	if open == "" {
		return paragraph
	}
	ppr := docxPPRRe.FindString(paragraph)
	rpr := ""
	if run := docxRunRe.FindString(paragraph); run != "" {
		rpr = docxRPRRe.FindString(run)
	}
	var builder strings.Builder
	builder.WriteString(open)
	if ppr != "" {
		builder.WriteString(ppr)
	}
	builder.WriteString("<w:r>")
	if rpr != "" {
		builder.WriteString(rpr)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for index, line := range lines {
		if index > 0 {
			builder.WriteString("<w:br/>")
		}
		builder.WriteString(`<w:t xml:space="preserve">`)
		builder.WriteString(escapeXMLText(line))
		builder.WriteString(`</w:t>`)
	}
	builder.WriteString("</w:r></w:p>")
	return builder.String()
}

func countDocxTables(segment string) int {
	return len(docxTableOpenRe.FindAllStringIndex(segment, -1)) - strings.Count(segment, docxTableClose)
}

// ExtractDOCXImageSlots lists images embedded in a Word document.
func ExtractDOCXImageSlots(data []byte) ([]ImageSlot, error) {
	rels, err := docxImageRelations(data)
	if err != nil {
		return nil, err
	}
	document, err := readZipEntry(data, "word/document.xml")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	slots := make([]ImageSlot, 0)
	for _, match := range docxBlipRe.FindAllStringSubmatch(string(document), -1) {
		if len(match) < 2 || seen[match[1]] {
			continue
		}
		target := rels[match[1]]
		if target == "" {
			continue
		}
		seen[match[1]] = true
		slots = append(slots, ImageSlot{
			Key:  "docx:" + match[1],
			Name: path.Base(target),
			Kind: "Image",
			Page: 0,
		})
	}
	return slots, nil
}

// ApplyDOCXImages replaces embedded media used by the given image slots.
func ApplyDOCXImages(data []byte, overrides map[string]string) ([]byte, error) {
	if len(overrides) == 0 {
		return data, nil
	}
	rels, err := docxImageRelations(data)
	if err != nil {
		return nil, err
	}
	replacements := make(map[string][]byte)
	for key, source := range overrides {
		if !strings.HasPrefix(key, "docx:") {
			continue
		}
		target := rels[strings.TrimPrefix(key, "docx:")]
		if target == "" {
			continue
		}
		entry := normalizeDOCXMedia(target)
		if entry == "" {
			continue
		}
		if _, err := os.Stat(source); err != nil {
			continue
		}
		converted, err := convertDOCXImage(source, entry)
		if err != nil {
			continue
		}
		replacements[entry] = converted
	}
	if len(replacements) == 0 {
		return data, nil
	}
	return replaceZipEntries(data, replacements)
}

func docxImageRelations(data []byte) (map[string]string, error) {
	relsData, err := readZipEntry(data, "word/_rels/document.xml.rels")
	if err != nil {
		return nil, err
	}
	relations := make(map[string]string)
	for _, match := range docxRelRe.FindAllStringSubmatch(string(relsData), -1) {
		if len(match) < 2 {
			continue
		}
		attrs := match[1]
		if !strings.Contains(strings.ToLower(docxAttr(attrs, "Type")), "/image") {
			continue
		}
		id := docxAttr(attrs, "Id")
		target := docxAttr(attrs, "Target")
		if id != "" && target != "" {
			relations[id] = target
		}
	}
	return relations, nil
}

func normalizeDOCXMedia(target string) string {
	target = strings.TrimPrefix(strings.TrimSpace(target), "/")
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "word/") {
		return target
	}
	return "word/" + target
}

func docxAttr(attrs, name string) string {
	for _, match := range docxAttrRe.FindAllStringSubmatch(attrs, -1) {
		if len(match) == 3 && strings.EqualFold(match[1], name) {
			return match[2]
		}
	}
	return ""
}

func convertDOCXImage(sourcePath, targetEntry string) ([]byte, error) {
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, err
	}
	sourceExt := strings.ToLower(filepath.Ext(sourcePath))
	targetExt := strings.ToLower(filepath.Ext(targetEntry))
	if sourceExt == targetExt {
		return raw, nil
	}
	if targetExt == ".png" {
		return toPNG(raw, sourceExt)
	}
	if targetExt == ".jpg" || targetExt == ".jpeg" {
		return toJPEG(raw, sourceExt)
	}
	// Unknown target format: use PNG bytes so modern Word/LibreOffice can
	// still sniff the image content.
	return toPNG(raw, sourceExt)
}

func toPNG(raw []byte, sourceExt string) ([]byte, error) {
	switch sourceExt {
	case ".png":
		return raw, nil
	case ".jpg", ".jpeg", ".gif":
		imageData, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, imageData); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	case ".svg":
		output, err := runConvertToPNG(raw, ".svg")
		if err != nil {
			return nil, err
		}
		return output, nil
	case ".pdf":
		output, err := runConvertPDFToPNG(raw)
		if err != nil {
			return nil, err
		}
		return output, nil
	}
	return raw, nil
}

func toJPEG(raw []byte, sourceExt string) ([]byte, error) {
	pngData, err := toPNG(raw, sourceExt)
	if err != nil {
		return nil, err
	}
	imageData, _, err := image.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, imageData, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func runConvertToPNG(raw []byte, ext string) ([]byte, error) {
	tempDir, err := os.MkdirTemp("", "publikasi-docx-image-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	input := filepath.Join(tempDir, "input"+ext)
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		return nil, err
	}
	if rsvg := resolveBinary("RSVG_CONVERT_BIN", "rsvg-convert", ""); rsvg != "" {
		output := filepath.Join(tempDir, "output.png")
		if _, err := runCapture(context.Background(), rsvg, "-f", "png", "-o", output, input); err == nil {
			return os.ReadFile(output)
		}
	}
	return nil, fmt.Errorf("konversi SVG ke PNG gagal")
}

func runConvertPDFToPNG(raw []byte) ([]byte, error) {
	tempDir, err := os.MkdirTemp("", "publikasi-docx-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	input := filepath.Join(tempDir, "input.pdf")
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		return nil, err
	}
	pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	if pdftoppm == "" {
		return nil, fmt.Errorf("pdftoppm tidak tersedia")
	}
	prefix := filepath.Join(tempDir, "page")
	if _, err := runCapture(context.Background(), pdftoppm, "-png", "-r", "150", "-f", "1", "-l", "1", "-singlefile", input, prefix); err != nil {
		return nil, err
	}
	return os.ReadFile(prefix + ".png")
}

func readZipEntry(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka arsip: %w", err)
	}
	for _, entry := range zr.File {
		if entry.Name != name {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
	}
	return nil, fmt.Errorf("entry %s tidak ditemukan", name)
}

func replaceZipEntries(data []byte, replacements map[string][]byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka arsip: %w", err)
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range zr.File {
		content, err := func() ([]byte, error) {
			rc, err := entry.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		}()
		if err != nil {
			writer.Close()
			return nil, err
		}
		if replacement, ok := replacements[entry.Name]; ok {
			content = replacement
		}
		destination, err := writer.Create(entry.Name)
		if err != nil {
			writer.Close()
			return nil, err
		}
		if _, err := destination.Write(content); err != nil {
			writer.Close()
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// ApplyDOCXTables writes edited table values into the matching Word tables.
func ApplyDOCXTables(data []byte, contents []models.TableContent) ([]byte, error) {
	if len(contents) == 0 {
		return data, nil
	}
	document, err := readZipEntry(data, "word/document.xml")
	if err != nil {
		return nil, err
	}
	text := string(document)
	tableIndex := 0
	var builder strings.Builder
	builder.Grow(len(text))
	position := 0
	for _, match := range docxTableRe.FindAllStringIndex(text, -1) {
		builder.WriteString(text[position:match[0]])
		block := text[match[0]:match[1]]
		if tableIndex < len(contents) {
			block = rewriteDOCXTable(block, contents[tableIndex])
		}
		tableIndex++
		builder.WriteString(block)
		position = match[1]
	}
	builder.WriteString(text[position:])
	if tableIndex == 0 {
		return data, nil
	}
	return replaceZipEntries(data, map[string][]byte{"word/document.xml": []byte(builder.String())})
}

func rewriteDOCXTable(block string, content models.TableContent) string {
	rowIndex := 0
	return docxRowRe.ReplaceAllStringFunc(block, func(row string) string {
		columnIndex := 0
		rewritten := docxCellRe.ReplaceAllStringFunc(row, func(cell string) string {
			column := columnIndex
			columnIndex++
			value, ok := docxCellValue(content, column, rowIndex)
			if !ok {
				return cell
			}
			return rewriteDOCXCell(cell, value)
		})
		rowIndex++
		return rewritten
	})
}

func docxCellValue(content models.TableContent, column, row int) (string, bool) {
	if column < 0 {
		return "", false
	}
	if row == 0 {
		if column >= len(content.Headers) {
			return "", false
		}
		return content.Headers[column], true
	}
	dataRow := row - 1
	if dataRow >= len(content.Rows) {
		return "", false
	}
	rowValues := content.Rows[dataRow]
	if column >= len(rowValues) {
		return "", false
	}
	return rowValues[column], true
}

func rewriteDOCXCell(cell, value string) string {
	open := docxCellOpenRe.FindString(cell)
	if open == "" {
		open = "<w:tc>"
	}
	tcpr := docxTCPRRe.FindString(cell)
	paragraph := docxParRe.FindString(cell)
	if paragraph == "" {
		paragraph = rewriteDOCXParagraph("<w:p><w:r><w:t></w:t></w:r></w:p>", value)
	} else {
		paragraph = rewriteDOCXParagraph(paragraph, value)
	}
	return open + tcpr + paragraph + "</w:tc>"
}
