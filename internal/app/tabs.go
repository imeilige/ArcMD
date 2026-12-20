package app

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// homeTabRel marks a tab that shows the Space Desk rather than a document.
// The NUL prefix cannot collide with a document path; each home tab adds
// "#n" so a space can keep several.
const homeTabRel = "\x00home"

type tabEntry struct {
	place place
	fixed bool
	doc   *document
}

// isHome reports whether the tab shows the Space Desk.
func (p place) isHome() bool { return strings.HasPrefix(p.rel, homeTabRel) }

// tabKey names a tab for layout keys and element ids.
func tabKey(p place) string { return p.space + ":" + strings.ReplaceAll(p.rel, "\x00", "#") }

// newHomePlace names the next Space Desk tab of a space.
func (a *App) newHomePlace(spaceID string) place {
	a.homeTabSeq++
	return place{space: spaceID, rel: homeTabRel + "#" + strconv.Itoa(a.homeTabSeq)}
}

func (s *spaceSession) tabIndex(p place) int {
	for i := range s.tabs {
		if s.tabs[i].place == p {
			return i
		}
	}
	return -1
}

// activeTabIndex is the position of the tab on screen, or -1.
func (s *spaceSession) activeTabIndex() int {
	if s.activeTab == nil {
		return -1
	}
	return s.tabIndex(*s.activeTab)
}

// tabScrollState is where the space's tab strip is scrolled to sideways: the
// space keeps it for as long as the window is open, so coming back shows the
// tabs where they were left.
func (s *spaceSession) tabScrollState() *ui.ScrollState {
	if s.tabScroll == nil {
		s.tabScroll = ui.NewScrollState()
	}
	return s.tabScroll
}

// revealTab scrolls the strip just enough to show tab i whole: to the tab's
// left edge when the view starts after it, and to its right edge when the
// view ends before it. A scroll that already shows it is left where it is.
func (s *spaceSession) revealTab(l tabStrip, i int) {
	sc := s.tabScrollState()
	if l.tabs <= 0 || i < 0 || i >= l.tabs {
		sc.ScrollTo(0, 0)
		return
	}
	left, w := float32(i)*l.tabW, l.tabW
	x := sc.X()
	switch {
	case left < x:
		x = left
	case left+w > x+l.width:
		x = left + w - l.width
	}
	end := max(0, w*float32(l.tabs)-l.width)
	sc.ScrollTo(min(max(x, 0), end), 0)
}

// homeTabIndex finds the first Space Desk tab, or -1.
func (s *spaceSession) homeTabIndex() int {
	for i := range s.tabs {
		if s.tabs[i].place.isHome() {
			return i
		}
	}
	return -1
}

// addHomeTab appends a Space Desk tab, which holds no document.
func (s *spaceSession) addHomeTab(p place) int {
	s.tabsKnown = true
	s.tabs = append(s.tabs, tabEntry{place: p})
	return len(s.tabs) - 1
}

func (s *spaceSession) ensureTab(p place, d *document) int {
	s.tabsKnown = true
	if i := s.tabIndex(p); i >= 0 {
		if d != nil {
			s.tabs[i].doc = d
		}
		return i
	}
	s.tabs = append(s.tabs, tabEntry{place: p, doc: d})
	return len(s.tabs) - 1
}
func (s *spaceSession) activateTab(p place) bool {
	if s.tabIndex(p) < 0 {
		return false
	}
	s.activeTab = &p
	s.tabMRU = slices.DeleteFunc(s.tabMRU, func(q place) bool { return q == p })
	s.tabMRU = slices.Insert(s.tabMRU, 0, p)
	return true
}
func (s *spaceSession) nextTab() (place, bool) {
	for _, p := range s.tabMRU {
		if s.tabIndex(p) >= 0 {
			return p, true
		}
	}
	if len(s.tabs) > 0 {
		return s.tabs[0].place, true
	}
	return place{}, false
}
func (s *spaceSession) removeTab(p place) (*document, bool) {
	i := s.tabIndex(p)
	if i < 0 {
		return nil, false
	}
	d := s.tabs[i].doc
	s.tabs = slices.Delete(s.tabs, i, i+1)
	s.tabMRU = slices.DeleteFunc(s.tabMRU, func(q place) bool { return q == p })
	if s.activeTab != nil && *s.activeTab == p {
		s.activeTab = nil
	}
	return d, true
}
func (s *spaceSession) setTabFixed(p place, fixed bool) bool {
	i := s.tabIndex(p)
	if i < 0 || s.tabs[i].fixed == fixed {
		return false
	}
	tab := s.tabs[i]
	tab.fixed = fixed
	s.tabs = slices.Delete(s.tabs, i, i+1)
	at := len(s.tabs)
	if fixed {
		at = 0
		for at < len(s.tabs) && s.tabs[at].fixed {
			at++
		}
	}
	s.tabs = slices.Insert(s.tabs, at, tab)
	return true
}

