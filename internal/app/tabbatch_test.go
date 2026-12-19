package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func restartTabTestApp(t *testing.T, app *App) *App {
	t.Helper()
	app.quitting = true
	if !app.closeMain(nil, "darwin") {
		t.Fatal("quit was canceled")
	}
	restarted, err := New(app.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.closePlugins)
	return restarted
}

func chooseTabCommand(t *testing.T, tester *ui.Tester, filename, command string) {
	t.Helper()
	tester.Frame()
	if err := tester.RightClick(filename); err != nil {
		t.Fatal(err)
	}
	if err := uitest.ChooseMenuItem(tester, command); err != nil {
		t.Fatal(err)
	}
}

func TestBatchTabMenu(t *testing.T) {
	for _, test := range []struct {
		command string
		want    []string
		active  string
	}{
		{"关闭其他标签", []string{"Welcome.md", "Journal/Ideas.md"}, "Journal/Ideas.md"},
		{"关闭右侧标签", []string{"Welcome.md", "Journal/Ideas.md"}, "Journal/Ideas.md"},
		{"关闭所有未固定标签", []string{"Welcome.md"}, "Welcome.md"},
		{"关闭其他标签（含固定标签）", []string{"Journal/Ideas.md"}, "Journal/Ideas.md"},
		{"关闭所有标签（含固定标签）", nil, ""},
	} {
		t.Run(test.command, func(t *testing.T) {
			app, tester := newTestApp(t)
			sp := app.state.ActiveSpace()
			session := app.session(sp.ID)
			session.setTabFixed(place{sp.ID, "Welcome.md"}, true)
			app.open("Journal/Ideas.md")
			if err := writeNative(root(app), "Last.md", "# Last"); err != nil {
				t.Fatal(err)
			}
			app.open("Last.md")
			tester.Frame()
			if err := tester.RightClick("Ideas.md"); err != nil {
				t.Fatal(err)
			}
			if app.doc.rel != "Last.md" {
				t.Fatal("context menu activated the clicked tab")
			}
			if err := uitest.ChooseMenuItem(tester, test.command); err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, tab := range session.tabs {
				paths = append(paths, tab.place.rel)
			}
			if !slices.Equal(paths, test.want) {
				t.Fatalf("tabs = %v, want %v", paths, test.want)
			}
			if test.active == "" {
				if app.doc != nil || session.activeTab != nil {
					t.Fatal("expected empty space page")
				}
			} else if app.doc == nil || app.doc.rel != test.active || session.activeTab == nil || session.activeTab.rel != test.active {
				t.Fatal("wrong active tab")
			}
		})
	}
}

func TestBatchTabMenuDisabled(t *testing.T) {
	app, tester := newTestApp(t)
	sp := app.state.ActiveSpace()
	app.session(sp.ID).setTabFixed(place{sp.ID, "Welcome.md"}, true)
	app.open("Journal/Ideas.md")
	app.session(sp.ID).setTabFixed(place{sp.ID, "Journal/Ideas.md"}, true)
	tester.Frame()
	for _, label := range []string{"关闭其他标签", "关闭右侧标签", "关闭所有未固定标签"} {
		uitest.CloseMenu(tester)
		if err := tester.RightClick("Welcome.md"); err != nil {
			t.Fatal(err)
		}
		if err := uitest.ChooseMenuItem(tester, label); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Fatalf("%s: %v", label, err)
		}
	}
}

func TestBatchTabUnsaved(t *testing.T) {
	for _, decision := range []string{"取消", "保存", "不保存", "保存冲突"} {
		t.Run(decision, func(t *testing.T) {
			app, tester := newTestApp(t)
			app.prefs.NoAutosave = true
			app.doc.ed.ReplaceText(nil, "local changes ")
			app.open("Journal/Ideas.md")
			app.doc.ed.ReplaceText(nil, "local changes ")
			session := app.session(app.state.ActiveSpace().ID)
			chooseTabCommand(t, tester, "Ideas.md", "关闭所有未固定标签")
			if !app.unsaved.open || len(app.unsaved.docs) != 2 || len(session.tabs) != 2 {
				t.Fatal("expected a single prompt before removing either tab")
			}
			button := decision
			if decision == "保存冲突" {
				if err := os.WriteFile(filepath.Join(root(app), "Journal/Ideas.md"), []byte("# Changed externally"), 0600); err != nil {
					t.Fatal(err)
				}
				button = "保存"
			}
			if err := tester.Click(button); err != nil {
				t.Fatal(err)
			}
			if decision == "取消" || decision == "保存冲突" {
				if len(session.tabs) != 2 {
					t.Fatal("partially closed tabs")
				}
			} else {
				if len(session.tabs) != 0 || app.doc != nil || app.unsaved.open {
					t.Fatal("batch did not finish")
				}
				for _, path := range []string{"Welcome.md", "Journal/Ideas.md"} {
					data, err := os.ReadFile(filepath.Join(root(app), path))
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(string(data), "local changes") != (decision == "保存") {
						t.Fatal("unexpected contents of", path)
					}
				}
			}
		})
	}
}

