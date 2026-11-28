//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// Match the reading pane's tuned wheel speed in all vertical panels.
const verticalScrollStep float32 = 4

// ListView's internal ScrollView has a fixed 40px step in the pinned toolkit.
// Scale a copy of wheel input, leaving dragging and keyboard navigation intact.
type taskListScroll struct{ *listview.Widget }

func (w *taskListScroll) Event(ctx widget.Context, e event.Event) bool {
	if wheel, ok := e.(*event.WheelEvent); ok {
		adjusted := *wheel
		adjusted.Delta.Y *= verticalScrollStep / 40
		return w.Widget.Event(ctx, &adjusted)
	}
	return w.Widget.Event(ctx, e)
}
func (b *preview) pageList(pages []widget.Widget, add widget.Widget) widget.Widget {
	scroll := scrollview.New(p.VBox(pages...).Gap(8), scrollview.ScrollStep(verticalScrollStep), scrollview.ScrollY(b.pageListOffset), scrollview.OnScroll(func(_, y float32) { b.pageListOffset = y }))
	return p.VBox(b.text("Pages", 15).Bold(), b.rule(), p.Expanded(scroll), add).Gap(8).Padding(6)
}
