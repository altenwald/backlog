//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/splitview"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
)

// The pinned SplitView registers its drag recognizer over the entire panel.
// Restrict it to the divider so nested split views do not steal each other's drag.
type dividerSplit struct{ *splitview.Widget }

const previewDividerWidth float32 = 6

func newDividerSplit(opts ...splitview.Option) *dividerSplit {
	opts = append(opts, splitview.DividerWidth(previewDividerWidth))
	return &dividerSplit{splitview.New(opts...)}
}
func (w *dividerSplit) GestureHitTest(pos geometry.Point) []gesture.Recognizer {
	x := (w.Bounds().Width() - previewDividerWidth) * w.Ratio()
	if !geometry.NewRect(x, 0, previewDividerWidth, w.Bounds().Height()).Contains(pos) {
		return nil
	}
	return w.Widget.GestureHitTest(pos)
}
