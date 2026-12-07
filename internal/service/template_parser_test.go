package service

import (
	"archive/zip"
	"bytes"
	"path/filepath"
	"testing"
)

func buildZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestParseTemplateTablesDOCX(t *testing.T) {
	document := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>Pendahuluan</w:t></w:r></w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Kecamatan</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Jumlah Penduduk</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Dompu</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>56.000</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`
	data := buildZip(t, map[string]string{"word/document.xml": document})

	tables, err := ParseTemplateTables("Laporan.docx", data)
	if err != nil {
		t.Fatalf("parse docx: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	got := tables[0].Content
	if len(got.Headers) != 2 || got.Headers[0] != "Kecamatan" || got.Headers[1] != "Jumlah Penduduk" {
		t.Fatalf("unexpected headers: %#v", got.Headers)
	}
	if len(got.Rows) != 1 || got.Rows[0][0] != "Dompu" || got.Rows[0][1] != "56.000" {
		t.Fatalf("unexpected rows: %#v", got.Rows)
	}
	if len(got.Columns) != 2 || got.Columns[0].Key != "kecamatan" {
		t.Fatalf("unexpected columns: %#v", got.Columns)
	}
}

func TestParseTemplateTablesIDML(t *testing.T) {
	story := `<?xml version="1.0" encoding="UTF-8"?>
<idPkg:Story xmlns:idPkg="http://ns.adobe.com/AdobeInDesign/idml/1.0/packaging">
  <Story>
    <Table>
      <Row>
        <Cell><Content>Kecamatan</Content></Cell>
        <Cell><Content>Luas</Content></Cell>
      </Row>
      <Row>
        <Cell><Content>Dompu</Content></Cell>
        <Cell><Content>2.300</Content></Cell>
      </Row>
    </Table>
  </Story>
</idPkg:Story>`
	data := buildZip(t, map[string]string{"Stories/Story_1.xml": story})

	tables, err := ParseTemplateTables("Bab01.idml", data)
	if err != nil {
		t.Fatalf("parse idml: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	got := tables[0].Content
	if len(got.Headers) != 2 || got.Headers[1] != "Luas" {
		t.Fatalf("unexpected headers: %#v", got.Headers)
	}
	if len(got.Rows) != 1 || got.Rows[0][1] != "2.300" {
		t.Fatalf("unexpected rows: %#v", got.Rows)
	}
}

func TestParseTemplateTablesIDMLNamedCells(t *testing.T) {
	story := `<?xml version="1.0" encoding="UTF-8"?>
<idPkg:Story xmlns:idPkg="http://ns.adobe.com/AdobeInDesign/idml/1.0/packaging">
  <Story>
    <Table HeaderRowCount="1" BodyRowCount="1" ColumnCount="2">
      <Row Name="0" />
      <Row Name="1" />
      <Cell Name="0:0"><Content>Kecamatan</Content></Cell>
      <Cell Name="1:0"><Content>Luas</Content></Cell>
      <Cell Name="0:1"><Content>Dompu</Content></Cell>
      <Cell Name="1:1"><Content>2.300</Content></Cell>
    </Table>
  </Story>
</idPkg:Story>`
	data := buildZip(t, map[string]string{"Stories/Story_1.xml": story})

	tables, err := ParseTemplateTables("Bab01.idml", data)
	if err != nil {
		t.Fatalf("parse idml: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	got := tables[0].Content
	if len(got.Headers) != 2 || got.Headers[0] != "Kecamatan" || got.Headers[1] != "Luas" {
		t.Fatalf("unexpected headers: %#v", got.Headers)
	}
	if len(got.Rows) != 1 || got.Rows[0][0] != "Dompu" || got.Rows[0][1] != "2.300" {
		t.Fatalf("unexpected rows: %#v", got.Rows)
	}
}

func TestParseTemplateTablesINDDNeedsConverter(t *testing.T) {
	t.Setenv("INDD_CONVERTER", filepath.Join(t.TempDir(), "missing-indd"))
	t.Setenv("PATH", t.TempDir())
	if _, err := ParseTemplateTables("Bab01.indd", []byte("binary")); err == nil {
		t.Fatal("expected .indd conversion to fail without a converter")
	}
}
