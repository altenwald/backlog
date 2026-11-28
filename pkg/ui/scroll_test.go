//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"strings"
	"testing"
)

func scrollPanel(t *testing.T, w widget.Widget) *scrollview.Widget {
	t.Helper()
	if s, ok := w.(*scrollview.Widget); ok {
		return s
	}
	for _, child := range w.Children() {
		if s := findScroll(child); s != nil {
			return s
		}
	}
	t.Fatal("panel has no scroll view")
	return nil
}
func findScroll(w widget.Widget) *scrollview.Widget {
	if s, ok := w.(*scrollview.Widget); ok {
		return s
	}
	for _, c := range w.Children() {
		if s := findScroll(c); s != nil {
			return s
		}
	}
	return nil
}
func TestTaskListWheelMatchesReadingPane(t *testing.T) {
	ctx := widget.NewContext()
	list := &taskListScroll{listview.New(listview.ItemCount(100), listview.FixedItemHeight(66), listview.BuildItem(func(listview.ItemContext) widget.Widget { return p.Box().Height(66) }))}
	page := scrollview.New(p.Box().Height(6600), scrollview.ScrollStep(verticalScrollStep))
	e := &event.WheelEvent{Position: geometry.Pt(50, 50), Delta: geometry.Pt(0, 3)}
	for _, w := range []widget.Widget{list, page} {
		w.(interface{ SetBounds(geometry.Rect) }).SetBounds(geometry.NewRect(0, 0, 400, 300))
		w.Layout(ctx, geometry.Tight(geometry.Sz(400, 300)))
		if !w.Event(ctx, e) {
			t.Fatal("wheel not consumed")
		}
	}
	_, actual := scrollPanel(t, list).ScrollOffset()
	_, want := page.ScrollOffset()
	if actual != want || actual != 12 {
		t.Fatalf("list=%v reading=%v", actual, want)
	}
	if e.Delta.Y != 3 {
		t.Fatal("input event was modified")
	}
}
func TestPagesAndTaskDetailOverflow(t *testing.T) {
	b := &preview{selected: 0, tasks: []task{{title: "Long task", description: strings.Repeat("A line of description\n", 100)}}}
	b.setTheme()
	var pages []widget.Widget
	for i := 0; i < 60; i++ {
		pages = append(pages, b.pageButton("A specification page", i))
	}
	for name, w := range map[string]widget.Widget{"pages": b.pageList(pages, b.disabled("New page")), "detail": b.detail()} {
		t.Run(name, func(t *testing.T) {
			ctx := widget.NewContext()
			w.(interface{ SetBounds(geometry.Rect) }).SetBounds(geometry.NewRect(0, 0, 600, 300))
			w.Layout(ctx, geometry.Tight(geometry.Sz(600, 300)))
			scroll := scrollPanel(t, w)
			pos := scroll.Bounds().Min.Add(geometry.Pt(20, 20))
			if !scroll.Event(ctx, &event.WheelEvent{Position: pos, Delta: geometry.Pt(0, 10)}) {
				t.Fatal("overflow did not scroll")
			}
			_, offset := scroll.ScrollOffset()
			if offset != 40 {
				t.Fatalf("offset=%v", offset)
			}
		})
	}
	if b.pageListOffset != 40 {
		t.Fatal("page selection would lose scroll position")
	}
}
