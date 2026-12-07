package service

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// IDMLBlock is an editable prose paragraph inside a template story.
type IDMLBlock struct {
	Key     string `json:"block_key"`
	StoryID string `json:"story_id"`
	Index   int    `json:"index"`
	Text    string `json:"text"`
}

var characterStyleOpenRe = regexp.MustCompile(`<CharacterStyleRange\b[^>]*>`)

// ExtractIDMLBlocks returns the non-table paragraphs of an IDML package, in
// stable story:paragraph order.
func ExtractIDMLBlocks(data []byte) ([]IDMLBlock, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka IDML: %w", err)
	}

	stories := make([]*zip.File, 0)
	for _, file := range zr.File {
		if strings.HasPrefix(file.Name, "Stories/") && strings.HasSuffix(strings.ToLower(file.Name), ".xml") {
			stories = append(stories, file)
		}
	}
	sort.Slice(stories, func(i, j int) bool { return stories[i].Name < stories[j].Name })

	blocks := make([]IDMLBlock, 0)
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
		blocks = append(blocks, extractStoryBlocks(raw, storyIDFromName(file.Name))...)
	}
	return blocks, nil
}

func extractStoryBlocks(raw []byte, fallbackStoryID string) []IDMLBlock {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false

	storyID := fallbackStoryID
	tableDepth := 0
	paragraphIndex := 0
	inParagraph := false
	inContent := false
	var text strings.Builder
	blocks := make([]IDMLBlock, 0)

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
			case "Story":
				if id, ok := xmlAttr(t, "Self"); ok && id != "" {
					storyID = id
				}
			case "Table":
				tableDepth++
			case "ParagraphStyleRange":
				if tableDepth == 0 {
					paragraphIndex++
					inParagraph = true
					text.Reset()
				}
			case "Content":
				if inParagraph {
					inContent = true
				}
			case "Br":
				if inParagraph {
					text.WriteString("\n")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Table":
				if tableDepth > 0 {
					tableDepth--
				}
			case "ParagraphStyleRange":
				if inParagraph && tableDepth == 0 {
					value := strings.TrimSpace(text.String())
					if value != "" {
						blocks = append(blocks, IDMLBlock{
							Key:     blockKey(storyID, paragraphIndex),
							StoryID: storyID,
							Index:   paragraphIndex,
							Text:    value,
						})
					}
					inParagraph = false
					inContent = false
				}
			case "Content":
				inContent = false
			}
		case xml.CharData:
			if inParagraph && inContent {
				text.Write(t)
			}
		}
	}
	return blocks
}

// ApplyIDMLOverrides rewrites paragraph text in story XML while keeping the
// paragraph and first character style of each edited block.
func ApplyIDMLOverrides(data []byte, overrides map[string]string) ([]byte, error) {
	if len(overrides) == 0 {
		return data, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka IDML: %w", err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range zr.File {
		rc, err := entry.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return nil, err
		}

		if strings.HasPrefix(entry.Name, "Stories/") && strings.HasSuffix(strings.ToLower(entry.Name), ".xml") {
			content = applyStoryOverrides(content, overrides, storyIDFromName(entry.Name))
		}

		writer, err := zw.Create(entry.Name)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(content); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type paragraphReplacement struct {
	start int
	end   int
	inner string
}

func applyStoryOverrides(raw []byte, overrides map[string]string, fallbackStoryID string) []byte {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false

	storyID := fallbackStoryID
	tableDepth := 0
	paragraphIndex := 0
	pending := false
	innerStart := 0
	replacements := make([]paragraphReplacement, 0)

	for {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		after := dec.InputOffset()

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Story":
				if id, ok := xmlAttr(t, "Self"); ok && id != "" {
					storyID = id
				}
			case "Table":
				tableDepth++
			case "ParagraphStyleRange":
				if tableDepth == 0 {
					paragraphIndex++
					key := blockKey(storyID, paragraphIndex)
					if _, ok := overrides[key]; ok {
						pending = true
						innerStart = int(after)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Table":
				if tableDepth > 0 {
					tableDepth--
				}
			case "ParagraphStyleRange":
				if pending && tableDepth == 0 {
					key := blockKey(storyID, paragraphIndex)
					innerEnd := int(before)
					if text, ok := overrides[key]; ok && innerStart < innerEnd {
						originalInner := raw[innerStart:innerEnd]
						replacements = append(replacements, paragraphReplacement{
							start: innerStart,
							end:   innerEnd,
							inner: buildParagraphInner(originalInner, text),
						})
					}
					pending = false
				}
			}
		}
	}

	if len(replacements) == 0 {
		return raw
	}
	// Apply from the end so earlier offsets stay valid.
	result := append([]byte(nil), raw...)
	for i := len(replacements) - 1; i >= 0; i-- {
		replacement := replacements[i]
		if replacement.start < 0 || replacement.end > len(result) || replacement.start > replacement.end {
			continue
		}
		next := make([]byte, 0, len(result)-replacement.end+replacement.start+len(replacement.inner))
		next = append(next, result[:replacement.start]...)
		next = append(next, replacement.inner...)
		next = append(next, result[replacement.end:]...)
		result = next
	}
	return result
}

func buildParagraphInner(originalInner []byte, text string) string {
	characterOpen := `<CharacterStyleRange>`
	if match := characterStyleOpenRe.Find(originalInner); match != nil {
		characterOpen = normalizeOpenTag(string(match))
	}

	var b strings.Builder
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
	return b.String()
}

func normalizeOpenTag(tag string) string {
	tag = strings.TrimSpace(tag)
	if strings.HasSuffix(tag, "/>") {
		return strings.TrimSuffix(tag, "/>") + ">"
	}
	return tag
}

func escapeXMLText(value string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(sanitizeXMLText(value)))
	return buf.String()
}

// sanitizeXMLText replaces characters that are illegal in XML 1.0. Excel cells
// and pasted text can contain control characters (for example 0x0B) that make
// coreidml reject the whole story as malformed XML.
// SanitizeXMLText removes characters that cannot be represented in XML 1.0.
func SanitizeXMLText(value string) string { return sanitizeXMLText(value) }

func sanitizeXMLText(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		valid := r == '\t' || r == '\n' || r == '\r' ||
			(r >= 0x20 && r <= 0xD7FF) ||
			(r >= 0xE000 && r <= 0xFFFD) ||
			(r >= 0x10000 && r <= 0x10FFFF)
		if valid {
			builder.WriteRune(r)
		} else {
			builder.WriteRune(' ')
		}
	}
	return builder.String()
}

func blockKey(storyID string, index int) string {
	return storyID + ":" + strconv.Itoa(index)
}

func storyIDFromName(name string) string {
	base := filepath.Base(name)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
