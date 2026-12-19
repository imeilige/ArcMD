package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// toolbarPathBounds finds the document pill that anchors the toolbar's
// height. Once a space holds two documents the tab strip takes its place.
func toolbarPathBounds(tt *ui.Tester) (ui.Rect, bool) {
	if el, ok := tt.AccessNamed("文档路径"); ok {
		return el.Bounds, true
	}
	if el, ok := tt.AccessByRole(ui.RoleTabList, "文档标签"); ok {
		return el.Bounds, true
	}
	return ui.Rect{}, false
}

// newTestApp makes an app whose files live in a temporary folder.
func newTestApp(t testing.TB) (*App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Config{ConfigDir: filepath.Join(dir, "config"), DocumentsDir: filepath.Join(dir, "docs")})
	if err != nil {
		t.Fatal(err)
	}
	// The first run's tour would cover the window: tests of it start it
	// again (tour_test.go).
	a.tour = tour{}
	a.tourSeen()
	// Keep generic UI tests independent of the host's wall-clock hour and avoid
	// tiling full-window grain bitmaps in software rasterization on every frame;
	// Sun Cycle and grain tests inspect New() or enable them explicitly.
	if sp := a.state.ActiveSpace(); sp != nil && sp.Theme != nil {
		sp.Theme.TimeGradient = false
		sp.Theme.Noise = 0
	}
	if a.prefs != nil {
		a.prefs.PetHidden = true
	}
	// Tests never reach a model service: listing models fails unless a
	// test lists them itself.
	a.qa.listModels = func(agent.Settings) ([]string, error) { return nil, errors.New("offline") }
	a.pluginsUI.sync = true
	a.pluginsUI.httpClient = &http.Client{Transport: offlineTransport{}}
	t.Cleanup(a.closePlugins)
	tt := ui.NewTester(a.View, 1200, 760)
	tt.SetLocale("zh-Hans")
	tt.SetTitleBar(ui.TitleBar{Height: 46, Left: 78})
	return a, tt
}

func root(a *App) string { return a.state.ActiveSpace().Root }

// scrollSettingsTo brings target into the visible center of the active Settings
// scroll pane so UI tests do not depend on platform-specific font metrics.
func scrollSettingsTo(t testing.TB, tt *ui.Tester, target string) {
	t.Helper()
	tt.Frame()
	tabs, ok := tt.AccessByRole(ui.RoleTabList, "设置")
	if !ok {
		tabs, ok = tt.AccessByRole(ui.RoleTabList, "Settings")
	}
	if !ok {
		t.Fatalf("settings tab list not found")
	}
	r, ok := tt.Find(target)
	if !ok {
		t.Fatalf("settings target %q not found", target)
	}
	viewTop := tabs.Bounds.Y
	viewBot := tabs.Bounds.Y + tabs.Bounds.H
	if r.Y >= viewTop+16 && r.Y+r.H <= viewBot-16 {
		return
	}
	scrollX := tabs.Bounds.X + tabs.Bounds.W + 180
	centerY := viewTop + tabs.Bounds.H/2
	tt.Scroll(ui.Point{X: scrollX, Y: centerY}, 0, (r.Y+r.H/2)-centerY)
	tt.Frame()
}

// Documents open for reading. Editing tests explicitly focus the writing
// surface, preserving the test's chosen caret after the pointer click.
func focusDocument(a *App, tt *ui.Tester) {
	tt.Frame()
	anchor, caret := a.doc.ed.Positions()
	if r, ok := tt.Find("文档"); ok {
		tt.ClickAt(ui.Point{X: r.X + a.doc.ed.Padding() + 8, Y: r.Y + 8})
	}
	a.doc.ed.SetSelection(anchor, caret)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
}

