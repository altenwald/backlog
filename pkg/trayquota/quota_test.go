package trayquota

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTenCellsAtEveryLevel(t *testing.T) {
	for _, weekly := range []bool{false, true} {
		for _, available := range []bool{true} {
			for _, percent := range []float64{-1, 0, 1, 50, 99, 100, 101} {
				label := Label(percent, available, weekly)
				if utf8.RuneCountInString(label) != 11 {
					t.Fatalf("not ten cells: %q", label)
				}
			}
		}
	}
	if strings.Count(Label(50, true, false), "█") != 5 {
		t.Fatal("incorrect remaining cells")
	}
	if Label(0, false, false) != "5h: No data" || Label(0, false, true) != "Weekly: No data" || strings.Contains(Label(0, true, false), "No data") {
		t.Fatal("unknown and exhausted look identical")
	}
}
