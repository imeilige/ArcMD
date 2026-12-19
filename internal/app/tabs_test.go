package app

import (
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// TestTabsSnapshot renders two tabs in the toolbar for a visual check.
func TestTabsSnapshot(t *testing.T) {
	dir := snapshotDir(t, "snapshot only")
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	for _, rel := range []string{"First.md", "Second.md"} {
		if err := vault.Write(sp.Root, rel, "# "+rel+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	a.open("First.md")
	a.open("Second.md")
	a.doc.ed.ReplaceText(nil, "Draft ")
	tt.Frame()
	savePNG(t, filepath.Join(dir, "tab-strip.png"), tt)
}

func TestDocumentTabsKeepEditorsAndClose(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "First.md", "# First\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(sp.Root, "Second.md", "# Second\n"); err != nil {
		t.Fatal(err)
	}
	a.open("First.md")
	a.open("Second.md")
	first := place{sp.ID, "First.md"}
	firstDoc := a.residentDocument(sp.ID, "First.md")
	s := a.session(sp.ID)
	if s.tabIndex(first) < 0 || s.tabIndex(place{sp.ID, "Second.md"}) < 0 || firstDoc == nil {
		t.Fatalf("tabs=%d first=%v", len(s.tabs), firstDoc)
	}
	if !a.activateTab(first) {
		t.Fatal("could not activate first tab")
	}
	if a.doc != firstDoc || s.activeTab == nil || *s.activeTab != first {
		t.Fatal("first tab did not retain its editor")
	}
	a.closeTab(place{sp.ID, "Second.md"})
	if s.tabIndex(place{sp.ID, "Second.md"}) >= 0 {
		t.Fatalf("tabs after close = %d", len(s.tabs))
	}
	a.closeTab(first)
	if a.doc != nil && a.doc.rel == "Welcome.md" {
		a.closeTab(place{sp.ID, "Welcome.md"})
	}
	if s.tabIndex(first) >= 0 || a.doc != nil {
		t.Fatal("last tab did not close")
	}
	a.captureTabs()
	if sp.Tabs == nil {
		t.Fatal("closed tabs persisted")
	}
	tt.Frame()
}

func TestDocumentTabsRestoreAndShortcut(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "First.md", "# First\n"); err != nil {
		t.Fatal(err)
	}
	sp.Tabs = &space.TabState{Open: []space.DocumentTab{{Space: sp.ID, Path: "First.md"}}, Active: 0}
	s := &spaceSession{}
	a.sessions[sp.ID] = s
	a.restoreTabState(s, sp)
	a.openStartupTab(sp)
	if len(s.tabs) != 1 || s.activeTab == nil {
		t.Fatal("saved tab was not restored")
	}
	if a.doc == nil || a.doc.rel != "First.md" || s.activeTab == nil || *s.activeTab != (place{sp.ID, "First.md"}) {
		t.Fatal("startup did not open saved tab")
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(s.tabs) != 0 {
		t.Fatal("close-tab shortcut did not close the active tab")
	}
}

// A Space Desk tab persists as a home entry with no path and comes back as the
// space's active tab.
func TestHomeTabPersistsAndRestores(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "First.md", "# First\n"); err != nil {
		t.Fatal(err)
	}
	a.open("First.md")
	a.openHomeTab(true)
	s := a.session(sp.ID)
	homeIndex := s.homeTabIndex()
	if homeIndex < 0 || s.activeTab == nil || !s.activeTab.isHome() {
		t.Fatalf("home tab: tabs=%d active=%v", len(s.tabs), s.activeTab)
	}
	if !a.isSpaceDeskActive() || a.doc != nil {
		t.Fatal("the desk is not on screen")
	}
	a.captureTabs()
	if sp.Tabs == nil || len(sp.Tabs.Open) != len(s.tabs) || sp.Tabs.Active != homeIndex {
		t.Fatalf("captured tabs = %+v", sp.Tabs)
	}
	if home := sp.Tabs.Open[homeIndex]; !home.Home || home.Path != "" || home.Space != sp.ID {
		t.Fatalf("home entry = %+v", home)
	}

	// A fresh session restores the home tab as the one shown.
	restored := &spaceSession{}
	a.sessions[sp.ID] = restored
	a.restoreTabState(restored, sp)
	if len(restored.tabs) != len(s.tabs) || restored.activeTab == nil || !restored.activeTab.isHome() || !restored.desk {
		t.Fatalf("restored: tabs=%d active=%v desk=%v", len(restored.tabs), restored.activeTab, restored.desk)
	}
	tt.Frame()
}

// Coming back to a space lands on its desk tab, with the draft it was writing.
func TestHomeTabKeepsDeskAndDraftAcrossSpaces(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	second := a.state.Add("Second", t.TempDir())
	a.openHomeTab(false)
	tt.Frame()
	tt.Key(0, ui.KeyN)
	tt.Frame()
	if a.home.morphView != homeMorphComposer {
		t.Fatal("the desk composer did not open")
	}
	tt.Type("Home draft")
	tt.Frame()

	a.switchSpace(second.ID)
	tt.Frame()
	a.switchSpace(first.ID)
	tt.Frame()
	if !a.isSpaceDeskActive() || a.doc != nil {
		t.Fatal("the space did not come back to its desk")
	}
	if !a.session(first.ID).desk {
		t.Fatal("the session forgot it was left on the desk")
	}
	if got := a.session(first.ID).morphDrafts[homeActNote].text; got != "Home draft" {
		t.Fatalf("draft = %q", got)
	}
}

// Closing the only desk tab shows the document behind it again.
func TestClosingHomeTabFallsBackToDocument(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "First.md", "# First\n"); err != nil {
		t.Fatal(err)
	}
	a.open("First.md")
	a.openHomeTab(false)
	s := a.session(sp.ID)
	if s.activeTab == nil || !s.activeTab.isHome() {
		t.Fatal("the desk tab is not active")
	}
	a.closeTab(*s.activeTab)
	if a.doc == nil || a.doc.rel != "First.md" {
		t.Fatalf("closing the desk tab did not show the document: %v", a.doc)
	}
	if s.homeTabIndex() >= 0 || s.tabIndex(place{sp.ID, "First.md"}) < 0 {
		t.Fatalf("tabs after close = %+v", s.tabs)
	}
	tt.Frame()
}