func TestFirstRun(t *testing.T) {
	a, tt := newTestApp(t)
	if a.doc == nil || a.doc.rel != "Welcome.md" || a.doc.source {
		t.Fatalf("welcome not open in the live editor: %+v", a.doc)
	}
	for _, s := range []string{"Personal", "Journal", "Ideas", "Welcome.md"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
}

// Opening a document never writes it; editing does, after a rest.
func TestAutosaveOnlyAfterEdits(t *testing.T) {
	a, tt := newTestApp(t)
	before, _ := vault.Read(root(a), "Welcome.md")
	tt.Advance(2 * autosaveDelay)
	tt.Frame()
	if after, _ := vault.Read(root(a), "Welcome.md"); after != before || a.doc.dirty() {
		t.Fatal("opening the document changed it")
	}
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, "Hello ")
	tt.Frame()
	if !a.doc.dirty() || !tt.HasText("已修改") {
		t.Fatal("edit not shown as unsaved")
	}
	tt.Advance(autosaveDelay + 50*time.Millisecond)
	tt.Frame()
	got, _ := vault.Read(root(a), "Welcome.md")
	if a.doc.dirty() || !strings.Contains(got, "Hello Welcome to ArcMD") {
		t.Errorf("after the delay: dirty %v, file starts %q", a.doc.dirty(), got[:min(40, len(got))])
	}
}

