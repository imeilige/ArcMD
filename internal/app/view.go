package app

import (
	"fmt"
	"math"
	"path"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/dbview"
	"github.com/Ciao1019/ArcMD/internal/diag"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// sidebarWidth matches the reference Zen profile's 230 CSS-pixel sidebar.
	sidebarWidth = 230
	// sidebarMainMin keeps a usable document pane when a wide saved sidebar
	// meets a narrow window. The sidebar's own preference is not rewritten.
	sidebarMainMin = 320
	// slide is how long the sidebar takes to fold and unfold.
	slide = 240 * time.Millisecond
	// peekDelay lets the pointer cross the floating panel's small outer gap.
	peekDelay = 160 * time.Millisecond
	// tabBarHeight is the document tab strip above the page toolbar.
	tabBarHeight = 40
)

type sidebarResizeState struct {
	dragging bool
	start    float32
	dist     float32
}

// sidebarWidthForWindow is the sidebar width used by this frame. The stored
// preference stays put when a narrow window clamps it, so widening the window
// restores the reader's chosen width.
func (a *App) sidebarWidthForWindow(winW float32) float32 {
	w := a.prefs.EffectiveSidebarWidth()
	if winW > 0 {
		w = min(w, max(sidebarMainMin/2, winW-sidebarMainMin))
	}
	return max(prefs.MinSidebarWidth, w)
}

// sidebarLayoutWidth is the width last chosen for this frame. It is only a
// fallback guard for callbacks reached before the first View.
func (a *App) sidebarLayoutWidth() float32 {
	if a.sidebarW > 0 {
		return a.sidebarW
	}
	return sidebarWidth
}

// Content returns the window's content: the view of the app.
func (a *App) Content() *ui.Content { return ui.View(a.View) }

func (a *App) docTitleForDiag() string {
	if a.doc == nil {
		return ""
	}
	return a.doc.title()
}

func (a *App) spaceNameForDiag() string {
	if a.doc != nil && a.doc.space != nil {
		return a.doc.space.Name
	}
	if sp := a.state.ActiveSpace(); sp != nil {
		return sp.Name
	}
	return ""
}

