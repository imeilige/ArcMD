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

func (a *App) captureTabs() {
	for _, sp := range a.state.Spaces {
		s := a.sessions[sp.ID]
		if s == nil || !s.tabsKnown {
			continue
		}
		saved := &space.TabState{Active: -1}
		for i, tab := range s.tabs {
			saved.Open = append(saved.Open, space.DocumentTab{Space: tab.place.space, Path: tab.place.rel, Fixed: tab.fixed})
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
	return len(s.tabs) > 1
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
	sp := a.state.Get(p.space)
	if sp == nil || !a.showIn(sp, p.rel) {
		return false
	}
	a.noteShownTab(sp, p.rel)
	return true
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
