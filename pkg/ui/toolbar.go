//go:build darwin || linux || windows

package ui

import (
	native "github.com/altenwald/backlog/pkg/desktop"
	"github.com/altenwald/backlog/pkg/version"
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
	"math"
	"time"
)

func toolbarIcon(name string, viewBox float32, path string) icon.IconData {
	glyph := icon.FromSVGStroke(name, viewBox, path)
	glyph.StrokeWidth = 2.4
	return glyph
}
func toolbarAccent(theme *fluent.Theme) widget.Color {
	if theme.Colors.Surface.R < .5 {
		return widget.Hex(0xA8CCFF)
	}
	return widget.Hex(0x245F9E)
}

var toolbarIcons = map[string]icon.IconData{
	"newTask":    toolbarIcon("task-add", 24, "M5 3H15L19 7V12 M5 3V21H12 M15 3V7H19 M8 10H14 M8 14H11 M17 14V22 M13 18H21"),
	"edit":       toolbarIcon("edit", 24, "M4 16L16 4L20 8L8 20L3 21Z M13 7L17 11"),
	"newProject": toolbarIcon("folder-add", 24, "M3 7V4H10L13 7H21V20H3Z M8 13H16 M12 9V17"),
	"delete":     toolbarIcon("trash", 24, "M3 6H21 M9 6V3H15V6 M6 6L7 21H17L18 6 M10 10V17 M14 10V17"),
	"sharing":    toolbarIcon("share", 24, "M8 11L17 6 M8 13L17 18 M3 9H8V15H3Z M17 3H22V8H17Z M17 16H22V21H17Z"),
	"network":    toolbarIcon("network", 24, "M8 2H16V8H8Z M12 8V13 M4 13H20 M4 13V17 M20 13V17 M1 17H7V22H1Z M17 17H23V22H17Z"),
	"complete":   toolbarIcon("complete", 24, "M4 12L10 18L21 6"),
	"reopen":     toolbarIcon("reopen", 24, "M4 4V10H10 M4 10C7 2 20 4 20 12C20 20 9 23 5 16"),
	"deprecate":  toolbarIcon("archive", 24, "M3 3H21V8H3Z M5 8V21H19V8 M9 12H15"),
}

type toolbarPainter struct {
	app             *preview
	theme           *fluent.Theme
	glyph           icon.IconData
	label           string
	danger, primary bool
}

func (p toolbarPainter) PaintButton(c widget.Canvas, s button.PaintState) {
	r := s.Bounds
	if p.label != "" && p.app != nil {
		width := float32(math.Ceil(float64(c.MeasureText(p.label, 13, false)))) + 43
		if p.app.toolbarWidths == nil {
			p.app.toolbarWidths = map[string]float32{}
		}
		if p.app.toolbarWidths[p.label] != width {
			p.app.toolbarWidths[p.label] = width
			p.app.dirty = true
			if p.app.gpu != nil {
				p.app.gpu.RequestRedraw()
			}
		}
	}
	fg := p.theme.Colors.OnSurface
	if p.primary {
		fg = toolbarAccent(p.theme)
	}
	if p.danger {
		fg = widget.Hex(0xC42B32)
		if p.theme.Colors.Surface.R < .5 {
			fg = widget.Hex(0xFF8C91)
		}
	}
	if s.Disabled {
		fg = p.theme.Colors.OnSurfaceSecond
	}
	if p.primary || s.Hovered || s.Pressed {
		alpha := float32(.09)
		if s.Pressed {
			alpha = .18
		}
		c.DrawRoundRect(r, fg.WithAlpha(alpha), 5)
	}
	x := r.Min.X + (r.Width()-18)/2
	if p.label != "" {
		x = r.Min.X + 9
	}
	icon.Draw(c, p.glyph, geometry.NewRect(x, r.Min.Y+(r.Height()-18)/2, 18, 18), fg)
	if p.label != "" {
		c.DrawText(p.label, geometry.NewRect(x+25, r.Min.Y, r.Width()-34, r.Height()), 13, fg, false, widget.TextAlignLeft)
	}
	if s.Focused {
		c.StrokeRoundRect(r, p.theme.Colors.StrokeFocus, 5, 1.5)
	}
}

// A tooltip is a paint-only layer: it must never enter hit testing and
// steal hover from the button that opened it.
type toolbarButton struct {
	*button.Widget
	app   *preview
	label string
	width float32
}

