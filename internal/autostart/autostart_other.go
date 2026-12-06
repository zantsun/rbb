//go:build !windows

package autostart

// Enabled reports whether login autostart is set (never, off Windows).
func Enabled() (bool, error) { return false, nil }

// Enable is a no-op off Windows.
func Enable() error { return nil }

// Disable is a no-op off Windows.
func Disable() error { return nil }
