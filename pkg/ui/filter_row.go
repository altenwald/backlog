//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// The pinned HBox ignores CrossAlign in its expanded-child layout path.
// Position each filter around the shared vertical center after measurement.
type centeredFilterRow struct{ *p.BoxWidget }

func (r *centeredFilterRow) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := r.BoxWidget.Layout(ctx, constraints)
	for _, child := range r.Children() {
		w := child.(interface {
			Bounds() geometry.Rect
			SetBounds(geometry.Rect)
		})
		bounds := w.Bounds()
		w.SetBounds(geometry.NewRect(bounds.Min.X, (size.Height-bounds.Height())/2, bounds.Width(), bounds.Height()))
	}
	return size
}
