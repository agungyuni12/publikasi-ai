package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ImageSlot struct {
	Key        string  `json:"image_key"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Width      float64 `json:"width,omitempty"`
	Height     float64 `json:"height,omitempty"`
	Page       int     `json:"page"`
	PreviewURL string  `json:"preview_url,omitempty"`
}

// ExtractImageSlots lists linked images inside a template's spreads.
func ExtractImageSlots(data []byte) ([]ImageSlot, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("buka IDML: %w", err)
	}

	spreadText := make(map[string]string)
	spreadNames := make([]string, 0)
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
		spreadText[file.Name] = string(raw)
		spreadNames = append(spreadNames, file.Name)
	}
	sort.Strings(spreadNames)
	globalPages := make([]pageCenter, 0)
	spreadPages := make(map[string][]pageCenter, len(spreadNames))
	for _, name := range spreadNames {
		parsed := parsePageCenters(spreadText[name])
		for index := range parsed {
			parsed[index].index = len(globalPages)
			globalPages = append(globalPages, parsed[index])
		}
		spreadPages[name] = parsed
	}

	slots := make([]ImageSlot, 0)
	seen := make(map[string]bool)
	for _, file := range zr.File {
		if !strings.HasPrefix(file.Name, "Spreads/") && !strings.HasPrefix(file.Name, "MasterSpreads/") {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(file.Name), ".xml") {
			continue
		}
		text, ok := spreadText[file.Name]
		if !ok {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			raw, err := io.ReadAll(io.LimitReader(rc, previewMaxEntryBytes))
			rc.Close()
			if err != nil {
				return nil, err
			}
			text = string(raw)
		}
		isMaster := strings.HasPrefix(file.Name, "MasterSpreads/")
		for _, block := range pageItemBlockRe.FindAllStringSubmatch(text, -1) {
			if len(block) < 5 || (block[1] != "Image" && block[1] != "PDF") {
				continue
			}
			self := selfAttrRe.FindStringSubmatch(block[2])
			if len(self) < 2 || seen[self[1]] {
				continue
			}
			link := linkURIRe.FindStringSubmatch(block[3])
			if len(link) < 2 {
				continue
			}
			name := localLinkName(link[1])
			if name == "" {
				if parsed, err := url.Parse(link[1]); err == nil {
					name = filepath.Base(parsed.Path)
				}
			}
			width, height := graphicBounds(block[3])
			page := -1
			if !isMaster {
				page = pageForItem(block[2], block[3], spreadPages[file.Name])
			}
			seen[self[1]] = true
			slots = append(slots, ImageSlot{Key: self[1], Name: name, Kind: block[1], Width: width, Height: height, Page: page})
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].Name < slots[j].Name })
	return slots, nil
}

// ApplyImageOverrides replaces linked images for the given image keys.
func ApplyImageOverrides(data []byte, overrides map[string]string) ([]byte, error) {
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

		if strings.HasSuffix(strings.ToLower(entry.Name), ".xml") &&
			(strings.HasPrefix(entry.Name, "Spreads/") || strings.HasPrefix(entry.Name, "MasterSpreads/")) {
			content = []byte(applyImageOverridesToXML(string(content), overrides))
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

type pageCenter struct {
	name    string
	centerX float64
	width   float64
	height  float64
	index   int
}

var pageTagRe = regexp.MustCompile(`<Page\b([^>]*)>`)
var itemTransformRe = regexp.MustCompile(`ItemTransform="([^"]*)"`)

func parsePageCenters(text string) []pageCenter {
	pages := make([]pageCenter, 0)
	for _, match := range pageTagRe.FindAllStringSubmatch(text, -1) {
		if len(match) < 2 {
			continue
		}
		name := ""
		if m := regexp.MustCompile(`Name="([^"]*)"`).FindStringSubmatch(match[1]); len(m) == 2 {
			name = m[1]
		}
		centerX := 0.0
		if m := itemTransformRe.FindStringSubmatch(match[1]); len(m) == 2 {
			values := strings.Fields(m[1])
			if len(values) == 6 {
				centerX, _ = strconv.ParseFloat(values[4], 64)
			}
		}
		width, height := 419.5276, 595.2756
		if m := regexp.MustCompile(`GeometricBounds="([^"]*)"`).FindStringSubmatch(match[1]); len(m) == 2 {
			values := strings.Fields(m[1])
			if len(values) == 4 {
				top, _ := strconv.ParseFloat(values[0], 64)
				left, _ := strconv.ParseFloat(values[1], 64)
				bottom, _ := strconv.ParseFloat(values[2], 64)
				right, _ := strconv.ParseFloat(values[3], 64)
				width = right - left
				height = bottom - top
			}
		}
		pages = append(pages, pageCenter{name: name, centerX: centerX, width: width, height: height})
	}
	return pages
}

