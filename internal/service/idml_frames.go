package service

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"publikasi-ai/internal/models"
)

type TextFrameInfo struct {
	Page  int
	X     float64
	Y     float64
	W     float64
	H     float64
	Story string
}

var textFrameBlockRe = regexp.MustCompile(`(?s)<TextFrame\b([^>]*)>(.*?)</TextFrame>`)
var parentStoryRe = regexp.MustCompile(`ParentStory="([^"]*)"`)

// ExtractTextFrames lists content text frames with their page-relative boxes.
func ExtractTextFrames(data []byte) ([]TextFrameInfo, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka IDML: %w", err)
	}
	type spreadFile struct {
		name string
		text string
	}
	spreads := make([]spreadFile, 0)
	for _, file := range zr.File {
		if !strings.HasPrefix(file.Name, "Spreads/") || !strings.HasSuffix(strings.ToLower(file.Name), ".xml") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
		rc.Close()
		if err != nil {
			return nil, err
		}
		spreads = append(spreads, spreadFile{name: file.Name, text: string(raw)})
	}
	sort.Slice(spreads, func(i, j int) bool { return spreads[i].name < spreads[j].name })

	pages := make([]pageCenter, 0)
	spreadPages := make(map[string][]pageCenter, len(spreads))
	for _, spread := range spreads {
		parsed := parsePageCenters(spread.text)
		for index := range parsed {
			parsed[index].index = len(pages)
			pages = append(pages, parsed[index])
		}
		spreadPages[spread.name] = parsed
	}

	frames := make([]TextFrameInfo, 0)
	for _, spread := range spreads {
		for _, block := range textFrameBlockRe.FindAllStringSubmatch(spread.text, -1) {
			if len(block) < 3 {
				continue
			}
			attrs := block[1]
			body := block[2]
			story := ""
			if m := parentStoryRe.FindStringSubmatch(attrs); len(m) == 2 {
				story = m[1]
			}
			if story == "" {
				continue
			}
			width, height := graphicBounds(body)
			left, top := graphicBoundsOrigin(body)
			pathFrame := false
			if width <= 1 || height <= 1 {
				if pathLeft, pathTop, pathWidth, pathHeight, ok := pathGeometryBounds(body); ok {
					left, top, width, height = pathLeft, pathTop, pathWidth, pathHeight
					pathFrame = true
				}
			}
			if width <= 1 || height <= 1 {
				continue
			}
			page := pageForItem(attrs, body, spreadPages[spread.name])
			if page < 0 || page >= len(pages) {
				continue
			}
			pageW, pageH := 419.5276, 595.2756
			if pages[page].width > 0 && pages[page].height > 0 {
				pageW = pages[page].width
				pageH = pages[page].height
			}
			e, f := 0.0, 0.0
			if m := itemTransformRe.FindStringSubmatch(attrs); len(m) == 2 {
				values := strings.Fields(m[1])
				if len(values) == 6 {
					e, _ = strconv.ParseFloat(values[4], 64)
					f, _ = strconv.ParseFloat(values[5], 64)
				}
			}
			x := e + left + pageW/2
			if pathFrame {
				x = e + left
			}
			frames = append(frames, TextFrameInfo{
				Page:  page,
				X:     x,
				Y:     f + top + pageH/2,
				W:     width,
				H:     height,
				Story: story,
			})
		}
	}
	return frames, nil
}

// TemplateTextFrames extracts text frames from one template.
func (r *PreviewRenderer) TemplateTextFrames(ctx context.Context, tpl models.Template) ([]TextFrameInfo, error) {
	ext := strings.ToLower(filepath.Ext(tpl.FileName))
	if ext != ".indd" && ext != ".idml" {
		return []TextFrameInfo{}, nil
	}
	tempDir, err := os.MkdirTemp("", "publikasi-frames-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	idml, _, err := r.loadTemplateIDML(ctx, tpl, tempDir, 0, resolveINDDConverter())
	if err != nil {
		return nil, err
	}
	return ExtractTextFrames(idml)
}