// View builds the window from the state, every frame.
func (a *App) View(c *ui.Context) {
	frameStart := time.Now()
	if diag.Enabled() && !a.diagFrame.IsZero() {
		if gap := frameStart.Sub(a.diagFrame); gap >= 100*time.Millisecond {
			diag.Logf("app.frame.gap", "gap=%s doc=%q", gap.Round(time.Millisecond), a.docTitleForDiag())
		}
	}
	a.diagFrame = frameStart
	defer diag.Slow("app.frame", frameStart, 20*time.Millisecond, func() string {
		return fmt.Sprintf("doc=%q space=%q focus=%v", a.docTitleForDiag(), a.spaceNameForDiag(), a.focus)
	})
	a.services = c.Services()
	a.now, a.reduceMotion = c.Now(), c.Preferences().ReduceMotion
	a.applyPendingDatabasePeekMode()
	winW, _ := c.Size()
	a.sidebarW = a.sidebarWidthForWindow(winW)
	if winW > 0 {
		a.narrowTick(winW)
	}
	a.splitResizing = false
	a.qa.resizing = false
	a.carried, a.carrying = a.carrying, nil
	if a.carrying == nil && a.carried == nil && a.picksSpace != "" {
		if active := a.state.ActiveSpace(); active == nil || a.picksSpace != active.ID {
			a.clearPicks("")
		}
	}
	a.syncOpen()
	a.overClosed, a.overClose = a.overClose, place{}
	a.fileDrop.over = false
	a.fileDrop.targetKind = fileDropNone
	a.fileDrop.targetDir = ""
	a.fileDrop.targetName = ""
	clear(a.tour.marks)
	a.shortcuts(c)
	// Finish swipe and spring state before deriving the chrome and paper,
	// so even the landing frame uses one consistent space and position.
	a.pagerTick(c)
	a.tourTheme()
	sp := a.state.ActiveSpace()
	base := c.Theme()
	a.docTheme = base
	th := space.ThemeOf(sp)
	if f := &a.spaceForm; f.open && (f.id == "" || sp != nil && f.id == sp.ID) {
		f.syncTimeGradient()
		th = f.theme // the space being made or edited shows its look at once
	}
	sunNow := today()
	a.paperLook = lookOfAt(th, base.Dark, sunNow)
	a.look = a.paperLook
	a.paperDark = a.paperLook.Dark
	if th.IsTimeGradient() {
		a.paperDark = space.SunPaperDark(sunNow)
		c.After(time.Minute - time.Duration(sunNow.Second())*time.Second)
	}
	if !a.spaceForm.open && a.pager.moving() {
		// Paging, the window's tint is the two spaces either side mixed.
		pos := a.pagerShown(c.Now())
		last := float64(len(a.state.Spaces) - 1)
		pos = min(max(pos, 0), last)
		lo := int(pos)
		hi := min(lo+1, int(last))
		x := lookOfAt(space.ThemeOf(a.state.Spaces[lo]), base.Dark, sunNow)
		y := lookOfAt(space.ThemeOf(a.state.Spaces[hi]), base.Dark, sunNow)
		a.look = mixLooks(x, y, float32(pos-float64(lo)))
	}
	t := spaceTheme(base, a.look)
	c.SetTheme(t)
	c.SetMenuPresentation(ui.PopoverMenus)
	dbview.SetMenuAccent(accentFill(a.look))
	a.syncTree()
	a.syncWatches()
	post := a.asyncPost()
	visibleDocs := make(map[*document]bool, 4)
	for _, vd := range a.visibleDocuments() {
		visibleDocs[vd] = true
	}
	for _, d := range a.residentDocuments() {
		a.withDocument(d, func() {
			if a.autosaveEnabled() {
				d.autosaveWith(c, post)
			} else {
				d.pollAsyncSave()
			}
			a.syncSavedSearch(d)
			a.followTitle()
			a.syncExcerpts(a.doc)
		})
		if !visibleDocs[d] {
			d.evictBackgroundImages()
		} else if a.win != nil {
			d.releaseShownImagePixels(c.Now())
		}
		if d.justSaved {
			d.justSaved = false
			if d.space != nil {
				a.onDocumentSaved(d.space.ID)
				if !d.isDatabase() {
					a.refreshOpenDatabases(d.space.ID)
				}
			}
		}
	}
	a.pluginSyncTick(c)
	a.styleConfigTick(c)
	for _, n := range a.notices {
		c.Toast(n)
	}
	a.notices = a.notices[:0]
	for _, n := range a.deferredNotices {
		c.Toast(fmt.Sprintf(i18n.T(n.format), n.args...))
	}
	a.deferredNotices = a.deferredNotices[:0]
	for _, u := range a.undos {
		c.AddToast(u)
	}
	a.undos = a.undos[:0]
	frame := ui.Row(c).Fill().AlignItems(ui.Stretch)
	vibrant := c.Vibrancy()
	if vibrant {
		c.Root().Background(ui.Transparent)
	}
	look := a.look
	frame.Draw(func(p *ui.Painter, r ui.Rect) { look.paint(p, r, 0, vibrant) })
	if sp != nil && !a.modalBlocksSidebarKeys() {
		if frame.FileDragOver() {
			a.setFileDropOver(fileDropWindow, "", sp.Name)
		}
		if files := frame.DroppedFiles(); len(files) > 0 {
			a.importDroppedFiles(sp, "", files)
		}
	}
	var docked float32
	frame.Children(func() {
		if a.focus {
			a.dockSliding = false
			a.focusView(c)
			return
		}
		// The docked sidebar slides as it folds: its column narrows while
		// what is in it keeps its width, cut by the column.
		dock := ui.Column(c.Key("dock")).Shrink(0).Clip()
		target := a.sidebarW
		if a.folded() {
			target = 0
		}
		inner := a.sidebarW
		if a.library.open {
			// The library takes over the sidebar, widened for its rail,
			// shown even when the sidebar is folded away.
			inner = a.libraryWidth(winW)
			target = inner
		}
		if a.sidebarResize.dragging && !a.folded() && !a.library.open {
			docked = target
		} else {
			docked = dock.Animate("width", target, slide)
		}
		a.dockSliding = docked != target
		dock.Width(docked).Hidden(docked < 0.5).Children(func() {
			if docked < 0.5 {
				return
			}
			if a.library.open {
				a.libraryView(c, inner)
				return
			}
			side := ui.Column(c.Key("side")).Width(a.sidebarW).Grow(1)
			// Back from the library, the spaces fade in again, as Arc's.
			pose := ui.Pose{}
			if a.library.frames == 0 {
				pose.Fade = 1
			}
			side.AnimatePose(pose, ui.Animation{Duration: librarySlideIn, Ease: ui.EaseOut})
			if a.library.frames++; a.library.frames == 1 {
				c.AnimationFrame()
			}
			side.Children(func() { a.sidebar(c, false) })
		})
		a.main(c, docked)
		a.sidebarResizeHandle(c, docked, winW)
	})
	a.mainWindowButtons(c)
	if a.folded() && docked < 0.5 && !a.library.open && !a.focus {
		a.peekSidebar(c)
	} else {
		a.peek = false
		a.peekLeave = time.Time{}
	}
	a.dragOverlayView(c)
	a.fileDropOverlayView(c)
	a.previewView(c)
	a.paletteView(c)
	a.newModalView(c)
	a.webClipModalView(c)
	a.settingsView(c)
	a.customToolbarView(c)
	a.replaceHistoryTick(c)
	a.replaceView(c)
	a.tagRenameView(c)
	a.versionsView(c)
	a.attachmentCleanupView(c)
	a.assetsDirNameView(c)
	a.communityGroupView(c)
	a.sponsorView(c)
	a.pdfExportView(c)
	a.imageExportView(c)
	a.docxExportView(c)
	a.pluginSettingsView(c)
	a.pluginInstallConfirmView(c)
	a.pluginMarkdownView(c)
	a.gitChangesView(c)
	a.mergeView(c)
	a.unsavedPromptView(c)
	a.qaHistoryDeleteModal(c)
	a.databasePeekModal(c)
	a.tourView(c)
	if a.captureSplits() {
		a.saveState()
	}
	a.clearStartupGuard()
}