func (w *toolbarButton) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	return constraints.Constrain(geometry.Sz(w.width, 32))
}

func (w *toolbarButton) Event(ctx widget.Context, e event.Event) bool {
	if w.app != nil {
		if me, ok := e.(*event.MouseEvent); ok {
			switch me.MouseType {
			case event.MouseEnter:
				if w.app.hoverTool != w {
					w.app.hoverTool = w
					w.app.hoverSince = time.Now()
					ctx.Invalidate()
				}
			case event.MouseLeave, event.MousePress:
				if w.app.hoverTool == w {
					w.app.hoverTool = nil
					ctx.Invalidate()
				}
			}
		}
		if _, ok := e.(*event.KeyEvent); ok && w.app.hoverTool == w {
			w.app.hoverTool = nil
			ctx.Invalidate()
		}
	}
	return w.Widget.Event(ctx, e)
}
func (w *toolbarButton) Unmount() {
	if w.app != nil && w.app.hoverTool == w {
		w.app.hoverTool = nil
	}
	w.Widget.Unmount()
}

type toolbarRoot struct {
	*p.BoxWidget
	app *preview
}

func (w *toolbarRoot) Draw(ctx widget.Context, c widget.Canvas) {
	w.BoxWidget.Draw(ctx, c)
	b := w.app
	hover := b.hoverTool
	if hover == nil {
		return
	}
	if time.Since(b.hoverSince) < 350*time.Millisecond {
		ctx.Invalidate()
		return
	}
	anchor := hover.ScreenBounds()
	width := c.MeasureText(hover.label, 12, false) + 20
	size := ctx.WindowSize()
	x := max(float32(4), min(anchor.Min.X+(anchor.Width()-width)/2, size.Width-width-4))
	y := anchor.Max.Y + 6
	if y+28 > size.Height {
		y = anchor.Min.Y - 34
	}
	r := geometry.NewRect(x, y, width, 28)
	cs := b.theme.Colors
	c.DrawRoundRect(r, cs.OnSurface, 5)
	c.DrawText(hover.label, r, 12, cs.Surface, false, widget.TextAlignCenter)
}
func (b *preview) tool(glyph, label string, showLabel, danger, primary bool, fn func()) widget.Widget {
	text := ""
	width := float32(32)
	if showLabel {
		text = label
		width = max(43, b.toolbarWidths[label])
	}
	btn := button.New(button.TextOpt(label), button.A11yHint(label), button.SizeOpt(button.Small), button.OnClick(func() { b.change(fn) }), button.PainterOpt(toolbarPainter{b, b.theme, toolbarIcons[glyph], text, danger, primary}))
	w := &toolbarButton{Widget: btn, app: b, label: label, width: width}
	return p.Box(w).Width(width).Height(32)
}
func (b *preview) toolbarSeparator() widget.Widget {
	return p.Box().Width(1).Height(20).Background(b.theme.Colors.StrokeDefault)
}
func (b *preview) applyAppearance() {
	dark := b.themeMode == 2 || b.themeMode == 0 && b.gpu != nil && b.gpu.DarkMode()
	if b.theme != nil && dark == b.dark {
		return
	}
	b.dark = dark
	b.setTheme()
	if b.ui != nil {
		b.ui.SetTheme(b.theme.AsTheme())
	}
	b.dirty = true
}
func (b *preview) taskToolbar(t task) widget.Widget {
	name, glyph := "Complete", "complete"
	if t.done {
		name, glyph = "Reopen", "reopen"
	}
	return p.HBox(b.tool(glyph, name, true, false, true, func() { b.setTaskDone(b.selected, !t.done) }), b.tool("edit", "Edit", true, false, false, func() { b.editTask(false) }), b.toolbarSeparator(), b.tool("deprecate", "Deprecate", true, true, false, b.deprecateTask), b.tool("delete", "Delete", true, true, false, b.deleteTask)).Gap(5).CrossAlign(p.CrossAxisCenter)
}
func (b *preview) showAbout() {
	if native.ShowAbout() {
		return
	}
	b.showWindow()
	b.about = true
	b.tab = "Task"
	b.dirty = true
}
func (b *preview) aboutView() widget.Widget {
	return p.VBox(b.text("About Backlog", 22).Bold(), b.paragraph("Task management, project specifications and AI usage."), b.paragraph(version.FullInfo()), b.muted("Altenwald · github.com/altenwald/backlog"), b.action("Close", false, func() { b.about = false })).Gap(16).Padding(20)
}
