package service

import (
	"context"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"publikasi-ai/internal/models"
)

type pageNumberMark struct {
	Page  int
	Text  string
	XMin  float64
	YMin  float64
	XMax  float64
	YMax  float64
	Align int
}

type pageRef struct {
	Source  int
	Kind    string
	ExtraID string
}

type pageNumberOverlay struct {
	Text      string
	X         float64
	BaselineY float64
	Align     int
	MaskX     float64
	MaskY     float64
	MaskW     float64
	MaskH     float64
	MaskR     float64
	MaskG     float64
	MaskB     float64
	TextR     float64
	TextG     float64
	TextB     float64
}

type renumberEntry struct {
	Text      string
	X         float64
	BaselineY float64
	Align     int
	Mark      pageNumberMark
	MaskR     float64
	MaskG     float64
	MaskB     float64
	TextR     float64
	TextG     float64
	TextB     float64
}

var (
	pageWordRe = regexp.MustCompile(`<word xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="([0-9.]+)" yMax="([0-9.]+)">([^<]*)</word>`)
	pageInfoRe = regexp.MustCompile(`<page width="([0-9.]+)" height="([0-9.]+)">`)
	digitsRe   = regexp.MustCompile(`^[0-9]{1,3}$`)
)

func extractPageNumberMarks(ctx context.Context, pdfPath string, pageW, pageH float64) map[int]pageNumberMark {
	marks := make(map[int]pageNumberMark)
	pdftotext := resolveBinary("PDFTOTEXT_BIN", "pdftotext", "")
	if pdftotext == "" {
		return marks
	}
	output, _, err := runCaptureSplit(ctx, pdftotext, "-bbox-layout", pdfPath, "-")
	if err != nil {
		return marks
	}
	pages := strings.Split(string(output), "<page ")
	pageIndex := -1
	for _, chunk := range pages[1:] {
		info := pageInfoRe.FindStringSubmatch("<page " + chunk)
		if len(info) != 3 {
			continue
		}
		pageIndex++
		w, _ := strconv.ParseFloat(info[1], 64)
		h, _ := strconv.ParseFloat(info[2], 64)
		if w <= 0 {
			w = pageW
		}
		if h <= 0 {
			h = pageH
		}
		header := "<page " + chunk
		if end := strings.Index(header, "</page>"); end >= 0 {
			header = header[:end]
		}
		for _, match := range pageWordRe.FindAllStringSubmatch(header, -1) {
			text := strings.TrimSpace(match[5])
			if !digitsRe.MatchString(text) {
				continue
			}
			xMin, _ := strconv.ParseFloat(match[1], 64)
			yMin, _ := strconv.ParseFloat(match[2], 64)
			xMax, _ := strconv.ParseFloat(match[3], 64)
			yMax, _ := strconv.ParseFloat(match[4], 64)
			if yMin < h*0.85 {
				continue
			}
			left := xMax < w*0.25
			right := xMin > w*0.75
			if !left && !right {
				continue
			}
			align := 1
			if left {
				align = 0
			}
			marks[pageIndex] = pageNumberMark{
				Page:  pageIndex,
				Text:  text,
				XMin:  xMin,
				YMin:  yMin,
				XMax:  xMax,
				YMax:  yMax,
				Align: align,
			}
		}
	}
	return marks
}

func buildPageRefs(templateCount int, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate) []pageRef {
	deleted := make(map[int]bool)
	for _, item := range deletions {
		deleted[item.PageIndex] = true
	}
	refs := make([]pageRef, 0, templateCount+len(extras)+len(duplicates))
	usedExtra := make(map[string]bool)
	for index := 0; index < templateCount; index++ {
		if !deleted[index] {
			refs = append(refs, pageRef{Source: index, Kind: "template"})
		}
		for _, dup := range duplicates {
			if dup.AfterPage == index && dup.SourcePage >= 0 && dup.SourcePage < templateCount {
				refs = append(refs, pageRef{Source: dup.SourcePage, Kind: "duplicate"})
			}
		}
		for _, extra := range extras {
			if extra.AfterPage == index {
				refs = append(refs, pageRef{Source: index, Kind: "extra", ExtraID: extra.ID})
				usedExtra[extra.ID] = true
			}
		}
	}
	for _, extra := range extras {
		if !usedExtra[extra.ID] && (extra.AfterPage < 0 || extra.AfterPage >= templateCount) {
			source := extra.AfterPage
			if source < 0 {
				source = 0
			}
			if source >= templateCount {
				source = templateCount - 1
			}
			refs = append(refs, pageRef{Source: source, Kind: "extra", ExtraID: extra.ID})
			usedExtra[extra.ID] = true
		}
	}
	for _, dup := range duplicates {
		if dup.AfterPage < 0 || dup.AfterPage >= templateCount {
			if dup.SourcePage >= 0 && dup.SourcePage < templateCount {
				refs = append(refs, pageRef{Source: dup.SourcePage, Kind: "duplicate"})
			}
		}
	}
	for _, extra := range extras {
		if !usedExtra[extra.ID] {
			source := extra.AfterPage
			if source < 0 {
				source = 0
			}
			if source >= templateCount {
				source = templateCount - 1
			}
			refs = append(refs, pageRef{Source: source, Kind: "extra", ExtraID: extra.ID})
		}
	}
	return refs
}