// shortcuts handles the window's keys.
func (a *App) shortcuts(c *ui.Context) {
	if a.recording != "" || a.tour.open {
		return // the settings take the next key, the tour its own
	}
	if a.qa.open && a.qa.historyOpen && a.qa.historyDeleteID == "" && !a.modalOrOverlayBlocksEsc() && c.Shortcut(0, ui.KeyEscape) {
		if a.qa.historySearchOpen {
			a.qa.historySearchOpen = false
			a.qa.historyQuery = ""
		} else {
			a.closeQAHistory()
		}
		return
	}
	if len(a.picks) > 0 && !a.modalOrOverlayBlocksEsc() && c.Shortcut(0, ui.KeyEscape) {
		a.clearPicks("")
		return
	}
	switch {
	case a.pressed(c, "close-tab"):
		a.closeActiveTab()
	case a.pressed(c, "palette"):
		a.openPalette()
	case a.pressed(c, "split-add"):
		a.addSplitPane()
	case a.pressed(c, "split-close"):
		if a.split != nil {
			a.closePane(a.split.active)
		}
	case a.pressed(c, "split-next"):
		a.cyclePane()
	case a.pressed(c, "new-doc"):
		a.newDoc(a.currentDir())
	case a.pressed(c, "new-board"):
		a.newWhiteboard(a.currentDir())
	case a.pressed(c, "new-database"):
		a.newDatabase(a.currentDir())
	case a.pressed(c, "new-folder"):
		a.newFolder(a.currentDir())
	case a.pressed(c, "daily"):
		a.openDaily()
	case a.pressed(c, "replace-all"):
		a.openReplaceAll()
	case a.pressed(c, "sidebar"):
		a.toggleSidebar()
	case a.pressed(c, "focus"):
		a.toggleFocus()
	case a.pressed(c, "source"):
		a.toggleSource()
	case a.pressed(c, "back"):
		a.goHistory(-1)
	case a.pressed(c, "forward"):
		a.goHistory(1)
	case a.pressed(c, "prev-space"), c.Shortcut(0, ui.KeyBack):
		a.stepSpace(-1)
	case a.pressed(c, "next-space"), c.Shortcut(0, ui.KeyForward):
		a.stepSpace(1)
	case a.pressed(c, "reload"):
		a.reload()
	case a.pressed(c, "save"):
		a.saveNow()
	case a.pressed(c, "settings"):
		a.openSettings(tabGeneral)
	case a.pressed(c, "overview"):
		a.toggleOverview()
	case a.pressed(c, "space-home"):
		a.openSpaceHome()
	case a.pressed(c, "library"):
		a.toggleLibrary()
	case a.pressed(c, "outline"):
		a.toggleOutline()
	case a.pressed(c, "mindmap"):
		a.toggleActiveDocumentMap()
	case a.pressed(c, "minimap"):
		a.toggleMinimap()
	case a.pressed(c, "full-width"):
		a.toggleFullWidth()
	case !a.overlayBlocksZoom() && (a.updates.whatsNewOpen || a.canZoomPage(a.doc)) && a.pressed(c, "zoom-in"):
		a.stepPageZoom(1)
	case !a.overlayBlocksZoom() && (a.updates.whatsNewOpen || a.canZoomPage(a.doc)) && a.pressed(c, "zoom-out"):
		a.stepPageZoom(-1)
	case !a.overlayBlocksZoom() && (a.updates.whatsNewOpen || a.canZoomPage(a.doc)) && a.pressed(c, "zoom-reset"):
		a.resetPageZoom()
	case a.pressed(c, "bookmark"):
		a.toggleBookmarkAtCaret()
	case a.pressed(c, "bookmarks"):
		a.openBookmarks()
	case a.pressed(c, "prev-bookmark"):
		a.stepBookmark(-1)
	case a.pressed(c, "next-bookmark"):
		a.stepBookmark(1)
	case a.pressed(c, "history"):
		a.openVersions()
	case a.pressed(c, "ask"):
		a.toggleQA()
	case a.pressed(c, "export-pdf"):
		a.exportPDF()
	}
	keys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, k := range keys {
		if i < splitLimit && c.Shortcut(ui.Ctrl|ui.Shift, k) {
			a.focusPane(i, true)
		}
		if (!a.isComboBound(combo(ui.Cmd, k)) && c.Shortcut(ui.Cmd, k)) ||
			(ui.Cmd != ui.Ctrl && !a.isComboBound(combo(ui.Ctrl, k)) && c.Shortcut(ui.Ctrl, k)) {
			a.switchSpaceAt(i)
		}
	}
}

// currentDir is the folder new documents go in: the open document's.
func (a *App) currentDir() string {
	if a.doc == nil || a.doc.space != a.state.ActiveSpace() {
		return ""
	}
	if dir := path.Dir(a.doc.rel); dir != "." {
		return dir
	}
	return ""
}

// peekSidebar shows the folded sidebar over the content while the pointer
// is at the window's left edge or over it, as Arc does.
func (a *App) peekSidebar(c *ui.Context) {
	t := c.Theme()
	x, _, inside := c.Root().PointerPosition()
	// Test the final panel area, so moving into it during the slide does
	// not close it before the animated panel reaches the pointer.
	over := inside && (x < 8 || a.peek && x < a.sidebarW+12)
	switch {
	case a.palette.open || a.settingsOpen:
		a.peek = false
		a.peekLeave = time.Time{}
	case over || a.renaming != "":
		a.peek = true
		a.peekLeave = time.Time{}
	case a.peek:
		if a.peekLeave.IsZero() {
			a.peekLeave = c.Now().Add(peekDelay)
		}
		if wait := a.peekLeave.Sub(c.Now()); wait > 0 {
			c.After(wait)
		} else {
			a.peek = false
			a.peekLeave = time.Time{}
		}
	}
	look := a.look
	ui.Overlay(c, func() {
		_, h := c.Size()
		panel := ui.Column(c.Key("peek")).Absolute().Left(6).Top(6).Width(a.sidebarW).Height(h-12).
			Radius(12).Background(a.look.opaqueTop()).Border(1, t.Border.Alpha(0.5)).
			Draw(func(p *ui.Painter, r ui.Rect) { look.paint(p, r, 12, false) }).
			Shadow(0, 10, 32, 0, black.Alpha(0.28)).Clip()
		target := float32(0)
		if a.peek {
			target = 1
		}
		v := panel.Animate("in", target, 150*time.Millisecond)
		panel.Translate(-(a.sidebarW+24)*(1-v), 0).Hidden(v < 0.01 && !a.peek)
		panel.Children(func() { a.sidebar(c, true) })
	})
}

// sidebarResizeHandle puts a narrow drag target on the seam between the
// docked sidebar and the document. It is drawn over both surfaces, so the
// pointer can grab it anywhere down the window without stealing the sidebar
// rows or the document's text selection.
func (a *App) sidebarResizeHandle(c *ui.Context, docked, winW float32) {
	if a.folded() || a.library.open || docked < 0.5 || a.carrying != nil {
		a.sidebarResize = sidebarResizeState{}
		return
	}
	t := c.Theme()
	handle := ui.Box(c.Key("sidebar-resize")).Absolute().Left(docked - 5).Top(0).Bottom(0).Width(10).
		Focusable().Role(ui.RoleSplitter).
		Label(i18n.T("调整侧边栏宽度")).
		Tooltip(i18n.T("拖动调整宽度；双击恢复默认")).
		Cursor(ui.CursorResizeEW)
	active := handle.Hovered() || handle.Pressed() || a.sidebarResize.dragging
	handle.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !active {
			return
		}
		col := t.Border.Alpha(0.8)
		if a.sidebarResize.dragging {
			col = t.Accent.Alpha(0.8)
		}
		p.Fill(ui.Rect{X: r.X + (r.W-2)/2, Y: 0, W: 2, H: r.H}, col, 1)
	})
	minW, maxW := a.sidebarResizeBounds(winW)
	dx, _, held := handle.Dragged()
	if held {
		if !a.sidebarResize.dragging {
			a.sidebarResize.dragging = true
			a.sidebarResize.start = a.sidebarWidthForWindow(winW)
			a.sidebarResize.dist = 0
		}
		if dx != 0 {
			a.sidebarResize.dist += dx
			next := min(maxW, max(minW, a.sidebarResize.start+a.sidebarResize.dist))
			a.prefs.SidebarWidth = float32(math.Round(float64(next)))
			c.After(0)
		}
	} else if a.sidebarResize.dragging {
		a.sidebarResize.dragging = false
		a.sidebarResize.dist = 0
		a.savePrefs()
		c.After(0)
	}
	if handle.DoubleClicked() {
		a.sidebarResize = sidebarResizeState{}
		a.prefs.SidebarWidth = 0
		a.savePrefs()
		c.After(0)
	}
	step := func(delta float32) {
		next := min(maxW, max(minW, a.sidebarWidthForWindow(winW)+delta))
		a.prefs.SidebarWidth = float32(math.Round(float64(next)))
		a.savePrefs()
		c.After(0)
	}
	if handle.Shortcut(0, ui.KeyLeft) {
		step(-16)
	}
	if handle.Shortcut(0, ui.KeyRight) {
		step(16)
	}
}