func TestSourceModeToggle(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	if !a.doc.source || !strings.HasPrefix(a.doc.preview, "# Welcome to ArcMD") {
		t.Fatal("source mode not shown")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	if a.doc.source || a.doc.dirty() {
		t.Errorf("back to live: source %v, dirty %v", a.doc.source, a.doc.dirty())
	}
}

func TestFoldersRenameAndMove(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := tt.Click("Journal"); err != nil {
		t.Fatal(err)
	}
	if sp.IsExpanded("Journal") || tt.HasText("Ideas") {
		t.Fatal("click did not close the folder")
	}
	tt.Advance(time.Second) // not a double click
	tt.Click("Journal")
	tt.Advance(time.Second)
	if err := tt.Click("Ideas"); err != nil {
		t.Fatal(err)
	}
	if a.doc.rel != "Journal/Ideas.md" {
		t.Fatalf("open = %q", a.doc.rel)
	}
	a.startRename("Journal")
	a.newName = "Notes"
	a.commitRename()
	if a.doc.rel != "Notes/Ideas.md" || !sp.IsExpanded("Notes") {
		t.Errorf("after rename: doc %q, expanded %v", a.doc.rel, sp.Expanded)
	}
	a.moveInto("Welcome.md", "Notes")
	if !a.state.IsFavorite(sp.ID, "Notes/Welcome.md") {
		t.Errorf("pin did not follow the move: %v", a.state.Favorites)
	}
	if _, err := os.Stat(filepath.Join(root(a), "Notes", "Welcome.md")); err != nil {
		t.Error(err)
	}
	tt.Frame()
	if !tt.HasText("Notes") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestHistory(t *testing.T) {
	a, tt := newTestApp(t)
	a.open("Journal/Ideas.md")
	tt.Key(ui.Cmd, ui.KeyBracketLeft)
	if a.doc.rel != "Welcome.md" {
		t.Fatalf("back = %q", a.doc.rel)
	}
	tt.Key(ui.Cmd, ui.KeyBracketRight)
	if a.doc.rel != "Journal/Ideas.md" {
		t.Fatalf("forward = %q", a.doc.rel)
	}
}

func TestSidebarFolds(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.sidebarHidden || tt.HasText("Journal") {
		t.Fatalf("sidebar still shows: %v", a.sidebarHidden)
	}
	// Pointing at the window's left edge peeks at it.
	tt.MoveTo(ui.Point{X: 3, Y: 400})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !a.peek || !tt.HasText("Journal") {
		t.Errorf("no peek: %v", a.peek)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 400})
	tt.Advance(peekDelay + time.Millisecond)
	if a.peek {
		t.Error("peek stayed as the pointer left")
	}
}

func TestSpacesSwitchAndRemember(t *testing.T) {
	a, tt := newTestApp(t)
	a.state.Favorites = nil // a favorite would stay open across the switch
	first := a.state.ActiveSpace()
	a.newSpaceForm()
	a.spaceForm.name = "Work"
	a.submitSpace()
	work := a.state.ActiveSpace()
	if work.Name != "Work" || work.ID == first.ID {
		t.Fatalf("active = %+v", work)
	}
	tt.Frame()
	// An empty folder starts with the page showing how to write.
	if a.doc == nil || a.doc.rel != starterName || !tt.HasText("从这里开始") {
		t.Errorf("starter page missing: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyN)
	if a.doc == nil || a.doc.space != work {
		t.Fatal("new document not in Work")
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.state.ActiveSpace() != first || a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatalf("Cmd+1 did not go back to Personal's last document: %+v", a.doc)
	}
	tt.Key(ui.Cmd, ui.KeyBracketLeft)
	if a.state.ActiveSpace() != work {
		t.Error("back did not cross into the other space")
	}
}

func TestCommandBar(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyK)
	if !a.palette.open || !tt.HasText("新建文档") {
		t.Fatalf("command bar not shown: %q", tt.Texts())
	}
	a.palette.query = "ideas"
	a.modelChanged()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if a.palette.open || a.doc.rel != "Journal/Ideas.md" {
		t.Errorf("running the result: open %v, doc %q", a.palette.open, a.doc.rel)
	}
}

func TestResolveLink(t *testing.T) {
	a, _ := newTestApp(t)
	d := openDocument(a.state.ActiveSpace(), "journal/today.md", "", false)
	for url, want := range map[string]string{
		"ideas.md":                            "journal/ideas.md",
		"../Welcome.arcmd#top":                "Welcome.arcmd",
		"/a/b.md":                             "a/b.md",
		"my%20notes.md":                       "journal/my notes.md",
		"sub%20dir/%E4%B8%AD%E6%96%87.md#sec": "journal/sub dir/中文.md",
		`sub\notes.md#part`:                   "journal/sub/notes.md",
	} {
		if got, _, ok := d.resolveLink(url); !ok || got != want {
			t.Errorf("resolveLink(%q) = %q, %v; want %q", url, got, ok, want)
		}
	}
	if _, fragment, ok := d.resolveLink("../Welcome.arcmd#top"); !ok || fragment != "top" {
		t.Errorf("resolveLink fragment = %q, %v; want top", fragment, ok)
	}
	for _, url := range []string{"https://x.dev/a.md", "#h", "image.png", "../../out.md", `\root.md`, `/\share/a.md`, "%5Croot.md", `C:\temp\a.md`, `\\server\share\a.md`} {
		if got, _, ok := d.resolveLink(url); ok {
			t.Errorf("resolveLink(%q) = %q, want none", url, got)
		}
	}
	for _, ref := range []string{"", `C:\a.png`, `c:a.png`, `\\server\share\a.png`, "//server/share/a.png", "/etc/passwd", `\Windows\win.ini`, "a\x00b.png", "a\nb.png"} {
		if got, ok := normalizeRelativeRef(ref); ok {
			t.Errorf("normalizeRelativeRef(%q) = %q, want false", ref, got)
		}
	}
	for raw, want := range map[string]string{`docs\imgs\banner.png`: "docs/imgs/banner.png", `./docs\a.png`: "./docs/a.png"} {
		if got, ok := normalizeRelativeRef(raw); !ok || got != want {
			t.Errorf("normalizeRelativeRef(%q) = (%q, %v), want (%q, true)", raw, got, ok, want)
		}
	}
}

func TestBadSpaceColorFallsBack(t *testing.T) {
	a, tt := newTestApp(t)
	a.state.ActiveSpace().Color = "not a color"
	tt.Frame() // must not panic
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func clickWith(tt *ui.Tester, mods ui.Modifiers, label string) error {
	r, ok := tt.Find(label)
	if !ok {
		return fmt.Errorf("no element labeled %q", label)
	}
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.Press(at, mods)
	tt.Release(at)
	return nil
}
