//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/widget"
	"math"
)

// Trackpad wheel events can carry both axes. The stock horizontal scroll view
// consumes any nonzero X, preventing the enclosing page from receiving Y.
type tableScroll struct{ *scrollview.Widget }

func newTableScroll(content widget.Widget) *tableScroll {
	return &tableScroll{scrollview.New(content, scrollview.DirectionOpt(scrollview.Horizontal), scrollview.ScrollStep(4))}
}
func (w *tableScroll) Event(ctx widget.Context, e event.Event) bool {
	if wheel, ok := e.(*event.WheelEvent); ok {
		// Give vertical and ambiguous diagonal gestures to the reading pane.
		if math.Abs(float64(wheel.Delta.X)) <= 1.25*math.Abs(float64(wheel.Delta.Y)) {
			return false
		}
	}
	return w.Widget.Event(ctx, e)
}
