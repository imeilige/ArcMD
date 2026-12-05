package app

import (
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/history"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSpaceFolderExternalHistoryZeroPollution(t *testing.T) {
	a, tt := newTestApp(t)
	extDir := filepath.Join(t.TempDir(), "TeamDocs")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "Notes.md"), []byte("# Team Notes\n\nInitial line.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "README.txt"), []byte("keep untouched"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !a.openFolderPathAsSpace(extDir) {
		t.Fatal("openFolderPathAsSpace failed")
	}
	tt.Frame()
	if !a.spaceForm.open || !a.spaceForm.externalHistory || a.spaceForm.folderInfo.docCount != 1 {
		t.Fatalf("unexpected draft state: %+v", a.spaceForm)
	}
	a.submitSpace()
	tt.Frame()

	sp := a.state.ActiveSpace()
	if sp == nil || !pathsReferToSameDir(sp.Root, extDir) || !sp.ExternalHistory {
		t.Fatalf("created space = %+v", sp)
	}
	a.open("Notes.md")
	if a.doc == nil {
		t.Fatal("failed to open Notes.md")
	}
	tt.Frame()

	// Edit and autosave.
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, "Updated ")
	tt.Frame()
	tt.Advance(autosaveDelay + 50*time.Millisecond)
	tt.Frame()
	a.flush()

	// Save a milestone via versions modal state.
	a.openVersions()
	a.versions.createLabel = "v1"
	a.createMilestone()
	a.versions.open = false
	tt.Frame()

	// Original shared folder must contain zero .arcmd artifacts.
	if _, err := os.Stat(filepath.Join(extDir, ".arcmd")); !os.IsNotExist(err) {
		t.Fatalf("external folder polluted with .arcmd: err=%v", err)
	}

	// History lives under ConfigDir/history/<sp.ID>.
	histRoot := a.historyRoot(sp)
	if !strings.HasPrefix(histRoot, filepath.Join(a.cfg.ConfigDir, "history", sp.ID)) {
		t.Fatalf("unexpected historyRoot %q", histRoot)
	}
	vs, err := history.List(histRoot, "Notes.md")
	if err != nil || len(vs) < 2 {
		t.Fatalf("expected >=2 history versions in external store, got %d, err=%v", len(vs), err)
	}

	// Rename inside the space preserves history in external store and leaves extDir clean.
	a.moved(sp, "Notes.md", "Renamed.md")
	if err := os.Rename(filepath.Join(extDir, "Notes.md"), filepath.Join(extDir, "Renamed.md")); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	vsRenamed, err := history.List(histRoot, "Renamed.md")
	if err != nil || len(vsRenamed) < 2 {
		t.Fatalf("history did not follow rename in external store: %d, err=%v", len(vsRenamed), err)
	}
	if _, err := os.Stat(filepath.Join(extDir, ".arcmd")); !os.IsNotExist(err) {
		t.Fatalf("rename created .arcmd in external folder: err=%v", err)
	}
}

func TestSpaceFolderNeverWritesStarterIntoExistingDir(t *testing.T) {
	a, tt := newTestApp(t)

	// 1. Existing empty directory outside managed spaces root stays empty.
	emptyExt := filepath.Join(t.TempDir(), "EmptyShared")
	if err := os.MkdirAll(emptyExt, 0o755); err != nil {
		t.Fatal(err)
	}
	a.newSpaceForm()
	a.setDraftFolder(emptyExt)
	a.submitSpace()
	tt.Frame()
	if entries, err := os.ReadDir(emptyExt); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty existing folder to stay empty, got %d entries (err=%v)", len(entries), err)
	}

	// 2. Existing non-empty directory without Markdown files stays untouched.
	codeDir := filepath.Join(t.TempDir(), "CodeRepo")
	if err := os.MkdirAll(codeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.newSpaceForm()
	a.setDraftFolder(codeDir)
	a.submitSpace()
	tt.Frame()
	if docs, err := vault.List(codeDir); err != nil || len(docs) != 0 {
		t.Fatalf("unexpected starter doc written to non-empty existing folder: %+v, err=%v", docs, err)
	}

	// 3. New default managed space still creates a starter document and keeps in-folder history.
	a.newSpaceForm()
	a.spaceForm.name = "ManagedFresh"
	a.submitSpace()
	tt.Frame()
	managed := a.state.ActiveSpace()
	if managed.ExternalHistory {
		t.Fatal("default managed space should not enable ExternalHistory by default")
	}
	if docs, err := vault.List(managed.Root); err != nil || len(docs) != 1 {
		t.Fatalf("default managed space should start with starter doc, got %+v, err=%v", docs, err)
	}
}

