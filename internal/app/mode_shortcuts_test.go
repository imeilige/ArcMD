package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Issue #126: repeatedly alternating focus mode (⇧⌘F) and spaces overview
// (⌃⌘S / Ctrl+Alt+S) in either order must always switch cleanly without
// leaving hidden library state behind focus mode or dropping shortcuts.
func TestModeShortcutFocusOverviewRepeatedToggle(t *testing.T) {
	a, tt := libraryApp(t)
	assertExclusive := func(step string) {
		t.Helper()
		if a.focus && a.library.open {
			t.Fatalf("%s: focus and library both active", step)
		}
	}

	// Sequence A: focus first, then alternate focus <-> overview repeatedly
	// (both rapid back-to-back presses and settled presses).
	for i := range 10 {
		tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
		tt.Frame()
		if i%2 == 0 {
			settle(tt)
		}
		assertExclusive("after focus shortcut")
		if !a.focus || a.library.open {
			t.Fatalf("cycle %d focus: focus=%v library=%v", i, a.focus, a.library.open)
		}
		if !tt.HasText("退出专注模式") {
			t.Fatalf("cycle %d focus view missing exit button: %q", i, tt.Texts())
		}

		tt.Key(ctrlCmd(), ui.KeyS)
		tt.Frame()
		if i%2 == 0 {
			settle(tt)
		}
		assertExclusive("after overview shortcut")
		if a.focus || !a.library.open || a.library.page != libSpaces {
			t.Fatalf("cycle %d overview: focus=%v library=%v page=%v", i, a.focus, a.library.open, a.library.page)
		}
		if _, ok := tt.Find("打开空间 Work"); !ok {
			t.Fatalf("cycle %d overview missing Work card: %q", i, tt.Texts())
		}
	}

	// Sequence B: from open overview, enter focus mode and exit focus mode;
	// exiting focus mode must return to the normal document view, not resurrect
	// the previously closed overview.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	assertExclusive("overview -> focus")
	if !a.focus || a.library.open {
		t.Fatalf("overview -> focus: focus=%v library=%v", a.focus, a.library.open)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	assertExclusive("exit focus")
	if a.focus || a.library.open {
		t.Fatalf("exit focus resurrected library: focus=%v library=%v", a.focus, a.library.open)
	}
	if !tt.HasText("收藏") {
		t.Fatalf("normal sidebar missing after exiting focus: %q", tt.Texts())
	}

	// Rapid focus -> overview without settling in between must cancel pending
	// document focus so Escape still closes the library cleanly.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || !a.library.open || a.library.page != libSpaces {
		t.Fatalf("rapid focus -> overview failed: focus=%v library=%v page=%v", a.focus, a.library.open, a.library.page)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 700})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.library.open {
		t.Fatal("Escape did not close library after rapid focus -> overview switch")
	}
}

func TestModeShortcutLibraryPagesAndFocus(t *testing.T) {
	a, tt := libraryApp(t)
	wireCloudSyncMock(t, a)

	// Open library, move to Recently Deleted (whose search input auto-focuses).
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	settle(tt)
	if !a.library.open {
		t.Fatal("⇧⌘L did not open library")
	}
	if err := tt.Click("最近删除"); err != nil {
		t.Fatalf("click trash tab: %v", err)
	}
	settle(tt)
	if a.library.page != libTrash {
		t.Fatalf("expected libTrash, got %v", a.library.page)
	}

	// Focus shortcut from Trash (even with search input focused) enters focus
	// mode and closes library.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus || a.library.open {
		t.Fatalf("trash -> focus: focus=%v library=%v", a.focus, a.library.open)
	}

	// Library shortcut from focus mode exits focus mode and reopens last page.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	settle(tt)
	if a.focus || !a.library.open || a.library.page != libTrash {
		t.Fatalf("focus -> library: focus=%v library=%v page=%v", a.focus, a.library.open, a.library.page)
	}

	// Overview shortcut from Trash switches to Spaces page; pressing it again
	// closes the library and restores document focus.
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || !a.library.open || a.library.page != libSpaces {
		t.Fatalf("trash -> overview: focus=%v library=%v page=%v", a.focus, a.library.open, a.library.page)
	}
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || a.library.open {
		t.Fatalf("overview toggle off: focus=%v library=%v", a.focus, a.library.open)
	}
	if a.doc == nil || !a.doc.ed.Focused() {
		t.Fatal("closing library did not restore focus to the active document")
	}
}