func (a *App) sidebarResizeBounds(winW float32) (minW, maxW float32) {
	minW = prefs.MinSidebarWidth
	maxW = prefs.MaxSidebarWidth
	if winW > 0 {
		maxW = min(maxW, max(minW, winW-sidebarMainMin))
	}
	return minW, maxW
}

// main is the toolbar over the card holding the open document.
func (a *App) main(c *ui.Context, docked float32) {
	t := c.Theme()
	w, _ := c.Size()
	captionWidth := a.captionWidth()
	dockTarget := a.sidebarLayoutWidth()
	if a.folded() {
		dockTarget = 0
	}
	if a.library.open {
		dockTarget = a.libraryWidth(w)
	}
	main := ui.Row(c.Key("main")).Grow(1).MinWidth(0).AlignItems(ui.Stretch)
	qaVisible := a.qa.open && a.state.ActiveSpace() != nil && (!a.spaceForm.open || a.spaceForm.id != "")
	if !qaVisible {
		a.qa.dragging = false
		a.qa.dragDist = 0
	}
	openTarget := float32(0)
	if qaVisible {
		openTarget = 1
	}
	targetW := a.qaTargetWidth(w, dockTarget)
	if captionWidth > 0 {
		targetW = min(targetW, max(0, w-docked))
	}
	// Animate open/close progress (0..1) independently of the user's preferred
	// width so left-edge drag-to-resize tracks the pointer 1:1 with zero lag.
	openProgress := main.Animate("qa-open", openTarget, slide)
	if a.qa.dragging && qaVisible {
		openProgress = 1
	}
	a.qa.shown = targetW * openProgress
	if captionWidth > 0 {
		a.qa.shown = min(a.qa.shown, max(0, w-docked))
	}
	a.qa.resizing = a.qa.dragging || openProgress != openTarget
	left := float32(8)
	if docked > 0.5 {
		left = 0
	}
	// The question panel, when open, stands right of the document and its
	// toolbar, which then leaves the window buttons' room to it.
	panel := a.qa.shown
	right := float32(8)
	if panel > 0.5 {
		right = 0
	}
	main.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Padding(0, right, 8, left).Children(func() {
			caption := max(0, captionWidth-panel)
			contentWidth := max(0, w-docked-right-left-panel)
			paper := a.documentTheme(a.paperDark)
			hasTabs := a.tabBar(c, docked+left, contentWidth, caption, paper)
			if a.splitViewActive() && !(a.spaceForm.open && a.spaceForm.id == "") && !a.updates.whatsNewOpen {
				a.splitView(c, hasTabs)
				return
			}
			const compactToolbarWidth = 400
			cardW := contentWidth - 2
			toolbar := func() {
				a.toolbar(c, a.library.open && panel <= 0.5 && caption > 0 && w-docked < compactToolbarWidth, a.folded() && !hasTabs, caption, cardW)
			}
			if hasTabs {
				ui.Themed(c.Key("tab-path-surface"), paper).MinWidth(0).Children(toolbar)
			} else {
				toolbar()
			}
			card := ui.Themed(c.Key("card"), paper).Grow(1).MinHeight(0).Radius(10).
				Shadow(0, 1, 4, 0, cardShadow(t)).Border(1, t.Border.Alpha(0.35)).Clip()
			if a.isSpaceDeskActive() {
				deskPal := spaceDeskColors(a.look.Dark, a.look)
				// Space Desk sits over the static window gradient, so skipping
				// full-card realtime backdrop blur prevents AddBackdrops from
				// expanding overlay/menu hover damage into a full-screen redraw.
				card.Background(ui.Transparent).
					BorderWidth(1).
					BorderLinearGradient(spaceDeskCardRim(deskPal)).
					Shadow(0, 8, 28, -6, deskPal.cardShadow).
					Draw(func(p *ui.Painter, r ui.Rect) {
						paintSpaceDeskGlass(p, r, 10, deskPal)
					})
			}
			a.splitDropTarget(c, card)
			a.tourMark("bookmarks", card)
			card.Children(func() { a.documentContent(c, a.doc, cardW) })
		})
		if !a.spaceForm.open || a.spaceForm.id != "" {
			a.qaPanel(c, targetW)
		}
		if qaVisible && panel > 0.5 {
			a.qaResizeHandle(c, w, dockTarget, panel)
		}
	})
}

