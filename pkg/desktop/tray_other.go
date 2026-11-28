//go:build !darwin && !windows && !linux

package desktop

// Keep the window closeable when no native tray host is installed.
func Install(icon []byte, initial State) (Tray, bool, error) { return nil, false, nil }
