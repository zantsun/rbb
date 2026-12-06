//go:build windows

package tray

import (
	"sync"

	"github.com/energye/systray"
)

var (
	mu            sync.Mutex
	mShow, mQuit  *systray.MenuItem
	pendingLabels *Labels
)

// Start runs the tray icon. It blocks until Stop is called, so run it in a
// goroutine. A left click or the Show menu item calls OnShow; Quit calls
// OnQuit.
func Start(opts Options) {
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTitle("Rust Big Brother")
		if opts.Tooltip != "" {
			systray.SetTooltip(opts.Tooltip)
		} else {
			systray.SetTooltip("Rust Big Brother")
		}

		mu.Lock()
		l := opts.Labels
		if pendingLabels != nil {
			l = *pendingLabels
		}
		mShow = systray.AddMenuItem(l.Show, l.ShowTip)
		systray.AddSeparator()
		mQuit = systray.AddMenuItem(l.Quit, l.QuitTip)
		mu.Unlock()

		mShow.Click(func() {
			if opts.OnShow != nil {
				opts.OnShow()
			}
		})
		mQuit.Click(func() {
			if opts.OnQuit != nil {
				opts.OnQuit()
			}
		})
		systray.SetOnClick(func(systray.IMenu) {
			if opts.OnShow != nil {
				opts.OnShow()
			}
		})
	}, func() {})
}

// SetLabels retitles the menu, e.g. after a language switch. Labels set before
// the menu exists are applied when it is built.
func SetLabels(l Labels) {
	mu.Lock()
	defer mu.Unlock()
	if mShow == nil {
		pendingLabels = &l
		return
	}
	mShow.SetTitle(l.Show)
	mShow.SetTooltip(l.ShowTip)
	mQuit.SetTitle(l.Quit)
	mQuit.SetTooltip(l.QuitTip)
}

// Stop removes the tray icon and ends Start.
func Stop() { systray.Quit() }
