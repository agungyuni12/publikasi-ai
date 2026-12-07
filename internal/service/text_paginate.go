package service

import (
	"os"
	"strings"

	"github.com/go-pdf/fpdf"
)

// NormalizeBlockText turns escaped line breaks copied from AI output into real
// paragraphs so the template does not treat every wrapped line as a new
// numbered paragraph.
func NormalizeBlockText(text string) string {
	text = sanitizeXMLText(text)
	text = strings.ReplaceAll(text, "\\n", "\n")
	text = strings.ReplaceAll(text, "\u2028", "\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for strings.Contains(text, "\n\n") {
		text = strings.ReplaceAll(text, "\n\n", "\n")
	}
	return strings.Trim(text, "\n")
}

// PaginateText splits text into chunks that fit a text frame using the same
// rough metrics as the extra-page renderer (Arial/Helvetica 10pt, 13.5pt leading).
func PaginateText(text string, frameW, frameH float64) []string {
	text = NormalizeBlockText(text)
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: 419.5276, Ht: 595.2756}})
	fontName := "Helvetica"
	if fontPath := extraFontPath(); fontPath != "" {
		if data, err := os.ReadFile(fontPath); err == nil {
			pdf.AddUTF8FontFromBytes("body", "", data)
			if pdf.Error() == nil {
				fontName = "body"
			} else {
				pdf.SetError(nil)
			}
		}
	}
	pdf.SetFont(fontName, "", 10)

	if frameW < 60 {
		frameW = 60
	}
	const lineHeight = 13.5
	maxLines := int(frameH / lineHeight)
	if maxLines < 1 {
		maxLines = 1
	}

	type pagLine struct {
		text string
		para int
	}
	lines := make([]pagLine, 0)
	for paraIndex, paragraph := range strings.Split(text, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			lines = append(lines, pagLine{text: "", para: paraIndex})
			continue
		}
		for _, line := range pdf.SplitText(paragraph, frameW) {
			lines = append(lines, pagLine{text: line, para: paraIndex})
		}
	}
	if len(lines) == 0 {
		return []string{""}
	}

	chunks := make([]string, 0, (len(lines)+maxLines-1)/maxLines)
	for start := 0; start < len(lines); start += maxLines {
		end := start + maxLines
		if end > len(lines) {
			end = len(lines)
		}
		var builder strings.Builder
		previousPara := -1
		for _, line := range lines[start:end] {
			if previousPara != -1 {
				if line.para != previousPara {
					builder.WriteString("\n")
				} else if builder.Len() > 0 && !strings.HasSuffix(builder.String(), "\n") {
					builder.WriteString(" ")
				}
			}
			builder.WriteString(line.text)
			previousPara = line.para
		}
		chunks = append(chunks, strings.TrimSpace(builder.String()))
	}
	return chunks
}
