//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/splitview"
	"github.com/gogpu/ui/geometry"
	"testing"
)

func TestSplitGestureOnlyOnOwnDivider(t *testing.T) {
	outer := newDividerSplit(splitview.InitialRatio(.4))
	outer.SetBounds(geometry.NewRect(0, 0, 1000, 600))
	divider := (float32(1000) - previewDividerWidth) * .4
	for _, x := range []float32{0, 200, divider - 1, divider + 7, 700, 999} {
		if len(outer.GestureHitTest(geometry.Pt(x, 300))) != 0 {
			t.Fatalf("outer split captured pane at x=%v", x)
		}
	}
	if len(outer.GestureHitTest(geometry.Pt(divider+3, 300))) != 1 {
		t.Fatal("own divider cannot drag")
	}
	inner := newDividerSplit(splitview.InitialRatio(.25))
	inner.SetBounds(geometry.NewRect(10, 30, 550, 500))
	innerX := (float32(550)-previewDividerWidth)*.25 + 3
	if len(inner.GestureHitTest(geometry.Pt(innerX, 200))) != 1 {
		t.Fatal("nested divider cannot drag with local coordinates")
	}
}
