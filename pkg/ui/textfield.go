//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/widget"
)

// The pinned toolkit checks Ctrl for editing shortcuts on every platform.
// Translate macOS Command shortcuts without changing text or mouse events.
type desktopTextField struct {
	*textfield.Widget
	shortcut shortcutFilter
}

func newTextField(opts ...textfield.Option) *desktopTextField {
	return &desktopTextField{Widget: textfield.New(opts...)}
}
func (w *desktopTextField) Event(ctx widget.Context, e event.Event) bool {
	if key, ok := e.(*event.KeyEvent); ok && w.shortcut.consume(key) {
		return true
	}
	if key, ok := e.(*event.KeyEvent); ok && key.Modifiers().IsSuper() {
		e = event.NewKeyEvent(key.KeyType, key.Key, 0, (key.Modifiers()&^event.ModSuper)|event.ModCtrl)
	}
	return w.Widget.Event(ctx, e)
}

// OnTextInput in the pinned event bridge omits modifiers. Suppress the text
// echo of a command shortcut without swallowing the following typed character.
type shortcutFilter struct{ pending rune }

func (f *shortcutFilter) consume(e *event.KeyEvent) bool {
	if e.KeyType == event.KeyRelease {
		return false
	}
	if e.Key == event.KeyUnknown && e.Rune != 0 {
		pending := f.pending
		f.pending = 0
		return pending != 0 && e.Rune == pending
	}
	if e.Modifiers().HasAny(event.ModCtrl | event.ModSuper) {
		switch e.Key {
		case event.KeyA:
			f.pending = 'a'
		case event.KeyC:
			f.pending = 'c'
		case event.KeyV:
			f.pending = 'v'
		case event.KeyX:
			f.pending = 'x'
		case event.KeyZ:
			f.pending = 'z'
		}
	} else if e.Key >= event.KeyA && e.Key <= event.KeyZ {
		f.pending = 0
	}
	return false
}
