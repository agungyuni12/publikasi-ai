package service

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"

	"publikasi-ai/internal/models"
)

// TemplateMetaSheet is a hidden sheet that maps downloaded sheets back to the
// table they came from. It lets a multi-sheet upload update the right tables
// even when Excel renames a sheet.
const TemplateMetaSheet = "__meta"

var tableSheetLabelRe = regexp.MustCompile(`(?i)tabel\s+([0-9][0-9A-Za-z._-]*)`)

// tableSheetLabel keeps only the table number so a sheet is named "Tabel 2"
// instead of the full publication title.
func TableSheetLabel(title string) string { return tableSheetLabel(title) }

func tableSheetLabel(title string) string {
	matches := tableSheetLabelRe.FindAllStringSubmatch(title, -1)
	if len(matches) > 0 {
		number := strings.TrimRight(matches[len(matches)-1][1], "._-")
		if number != "" {
			return "Tabel " + number
		}
	}
	parts := strings.FieldsFunc(title, func(r rune) bool {
		return r == '·' || r == '�' || r == '|' || r == ':' || r == '/'
	})
	if len(parts) > 0 {
		if candidate := strings.TrimSpace(parts[len(parts)-1]); candidate != "" {
			return candidate
		}
	}
	return strings.TrimSpace(title)
}

type WorkbookTable struct {
	TableID string
	Title   string
	Content models.TableContent
}

// BuildTableWorkbook creates a workbook with one sheet per table. A hidden
// "__meta" sheet stores the table ID for each sheet.
func BuildTableWorkbook(tables []WorkbookTable) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	defaultSheet := f.GetSheetName(0)
	used := make(map[string]bool)
	metaRows := [][]string{{"sheet_name", "table_id", "title"}}
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#3F342B"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F4C79B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}

	for index, table := range tables {
		name := uniqueSheetName(tableSheetLabel(table.Title), index, used)
		if index == 0 {
			if err := f.SetSheetName(defaultSheet, name); err != nil {
				return nil, err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return nil, err
		}

		headers := table.Content.Headers
		if len(headers) == 0 {
			headers = []string{"Kolom 1"}
		}
		for column, header := range headers {
			cell, _ := excelize.CoordinatesToCellName(column+1, 1)
			_ = f.SetCellValue(name, cell, header)
		}
		for rowIndex, row := range table.Content.Rows {
			for column, value := range row {
				if column >= len(headers) {
					break
				}
				cell, _ := excelize.CoordinatesToCellName(column+1, rowIndex+2)
				_ = f.SetCellValue(name, cell, value)
			}
		}

		lastCol, _ := excelize.ColumnNumberToName(len(headers))
		_ = f.SetCellStyle(name, "A1", lastCol+"1", headerStyle)
		_ = f.SetPanes(name, &excelize.Panes{
			Freeze:      true,
			YSplit:      1,
			TopLeftCell: "A2",
			ActivePane:  "bottomLeft",
			Selection:   []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}},
		})
		for column := 1; column <= len(headers); column++ {
			colName, _ := excelize.ColumnNumberToName(column)
			width := 18.0
			if column <= len(headers) {
				width = float64(len([]rune(headers[column-1]))) + 6
				if width < 14 {
					width = 14
				}
				if width > 42 {
					width = 42
				}
			}
			_ = f.SetColWidth(name, colName, colName, width)
		}

		metaRows = append(metaRows, []string{name, table.TableID, table.Title})
	}

	if _, err := f.NewSheet(TemplateMetaSheet); err != nil {
		return nil, err
	}
	for rowIndex, row := range metaRows {
		for column, value := range row {
			cell, _ := excelize.CoordinatesToCellName(column+1, rowIndex+1)
			_ = f.SetCellValue(TemplateMetaSheet, cell, value)
		}
	}
	_ = f.SetSheetVisible(TemplateMetaSheet, false)
	f.SetActiveSheet(0)

	var buffer bytes.Buffer
	if err := f.Write(&buffer); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func uniqueSheetName(title string, index int, used map[string]bool) string {
	replacer := strings.NewReplacer("\\", " ", "/", " ", "?", " ", "*", " ", "[", "(", "]", " ", ":", " ")
	name := strings.Join(strings.Fields(replacer.Replace(strings.TrimSpace(title))), " ")
	if name == "" {
		name = fmt.Sprintf("Tabel %d", index+1)
	}
	if strings.EqualFold(name, "History") {
		name = "Tabel History"
	}
	if strings.EqualFold(name, TemplateMetaSheet) {
		name = "Tabel Meta"
	}
	name = truncateRunes(name, 31)
	base := name
	for suffix := 2; used[strings.ToLower(name)]; suffix++ {
		tail := fmt.Sprintf(" (%d)", suffix)
		name = truncateRunes(base, 31-len([]rune(tail))) + tail
	}
	used[strings.ToLower(name)] = true
	return name
}