func defaultMark(side string, pageW, pageH float64) pageNumberMark {
	mark := pageNumberMark{
		Align: 1,
		XMin:  pageW - 47.14,
		XMax:  pageW - 42.53,
		YMin:  pageH - 37.66,
		YMax:  pageH - 28.66,
	}
	if strings.EqualFold(side, "left") {
		mark.Align = 0
		mark.XMin = 42.52
		mark.XMax = 47.14
	}
	return mark
}

func (r *PreviewRenderer) renumberChapterPDF(ctx context.Context, sourcePDF, composedPDF string, templateCount int, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate, pageW, pageH float64, tempDir string) string {
	gs := resolveBinary("GS_BIN", "gs", "")
	if gs == "" || templateCount <= 0 || composedPDF == "" {
		return composedPDF
	}
	refs := buildPageRefs(templateCount, extras, deletions, duplicates)
	if len(refs) == 0 {
		return composedPDF
	}
	marks := extractPageNumberMarks(ctx, sourcePDF, pageW, pageH)
	firstNum := 0
	numberFound := false
	for pageIndex := 0; pageIndex < templateCount; pageIndex++ {
		mark, ok := marks[pageIndex]
		if !ok {
			continue
		}
		num, err := strconv.Atoi(mark.Text)
		if err != nil {
			continue
		}
		firstNum = num
		numberFound = true
		break
	}
	if !numberFound {
		return composedPDF
	}
	firstPos := -1
	for index, ref := range refs {
		if _, ok := marks[ref.Source]; ok {
			firstPos = index
			break
		}
	}
	if firstPos < 0 {
		return composedPDF
	}

	entries := make([]*renumberEntry, len(refs))
	for index := firstPos; index < len(refs); index++ {
		ref := refs[index]
		mark, hasMark := marks[ref.Source]
		newNum := firstNum + (index - firstPos)
		if !hasMark {
			if ref.Kind != "extra" {
				continue
			}
			side := "right"
			for _, extra := range extras {
				if extra.ID == ref.ExtraID {
					side = extra.Side
					break
				}
			}
			mark = defaultMark(side, pageW, pageH)
		} else if ref.Kind == "template" {
			oldNum, err := strconv.Atoi(mark.Text)
			if err == nil && oldNum == newNum {
				continue
			}
		}
		text := strconv.Itoa(newNum)
		baseline := pageH - mark.YMax
		x := mark.XMin
		if mark.Align == 1 {
			x = mark.XMax
		}
		entries[index] = &renumberEntry{
			Text:      text,
			X:         x,
			BaselineY: baseline,
			Align:     mark.Align,
			Mark:      mark,
		}
	}

	hasEntry := false
	for _, entry := range entries {
		if entry != nil {
			hasEntry = true
			break
		}
	}
	if !hasEntry {
		return composedPDF
	}

	sourceImages := rasterizeSourcePages(ctx, sourcePDF, tempDir, 100)
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		var img image.Image
		if sourceImages != nil {
			img = sourceImages[entry.Mark.Page]
		}
		entry.MaskR, entry.MaskG, entry.MaskB, entry.TextR, entry.TextG, entry.TextB = sampleBackground(img, entry.Mark, 100.0/72.0)
	}

	var ps strings.Builder
	ps.WriteString("/__data [\n")
	for _, entry := range entries {
		if entry == nil {
			ps.WriteString("  []\n")
			continue
		}
		fmt.Fprintf(&ps, "  [ (%s) %s %s %d %s %s %s %s %s %s %s %s %s %s ]\n",
			psEscape(entry.Text),
			psNum(entry.X), psNum(entry.BaselineY), entry.Align,
			psNum(entry.Mark.XMin-2), psNum(pageH-entry.Mark.YMax-0.5),
			psNum((entry.Mark.XMax-entry.Mark.XMin)+4), psNum((entry.Mark.YMax-entry.Mark.YMin)+1),
			psNum(entry.MaskR), psNum(entry.MaskG), psNum(entry.MaskB),
			psNum(entry.TextR), psNum(entry.TextG), psNum(entry.TextB),
		)
	}
	ps.WriteString("] def\n")
	ps.WriteString(`/__pg 0 def
<< /EndPage {
  2 eq { pop false } {
    gsave
    __pg __data length lt {
      __data __pg get
      dup length 0 gt {
        aload pop
        /tb exch def /tg exch def /tr exch def
        /mb exch def /mg exch def /mr exch def
        /mh exch def /mw exch def /my exch def /mx exch def
        /align exch def /y exch def /x exch def /txt exch def
        mr mg mb setrgbcolor mx my mw mh rectfill
        tr tg tb setrgbcolor /Helvetica findfont 9 scalefont setfont
        align 1 eq {
          txt stringwidth pop neg x add y moveto txt show
        } {
          x y moveto txt show
        } ifelse
      } { pop } ifelse
    } if
    grestore
    /__pg __pg 1 add def
    true
  } ifelse
} >> setpagedevice
`)
	psPath := filepath.Join(tempDir, "renumber.ps")
	if err := os.WriteFile(psPath, []byte(ps.String()), 0o644); err != nil {
		return composedPDF
	}
	output := filepath.Join(tempDir, "chapter-renumbered.pdf")
	if _, err := runCapture(ctx, gs, "-q", "-dNOPAUSE", "-dBATCH", "-sDEVICE=pdfwrite", "-sOutputFile="+output, psPath, composedPDF); err != nil {
		return composedPDF
	}
	if info, err := os.Stat(output); err == nil && info.Size() > 0 {
		return output
	}
	return composedPDF
}

