// Package tray shows a system-tray icon with a Show/Quit menu. The real
// implementation is Windows-only (energye/systray); other platforms get no-ops
// so the core still builds and tests cross-platform.
package tray

import _ "embed"

//go:embed icon.ico
var icon []byte

// Labels are the localised menu texts.
type Labels struct {
	Show, ShowTip, Quit, QuitTip string
}

// Options configures the tray icon and its menu callbacks.
type Options struct {
	Tooltip string
	Labels  Labels
	OnShow  func()
	OnQuit  func()
}
