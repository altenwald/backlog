//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/checkbox"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

// Align task checkboxes with the title, not the center of title + metadata.
const taskCheckLift float32 = 17

type contrastCheckboxPainter struct {
	fluent.CheckboxPainter
	dark    bool
	lift    float32
	warning bool
}

func (p contrastCheckboxPainter) PaintCheckbox(c widget.Canvas, s checkbox.PaintState) {
	cs := p.Theme.Colors
	border, fill, mark := widget.Hex(0x596675), widget.Hex(0x245C9F), widget.ColorWhite
	if p.dark {
		border = widget.Hex(0xB0BCCB)
		fill = widget.Hex(0x9CC4FA)
		mark = widget.Hex(0x142A45)
	}
	s.ColorScheme = checkbox.CheckboxColorScheme{UncheckedBorder: border, CheckedBg: fill, CheckedFg: mark, LabelColor: cs.OnSurface, DisabledBg: cs.FillDisable, DisabledFg: cs.OnSurfaceSecond, FocusRing: fill}
	s.Bounds.Min.Y -= p.lift
	s.Bounds.Max.Y -= p.lift
	label := s.Label
	if p.warning {
		s.Label = ""
	}
	p.CheckboxPainter.PaintCheckbox(c, s)
	if p.warning {
		x, y := s.Bounds.Min.X+27, s.Bounds.Min.Y+(s.Bounds.Height()-16)/2
		color := cs.OnSurface
		drawWarning(c, x, y, color)
		c.DrawText(label, geometry.NewRect(x+22, s.Bounds.Min.Y, s.Bounds.Width()-49, s.Bounds.Height()), 14, color, false, widget.TextAlignLeft)
	}
	if !s.Checked && !s.Indeterminate && !s.Disabled {
		r := geometry.NewRect(s.Bounds.Min.X+.75, s.Bounds.Min.Y+(s.Bounds.Height()-18)/2, 18, 18)
		c.StrokeRoundRect(r, border, 3, 2)
	}
}
func (b *preview) taskCheck(checked bool, fn func(bool)) widget.Widget {
	return checkbox.New(checkbox.Checked(checked), checkbox.OnToggle(func(v bool) { b.change(func() { fn(v) }) }), checkbox.PainterOpt(contrastCheckboxPainter{CheckboxPainter: fluent.CheckboxPainter{Theme: b.theme}, dark: b.dark, lift: taskCheckLift}))
}

func (p contrastCheckboxPainter) CheckboxLabelGap() float32 {
	if p.warning {
		return 30
	}
	return p.CheckboxPainter.CheckboxLabelGap()
}