func pageForItem(attrs, body string, pages []pageCenter) int {
	if len(pages) == 0 {
		return -1
	}
	e := 0.0
	if m := itemTransformRe.FindStringSubmatch(attrs); len(m) == 2 {
		values := strings.Fields(m[1])
		if len(values) == 6 {
			e, _ = strconv.ParseFloat(values[4], 64)
		}
	}
	left, right := 0.0, 0.0
	if m := graphicBoundsTagRe.FindStringSubmatch(body); len(m) == 2 {
		values := make(map[string]float64)
		for _, attr := range graphicAttrRe.FindAllStringSubmatch(m[1], -1) {
			if len(attr) == 3 {
				value, _ := strconv.ParseFloat(attr[2], 64)
				values[attr[1]] = value
			}
		}
		left = values["Left"]
		right = values["Right"]
	} else if pathLeft, _, pathWidth, _, ok := pathGeometryBounds(body); ok {
		left = pathLeft
		right = pathLeft + pathWidth
	}
	center := e + (left+right)/2
	best := -1
	bestDistance := 0.0
	for index, page := range pages {
		distance := center - page.centerX
		if distance < 0 {
			distance = -distance
		}
		if best < 0 || distance < bestDistance {
			best = index
			bestDistance = distance
		}
	}
	if best < 0 {
		return -1
	}
	return pages[best].index
}

var graphicBoundsTagRe = regexp.MustCompile(`<GraphicBounds\b([^>]*)/>`)
var graphicAttrRe = regexp.MustCompile(`(Left|Top|Right|Bottom)="([^"]*)"`)

func graphicBounds(body string) (float64, float64) {
	match := graphicBoundsTagRe.FindStringSubmatch(body)
	if len(match) < 2 {
		return 0, 0
	}
	values := make(map[string]float64)
	for _, attr := range graphicAttrRe.FindAllStringSubmatch(match[1], -1) {
		if len(attr) == 3 {
			value, _ := strconv.ParseFloat(attr[2], 64)
			values[attr[1]] = value
		}
	}
	width := values["Right"] - values["Left"]
	height := values["Bottom"] - values["Top"]
	if width < 0 {
		width = -width
	}
	if height < 0 {
		height = -height
	}
	return width, height
}

var pathAnchorRe = regexp.MustCompile(`<PathPointType Anchor="([^"]*)"`)

func pathGeometryBounds(body string) (left, top, width, height float64, ok bool) {
	anchors := pathAnchorRe.FindAllStringSubmatch(body, -1)
	if len(anchors) < 2 {
		return 0, 0, 0, 0, false
	}
	minX, minY := 0.0, 0.0
	maxX, maxY := 0.0, 0.0
	for index, match := range anchors {
		values := strings.Fields(match[1])
		if len(values) != 2 {
			continue
		}
		x, _ := strconv.ParseFloat(values[0], 64)
		y, _ := strconv.ParseFloat(values[1], 64)
		if index == 0 {
			minX, maxX, minY, maxY = x, x, y, y
			continue
		}
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	return minX, minY, maxX - minX, maxY - minY, true
}

func graphicBoundsOrigin(body string) (left, top float64) {
	match := graphicBoundsTagRe.FindStringSubmatch(body)
	if len(match) < 2 {
		return 0, 0
	}
	values := make(map[string]float64)
	for _, attr := range graphicAttrRe.FindAllStringSubmatch(match[1], -1) {
		if len(attr) == 3 {
			value, _ := strconv.ParseFloat(attr[2], 64)
			values[attr[1]] = value
		}
	}
	return values["Left"], values["Top"]
}

func applyImageOverridesToXML(text string, overrides map[string]string) string {
	return pageItemBlockRe.ReplaceAllStringFunc(text, func(block string) string {
		sub := pageItemBlockRe.FindStringSubmatch(block)
		if len(sub) < 5 || (sub[1] != "Image" && sub[1] != "PDF") {
			return block
		}
		self := selfAttrRe.FindStringSubmatch(sub[2])
		if len(self) < 2 {
			return block
		}
		target, ok := overrides[self[1]]
		if !ok || target == "" {
			return block
		}
		local := (&url.URL{Scheme: "file", Path: target}).String()
		body := linkURIRe.ReplaceAllString(sub[3], `LinkResourceURI="`+local+`"`)
		return "<" + sub[1] + sub[2] + ">" + body + "</" + sub[4] + ">"
	})
}