func TestSpaceFolderPreventsDuplicateMountAndSymlink(t *testing.T) {
	a, tt := newTestApp(t)
	extDir := filepath.Join(t.TempDir(), "SharedNotes")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "Readme.md"), []byte("# Shared\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openFolderPathAsSpace(extDir)
	a.submitSpace()
	tt.Frame()
	sp := a.state.ActiveSpace()
	spaceCount := len(a.state.Spaces)

	// Switch back to first space.
	a.switchSpace(a.state.Spaces[0].ID)
	tt.Frame()

	// Picking the already-mounted folder in the draft shows warning + switch button.
	a.newSpaceForm()
	a.setDraftFolder(extDir)
	tt.Frame()
	if a.spaceForm.folderInfo.existingSpace != sp {
		t.Fatalf("expected existingSpace=%v, got %+v", sp, a.spaceForm.folderInfo.existingSpace)
	}
	if !tt.HasText("已是空间「SharedNotes」") || !tt.HasText("切换到此空间") {
		t.Fatalf("missing duplicate-mount hint/button in draft: %q", tt.Texts())
	}
	if err := tt.Click("切换到此空间"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.state.Spaces) != spaceCount || a.state.ActiveSpace() != sp || a.spaceForm.open {
		t.Fatalf("expected switch to existing space without duplicate; spaces=%d active=%v open=%v", len(a.state.Spaces), a.state.ActiveSpace(), a.spaceForm.open)
	}

	// Symlink alias to the same directory also resolves to the existing space.
	if runtime.GOOS != "windows" {
		aliasDir := filepath.Join(t.TempDir(), "SharedAlias")
		if err := os.Symlink(extDir, aliasDir); err == nil {
			a.switchSpace(a.state.Spaces[0].ID)
			tt.Frame()
			if !a.openFolderPathAsSpace(aliasDir) || a.state.ActiveSpace() != sp || len(a.state.Spaces) != spaceCount {
				t.Fatalf("symlink alias created duplicate or failed to switch: spaces=%d active=%v", len(a.state.Spaces), a.state.ActiveSpace())
			}
		}
	}

	// openSystemFile & documentArguments accept directories.
	dirTwo := filepath.Join(t.TempDir(), "CliDir")
	if err := os.MkdirAll(dirTwo, 0o755); err != nil {
		t.Fatal(err)
	}
	args := documentArguments([]string{filepath.Base(dirTwo), "--ignored"}, filepath.Dir(dirTwo))
	if len(args) != 1 || args[0] != dirTwo {
		t.Fatalf("documentArguments missed directory: %v", args)
	}
	if !a.openSystemFile(dirTwo) || !a.spaceForm.open || !pathsReferToSameDir(a.spaceForm.root, dirTwo) {
		t.Fatalf("openSystemFile(dir) did not open draft: open=%v root=%q", a.spaceForm.open, a.spaceForm.root)
	}
}

