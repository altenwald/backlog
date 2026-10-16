// Package trayquota renders ten equal cells without relying on emoji widths.
package trayquota

import (
	"math"
	"strings"
)

// Invisible prefixes let the native renderer distinguish the two quota rows.
// On other platforms the block-element glyphs form the compact fallback.
func Label(remaining float64, available, weekly bool) string {
	prefix := "\u200b"
	if weekly {
		prefix = "\u200c"
	}
	if math.IsNaN(remaining) || math.IsInf(remaining, 0) {
		available = false
	}
	if !available {
		if weekly {
			return "Weekly: No data"
		}
		return "5h: No data"
	}
	n := int(math.Round(math.Max(0, math.Min(100, remaining)) / 10))
	return prefix + strings.Repeat("█", n) + strings.Repeat("░", 10-n)
}