// moveTab takes the tab at from out and puts it back at to. Fixed tabs stay in
// their prefix, so a move that would cross that boundary does nothing.
func (s *spaceSession) moveTab(from, to int) bool {
	if from < 0 || to < 0 || from >= len(s.tabs) || to >= len(s.tabs) || from == to {
		return false
	}
	if s.tabs[from].fixed != s.tabs[to].fixed {
		return false
	}
	tab := s.tabs[from]
	s.tabs = slices.Delete(s.tabs, from, from+1)
	s.tabs = slices.Insert(s.tabs, to, tab)
	return true
}

// tabDrag is a tab dragged along the strip.
type tabDrag struct{ space, rel string }

// tabRectsOf reads the laid-out boxes of the strip's tabs, which are only known
// after the frame that built them.
func (a *App) tabRectsOf(items []ui.Element) []ui.Rect {
	rects := make([]ui.Rect, 0, len(items))
	for _, item := range items {
		if !item.Valid() {
			rects = append(rects, ui.Rect{})
			continue
		}
		rects = append(rects, item.LayoutBounds())
	}
	return rects
}

// dragTab moves the dragged tab to the slot under the pointer: the first tab
// whose middle it has not passed. rects are the strip's tab boxes as the drag
// began, in window coordinates: reading them live would make a tab that just
// moved swap back and forth under a still pointer.
func (a *App) dragTab(s *spaceSession, rects []ui.Rect, d tabDrag, at ui.Point) {
	from := s.tabIndex(place{d.space, d.rel})
	if from < 0 || len(rects) != len(s.tabs) {
		return
	}
	to := len(s.tabs) - 1
	for i, r := range rects {
		if r.W > 0 && at.X < r.X+r.W/2 {
			to = i
			break
		}
	}
	if !s.moveTab(from, to) {
		return
	}
	a.tabDragMoved = true
	a.modelChanged()
}

// endTabDrag saves the order a drag left, once, when the pointer lets go or
// Escape gives the drag up.
func (a *App) endTabDrag() {
	if !a.tabDragMoved {
		return
	}
	a.tabDragMoved = false
	a.captureTabs()
	a.saveState()
	a.modelChanged()
}

