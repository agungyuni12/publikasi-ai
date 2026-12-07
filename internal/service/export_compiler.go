package service

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"publikasi-ai/internal/models"
)

// ExportCompiler renders a project into PDF, DOCX, or ZIP artifacts.
type ExportCompiler struct {
	Storage *Storage
	Layout  *LayoutEngine
	BaseURL string
}

func NewExportCompiler(storage *Storage, layout *LayoutEngine, baseURL string) *ExportCompiler {
	return &ExportCompiler{Storage: storage, Layout: layout, BaseURL: baseURL}
}

// Export writes the compiled file and returns its storage-relative path.
func (c *ExportCompiler) Export(project models.Project, templates []models.Template, tables []models.Table, assets []models.AIAsset, format, quality, exportID string) (string, error) {
	format = strings.ToLower(format)
	ext := "." + format
	rel := filepath.ToSlash(filepath.Join("exports", project.ID, exportID+ext))
	abs, err := c.Storage.Abs(rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}

	switch format {
	case "pdf":
		err = c.writePDF(abs, project, tables, assets)
	case "docx":
		err = c.writeDOCX(abs, project, tables, assets)
	case "zip":
		err = c.writeZIP(abs, project, templates, tables, assets)
	default:
		return "", fmt.Errorf("format ekspor %q tidak didukung", format)
	}
	if err != nil {
		os.Remove(abs)
		return "", err
	}
	return rel, nil
}

func (c *ExportCompiler) writePDF(path string, project models.Project, tables []models.Table, assets []models.AIAsset) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 18)
	pdf.SetTitle(asciiSafe(project.Title), false)

	pdf.AddPage()
	pdf.SetFillColor(244, 199, 155)
	pdf.Rect(0, 0, 210, 297, "F")
	pdf.SetTextColor(255, 250, 243)
	pdf.SetFont("Helvetica", "", 12)
	pdf.SetXY(18, 40)
	pdf.CellFormat(0, 8, asciiSafe(strings.ToUpper(project.Category)), "", 1, "L", false, 0, "")
	pdf.SetFont("Times", "", 34)
	pdf.MultiCell(170, 13, asciiSafe(project.Title), "", "L", false)
	pdf.SetFont("Helvetica", "", 11)
	if project.Description != "" {
		pdf.SetXY(18, 120)
		pdf.MultiCell(150, 6, asciiSafe(project.Description), "", "L", false)
	}
	pdf.SetXY(18, 255)
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, "RUANG PUBLIKASI - STUDIO AI", "", 0, "L", false, 0, "")
	pdf.SetXY(18, 262)
	pdf.CellFormat(0, 6, asciiSafe("Diekspor "+time.Now().Format("02 January 2006")), "", 0, "L", false, 0, "")

	for _, a := range assets {
		if a.AssetType == "summary" && strings.TrimSpace(a.Content) != "" {
			pdf.AddPage()
			pdf.SetTextColor(63, 52, 43)
			pdf.SetFont("Helvetica", "B", 10)
			pdf.CellFormat(0, 8, "ULASAN NARATIF", "", 1, "L", false, 0, "")
			pdf.SetFont("Times", "", 18)
			pdf.CellFormat(0, 10, "Ringkasan data", "", 1, "L", false, 0, "")
			pdf.Ln(2)
			pdf.SetFont("Helvetica", "", 10)
			for _, para := range strings.Split(a.Content, "\n\n") {
				para = strings.TrimSpace(para)
				if para == "" {
					continue
				}
				pdf.MultiCell(174, 5.4, asciiSafe(para), "", "J", false)
				pdf.Ln(2)
			}
		}
	}

	for _, t := range tables {
		content, err := models.Decode(t.ContentJSON)
		if err != nil || len(content.Headers) == 0 {
			continue
		}
		pdf.AddPage()
		pdf.SetTextColor(63, 52, 43)
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(0, 8, "DATA TABEL", "", 1, "L", false, 0, "")
		pdf.SetFont("Times", "", 18)
		pdf.MultiCell(174, 8, asciiSafe(t.Title), "", "L", false)
		pdf.Ln(2)
		c.drawPDFTable(pdf, content)
	}

	for _, a := range assets {
		if a.AssetType != "chart" || a.MetadataJSON == "" {
			continue
		}
		var meta models.ChartMetadata
		if err := json.Unmarshal([]byte(a.MetadataJSON), &meta); err != nil {
			continue
		}
		table, ok := findTable(tables, meta.TableID)
		if !ok {
			continue
		}
		content, err := models.Decode(table.ContentJSON)
		if err != nil {
			continue
		}
		xCol := ResolveColumn(content, meta.XColumn)
		yCol := ResolveColumn(content, meta.YColumn)
		if xCol < 0 {
			xCol = 0
		}
		if yCol < 0 {
			continue
		}
		points := ExtractSeries(content, xCol, yCol)
		if len(points) == 0 {
			continue
		}
		if len(points) > 12 {
			points = points[:12]
		}
		pdf.AddPage()
		pdf.SetTextColor(63, 52, 43)
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(0, 8, "VISUAL DATA", "", 1, "L", false, 0, "")
		pdf.SetFont("Times", "", 18)
		pdf.CellFormat(0, 10, "Grafik: "+asciiSafe(content.Headers[yCol]), "", 1, "L", false, 0, "")
		pdf.Ln(4)
		c.drawPDFChart(pdf, meta.ChartType, points)
	}

	return pdf.OutputFileAndClose(path)
}

