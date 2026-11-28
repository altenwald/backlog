//go:build darwin

package desktop

import (
	"encoding/base64"
	"fmt"
	"github.com/go-webgpu/goffi/ffi"
)

type macTray struct {
	bar, item, handler uintptr
	actions            map[uintptr]func()
	closed             bool
	tracking           bool
	pending            *State
}

func nativeImage(data []byte, template bool) uintptr {
	d := send(send(cls("NSData"), "alloc"), "initWithBase64EncodedString:options:", str(base64.StdEncoding.EncodeToString(data)), uintptr(0))
	defer send(d, "release")
	img := send(send(cls("NSImage"), "alloc"), "initWithData:", d)
	if template {
		send(img, "setTemplate:", uintptr(1))
	}
	return img
}

// Install and all Tray methods run on the Cocoa thread via GoGPU OnUpdate.
func Install(icon []byte, initial State) (Tray, bool, error) {
	if err := initObjC(); err != nil {
		return nil, false, err
	}
	t := &macTray{actions: map[uintptr]func(){}}
	handlerClass := objcCall("objc_allocateClassPair", cls("NSObject"), "BacklogResidentTrayHandler", uintptr(0))
	if handlerClass == 0 {
		return nil, false, fmt.Errorf("cannot register Backlog tray handler")
	}
	callback := ffi.NewCallback(func(_ uintptr, _ uintptr, sender uintptr) {
		if fn := t.actions[send(sender, "tag")]; fn != nil {
			fn()
		}
	})
	if objcCall("class_addMethod", handlerClass, sel("activate:"), callback, "v@:@") == 0 {
		return nil, false, fmt.Errorf("cannot register tray actions")
	}

	// GoGPU owns the application loop. Explicitly end native menu tracking
	// when focus moves to another application, including when the tray was
	// opened while Backlog itself was already in the background.
	dismiss := ffi.NewCallback(func(_ uintptr, _ uintptr, notification uintptr) {
		info := send(notification, "userInfo")
		activated := send(info, "objectForKey:", str("NSWorkspaceApplicationKey"))
		if activated != 0 && send(activated, "processIdentifier") == send(send(cls("NSProcessInfo"), "processInfo"), "processIdentifier") {
			return
		}
		if !t.closed && t.item != 0 {
			send(send(t.item, "menu"), "cancelTracking")
		}
	})
	objcCall("class_addMethod", handlerClass, sel("applicationDeactivated:"), dismiss, "v@:@")

	opened := ffi.NewCallback(func(_ uintptr, _ uintptr, _ uintptr) {
		t.tracking = true
		send(send(cls("NSApplication"), "sharedApplication"), "activateIgnoringOtherApps:", uintptr(1))
	})
	ended := ffi.NewCallback(func(_ uintptr, _ uintptr, _ uintptr) { t.tracking = false })
	objcCall("class_addMethod", handlerClass, sel("menuWillOpen:"), opened, "v@:@")
	objcCall("class_addMethod", handlerClass, sel("menuDidClose:"), ended, "v@:@")
	objcCall("objc_registerClassPair", handlerClass)
	t.handler = send(send(handlerClass, "alloc"), "init")
	center := send(cls("NSNotificationCenter"), "defaultCenter")
	send(center, "addObserver:selector:name:object:", t.handler, sel("applicationDeactivated:"), str("NSApplicationDidResignActiveNotification"), uintptr(0))
	workspaceCenter := send(send(cls("NSWorkspace"), "sharedWorkspace"), "notificationCenter")
	send(workspaceCenter, "addObserver:selector:name:object:", t.handler, sel("applicationDeactivated:"), str("NSWorkspaceDidActivateApplicationNotification"), uintptr(0))
	t.bar = send(cls("NSStatusBar"), "systemStatusBar")
	t.item = send(t.bar, "statusItemWithLength:", float64(-1))
	send(t.item, "retain")
	// Restore an item that macOS may have remembered as hidden.
	send(t.item, "setVisible:", uintptr(1))
	img := nativeImage(icon, true)
	if img == 0 {
		t.Close()
		return nil, false, fmt.Errorf("cannot load tray icon")
	}
	defer send(img, "release")
	button := send(t.item, "button")
	send(button, "setImage:", img)
	send(button, "setImagePosition:", uintptr(2))
	send(button, "setAccessibilityLabel:", str("Backlog"))
	t.Update(initial)
	return t, true, nil
}
func (t *macTray) Update(s State) {
	if t.closed {
		return
	}
	if t.tracking {
		t.pending = &s
		return
	}
	button := send(t.item, "button")
	send(button, "setTitle:", str(" "+s.Title))
	send(t.item, "setVisible:", uintptr(1))
	send(button, "setToolTip:", str(s.Tooltip))
	actions := map[uintptr]func(){}
	next := uintptr(1)
	var build func([]Item) uintptr
	build = func(items []Item) uintptr {
		menu := send(send(cls("NSMenu"), "alloc"), "initWithTitle:", str("Backlog"))
		send(menu, "setAutoenablesItems:", uintptr(0))
		for _, entry := range items {
			if entry.Separator {
				send(menu, "addItem:", send(cls("NSMenuItem"), "separatorItem"))
				continue
			}
			item := send(send(cls("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", str(entry.Title), sel("activate:"), str(""))
			send(item, "setTarget:", t.handler)
			send(item, "setTag:", next)
			actions[next] = entry.Action
			next++
			enabled := uintptr(1)
			if entry.Disabled {
				enabled = 0
			}
			send(item, "setEnabled:", enabled)
			if entry.Checked {
				send(item, "setState:", uintptr(1))
			}
			if len(entry.Image) > 0 {
				img := nativeImage(entry.Image, false)
				send(item, "setImage:", img)
				send(img, "release")
			}
			if len(entry.Children) > 0 {
				child := build(entry.Children)
				send(item, "setSubmenu:", child)
				send(child, "release")
			}
			send(menu, "addItem:", item)
			send(item, "release")
		}
		return menu
	}
	menu := build(s.Items)
	send(menu, "setDelegate:", t.handler)
	t.actions = actions
	send(t.item, "setMenu:", menu)
	send(menu, "release")
}
func (t *macTray) Close() {
	if t.closed {
		return
	}
	t.closed = true
	if t.item != 0 {
		send(t.bar, "removeStatusItem:", t.item)
		send(t.item, "release")
	}
	if t.handler != 0 {
		send(send(cls("NSNotificationCenter"), "defaultCenter"), "removeObserver:", t.handler)
		send(send(send(cls("NSWorkspace"), "sharedWorkspace"), "notificationCenter"), "removeObserver:", t.handler)
		send(t.handler, "release")
	}
	t.actions = nil
}

func (t *macTray) ShowMenu() {
	if !t.closed {
		// Let AppKit anchor the menu to its status-bar button, not to the
		// last event (a redraw wake-up has no meaningful pointer location).
		send(send(t.item, "button"), "performClick:", uintptr(0))
	}
}

// Preserve GoGPU's application delegate and add Dock reopening to it.
func (t *macTray) OnReopen(open func()) {
	app := send(cls("NSApplication"), "sharedApplication")
	delegate := send(app, "delegate")
	if delegate == 0 {
		return
	}
	callback := ffi.NewCallback(func(_ uintptr, _ uintptr, _ uintptr, _ uintptr) uintptr {
		if !t.closed {
			open()
		}
		return 1
	})
	objcCall("class_addMethod", objcCall("object_getClass", delegate), sel("applicationShouldHandleReopen:hasVisibleWindows:"), callback, "B@:@B")
}

// Flush applies refreshes only after AppKit has finished tracking the old menu.
func (t *macTray) Flush() {
	if !t.tracking && t.pending != nil {
		state := *t.pending
		t.pending = nil
		t.Update(state)
	}
}
