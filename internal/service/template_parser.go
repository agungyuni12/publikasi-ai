package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"publikasi-ai/internal/models"
)

const maxTemplateEntryBytes = 64 << 20

// ExtractedTable is a table read from inside an uploaded template.
type ExtractedTable struct {
	Name    string
	Content models.TableContent
}

// ParseTemplateTables reads the tables embedded in a template file. DOCX,
// IDML, XLSX, and ZIP archives containing those formats are supported. The
// legacy binary InDesign format (.indd) cannot be read without InDesign.
func ParseTemplateTables(fileName string, data []byte) ([]ExtractedTable, error) {
	ext := strings.ToLower(filepath.Ext(fileName))
	base := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))

	switch ext {
	case ".docx":
		rows, err := parseDOCXTableRows(data)
		if err != nil {
			return nil, err
		}
		return buildExtractedTables(base, rows), nil
	case ".idml":
		rows, err := parseIDMLTableRows(data)
		if err != nil {
			return nil, err
		}
		return buildExtractedTables(base, rows), nil
	case ".xlsx":
		rows, err := parseXLSXTableRows(data)
		if err != nil {
			return nil, err
		}
		return buildExtractedTables(base, rows), nil
	case ".zip":
		return parseZipTemplateTables(base, data)
	case ".indd":
		rows, err := parseINDDTableRows(data)
		if err != nil {
			return nil, err
		}
		return buildExtractedTables(base, rows), nil
	default:
		return nil, fmt.Errorf("format %s belum didukung untuk membaca tabel", strings.TrimPrefix(ext, "."))
	}
}

func buildExtractedTables(base string, tables [][][]string) []ExtractedTable {
	out := make([]ExtractedTable, 0, len(tables))
	seen := make(map[string]int)
	for i, rows := range tables {
		content := contentFromRows(rows)
		if len(content.Headers) == 0 {
			continue
		}
		name := strings.TrimSpace(base)
		if len(tables) > 1 {
			name = fmt.Sprintf("%s · Tabel %d", base, i+1)
		}
		name = truncateRunes(name, 150)
		if name == "" {
			name = fmt.Sprintf("Tabel %d", i+1)
		}
		if n, ok := seen[name]; ok {
			seen[name] = n + 1
			name = truncateRunes(fmt.Sprintf("%s (%d)", name, n+1), 150)
		} else {
			seen[name] = 1
		}
		out = append(out, ExtractedTable{Name: name, Content: content})
	}
	return out
}

func contentFromRows(rows [][]string) models.TableContent {
	cleaned := make([][]string, 0, len(rows))
	maxCols := 0
	for _, row := range rows {
		cells := make([]string, len(row))
		empty := true
		for i, value := range row {
			value = strings.TrimSpace(value)
			cells[i] = value
			if value != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		cleaned = append(cleaned, cells)
		if len(cells) > maxCols {
			maxCols = len(cells)
		}
	}
	if len(cleaned) == 0 || maxCols == 0 {
		return models.TableContent{}
	}

	for i := range cleaned {
		if len(cleaned[i]) < maxCols {
			padded := make([]string, maxCols)
			copy(padded, cleaned[i])
			cleaned[i] = padded
		}
	}

	headers := make([]string, maxCols)
	used := map[string]int{}
	for i, header := range cleaned[0] {
		header = strings.TrimSpace(header)
		if header == "" {
			header = fmt.Sprintf("Kolom %d", i+1)
		}
		if n, ok := used[header]; ok {
			used[header] = n + 1
			header = fmt.Sprintf("%s %d", header, n+1)
		} else {
			used[header] = 1
		}
		headers[i] = header
	}

	columns := make([]models.Column, maxCols)
	keys := map[string]int{}
	for i, header := range headers {
		key := slugify(header)
		if key == "" {
			key = fmt.Sprintf("kolom_%d", i+1)
		}
		if n, ok := keys[key]; ok {
			keys[key] = n + 1
			key = fmt.Sprintf("%s_%d", key, n+1)
		} else {
			keys[key] = 1
		}
		columns[i] = models.Column{Key: key, Label: header}
	}

	dataRows := make([][]string, 0, len(cleaned)-1)
	dataRows = append(dataRows, cleaned[1:]...)
	return models.TableContent{Headers: headers, Columns: columns, Rows: dataRows}
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

// ---------- DOCX ----------

func parseDOCXTableRows(data []byte) ([][][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka arsip docx: %w", err)
	}

	var doc []byte
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		doc, err = io.ReadAll(io.LimitReader(rc, maxTemplateEntryBytes))
		rc.Close()
		if err != nil {
			return nil, err
		}
		break
	}
	if doc == nil {
		return nil, fmt.Errorf("berkas docx tidak memiliki word/document.xml")
	}

	return parseOOXMLTableRows(doc), nil
}

func parseOOXMLTableRows(doc []byte) [][][]string {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.Strict = false

	var (
		tables  [][][]string
		inBody  bool
		inTable bool
		rows    [][]string
		row     []string
		inCell  bool
		cell    strings.Builder
	)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if name == "body" {
				inBody = true
				continue
			}
			if !inBody {
				continue
			}
			switch name {
			case "tbl":
				if !inTable {
					inTable = true
					rows = nil
				}
			case "tr":
				if inTable {
					row = nil
				}
			case "tc":
				if inTable {
					inCell = true
					cell.Reset()
				}
			case "tab", "br":
				if inCell {
					cell.WriteString(" ")
				}
			}
		case xml.EndElement:
			name := t.Name.Local
			if name == "body" {
				inBody = false
				continue
			}
			if !inBody {
				continue
			}
			switch name {
			case "tbl":
				if inTable {
					if len(rows) > 0 {
						tables = append(tables, rows)
					}
					inTable = false
				}
			case "tr":
				if inTable {
					rows = append(rows, row)
				}
			case "tc":
				if inCell {
					row = append(row, strings.TrimSpace(cell.String()))
					inCell = false
				}
			}
		case xml.CharData:
			if inCell {
				cell.Write(t)
			}
		}
	}

	return tables
}

