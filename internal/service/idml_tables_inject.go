package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"publikasi-ai/internal/models"
)

var (
	tableBlockRe         = regexp.MustCompile(`(?s)<Table\b[^>]*>.*?</Table>`)
	cellBlockRe          = regexp.MustCompile(`(?s)<Cell\b([^>]*)>(.*?)</Cell>`)
	selfClosingCellRe    = regexp.MustCompile(`<Cell\b([^>]*)/>`)
	paragraphStyleOpenRe = regexp.MustCompile(`<ParagraphStyleRange\b[^>]*>`)
	attributeValueRe     = regexp.MustCompile(`\bName="([^"]*)"`)
	tableColumnRe        = regexp.MustCompile(`<Column\b([^>]*)/>`)
	tableRowRe           = regexp.MustCompile(`<Row\b([^>]*)/>`)
	tableAttrRe          = regexp.MustCompile(`\b([A-Za-z]+)="([^"]*)"`)
)

// Templates often contain very thin spacer rows/columns. Writing text into
// those cells makes coreidml fail with an out-of-bounds error, so they are
// left untouched.
const minSpacerCellSize = 6.0

type tableRowSize struct {
	height   float64
	autoGrow bool
}

// ApplyIDMLTables writes edited table values into the IDML table cells. The
// contents slice is ordered like ParseTemplateTables (story name, then order).
func ApplyIDMLTables(data []byte, contents []models.TableContent) ([]byte, error) {
	if len(contents) == 0 {
		return data, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka IDML: %w", err)
	}

	stories := make([]*zip.File, 0)
	others := make(map[string][]byte)
	for _, file := range zr.File {
		if strings.HasPrefix(file.Name, "Stories/") && strings.HasSuffix(strings.ToLower(file.Name), ".xml") {
			stories = append(stories, file)
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return nil, err
		}
		others[file.Name] = raw
	}
	sort.Slice(stories, func(i, j int) bool { return stories[i].Name < stories[j].Name })

	patchedStories := make(map[string][]byte)
	tableIndex := 0
	for _, file := range stories {
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return nil, err
		}
		patchedStories[file.Name] = applyStoryTables(raw, contents, &tableIndex)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	written := make(map[string]bool)
	for _, file := range zr.File {
		if written[file.Name] {
			continue
		}
		written[file.Name] = true
		writer, err := zw.Create(file.Name)
		if err != nil {
			return nil, err
		}
		if content, ok := patchedStories[file.Name]; ok {
			_, err = writer.Write(content)
		} else {
			_, err = writer.Write(others[file.Name])
		}
		if err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func applyStoryTables(raw []byte, contents []models.TableContent, tableIndex *int) []byte {
	text := string(raw)
	result := tableBlockRe.ReplaceAllStringFunc(text, func(block string) string {
		index := *tableIndex
		*tableIndex = *tableIndex + 1
		if index >= len(contents) {
			return block
		}
		content := contents[index]
		return rewriteTableCells(block, content)
	})
	return []byte(result)
}

func rewriteTableCells(block string, content models.TableContent) string {
	columns := tableColumnWidths(block)
	rows := tableRowSizes(block)
	rewritten := selfClosingCellRe.ReplaceAllStringFunc(block, func(match string) string {
		sub := selfClosingCellRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		col, row, ok := parseCellName(attrValue(sub[1], "Name"))
		if !ok || isSpacerCell(col, row, columns, rows) {
			return match
		}
		value, ok := tableCellValue(content, col, row)
		if !ok {
			return match
		}
		return "<Cell" + sub[1] + ">" + buildCellInner(nil, value) + "</Cell>"
	})

	return cellBlockRe.ReplaceAllStringFunc(rewritten, func(match string) string {
		sub := cellBlockRe.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		col, row, ok := parseCellName(attrValue(sub[1], "Name"))
		if !ok || isSpacerCell(col, row, columns, rows) {
			return match
		}
		value, ok := tableCellValue(content, col, row)
		if !ok {
			return match
		}
		return "<Cell" + sub[1] + ">" + buildCellInner([]byte(sub[2]), value) + "</Cell>"
	})
}

func buildCellInner(originalInner []byte, text string) string {
	paragraphOpen := `<ParagraphStyleRange>`
	characterOpen := `<CharacterStyleRange>`
	if match := paragraphStyleOpenRe.Find(originalInner); match != nil {
		paragraphOpen = normalizeOpenTag(string(match))
	}
	if match := characterStyleOpenRe.Find(originalInner); match != nil {
		characterOpen = normalizeOpenTag(string(match))
	}

	var b strings.Builder
	b.WriteString(paragraphOpen)
	b.WriteString(characterOpen)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if i > 0 {
			b.WriteString("<Br/>")
		}
		b.WriteString("<Content>")
		b.WriteString(escapeXMLText(line))
		b.WriteString("</Content>")
	}
	b.WriteString("</CharacterStyleRange>")
	b.WriteString("</ParagraphStyleRange>")
	return b.String()
}

func attrValue(attrs, name string) string {
	if name != "Name" {
		return ""
	}
	if match := attributeValueRe.FindStringSubmatch(attrs); len(match) == 2 {
		return match[1]
	}
	return ""
}

func parseCellName(name string) (col, row int, ok bool) {
	parts := strings.Split(strings.TrimSpace(name), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	col, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	row, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return col, row, true
}

func tableCellValue(content models.TableContent, col, row int) (string, bool) {
	if col < 0 || row < 0 || col >= len(content.Headers) {
		return "", false
	}
	if row == 0 {
		return content.Headers[col], true
	}
	dataRow := row - 1
	if dataRow >= len(content.Rows) {
		return "", false
	}
	rowValues := content.Rows[dataRow]
	if col >= len(rowValues) {
		return "", false
	}
	return rowValues[col], true
}

func tableColumnWidths(block string) map[int]float64 {
	widths := make(map[int]float64)
	for _, match := range tableColumnRe.FindAllStringSubmatch(block, -1) {
		if len(match) < 2 {
			continue
		}
		name, err := strconv.Atoi(tableAttr(match[1], "Name"))
		if err != nil {
			continue
		}
		width, err := strconv.ParseFloat(tableAttr(match[1], "SingleColumnWidth"), 64)
		if err != nil {
			continue
		}
		widths[name] = width
	}
	return widths
}

func tableRowSizes(block string) map[int]tableRowSize {
	sizes := make(map[int]tableRowSize)
	for _, match := range tableRowRe.FindAllStringSubmatch(block, -1) {
		if len(match) < 2 {
			continue
		}
		name, err := strconv.Atoi(tableAttr(match[1], "Name"))
		if err != nil {
			continue
		}
		height, err := strconv.ParseFloat(tableAttr(match[1], "SingleRowHeight"), 64)
		if err != nil {
			continue
		}
		autoGrow := !strings.EqualFold(strings.TrimSpace(tableAttr(match[1], "AutoGrow")), "false")
		sizes[name] = tableRowSize{height: height, autoGrow: autoGrow}
	}
	return sizes
}

func isSpacerCell(col, row int, columns map[int]float64, rows map[int]tableRowSize) bool {
	if width, ok := columns[col]; ok && width > 0 && width < minSpacerCellSize {
		return true
	}
	if size, ok := rows[row]; ok && size.height > 0 && size.height < minSpacerCellSize && !size.autoGrow {
		return true
	}
	return false
}

func tableAttr(attrs, name string) string {
	for _, match := range tableAttrRe.FindAllStringSubmatch(attrs, -1) {
		if len(match) == 3 && strings.EqualFold(match[1], name) {
			return match[2]
		}
	}
	return ""
}
