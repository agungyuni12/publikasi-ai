package service

import (
	"errors"
	"fmt"
	"html"
	"math"
	"strings"

	"publikasi-ai/internal/models"
)

var chartPalette = []string{"#d77b4c", "#9aa585", "#ddb67e", "#a8806a", "#718a83", "#c48f6a", "#b6a17a", "#8c7d6a"}

// GenerateChart renders a self-contained SVG chart from table data.
func GenerateChart(content models.TableContent, chartType, xColumn, yColumn string) (string, error) {
	if len(content.Headers) == 0 {
		return "", errors.New("tabel belum memiliki kolom data")
	}

	xCol := ResolveColumn(content, xColumn)
	if xCol < 0 {
		xCol = 0
	}
	yCol := ResolveColumn(content, yColumn)
	if yCol < 0 {
		for i := 0; i < len(content.Headers); i++ {
			if i == xCol {
				continue
			}
			if _, ok := NumericColumn(content, i); ok {
				yCol = i
				break
			}
		}
	}
	if yCol < 0 {
		return "", errors.New("kolom nilai (Y) tidak ditemukan atau bukan angka")
	}

	points := ExtractSeries(content, xCol, yCol)
	if len(points) == 0 {
		return "", errors.New("tidak ada data numerik yang dapat digrafikkan")
	}
	if len(points) > 12 {
		points = points[:12]
	}

	switch chartType {
	case "bar":
		return renderBarChart(content.Headers[yCol], points), nil
	case "line":
		return renderLineChart(content.Headers[yCol], points), nil
	case "pie":
		return renderPieChart(content.Headers[yCol], points), nil
	default:
		return "", fmt.Errorf("tipe grafik %q tidak didukung (gunakan bar, line, atau pie)", chartType)
	}
}

func renderBarChart(title string, points []DataPoint) string {
	const w, h = 720.0, 400.0
	left, right, top, bottom := 70.0, 55.0, 56.0, 112.0
	plotW := w - left - right
	plotH := h - top - bottom

	maxV := 0.0
	for _, p := range points {
		if p.Value > maxV {
			maxV = p.Value
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	maxV *= 1.15

	var b strings.Builder
	b.WriteString(svgOpen(w, h, "Grafik batang "+title))
	b.WriteString(svgGridAndTitle(left, top, plotW, plotH, maxV, title))

	slot := plotW / float64(len(points))
	barW := math.Min(48, slot*0.6)
	for i, p := range points {
		bh := p.Value / maxV * plotH
		x := left + slot*float64(i) + (slot-barW)/2
		y := top + plotH - bh
		color := chartPalette[i%len(chartPalette)]
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4" fill="%s"/>`, x, y, barW, bh, color)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-family="Helvetica,Arial,sans-serif" font-size="11" fill="#6b5847">%s</text>`,
			x+barW/2, y-6, html.EscapeString(FormatNumberID(p.Value)))
		labelX := left + slot*float64(i) + slot/2
		labelY := top + plotH + 14
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" transform="rotate(-35 %.1f %.1f)" font-family="Helvetica,Arial,sans-serif" font-size="9" fill="#7a6a58">%s</text>`,
			labelX, labelY, labelX, labelY, html.EscapeString(Truncate(p.Label, 18)))
	}
	b.WriteString("</svg>")
	return b.String()
}

