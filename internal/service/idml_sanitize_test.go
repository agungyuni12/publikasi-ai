package service

import (
	"strings"
	"testing"
)

func TestEscapeXMLTextRejectsControlCharacters(t *testing.T) {
	got := escapeXMLText("A\x00B\x0bC\x0cD\tE\nF")
	for _, r := range got {
		if r != '\t' && r != '\n' && r < 0x20 {
			t.Fatalf("escapeXMLText left control character %U in %q", r, got)
		}
	}
	if !strings.Contains(got, "A B C D") {
		t.Fatalf("expected control characters replaced by spaces, got %q", got)
	}
}
