//go:build !darwin || !cgo

package trayquota

// Native menus on other platforms use the ten block-element text fallback.
func Install() {}