func (a *App) captureTabs() {
	for _, sp := range a.state.Spaces {
		s := a.sessions[sp.ID]
		if s == nil || !s.tabsKnown {
			continue
		}
		saved := &space.TabState{Active: -1}
		for i, tab := range s.tabs {
			entry := space.DocumentTab{Space: tab.place.space, Path: tab.place.rel, Fixed: tab.fixed}
			if tab.place.isHome() {
				entry.Home, entry.Path = true, ""
			}
			saved.Open = append(saved.Open, entry)
			if s.activeTab != nil && *s.activeTab == tab.place {
				saved.Active = i
			}
		}
		sp.Tabs = saved
	}
}
func (a *App) restoreTabState(s *spaceSession, sp *space.Space) {
	if sp.Tabs == nil {
		return // never captured: startup falls back to the last document
	}
	s.tabsKnown = true
	for i, tab := range sp.Tabs.Open {
		if tab.Home {
			position := s.addHomeTab(a.newHomePlace(sp.ID))
			s.tabs[position].fixed = tab.Fixed
			if i == sp.Tabs.Active {
				s.activateTab(s.tabs[position].place)
			}
			continue
		}
		owner := a.state.Get(tab.Space)
		if owner == nil || !vault.IsDocument(tab.Path) || (owner != sp && !a.state.IsFavorite(owner.ID, tab.Path)) {
			continue
		}
		full, err := resolveFile(owner, tab.Path)
		if err != nil {
			continue
		}
		if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() {
			continue
		}
		p := place{owner.ID, tab.Path}
		position := s.ensureTab(p, nil)
		s.tabs[position].fixed = tab.Fixed
		if i == sp.Tabs.Active {
			s.activateTab(p)
		}
	}
	if s.activeTab == nil && len(s.tabs) > 0 {
		s.activateTab(s.tabs[0].place)
	}
	if s.activeTab != nil && s.activeTab.isHome() {
		s.desk = true
	}
	if len(s.tabs) == 0 {
		// Every saved tab was gone: let the space open its last document.
		s.tabsKnown = false
	}
}
func (a *App) openStartupTab(sp *space.Space) {
	s := a.session(sp.ID)
	if !s.tabsKnown {
		if sp.LastOpen != "" {
			a.open(sp.LastOpen)
		}
		return
	}
	if s.activeTab != nil {
		p := *s.activeTab
		if p.isHome() {
			s.desk = true
			return
		}
		a.openIn(a.state.Get(p.space), p.rel)
	}
}
func (a *App) noteShownTab(sp *space.Space, rel string) {
	if sp == nil || a.state.ActiveSpace() == nil || a.isSpaceDeskActive() {
		return
	}
	// Only the document actually on screen owns a tab: transient contexts
	// (flushing, checking disk, a window transfer), drafts and a suspended
	// split show other editors without being the space's visible document.
	if a.documentContext > 0 || a.doc == nil || a.doc.rel != rel {
		return
	}
	s := a.session(a.state.ActiveSpace().ID)
	p := place{a.doc.space.ID, rel}
	s.ensureTab(p, a.residentDocument(a.doc.space.ID, rel))
	s.activateTab(p)
	s.desk = false
}

// inTab reports whether the space on screen holds the document as a tab.
// Leaving such a document in place keeps its editor, so it needs no prompt.
func (a *App) inTab(sp *space.Space, rel string) bool {
	active := a.state.ActiveSpace()
	if active == nil || sp == nil {
		return false
	}
	s := a.sessions[active.ID]
	return s != nil && s.tabIndex(place{sp.ID, rel}) >= 0
}

// tabsVisible reports whether the strip has more than the one document the
// address pill would already name.
func (a *App) tabsVisible() bool {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return false
	}
	s := a.session(sp.ID)
	// A lone Space Desk tab still needs the strip, or nothing would show it.
	return len(s.tabs) > 1 || len(s.tabs) == 1 && s.tabs[0].place.isHome()
}

func (a *App) activateTab(p place) bool {
	active := a.state.ActiveSpace()
	if active == nil {
		return false
	}
	s := a.session(active.ID)
	if s.tabIndex(p) < 0 {
		return false
	}
	if p.isHome() {
		if !a.leaveDocumentFor(func() { a.activateTab(p) }) {
			return false
		}
		a.showHomeTabPlace(p)
		return true
	}
	sp := a.state.Get(p.space)
	if sp == nil || !a.showIn(sp, p.rel) {
		return false
	}
	a.noteShownTab(sp, p.rel)
	return true
}

// leaveDocumentFor flushes or confirms the document on screen before something
// else replaces it. A deferred answer rebuilds through proceed.
func (a *App) leaveDocumentFor(proceed func()) bool {
	if a.doc == nil && a.split == nil {
		return true
	}
	if a.autosaveEnabled() {
		return a.flush()
	}
	return a.confirmLeaveDocs(a.leavingCurrentDoc(), proceed)
}

