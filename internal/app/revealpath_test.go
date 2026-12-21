package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// A folder in the address opens the tree down to its row and picks it, as
// a way back into the sidebar; the command bar stays shut.
func TestPathCrumbRevealsFolder(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "Journal/2026/2026-12/Day.md", "# Day\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Journal/2026/2026-12/Day.md")
	settle(tt)
	// Fold the tree again: the crumb has to open it.
	sp.Expanded = nil
	a.saveState()
	settle(tt)

	info, ok := tt.AccessByRole(ui.RoleButton, "在侧边栏中显示 Journal/2026/2026-12")
	if !ok {
		t.Fatalf("no folder crumb in the address: %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	settle(tt)

	for _, dir := range []string{"Journal", "Journal/2026", "Journal/2026/2026-12"} {
		if !sp.IsExpanded(dir) {
			t.Errorf("%s stays closed after the crumb click: %v", dir, sp.Expanded)
		}
	}
	if !a.picks["Journal/2026/2026-12"] {
		t.Errorf("the folder row is not picked: %v", a.picks)
	}
	if a.palette.open {
		t.Error("a folder crumb opened the command bar")
	}
}

// The file's own crumb picks its row and scrolls the list back to it when
// the list has wandered off.
func TestPathCrumbScrollsToDocument(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := os.MkdirAll(filepath.Join(sp.Root, "Bulk"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		if err := vault.Write(sp.Root, fmt.Sprintf("Bulk/Doc%02d.md", i), "# Doc\n"); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshTree()
	a.open("Bulk/Doc39.md")
	settle(tt)
	sess := a.session(sp.ID)
	sess.tree.ScrollTo(0, 0)
	settle(tt)
	if y := sess.tree.Y(); y > 1 {
		t.Fatalf("the list did not return to the top: %v", y)
	}

	info, ok := tt.AccessByRole(ui.RoleButton, "Bulk/Doc39.md")
	if !ok {
		t.Fatalf("no file crumb in the address: %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	settle(tt)

	if !a.picks["Bulk/Doc39.md"] {
		t.Errorf("the document row is not picked: %v", a.picks)
	}
	if y := sess.tree.Y(); y <= 1 {
		t.Errorf("the list did not scroll to the document row: y=%v", y)
	}
}

// The address's own blank space keeps opening the command bar.
func TestPathBlankOpensPalette(t *testing.T) {
	a, tt := newTestApp(t)
	a.open("Journal/Ideas.md")
	settle(tt)
	info, ok := tt.AccessNamed("文档路径")
	if !ok {
		t.Fatal("no address pill")
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + 2, Y: info.Bounds.Y + info.Bounds.H/2})
	settle(tt)
	if !a.palette.open {
		t.Error("the address's blank space no longer opens the command bar")
	}
}