func (a *App) tabBar(c *ui.Context, originX, width, caption float32, paper *ui.Theme) bool {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return false
	}
	session := a.session(sp.ID)
	if len(session.tabs) == 0 {
		return false
	}
	bar := c.TitleBar()
	left := float32(0)
	folded := a.folded()
	buttonWidth := float32(0)
	if folded {
		left = max(0, bar.Left-originX)
		buttonWidth = sidebarExpandSize
	}
	const newWidth = 32
	height := float32(tabBarHeight)
	right := caption
	if a.qa.shown <= 0.5 {
		right += bar.Right
	}
	viewport := max(0, width-left-buttonWidth-right-newWidth)
	count := float32(len(session.tabs))
	itemWidth := min(196, max(100, viewport/count))
	viewport = min(viewport, itemWidth*count)
	track := tabTrackColor(paper, a.look)
	var selectAction func()
	var tabMove struct {
		from, to int
		ok       bool
	}
	ui.Row(c.Key("document-tabs-row")).Height(height).MinWidth(0).Padding(0, right, 0, left).Clip().Background(track).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, paper.Border, 0)
		}).
		AlignItems(ui.Center).Children(func() {
		if folded {
			inset := min(sidebarHeaderHeight(bar)-height, height-16)
			ui.Box(c.Key("tab-sidebar-slot")).Size(sidebarExpandSize, height).Shrink(0).Padding(inset, 0, 0, 0).Center().Children(func() {
				a.sidebarExpandButton(c).Height(min(sidebarExpandSize, height-inset))
			})
		}
		ui.ScrollHorizontal(c.Key("document-tabs-scroll")).Width(viewport).Height(height).MinWidth(0).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 5, ThumbWidth: 2}).
			TrackScroll(&session.tabScroll).Children(func() {
			ui.Row(c.Key("document-tabs")).Height(height).Shrink(0).AlignItems(ui.Center).
				Role(ui.RoleTabList).Label(i18n.T("文档标签")).Children(func() {
				dragHeld := false
				for tabIndex, tab := range session.tabs {
					p := tab.place
					active := session.activeTab != nil && *session.activeTab == p
					filename := i18n.T("主页")
					if !p.isHome() {
						filename = path.Base(p.rel)
					}
					id := tabKey(p)
					item := ui.Row(c.Key("document-tab:"+id)).Height(height).Width(itemWidth).Shrink(0).
						Padding(4, 12, 0, 16).Gap(4).AlignItems(ui.Center).
						Cursor(ui.CursorPointer).Focusable().Role(ui.RoleTab).Label(filename).AccessSelected(active)
					dx, _, held := item.Dragged()
					if held {
						if a.tabDrag.key != id {
							a.tabDrag = tabDragState{key: id, origin: tabIndex}
						}
						a.tabDrag.dx += dx
						if !a.tabDrag.moved && abs32(a.tabDrag.dx) > 4 {
							a.tabDrag.moved = true
						}
						if a.tabDrag.moved {
							target := a.tabDrag.origin + int(math.Round(float64(a.tabDrag.dx/itemWidth)))
							target = max(0, min(target, len(session.tabs)-1))
							if current := session.tabIndex(p); current >= 0 && target != current {
								tabMove = struct {
									from, to int
									ok       bool
								}{from: current, to: target, ok: true}
							}
							item.Cursor(ui.CursorGrabbing)
						}
						dragHeld = true
					}
					draggingMoved := a.tabDrag.key == id && a.tabDrag.moved
					if active && (session.tabScrollTo != nil && *session.tabScrollTo == p || viewport != session.tabViewport) {
						item.ScrollIntoView()
						session.tabScrollTo = nil
					}
					hovered := item.Hovered()
					divider := tabIndex+1 == len(session.tabs) || session.activeTab == nil || *session.activeTab != session.tabs[tabIndex+1].place
					item.Draw(func(p *ui.Painter, r ui.Rect) { paintDocumentTab(p, r, paper, active, hovered, divider) })
					a.contextMenu(c, item, func(m *ui.Menu) {
						fixedLabel := i18n.T("固定标签")
						if tab.fixed {
							fixedLabel = i18n.T("取消固定标签")
						}
						if menuItem(m, iconPin, fixedLabel).Chosen() {
							selectAction = func() { session.setTabFixed(p, !tab.fixed) }
						}
						if menuDangerItem(m, iconX, i18n.T("关闭标签")).Chosen() {
							selectAction = func() { a.closeTab(p) }
						}
						if batch := a.tabBatchMenu(m, session, tabIndex); batch != nil {
							selectAction = batch
						}
					})
					item.Children(func() {
						ink := paper.TextMuted
						if active {
							ink = paper.Text
						}
						ui.Text(c, filename).Key("document-tab-label:" + id).FontSize(13).
							TextColor(ink).SingleLine().Shrink(1).MinWidth(0).Grow(1)
						actionIcon := iconX
						actionLabel := i18n.T("关闭标签")
						actionInk := paper.TextMuted
						actionVisible := active || item.Hovered()
						if tab.fixed {
							actionIcon = iconPin
							actionLabel = i18n.T("取消固定标签")
							actionInk = paper.Accent
							actionVisible = true
						}
						slot := ui.Box(c.Key("tab-slot:"+id)).Size(22, 22).Shrink(0)
						if actionVisible {
							slot.Children(func() {
								action := ui.Box(c.Key("tab-action:"+id)).Size(22, 22).Center().Focusable().Cursor(ui.CursorPointer).
									Role(ui.RoleButton).Label(actionLabel).Tooltip(actionLabel)
								action.Children(func() { ui.Icon(c, actionIcon).FontSize(14).TextColor(actionInk) })
								if action.Clicked() && !draggingMoved {
									if tab.fixed {
										selectAction = func() { session.setTabFixed(p, false) }
									} else {
										selectAction = func() { a.closeTab(p) }
									}
								}
							})
						}
						if item.Clicked() && selectAction == nil && !draggingMoved {
							selectAction = func() { a.activateTab(p) }
						}
					})
				}
				if tabMove.ok {
					session.moveTab(tabMove.from, tabMove.to)
				}
				if a.tabDrag.key != "" && !dragHeld {
					if a.tabDrag.moved {
						a.captureTabs()
						a.saveState()
					}
					a.tabDrag = tabDragState{}
				}
			})
		})
		ui.Themed(c.Key("tab-new-slot"), paper).Background(ui.Transparent).Width(newWidth).Center().Shrink(0).Children(func() {
			if iconButton(c, "document-tab-new", iconPlus, i18n.T("新建标签"), i18n.T("新建主页标签"), false).Clicked() {
				a.openHomeTab(true)
			}
		})
		ui.Box(c.Key("tab-drag-area")).Grow(1).Height(height).DragWindow()
	})
	session.tabViewport = viewport
	if selectAction != nil {
		selectAction()
	}
	return true
}

