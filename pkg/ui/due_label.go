//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

func drawWarning(c widget.Canvas, x, y float32, color widget.Color) {
	c.DrawLine(geometry.Pt(x+8, y+1), geometry.Pt(x+15, y+14), color, 1.5)
	c.DrawLine(geometry.Pt(x+15, y+14), geometry.Pt(x+1, y+14), color, 1.5)
	c.DrawLine(geometry.Pt(x+1, y+14), geometry.Pt(x+8, y+1), color, 1.5)
	c.DrawLine(geometry.Pt(x+8, y+5), geometry.Pt(x+8, y+9), color, 1.5)
	c.DrawCircle(geometry.Pt(x+8, y+11.5), .85, color)
}

type warningIcon struct {
	*p.BoxWidget
	color widget.Color
}

func (w *warningIcon) Draw(_ widget.Context, c widget.Canvas) {
	r := w.Bounds()
	drawWarning(c, r.Min.X, r.Min.Y+(r.Height()-16)/2, w.color)
}
func (b *preview) dueLabel(t task) widget.Widget {
	label := "Due " + t.due
	if !isOverdue(t) {
		return b.muted(label)
	}
	return p.HBox(&warningIcon{BoxWidget: p.Box().Width(16).Height(18), color: b.theme.Colors.OnSurface}, b.muted("Overdue · "+t.due)).Gap(5).CrossAlign(p.CrossAxisCenter)
}
