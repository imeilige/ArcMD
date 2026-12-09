package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestTabStateDeduplicatesAndTracksActiveMRU(t *testing.T) {
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	session := &spaceSession{}

	session.ensureTab(first, nil)
	session.activateTab(first)
	session.ensureTab(second, nil)
	session.activateTab(second)
	session.ensureTab(first, nil)
	session.activateTab(first)

	if len(session.tabs) != 2 {
		t.Fatalf("tab count = %d, want 2", len(session.tabs))
	}
	if session.activeTab == nil || *session.activeTab != first {
		t.Fatalf("active tab = %v, want %v", session.activeTab, first)
	}
	if len(session.tabMRU) != 2 || session.tabMRU[0] != first || session.tabMRU[1] != second {
		t.Fatalf("MRU = %v, want [%v %v]", session.tabMRU, first, second)
	}
}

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

func TestQuitRestoresFixedAndOpenTabs(t *testing.T) {
	for _, active := range []string{"__HOME__.md", "2026-12-02.md"} {
		t.Run(active, func(t *testing.T) {
			app, _ := newTestApp(t)
			app.closeActiveTab()
			id := app.state.ActiveSpace().ID
			home, daily := place{id, "__HOME__.md"}, place{id, "2026-12-02.md"}
			for _, tab := range []place{home, daily} {
				if err := writeNative(root(app), tab.rel, "# Test"); err != nil {
					t.Fatal(err)
				}
				app.open(tab.rel)
			}
			app.session(id).setTabFixed(home, true)
			app.open(active)
			restarted := restartTabTestApp(t, app)
			session := restarted.session(id)
			if !equalPlaces(tabPlaces(session.tabs), []place{home, daily}) || !session.tabs[0].fixed || session.tabs[1].fixed {
				t.Fatalf("restored tabs: %+v", session.tabs)
			}
			if restarted.doc == nil || restarted.doc.rel != active || session.activeTab == nil || session.activeTab.rel != active {
				t.Fatalf("wrong active document: %v", session.activeTab)
			}
			for _, tab := range session.tabs {
				if tab.place.rel != active && tab.doc != nil {
					t.Fatal("background editor loaded eagerly")
				}
			}
		})
	}
}

func TestQuitRestoresEmptyTabStrip(t *testing.T) {
	app, _ := newTestApp(t)
	app.closeActiveTab()
	restarted := restartTabTestApp(t, app)
	if restarted.doc != nil || len(restarted.session(restarted.state.ActiveSpace().ID).tabs) != 0 {
		t.Fatal("closed last tab reopened")
	}
}

func TestQuitRestoresForeignFavoriteInItsViewingSpace(t *testing.T) {
	app, _ := newTestApp(t)
	owner := app.state.ActiveSpace()
	home := place{owner.ID, app.doc.rel}
	app.session(owner.ID).setTabFixed(home, true)
	viewer := app.state.Add("Journal", t.TempDir())
	app.switchSpace(viewer.ID)
	if err := writeNative(viewer.Root, "Daily.md", "# Daily"); err != nil {
		t.Fatal(err)
	}
	app.open("Daily.md")
	app.openFavorite(space.Favorite{Space: home.space, Path: home.rel})
	restarted := restartTabTestApp(t, app)
	if restarted.state.ActiveSpace().ID != viewer.ID || restarted.doc == nil || restarted.doc.space.ID != owner.ID || !equalPlaces(tabPlaces(restarted.session(viewer.ID).tabs), []place{{viewer.ID, "Daily.md"}, home}) {
		t.Fatal("cross-space favorite displaced its viewing space or its other tab")
	}
	restarted.switchSpace(owner.ID)
	session := restarted.session(owner.ID)
	if len(session.tabs) != 1 || session.tabs[0].place != home || !session.tabs[0].fixed {
		t.Fatal("inactive space lost its fixed tab")
	}
}

