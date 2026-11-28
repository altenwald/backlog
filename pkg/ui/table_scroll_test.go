//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"testing"
)

func TestTableWheelRoutesToDominantAxis(t *testing.T) {
	for _, tc := range []struct {
		name       string
		dx, dy     float32
		horizontal bool
	}{
		{"vertical", 0, 8, false}, {"vertical with horizontal noise", .4, 8, false},
		{"diagonal", 4, 4, false}, {"almost diagonal", 4.5, 4, false},
		{"horizontal", 8, 0, true}, {"horizontal with vertical noise", 8, .4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := widget.NewContext()
			table := newTableScroll(p.Box().Width(1200).Height(100))
			page := scrollview.New(p.VBox(p.Box(table).Height(120), p.Box().Height(1000)), scrollview.ScrollStep(4))
			page.SetBounds(geometry.NewRect(0, 0, 400, 300))
			page.Layout(ctx, geometry.Tight(geometry.Sz(400, 300)))
			e := &event.WheelEvent{Position: geometry.Pt(50, 50), Delta: geometry.Pt(tc.dx, tc.dy)}
			if !page.Event(ctx, e) {
				t.Fatal("gesture not consumed")
			}
			x, _ := table.ScrollOffset()
			_, y := page.ScrollOffset()
			if tc.horizontal {
				if x <= 0 || y != 0 {
					t.Fatalf("horizontal gesture: table=%v page=%v", x, y)
				}
			} else {
				if x != 0 || y <= 0 {
					t.Fatalf("vertical gesture: table=%v page=%v", x, y)
				}
			}
		})
	}
}
