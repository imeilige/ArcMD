package app

import (
	"os"
	"path/filepath"
	"testing"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// zipFile writes a small archive named name in a new folder and returns its path.
func zipFile(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// diskAttachmentLink is the first attachment link of a document on disk.
func diskAttachmentLink(t *testing.T, sp *space.Space, rel string) string {
	t.Helper()
	text, err := vault.Read(sp.Root, rel)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Decode(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range doc.Blocks {
		for _, r := range b.Runs {
			if r.Style.Link != "" {
				return r.Style.Link
			}
		}
	}
	return ""
}

// Clicking an attachment link opens the copied file in the default app.
func TestAttachmentLinkOpensWithDefaultApp(t *testing.T) {
	a, tt := dropApp(t)
	archive := zipFile(t, "archive.zip")
	a.insertImages([]string{archive}, -1)
	tt.Frame()
	link := attachmentLinkURL(a)
	if link == "" {
		t.Fatal("no attachment link inserted")
	}
	var opened string
	a.openPath = func(full string) { opened = full }
	a.followLink(link)
	want := filepath.Join(root(a), "assets", "archive.zip")
	if opened != want {
		t.Fatalf("opened %q, want %q", opened, want)
	}
}

// Moving a document keeps its attachment links pointing at the copied file.
func TestMovedDocumentKeepsAttachmentLinks(t *testing.T) {
	for _, mode := range []string{"folder", "space"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := dropApp(t)
			a.insertImages([]string{zipFile(t, "archive.zip")}, -1)
			if !a.flush() {
				t.Fatal("save failed")
			}
			if link := attachmentLinkURL(a); !a.isAttachmentLink(a.doc.space, a.doc.rel, link) {
				t.Fatalf("attachment link does not resolve before move: %q", link)
			}
			if mode == "folder" {
				a.moveInto("Drop.arcmd", "Journal")
			} else {
				dst := a.state.Add("Review", t.TempDir())
				if a.moveAcross(a.doc.space.ID, a.doc.rel, dst.ID, "") == "" {
					t.Fatal("move failed")
				}
			}
			t.Logf("moved document: %s", a.doc.rel)
			if link := attachmentLinkURL(a); link == "" || !a.isAttachmentLink(a.doc.space, a.doc.rel, link) {
				t.Fatalf("attachment link does not resolve after move: %q", link)
			}
		})
	}
}

// Copying a document carries its attachment link to a resolving copy.
func TestCopiedDocumentKeepsAttachmentLinks(t *testing.T) {
	a, _ := dropApp(t)
	sp := a.state.ActiveSpace()
	a.insertImages([]string{zipFile(t, "archive.zip")}, -1)
	if !a.flush() {
		t.Fatal("save failed")
	}
	dst := a.state.Add("Copies", t.TempDir())
	to, err := a.copyWithResources(sp, a.doc.rel, dst, "")
	if err != nil {
		t.Fatal(err)
	}
	link := diskAttachmentLink(t, dst, to)
	if link == "" {
		t.Fatal("copied document has no attachment link")
	}
	if !a.isAttachmentLink(dst, to, link) {
		t.Fatalf("copied attachment link does not resolve: %q", link)
	}
}

// An attachment link can be revealed in the file manager, but a document link
// cannot.
func TestAttachmentLinkRevealsInFolder(t *testing.T) {
	a, _ := dropApp(t)
	a.insertImages([]string{zipFile(t, "archive.zip")}, -1)
	link := attachmentLinkURL(a)
	if !a.canRevealAttachment(a.doc, link) {
		t.Fatalf("attachment link cannot be revealed: %q", link)
	}
	var revealed string
	a.revealFile = func(p string) { revealed = p }
	a.revealImage(a.doc, link)
	want := filepath.Join(root(a), "assets", "archive.zip")
	if revealed != want {
		t.Fatalf("revealed %q, want %q", revealed, want)
	}
	if a.canRevealAttachment(a.doc, "Drop.arcmd") {
		t.Fatal("a document link must not be revealable")
	}
}

// Deleting an attachment link leaves the copied file in assets, matching how
// deleting a picture keeps its file.
func TestDeletingAttachmentLinkKeepsFile(t *testing.T) {
	a, tt := dropApp(t)
	a.insertImages([]string{zipFile(t, "archive.zip")}, -1)
	if !a.flush() {
		t.Fatal("save failed")
	}
	ed := a.doc.ed
	for _, leaf := range ed.Doc.Leaves() {
		if leaf.Block.Text() == "archive.zip" {
			ed.SetSelection(leaf.Start, leaf.End)
			break
		}
	}
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root(a), "assets", "archive.zip")); err != nil {
		t.Fatalf("attachment file should stay like deleted images: %v", err)
	}
}
