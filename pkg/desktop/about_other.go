//go:build !darwin

package desktop

// Other platforms use the desktop UI fallback.
func ShowAbout() bool { return false }
