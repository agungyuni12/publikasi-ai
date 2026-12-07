package service

import (
	"strings"
	"testing"

	"publikasi-ai/internal/models"
)

func TestRewriteTableCellsSkipsSpacers(t *testing.T) {
	block := `<Table Self="t" BodyRowCount="2" ColumnCount="2">` +
		`<Column Name="0" SingleColumnWidth="96"/>` +
		`<Column Name="1" SingleColumnWidth="3"/>` +
		`<Row Name="0" SingleRowHeight="20"/>` +
		`<Row Name="1" SingleRowHeight="4.25" AutoGrow="false"/>` +
		`<Cell Name="0:0"><ParagraphStyleRange><CharacterStyleRange><Content>old</Content></CharacterStyleRange></ParagraphStyleRange></Cell>` +
		`<Cell Name="1:0"><ParagraphStyleRange><CharacterStyleRange><Content>old</Content></CharacterStyleRange></ParagraphStyleRange></Cell>` +
		`<Cell Name="0:1"><ParagraphStyleRange><CharacterStyleRange><Content>old</Content></CharacterStyleRange></ParagraphStyleRange></Cell>` +
		`</Table>`
	content := models.TableContent{
		Headers: []string{"A", "B"},
		Rows:    [][]string{{"x", "y"}, {"z", "w"}},
	}
	result := rewriteTableCells(block, content)
	if !strings.Contains(result, "<Content>A</Content>") {
		t.Fatalf("normal cell was not rewritten: %s", result)
	}
	if strings.Count(result, "<Content>old</Content>") != 2 {
		t.Fatalf("spacer cells should be left untouched: %s", result)
	}
}
