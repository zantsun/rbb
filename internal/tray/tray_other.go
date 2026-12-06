//go:build !windows

package tray

// Start is a no-op off Windows.
func Start(Options) {}

// Stop is a no-op off Windows.
func Stop() {}

// SetLabels is a no-op off Windows.
func SetLabels(Labels) {}
