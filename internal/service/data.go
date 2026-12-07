package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"publikasi-ai/internal/models"
)

// ResolveColumn finds a column index by numeric position, key, or label.
func ResolveColumn(content models.TableContent, ref string) int {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1
	}
	if idx, err := strconv.Atoi(ref); err == nil {
		if idx >= 0 && idx < len(content.Headers) {
			return idx
		}
		return -1
	}
	lower := strings.ToLower(ref)
	for i, h := range content.Headers {
		if strings.ToLower(h) == lower {
			return i
		}
	}
	slug := slugify(ref)
	for i, c := range content.Columns {
		if c.Key == slug || strings.ToLower(c.Key) == lower {
			return i
		}
	}
	return -1
}

// ParseNumber interprets common Indonesian and international number formats.
func ParseNumber(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	s = strings.ReplaceAll(s, "\u00a0", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "Rp", "")
	s = strings.ReplaceAll(s, "rp", "")
	s = strings.TrimSuffix(s, "%")
	s = strings.TrimSpace(s)

	hasDot := strings.Contains(s, ".")
	hasComma := strings.Contains(s, ",")

	switch {
	case hasDot && hasComma:
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	case hasComma:
		s = strings.ReplaceAll(s, ",", ".")
	case hasDot:
		parts := strings.Split(s, ".")
		if len(parts) == 2 && len(parts[1]) == 3 && len(parts[0]) <= 3 && parts[0] != "" {
			s = strings.ReplaceAll(s, ".", "")
		}
	}

	s = strings.TrimLeft(s, "+")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// FormatNumberID renders a number using Indonesian separators.
func FormatNumberID(v float64) string {
	neg := v < 0
	v = math.Abs(v)
	rounded := math.Round(v*100) / 100

	intPart := int64(rounded)
	frac := rounded - float64(intPart)

	intStr := addThousands(strconv.FormatInt(intPart, 10))
	out := intStr
	if frac >= 0.005 {
		fracStr := strings.TrimRight(fmt.Sprintf("%.2f", frac), "0")
		fracStr = strings.TrimPrefix(fracStr, "0")
		fracStr = strings.ReplaceAll(fracStr, ".", ",")
		out += fracStr
	}
	if neg {
		out = "-" + out
	}
	return out
}

func addThousands(digits string) string {
	var b strings.Builder
	n := len(digits)
	for i, r := range digits {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// NumericColumn reports whether the column contains parseable numbers in most
// non-empty rows, and returns the parsed values.
func NumericColumn(content models.TableContent, col int) ([]float64, bool) {
	if col < 0 || col >= len(content.Headers) {
		return nil, false
	}
	values := make([]float64, 0, len(content.Rows))
	nonEmpty := 0
	for _, row := range content.Rows {
		if col >= len(row) || strings.TrimSpace(row[col]) == "" {
			continue
		}
		nonEmpty++
		if v, ok := ParseNumber(row[col]); ok {
			values = append(values, v)
		}
	}
	if nonEmpty == 0 {
		return nil, false
	}
	return values, float64(len(values))/float64(nonEmpty) >= 0.6
}

// DataPoint is a label/value pair extracted from a table.
type DataPoint struct {
	Label string
	Value float64
}

// ExtractSeries builds label/value pairs from the given label and value columns.
func ExtractSeries(content models.TableContent, xCol, yCol int) []DataPoint {
	points := make([]DataPoint, 0, len(content.Rows))
	for i, row := range content.Rows {
		if yCol >= len(row) {
			continue
		}
		v, ok := ParseNumber(row[yCol])
		if !ok {
			continue
		}
		label := strconv.Itoa(i + 1)
		if xCol >= 0 && xCol < len(row) && strings.TrimSpace(row[xCol]) != "" {
			label = strings.TrimSpace(row[xCol])
		}
		points = append(points, DataPoint{Label: label, Value: v})
	}
	return points
}

func Truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func MSafe(s string) string {
	return strings.ReplaceAll(s, "&", "&amp;")
}
