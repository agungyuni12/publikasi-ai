package repository

import (
	"sort"
	"strings"

	"publikasi-ai/internal/models"
)

// SortTablesNaturally orders tables by their human title, comparing numeric
// runs as numbers (Tabel 2 before Tabel 10).
func SortTablesNaturally(tables []models.Table) {
	sort.SliceStable(tables, func(i, j int) bool {
		return naturalCompare(tables[i].Title, tables[j].Title) < 0
	})
}

func naturalCompare(a, b string) int {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if isDigit(a[i]) && isDigit(b[j]) {
			startA, startB := i, j
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			numberA := strings.TrimLeft(a[startA:i], "0")
			numberB := strings.TrimLeft(b[startB:j], "0")
			if numberA == "" {
				numberA = "0"
			}
			if numberB == "" {
				numberB = "0"
			}
			if len(numberA) != len(numberB) {
				if len(numberA) < len(numberB) {
					return -1
				}
				return 1
			}
			if numberA != numberB {
				return strings.Compare(numberA, numberB)
			}
			continue
		}
		if a[i] != b[j] {
			if a[i] < b[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	switch {
	case i < len(a):
		return 1
	case j < len(b):
		return -1
	default:
		return 0
	}
}

func isDigit(value byte) bool { return value >= '0' && value <= '9' }
