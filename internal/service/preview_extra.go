package service

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"

	"publikasi-ai/internal/models"
)

var pdfPageSizeRe = regexp.MustCompile(`Page size:\s+([0-9.]+)\s+x\s+([0-9.]+)`)

// applyExtraPages inserts manually added continuation pages into a chapter PDF.
func (r *PreviewRenderer) composeChapterPDF(ctx context.Context, tpl models.Template, pdfPath, tempDir string, extras []models.ExtraPage, deletions []models.PageDeletion, duplicates []models.PageDuplicate) (string, error) {
	filtered := make([]models.ExtraPage, 0)
	for _, extra := range extras {
		if extra.TemplateID == tpl.ID {
			filtered = append(filtered, extra)
		}
	}
	deletedSet := make(map[int]bool)
	deletionsForTemplate := make([]models.PageDeletion, 0)
	for _, item := range deletions {
		if item.TemplateID == tpl.ID {
			deletedSet[item.PageIndex] = true
			deletionsForTemplate = append(deletionsForTemplate, item)
		}
	}
	duplicatesForTemplate := make([]models.PageDuplicate, 0)
	for _, item := range duplicates {
		if item.TemplateID == tpl.ID {
			duplicatesForTemplate = append(duplicatesForTemplate, item)
		}
	}
	sort.Slice(duplicatesForTemplate, func(i, j int) bool {
		if duplicatesForTemplate[i].AfterPage == duplicatesForTemplate[j].AfterPage {
			return duplicatesForTemplate[i].SortOrder < duplicatesForTemplate[j].SortOrder
		}
		return duplicatesForTemplate[i].AfterPage < duplicatesForTemplate[j].AfterPage
	})
	if len(filtered) == 0 && len(deletedSet) == 0 && len(duplicatesForTemplate) == 0 {
		return pdfPath, nil
	}

	pageW, pageH := 419.5276, 595.2756
	if pdfinfo := resolveBinary("PDFINFO_BIN", "pdfinfo", ""); pdfinfo != "" {
		if output, _, err := runCaptureSplit(ctx, pdfinfo, pdfPath); err == nil {
			if match := pdfPageSizeRe.FindSubmatch(output); len(match) == 3 {
				if w, err := strconv.ParseFloat(string(match[1]), 64); err == nil && w > 0 {
					pageW = w
				}
				if h, err := strconv.ParseFloat(string(match[2]), 64); err == nil && h > 0 {
					pageH = h
				}
			}
		}
	}

	frames, _ := r.TemplateTextFrames(ctx, tpl)
	extraFiles := make(map[string]string, len(filtered))
	for _, extra := range filtered {
		frame := chooseTextFrame(frames, extra.AfterPage, extra.Side, pageW, pageH)
		pageFrames := make([]TextFrameInfo, 0)
		for _, item := range frames {
			if item.Page == frame.Page {
				pageFrames = append(pageFrames, item)
			}
		}
		path := filepath.Join(tempDir, "extra-"+extra.ID+".pdf")
		if err := writeExtraPDF(ctx, pdfPath, tempDir, extra, frame, pageFrames, pageW, pageH, path); err != nil {
			return pdfPath, err
		}
		extraFiles[extra.ID] = path
	}

	pdfseparate := resolveBinary("PDFSEPARATE_BIN", "pdfseparate", "")
	pdfunite := resolveBinary("PDFUNITE_BIN", "pdfunite", "")
	if pdfseparate == "" || pdfunite == "" {
		return r.appendAndRenumber(ctx, pdfPath, filtered, extraFiles, tempDir, deletionsForTemplate, duplicatesForTemplate, pageW, pageH)
	}

	pageDir := filepath.Join(tempDir, "tpl-pages-"+tpl.ID)
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return r.appendAndRenumber(ctx, pdfPath, filtered, extraFiles, tempDir, deletionsForTemplate, duplicatesForTemplate, pageW, pageH)
	}
	if _, err := runCapture(ctx, pdfseparate, pdfPath, filepath.Join(pageDir, "page-%d.pdf")); err != nil {
		return r.appendAndRenumber(ctx, pdfPath, filtered, extraFiles, tempDir, deletionsForTemplate, duplicatesForTemplate, pageW, pageH)
	}
	pageFiles, err := filepath.Glob(filepath.Join(pageDir, "page-*.pdf"))
	if err != nil || len(pageFiles) == 0 {
		return r.appendAndRenumber(ctx, pdfPath, filtered, extraFiles, tempDir, deletionsForTemplate, duplicatesForTemplate, pageW, pageH)
	}
	sort.Slice(pageFiles, func(i, j int) bool { return pageNumber(pageFiles[i]) < pageNumber(pageFiles[j]) })

	args := make([]string, 0, len(pageFiles)+len(filtered))
	used := make(map[string]bool, len(filtered))
	for index, pageFile := range pageFiles {
		if !deletedSet[index] {
			args = append(args, pageFile)
		}
		for _, dup := range duplicatesForTemplate {
			if dup.AfterPage == index && dup.SourcePage >= 0 && dup.SourcePage < len(pageFiles) {
				args = append(args, pageFiles[dup.SourcePage])
			}
		}
		for _, extra := range filtered {
			if extra.AfterPage == index {
				args = append(args, extraFiles[extra.ID])
				used[extra.ID] = true
			}
		}
	}
	for _, extra := range filtered {
		if !used[extra.ID] && (extra.AfterPage < 0 || extra.AfterPage >= len(pageFiles)) {
			args = append(args, extraFiles[extra.ID])
			used[extra.ID] = true
		}
	}
	for _, dup := range duplicatesForTemplate {
		if dup.AfterPage < 0 || dup.AfterPage >= len(pageFiles) {
			if dup.SourcePage >= 0 && dup.SourcePage < len(pageFiles) {
				args = append(args, pageFiles[dup.SourcePage])
			}
		}
	}
	for _, extra := range filtered {
		if !used[extra.ID] {
			args = append(args, extraFiles[extra.ID])
		}
	}
	if len(args) == 0 {
		blankPath := filepath.Join(tempDir, "blank-"+tpl.ID+".pdf")
		blank := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: pageW, Ht: pageH}})
		blank.AddPage()
		if err := blank.OutputFileAndClose(blankPath); err != nil {
			return pdfPath, err
		}
		args = append(args, blankPath)
	}

	mergedPath := filepath.Join(tempDir, "chapter-"+tpl.ID+"-with-extras.pdf")
	args = append(args, mergedPath)
	if _, err := runCapture(ctx, pdfunite, args...); err != nil {
		return r.appendAndRenumber(ctx, pdfPath, filtered, extraFiles, tempDir, deletionsForTemplate, duplicatesForTemplate, pageW, pageH)
	}
	return r.renumberChapterPDF(ctx, pdfPath, mergedPath, len(pageFiles), filtered, deletionsForTemplate, duplicatesForTemplate, pageW, pageH, tempDir), nil
}