func TestSpaceFolderRelocate(t *testing.T) {
	a, tt := newTestApp(t)
	dirA := filepath.Join(t.TempDir(), "FolderA")
	dirB := filepath.Join(t.TempDir(), "FolderB")
	if err := os.MkdirAll(dirA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "Alpha.md"), []byte("# Alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "Beta.md"), []byte("# Beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.openFolderPathAsSpace(dirA)
	a.submitSpace()
	tt.Frame()
	sp := a.state.ActiveSpace()

	// Reject relocating onto another existing space's folder.
	if a.applySpaceFolderRelocation(sp.ID, a.state.Spaces[0].Root) {
		t.Fatal("relocation should reject another space's root")
	}

	// Guard unsaved conflict (autosave) and unsaved edits (manual save) before relocating.
	a.open("Alpha.md")
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, "Dirty ")
	a.doc.conflict = true
	if a.applySpaceFolderRelocation(sp.ID, dirB) {
		t.Fatal("relocation should wait when document has unresolved conflict")
	}
	a.doc.conflict = false
	a.prefs.NoAutosave = true
	if a.applySpaceFolderRelocation(sp.ID, dirB) {
		t.Fatal("relocation should wait when manual-save document has unsaved edits")
	}
	if !a.unsaved.open {
		t.Fatal("expected unsaved confirmation prompt")
	}
	a.unsaved = unsavedPrompt{}
	a.prefs.NoAutosave = false
	a.doc.ed.Undo()

	// Successful relocation switches Root, tree, and enables ExternalHistory for external folder.
	if !a.applySpaceFolderRelocation(sp.ID, dirB) {
		t.Fatal("expected relocation to dirB to succeed")
	}
	tt.Frame()
	if !pathsReferToSameDir(sp.Root, dirB) || !sp.ExternalHistory {
		t.Fatalf("unexpected relocated space: %+v", sp)
	}
	if vault.Find(a.tree, "Beta.md") == nil || vault.Find(a.tree, "Alpha.md") != nil {
		t.Fatalf("tree did not reload dirB: %+v", a.tree)
	}
}

