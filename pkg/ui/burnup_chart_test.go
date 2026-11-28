//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
	"testing"
)

func TestBurnUpTimelineHitTesting(t *testing.T) {
	plot := geometry.NewRect(142, 100, 600, 300)
	for _, tc := range []struct {
		x    float32
		want int
	}{{0, 0}, {142, 0}, {242, 1}, {440, 3}, {742, 6}, {1000, 6}} {
		if got := nearestBurnUpPoint(tc.x, plot, 7); got != tc.want {
			t.Errorf("x=%v: got %d, want %d", tc.x, got, tc.want)
		}
	}
	if got := nearestBurnUpPoint(200, plot, 0); got != -1 {
		t.Fatal(got)
	}
	if got := nearestBurnUpPoint(200, plot, 1); got != 0 {
		t.Fatal(got)
	}
}
func TestBurnUpHoverClickAndLeave(t *testing.T) {
	w := newBurnUpPlot(fluent.NewTheme())
	w.SetBounds(geometry.NewRect(50, 30, 700, 500))
	ctx := widget.NewContext()
	plot := w.plotArea()
	pos := geometry.Pt(plot.Min.X+plot.Width()/2, plot.Min.Y+20)
	send := func(kind event.MouseEventType, button event.Button) {
		w.Event(ctx, event.NewMouseEvent(kind, button, 0, pos, pos, 0))
	}
	send(event.MouseMove, event.ButtonNone)
	if w.active() != 3 {
		t.Fatalf("hover index=%d", w.active())
	}
	send(event.MouseLeave, event.ButtonNone)
	if w.active() != -1 {
		t.Fatal("hover should clear on leave")
	}
	send(event.MousePress, event.ButtonLeft)
	send(event.MouseLeave, event.ButtonNone)
	if w.active() != 3 {
		t.Fatal("clicked selection must survive leaving the chart")
	}
}

func TestBurnUpDoesNotConsumeTabBarClicks(t *testing.T) {
	w := newBurnUpPlot(fluent.NewTheme())
	w.SetBounds(geometry.NewRect(0, 48, 600, 500))
	pos := geometry.Pt(400, 24)
	if w.Event(widget.NewContext(), event.NewMouseEvent(event.MousePress, event.ButtonLeft, 0, pos, pos, 0)) {
		t.Fatal("chart consumed a click in the tab bar")
	}
}
