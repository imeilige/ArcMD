package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/templates"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// saveSettle lets autosave write the document, and the file follow its title.
func saveSettle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(autosaveDelay + 50*time.Millisecond)
	tt.Frame()
	tt.Frame()
}

// A new document starts in its empty title, with the starter below, and
// its file is named by the title written, and renamed while it changes.
func TestNewDocumentIsNamedByItsTitle(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "未命名.md" {
		t.Fatalf("new document %+v", a.doc)
	}
	if !tt.Focused("文档") || a.doc.ed.Caret != 0 || !a.doc.ed.Blank() {
		t.Fatal("the new page is not blank with the caret in its title")
	}
	if !tt.HasText("快速开始") {
		t.Errorf("starter missing: %q", tt.Texts())
	}
	tt.Type("Trip")
	settle(tt)
	if a.doc.rel != "Trip.md" || !tt.HasText("Trip") {
		t.Fatalf("file %q, want Trip.md", a.doc.rel)
	}
	if _, err := os.Stat(filepath.Join(root(a), "未命名.md")); !os.IsNotExist(err) {
		t.Error("the untitled file is still there")
	}
	tt.Type(" Plan")
	settle(tt)
	if a.doc.rel != "Trip Plan.md" || !tt.Focused("文档") {
		t.Fatalf("file %q after the title grew", a.doc.rel)
	}
	// A name given by hand stays, whatever the title becomes.
	a.renameIn(a.doc.space, a.doc.rel)
	a.newName = "Mine"
	a.commitRename()
	a.doc.ed.SetSelection(9, 9)
	tt.Type(" 2026")
	settle(tt)
	if a.doc.rel != "Mine.md" {
		t.Errorf("file %q, want the name given by hand", a.doc.rel)
	}
}

func TestNewDocumentFromLibraryWaitsForUnsavedDecision(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.NoAutosave = true
	caretAtEnd(a, tt)
	tt.Type(" pending edit")
	old := a.doc
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyN)
	settle(tt)
	if a.unsaved.open {
		t.Fatal("a tab keeps the draft, so creating a document needs no save decision")
	}
	if a.library.open || a.doc == nil || a.doc.rel != untitled+".md" || !tt.Focused("文档") {
		t.Fatal("creating should make a single document and focus its editor")
	}
	if !a.activateTab(place{space: a.state.ActiveSpace().ID, rel: old.rel}) {
		t.Fatal("the pending document lost its tab")
	}
	settle(tt)
	if a.doc != old || !old.dirty() {
		t.Fatal("the pending edit was lost")
	}
}

// A title another file has is numbered, and an existing document is
// never renamed for its title.
func TestTitleNameTakenAndOldDocuments(t *testing.T) {
	a, tt := newTestApp(t)
	// Welcome's title is "Welcome to ArcMD", its file Welcome.
	a.doc.ed.SetSelection(0, 0)
	tt.Type("Hi ")
	settle(tt)
	if a.doc.rel != "Welcome.md" {
		t.Fatalf("an existing document was renamed to %q", a.doc.rel)
	}
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Type("Welcome")
	settle(tt)
	if a.doc.rel != "Welcome 2.md" {
		t.Errorf("file %q, want Welcome 2.md", a.doc.rel)
	}
	if !isUntitled("未命名") || !isUntitled("未命名 12") || isUntitled("未命名 a") || isUntitled("未命名的") || isUntitled("未命名 ") {
		t.Error("isUntitled")
	}
}

