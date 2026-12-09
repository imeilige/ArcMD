package app

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

// homeTabRel marks a Space Desk tab. The NUL prefix cannot collide with a
// document path; each home tab adds "#n" so a space can keep several.
const homeTabRel = "\x00home"

type tabEntry struct {
	place place
	fixed bool
	doc   *document
}

// tabDragState is a tab pressed and moved along the strip: origin is its
// index when the press began and dx the pointer's travel since then.
type tabDragState struct {
	key    string
	origin int
	dx     float32
	moved  bool
}

func (p place) isHome() bool { return strings.HasPrefix(p.rel, homeTabRel) }

func tabKey(p place) string { return p.space + ":" + strings.ReplaceAll(p.rel, "\x00", "#") }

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

func (s *spaceSession) homeTabIndex() int {
	for i := range s.tabs {
		if s.tabs[i].place.isHome() {
			return i
		}
	}
	return -1
}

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

// moveTab takes the tab at from out and puts it back at to.
func (s *spaceSession) moveTab(from, to int) bool {
	if from < 0 || from >= len(s.tabs) || to < 0 || to >= len(s.tabs) || from == to {
		return false
	}
	tab := s.tabs[from]
	s.tabs = slices.Delete(s.tabs, from, from+1)
	s.tabs = slices.Insert(s.tabs, to, tab)
	return true
}

func (a *App) captureTabs() {
	for _, sp := range a.state.Spaces {
		session := a.sessions[sp.ID]
		if session == nil || !session.tabsKnown {
			continue
		}
		saved := &space.TabState{Active: -1}
		for index, tab := range session.tabs {
			entry := space.DocumentTab{Space: tab.place.space, Path: tab.place.rel, Fixed: tab.fixed}
			if tab.place.isHome() {
				entry.Home, entry.Path = true, ""
			}
			saved.Open = append(saved.Open, entry)
			if session.activeTab != nil && *session.activeTab == tab.place {
				saved.Active = index
			}
		}
		sp.Tabs = saved
	}
}

