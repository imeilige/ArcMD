package app

import (
	"path"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The path row above the document is made of crumbs (view.go's address):
// the space, every folder above the file, and the file's own name. A crumb
// brings its row in the sidebar into sight, as Arc's address does, so the
// path reads as a way back into the folder tree rather than as a label.

// showInSidebar shows rel (a folder, or a document of sp) in the active
// space's sidebar: the folders above it open, the pinned section unfolds
// when the row lives there, and the row is picked so it reads as chosen.
// The row scrolls itself into sight on the frame that builds it, since the
// folders only open now.
func (a *App) showInSidebar(sp *space.Space, rel string) {
	if sp == nil || rel == "" || rel == "." {
		return
	}
	if cur := a.state.ActiveSpace(); cur == nil || cur.ID != sp.ID {
		a.openPalette()
		return
	}
	n := vault.Find(a.tree, rel)
	if n == nil || n.Missing || !n.Dir && (a.state.IsFavorite(sp.ID, rel) || a.grouped(sp, rel)) {
		// A favorite or a split group's document has no row of its own in
		// the list, so the address keeps its old meaning there.
		a.openPalette()
		return
	}
	a.reveal(rel)
	if n.Dir && !sp.IsExpanded(rel) {
		sp.SetExpanded(rel, true)
		a.saveState()
	}
	if a.pinnedSection(rel) && sp.PinsCollapsed {
		sp.PinsCollapsed = false
		a.saveState()
	}
	a.closePreview(a.now)
	a.picks = map[string]bool{rel: true}
	a.picksSpace = sp.ID
	a.pickAnchor = rel
	a.revealRow, a.revealSpace = sidebarRowKey(rel), sp.ID
	a.modelChanged()
}

// showSpaceStart points the sidebar back at the room of sp itself: the list
// scrolls to its top and the pick goes, as a click on the space's name in
// the address means.
func (a *App) showSpaceStart(sp *space.Space) {
	if sp == nil {
		return
	}
	if cur := a.state.ActiveSpace(); cur == nil || cur.ID != sp.ID {
		a.openPalette()
		return
	}
	a.clearPicks("")
	a.revealRow, a.revealSpace = "", ""
	a.session(sp.ID).tree.ScrollTo(0, 0)
	a.modelChanged()
}

// revealPendingRow scrolls the row a crumb asked for into the middle of the
// list, once the frame after its folders opened has built it.
func (a *App) revealPendingRow(sp *space.Space, rel string, row ui.Element) {
	if a.revealRow == "" || a.revealSpace != sp.ID || a.revealRow != sidebarRowKey(rel) {
		return
	}
	a.revealRow, a.revealSpace = "", ""
	row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
}

func sidebarRowKey(rel string) string { return "node:" + rel }

// parentDirs lists the folders above rel, outermost first.
func parentDirs(rel string) []string {
	dir := path.Dir(rel)
	if dir == "." || dir == "/" || dir == "" {
		return nil
	}
	parts := strings.Split(dir, "/")
	out := make([]string, 0, len(parts))
	cur := ""
	for _, part := range parts {
		cur = path.Join(cur, part)
		out = append(out, cur)
	}
	return out
}

// pathCrumbs lays out the address of rel as the parts that show it in the
// sidebar: the space's name, each folder, and the file.
func (a *App) pathCrumbs(t *ui.Theme, sp *space.Space, rel string) {
	muted := style.Palette.TextMuted
	slash := func() {
		ui.Text("/").Style(style.TextColor(muted.Alpha(0.6)), style.NoShrink(true))
	}
	// An external space is named by the folder it opens: the crumb shows
	// that folder's name, not the absolute path behind it, which would
	// otherwise print the whole path into the window and its text.
	spaceName := sp.Name
	if sp.IsExternal() {
		spaceName = path.Base(sp.Name)
	}
	ui.Row().Key("path-crumbs").Style(style.Gap(2), style.MinWidth(0), style.Shrink(1), style.Align(style.Center)).Children(func() {
		a.pathCrumb(t, "path-crumb-space", spaceName, i18n.T("在侧边栏中显示空间"), muted, 400, func() {
			a.showSpaceStart(sp)
		})
		slash()
		for _, dir := range parentDirs(rel) {
			dir := dir
			a.pathCrumb(t, "path-crumb-dir:"+dir, path.Base(dir), i18n.T("在侧边栏中显示")+" "+dir, muted, 400, func() {
				a.showInSidebar(sp, dir)
			})
			slash()
		}
		a.pathCrumb(t, "path-crumb-file:"+rel, path.Base(rel), rel, style.Palette.Text, 500, func() {
			a.showInSidebar(sp, rel)
		})
	})
}

// pathCrumb is one clickable part of the address. The pill around it still
// opens the command bar; a crumb takes its own click first.
func (a *App) pathCrumb(t *ui.Theme, key, text, tip string, ink style.Color, weight int, on func()) {
	b := ui.ButtonBase().Key(key).
		Style(style.Shrink(1), style.MinWidth(0), style.Height(22), style.Padding(0, 3), style.Radius(5), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		Style(style.Hover(style.Background(hoverFill(t)))).
		Focusable().Role(ui.RoleButton).Label(tip).Tooltip(tip)
	b.OnClick(on)
	b.Children(func() {
		ui.Text(text).Style(style.FontWeight(weight), style.TextColor(ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
}