func TestBatchTabCloseRightKeepsPinnedAndCurrent(t *testing.T) {
	app, tester := newTestApp(t)
	sp := app.state.ActiveSpace()
	session := app.session(sp.ID)
	app.open("Journal/Ideas.md")
	session.setTabFixed(place{sp.ID, "Welcome.md"}, true)
	session.setTabFixed(place{sp.ID, "Journal/Ideas.md"}, true)
	if err := writeNative(root(app), "Temp.md", "# Temp"); err != nil {
		t.Fatal(err)
	}
	app.open("Temp.md")
	app.activateTab(place{sp.ID, "Journal/Ideas.md"})
	before := app.doc
	tester.Frame()
	if err := tester.RightClick("Welcome.md"); err != nil {
		t.Fatal(err)
	}
	chooseTabCommand(t, tester, "Welcome.md", "关闭右侧标签")
	if app.doc != before || len(session.tabs) != 2 || !session.tabs[1].fixed {
		t.Fatal("closing to the right disturbed a pinned tab or selection")
	}
}

func TestBatchTabSplit(t *testing.T) {
	app, tester := splitTestApp(t)
	sp := app.state.ActiveSpace()
	session := app.session(sp.ID)
	app.openSplit(sp, "Third.arcmd", false, false)
	app.activateTab(place{sp.ID, "Left.arcmd"})
	app.activateTab(place{sp.ID, "Third.arcmd"})
	tester.Frame()
	if err := tester.RightClick("Right.arcmd"); err != nil {
		t.Fatal(err)
	}
	if session.activeTab == nil || session.activeTab.rel != "Third.arcmd" || len(session.tabMRU) < 2 {
		t.Fatal("expected active rightmost split tab")
	}
	next := session.tabMRU[1]
	if err := uitest.ChooseMenuItem(tester, "关闭右侧标签"); err != nil {
		t.Fatal(err)
	}
	if app.split == nil || len(app.split.panes) != 2 || app.doc == nil || app.doc.rel != next.rel {
		t.Fatalf("expected surviving split on %v, got split %v, selection %v", next, app.split != nil, session.activeTab)
	}
	app.open("Welcome.md")
	if app.split != nil || session.split == nil {
		t.Fatal("expected a suspended split")
	}
	chooseTabCommand(t, tester, "Welcome.md", "关闭其他标签（含固定标签）")
	if session.split != nil || len(session.tabs) != 1 || app.doc.rel != "Welcome.md" {
		t.Fatal("closed tabs survived in suspended split")
	}
	if err := writeNative(root(app), "Extra.md", "# Extra"); err != nil {
		t.Fatal(err)
	}
	app.open("Extra.md")
	chooseTabCommand(t, tester, "Welcome.md", "关闭所有标签（含固定标签）")
	restarted := restartTabTestApp(t, app)
	if restarted.doc != nil || restarted.split != nil || len(restarted.session(sp.ID).tabs) != 0 {
		t.Fatal("closed tabs or panes restored on restart")
	}
}

func TestBatchTabSharedFavorite(t *testing.T) {
	app, tester := newTestApp(t)
	owner := app.state.ActiveSpace()
	app.open("Journal/Ideas.md")
	shared := app.doc
	app.state.ToggleFavorite(owner.ID, shared.rel)
	other := app.state.Add("Other", t.TempDir())
	if err := writeNative(other.Root, "Other.md", "# Other"); err != nil {
		t.Fatal(err)
	}
	app.switchSpace(other.ID)
	app.open("Other.md")
	app.openFavorite(space.Favorite{Space: owner.ID, Path: shared.rel})
	session := app.session(other.ID)
	sharedTab := place{owner.ID, shared.rel}
	session.ensureTab(sharedTab, shared)
	session.activateTab(sharedTab)
	app.prefs.NoAutosave = true
	app.doc.ed.ReplaceText(nil, "Keep in owning space ")
	tester.Frame()
	chooseTabCommand(t, tester, "Ideas.md", "关闭所有标签（含固定标签）")
	if app.unsaved.open || app.doc != nil || len(app.session(other.ID).tabs) != 0 {
		t.Fatal("shared editor should remain open only in its other space")
	}
	app.switchSpace(owner.ID)
	if app.doc != shared || !shared.dirty() || len(app.session(owner.ID).tabs) != 2 {
		t.Fatal("closing viewer tabs changed owner session or lost edits")
	}
}

func TestBatchTabAutosaveConflict(t *testing.T) {
	app, tester := newTestApp(t)
	app.open("Journal/Ideas.md")
	app.doc.ed.ReplaceText(nil, "local edit ")
	if err := os.WriteFile(filepath.Join(root(app), "Journal/Ideas.md"), []byte("# Disk edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	chooseTabCommand(t, tester, "Ideas.md", "关闭所有标签（含固定标签）")
	if tabs := app.session(app.state.ActiveSpace().ID).tabs; len(tabs) != 2 || !app.doc.dirty() {
		t.Fatal("autosave conflict must abort the entire batch")
	}
}

func TestBatchTabMenuSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render tab close commands")
	app, tester := newTestApp(t)
	app.open("Journal/Ideas.md")
	tester.Resize(640, 520)
	settle(tester)
	if err := tester.RightClick("Ideas.md"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	savePNG(t, filepath.Join(dir, "tab-batch-menu-640.png"), tester)
}