// ---------- IDML ----------

func parseIDMLTableRows(data []byte) ([][][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka arsip idml: %w", err)
	}

	stories := make([]*zip.File, 0)
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "Stories/") && strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			stories = append(stories, f)
		}
	}
	if len(stories) == 0 {
		return nil, fmt.Errorf("berkas idml tidak memiliki story XML")
	}
	sort.Slice(stories, func(i, j int) bool { return stories[i].Name < stories[j].Name })

	tables := make([][][]string, 0)
	for _, f := range stories {
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxTemplateEntryBytes))
		rc.Close()
		if err != nil {
			continue
		}
		tables = append(tables, parseIDMLStoryTables(raw)...)
	}
	return tables, nil
}

type idmlCell struct {
	row, col         int
	rowSpan, colSpan int
	text             string
}

func parseIDMLStoryTables(raw []byte) [][][]string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false

	var (
		tables     [][][]string
		inTable    bool
		inCell     bool
		inContent  bool
		cell       strings.Builder
		cellAttrs  map[string]string
		cells      []idmlCell
		currentRow int
		rowCounter int
		nextCol    int
	)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Table":
				if !inTable {
					inTable = true
					cells = nil
					currentRow = 0
					rowCounter = 0
					nextCol = 0
				}
			case "Row":
				if inTable {
					nextCol = 0
					if name, ok := xmlAttr(t, "Name"); ok {
						if n, err := strconv.Atoi(strings.TrimSpace(name)); err == nil {
							currentRow = n
							rowCounter = n + 1
							continue
						}
					}
					currentRow = rowCounter
					rowCounter++
				}
			case "Cell":
				if inTable {
					inCell = true
					cell.Reset()
					cellAttrs = attrMap(t)
				}
			case "Content":
				if inCell {
					inContent = true
				}
			case "Br":
				if inCell {
					cell.WriteString(" ")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Table":
				if inTable {
					if grid := idmlCellsToRows(cells); len(grid) > 0 {
						tables = append(tables, grid)
					}
					inTable = false
				}
			case "Cell":
				if inCell {
					row, col := -1, -1
					if name, ok := cellAttrs["Name"]; ok {
						parts := strings.Split(strings.TrimSpace(name), ":")
						if len(parts) == 2 {
							if c, err := strconv.Atoi(parts[0]); err == nil {
								col = c
							}
							if r, err := strconv.Atoi(parts[1]); err == nil {
								row = r
							}
						}
					}
					if row < 0 || col < 0 {
						row, col = currentRow, nextCol
					}
					rowSpan := intAttr(cellAttrs, "RowSpan", 1)
					colSpan := intAttr(cellAttrs, "ColumnSpan", 1)
					if rowSpan < 1 {
						rowSpan = 1
					}
					if colSpan < 1 {
						colSpan = 1
					}
					cells = append(cells, idmlCell{
						row: row, col: col,
						rowSpan: rowSpan, colSpan: colSpan,
						text: strings.TrimSpace(cell.String()),
					})
					if _, ok := cellAttrs["Name"]; !ok {
						nextCol = col + colSpan
					}
					inCell = false
					inContent = false
				}
			case "Content":
				inContent = false
			}
		case xml.CharData:
			if inCell && inContent {
				cell.Write(t)
			}
		}
	}

	return tables
}

func xmlAttr(element xml.StartElement, name string) (string, bool) {
	for _, attr := range element.Attr {
		if attr.Name.Local == name {
			return attr.Value, true
		}
	}
	return "", false
}

func attrMap(element xml.StartElement) map[string]string {
	attrs := make(map[string]string, len(element.Attr))
	for _, attr := range element.Attr {
		attrs[attr.Name.Local] = attr.Value
	}
	return attrs
}

