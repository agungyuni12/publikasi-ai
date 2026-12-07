package service

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestRewriteIDMLLinksSanitizesControlCharacters(t *testing.T) {
	var input bytes.Buffer
	zw := zip.NewWriter(&input)
	writer, err := zw.Create("Stories/Story_u1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("<Story><Content>A\x0bB</Content></Story>")); err != nil {
		t.Fatal(err)
	}
	writer, err = zw.Create("designmap.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("<designmap/>")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	output, _, err := rewriteIDMLLinks(input.Bytes(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(output), int64(len(output)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range zr.File {
		if file.Name != "Stories/Story_u1.xml" {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(data, []byte{0x0b}) {
			t.Fatalf("control character was not removed: %q", data)
		}
		if !bytes.Contains(data, []byte("A B")) {
			t.Fatalf("expected space replacement, got %q", data)
		}
	}
}
