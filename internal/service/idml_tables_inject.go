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
)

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
	rewritten := selfClosingCellRe.ReplaceAllStringFunc(block, func(match string) string {
		sub := selfClosingCellRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		col, row, ok := parseCellName(attrValue(sub[1], "Name"))
		if !ok {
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
		if !ok {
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
