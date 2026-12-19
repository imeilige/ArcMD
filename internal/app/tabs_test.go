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