// The starter's buttons begin the body with a block, as one step of the
// history, and the starter goes once something is written.
func TestStarterBeginsTheBody(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Type("Plan")
	tt.Frame()
	if err := tt.Click("插入任务"); err != nil {
		t.Fatalf("no task button: %v %q", err, tt.Texts())
	}
	tt.Frame()
	blocks := a.doc.ed.Doc.Blocks
	if len(blocks) != 2 || blocks[1].Kind != "task" || a.doc.ed.Engine.LeafAt(a.doc.ed.Caret).Block.ID != blocks[1].ID {
		t.Fatalf("blocks %v", kindsOf(a))
	}
	if tt.HasText("快速开始") {
		t.Error("starter still shown under a task")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := kindsOf(a); len(got) != 2 || got[1] != "paragraph" || !tt.HasText("快速开始") {
		t.Errorf("undo left %v", got)
	}
	// With only a title, the button makes the body.
	a.doc.ed.Engine.DeleteBlock(a.doc.ed.Doc.Blocks[1].ID)
	tt.Frame()
	tt.Click("插入表格")
	tt.Frame()
	if got := kindsOf(a); len(got) != 2 || got[1] != "table" {
		t.Errorf("title only: %v", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := kindsOf(a); len(got) != 1 {
		t.Errorf("one undo did not take the table back: %v", got)
	}
	// Writing in the body puts the starter away.
	a.doc.ed.Engine.InsertAt(1)
	end := a.doc.ed.Len()
	a.doc.ed.SetSelection(end, end)
	tt.Key(0, ui.KeyEnter)
	tt.Type("text")
	tt.Frame()
	if tt.HasText("快速开始") {
		t.Error("starter shown over written text")
	}
}

func kindsOf(a *App) []string {
	var out []string
	for _, b := range a.doc.ed.Doc.Blocks {
		out = append(out, b.Kind)
	}
	return out
}

// Typing a title with an input method: the file is not renamed while a
// word is being composed, and when it is renamed the editor stays the same
// element, so the focus and the next composition carry on.
func TestTitleFollowKeepsComposition(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Compose("lv", 2)
	tt.Type("旅行")
	tt.Compose("ji", 2)
	saveSettle(tt)
	if a.doc.rel != "未命名.md" {
		t.Fatalf("renamed to %q mid-composition", a.doc.rel)
	}
	if _, composing := a.doc.ed.MarkedRange(); !composing || !tt.Focused("文档") {
		t.Fatal("the composition ended while autosave ran")
	}
	tt.Type("计划")
	saveSettle(tt)
	if a.doc.rel != "旅行计划.md" {
		t.Fatalf("file %q, want 旅行计划.md", a.doc.rel)
	}
	if !tt.Focused("文档") {
		t.Fatal("the editor lost the focus when the file followed the title")
	}
	tt.Compose("a", 1)
	saveSettle(tt)
	tt.Type("啊")
	tt.Frame()
	if got := docTitle(a.doc.ed.Doc); got != "旅行计划啊" {
		t.Fatalf("title %q", got)
	}
}

// Naming a new page by its title updates the already-read sidebar tree
// without re-reading the whole space folder.
func TestTitleRenameUpdatesSidebarTreeInPlace(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Type("Trip")
	saveSettle(tt)
	if a.doc == nil || a.doc.rel != "Trip.md" {
		t.Fatalf("file %q, want Trip.md", a.doc.rel)
	}
	if vault.Find(a.tree, "Trip.md") == nil {
		t.Fatal("sidebar tree missed the renamed document")
	}
	if vault.Find(a.tree, "未命名.md") != nil {
		t.Fatal("sidebar tree still holds the untitled document")
	}
	found := false
	for _, n := range a.docs {
		if n.Path == "Trip.md" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("docs list missed the renamed document")
	}
}

func TestCreateFileWithAutosaveOff(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target string
		create func(*App)
	}{
		{"database", "Project.db.md", func(a *App) { a.newDatabaseNamed("", "Project") }},
		{"named board", "Sketch" + vault.ExtWhiteboard, func(a *App) { a.newWhiteboardNamed("", "Sketch") }},
		{"untitled board", untitledBoard + vault.ExtWhiteboard, func(a *App) { a.newWhiteboard("") }},
		{"named document", "Plan.md", func(a *App) { a.newDocNamed("", "Plan") }},
		{"template", "Welcome to ArcMD.md", func(a *App) { a.newFromTemplate("", templates.Template{Path: "Welcome.md"}) }},
		{"daily", templates.DailyPath(today()), func(a *App) { a.openDaily() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			old := a.doc
			original := old.diskText
			target := filepath.Join(root(a), tc.target)
			a.prefs.NoAutosave = true
			caretAtEnd(a, tt)
			tt.Type(" unsaved text")
			tc.create(a)
			settle(tt)
			// A tab keeps the draft, so creating a file needs no save decision.
			if a.unsaved.open {
				t.Fatal("creation asked to save a draft that its tab keeps")
			}
			if _, err := os.Stat(target); err != nil {
				t.Fatalf("file was not created: %v", err)
			}
			if a.doc == nil || a.doc.rel != tc.target {
				t.Fatalf("expected newly created %s to be open, got %v", tc.target, a.doc)
			}
			if data, err := vault.Read(root(a), old.rel); err != nil || data != original {
				t.Fatalf("original file changed: %q, %v", data, err)
			}
			if !a.activateTab(place{space: a.state.ActiveSpace().ID, rel: old.rel}) {
				t.Fatal("the original document lost its tab")
			}
			settle(tt)
			if a.doc != old || !old.dirty() {
				t.Fatal("the unsaved draft was lost")
			}
		})
	}
}

func TestReopeningDailyWithAutosaveOffKeepsEdits(t *testing.T) {
	a, tt := newTestApp(t)
	a.openDaily()
	settle(tt)
	a.prefs.NoAutosave = true
	d := a.doc
	original := d.diskText
	caretAtEnd(a, tt)
	tt.Type(" unfinished")
	a.openDaily()
	settle(tt)
	if a.doc != d || a.unsaved.open || !d.dirty() {
		t.Fatal("reopening today's note should keep the editor and its changes")
	}
	if data, err := vault.Read(root(a), d.rel); err != nil || data != original {
		t.Fatalf("reopening today's note wrote pending edits: %q, %v", data, err)
	}
}