func TestQuitRestoreSkipsDeletedActiveTab(t *testing.T) {
	app, _ := newTestApp(t)
	id := app.state.ActiveSpace().ID
	home := place{id, app.doc.rel}
	app.session(id).setTabFixed(home, true)
	if err := writeNative(root(app), "Gone.md", "# Gone"); err != nil {
		t.Fatal(err)
	}
	app.open("Gone.md")
	app.quitting = true
	if !app.closeMain(nil, "darwin") {
		t.Fatal("quit was canceled")
	}
	if err := os.Remove(filepath.Join(root(app), "Gone.md")); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(app.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.closePlugins)
	session := restarted.session(id)
	if len(session.tabs) != 1 || !session.tabs[0].fixed || restarted.doc == nil || restarted.doc.rel != home.rel {
		t.Fatal("missing document did not fall back to the surviving tab")
	}
}

func TestNewTabAppendsAfterFixedTabs(t *testing.T) {
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	third := place{space: "space-a", rel: "Third.md"}
	session := &spaceSession{}
	session.ensureTab(first, nil)
	session.setTabFixed(first, true)
	session.ensureTab(second, nil)
	session.setTabFixed(second, true)
	session.ensureTab(third, nil)

	if got, want := tabPlaces(session.tabs), []place{first, second, third}; !equalPlaces(got, want) {
		t.Fatalf("tabs = %v, want fixed tabs first and newly opened tab last: %v", got, want)
	}
}

func TestTabStatePinsBeforeUnpinnedAndKeepsOrder(t *testing.T) {
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	third := place{space: "space-a", rel: "Third.md"}
	session := &spaceSession{}
	for _, p := range []place{first, second, third} {
		session.ensureTab(p, nil)
	}

	if !session.setTabFixed(second, true) || !session.setTabFixed(third, true) {
		t.Fatal("failed to pin tabs")
	}
	if got := tabPlaces(session.tabs); !equalPlaces(got, []place{second, third, first}) {
		t.Fatalf("fixed order = %v, want [%v %v %v]", got, second, third, first)
	}
	if !session.setTabFixed(second, false) {
		t.Fatal("failed to unpin tab")
	}
	if got := tabPlaces(session.tabs); !equalPlaces(got, []place{third, first, second}) {
		t.Fatalf("unfixed order = %v, want [%v %v %v]", got, third, first, second)
	}
}

func TestTabStateIsIsolatedPerSpaceSession(t *testing.T) {
	first := place{space: "space-a", rel: "Note.md"}
	other := place{space: "space-b", rel: "Other.md"}
	a, b := &spaceSession{}, &spaceSession{}
	a.ensureTab(first, nil)
	a.activateTab(first)
	b.ensureTab(other, nil)
	b.activateTab(other)

	if len(a.tabs) != 1 || a.tabs[0].place != first || a.activeTab == nil || *a.activeTab != first {
		t.Fatalf("space A tabs=%v active=%v", a.tabs, a.activeTab)
	}
	if len(b.tabs) != 1 || b.tabs[0].place != other || b.activeTab == nil || *b.activeTab != other {
		t.Fatalf("space B tabs=%v active=%v", b.tabs, b.activeTab)
	}
}

func TestUnfixingOneOfTwoFixedTabsKeepsRemainingFixedTabFirst(t *testing.T) {
	session := &spaceSession{}
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	for _, tab := range []place{first, second} {
		session.ensureTab(tab, nil)
		session.setTabFixed(tab, true)
	}
	session.setTabFixed(first, false)
	if got := tabPlaces(session.tabs); !equalPlaces(got, []place{second, first}) {
		t.Fatalf("tabs after unfix = %v", got)
	}
}

func TestTabStateCloseChoosesMostRecentlyUsedRemainingTab(t *testing.T) {
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	third := place{space: "space-a", rel: "Third.md"}
	session := &spaceSession{}
	for _, p := range []place{first, second, third} {
		session.ensureTab(p, nil)
	}
	session.activateTab(first)
	session.activateTab(second)
	session.activateTab(third)

	next, removed := session.removeTab(third)
	if !removed || next != nil {
		t.Fatalf("removeTab = (%v, %v), want (nil, true)", next, removed)
	}
	if got, ok := session.nextTab(); !ok || got != second {
		t.Fatalf("nextTab = (%v, %v), want (%v, true)", got, ok, second)
	}
}

