package app

import (
	"os"
	"slices"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

type tabEntry struct {
	place place
	fixed bool
	doc   *document
}

func (s *spaceSession) tabIndex(p place) int {
	for i := range s.tabs {
		if s.tabs[i].place == p {
			return i
		}
	}
	return -1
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

func (a *App) captureTabs() {
	for _, sp := range a.state.Spaces {
		session := a.sessions[sp.ID]
		if session == nil || !session.tabsKnown {
			continue
		}
		saved := &space.TabState{Active: -1}
		for index, tab := range session.tabs {
			saved.Open = append(saved.Open, space.DocumentTab{Space: tab.place.space, Path: tab.place.rel, Fixed: tab.fixed})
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
	sp := a.state.Get(p.space)
	return sp != nil && a.showIn(sp, p.rel)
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
