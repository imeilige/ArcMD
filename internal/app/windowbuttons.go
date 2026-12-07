package app

import (
	"runtime"

	"github.com/Ciao1019/ArcMD/internal/dbview"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	windowButtonSize   = 30
	windowButtonGap    = 2
	windowDividerPad   = 6
	windowDividerWidth = 1
	windowButtonsLead  = windowDividerPad*2 + windowDividerWidth
	windowButtonsWidth = windowButtonsLead + 3*windowButtonSize + 2*windowButtonGap
	windowCaptionInset = 8
	splitPaneBarInset  = 5
)

type captionWindow interface {
	IsFullScreen() bool
	IsMaximized() bool
	Minimize()
	ToggleMaximize()
	Close()
}

var _ captionWindow = (*mygo.Window)(nil)

func (a *App) splitViewActive() bool {
	return a.split != nil && !(a.spaceForm.open && a.spaceForm.id == "") && !a.updates.whatsNewOpen
}

func (a *App) captionWindow() captionWindow {
	if a.testCaptionWindow != nil {
		return a.testCaptionWindow
	}
	if a.win != nil && hasAppWindowControls() {
		return a.win
	}
	return nil
}

func (a *App) docCaptionWindow(w *docWindow) captionWindow {
	if a.testCaptionWindow != nil {
		return a.testCaptionWindow
	}
	if w != nil {
		if win, ok := w.win.(*mygo.Window); ok && hasAppWindowControls() {
			return win
		}
	}
	return nil
}

func (a *App) captionWidth() float32 {
	if win := a.captionWindow(); win != nil && !win.IsFullScreen() {
		return windowButtonsWidth
	}
	return 0
}

func docHasFullscreenModal(d *document) bool {
	return d != nil && d.ed != nil && d.ed.HasFullscreenModal()
}

func (a *App) mainDocHasFullscreenModal() bool {
	if a.splitViewActive() {
		for _, p := range a.split.panes {
			if docHasFullscreenModal(p.doc) {
				return true
			}
		}
		return false
	}
	return docHasFullscreenModal(a.doc)
}

// captionBlocked reports whether a modal backdrop or top-right menu covers
// the main window's caption controls, so Windows 11 Snap Layouts are not
// surfaced over occluded UI.
func (a *App) captionBlocked() bool {
	return a.palette.open || a.newModal.open || a.settingsOpen || a.toolbarModal.open ||
		a.replace.open || a.tagRename.open || a.versions.open || a.cleanupModal.open ||
		a.webClipModal.open || a.updates.communityOpen || a.updates.sponsorOpen ||
		a.pdfExport != nil || a.imgExport != nil || a.docxExport != nil ||
		a.pluginModalOpen() || a.gitChanges.open || (a.mergeUI.open && a.mergeUI.session != nil) ||
		a.unsaved.open || a.tour.open ||
		(a.dbPeek.open && a.dbPeek.mode == dbview.OpenCenterPeek) ||
		a.mainDocHasFullscreenModal() ||
		a.moreMenuOpen
}

func (a *App) docCaptionBlocked(d *document) bool {
	return (a.dbPeek.open && a.dbPeek.mode == dbview.OpenCenterPeek) ||
		(a.unsaved.open && len(a.unsaved.docs) == 1 && a.unsaved.docs[0] == d) ||
		docHasFullscreenModal(d)
}

func (a *App) mainWindowButtons(c *ui.Context) {
	if a.captionWidth() == 0 {
		return
	}
	bar := c.TitleBar()
	top := (max(bar.Height, 46) - windowButtonSize) / 2
	right := float32(windowCaptionInset)
	theme := c.Theme()
	splitActive := a.splitViewActive()
	switch {
	case a.focus, splitActive && a.folded() && a.qa.shown <= 0.5:
		top = (max(bar.Height, 36) - windowButtonSize) / 2
	case splitActive && !a.folded() && a.qa.shown <= 0.5:
		top = windowCaptionInset + (36-windowButtonSize)/2
		right = windowCaptionInset + splitPaneBarInset
		theme = a.documentTheme(a.paperDark)
	}
	// The document tabs push the page toolbar down; the client-owned caption
	// controls follow it so they line up with the toolbar's rightmost button.
	if a.tabsShown() && a.qa.shown <= 0.5 {
		top += tabBarHeight
	}
	ui.Row(c.Key("caption-host")).Absolute().Right(right).Top(top).Children(func() {
		windowButtons(c, a.captionWindow(), theme, !a.captionBlocked())
	})
}

// tabsShown reports whether the tab strip is part of the current layout.
func (a *App) tabsShown() bool {
	if a.focus {
		return false
	}
	sp := a.state.ActiveSpace()
	return sp != nil && len(a.session(sp.ID).tabs) > 0
}

// windowButtons adds client-owned controls to an existing toolbar, rather
// than creating a title row above the application.
func windowButtons(c *ui.Context, win captionWindow, t *ui.Theme, allowSnap bool) {
	if win == nil || win.IsFullScreen() {
		return
	}
	ui.Row(c.Key("window-controls")).Shrink(0).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(windowDividerWidth).Height(14).Margin(0, windowDividerPad, 0, windowDividerPad).
			Background(separator(t)).IgnoreInput(true)
		ui.Row(c).Shrink(0).Gap(windowButtonGap).AlignItems(ui.Center).Children(func() {
			caption := func(key string, icon *ui.SVG, fontSize float32, label string, danger, maximize bool, action func()) {
				label = i18n.T(label)
				b := ui.Box(c.Key(key)).Size(windowButtonSize, windowButtonSize).Radius(8).Center().
					Shrink(0).Focusable().Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
				if maximize && allowSnap {
					b.MaximizeButton()
				}
				if !(runtime.GOOS == "windows" && maximize) {
					b.Tooltip(label)
				}
				fg := t.Text.Alpha(0.72)
				if b.Hovered() || b.Pressed() {
					if danger {
						var bg ui.Color
						bg, fg = captionCloseColors(t, b.Pressed())
						b.Background(bg)
					} else {
						b.Background(hoverFill(t))
						fg = t.Text
					}
				}
				b.Children(func() { ui.Icon(c, icon).FontSize(fontSize).TextColor(fg) })
				if b.Clicked() {
					action()
				}
			}
			caption("minimize", iconMinus, 15, "最小化窗口", false, false, win.Minimize)
			if win.IsMaximized() {
				caption("maximize", lucideIcons["copy"], 13, "还原窗口", false, true, win.ToggleMaximize)
			} else {
				caption("maximize", lucideIcons["square"], 13, "最大化窗口", false, true, win.ToggleMaximize)
			}
			caption("close", iconX, 16, "关闭窗口", true, false, win.Close)
		})
	})
}
