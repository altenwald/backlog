//go:build darwin || linux || windows

package ui

import (
	"fmt"
	"math"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

type burnUpPoint struct {
	date             string
	total, completed int
}

// Port of pkg/ui/burnup_chart.go's plot: dots, values, timeline and hover guide.
// The preview deliberately uses an illustrative history, not the live store.
type burnUpPlot struct {
	*p.BoxWidget
	points          []burnUpPoint
	theme           *fluent.Theme
	hover, selected int
}

func newBurnUpPlot(theme *fluent.Theme) *burnUpPlot {
	return &burnUpPlot{BoxWidget: p.Box(), theme: theme, hover: -1, selected: -1,
		points: []burnUpPoint{{"21 Nov", 3, 0}, {"22 Nov", 4, 0}, {"23 Nov", 4, 1}, {"24 Nov", 5, 1}, {"25 Nov", 6, 1}, {"26 Nov", 7, 2}, {"27 Nov", 7, 2}}}
}
func (w *burnUpPlot) IsFocusable() bool { return true }
func (w *burnUpPlot) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, c.MaxHeight))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}
func (w *burnUpPlot) plotArea() geometry.Rect {
	b := w.Bounds()
	return geometry.NewRect(b.Min.X+42, b.Min.Y+132, max(0, b.Width()-76), max(0, b.Height()-198))
}
func nearestBurnUpPoint(x float32, plot geometry.Rect, count int) int {
	if count == 0 || plot.Width() <= 0 {
		return -1
	}
	ratio := max(float32(0), min(float32(1), (x-plot.Min.X)/plot.Width()))
	return int(math.Round(float64(ratio) * float64(count-1)))
}
func (w *burnUpPlot) active() int {
	if w.hover >= 0 {
		return w.hover
	}
	return w.selected
}
func (w *burnUpPlot) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.MouseEvent:
		if ev.MouseType != event.MouseLeave && !w.Bounds().Contains(ev.Position) {
			if w.hover != -1 {
				w.hover = -1
				w.SetNeedsRedraw(true)
				ctx.Invalidate()
			}
			return false
		}
		switch ev.MouseType {
		case event.MouseLeave:
			w.hover = -1
		case event.MouseMove, event.MouseEnter, event.MouseDrag, event.MousePress:
			plot := w.plotArea()
			if ev.Position.Y < plot.Min.Y-20 || ev.Position.Y > plot.Max.Y+42 {
				w.hover = -1
				break
			}
			w.hover = nearestBurnUpPoint(ev.Position.X, plot, len(w.points))
			if ev.MouseType == event.MousePress && ev.Button == event.ButtonLeft {
				w.selected = w.hover
				ctx.RequestFocus(w)
			}
		default:
			return false
		}
	case *event.KeyEvent:
		if !w.IsFocused() || ev.KeyType != event.KeyPress || len(w.points) == 0 {
			return false
		}
		i := w.active()
		if i < 0 {
			i = 0
		}
		switch ev.Key {
		case event.KeyLeft:
			i = max(0, i-1)
		case event.KeyRight:
			i = min(len(w.points)-1, i+1)
		case event.KeyHome:
			i = 0
		case event.KeyEnd:
			i = len(w.points) - 1
		case event.KeyEscape:
			i = -1
		default:
			return false
		}
		w.hover = -1
		w.selected = i
	default:
		return false
	}
	w.SetNeedsRedraw(true)
	ctx.Invalidate()
	return true
}
func (w *burnUpPlot) Draw(_ widget.Context, c widget.Canvas) {
	bounds := w.Bounds()
	if bounds.IsEmpty() {
		return
	}
	cs := w.theme.Colors
	scope := widget.Hex(0x4682F0)
	done := widget.Hex(0x23C373)
	c.PushClip(bounds)
	defer c.PopClip()
	c.DrawRoundRect(bounds, cs.SurfaceSecondary, 8)
	text := func(s string, x, y, width, size float32, color widget.Color, bold bool, align widget.TextAlign) {
		c.DrawText(s, geometry.NewRect(x, y, width, size*1.5), size, color, bold, align)
	}
	x, y := bounds.Min.X+16, bounds.Min.Y+14
	text("Project progress", x, y, bounds.Width()-32, 18, cs.OnSurface, true, widget.TextAlignLeft)
	if len(w.points) == 0 {
		text("Add tasks to track project burn-up progress", x, y+58, bounds.Width()-32, 13, cs.OnSurfaceSecond, false, widget.TextAlignLeft)
		return
	}
	last := w.points[len(w.points)-1]
	pct := 0
	if last.total > 0 {
		pct = int(math.Round(float64(last.completed) * 100 / float64(last.total)))
	}
	c.DrawCircle(geometry.Pt(x+5, y+44), 4, scope)
	text(fmt.Sprintf("Total: %d", last.total), x+17, y+34, 115, 13, cs.OnSurface, true, widget.TextAlignLeft)
	c.DrawCircle(geometry.Pt(x+147, y+44), 4, done)
	text(fmt.Sprintf("Completed: %d", last.completed), x+159, y+34, 140, 13, cs.OnSurface, true, widget.TextAlignLeft)
	text(fmt.Sprintf("%d/%d (%d%%)", last.completed, last.total, pct), x+310, y+34, 130, 13, cs.OnSurface, true, widget.TextAlignLeft)
	active := w.active()
	status := "Hover over the chart to inspect a day"
	if active >= 0 && active < len(w.points) {
		pt := w.points[active]
		status = fmt.Sprintf("%s · %d total · %d completed · %d pending", pt.date, pt.total, pt.completed, pt.total-pt.completed)
	}
	text(status, x, y+68, bounds.Width()-32, 13, cs.OnSurface, active >= 0, widget.TextAlignLeft)
	plot := w.plotArea()
	if plot.Width() <= 0 || plot.Height() <= 0 {
		return
	}
	maxVal := 5
	for _, pt := range w.points {
		maxVal = max(maxVal, pt.total)
	}
	maxVal = int(math.Ceil(float64(maxVal) * 1.15))
	coordX := func(i int) float32 {
		if len(w.points) == 1 {
			return plot.Min.X + plot.Width()/2
		}
		return plot.Min.X + float32(i)*plot.Width()/float32(len(w.points)-1)
	}
	coordY := func(v int) float32 { return plot.Max.Y - float32(v)*plot.Height()/float32(maxVal) }
	for i := 0; i <= 3; i++ {
		value := int(math.Round(float64(i) * float64(maxVal) / 3))
		gy := coordY(value)
		c.DrawLine(geometry.Pt(plot.Min.X, gy), geometry.Pt(plot.Max.X, gy), cs.StrokeDefault, 1)
		text(fmt.Sprint(value), bounds.Min.X+4, gy-7, 28, 10, cs.OnSurfaceSecond, false, widget.TextAlignRight)
	}
	if active >= 0 && active < len(w.points) {
		cx := coordX(active)
		c.DrawLine(geometry.Pt(cx, plot.Min.Y), geometry.Pt(cx, plot.Max.Y), cs.OnSurfaceSecond, 1.3)
	}
	for i, pt := range w.points {
		cx, sy, dy := coordX(i), coordY(pt.total), coordY(pt.completed)
		if i > 0 {
			prev := w.points[i-1]
			c.DrawLine(geometry.Pt(coordX(i-1), coordY(prev.total)), geometry.Pt(cx, sy), scope, 2.5)
			c.DrawLine(geometry.Pt(coordX(i-1), coordY(prev.completed)), geometry.Pt(cx, dy), done, 2.5)
		}
		c.DrawCircle(geometry.Pt(cx, sy), 3.5, scope)
		c.DrawCircle(geometry.Pt(cx, dy), 3.5, done)
		if i == active {
			c.StrokeCircle(geometry.Pt(cx, sy), 7, scope, 2)
			c.StrokeCircle(geometry.Pt(cx, dy), 7, done, 2)
		}
		if len(w.points) <= 8 || i == len(w.points)-1 || i == active {
			text(fmt.Sprint(pt.total), cx-15, sy-22, 30, 11, scope, true, widget.TextAlignCenter)
			offset := float32(8)
			if dy+offset+16 > plot.Max.Y {
				offset = -22
			}
			if sy == dy {
				offset = -38
			}
			text(fmt.Sprint(pt.completed), cx-15, dy+offset, 30, 11, done, true, widget.TextAlignCenter)
		}
		// Keep first/middle/last dates, like the production graph; selected date
		// gets its own badge, so intermediate days are unambiguous too.
		if active < 0 && (i == 0 || i == len(w.points)/2 || i == len(w.points)-1) || active >= 0 && (i == 0 || i == len(w.points)-1) && i != active && float32(abs(i-active))*plot.Width()/float32(max(1, len(w.points)-1)) > 65 {
			text(pt.date, cx-30, plot.Max.Y+12, 60, 11, cs.OnSurfaceSecond, false, widget.TextAlignCenter)
		}
	}
	if active >= 0 && active < len(w.points) {
		cx := coordX(active)
		r := geometry.NewRect(cx-32, plot.Max.Y+8, 64, 25)
		c.DrawRoundRect(r, cs.AccentLight, 4)
		text(w.points[active].date, cx-32, plot.Max.Y+11, 64, 12, cs.OnSurface, true, widget.TextAlignCenter)
	}
	text("Sample history · click to select · ← / → to navigate · Esc to clear", x, bounds.Max.Y-25, bounds.Width()-32, 11, cs.OnSurfaceSecond, false, widget.TextAlignLeft)
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