func rasterizeSourcePages(ctx context.Context, pdfPath, tempDir string, dpi int) map[int]image.Image {
	pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", "")
	if pdftoppm == "" {
		return nil
	}
	prefix := filepath.Join(tempDir, "sample")
	if _, err := runCapture(ctx, pdftoppm, "-png", "-r", strconv.Itoa(dpi), pdfPath, prefix); err != nil {
		return nil
	}
	files, _ := filepath.Glob(prefix + "-*.png")
	result := make(map[int]image.Image, len(files))
	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(file)
		file.Close()
		if err != nil {
			continue
		}
		result[pageNumber(path)-1] = img
	}
	return result
}

func sampleBackground(img image.Image, mark pageNumberMark, scale float64) (mr, mg, mb, tr, tg, tb float64) {
	mr, mg, mb = 1, 1, 1
	tr, tg, tb = 0, 0, 0
	if img == nil {
		return
	}
	midY := (mark.YMin + mark.YMax) / 2
	points := [][2]float64{
		{mark.XMin - 3, midY},
		{mark.XMax + 3, midY},
		{mark.XMin - 3, midY - 2},
		{mark.XMax + 3, midY + 2},
	}
	type rgb struct{ r, g, b uint8 }
	counts := make(map[rgb]int)
	bounds := img.Bounds()
	for _, point := range points {
		x := int(point[0] * scale)
		y := int(point[1] * scale)
		if x < bounds.Min.X || x >= bounds.Max.X || y < bounds.Min.Y || y >= bounds.Max.Y {
			continue
		}
		r, g, b, _ := img.At(x, y).RGBA()
		counts[rgb{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}]++
	}
	if len(counts) == 0 {
		return
	}
	best := rgb{255, 255, 255}
	bestCount := -1
	for color, count := range counts {
		if count > bestCount {
			best = color
			bestCount = count
		}
	}
	mr = float64(best.r) / 255
	mg = float64(best.g) / 255
	mb = float64(best.b) / 255
	luma := 0.299*float64(best.r) + 0.587*float64(best.g) + 0.114*float64(best.b)
	if luma < 110 {
		tr, tg, tb = 1, 1, 1
	}
	return
}

func psNum(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

func psEscape(text string) string {
	text = strings.ReplaceAll(text, `\`, `\\`)
	text = strings.ReplaceAll(text, "(", `\(`)
	text = strings.ReplaceAll(text, ")", `\)`)
	return text
}

func pdfPageCount(ctx context.Context, pdfPath string) int {
	pdfinfo := resolveBinary("PDFINFO_BIN", "pdfinfo", "")
	if pdfinfo == "" {
		return 0
	}
	output, _, err := runCaptureSplit(ctx, pdfinfo, pdfPath)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "Pages:") {
			value := strings.TrimSpace(strings.TrimPrefix(line, "Pages:"))
			if n, err := strconv.Atoi(value); err == nil {
				return n
			}
		}
	}
	return 0
}

func sortExtras(extras []models.ExtraPage) {
	sort.SliceStable(extras, func(i, j int) bool {
		if extras[i].AfterPage == extras[j].AfterPage {
			return extras[i].SortOrder < extras[j].SortOrder
		}
		return extras[i].AfterPage < extras[j].AfterPage
	})
}