func renderLineChart(title string, points []DataPoint) string {
	const w, h = 720.0, 400.0
	left, right, top, bottom := 70.0, 55.0, 56.0, 112.0
	plotW := w - left - right
	plotH := h - top - bottom

	maxV := 0.0
	for _, p := range points {
		if p.Value > maxV {
			maxV = p.Value
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	maxV *= 1.15

	var b strings.Builder
	b.WriteString(svgOpen(w, h, "Grafik garis "+title))
	b.WriteString(svgGridAndTitle(left, top, plotW, plotH, maxV, title))

	step := plotW / float64(max(1, len(points)-1))
	coords := make([][2]float64, len(points))
	for i, p := range points {
		x := left + step*float64(i)
		if len(points) == 1 {
			x = left + plotW/2
		}
		y := top + plotH - (p.Value/maxV)*plotH
		coords[i] = [2]float64{x, y}
	}

	var line, area strings.Builder
	for i, c := range coords {
		if i == 0 {
			fmt.Fprintf(&line, "M%.1f %.1f", c[0], c[1])
			fmt.Fprintf(&area, "M%.1f %.1f", c[0], c[1])
		} else {
			fmt.Fprintf(&line, " L%.1f %.1f", c[0], c[1])
			fmt.Fprintf(&area, " L%.1f %.1f", c[0], c[1])
		}
	}
	fmt.Fprintf(&area, " L%.1f %.1f L%.1f %.1f Z", coords[len(coords)-1][0], top+plotH, coords[0][0], top+plotH)
	fmt.Fprintf(&b, `<path d="%s" fill="#d77b4c" opacity="0.10"/>`, area.String())
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#d77b4c" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>`, line.String())

	for i, c := range coords {
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="4.5" fill="#fffaf4" stroke="#d77b4c" stroke-width="2.5"/>`, c[0], c[1])
		labelY := top + plotH + 14
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" transform="rotate(-35 %.1f %.1f)" font-family="Helvetica,Arial,sans-serif" font-size="9" fill="#7a6a58">%s</text>`,
			c[0], labelY, c[0], labelY, html.EscapeString(Truncate(points[i].Label, 18)))
	}
	b.WriteString("</svg>")
	return b.String()
}

func renderPieChart(title string, points []DataPoint) string {
	const w, h = 720.0, 400.0
	cx, cy := 230.0, 205.0
	rOuter, rInner := 120.0, 66.0

	total := 0.0
	for _, p := range points {
		if p.Value > 0 {
			total += p.Value
		}
	}
	if total <= 0 {
		total = 1
	}

	var b strings.Builder
	b.WriteString(svgOpen(w, h, "Grafik donat "+title))
	fmt.Fprintf(&b, `<text x="40" y="40" font-family="Georgia,serif" font-size="18" fill="#4f4136">%s</text>`, html.EscapeString(chartTitle(title)))

	start := -90.0
	for i, p := range points {
		if p.Value <= 0 {
			continue
		}
		sweep := p.Value / total * 360
		end := start + sweep
		color := chartPalette[i%len(chartPalette)]
		fmt.Fprintf(&b, `<path d="%s" fill="%s"/>`, donutArc(cx, cy, rOuter, rInner, start, end), color)
		start = end
	}

	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" text-anchor="middle" font-family="Georgia,serif" font-size="26" fill="#4f4136">%s</text>`, cx, cy+2, html.EscapeString(FormatNumberID(total)))
	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" text-anchor="middle" font-family="Helvetica,Arial,sans-serif" font-size="11" letter-spacing="2" fill="#8a7864">TOTAL</text>`, cx, cy+22)

	legendX, legendY := 430.0, 100.0
	for i, p := range points {
		if i > 7 {
			break
		}
		color := chartPalette[i%len(chartPalette)]
		pct := p.Value / total * 100
		fmt.Fprintf(&b, `<rect x="%.0f" y="%.0f" width="12" height="12" rx="3" fill="%s"/>`, legendX, legendY-10, color)
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-family="Helvetica,Arial,sans-serif" font-size="12" fill="#5b4c3e">%s · %s%%</text>`,
			legendX+20, legendY, html.EscapeString(Truncate(p.Label, 18)), html.EscapeString(FormatNumberID(pct)))
		legendY += 30
	}
	b.WriteString("</svg>")
	return b.String()
}

func svgOpen(w, h float64, aria string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s"><rect width="%.0f" height="%.0f" fill="#fffaf4"/>`,
		w, h, w, h, html.EscapeString(aria), w, h)
}

func chartTitle(title string) string {
	title = strings.TrimSpace(title)
	runes := []rune(title)
	if len(runes) > 52 {
		return string(runes[:51]) + "…"
	}
	return title
}

func svgGridAndTitle(left, top, plotW, plotH, maxV float64, title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<text x="%.1f" y="32" font-family="Georgia,serif" font-size="18" fill="#4f4136">%s</text>`, left, html.EscapeString(chartTitle(title)))
	for i := 0; i <= 4; i++ {
		y := top + plotH*float64(i)/4
		val := maxV * (1 - float64(i)/4)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#eadfd2" stroke-width="1"/>`, left, y, left+plotW, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" font-family="Helvetica,Arial,sans-serif" font-size="10" fill="#9a8874">%s</text>`,
			left-10, y+4, html.EscapeString(FormatNumberID(val)))
	}
	return b.String()
}

func donutArc(cx, cy, rOuter, rInner, startDeg, endDeg float64) string {
	if endDeg-startDeg >= 359.99 {
		endDeg = startDeg + 359.99
	}
	startOuter := polar(cx, cy, rOuter, startDeg)
	endOuter := polar(cx, cy, rOuter, endDeg)
	startInner := polar(cx, cy, rInner, startDeg)
	endInner := polar(cx, cy, rInner, endDeg)
	large := 0
	if endDeg-startDeg > 180 {
		large = 1
	}
	return fmt.Sprintf("M%.2f %.2f A%.2f %.2f 0 %d 1 %.2f %.2f L%.2f %.2f A%.2f %.2f 0 %d 0 %.2f %.2f Z",
		startOuter[0], startOuter[1], rOuter, rOuter, large, endOuter[0], endOuter[1],
		endInner[0], endInner[1], rInner, rInner, large, startInner[0], startInner[1])
}

func polar(cx, cy, r, deg float64) [2]float64 {
	rad := deg * math.Pi / 180
	return [2]float64{cx + r*math.Cos(rad), cy + r*math.Sin(rad)}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