func paintDocumentTab(p *ui.Painter, r ui.Rect, paper *ui.Theme, active, hovered, divider bool) {
	if !active {
		if hovered {
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + 7, W: r.W - 6, H: r.H - 12}, hoverFill(paper), 5)
		}
		if divider {
			p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 15, W: 1, H: 14}, paper.Border, 0)
		}
		return
	}
	const radius = 7
	left, right := r.X+radius, r.X+r.W-radius
	top, base := r.Y+5.5, r.Y+r.H-0.5
	var edge ui.Path
	edge.MoveTo(r.X, base).QuadTo(left, base, left, base-radius).LineTo(left, top+radius).QuadTo(left, top, left+radius, top).
		LineTo(right-radius, top).QuadTo(right, top, right, top+radius).LineTo(right, base-radius).QuadTo(right, base, right+radius, base)
	fill := edge
	fill.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
	p.FillPath(&fill, paper.Background)
	p.StrokePath(&edge, 1, paper.Border)
}

func (a *App) tabPath(p place) string {
	name := p.space
	if sp := a.state.Get(p.space); sp != nil {
		name = sp.Name
	}
	if p.isHome() {
		return name + " / " + i18n.T("主页")
	}
	return name + " / " + p.rel
}

func (a *App) documentContent(c *ui.Context, d *document, cardWidth float32) {

	if a.spaceForm.open && a.spaceForm.id == "" {
		a.draftState(c)
		return
	}
	if a.updates.whatsNewOpen {
		a.whatsNewDocumentView(c, cardWidth)
		return
	}
	if d == nil {
		if sp := a.state.ActiveSpace(); sp != nil && !sp.IsExternal() && a.treeErr == nil {
			a.spaceHomeView(c, sp, cardWidth)
			return
		}
		a.emptyState(c)
		return
	}
	if d.loadErr != nil {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			ui.Text(c, i18n.T("文档无法打开")).FontSize(20)
			ui.Text(c, d.loadErr.Error()).TextColor(c.Theme().Danger).MaxWidth(460)
			if a.button(c, "reload-document", i18n.T("重新载入"), sbtnSecondary, false).Clicked() {
				a.activateDocument(d)
				a.reload()
			}
		})
		return
	}
	applyModeFade := func(el ui.Element) {
		if d.modeSwitchPending {
			d.modeSwitchPending = false
			if !a.reduceMotion {
				d.modeAt = c.Now()
			}
		}
		if !d.modeAt.IsZero() && !a.reduceMotion {
			const dur = 90 * time.Millisecond
			if elapsed := c.Now().Sub(d.modeAt); elapsed >= 0 && elapsed < dur {
				p := float32(elapsed) / float32(dur)
				k := 1 - (1-p)*(1-p)
				el.Opacity(0.84 + 0.16*k)
				c.After(0)
			} else {
				d.modeAt = time.Time{}
			}
		}
	}
	if d.source {
		box := a.sourceView(c, d, cardWidth)
		applyModeFade(box)
		return
	}
	// One column always, so that the bar coming and going keeps the
	// editor's place in the tree, and with it its scroll and focus.
	page := ui.Column(c.Key("page")).Grow(1).MinHeight(0)
	applyModeFade(page)
	if d == a.doc && a.navDir != 0 && !a.reduceMotion {
		if a.navAt.IsZero() {
			a.navAt = c.Now()
		}
		elapsed := c.Now().Sub(a.navAt)
		const dur = 90 * time.Millisecond
		if elapsed >= 0 && elapsed < dur {
			p := float32(elapsed) / float32(dur)
			k := 1 - (1-p)*(1-p)
			page.Opacity(0.86+0.14*k).Translate(float32(a.navDir)*6*(1-k), 0)
			c.After(0)
		} else {
			a.navDir = 0
			a.navAt = time.Time{}
		}
	} else if d == a.doc && !a.fileDrop.landAt.IsZero() {
		if a.reduceMotion {
			a.fileDrop.landAt = time.Time{}
		} else {
			elapsed := c.Now().Sub(a.fileDrop.landAt)
			if elapsed >= 0 && elapsed < fileDropLandDur {
				u := float32(elapsed) / float32(fileDropLandDur)
				inv := 1 - u
				k := 1 - inv*inv*inv
				s := 0.975 + 0.025*k
				page.Opacity(0.72+0.28*k).Translate(0, 10*(1-k)).Scale(s, s)
				c.After(0)
			} else {
				a.fileDrop.landAt = time.Time{}
			}
		}
	}
	page.Children(func() {
		a.conflictBarFor(c, d)
		a.syncConflictBarFor(c, d)
		if d.isWhiteboard() {
			editor.BoardView(c.Key(d.viewKey()), d.board, a.boardOptionsFor(c, d))
		} else if d.isPDF() {
			editor.PDFView(c.Key(d.viewKey()), d.pdf, a.pdfOptionsFor(c, d))
		} else if d.isBook() {
			editor.BookView(c.Key(d.viewKey()), d.book, a.bookOptionsFor(c, d))
		} else if d.isMDZ() {
			a.mdzView(c, d, cardWidth, false)
		} else if d.isDatabase() {
			a.databaseWorkspace(c, d, cardWidth)
		} else {
			a.documentMapWorkspace(c, d, cardWidth)
		}
	})
}

