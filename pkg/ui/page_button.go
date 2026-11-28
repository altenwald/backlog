//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

// Keep Fluent interaction states while aligning page titles like a navigation list.
type pageButtonPainter struct{ fluent.ButtonPainter }

func (p pageButtonPainter) PaintButton(c widget.Canvas, s button.PaintState) {
	p.ButtonPainter.PaintButton(pageTitleCanvas{c}, s)
}

type pageTitleCanvas struct{ widget.Canvas }

func (c pageTitleCanvas) DrawText(text string, bounds geometry.Rect, size float32, color widget.Color, bold bool, _ widget.TextAlign) {
	bounds.Min.X += 12
	bounds.Max.X -= 12
	c.Canvas.PushClip(bounds)
	c.Canvas.DrawText(text, bounds, size, color, bold, widget.TextAlignLeft)
	c.Canvas.PopClip()
}
func (b *preview) pageButton(title string, index int) widget.Widget {
	variant := button.TextOnly
	if b.page == index {
		variant = button.Filled
	}
	return button.New(button.TextOpt(title), button.SizeOpt(button.Small), button.VariantOpt(variant), button.OnClick(func() { b.change(func() { b.page = index }) }), button.PainterOpt(pageButtonPainter{fluent.ButtonPainter{Theme: b.theme}}))
}
