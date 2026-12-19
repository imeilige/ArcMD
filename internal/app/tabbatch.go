package app

import (
	"slices"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
)

type tabCloseScope int

const (
	closeOthers tabCloseScope = iota
	closeRight
	closeAll
)

type tabCloseCommand struct {
	label        string
	scope        tabCloseScope
	includeFixed bool
}

var tabCloseCommands = []tabCloseCommand{
	{"关闭其他标签", closeOthers, false},
	{"关闭右侧标签", closeRight, false},
	{"关闭所有未固定标签", closeAll, false},
	{"关闭其他标签（含固定标签）", closeOthers, true},
	{"关闭所有标签（含固定标签）", closeAll, true},
}

func (cmd tabCloseCommand) matches(tab tabEntry, index, anchor int) bool {
	if tab.fixed && !cmd.includeFixed {
		return false
	}
	switch cmd.scope {
	case closeOthers:
		return index != anchor
	case closeRight:
		return index > anchor
	default:
		return cmd.scope == closeAll
	}
}

// tabBatchMenu adds the bulk close commands to a tab's context menu.
func (a *App) tabBatchMenu(m *editor.PopupMenu, s *spaceSession, anchor int) {
	for index, cmd := range tabCloseCommands {
		if index == 0 || cmd.includeFixed != tabCloseCommands[index-1].includeFixed {
			m.Separator()
		}
		enabled := false
		for pos, tab := range s.tabs {
			if cmd.matches(tab, pos, anchor) {
				enabled = true
				break
			}
		}
		cmd := cmd
		menuItem(m, nil, i18n.T(cmd.label)).Disabled(!enabled).OnClick(func() {
			if anchor >= len(s.tabs) {
				return
			}
			a.closeTabBatch(s, s.tabs[anchor].place, cmd)
		})
	}
}

func (a *App) closeTabBatch(s *spaceSession, anchor place, cmd tabCloseCommand) {
	index := s.tabIndex(anchor)
	if index < 0 {
		return
	}
	var targets []tabEntry
	var leaving []*document
	for pos, tab := range s.tabs {
		if cmd.matches(tab, pos, index) {
			targets = append(targets, tab)
			if tab.doc != nil && !a.tabHeldElsewhere(s, tab.doc) {
				leaving = append(leaving, tab.doc)
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	finish := func() {
		sp := a.state.ActiveSpace()
		if sp == nil || a.sessions[sp.ID] != s {
			return
		}
		a.finishTabBatch(s, targets)
	}
	if !a.confirmLeaveDocs(leaving, finish) {
		return
	}
	finish()
}

// tabHeldElsewhere keeps a document whose editor a window or another
// space still shows: closing a viewer tab must not retire it.
func (a *App) tabHeldElsewhere(current *spaceSession, doc *document) bool {
	for _, session := range a.sessions {
		if session == current {
			continue
		}
		if session.doc == doc || slices.ContainsFunc(session.tabs, func(tab tabEntry) bool { return tab.doc == doc }) {
			return true
		}
	}
	return slices.ContainsFunc(a.windows, func(window *docWindow) bool { return window.doc == doc })
}

func (a *App) finishTabBatch(s *spaceSession, targets []tabEntry) {
	a.syncSplit()
	removed := make(map[place]bool, len(targets))
	for _, tab := range targets {
		ref := tab.place
		if tab.doc != nil {
			ref = place{tab.doc.space.ID, tab.doc.rel}
		}
		removed[ref] = true
	}
	var retired []*document
	s.tabs = slices.DeleteFunc(s.tabs, func(tab tabEntry) bool {
		if !removed[tab.place] {
			return false
		}
		retired = append(retired, tab.doc)
		return true
	})
	s.tabMRU = slices.DeleteFunc(s.tabMRU, func(ref place) bool { return removed[ref] })
	if s.activeTab != nil && removed[*s.activeTab] {
		s.activeTab = nil
	}
	wasRemoved := func(doc *document) bool { return doc != nil && removed[place{doc.space.ID, doc.rel}] }
	if wasRemoved(s.doc) {
		s.doc = nil
	}
	if group := s.split; group != nil {
		current := group.panes[group.active]
		before := len(group.panes)
		group.panes = slices.DeleteFunc(group.panes, func(pane *splitPane) bool { return wasRemoved(pane.doc) })
		if len(group.panes) < 2 || !slices.ContainsFunc(group.panes, func(pane *splitPane) bool { return pane.doc != nil }) {
			if a.split == group {
				a.split = nil
			}
			s.split, s.splitShown = nil, false
		} else if len(group.panes) != before {
			group.active = max(0, slices.Index(group.panes, current))
			for _, pane := range group.panes {
				pane.factor = 1 / float32(len(group.panes))
			}
			if a.split == group && current != group.panes[group.active] {
				a.split = nil
			}
		}
	}
	if wasRemoved(a.doc) || s.activeTab == nil {
		a.doc = nil
		if next, ok := s.nextTab(); ok {
			a.activateTab(next)
		} else if sp := a.state.ActiveSpace(); sp != nil {
			// An empty strip means the space has no document to reopen on
			// the next launch; leaving LastOpen would restore a closed tab.
			sp.LastOpen = ""
		}
	}
	a.retireClosedDocuments(retired...)
	a.captureTabs()
	a.saveState()
	a.modelChanged()
}
