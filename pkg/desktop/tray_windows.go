//go:build windows

package desktop

import (
	"bytes"
	"encoding/binary"
	"fyne.io/systray"
	"runtime"
	"sync"
)

type windowsTray struct {
	mu         sync.Mutex
	stop       chan struct{}
	generation chan struct{}
	closed     bool
}

func Install(icon []byte, initial State) (Tray, bool, error) {
	// ICO supports an embedded PNG payload (Vista and later).
	var ico bytes.Buffer
	for _, n := range []uint16{0, 1, 1} {
		_ = binary.Write(&ico, binary.LittleEndian, n)
	}
	ico.Write([]byte{18, 18, 0, 0})
	for _, n := range []uint16{1, 32} {
		_ = binary.Write(&ico, binary.LittleEndian, n)
	}
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(icon)))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(22))
	ico.Write(icon)
	t := &windowsTray{stop: make(chan struct{})}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() { systray.SetIcon(ico.Bytes()); t.Update(initial); close(ready) }, func() {})
	}()
	<-ready
	return t, true, nil
}
func (t *windowsTray) Update(s State) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	if t.generation != nil {
		close(t.generation)
	}
	t.generation = make(chan struct{})
	generation := t.generation
	systray.ResetMenu()
	systray.SetTooltip(s.Title + " — " + s.Tooltip)
	var add func([]Item, *systray.MenuItem)
	add = func(items []Item, parent *systray.MenuItem) {
		for _, entry := range items {
			if entry.Separator {
				if parent == nil {
					systray.AddSeparator()
				} else {
					parent.AddSeparator()
				}
				continue
			}
			var item *systray.MenuItem
			if parent == nil {
				item = systray.AddMenuItem(entry.Title, entry.Title)
			} else {
				item = parent.AddSubMenuItem(entry.Title, entry.Title)
			}
			if entry.Disabled {
				item.Disable()
			}
			if entry.Checked {
				item.Check()
			}
			if entry.Action != nil {
				go func(item *systray.MenuItem, fn func()) {
					for {
						select {
						case <-generation:
							return
						case <-t.stop:
							return
						case _, ok := <-item.ClickedCh:
							if !ok {
								return
							}
							fn()
						}
					}
				}(item, entry.Action)
			}
			add(entry.Children, item)
		}
	}
	add(s.Items, nil)
}
func (t *windowsTray) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	close(t.stop)
	systray.Quit()
}
