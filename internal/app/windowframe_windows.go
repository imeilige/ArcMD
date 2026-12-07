//go:build windows

package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func applyWindowsFrameOptions(opts mygo.WindowOptions) mygo.WindowOptions {
	if opts.TitleBarStyle == mygo.TitleBarHidden || opts.TitleBarStyle == mygo.TitleBarHiddenInset {
		// Hide MyGo's flush-right native caption strip so ArcMD draws window
		// controls centered in its own toolbar with a right-edge inset and
		// Space-theme ink, while keeping shadow, rounded corners, vibrancy,
		// top-edge resizing, and Windows 11 Snap Layouts (via MaximizeButton).
		opts.HideWindowButtons = true
	}
	return opts
}

func newAppWindow(opts mygo.WindowOptions, view func(*ui.Context)) *mygo.Window {
	opts = applyWindowsFrameOptions(opts)
	opts.Content = ui.View(view)
	return mygo.NewWindow(opts)
}

func hasAppWindowControls() bool { return true }