// toolbar is the row above the card: the history's arrows, the address
// of the document, as Arc's, the editor's word count and format menu,
// and the more menu. It drags the window.
func (a *App) toolbar(c *ui.Context, compact, showExpand bool, caption, cardWidth float32) {
	bar := c.TitleBar()
	// The sidebar reserves the left controls; Windows and Linux can keep
	// their window buttons on the right, over this toolbar instead.
	right := bar.Right
	if a.qa.shown > 0.5 {
		right = 0 // the question panel's header holds the window buttons' room
	}
	right += caption
	toolbar := ui.Row(c.Key("toolbar")).Height(max(bar.Height, 46)).Padding(0, right, 0, 0).Gap(2).AlignItems(ui.Center).DragWindow()
	if !a.updates.whatsNewOpen && a.doc != nil && a.doc.loadErr == nil && !a.doc.isPDF() && !a.doc.isBook() && !a.doc.isMDZ() && !a.doc.isDatabase() && !a.doc.isWhiteboard() {
		a.contextMenu(c, toolbar, a.customToolbarContextMenu)
	}
	if a.qa.shown > 0.5 {
		// A narrow document's controls must not paint or receive clicks over
		// the question panel while it takes room beside the document.
		toolbar.Clip()
	}
	toolbar.Children(func() {
		if compact {
			ui.Spacer(c)
			a.moreMenu(c)
			return
		}
		if showExpand {
			ui.Box(c).Width(bar.Left + 4)
			a.sidebarExpandButton(c)
		}
		if iconButton(c, "back", iconBack, i18n.T("后退"), a.withKey(i18n.T("后退"), "back"), !a.canGo(-1)).Clicked() {
			a.goHistory(-1)
		}
		if iconButton(c, "forward", iconForward, i18n.T("前进"), a.withKey(i18n.T("前进"), "forward"), !a.canGo(1)).Clicked() {
			a.goHistory(1)
		}
		if sp := a.state.ActiveSpace(); sp != nil && !sp.IsExternal() {
			homeBtn := iconButton(c, "space-home", iconHome, i18n.T("空间书桌"), a.withKey(i18n.T("空间书桌"), "space-home"), false)
			if !a.updates.whatsNewOpen && a.doc == nil && a.split == nil && !(a.spaceForm.open && a.spaceForm.id == "") {
				homeBtn.Background(glass(c.Theme()))
			}
			a.contextMenu(c, homeBtn, func(m *ui.Menu) {
				if menuItem(m, iconHome, i18n.T("打开主页")).Chosen() {
					a.openHomeTab(false)
				}
				if menuItem(m, iconPlus, i18n.T("在新标签中打开主页")).Chosen() {
					a.openHomeTab(true)
				}
			})
			if homeBtn.Clicked() {
				a.openSpaceHome()
			}
		}
		ui.Box(c).Width(6)
		// Keep the address pill sized to its content inside a flex slot so the
		// remaining toolbar strip stays an unobstructed native DragWindow area.
		// When the toolbar has enough net width, cap long paths at 80% of the
		// slot so even very long filenames leave an easy-to-grab drag strip.
		usable := cardWidth - right
		if showExpand {
			usable -= bar.Left + 4
		}
		ui.Row(c.Key("address-slot")).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Children(func() {
			a.address(c, usable >= 520)
		})
		ui.Box(c).Width(6)
		if a.updates.whatsNewOpen {
			a.whatsNewCorner(c)
		} else {
			a.documentCornerWidth(c, a.doc, cardWidth)
			a.gitToolbarButton(c)
		}
		ask := iconButton(c, "ask", iconAsk, i18n.T("问答"), a.withKey(i18n.T("向当前空间提问"), "ask"), a.state.ActiveSpace() == nil)
		if a.qa.open {
			ask.Background(glass(c.Theme()))
		}
		if ask.Clicked() {
			a.toggleQA()
		}
		a.moreMenu(c)
	})
}

const sidebarExpandSize = 30

func (a *App) sidebarExpandButton(c *ui.Context) ui.Element {
	label := i18n.T("展开侧边栏")
	button := iconButton(c, "show-sidebar", iconSidebar, label, a.withKey(label, "sidebar"), false).Size(sidebarExpandSize, sidebarExpandSize).Shrink(0)
	if button.Clicked() {
		a.toggleSidebar()
	}
	return button
}

// address shows where the document is as a compact clickable title pill: the
// space, its folders and its name; a click selects the document in the
// sidebar, unfolding it and opening the folders on the way, while the empty
// strip to its right remains part of the toolbar's DragWindow region.
func (a *App) address(c *ui.Context, reserveDrag bool) {
	t := c.Theme()
	f := ui.Row(c.Key("address")).Shrink(1).MinWidth(0).Height(30).Radius(8).PaddingX(8).Gap(7).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(i18n.T("文档路径"))
	if reserveDrag {
		f.MaxWidthPercent(80)
	}
	if f.Hovered() {
		f.Background(hoverFill(t))
	}
	f.Children(func() {
		if a.spaceForm.open && a.spaceForm.id == "" {
			ui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, i18n.T("新空间")).TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
			return
		}
		if a.updates.whatsNewOpen {
			ver := a.updates.whatsNewVersion
			if ver == "" {
				ver = Version
			}
			ui.Icon(c, iconFile).FontSize(15).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, "ArcMD /").TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
			ui.Text(c, "v"+ver+" "+i18n.T("更新日志")+".md").FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			return
		}
		if a.doc == nil {
			if sp := a.state.ActiveSpace(); sp != nil {
				spaceGlyph(c, sp.Icon, sp.Symbol, sp.Name, 14, t.Accent)
				ui.Text(c, sp.Name+" /").TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
				ui.Text(c, i18n.T("主页")).FontWeight(500).SingleLine().Shrink(0)
			} else {
				ui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted).Shrink(0)
				ui.Text(c, i18n.T("主页")).TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
			}
			return
		}
		fileIcon(c, a.doc.rel, a.iconTitle(a.doc.space.ID, a.doc.rel), 16)
		sp := a.doc.space
		f.Tooltip(a.tabPath(place{space: sp.ID, rel: a.doc.rel}))
		parts := []string{sp.Name}
		if dir := path.Dir(a.doc.rel); dir != "." {
			parts = append(parts, strings.Split(dir, "/")...)
		}
		ui.Text(c, strings.Join(parts, " / ")+" /").TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
		tip := a.doc.rel
		if sp.IsExternal() {
			tip = sp.ExternalFiles[a.doc.rel]
		}
		ui.Text(c, path.Base(a.doc.rel)).FontWeight(500).SingleLine().Shrink(1).MinWidth(0).Tooltip(tip)
		status, color := "", t.TextMuted
		switch {
		case a.doc.saveErr != nil:
			status, color = i18n.T("保存失败"), t.Danger
		case a.doc.dirty():
			status = i18n.T("已修改")
		}
		if status != "" {
			ui.Text(c, status).FontSize(12).TextColor(color).NoWrap().Shrink(0).Tooltip(errText(a.doc.saveErr))
		}
	})
	if f.Clicked() {
		if a.doc != nil && !a.updates.whatsNewOpen {
			a.selectInSidebar(a.doc.space, a.doc.rel)
		} else {
			a.openPalette()
		}
	}
}