func (r *PreviewRenderer) appendAndRenumber(ctx context.Context, pdfPath string, extras []models.ExtraPage, extraFiles map[string]string, tempDir string, deletions []models.PageDeletion, duplicates []models.PageDuplicate, pageW, pageH float64) (string, error) {
	merged, err := appendExtras(pdfPath, extras, extraFiles, tempDir)
	if err != nil {
		return pdfPath, err
	}
	count := pdfPageCount(ctx, pdfPath)
	return r.renumberChapterPDF(ctx, pdfPath, merged, count, extras, deletions, duplicates, pageW, pageH, tempDir), nil
}

func appendExtras(pdfPath string, extras []models.ExtraPage, extraFiles map[string]string, tempDir string) (string, error) {
	pdfunite := resolveBinary("PDFUNITE_BIN", "pdfunite", "")
	if pdfunite == "" {
		return pdfPath, fmt.Errorf("pdfunite tidak tersedia")
	}
	args := make([]string, 0, len(extras)+2)
	args = append(args, pdfPath)
	for _, extra := range extras {
		args = append(args, extraFiles[extra.ID])
	}
	mergedPath := filepath.Join(tempDir, "chapter-extra-append.pdf")
	args = append(args, mergedPath)
	if output, err := runCapture(context.Background(), pdfunite, args...); err != nil {
		return pdfPath, fmt.Errorf("gabungkan halaman tambahan: %v %s", err, trimCommandOutput(output))
	}
	return mergedPath, nil
}

func chooseTextFrame(frames []TextFrameInfo, afterPage int, side string, pageW, pageH float64) TextFrameInfo {
	left := strings.EqualFold(strings.TrimSpace(side), "left")
	best := -1
	bestArea := 0.0
	for index, frame := range frames {
		if frame.Page != afterPage {
			continue
		}
		frameLeft := frame.X+frame.W/2 < pageW/2
		if frameLeft != left {
			continue
		}
		area := frame.W * frame.H
		if best < 0 || area > bestArea {
			best = index
			bestArea = area
		}
	}
	if best >= 0 {
		return frames[best]
	}
	for index, frame := range frames {
		if frame.Page != afterPage {
			continue
		}
		area := frame.W * frame.H
		if best < 0 || area > bestArea {
			best = index
			bestArea = area
		}
	}
	if best >= 0 {
		return frames[best]
	}
	frameX := 45.0
	if !left {
		frameX = pageW/2 + 25
	}
	return TextFrameInfo{Page: afterPage, X: frameX, Y: 80, W: pageW/2 - 70, H: pageH - 160}
}