func intAttr(attrs map[string]string, name string, fallback int) int {
	value, ok := attrs[name]
	if !ok {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return n
}

// idmlCellsToRows places cells into a rectangular grid using their Name
// attribute ("column:row") and expands merged cells across their span.
func idmlCellsToRows(cells []idmlCell) [][]string {
	if len(cells) == 0 {
		return nil
	}
	maxRow, maxCol := -1, -1
	for _, c := range cells {
		if end := c.row + c.rowSpan - 1; end > maxRow {
			maxRow = end
		}
		if end := c.col + c.colSpan - 1; end > maxCol {
			maxCol = end
		}
	}
	if maxRow < 0 || maxCol < 0 {
		return nil
	}

	grid := make([][]string, maxRow+1)
	for i := range grid {
		grid[i] = make([]string, maxCol+1)
	}
	for _, c := range cells {
		for r := c.row; r < c.row+c.rowSpan && r <= maxRow; r++ {
			for col := c.col; col < c.col+c.colSpan && col <= maxCol; col++ {
				if grid[r][col] == "" {
					grid[r][col] = c.text
				}
			}
		}
	}
	return grid
}

// ---------- INDD ----------

const inddConvertTimeout = 2 * time.Minute

// parseINDDTableRows converts a binary InDesign document to IDML with the
// optional `indd` helper, then reads the tables from the generated package.
func parseINDDTableRows(data []byte) ([][][]string, error) {
	converter := resolveINDDConverter()
	if converter == "" {
		return nil, fmt.Errorf("dokumen .indd memerlukan konverter indd; pasang binary indd atau set INDD_CONVERTER")
	}

	dir, err := os.MkdirTemp("", "publikasi-indd-*")
	if err != nil {
		return nil, fmt.Errorf("siapkan konversi .indd: %w", err)
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "input.indd")
	output := filepath.Join(dir, "output.idml")
	if err := os.WriteFile(input, data, 0o600); err != nil {
		return nil, fmt.Errorf("tulis .indd sementara: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), inddConvertTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, converter, "convert", input, output)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("konversi .indd melebihi batas waktu")
		}
		message := strings.TrimSpace(string(out))
		if len(message) > 300 {
			message = message[:300] + "…"
		}
		if message != "" {
			return nil, fmt.Errorf("konversi .indd gagal: %v (%s)", err, message)
		}
		return nil, fmt.Errorf("konversi .indd gagal: %v", err)
	}

	idml, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("baca hasil konversi .indd: %w", err)
	}
	rows, err := parseIDMLTableRows(idml)
	if err != nil {
		return nil, fmt.Errorf("baca tabel dari hasil konversi .indd: %w", err)
	}
	return rows, nil
}

// resolveINDDConverter locates the external indd -> idml converter. It checks
// INDD_CONVERTER, files next to the server binary, and finally PATH.
func resolveINDDConverter() string {
	if value := strings.TrimSpace(os.Getenv("INDD_CONVERTER")); value != "" {
		if info, err := os.Stat(value); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(value); err == nil {
				return abs
			}
			return value
		}
		if path, err := exec.LookPath(value); err == nil {
			return path
		}
	}

	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(base, "indd"),
			filepath.Join(base, "bin", "indd"),
			filepath.Join(base, "..", "bin", "indd"),
		} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(candidate); err == nil {
					return abs
				}
				return candidate
			}
		}
	}

	if path, err := exec.LookPath("indd"); err == nil {
		return path
	}
	return ""
}

// ---------- XLSX ----------

func parseXLSXTableRows(data []byte) ([][][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("buka file Excel: %w", err)
	}
	sheets := f.GetSheetList()
	f.Close()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("workbook tidak memiliki sheet")
	}

	tables := make([][][]string, 0, len(sheets))
	for _, sheet := range sheets {
		parsed, err := ParseXLSX(bytes.NewReader(data), sheet)
		if err != nil {
			continue
		}
		rows := make([][]string, 0, len(parsed.Content.Rows)+1)
		rows = append(rows, parsed.Content.Headers)
		rows = append(rows, parsed.Content.Rows...)
		if len(rows) > 0 {
			tables = append(tables, rows)
		}
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("tidak ada sheet yang dapat dibaca")
	}
	return tables, nil
}

// ---------- ZIP ----------

func parseZipTemplateTables(base string, data []byte) ([]ExtractedTable, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka arsip zip: %w", err)
	}

	out := make([]ExtractedTable, 0)
	supported := 0
	for _, f := range zr.File {
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".docx" && ext != ".idml" && ext != ".indd" && ext != ".xlsx" {
			continue
		}
		supported++

		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxTemplateEntryBytes))
		rc.Close()
		if err != nil {
			continue
		}

		tables, err := ParseTemplateTables(f.Name, raw)
		if err != nil {
			continue
		}
		entryBase := strings.TrimSuffix(filepath.Base(f.Name), filepath.Ext(f.Name))
		prefix := truncateRunes(strings.TrimSpace(base+" · "+entryBase), 120)
		for _, table := range tables {
			table.Name = truncateRunes(prefix+" · "+table.Name, 150)
			out = append(out, table)
		}
	}

	if len(out) == 0 {
		if supported == 0 {
			return nil, fmt.Errorf("arsip tidak berisi template .docx, .idml, .indd, atau .xlsx")
		}
		return nil, fmt.Errorf("tidak ada tabel yang dapat dibaca dari arsip")
	}
	return out, nil
}
