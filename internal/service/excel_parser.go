package service

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"

	"publikasi-ai/internal/models"
)

type ParsedTable struct {
	SheetName string
	Content   models.TableContent
}

type ParsedSheet struct {
	SheetName string
	TableID   string
	Title     string
	Content   models.TableContent
}

// ParseXLSXSheets reads every visible sheet and returns them as candidate tables.
// A hidden "__meta" sheet written by the template downloader maps sheet names to
// existing table IDs so uploads can update the right tables.
func ParseXLSXSheets(r io.Reader) ([]ParsedSheet, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("buka file Excel: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("workbook tidak memiliki sheet")
	}

	type meta struct{ id, title string }
	metaBySheet := make(map[string]meta)
	for _, name := range sheets {
		if name != TemplateMetaSheet {
			continue
		}
		rows, err := f.GetRows(name)
		if err != nil || len(rows) < 2 {
			continue
		}
		index := map[string]int{}
		for i, cell := range rows[0] {
			index[strings.ToLower(strings.TrimSpace(cell))] = i
		}
		for _, row := range rows[1:] {
			sheetName := cellAt(row, index["sheet_name"])
			if sheetName == "" {
				continue
			}
			metaBySheet[sheetName] = meta{id: cellAt(row, index["table_id"]), title: cellAt(row, index["title"])}
		}
	}

	result := make([]ParsedSheet, 0, len(sheets))
	for _, name := range sheets {
		if name == TemplateMetaSheet {
			continue
		}
		raw, err := f.GetRows(name)
		if err != nil {
			continue
		}
		content, err := parseSheetContent(raw)
		if err != nil {
			continue
		}
		info := metaBySheet[name]
		result = append(result, ParsedSheet{SheetName: name, TableID: info.id, Title: info.title, Content: content})
	}
	if len(result) == 0 {
		return nil, errors.New("tidak ada sheet berisi data tabel")
	}
	return result, nil
}

func cellAt(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

// ParseXLSX extracts the requested sheet (or the first one) from a workbook.
// The first non-empty row is treated as the header row and column types are
// detected lazily by chart and summary services.
func ParseXLSX(r io.Reader, sheetName string) (ParsedTable, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return ParsedTable{}, fmt.Errorf("buka file Excel: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return ParsedTable{}, errors.New("workbook tidak memiliki sheet")
	}

	target := sheets[0]
	if sheetName != "" {
		found := false
		for _, s := range sheets {
			if s == sheetName {
				target = s
				found = true
				break
			}
		}
		if !found {
			return ParsedTable{}, fmt.Errorf("sheet %q tidak ditemukan", sheetName)
		}
	}

	raw, err := f.GetRows(target)
	if err != nil {
		return ParsedTable{}, fmt.Errorf("baca sheet %q: %w", target, err)
	}

	content, err := parseSheetContent(raw)
	if err != nil {
		return ParsedTable{}, err
	}
	return ParsedTable{SheetName: target, Content: content}, nil
}

func parseSheetContent(raw [][]string) (models.TableContent, error) {
	headerIdx := -1
	for i, row := range raw {
		if !rowEmpty(row) {
			headerIdx = i
			break
		}
	}
	if headerIdx == -1 {
		return models.TableContent{}, errors.New("sheet kosong: tidak ada baris header")
	}

	headers := make([]string, len(raw[headerIdx]))
	used := map[string]int{}
	for i, h := range raw[headerIdx] {
		h = sanitizeXMLText(strings.TrimSpace(h))
		if h == "" {
			h = fmt.Sprintf("Kolom %d", i+1)
		}
		if n, ok := used[h]; ok {
			used[h] = n + 1
			h = fmt.Sprintf("%s %d", h, n+1)
		} else {
			used[h] = 1
		}
		headers[i] = h
	}

	columns := make([]models.Column, len(headers))
	keys := map[string]int{}
	for i, h := range headers {
		key := slugify(h)
		if key == "" {
			key = "kolom_" + strconv.Itoa(i+1)
		}
		if n, ok := keys[key]; ok {
			keys[key] = n + 1
			key = fmt.Sprintf("%s_%d", key, n+1)
		} else {
			keys[key] = 1
		}
		columns[i] = models.Column{Key: key, Label: h}
	}

	rows := make([][]string, 0, len(raw))
	for _, row := range raw[headerIdx+1:] {
		if rowEmpty(row) {
			continue
		}
		cells := make([]string, len(headers))
		for i := range headers {
			if i < len(row) {
				cells[i] = sanitizeXMLText(strings.TrimSpace(row[i]))
			}
		}
		rows = append(rows, cells)
	}

	return models.TableContent{Headers: headers, Columns: columns, Rows: rows}, nil
}

func rowEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevUnderscore := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevUnderscore = false
		case !prevUnderscore:
			b.WriteRune('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