func writeExtraPDF(ctx context.Context, templatePDF, tempDir string, extra models.ExtraPage, frame TextFrameInfo, pageFrames []TextFrameInfo, pageW, pageH float64, output string) error {
	background := ""
	page := frame.Page + 1
	if page < 1 {
		page = extra.AfterPage + 1
	}
	if page < 1 {
		page = 1
	}
	if pdftoppm := resolveBinary("PDFTOPPM_BIN", "pdftoppm", ""); pdftoppm != "" {
		prefix := filepath.Join(tempDir, "bg-"+extra.ID)
		if _, err := runCapture(ctx, pdftoppm, "-png", "-r", "150", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-singlefile", templatePDF, prefix); err == nil {
			if bg := blankBody(prefix+".png", pageFrames, 150.0/72.0); bg != "" {
				background = bg
			}
		}
	}

	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: pageW, Ht: pageH}})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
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

	frameW := frame.W - 16
	if frameW < 60 {
		frameW = 60
	}
	frameH := frame.H - 16
	if frameH < 40 {
		frameH = 40
	}
	const lineHeight = 13.5
	allLines := make([]string, 0)
	for _, paragraph := range strings.Split(NormalizeBlockText(extra.Content), "\n") {
		if strings.TrimSpace(paragraph) == "" {
			allLines = append(allLines, "")
			continue
		}
		allLines = append(allLines, pdf.SplitText(paragraph, frameW)...)
	}
	if len(allLines) == 0 {
		allLines = []string{""}
	}
	maxLines := int(frameH / lineHeight)
	if maxLines < 1 {
		maxLines = 1
	}

	for start := 0; start < len(allLines); start += maxLines {
		end := start + maxLines
		if end > len(allLines) {
			end = len(allLines)
		}
		pdf.AddPage()
		if background != "" {
			pdf.ImageOptions(background, 0, 0, pageW, pageH, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
		} else {
			pdf.SetFillColor(255, 255, 255)
			pdf.Rect(0, 0, pageW, pageH, "F")
		}
		pdf.SetTextColor(70, 55, 45)
		pdf.SetFont(fontName, "", 10)
		pdf.SetXY(frame.X+8, frame.Y+8)
		pdf.MultiCell(frameW, lineHeight, strings.Join(allLines[start:end], "\n"), "", "L", false)
	}
	return pdf.OutputFileAndClose(output)
}

func blankBody(path string, frames []TextFrameInfo, scale float64) string {
	if len(frames) == 0 {
		return path
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	img, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return ""
	}
	sourceBounds := img.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, sourceBounds.Dx(), sourceBounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), img, sourceBounds.Min, draw.Src)

	minY, maxY := frames[0].Y, frames[0].Y+frames[0].H
	for _, frame := range frames[1:] {
		if frame.Y < minY {
			minY = frame.Y
		}
		if frame.Y+frame.H > maxY {
			maxY = frame.Y + frame.H
		}
	}
	bounds := canvas.Bounds()
	x := 0
	y := int((minY - 20) * scale)
	w := bounds.Dx()
	h := int(((maxY - minY) + 40) * scale)
	if y < 0 {
		h += y
		y = 0
	}
	if y+h > bounds.Dy() {
		h = bounds.Dy() - y
	}
	if w <= 0 || h <= 0 {
		return path
	}
	fill := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	draw.Draw(canvas, image.Rect(x, y, x+w, y+h), &image.Uniform{C: fill}, image.Point{}, draw.Src)
	out, err := os.Create(path)
	if err != nil {
		return ""
	}
	defer out.Close()
	if err := png.Encode(out, canvas); err != nil {
		return ""
	}
	return path
}

func blankFrame(path string, frame TextFrameInfo, scale float64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	img, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return ""
	}
	sourceBounds := img.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, sourceBounds.Dx(), sourceBounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), img, sourceBounds.Min, draw.Src)
	bounds := canvas.Bounds()
	x := int(frame.X * scale)
	y := int(frame.Y * scale)
	w := int(frame.W * scale)
	h := int(frame.H * scale)
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > bounds.Dx() {
		w = bounds.Dx() - x
	}
	if y+h > bounds.Dy() {
		h = bounds.Dy() - y
	}
	if w <= 0 || h <= 0 {
		return path
	}
	fill := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	draw.Draw(canvas, image.Rect(x, y, x+w, y+h), &image.Uniform{C: fill}, image.Point{}, draw.Src)
	out, err := os.Create(path)
	if err != nil {
		return ""
	}
	defer out.Close()
	if err := png.Encode(out, canvas); err != nil {
		return ""
	}
	return path
}

func extraFontPath() string {
	candidates := []string{
		os.Getenv("PREVIEW_EXTRA_FONT"),
		filepath.Join(os.Getenv("PREVIEW_FONTS_DIR"), "arial.ttf"),
		"/home/agungys/Unduhan/InDesign/Document fonts/arial.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