func (a *App) restoreTabState(session *spaceSession, sp *space.Space) {
	session.tabsKnown = true
	for index, tab := range sp.Tabs.Open {
		if tab.Home {
			position := session.addHomeTab(a.newHomePlace(sp.ID))
			session.tabs[position].fixed = tab.Fixed
			if index == sp.Tabs.Active {
				session.activateTab(session.tabs[position].place)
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
		ref := place{owner.ID, tab.Path}
		position := session.ensureTab(ref, nil)
		session.tabs[position].fixed = tab.Fixed
		if index == sp.Tabs.Active {
			session.activateTab(ref)
		}
	}
	if session.activeTab == nil && len(session.tabs) > 0 {
		session.activateTab(session.tabs[0].place)
	}
	if session.activeTab != nil && session.activeTab.isHome() {
		session.desk = true
	}
}

func (a *App) openStartupTab(sp *space.Space) {
	session := a.session(sp.ID)
	if !session.tabsKnown {
		if sp.LastOpen != "" {
			a.open(sp.LastOpen)
		}
		return
	}
	if session.activeTab != nil {
		ref := *session.activeTab
		if ref.isHome() {
			session.desk = true
			return
		}
		a.openIn(a.state.Get(ref.space), ref.rel)
	}
}

func (s *spaceSession) activateTab(p place) bool {
	if s.tabIndex(p) < 0 {
		return false
	}
	active := p
	s.activeTab = &active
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

func (a *App) nextRestorableTab(session *spaceSession, spaceID string) (place, bool) {
	for _, p := range session.tabMRU {
		if session.tabIndex(p) >= 0 && (p.space == spaceID || a.state.IsFavorite(p.space, p.rel)) {
			return p, true
		}
	}
	for _, tab := range session.tabs {
		p := tab.place
		if p.space == spaceID || a.state.IsFavorite(p.space, p.rel) {
			return p, true
		}
	}
	return place{}, false
}

func (a *App) noteShownTab(sp *space.Space, rel string) {
	if sp == nil || a.state.ActiveSpace() == nil {
		return
	}
	session := a.session(a.state.ActiveSpace().ID)
	session.desk = false
	p := place{space: sp.ID, rel: rel}
	session.ensureTab(p, a.residentDocument(sp.ID, rel))
	session.activateTab(p)
	visible := p
	session.tabScrollTo = &visible
}

func (a *App) activateTab(p place) bool {
	active := a.state.ActiveSpace()
	if active == nil {
		return false
	}
	session := a.session(active.ID)
	if session.tabIndex(p) < 0 {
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
	return sp != nil && a.showIn(sp, p.rel)
}

// leaveDocumentFor flushes or confirms the document on screen before
// something else replaces it. A deferred answer rebuilds through proceed.
func (a *App) leaveDocumentFor(proceed func()) bool {
	if a.doc == nil && a.split == nil {
		return true
	}
	if a.autosaveEnabled() {
		return a.flush()
	}
	return a.confirmLeaveDocs(a.leavingCurrentDoc(), proceed)
}

// openHomeTab shows the Space Desk in a tab: the existing one unless newTab,
// which adds another as the new-tab button does.
func (a *App) openHomeTab(newTab bool) {
	sp := a.state.ActiveSpace()
	if sp == nil || sp.IsExternal() {
		return
	}
	if !a.leaveDocumentFor(func() { a.openHomeTab(newTab) }) {
		return
	}
	session := a.session(sp.ID)
	var p place
	if !newTab {
		if session.activeTab != nil && session.activeTab.isHome() {
			p = *session.activeTab
		} else if i := session.homeTabIndex(); i >= 0 {
			p = session.tabs[i].place
		}
	}
	if p.rel == "" {
		p = a.newHomePlace(sp.ID)
		session.addHomeTab(p)
	}
	a.showHomeTabPlace(p)
}

// showHomeTabPlace makes the home tab p the one shown, once the document on
// screen has been left.
func (a *App) showHomeTabPlace(p place) {
	sp := a.state.Get(p.space)
	session := a.sessions[p.space]
	if sp == nil || session == nil || session.tabIndex(p) < 0 {
		return
	}
	if a.updates.whatsNewOpen {
		a.closeWhatsNew()
	}
	if a.split != nil {
		a.suspendSplit()
	}
	prev := a.doc
	a.syncOpen()
	if len(a.history) > 0 && a.at < len(a.history) {
		a.history = a.history[:a.at+1]
	}
	a.at = len(a.history)
	session.activateTab(p)
	session.doc = nil
	session.desk = true
	a.doc = nil
	if sp.LastOpen != "" {
		sp.LastOpen = ""
		a.saveState()
	}
	a.retireClosedDocuments(prev)
}

func (a *App) closeTab(p place) {
	active := a.state.ActiveSpace()
	if active == nil {
		return
	}
	session := a.session(active.ID)
	i := session.tabIndex(p)
	if i < 0 {
		return
	}
	tab := session.tabs[i]
	wasActive := session.activeTab != nil && *session.activeTab == p
	if group := session.split; group != nil {
		for paneIndex, pane := range group.panes {
			if pane.doc == nil || pane.doc.space.ID != p.space || pane.doc.rel != p.rel {
				continue
			}
			if group == a.split {
				a.closePane(paneIndex)
				return
			}
			if !a.confirmLeaveDocs([]*document{pane.doc}, func() { a.closeTab(p) }) {
				return
			}
			group.panes = slices.Delete(group.panes, paneIndex, paneIndex+1)
			if paneIndex < group.active {
				group.active--
			}
			group.active = min(group.active, len(group.panes)-1)
			if len(group.panes) < 2 {
				session.split = nil
				session.splitShown = false
			}
			session.removeTab(p)
			a.retireClosedDocuments(pane.doc)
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
	session.removeTab(p)
	if wasActive {
		a.doc = nil
		if next, ok := session.nextTab(); ok {
			a.activateTab(next)
			visible := next
			session.tabScrollTo = &visible
		}
	}
	a.retireClosedDocuments(tab.doc)
}

func (a *App) closeActiveTab() {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return
	}
	session := a.sessions[sp.ID]
	if session == nil || session.activeTab == nil {
		return
	}
	p := *session.activeTab
	if i := session.tabIndex(p); i >= 0 && session.tabs[i].fixed {
		session.setTabFixed(p, false)
		return
	}
	a.closeTab(p)
}

func (s *spaceSession) setTabFixed(p place, fixed bool) bool {
	i := s.tabIndex(p)
	if i < 0 || s.tabs[i].fixed == fixed {
		return false
	}
	tab := s.tabs[i]
	tab.fixed = fixed
	s.tabs = slices.Delete(s.tabs, i, i+1)
	insertAt := len(s.tabs)
	if fixed {
		insertAt = 0
		for insertAt < len(s.tabs) && s.tabs[insertAt].fixed {
			insertAt++
		}
	}
	s.tabs = slices.Insert(s.tabs, insertAt, tab)
	if s.activeTab != nil && *s.activeTab == p {
		s.tabScrollTo = &p
	}
	return true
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