// iconButton is a quiet square button showing an icon, as in Arc's
// toolbar.
func iconButton(c *ui.Context, key string, icon *ui.SVG, label, tip string, disabled bool) ui.Element {
	return iconButtonWithTheme(c, c.Theme(), key, icon, label, tip, disabled)
}

func iconButtonWithTheme(c *ui.Context, t *ui.Theme, key string, icon *ui.SVG, label, tip string, disabled bool) ui.Element {
	b := ui.Box(c.Key(key)).Size(30, 30).Radius(8).Center().Focusable().Role(ui.RoleButton).
		Label(label).Tooltip(tip).Disabled(disabled)
	color := t.Text.Alpha(0.72)
	if disabled {
		color = t.Text.Alpha(0.25)
	} else {
		b.Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(hoverFill(t))
		}
	}
	b.Children(func() { ui.Icon(c, icon).FontSize(16).TextColor(color) })
	return b
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return i18n.T(err.Error())
}

// followLink opens a link of the document: another document of the space,
// a heading of this document or of another one, or a web address in the
// browser.
func (a *App) followLink(url string) {
	if a.doc != nil {
		if editor.IsPDFURL(url) && !strings.Contains(url, "://") {
			a.openPDFFrom(a.doc, url, false)
			return
		}
		atHeading := func(fragment string) func(*document) {
			return func(d *document) { a.jumpToHeading(d, fragment) }
		}
		if a.doc.space.IsExternal() {
			file, fragment, _ := strings.Cut(url, "#")
			if vault.IsDocument(file) {
				if full, err := a.doc.localImage(file); err == nil {
					a.openSystemFile(full, atHeading(fragment))
					return
				}
			}
		}
		if fragment, ok := strings.CutPrefix(url, "#"); ok {
			a.jumpToHeading(a.doc, fragment)
			return
		}
		if rel, fragment, ok := a.doc.resolveLink(url); ok {
			a.openIn(a.doc.space, rel, atHeading(fragment))
			return
		}
	}
	if ui.SafeToOpen(url) {
		if a.openExternal != nil {
			a.openExternal(url)
			return
		}
		mygo.Shell.OpenExternal(url)
	}
}

// jumpToHeading brings the heading fragment names to the top of d,
// unfolding what hides it; a heading matches by its text or anchor slug.
// Without one it says so and leaves d as it is.
func (a *App) jumpToHeading(d *document, fragment string) {
	if fragment == "" || d == nil || d.loadErr != nil || d.ed == nil || d.isWhiteboard() || d.isPDF() || d.isBook() || d.isMDZ() || d.isDatabase() {
		return
	}
	id := findHeadingByFragment(d.committedForRead(), fragment)
	if id == "" {
		a.notify("文档中找不到链接目标：%s", "#"+fragment)
		return
	}
	if d.source {
		d.toggleMode()
		// Leaving source mode rebuilds the model from its text.
		id = findHeadingByFragment(d.ed.Doc, fragment)
	}
	d.ed.Engine.Reveal(id)
	d.ed.ScrollToBlock(id)
}

// emptyState shows when no document is open.
func (a *App) emptyState(c *ui.Context) {
	t := c.Theme()
	sp := a.state.ActiveSpace()
	ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
		if sp != nil {
			spaceGlyph(c, sp.Icon, sp.Symbol, sp.Name, 40, t.Accent)
			ui.Text(c, sp.Name).FontSize(20).Bold()
		}
		switch {
		case a.treeErr != nil && sp != nil && !sp.IsExternal():
			ui.Text(c, i18n.T("无法读取空间文件夹")).FontSize(14).FontWeight(600).TextColor(t.Danger)
			ui.Text(c, shortPath(sp.Root)).FontSize(12).TextColor(t.TextMuted).MaxWidth(420).SingleLine().Tooltip(sp.Root)
			ui.Text(c, a.treeErr.Error()).FontSize(12).TextColor(t.TextMuted).MaxWidth(420).TextAlign(ui.Center)
		case a.treeErr != nil:
			ui.Text(c, i18n.T("读取空间文件夹失败。")+a.treeErr.Error()).TextColor(t.Danger).MaxWidth(420).TextAlign(ui.Center)
		case sp.IsExternal() && len(a.docs) == 0:
			ui.Text(c, i18n.T("打开的外部文档会显示在这里，文件保留在原位置。")).TextColor(t.TextMuted).MaxWidth(360).TextAlign(ui.Center)
		case len(a.docs) == 0:
			ui.Text(c, i18n.T("此空间暂无文档。")).TextColor(t.TextMuted)
		default:
			ui.Text(c, i18n.T("选择一篇文档，或按 ⌘K 搜索。")).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(8).Children(func() {
			switch {
			case a.treeErr != nil && sp != nil && !sp.IsExternal():
				if a.button(c, "empty-relocate", i18n.T("重新定位文件夹…"), sbtnPrimary, false).Clicked() {
					a.relocateSpaceFolder(sp)
				}
				if a.button(c, "empty-retry", i18n.T("重试"), sbtnSecondary, false).Clicked() {
					a.refreshSpaceFolder(sp, true)
				}
			case sp.IsExternal():
				if a.button(c, "empty-open", i18n.T("打开文件…"), sbtnPrimary, false).Clicked() {
					a.chooseExternalFiles()
				}
				if a.button(c, "empty-palette", i18n.T("命令栏"), sbtnSecondary, false).Tooltip("⌘K").Clicked() {
					a.openPalette()
				}
			default:
				if a.button(c, "empty-new", i18n.T("新建文档"), sbtnPrimary, false).Tooltip("⌘N").Clicked() {
					a.newDoc("")
				}
				if a.button(c, "empty-palette", i18n.T("命令栏"), sbtnSecondary, false).Tooltip("⌘K").Clicked() {
					a.openPalette()
				}
			}
		})
	})
}