func TestSpaceFolderOfflineRecoveryAndFocusSync(t *testing.T) {
	a, tt := newTestApp(t)
	watchCalls := 0
	var lastAlive *atomic.Bool
	a.watchFiles = func(root string, changed func([]mygo.FileEvent)) func() {
		watchCalls++
		alive := &atomic.Bool{}
		alive.Store(true)
		lastAlive = alive
		a.pendingWatchAlive = alive
		return func() {}
	}

	extDir := filepath.Join(t.TempDir(), "ShareMount")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(extDir, "Doc.md")
	if err := os.WriteFile(notePath, []byte("# V1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openFolderPathAsSpace(extDir)
	a.submitSpace()
	tt.Frame()
	sp := a.state.ActiveSpace()
	a.open("Doc.md")
	tt.Frame()

	// Simulate external update + new file on share, then focus window.
	if err := os.WriteFile(notePath, []byte("# V2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "RemoteAdded.md"), []byte("# Remote\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulate watch dying on network drop; onWindowFocus should re-enroll it.
	if lastAlive != nil {
		lastAlive.Store(false)
	}
	beforeCalls := watchCalls
	a.lastFocusSync = time.Time{}
	a.onWindowFocus()
	tt.Frame()
	if watchCalls <= beforeCalls {
		t.Fatalf("expected dead watch to re-enroll on focus: before=%d after=%d", beforeCalls, watchCalls)
	}
	if !strings.Contains(a.doc.text(), "V2") || vault.Find(a.tree, "RemoteAdded.md") == nil {
		t.Fatalf("focus sync did not refresh tree/doc: text=%q tree=%+v", a.doc.text(), a.tree)
	}

	// Simulate share going offline while clean.
	a.closeActiveDocForTest()
	backupDir := extDir + ".offline"
	if err := os.Rename(extDir, backupDir); err != nil {
		t.Fatal(err)
	}
	a.refreshSpaceFolder(sp, true)
	tt.Frame()
	if a.treeErr == nil {
		t.Fatal("expected treeErr when folder is missing")
	}
	if !tt.HasText("无法访问空间文件夹") || !tt.HasText("重新定位文件夹…") || !tt.HasText("重试") {
		t.Fatalf("missing offline recovery UI: %q", tt.Texts())
	}

	// Restore share and click retry.
	if err := os.Rename(backupDir, extDir); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.treeErr != nil || vault.Find(a.tree, "Doc.md") == nil {
		t.Fatalf("retry did not recover tree: err=%v tree=%+v", a.treeErr, a.tree)
	}
}

func (a *App) closeActiveDocForTest() {
	if a.doc != nil {
		a.replaceReferences(a.doc, nil)
	}
}

func TestSpaceFolderUIEntryPoints(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1280, 780)

	// 1. Default new space draft shows "打开已有文件夹…".
	a.newSpaceForm()
	a.spaceForm.cardOpen = false
	tt.Frame()
	if !tt.HasText("打开已有文件夹…") {
		t.Fatalf("draft missing 打开已有文件夹…: %q", tt.Texts())
	}

	// Selecting external dir reveals external history toggle and toggles state.
	extDir := filepath.Join(t.TempDir(), "WorkShare")
	_ = os.MkdirAll(extDir, 0o755)
	_ = os.WriteFile(filepath.Join(extDir, "Plan.md"), []byte("# Plan\n"), 0o644)
	a.setDraftFolder(extDir)
	tt.Frame()
	if !tt.HasText("就地打开 · 含 1 篇文档") || !tt.HasText("历史记录外置（不写入 .arcmd）") {
		t.Fatalf("draft missing linked folder details: %q", tt.Texts())
	}
	if err := tt.Click("历史记录外置（不写入 .arcmd）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.spaceForm.externalHistory {
		t.Fatal("clicking checkbox should toggle externalHistory off")
	}
	if err := tt.Click("历史记录外置（不写入 .arcmd）"); err != nil {
		t.Fatal(err)
	}
	a.submitSpace()
	tt.Frame()

	// 2. Settings -> Spaces shows "打开文件夹…", "关联文件夹", "历史外置", and "更换…".
	a.openSettings(tabSpaces)
	settle(tt)
	for _, want := range []string{"打开文件夹…", "关联文件夹", "历史外置", "更换…"} {
		if !tt.HasText(want) {
			t.Fatalf("settings spaces tab missing %q in %q", want, tt.Texts())
		}
	}
	a.settingsOpen = false
	tt.Frame()

	// 3. Command palette exposes refresh, relocate, and external history toggle.
	a.openPalette()
	a.palette.query = "空间文件夹"
	tt.Frame()
	if !tt.HasText("刷新当前空间文件夹") || !tt.HasText("更换当前空间文件夹…") {
		t.Fatalf("palette missing space folder commands: %q", tt.Texts())
	}
	a.palette.open = false
	tt.Frame()

	// 4. Space context menu exposes "刷新文件夹", "更换文件夹…", and "版本历史位置".
	if err := tt.RightClick("空间标题"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"刷新文件夹", "更换文件夹…", "版本历史位置"} {
		if !tt.HasText(want) {
			t.Fatalf("space menu missing %q in %q", want, tt.Texts())
		}
	}
}

func TestSpaceFolderSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render space folder states")
	extDir := filepath.Join(t.TempDir(), "TeamDocs")
	_ = os.MkdirAll(extDir, 0o755)
	_ = os.WriteFile(filepath.Join(extDir, "Roadmap.md"), []byte("# Roadmap\n"), 0o644)
	_ = os.WriteFile(filepath.Join(extDir, "Specs.md"), []byte("# Specs\n"), 0o644)

	t.Run("draft-linked-folder", func(t *testing.T) {
		a, tt := newTestApp(t)
		tt.SetSize(1240, 740)
		a.newSpaceForm()
		a.setDraftFolder(extDir)
		settle(tt)
		saveSnapshotPNG(t, filepath.Join(dir, "spacefolder-draft-linked.png"), tt)
	})

	t.Run("settings-spaces-linked", func(t *testing.T) {
		a, tt := newTestApp(t)
		tt.SetSize(1240, 760)
		a.openFolderPathAsSpace(extDir)
		a.submitSpace()
		missingDir := filepath.Join(t.TempDir(), "DisconnectedNAS")
		sMissing := a.state.Add("NAS", missingDir)
		sMissing.ExternalHistory = true
		a.openSettings(tabSpaces)
		settle(tt)
		saveSnapshotPNG(t, filepath.Join(dir, "spacefolder-settings-spaces.png"), tt)
	})

	t.Run("space-offline", func(t *testing.T) {
		a, tt := newTestApp(t)
		tt.SetSize(1240, 740)
		a.openFolderPathAsSpace(extDir)
		a.submitSpace()
		sp := a.state.ActiveSpace()
		a.closeActiveDocForTest()
		_ = os.Rename(extDir, extDir+".gone")
		a.refreshSpaceFolder(sp, false)
		settle(tt)
		saveSnapshotPNG(t, filepath.Join(dir, "spacefolder-offline.png"), tt)
	})
}

func saveSnapshotPNG(t *testing.T, path string, tt *ui.Tester) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