func TestModeShortcutSpaceDeskAndUnsavedPrompt(t *testing.T) {
	a, tt := libraryApp(t)
	tt.Resize(1360, 860)
	tt.Frame()

	// From focus mode, Space Desk shortcut exits focus mode and opens Space Desk
	// instead of leaving the user on the empty focus fallback screen.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus {
		t.Fatal("failed to enter focus mode")
	}
	tt.Key(ctrlCmd(), ui.KeyH)
	settle(tt)
	if a.focus || a.library.open || a.doc != nil {
		t.Fatalf("focus -> space-home: focus=%v library=%v doc=%v", a.focus, a.library.open, a.doc)
	}
	if !tt.HasText("最近编辑") {
		t.Fatalf("Space Desk missing after focus -> space-home: %q", tt.Texts())
	}

	// While already on Space Desk, open All Spaces then return via space-home.
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if !a.library.open || a.library.page != libSpaces {
		t.Fatalf("space-home -> overview: open=%v page=%v", a.library.open, a.library.page)
	}
	tt.Key(ctrlCmd(), ui.KeyH)
	settle(tt)
	if a.library.open || a.focus || !tt.HasText("最近编辑") {
		t.Fatalf("overview -> space-home on empty doc failed: focus=%v library=%v", a.focus, a.library.open)
	}

	// Pressing focus shortcut on Space Desk keeps the existing fallback page,
	// and space-home / overview can exit it cleanly without getting stuck.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus || !tt.HasText("专注模式下没有可编辑的文档。") {
		t.Fatalf("expected focus fallback on Space Desk: focus=%v texts=%q", a.focus, tt.Texts())
	}
	tt.Key(ctrlCmd(), ui.KeyH)
	settle(tt)
	if a.focus || !tt.HasText("最近编辑") {
		t.Fatalf("space-home did not exit focus fallback: focus=%v", a.focus)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || !a.library.open || a.library.page != libSpaces {
		t.Fatalf("overview did not exit focus fallback: focus=%v library=%v page=%v", a.focus, a.library.open, a.library.page)
	}
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)

	// An unsaved document with autosave off stays in its tab when focus mode
	// gives way to Space Desk, so no save decision is needed.
	a.open("Welcome.md")
	settle(tt)
	a.prefs.NoAutosave = true
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	caretAtEnd(a, tt)
	tt.Type(" unsaved change")
	tt.Frame()

	tt.Key(ctrlCmd(), ui.KeyH)
	settle(tt)
	if a.unsaved.open || a.focus || a.doc != nil {
		t.Fatalf("Space Desk asked for a save or stayed in focus: unsaved=%v focus=%v doc=%v", a.unsaved.open, a.focus, a.doc)
	}
	if !tt.HasText("最近编辑") {
		t.Fatalf("Space Desk not shown: %q", tt.Texts())
	}

	// The tab kept the unsaved text.
	if !a.activateTab(place{space: a.state.ActiveSpace().ID, rel: "Welcome.md"}) {
		t.Fatal("could not return to the Welcome.md tab")
	}
	settle(tt)
	if a.doc == nil || !a.doc.dirty() || !strings.Contains(a.doc.text(), "unsaved change") {
		t.Fatalf("returning to the tab lost the draft: doc=%v", a.doc)
	}
}