func TestTabStateRemovingInactiveTabKeepsActive(t *testing.T) {
	first := place{space: "space-a", rel: "First.md"}
	second := place{space: "space-a", rel: "Second.md"}
	session := &spaceSession{}
	session.ensureTab(first, nil)
	session.ensureTab(second, nil)
	session.activateTab(second)

	if _, removed := session.removeTab(first); !removed {
		t.Fatal("removeTab failed")
	}
	if session.activeTab == nil || *session.activeTab != second {
		t.Fatalf("active tab = %v, want %v", session.activeTab, second)
	}
}

func TestOpenDocumentCreatesOneActiveTab(t *testing.T) {
	a, _ := newTestApp(t)
	a.open("Welcome.md")
	a.open("Welcome.md")

	session := a.session(a.state.ActiveSpace().ID)
	welcome := place{space: a.state.ActiveSpace().ID, rel: "Welcome.md"}
	if len(session.tabs) != 1 || session.tabs[0].place != welcome {
		t.Fatalf("tabs = %v, want one Welcome.md tab", session.tabs)
	}
	if session.activeTab == nil || *session.activeTab != welcome {
		t.Fatalf("active tab = %v, want %v", session.activeTab, welcome)
	}
}

func TestOpeningAnotherDocumentPreservesFirstTabInstance(t *testing.T) {
	a, _ := newTestApp(t)
	first := a.doc
	if err := os.WriteFile(filepath.Join(a.state.ActiveSpace().Root, "Second.md"), []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.open("Second.md")

	session := a.session(a.state.ActiveSpace().ID)
	if len(session.tabs) != 2 {
		t.Fatalf("tab count = %d, want 2", len(session.tabs))
	}
	if session.tabs[0].doc != first {
		t.Fatal("background tab lost its original document instance")
	}
	if session.activeTab == nil || session.activeTab.rel != "Second.md" {
		t.Fatalf("active tab = %v, want Second.md", session.activeTab)
	}
}

func TestClickingTabRestoresItsDocument(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.doc
	if err := os.WriteFile(filepath.Join(a.state.ActiveSpace().Root, "Second.md"), []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.open("Second.md")
	tt.Frame()
	if _, ok := tt.Find("Welcome.md"); !ok {
		t.Fatal("Welcome.md tab was not rendered")
	}
	if err := tt.Click("Welcome.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.doc != first {
		t.Fatal("clicking background tab did not restore its editor instance")
	}
}

func TestCommandWClosesLastTabWithoutClosingMainWindow(t *testing.T) {
	a, tt := newTestApp(t)
	if got := len(a.session(a.state.ActiveSpace().ID).tabs); got != 1 {
		t.Fatalf("initial tab count = %d, want 1", got)
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(a.session(a.state.ActiveSpace().ID).tabs) != 0 || a.doc != nil {
		t.Fatalf("after Cmd+W: tabs=%d doc=%v", len(a.session(a.state.ActiveSpace().ID).tabs), a.doc)
	}
	if !tt.HasText("新建") {
		t.Fatal("main window did not remain on its empty state")
	}
}

func TestCommandWUnpinsFixedTabBeforeClosingIt(t *testing.T) {
	a, tt := newTestApp(t)
	p := place{space: a.doc.space.ID, rel: a.doc.rel}
	session := a.session(p.space)
	if !session.setTabFixed(p, true) {
		t.Fatal("could not fix current tab")
	}

	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if session.tabIndex(p) < 0 || session.tabs[session.tabIndex(p)].fixed {
		t.Fatal("first Cmd+W should only unfix the active tab")
	}
	if a.doc == nil || a.doc.rel != p.rel {
		t.Fatal("first Cmd+W closed the active document")
	}

	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if session.tabIndex(p) >= 0 || a.doc != nil {
		t.Fatal("second Cmd+W should close the now-unfixed tab")
	}
}

func TestCloseTabShortcutCanBeReboundInSettings(t *testing.T) {
	a, tt := newTestApp(t)
	if _, ok := bindingOf("close-tab"); !ok {
		t.Fatal("close-tab shortcut is not registered")
	}
	a.openSettings(tabShortcuts)
	tt.Frame()
	if !tt.HasText("关闭标签") {
		t.Fatal("close-tab command is missing from settings")
	}
	if want := combo(ui.Cmd, ui.KeyW).Label(); !tt.HasText(want) {
		t.Fatalf("settings do not show the default close-tab shortcut %q", want)
	}
	shortcut := combo(ui.Cmd|ui.Shift, ui.KeyW)
	if !a.rebind("close-tab", &shortcut) {
		t.Fatal("could not rebind close-tab shortcut")
	}
	if got := a.keyLabel("close-tab"); got != shortcut.Label() {
		t.Fatalf("close-tab shortcut = %q, want %q", got, shortcut.Label())
	}
	a.settingsOpen = false
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(a.session(a.state.ActiveSpace().ID).tabs) != 1 {
		t.Fatal("default Cmd+W still closed a tab after rebinding")
	}
	tt.Key(shortcut.Mods, shortcut.Key)
	tt.Frame()
	if len(a.session(a.state.ActiveSpace().ID).tabs) != 0 {
		t.Fatal("rebound close-tab shortcut did not close the active tab")
	}
}

func TestTabBarNewButtonOpensHomeTab(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if err := tt.Click("新建标签"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	session := a.session(a.state.ActiveSpace().ID)
	if a.newModal.open || a.doc != nil {
		t.Fatal("tab bar plus button did not open the home page")
	}
	if session.activeTab == nil || !session.activeTab.isHome() {
		t.Fatalf("active tab = %v, want the home tab", session.activeTab)
	}
	if len(session.tabs) != 2 || !session.tabs[1].place.isHome() {
		t.Fatalf("tabs = %v, want the document and a home tab", tabPlaces(session.tabs))
	}
}

func TestCloseActiveTabActivatesMostRecentlyUsedDocument(t *testing.T) {
	a, _ := newTestApp(t)
	first := a.doc
	if err := os.WriteFile(filepath.Join(root(a), "Second.md"), []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.open("Second.md")
	second := a.doc
	a.closeTab(place{space: second.space.ID, rel: second.rel})
	if a.doc != first {
		t.Fatal("closing active tab did not activate the most recently used document")
	}
	session := a.session(first.space.ID)
	if session.activeTab == nil || *session.activeTab != (place{space: first.space.ID, rel: first.rel}) {
		t.Fatalf("active tab = %v, want %s", session.activeTab, first.rel)
	}
}

func TestCloseInactiveTabKeepsVisibleDocument(t *testing.T) {
	a, _ := newTestApp(t)
	first := a.doc
	if err := os.WriteFile(filepath.Join(root(a), "Second.md"), []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.open("Second.md")
	second := a.doc
	a.closeTab(place{space: first.space.ID, rel: first.rel})
	if a.doc != second {
		t.Fatal("closing a background tab changed the visible document")
	}
}

func TestSwitchingTabsKeepsUnsavedChangesWithoutPrompt(t *testing.T) {
	a, _ := newTestApp(t)
	a.prefs.NoAutosave = true
	first := a.doc
	first.ed.SetSelection(first.ed.Len(), first.ed.Len())
	first.ed.ReplaceText(nil, "unsaved tab content")

	if err := os.WriteFile(filepath.Join(root(a), "Second.md"), []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.open("Second.md")

	if a.unsaved.open || a.doc == first || !first.dirty() {
		t.Fatal("opening another tab prompted or discarded the background tab's edits")
	}
	if !a.activateTab(place{space: first.space.ID, rel: first.rel}) || a.doc != first || !first.dirty() {
		t.Fatal("returning to the background tab did not preserve its unsaved editor")
	}
}

func TestClosingDirtyTabPromptsAndCancelKeepsItOpen(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.NoAutosave = true
	d := a.doc
	d.ed.SetSelection(0, 0)
	d.ed.ReplaceText(nil, "unsaved ")
	p := place{space: d.space.ID, rel: d.rel}

	a.closeTab(p)
	tt.Frame()
	if !a.unsaved.open || a.session(p.space).tabIndex(p) < 0 {
		t.Fatal("closing a dirty tab did not ask for confirmation and keep the tab")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.unsaved.open || a.session(p.space).tabIndex(p) < 0 || !d.dirty() {
		t.Fatal("canceling the close prompt changed or closed the dirty tab")
	}

	a.closeTab(p)
	tt.Frame()
	if err := tt.Click("不保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.session(p.space).tabIndex(p) >= 0 {
		t.Fatal("choosing not to save did not close the tab")
	}

	a.open("Welcome.md")
	d = a.doc
	d.ed.SetSelection(0, 0)
	d.ed.ReplaceText(nil, "saved on close ")
	p = place{space: d.space.ID, rel: d.rel}
	a.closeTab(p)
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.session(p.space).tabIndex(p) >= 0 {
		t.Fatal("choosing save did not close the tab")
	}
	saved, err := os.ReadFile(filepath.Join(d.space.Root, d.rel))
	if err != nil || !strings.Contains(string(saved), "saved on close") {
		t.Fatalf("close confirmation did not save the document: err=%v content=%q", err, saved)
	}
}

func TestSwitchingSpacesRestoresEachActiveTab(t *testing.T) {
	a, _ := newTestApp(t)
	firstSpace := a.state.ActiveSpace()
	firstDoc := a.doc
	other := a.state.Add("Other", t.TempDir())
	if err := os.WriteFile(filepath.Join(other.Root, "Other.md"), []byte("# Other"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.switchSpace(other.ID)
	a.open("Other.md")
	otherDoc := a.doc
	a.switchSpace(firstSpace.ID)
	if a.doc != firstDoc {
		t.Fatal("returning to the first space did not restore its editor")
	}
	a.switchSpace(other.ID)
	if a.doc != otherDoc {
		t.Fatal("returning to the other space did not restore its editor")
	}
}

func TestActiveTabShowsFilenameAndBreadcrumbPath(t *testing.T) {
	a, tt := newTestApp(t)
	a.open("Journal/Ideas.md")
	tt.Frame()
	tab, ok := tt.AccessByRole(ui.RoleTab, "Ideas.md")
	if !ok || !tt.HasText("Journal") {
		t.Fatalf("active tab filename or breadcrumb path missing: tab=%+v", tab)
	}
	tt.Advance(6 * time.Second)
	tt.Frame()
	if !tt.HasText("Ideas.md") || !tt.HasText("Journal") {
		t.Fatal("filename or breadcrumb path disappeared after waiting")
	}
}

func TestFileMenuCloseCommandDoesNotCloseWindow(t *testing.T) {
	a, _ := newTestApp(t)
	menu := a.fileMenu()
	foundCloseTab := false
	for _, item := range menu.Submenu {
		if item.Role == mygo.RoleClose {
			t.Fatal("file menu still contains the native close-window command")
		}
		if item.Label == "关闭标签" {
			foundCloseTab = true
			if item.Accelerator != "" {
				t.Fatalf("close-tab menu item has conflicting accelerator %q", item.Accelerator)
			}
		}
	}
	if !foundCloseTab {
		t.Fatal("file menu is missing the close-tab command")
	}
}

func TestFixedTabActionSharesCloseButtonPosition(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	p := place{space: sp.ID, rel: a.doc.rel}
	session := a.session(sp.ID)
	if !session.setTabFixed(p, true) {
		t.Fatal("could not fix the active tab")
	}
	tt.Frame()
	fixedAction, ok := tt.Find("取消固定标签")
	if !ok {
		t.Fatalf("fixed tab did not show its unfix action: %v", tt.Texts())
	}
	if err := tt.Click("取消固定标签"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	closeAction, ok := tt.Find("关闭标签")
	index := session.tabIndex(p)
	if !ok || index < 0 || session.tabs[index].fixed {
		t.Fatalf("unfixed tab did not replace its pin with a close action: %v", tt.Texts())
	}
	if closeAction.X != fixedAction.X || closeAction.Y != fixedAction.Y {
		t.Fatalf("close action moved from the pin slot: pin=%+v close=%+v", fixedAction, closeAction)
	}
	if err := tt.Click("关闭标签"); err != nil {
		t.Fatal(err)
	}
	if session.tabIndex(p) >= 0 {
		t.Fatal("close button did not close the unfixed tab")
	}
}

func TestNewTabButtonAddsHomeTabs(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if err := tt.Click("新建标签"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	session := a.session(a.state.ActiveSpace().ID)
	if a.newModal.open || len(session.tabs) != 2 || !session.tabs[1].place.isHome() {
		t.Fatalf("first new tab did not open a home tab: %v", tabPlaces(session.tabs))
	}
	if err := tt.Click("新建标签"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(session.tabs) != 3 || !session.tabs[2].place.isHome() {
		t.Fatalf("second new tab did not add another home tab: %v", tabPlaces(session.tabs))
	}
	if session.activeTab == nil || *session.activeTab != session.tabs[2].place {
		t.Fatalf("active tab = %v, want the newest home tab", session.activeTab)
	}
	if !a.activateTab(place{space: a.state.ActiveSpace().ID, rel: "Welcome.md"}) || a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatal("the document tab did not open again after a home tab")
	}
	if session.desk {
		t.Fatal("opening a document left the space on its home")
	}
}

func TestHomeButtonOpensOneHomeTab(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 800)
	tt.Frame()
	if err := tt.Click("空间书桌"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	session := a.session(a.state.ActiveSpace().ID)
	if a.doc != nil || session.activeTab == nil || !session.activeTab.isHome() || session.homeTabIndex() < 0 {
		t.Fatalf("home button did not show a home tab: doc=%v active=%v", a.doc, session.activeTab)
	}
	count := len(session.tabs)
	if err := tt.Click("空间书桌"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(session.tabs) != count {
		t.Fatalf("home button added tabs: %v", tabPlaces(session.tabs))
	}
}

func TestTabsDragReordersLeftAndRight(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 800)
	id := a.state.ActiveSpace().ID
	for _, rel := range []string{"Second.md", "Third.md"} {
		if err := writeNative(root(a), rel, "# "+rel); err != nil {
			t.Fatal(err)
		}
		a.open(rel)
	}
	tt.Frame()
	session := a.session(id)
	want := []place{{id, "Welcome.md"}, {id, "Second.md"}, {id, "Third.md"}}
	if got := tabPlaces(session.tabs); !equalPlaces(got, want) {
		t.Fatalf("initial tabs = %v, want %v", got, want)
	}

	dragTab := func(label string, slots float32) {
		t.Helper()
		tab, ok := tt.AccessByRole(ui.RoleTab, label)
		if !ok {
			t.Fatalf("no tab %s", label)
		}
		x := tab.Bounds.X + tab.Bounds.W/2
		y := tab.Bounds.Y + tab.Bounds.H/2
		dx := tab.Bounds.W * slots
		tt.Press(x, y)
		for i := 1; i <= 8; i++ {
			k := float32(i) / 8
			tt.Move(x+dx*k, y)
			tt.Frame()
		}
		tt.Release(x+dx, y)
		tt.Frame()
	}
	dragTab("Welcome.md", 0.7)
	want = []place{{id, "Second.md"}, {id, "Welcome.md"}, {id, "Third.md"}}
	if got := tabPlaces(session.tabs); !equalPlaces(got, want) {
		t.Fatalf("after dragging right = %v, want %v", got, want)
	}
	if a.doc == nil || a.doc.rel != "Third.md" {
		t.Fatalf("dragging a tab activated it: %v", a.doc)
	}
	dragTab("Welcome.md", -0.7)
	want = []place{{id, "Welcome.md"}, {id, "Second.md"}, {id, "Third.md"}}
	if got := tabPlaces(session.tabs); !equalPlaces(got, want) {
		t.Fatalf("after dragging left = %v, want %v", got, want)
	}
}

func TestQuitRestoresHomeTab(t *testing.T) {
	a, _ := newTestApp(t)
	id := a.state.ActiveSpace().ID
	a.openHomeTab(true)
	if a.doc != nil {
		t.Fatal("home tab shows a document")
	}
	restarted := restartTabTestApp(t, a)
	session := restarted.session(id)
	if restarted.doc != nil || session.activeTab == nil || !session.activeTab.isHome() || session.homeTabIndex() < 0 {
		t.Fatalf("restart lost the home tab: doc=%v active=%v tabs=%v", restarted.doc, session.activeTab, tabPlaces(session.tabs))
	}
}

func TestTabStripShrinksBeforeScrollingAndKeepsNewButtonVisible(t *testing.T) {
	a, tt := newTestApp(t)
	for _, rel := range []string{"Second.md", "Third.md"} {
		if err := writeNative(root(a), rel, "# Note"); err != nil {
			t.Fatal(err)
		}
		a.open(rel)
	}
	tt.Frame()
	wide, ok := tt.AccessByRole(ui.RoleTab, "Third.md")
	button, found := tt.Access("新建标签")
	if !ok || !found || button.Bounds.X < wide.Bounds.X+wide.Bounds.W-1 || button.Bounds.X > wide.Bounds.X+wide.Bounds.W+8 {
		t.Fatal("wide window: new button should follow the last tab")
	}
	tt.SetSize(640, 800)
	settle(tt)
	narrow, ok := tt.AccessByRole(ui.RoleTab, "Third.md")
	session := a.session(a.state.ActiveSpace().ID)
	if !ok || narrow.Bounds.W >= wide.Bounds.W || session.tabScroll.MaxX > 1 {
		t.Fatalf("half window: tabs should shrink before scrolling: wide=%v narrow=%v scroll=%v", wide.Bounds, narrow.Bounds, session.tabScroll.MaxX)
	}
	for _, rel := range []string{"Fourth.md", "Fifth.md", "Sixth.md"} {
		if err := writeNative(root(a), rel, "# Note"); err != nil {
			t.Fatal(err)
		}
		a.open(rel)
	}
	tt.Frame()
	button, found = tt.Access("新建标签")
	if !found || button.Bounds.X+button.Bounds.W > 640 || session.tabScroll.MaxX <= 0 {
		t.Fatal("overflow must leave the new button visible")
	}
	session.tabScroll.X = 0
	tt.Frame()
	after, found := tt.Access("新建标签")
	if !found || after.Bounds != button.Bounds {
		t.Fatal("new button moved when the tab strip scrolled")
	}
	if err := tt.Click("新建标签"); err != nil || a.doc != nil {
		t.Fatalf("overflow new button not usable: %v", err)
	}
	if session.activeTab == nil || !session.activeTab.isHome() {
		t.Fatalf("overflow new button did not show the home tab: %v", session.activeTab)
	}
}

func TestSplitDocumentsEachHaveOneTab(t *testing.T) {
	a, _ := splitTestApp(t)
	session := a.session(a.state.ActiveSpace().ID)
	if len(session.tabs) != 3 {
		t.Fatalf("tab count = %d, want Welcome plus two split documents", len(session.tabs))
	}
	if session.tabIndex(place{space: a.state.ActiveSpace().ID, rel: "Left.arcmd"}) < 0 ||
		session.tabIndex(place{space: a.state.ActiveSpace().ID, rel: "Right.arcmd"}) < 0 {
		t.Fatalf("split panes missing tabs: %v", tabPlaces(session.tabs))
	}
}

func TestClosingSplitTabClosesItsPaneAndKeepsOtherTab(t *testing.T) {
	a, _ := splitTestApp(t)
	closed := a.split.panes[0].doc
	remaining := a.split.panes[1].doc
	a.closeTab(place{space: closed.space.ID, rel: closed.rel})
	if a.split != nil || a.doc != remaining {
		t.Fatal("closing one split tab did not collapse onto the remaining pane")
	}
	session := a.session(remaining.space.ID)
	if session.tabIndex(place{space: closed.space.ID, rel: closed.rel}) >= 0 {
		t.Fatal("closed split pane still has a tab")
	}
	if session.tabIndex(place{space: remaining.space.ID, rel: remaining.rel}) < 0 {
		t.Fatal("remaining split pane lost its tab")
	}
}

func TestClosingSplitTabWithEmptyPaneReactivatesPreviousTab(t *testing.T) {
	app, _ := newTestApp(t)
	app.open("Journal/Ideas.md")
	app.addSplitPane()
	app.palette.open, app.palette.pane = false, nil
	app.closeTab(place{app.state.ActiveSpace().ID, "Journal/Ideas.md"})
	if app.split != nil || app.doc == nil || app.doc.rel != "Welcome.md" {
		t.Fatal("closing the only document pane should activate the previous tab")
	}
}

func TestRemovingSpacePromptsForForeignTabEdits(t *testing.T) {
	app, tester := newTestApp(t)
	owner := app.state.ActiveSpace()
	if err := writeNative(owner.Root, "Shared.md", "# Shared"); err != nil {
		t.Fatal(err)
	}
	viewer := app.state.Add("Other", t.TempDir())
	app.state.ToggleFavorite(owner.ID, "Shared.md")
	app.prefs.NoAutosave = true
	app.switchSpace(viewer.ID)
	app.openFavorite(space.Favorite{Space: owner.ID, Path: "Shared.md"})
	app.doc.ed.ReplaceText(nil, "Unsaved ")
	app.switchSpace(owner.ID)
	app.removeSpace(viewer.ID)
	tester.Frame()
	if !app.unsaved.open || app.state.Get(viewer.ID) == nil {
		t.Fatal("removing a space silently dropped edits to its foreign tab")
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(filepath.Join(owner.Root, "Shared.md")); err != nil || !strings.Contains(string(text), "Unsaved") || app.state.Get(viewer.ID) != nil {
		t.Fatalf("save and remove failed: %s (%v)", text, err)
	}
}

func TestFavoriteOpenedFromAnotherSpaceUsesCurrentSpaceTabs(t *testing.T) {
	a, _ := newTestApp(t)
	owner := a.state.ActiveSpace()
	other := a.state.Add("Other", t.TempDir())
	if err := os.WriteFile(filepath.Join(owner.Root, "Shared.md"), []byte("# Shared"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.state.ToggleFavorite(owner.ID, "Shared.md")
	a.switchSpace(other.ID)
	a.openFavorite(space.Favorite{Space: owner.ID, Path: "Shared.md"})

	current := a.session(other.ID)
	shared := place{space: owner.ID, rel: "Shared.md"}
	if current.tabIndex(shared) < 0 || current.activeTab == nil || *current.activeTab != shared {
		t.Fatalf("foreign favorite did not become a tab in the current space: %+v", current.tabs)
	}
	if a.session(owner.ID).tabIndex(shared) >= 0 {
		t.Fatal("foreign favorite leaked into its owning space's tab set")
	}
}

func TestTabIdentityFollowsRenameAndMove(t *testing.T) {
	a, _ := newTestApp(t)
	if err := os.WriteFile(filepath.Join(a.state.ActiveSpace().Root, "Old.md"), []byte("# Old"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Old.md")
	sp := a.state.ActiveSpace()
	a.startRename("Old.md")
	a.newName = "Renamed"
	a.commitRename()
	if s := a.session(sp.ID); s.tabIndex(place{space: sp.ID, rel: "Renamed.md"}) < 0 {
		t.Fatalf("renamed tab identity missing: %v", tabPlaces(s.tabs))
	}
	a.moveInto("Renamed.md", "Journal")
	if s := a.session(sp.ID); s.tabIndex(place{space: sp.ID, rel: "Journal/Renamed.md"}) < 0 {
		t.Fatalf("moved tab identity missing: %v", tabPlaces(s.tabs))
	}
}

func TestDeletedDocumentRemovesItsTabs(t *testing.T) {
	a, _ := newTestApp(t)
	p := place{space: a.state.ActiveSpace().ID, rel: "Welcome.md"}
	session := a.session(p.space)
	if session.tabIndex(p) < 0 {
		t.Fatal("initial document tab missing")
	}
	a.replaceReferences(a.doc, nil)
	if session.tabIndex(p) >= 0 || session.activeTab != nil {
		t.Fatalf("deleted document left a tab: %+v", session.tabs)
	}
}

func TestTabContextMenuPinsTab(t *testing.T) {
	a, tt := newTestApp(t)
	a.open("Journal/Ideas.md")
	tt.Frame()
	if err := tt.RightClick("Welcome.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("固定标签"); err != nil {
		t.Fatal(err)
	}
	session := a.session(a.state.ActiveSpace().ID)
	if len(session.tabs) < 2 || !session.tabs[0].fixed || session.tabs[0].place.rel != "Welcome.md" {
		t.Fatalf("fixed tab was not moved to the front: %+v", tabPlaces(session.tabs))
	}
}

func tabPlaces(tabs []tabEntry) []place {
	places := make([]place, len(tabs))
	for i, tab := range tabs {
		places[i] = tab.place
	}
	return places
}

func equalPlaces(a, b []place) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