// openHomeTab shows the Space Desk in a tab: the open one, unless newTab asks
// for another as the toolbar's menu does.
func (a *App) openHomeTab(newTab bool) {
	defer a.modelChanged()
	sp := a.state.ActiveSpace()
	if sp == nil || sp.IsExternal() {
		return
	}
	if !a.leaveDocumentFor(func() { a.openHomeTab(newTab) }) {
		return
	}
	a.finishSpaceEdit()
	a.focus = false
	a.clearLibraryState()
	a.moreMenuOpen = false
	a.peek = false
	a.peekLeave = time.Time{}
	s := a.session(sp.ID)
	var p place
	if !newTab {
		if s.activeTab != nil && s.activeTab.isHome() {
			p = *s.activeTab
		} else if i := s.homeTabIndex(); i >= 0 {
			p = s.tabs[i].place
		}
	}
	if !p.isHome() {
		p = a.newHomePlace(sp.ID)
		s.addHomeTab(p)
	}
	a.showHomeTabPlace(p)
}

// showHomeTabPlace makes home tab p the one shown. It only swaps the view: the
// space's draft and the Desk's overlays survive switching away and back.
func (a *App) showHomeTabPlace(p place) {
	sp := a.state.Get(p.space)
	s := a.sessions[p.space]
	if sp == nil || s == nil || s.tabIndex(p) < 0 {
		return
	}
	if a.updates.whatsNewOpen {
		a.closeWhatsNew()
	}
	// Always, even without a split: suspendSplit captures the reading position
	// of the document being left, which the desk tab would otherwise lose.
	a.suspendSplit()
	prev := a.doc
	a.syncOpen()
	if len(a.history) > 0 && a.at < len(a.history) {
		a.history = a.history[:a.at+1]
	}
	a.at = len(a.history)
	s.activateTab(p)
	s.doc = nil
	s.desk = true
	a.doc = nil
	a.retireClosedDocuments(prev)
	a.modelChanged()
}
func (a *App) closeActiveTab() {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return
	}
	s := a.sessions[sp.ID]
	if s == nil || s.activeTab == nil {
		return
	}
	p := *s.activeTab
	if i := s.tabIndex(p); i >= 0 && s.tabs[i].fixed {
		s.setTabFixed(p, false)
		a.modelChanged()
		return
	}
	a.closeTab(p)
}
func (a *App) closeTab(p place) {
	active := a.state.ActiveSpace()
	if active == nil {
		return
	}
	s := a.session(active.ID)
	i := s.tabIndex(p)
	if i < 0 {
		return
	}
	tab := s.tabs[i]
	wasActive := s.activeTab != nil && *s.activeTab == p
	if group := s.split; group != nil {
		for index, pane := range group.panes {
			if pane.doc == nil || pane.doc.space.ID != p.space || pane.doc.rel != p.rel {
				continue
			}
			if group == a.split {
				a.closePane(index)
				return
			}
			if !a.confirmLeaveDocs([]*document{pane.doc}, func() { a.closeTab(p) }) {
				return
			}
			group.panes = slices.Delete(group.panes, index, index+1)
			if len(group.panes) < 2 {
				s.split = nil
				s.splitShown = false
			}
			s.removeTab(p)
			a.retireClosedDocuments(pane.doc)
			a.modelChanged()
			return
		}
	}
	if tab.doc != nil {
		if a.autosaveEnabled() {
			if tab.doc.dirty() {
				if err := tab.doc.save(); err != nil {
					a.notify("保存 %s 失败。%v", tab.doc.title(), err)
					return
				}
			}
		} else if !a.confirmLeaveDocs([]*document{tab.doc}, func() { a.closeTab(p) }) {
			return
		}
	}
	s.removeTab(p)
	if wasActive {
		a.doc = nil
		if next, ok := s.nextTab(); ok {
			a.activateTab(next)
		}
	}
	a.retireClosedDocuments(tab.doc)
	a.captureTabs()
	a.saveState()
	a.modelChanged()
}
