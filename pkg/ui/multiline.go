//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
	"math"
	"strings"
)

// Multiline text entry for descriptions and Markdown, including clipboard,
// selection, navigation and undo. The toolkit's TextField is single-line.
type multiline struct {
	shortcut shortcutFilter
	*p.BoxWidget
	text           []rune
	cursor, anchor int
	scroll         float32
	positions      []geometry.Point
	theme          *fluent.Theme
	change         func(string)
	undo           []string
}

func newMultiline(value string, theme *fluent.Theme, change func(string)) *multiline {
	return &multiline{BoxWidget: p.Box().Height(210), text: []rune(value), theme: theme, change: change}
}
func (w *multiline) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, 210))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}
func (w *multiline) IsFocusable() bool { return true }
func (w *multiline) replace(s string) {
	w.undo = append(w.undo, string(w.text))
	if len(w.undo) > 100 {
		w.undo = w.undo[1:]
	}
	lo, hi := min(w.cursor, w.anchor), max(w.cursor, w.anchor)
	next := append([]rune{}, w.text[:lo]...)
	next = append(next, []rune(s)...)
	next = append(next, w.text[hi:]...)
	w.text = next
	w.cursor = lo + len([]rune(s))
	w.anchor = w.cursor
	w.change(string(w.text))
}
func (w *multiline) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.MouseEvent:
		if ev.MouseType != event.MousePress || !w.Bounds().Contains(ev.Position) {
			return false
		}
		ctx.RequestFocus(w)
		best := float32(math.MaxFloat32)
		index := 0
		for i, pt := range w.positions {
			dx, dy := pt.X-ev.Position.X, pt.Y-w.scroll+8-ev.Position.Y
			d := dx*dx + dy*dy*10
			if d < best {
				best = d
				index = i
			}
		}
		w.cursor = index
		if !ev.Modifiers().IsShift() {
			w.anchor = index
		}
	case *event.WheelEvent:
		if !w.Bounds().Contains(ev.Position) || ev.Delta.Y == 0 {
			return false
		}
		w.scroll = max(0, w.scroll+ev.Delta.Y*4)
	case *event.KeyEvent:
		if w.shortcut.consume(ev) {
			return true
		}
		if !w.IsFocused() || ev.KeyType == event.KeyRelease {
			return false
		}
		command := ev.Modifiers().HasAny(event.ModCtrl | event.ModSuper)
		lo, hi := min(w.cursor, w.anchor), max(w.cursor, w.anchor)
		switch {
		case command && ev.Key == event.KeyA:
			w.anchor = 0
			w.cursor = len(w.text)
		case command && ev.Key == event.KeyC:
			widget.ClipboardWrite(string(w.text[lo:hi]))
		case command && ev.Key == event.KeyX:
			widget.ClipboardWrite(string(w.text[lo:hi]))
			w.replace("")
		case command && ev.Key == event.KeyV:
			w.replace(strings.ReplaceAll(widget.ClipboardRead(), "\r\n", "\n"))
		case command && ev.Key == event.KeyZ:
			if len(w.undo) > 0 {
				w.text = []rune(w.undo[len(w.undo)-1])
				w.undo = w.undo[:len(w.undo)-1]
				w.cursor = len(w.text)
				w.anchor = w.cursor
				w.change(string(w.text))
			}
		case ev.Key == event.KeyEnter:
			w.replace("\n")
		case ev.Key == event.KeyBackspace:
			if lo == hi && lo > 0 {
				w.anchor--
			}
			w.replace("")
		case ev.Key == event.KeyDelete:
			if lo == hi && hi < len(w.text) {
				w.anchor++
			}
			w.replace("")
		case ev.Key == event.KeyLeft:
			w.cursor = max(0, w.cursor-1)
			if !ev.Modifiers().IsShift() {
				w.anchor = w.cursor
			}
		case ev.Key == event.KeyRight:
			w.cursor = min(len(w.text), w.cursor+1)
			if !ev.Modifiers().IsShift() {
				w.anchor = w.cursor
			}
		case ev.Key == event.KeyHome:
			w.cursor = 0
			if !ev.Modifiers().IsShift() {
				w.anchor = w.cursor
			}
		case ev.Key == event.KeyEnd:
			w.cursor = len(w.text)
			if !ev.Modifiers().IsShift() {
				w.anchor = w.cursor
			}
		case ev.Key == event.KeyUp || ev.Key == event.KeyDown:
			if w.cursor < len(w.positions) {
				pt := w.positions[w.cursor]
				targetY := pt.Y - 20
				if ev.Key == event.KeyDown {
					targetY = pt.Y + 20
				}
				best := float32(math.MaxFloat32)
				for i, p := range w.positions {
					d := float32(math.Abs(float64(p.Y-targetY)))*1000 + float32(math.Abs(float64(p.X-pt.X)))
					if d < best {
						best = d
						w.cursor = i
					}
				}
				if !ev.Modifiers().IsShift() {
					w.anchor = w.cursor
				}
			}
		case ev.Rune >= 32 && !command:
			w.replace(string(ev.Rune))
		default:
			return false
		}
		if w.cursor < len(w.positions) {
			y := w.positions[w.cursor].Y - w.Bounds().Min.Y
			w.scroll = max(0, min(w.scroll, y))
			if y-w.scroll > w.Bounds().Height()-30 {
				w.scroll = y - w.Bounds().Height() + 30
			}
		}
	default:
		return false
	}
	w.SetNeedsRedraw(true)
	ctx.Invalidate()
	return true
}
func (w *multiline) Draw(_ widget.Context, c widget.Canvas) {
	r := w.Bounds()
	colors := w.theme.Colors
	c.DrawRoundRect(r, colors.SurfaceSecondary, 4)
	c.StrokeRoundRect(r, colors.StrokeDefault, 4, 1)
	c.PushClip(r)
	defer c.PopClip()
	x, y := r.Min.X+8, r.Min.Y+6
	w.positions = make([]geometry.Point, len(w.text)+1)
	for i, ch := range w.text {
		advance := c.MeasureText(string(ch), 13, false)
		if x+advance > r.Max.X-10 {
			x = r.Min.X + 8
			y += 20
		}
		w.positions[i] = geometry.Pt(x, y)
		if ch == '\n' {
			x = r.Min.X + 8
			y += 20
			continue
		}
		x += advance
	}
	w.positions[len(w.text)] = geometry.Pt(x, y)
	w.scroll = min(w.scroll, max(0, y-r.Min.Y-r.Height()+30))
	lo, hi := min(w.cursor, w.anchor), max(w.cursor, w.anchor)
	for i, ch := range w.text {
		pt := w.positions[i]
		pt.Y -= w.scroll
		if pt.Y < r.Min.Y-20 || pt.Y > r.Max.Y {
			continue
		}
		if i >= lo && i < hi {
			c.DrawRect(geometry.NewRect(pt.X, pt.Y, max(5, c.MeasureText(string(ch), 13, false)), 20), colors.AccentLight)
		}
		if ch != '\n' {
			c.DrawText(string(ch), geometry.NewRect(pt.X, pt.Y, 30, 20), 13, colors.OnSurface, false, widget.TextAlignLeft)
		}
	}
	if w.IsFocused() {
		pt := w.positions[w.cursor]
		pt.Y -= w.scroll
		c.DrawLine(pt, geometry.Pt(pt.X, pt.Y+18), colors.OnSurface, 1)
	}
}
