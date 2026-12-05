package app

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func TestUnusedAttachmentScannerAndCleanupModal(t *testing.T) {
	a, tt := newTestApp(t)
	var trashed []string
	a.trashFile = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	tt.Frame()

	pngBytes := makeActionTestPNG(t, 16, 16, color.RGBA{R: 50, G: 90, B: 180, A: 255})
	writePic := func(rel string) {
		full := filepath.Join(root(a), filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Referenced images across:
	// - markdown body & inline image
	// - frontmatter cover
	// - database schema cover
	// - space template
	// - undo stack of an open document
	writePic("assets/used-body.png")
	writePic("assets/used-inline.png")
	writePic("assets/used-fm-cover.png")
	writePic("assets/used-db-cover.png")
	writePic("assets/used-template.png")
	writePic("assets/used-undo.png")
	writePic("Notes.assets/doc-used.png")

	// Unused orphan images in shared assets/ and per-doc .assets/.
	writePic("assets/orphan-a.png")
	writePic("Notes.assets/orphan-b.png")
	// Non-asset user file in root must never be flagged.
	writePic("standalone-user-pic.png")

	vault.Write(root(a), "Notes.md", "---\ncover: assets/used-fm-cover.png\n---\n\n![Body](assets/used-body.png)\n\nInline ![In](assets/used-inline.png) and ![DocAsset](Notes.assets/doc-used.png)\n")
	vault.Write(root(a), "UndoDoc.md", "![Temp](assets/used-undo.png)\n")

	db := database.NewDefault("Tasks", database.SourceConfig{Type: database.SourceFolder, Dir: "."})
	db.Cover = "assets/used-db-cover.png"
	dbRaw, _ := database.EncodeDatabaseMarkdown(db, &database.QueryResult{})
	vault.Write(root(a), "Tasks.db.md", dbRaw)

	tplFull := filepath.Join(root(a), ".arcmd", "templates", "Daily.md")
	_ = os.MkdirAll(filepath.Dir(tplFull), 0o755)
	_ = os.WriteFile(tplFull, []byte("![Tpl](assets/used-template.png)\n"), 0o644)

	a.refreshTree()
	// Open UndoDoc.md and delete its image block so assets/used-undo.png only lives in Undo history.
	a.open("UndoDoc.md")
	tt.Frame()
	if len(a.doc.ed.Doc.Blocks) > 0 && a.doc.ed.Doc.Blocks[0].Kind == "image" {
		a.doc.ed.Engine.DeleteBlocks([]string{a.doc.ed.Doc.Blocks[0].ID})
		tt.Frame()
	}

	sp := a.state.ActiveSpace()
	unused := a.scanUnusedAttachments(sp)
	var rels []string
	for _, it := range unused {
		rels = append(rels, it.rel)
	}
	want := []string{"Notes.assets/orphan-b.png", "assets/orphan-a.png"}
	if !slices.Equal(rels, want) {
		t.Fatalf("scanUnusedAttachments = %v, want %v", rels, want)
	}

	// Open cleanup modal, uncheck orphan-b.png, confirm cleanup of orphan-a.png only.
	a.openAttachmentCleanup(sp)
	tt.Frame()
	if !a.cleanupModal.open || !tt.HasText("清理未引用附件") || !tt.HasText("assets/orphan-a.png") {
		t.Fatalf("cleanup modal did not render expected items: open=%v texts=%v", a.cleanupModal.open, tt.Texts())
	}
	if err := tt.Click("Notes.assets/orphan-b.png"); err != nil {
		t.Fatalf("uncheck orphan-b.png: %v", err)
	}
	tt.Frame()
	if err := tt.Click("移至废纸篓 (1)"); err != nil {
		t.Fatalf("confirm cleanup: %v", err)
	}
	tt.Frame()

	if a.cleanupModal.open {
		t.Fatal("expected cleanup modal closed after confirm")
	}
	if _, err := os.Stat(filepath.Join(root(a), "assets", "orphan-a.png")); !os.IsNotExist(err) {
		t.Fatal("orphan-a.png should have been moved to trash")
	}
	if _, err := os.Stat(filepath.Join(root(a), "Notes.assets", "orphan-b.png")); err != nil {
		t.Fatal("unchecked orphan-b.png must stay on disk")
	}
	if len(trashed) != 1 {
		t.Fatalf("expected 1 file trashed, got %v", trashed)
	}
	items, _ := a.bin.List(time.Now())
	if len(items) != 1 || items[0].Path != "assets/orphan-a.png" {
		t.Fatalf("expected orphan-a.png in trashbin, got %+v", items)
	}

	// Restoring from trashbin brings orphan-a.png back.
	a.restoreDeleted(items[0])
	if _, err := os.Stat(filepath.Join(root(a), "assets", "orphan-a.png")); err != nil {
		t.Fatalf("restored orphan-a.png missing: %v", err)
	}
}
