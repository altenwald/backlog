//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"time"
)

var appearanceGlyphs = []icon.IconData{
	toolbarIcon("sun", 24, "M12 8C6.7 8 6.7 16 12 16C17.3 16 17.3 8 12 8 M12 2V5 M12 19V22 M2 12H5 M19 12H22 M5 5L7 7 M17 17L19 19 M5 19L7 17 M17 7L19 5"),
	toolbarIcon("system", 24, "M3 4H21V17H3Z M12 17V21 M8 21H16"),
	toolbarIcon("moon", 24, "M18 16C10 19 5 10 10 3C-1 7 3 23 14 21C18 20 20 17 21 13C20 15 19 16 18 16Z"),
}

func appearanceIndex(mode int) float32 {
	if mode == 1 {
		return 0
	}
	if mode == 2 {
		return 2
	}
	return 1
}
func (b *preview) appearanceThumb(now time.Time) (float32, bool) {
	target := appearanceIndex(b.themeMode)
	if b.appearanceStart.IsZero() {
		return target, false
	}
	t := float32(now.Sub(b.appearanceStart).Seconds() / .18)
	if t >= 1 {
		return target, false
	}
	if t < 0 {
		t = 0
	}
	t = t * t * (3 - 2*t)
	return b.appearanceFrom + (target-b.appearanceFrom)*t, true
}

type appearanceSwitch struct {
	*p.BoxWidget
	app *preview
}

func (w *appearanceSwitch) Draw(ctx widget.Context, c widget.Canvas) {
	r := w.Bounds()
	cs := w.app.theme.Colors
	c.DrawRoundRect(r, cs.SurfaceSecondary, 16)
	c.StrokeRoundRect(r, cs.StrokeDefault, 16, 1)
	pos, moving := w.app.appearanceThumb(time.Now())
	c.DrawCircle(geometry.Pt(r.Min.X+20+pos*40, r.Min.Y+16), 13, cs.AccentLight)
	w.BoxWidget.Draw(ctx, c)
	if moving {
		ctx.Invalidate()
	}
}

type appearancePainter struct {
	app   *preview
	index int
	mode  int
}

func (p appearancePainter) PaintButton(c widget.Canvas, s button.PaintState) {
	cs := p.app.theme.Colors
	fg := cs.OnSurface
	if p.mode == p.app.themeMode {
		fg = toolbarAccent(p.app.theme)
	}
	if s.Hovered {
		fg = cs.OnSurface
	}
	r := s.Bounds
	icon.Draw(c, appearanceGlyphs[p.index], geometry.NewRect(r.Min.X+(r.Width()-17)/2, r.Min.Y+(r.Height()-17)/2, 17, 17), fg)
	if s.Focused {
		c.StrokeRoundRect(geometry.NewRect(r.Min.X+5, r.Min.Y+3, r.Width()-10, r.Height()-6), cs.StrokeFocus, 13, 1.5)
	}
}

func (b *preview) themeSelector() widget.Widget {
	var buttons []widget.Widget
	for i, mode := range []int{1, 0, 2} {
		label := []string{"Light", "System", "Dark"}[i]
		btn := button.New(button.TextOpt(label), button.A11yHint(label+" appearance"), button.PainterOpt(appearancePainter{b, i, mode}), button.OnClick(func() {
			b.change(func() {
				b.appearanceFrom, _ = b.appearanceThumb(time.Now())
				b.appearanceStart = time.Now()
				b.themeMode = mode
				b.applyAppearance()
			})
		}))
		w := &toolbarButton{Widget: btn, app: b, label: label, width: 40}
		buttons = append(buttons, p.Box(w).Width(40).Height(32))
	}
	return &appearanceSwitch{BoxWidget: p.Box(p.HBox(buttons...).Gap(0)).Width(120).Height(32), app: b}
}
