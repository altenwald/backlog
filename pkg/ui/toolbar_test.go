//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
	"testing"
	"time"
)

func TestToolbarHoverIsStableAndPreservesActivation(t *testing.T) {
	ctx := widget.NewContext()
	b := &preview{}
	clicks := 0
	w := &toolbarButton{Widget: button.New(button.OnClick(func() { clicks++ })), app: b, label: "New task"}
	w.SetBounds(geometry.NewRect(0, 0, 32, 32))
	enter := &event.MouseEvent{MouseType: event.MouseEnter}
	w.Event(ctx, enter)
	since := b.hoverSince
	for range 10 {
		w.Event(ctx, enter)
		w.Event(ctx, &event.MouseEvent{MouseType: event.MouseMove})
	}
	if b.hoverTool != w || b.hoverSince != since {
		t.Fatal("hover restarted while remaining over button")
	}
	if ctx.OverlayManager() != nil {
		t.Fatal("tooltips must not create an interactive overlay")
	}
	w.SetFocused(true)
	w.Event(ctx, &event.KeyEvent{KeyType: event.KeyPress, Key: event.KeyEnter})
	w.Event(ctx, &event.KeyEvent{KeyType: event.KeyRelease, Key: event.KeyEnter})
	if clicks != 1 || b.hoverTool != nil {
		t.Fatal("keyboard click failed to activate or hide tooltip")
	}
	w.Event(ctx, enter)
	w.Unmount()
	if b.hoverTool != nil {
		t.Fatal("stale tooltip after removing button")
	}
}
func TestAppearanceThumbMovesBetweenModes(t *testing.T) {
	now := time.Now()
	b := &preview{themeMode: 0}
	start, _ := b.appearanceThumb(now)
	if start != 1 {
		t.Fatal("system must be the middle position")
	}
	b.appearanceFrom = start
	b.appearanceStart = now
	b.themeMode = 2
	mid, moving := b.appearanceThumb(now.Add(90 * time.Millisecond))
	if !moving || mid <= 1 || mid >= 2 {
		t.Fatalf("missing animation: %v %v", mid, moving)
	}
	end, moving := b.appearanceThumb(now.Add(200 * time.Millisecond))
	if moving || end != 2 {
		t.Fatal("thumb did not settle on dark")
	}
}

func TestToolbarButtonBoundsIncludeIconAndText(t *testing.T) {
	for _, label := range []string{"Reopen", "Deprecate", "Delete"} {
		t.Run(label, func(t *testing.T) {
			b := &preview{}
			b.setTheme()
			ctx := widget.NewContext()
			canvas := &uitest.MockCanvas{}
			painter := toolbarPainter{app: b, theme: b.theme, glyph: toolbarIcons["delete"], label: label}
			painter.PaintButton(canvas, button.PaintState{Bounds: geometry.NewRect(0, 0, 200, 32)})
			width := b.toolbarWidths[label]
			w := &toolbarButton{Widget: button.New(button.TextOpt(label), button.PainterOpt(painter)), width: width}
			size := w.Layout(ctx, geometry.Loose(geometry.Sz(width, 32)))
			w.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
			canvas.Texts = nil
			w.Draw(ctx, canvas)
			if size.Width != width {
				t.Fatalf("inner button shrank: %v, expected %v", size.Width, width)
			}
			text := canvas.Texts[0]
			if text.Bounds.Width() < canvas.MeasureText(label, 13, false)+8 {
				t.Fatal("text has no right padding inside button")
			}
		})
	}
}