func (c *ExportCompiler) drawPDFTable(pdf *fpdf.Fpdf, content models.TableContent) {
	cols := len(content.Headers)
	if cols == 0 {
		return
	}
	usable := 174.0
	colW := usable / float64(cols)
	fontSize := 8.0
	if cols > 6 {
		fontSize = 7
	}
	maxChars := int(colW / (fontSize * 0.18))
	if maxChars < 4 {
		maxChars = 4
	}

	header := func() {
		pdf.SetFont("Helvetica", "B", fontSize)
		pdf.SetFillColor(243, 231, 216)
		pdf.SetTextColor(122, 90, 62)
		for _, h := range content.Headers {
			pdf.CellFormat(colW, 7, asciiSafe(Truncate(h, maxChars)), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetTextColor(75, 62, 51)
		pdf.SetFont("Helvetica", "", fontSize)
	}
	header()

	fill := false
	for _, row := range content.Rows {
		if pdf.GetY() > 272 {
			pdf.AddPage()
			header()
		}
		if fill {
			pdf.SetFillColor(253, 247, 239)
		} else {
			pdf.SetFillColor(255, 250, 244)
		}
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			pdf.CellFormat(colW, 6.5, asciiSafe(Truncate(cell, maxChars)), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		fill = !fill
	}
	pdf.Ln(2)
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(154, 135, 114)
	pdf.CellFormat(0, 5, fmt.Sprintf("Sumber: %s - %d baris", asciiSafe(Truncate(content.Headers[0], 20)), len(content.Rows)), "", 1, "L", false, 0, "")
}

func (c *ExportCompiler) drawPDFChart(pdf *fpdf.Fpdf, chartType string, points []DataPoint) {
	originX, originY := 22.0, 70.0
	plotW, plotH := 160.0, 120.0

	maxV := 0.0
	total := 0.0
	for _, p := range points {
		if p.Value > maxV {
			maxV = p.Value
		}
		if p.Value > 0 {
			total += p.Value
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	maxV *= 1.15

	if chartType == "pie" {
		cx, cy := originX+55, originY+55
		r := 48.0
		start := -90.0
		for i, p := range points {
			if p.Value <= 0 {
				continue
			}
			sweep := p.Value / total * 360
			rgb := hexToRGB(chartPalette[i%len(chartPalette)])
			pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
			pdf.SetDrawColor(255, 250, 244)
			pdf.SetLineWidth(0.6)
			pdf.Polygon(piePolygon(cx, cy, r, start, start+sweep), "FD")
			start += sweep
		}
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(91, 76, 62)
		legendY := originY
		for i, p := range points {
			if i > 9 {
				break
			}
			rgb := hexToRGB(chartPalette[i%len(chartPalette)])
			pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
			pdf.Rect(originX+120, legendY-3, 4, 4, "F")
			pdf.SetXY(originX+127, legendY-4)
			pdf.CellFormat(0, 5, asciiSafe(fmt.Sprintf("%s - %s%%", Truncate(p.Label, 18), FormatNumberID(p.Value/total*100))), "", 0, "L", false, 0, "")
			legendY += 8
		}
		return
	}

	pdf.SetDrawColor(234, 223, 210)
	pdf.SetLineWidth(0.3)
	for i := 0; i <= 4; i++ {
		y := originY + plotH*float64(i)/4
		pdf.Line(originX, y, originX+plotW, y)
	}
	pdf.SetTextColor(154, 136, 116)
	pdf.SetFont("Helvetica", "", 7)

	if chartType == "line" {
		pdf.SetDrawColor(215, 123, 76)
		pdf.SetLineWidth(0.8)
		step := plotW / float64(max(1, len(points)-1))
		prevX, prevY := 0.0, 0.0
		for i, p := range points {
			x := originX + step*float64(i)
			y := originY + plotH - (p.Value/maxV)*plotH
			if i > 0 {
				pdf.Line(prevX, prevY, x, y)
			}
			pdf.SetFillColor(255, 250, 244)
			pdf.Circle(x, y, 1.6, "FD")
			prevX, prevY = x, y
		}
	} else {
		slot := plotW / float64(len(points))
		barW := slot * 0.6
		for i, p := range points {
			h := p.Value / maxV * plotH
			x := originX + slot*float64(i) + (slot-barW)/2
			rgb := hexToRGB(chartPalette[i%len(chartPalette)])
			pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
			pdf.Rect(x, originY+plotH-h, barW, h, "F")
		}
	}

	pdf.SetTextColor(122, 106, 88)
	pdf.SetFont("Helvetica", "", 7)
	slot := plotW / float64(len(points))
	for i, p := range points {
		x := originX + slot*float64(i) + slot/2
		pdf.SetXY(x-12, originY+plotH+2)
		pdf.CellFormat(24, 4, asciiSafe(Truncate(p.Label, 12)), "", 0, "C", false, 0, "")
	}
}

func (c *ExportCompiler) writeDOCX(path string, project models.Project, tables []models.Table, assets []models.AIAsset) error {
	var body strings.Builder
	body.WriteString(docxParagraph(project.Title, 36, true, "center"))
	body.WriteString(docxParagraph(strings.ToUpper(project.Category), 20, false, "center"))
	if project.Description != "" {
		body.WriteString(docxParagraph(project.Description, 22, false, "center"))
	}
	body.WriteString(`<w:p/>`)

	for _, a := range assets {
		if a.AssetType != "summary" || strings.TrimSpace(a.Content) == "" {
			continue
		}
		body.WriteString(docxHeading("Ringkasan Data"))
		for _, para := range strings.Split(a.Content, "\n\n") {
			para = strings.TrimSpace(para)
			if para != "" {
				body.WriteString(docxParagraph(para, 22, false, "both"))
			}
		}
		body.WriteString(`<w:p/>`)
	}

	for _, t := range tables {
		content, err := models.Decode(t.ContentJSON)
		if err != nil || len(content.Headers) == 0 {
			continue
		}
		body.WriteString(docxHeading(t.Title))
		body.WriteString(docxTable(content))
		body.WriteString(docxParagraph(fmt.Sprintf("Sumber: %s - %d baris", t.Title, len(content.Rows)), 16, false, "left"))
		body.WriteString(`<w:p/>`)
	}

	for _, a := range assets {
		if a.AssetType != "chart" || a.MetadataJSON == "" {
			continue
		}
		var meta models.ChartMetadata
		if err := json.Unmarshal([]byte(a.MetadataJSON), &meta); err != nil {
			continue
		}
		table, ok := findTable(tables, meta.TableID)
		if !ok {
			continue
		}
		content, err := models.Decode(table.ContentJSON)
		if err != nil {
			continue
		}
		yCol := ResolveColumn(content, meta.YColumn)
		if yCol < 0 {
			continue
		}
		xCol := ResolveColumn(content, meta.XColumn)
		if xCol < 0 {
			xCol = 0
		}
		points := ExtractSeries(content, xCol, yCol)
		body.WriteString(docxHeading("Grafik: " + content.Headers[yCol]))
		body.WriteString(docxParagraph("Tipe grafik: "+meta.ChartType, 20, false, "left"))
		if len(points) > 0 {
			body.WriteString(docxTable(models.TableContent{
				Headers: []string{"Kategori", "Nilai"},
				Rows:    seriesRows(points),
			}))
		}
	}

	if len(project.Title) > 0 {
		body.WriteString(docxParagraph("Dibuat dengan Ruang Publikasi - Studio AI", 16, false, "center"))
	}

	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr></w:body></w:document>`

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
</Types>`

	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>`

	core := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<dc:title>%s</dc:title><dc:creator>Ruang Publikasi</dc:creator>
<dcterms:created xsi:type="dcterms:W3CDTF">%s</dcterms:created>
</cp:coreProperties>`, xmlEscape(project.Title), time.Now().UTC().Format(time.RFC3339))

	app := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Ruang Publikasi</Application></Properties>`

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	files := map[string]string{
		"[Content_Types].xml": contentTypes,
		"_rels/.rels":         rels,
		"word/document.xml":   document,
		"docProps/core.xml":   core,
		"docProps/app.xml":    app,
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return err
		}
	}
	return zw.Close()
}

func (c *ExportCompiler) writeZIP(path string, project models.Project, templates []models.Template, tables []models.Table, assets []models.AIAsset) error {
	preview := c.Layout.Render(project, templates, tables, assets)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)

	write := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	if err := write("publikasi.html", []byte(preview.HTML)); err != nil {
		return err
	}

	meta := map[string]interface{}{
		"project":     project,
		"templates":   templates,
		"tables":      tables,
		"assets":      assets,
		"exported_at": time.Now().UTC().Format(time.RFC3339),
	}
	metaJSON, _ := json.MarshalIndent(meta, "", "  ")
	if err := write("project.json", metaJSON); err != nil {
		return err
	}

	for _, t := range tables {
		content, err := models.Decode(t.ContentJSON)
		if err != nil {
			continue
		}
		data, _ := json.MarshalIndent(content, "", "  ")
		name := "data/" + sanitizeFile(t.Title) + ".json"
		if err := write(name, data); err != nil {
			return err
		}
	}

	for _, tpl := range templates {
		data, err := c.Storage.Read(tpl.FilePath)
		if err != nil {
			continue
		}
		if err := write("templates/"+sanitizeFile(tpl.FileName), data); err != nil {
			return err
		}
	}

	for _, a := range assets {
		if a.AssetType != "cover" && a.AssetType != "divider" {
			continue
		}
		data, err := c.Storage.Read(a.Content)
		if err != nil {
			continue
		}
		if err := write("assets/"+filepath.Base(a.Content), data); err != nil {
			return err
		}
	}

	return zw.Close()
}

func findTable(tables []models.Table, id string) (models.Table, bool) {
	for _, t := range tables {
		if t.ID == id {
			return t, true
		}
	}
	return models.Table{}, false
}

func seriesRows(points []DataPoint) [][]string {
	rows := make([][]string, 0, len(points))
	for _, p := range points {
		rows = append(rows, []string{p.Label, FormatNumberID(p.Value)})
	}
	return rows
}

func docxParagraph(text string, size int, bold bool, align string) string {
	boldXML := ""
	if bold {
		boldXML = "<w:b/>"
	}
	jc := ""
	if align != "" {
		jc = `<w:jc w:val="` + align + `"/>`
	}
	return fmt.Sprintf(`<w:p><w:pPr>%s</w:pPr><w:r><w:rPr>%s<w:sz w:val="%d"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		jc, boldXML, size, xmlEscape(text))
}

func docxHeading(text string) string {
	return fmt.Sprintf(`<w:p><w:pPr><w:spacing w:before="240" w:after="120"/></w:pPr><w:r><w:rPr><w:b/><w:sz w:val="30"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, xmlEscape(text))
}

func docxTable(content models.TableContent) string {
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>`)
	for _, edge := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="4" w:space="0" w:color="EADFD2"/>`, edge)
	}
	b.WriteString(`</w:tblBorders></w:tblPr>`)

	b.WriteString(`<w:tr>`)
	for _, h := range content.Headers {
		b.WriteString(`<w:tc><w:tcPr><w:shd w:val="clear" w:fill="F3E7D8"/></w:tcPr>` + docxParagraph(h, 18, true, "left") + `</w:tc>`)
	}
	b.WriteString(`</w:tr>`)

	for _, row := range content.Rows {
		b.WriteString(`<w:tr>`)
		for i := range content.Headers {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			b.WriteString(`<w:tc>` + docxParagraph(cell, 18, false, "left") + `</w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}

func xmlEscape(s string) string {
	return html.EscapeString(s)
}

func sanitizeFile(name string) string {
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, name)
	if name == "" || name == "." {
		return "file"
	}
	return name
}

func hexToRGB(hex string) [3]int {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return [3]int{0, 0, 0}
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 32)
	g, _ := strconv.ParseInt(hex[2:4], 16, 32)
	b, _ := strconv.ParseInt(hex[4:6], 16, 32)
	return [3]int{int(r), int(g), int(b)}
}

func piePolygon(cx, cy, r, startDeg, endDeg float64) []fpdf.PointType {
	steps := int((endDeg - startDeg) / 6)
	if steps < 3 {
		steps = 3
	}
	pts := make([]fpdf.PointType, 0, steps+1)
	pts = append(pts, fpdf.PointType{X: cx, Y: cy})
	for i := 0; i <= steps; i++ {
		deg := startDeg + (endDeg-startDeg)*float64(i)/float64(steps)
		p := polar(cx, cy, r, deg)
		pts = append(pts, fpdf.PointType{X: p[0], Y: p[1]})
	}
	return pts
}

func asciiSafe(s string) string {
	replacer := strings.NewReplacer(
		"“", "\"", "”", "\"", "‘", "'", "’", "'",
		"–", "-", "—", "-", "…", "...", "·", "-",
		"→", "->", "’", "'", "²", "2", "³", "3",
	)
	s = replacer.Replace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 || r == '\n' || r == '\t' {
			b.WriteRune(r)
		} else {
			b.WriteRune('?')
		}
	}
	return b.String()
}
