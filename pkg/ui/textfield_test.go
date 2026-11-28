//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/event"
	"testing"
)

func TestShortcutTextEcho(t *testing.T) {
	var f shortcutFilter
	if f.consume(event.NewKeyEvent(event.KeyPress, event.KeyA, 0, event.ModSuper)) {
		t.Fatal("shortcut must reach the field")
	}
	if !f.consume(event.NewKeyEvent(event.KeyPress, event.KeyUnknown, 'a', event.ModNone)) {
		t.Fatal("command text echo inserted")
	}
	if f.consume(event.NewKeyEvent(event.KeyPress, event.KeyUnknown, 'a', event.ModNone)) {
		t.Fatal("normal input swallowed")
	}
	f.consume(event.NewKeyEvent(event.KeyPress, event.KeyC, 0, event.ModCtrl))
	f.consume(event.NewKeyEvent(event.KeyPress, event.KeyC, 0, event.ModNone))
	if f.consume(event.NewKeyEvent(event.KeyPress, event.KeyUnknown, 'c', event.ModNone)) {
		t.Fatal("next physical key swallowed")
	}
}
