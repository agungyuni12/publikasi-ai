package service

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"publikasi-ai/internal/models"
)

func docxFixture(t *testing.T, document string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, err := writer.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(document)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func readFixtureEntry(t *testing.T, data []byte, name string) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		content, _ := io.ReadAll(rc)
		return string(content)
	}
	return ""
}

func TestDOCXBlocksSkipTablesAndApplyOverrides(t *testing.T) {
	document := `<w:document><w:body>` +
		`<w:p><w:r><w:t>Judul</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Paragraf asli</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Sel</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:r><w:t>Penutup</w:t></w:r></w:p>` +
		`</w:body></w:document>`
	data := docxFixture(t, document)
	blocks, err := ExtractDOCXBlocks(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 3 {
		t.Fatalf("expected 3 body blocks, got %d: %#v", len(blocks), blocks)
	}
	edited, err := ApplyDOCXOverrides(data, map[string]string{"docx:1": "Paragraf hasil edit"})
	if err != nil {
		t.Fatal(err)
	}
	body := readFixtureEntry(t, edited, "word/document.xml")
	if !strings.Contains(body, "Paragraf hasil edit") || strings.Contains(body, "Paragraf asli") {
		t.Fatalf("override not applied: %s", body)
	}
}

func TestApplyDOCXTablesKeepsCellAttributes(t *testing.T) {
	document := `<w:document><w:body><w:tbl>` +
		`<w:tr><w:tc w:tcW="1200"><w:tcPr><w:tcW w:w="1200"/></w:tcPr><w:p><w:r><w:t>Lama</w:t></w:r></w:p></w:tc></w:tr>` +
		`</w:tbl></w:body></w:document>`
	data := docxFixture(t, document)
	updated, err := ApplyDOCXTables(data, []models.TableContent{{Headers: []string{"Baru"}}})
	if err != nil {
		t.Fatal(err)
	}
	body := readFixtureEntry(t, updated, "word/document.xml")
	if !strings.Contains(body, "Baru") || strings.Contains(body, ">Lama<") {
		t.Fatalf("table cell not updated: %s", body)
	}
	if !strings.Contains(body, `w:tcW="1200"`) || !strings.Contains(body, "<w:tcPr>") {
		t.Fatalf("cell attributes were dropped: %s", body)
	}
}