func TestModeShortcutSidebarQASplitAndCreate(t *testing.T) {
	a, tt := libraryApp(t)
	tt.Resize(1360, 860)
	tt.Frame()

	// Focus mode -> sidebar shortcut exits focus and shows sidebar.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settle(tt)
	if a.focus || a.folded() || !tt.HasText("收藏") {
		t.Fatalf("focus -> sidebar: focus=%v folded=%v", a.focus, a.folded())
	}
	if !tt.Focused("文档") {
		t.Fatal("showing the sidebar from focus mode lost the typing focus")
	}

	// Open library -> sidebar shortcut closes library and folds sidebar;
	// pressing sidebar shortcut again unfolds it.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	settle(tt)
	if !a.library.open {
		t.Fatal("expected library open")
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settle(tt)
	if a.library.open || !a.folded() {
		t.Fatalf("library -> sidebar: library=%v folded=%v", a.library.open, a.folded())
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settle(tt)
	if a.folded() {
		t.Fatal("second ⌘\\ did not unfold sidebar")
	}

	// Focus mode -> QA shortcut exits focus and opens QA panel.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyJ)
	settle(tt)
	if a.focus || !a.qa.open {
		t.Fatalf("focus -> qa: focus=%v qa=%v", a.focus, a.qa.open)
	}
	// Library -> QA shortcut closes library and keeps QA open.
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if !a.library.open {
		t.Fatal("expected overview open")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	settle(tt)
	if a.library.open || !a.qa.open {
		t.Fatalf("library -> qa: library=%v qa=%v", a.library.open, a.qa.open)
	}
	// Close QA cleanly.
	tt.Key(ui.Cmd, ui.KeyJ)
	settle(tt)
	if a.qa.open {
		t.Fatal("⌘J did not close QA")
	}

	// Split active + focus mode -> split-next and split-add both exit focus mode.
	a.openSplit(a.state.ActiveSpace(), "Journal/Ideas.md", false, false)
	settle(tt)
	if a.split == nil || len(a.split.panes) != 2 {
		t.Fatalf("expected 2 split panes, got %+v", a.split)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus {
		t.Fatal("expected focus mode active with split")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	settle(tt)
	if a.focus {
		t.Fatal("split-next did not exit focus mode")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyEqual)
	settle(tt)
	if a.focus || !a.palette.open {
		t.Fatalf("split-add from focus: focus=%v palette=%v", a.focus, a.palette.open)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)

	// New doc while library is open closes library and opens the new document.
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyN)
	settle(tt)
	if a.library.open || a.doc == nil {
		t.Fatalf("new-doc from library: library=%v doc=%v", a.library.open, a.doc)
	}

	// New folder while in focus mode reveals sidebar so rename is visible and
	// Escape cleanly cancels renaming instead of leaving stale a.renaming.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	settle(tt)
	if a.focus || a.library.open || a.folded() || a.renaming == "" {
		t.Fatalf("new-folder from focus: focus=%v library=%v folded=%v renaming=%q", a.focus, a.library.open, a.folded(), a.renaming)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.renaming != "" {
		t.Fatalf("Escape did not clear folder rename: %q", a.renaming)
	}

	// Escape while replace modal is open over library must close only the modal,
	// leaving library open until a second Escape.
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	settle(tt)
	if !a.replace.open || !a.library.open {
		t.Fatalf("expected replace modal over library: replace=%v library=%v", a.replace.open, a.library.open)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.replace.open || !a.library.open {
		t.Fatalf("first Escape should close replace modal only: replace=%v library=%v", a.replace.open, a.library.open)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 700})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.library.open {
		t.Fatal("second Escape should close library")
	}
}

func TestModeShortcutSourceAndDatabaseFocus(t *testing.T) {
	a, tt := libraryApp(t)
	tt.Resize(1360, 860)
	tt.Frame()

	// Markdown source mode (TextArea focused): focus <-> overview works cleanly.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	settle(tt)
	if a.doc == nil || !a.doc.source {
		t.Fatal("failed to enter Markdown source mode")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus || a.library.open {
		t.Fatalf("source -> focus: focus=%v library=%v", a.focus, a.library.open)
	}
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || !a.library.open || a.library.page != libSpaces {
		t.Fatalf("source focus -> overview: focus=%v library=%v page=%v", a.focus, a.library.open, a.library.page)
	}
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.library.open || a.focus {
		t.Fatalf("source overview close: focus=%v library=%v", a.focus, a.library.open)
	}

	// Database document: focus remount preserves keyboard focus, and rapid
	// focus -> overview cancels pending db focus so Escape closes Library.
	a.newDatabase("")
	settle(tt)
	if a.doc == nil || !a.doc.isDatabase() {
		t.Fatalf("expected database document open, got %+v", a.doc)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if !a.focus || !a.doc.dbView.RootHandle.Focused() {
		t.Fatalf("database focus mode lost focus: focus=%v dbFocused=%v", a.focus, a.doc.dbView.RootHandle.Focused())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if a.focus || !a.doc.dbView.RootHandle.Focused() {
		t.Fatalf("exiting database focus mode lost focus: focus=%v dbFocused=%v", a.focus, a.doc.dbView.RootHandle.Focused())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Key(ctrlCmd(), ui.KeyS)
	settle(tt)
	if a.focus || !a.library.open {
		t.Fatalf("rapid db focus -> overview: focus=%v library=%v", a.focus, a.library.open)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 700})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.library.open {
		t.Fatal("Escape did not close library after rapid db focus -> overview")
	}
}
