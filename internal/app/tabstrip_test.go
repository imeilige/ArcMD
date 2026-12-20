package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// openTabsIn writes n documents into the active space and opens each of them,
// so the space has n tabs.
func openTabsIn(t *testing.T, a *App, n int) []string {
	t.Helper()
	sp := a.state.ActiveSpace()
	rels := make([]string, n)
	for i := range rels {
		rels[i] = fmt.Sprintf("Tab%d.md", i+1)
		if err := vault.Write(sp.Root, rels[i], "# "+rels[i]+"\n"); err != nil {
			t.Fatal(err)
		}
		a.open(rels[i])
	}
	// The document the window opened with keeps a tab of its own: the tests
	// count only the ones they opened.
	s := a.session(sp.ID)
	for _, tab := range slices.Clone(s.tabs) {
		if !slices.Contains(rels, tab.place.rel) {
			a.closeTab(tab.place)
		}
	}
	return rels
}

// tabStripBox is the strip's laid-out box, as the window shows it.
func tabStripBox(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := tt.Find(i18n.T("文档标签"))
	if !ok {
		t.Fatal("no tab strip")
	}
	return r
}

// settleTabs runs the frames the sidebar's slide asks for, so the row is its
// final width.
func settleTabs(tt *ui.Tester) {
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

// TestTabStripFitsWideWindow keeps every tab of a wide window in the row: the
// tabs widen to their maximum, the strip is just their total, and the rest of
// the row stays with the drag area instead of the strip taking half of it.
func TestTabStripFitsWideWindow(t *testing.T) {
	a, tt := newTestApp(t)
	openTabsIn(t, a, 3)
	tt.Resize(1440, 870)
	settleTabs(tt)
	if len(a.tabElems) != 3 {
		t.Fatalf("tabs on screen = %d", len(a.tabElems))
	}
	strip := tabStripBox(t, tt)
	plus, ok := tt.Find(i18n.T("新建标签"))
	if !ok {
		t.Fatal("no new-tab button")
	}
	var total float32
	for i, el := range a.tabElems {
		r := el.LayoutBounds()
		t.Logf("tab %d: %+v", i, r)
		if r.W < tabMinWidth || r.W > tabMaxWidth {
			t.Errorf("tab %d is %v wide, want %v..%v", i, r.W, tabMinWidth, tabMaxWidth)
		}
		if r.X+r.W > strip.X+strip.W+0.5 {
			t.Errorf("tab %d ends at %v, past the strip's %v", i, r.X+r.W, strip.X+strip.W)
		}
		total += r.W
	}
	if tabStripOf(1000, 3).tabW != tabMaxWidth {
		t.Errorf("three tabs in room are %v wide, want %v", tabStripOf(1000, 3).tabW, tabMaxWidth)
	}
	if strip.W != total {
		t.Errorf("strip is %v wide, want its tabs' %v", strip.W, total)
	}
	if tail := plus.X - (strip.X + strip.W); tail != tabGap {
		t.Errorf("the \"+\" sits %v after the strip, want %v", tail, tabGap)
	}
	if tail := float32(1440) - (plus.X + 30); tail < tabTail {
		t.Errorf("the drag area keeps %v DIPs, want at least %v", tail, tabTail)
	}
}

// A narrow window with more tabs than fit keeps every tab at its minimum and
// scrolls the strip sideways, and the open tab shows whole.
func TestTabStripScrollsNarrowWindow(t *testing.T) {
	a, tt := newTestApp(t)
	rels := openTabsIn(t, a, 6)
	tt.Resize(640, 870)
	settleTabs(tt)
	if len(a.tabElems) != 6 {
		t.Fatalf("tabs on screen = %d", len(a.tabElems))
	}
	strip := tabStripBox(t, tt)
	plus, ok := tt.Find(i18n.T("新建标签"))
	if !ok {
		t.Fatal("no new-tab button")
	}
	s := a.session(a.state.ActiveSpace().ID)
	scroll := s.tabScrollState()
	// The row is the window less the two 8 DIP insets of the column (the
	// sidebar floats beside it at this width), and the tabs start after the
	// window buttons: 78 DIPs, the expand button and its gaps.
	const inset float32 = 8
	left := float32(78 + 4 + 30 + 2)
	avail := float32(640) - 2*inset - left - tabNewWidth - tabGap - tabTail
	t.Logf("strip %+v, plus %+v, avail %v, maxX %v", strip, plus, avail, scroll.MaxX())
	if strip.X != inset+left {
		t.Errorf("the strip starts at %v, want %v", strip.X, inset+left)
	}
	for i, el := range a.tabElems {
		if r := el.LayoutBounds(); r.W != tabMinWidth {
			t.Errorf("tab %d is %v wide, want %v", i, r.W, tabMinWidth)
		}
	}
	if strip.W != avail {
		t.Errorf("strip is %v wide, want the available %v", strip.W, avail)
	}
	if want := tabMinWidth*float32(len(a.tabElems)) - strip.W; scroll.MaxX() != want || want <= 0 {
		t.Fatalf("the strip scrolls to %v, want %v (over its %v)", scroll.MaxX(), want, strip.W)
	}
	if tail := plus.X - (strip.X + strip.W); tail != tabGap {
		t.Errorf("the \"+\" sits %v after the strip, want %v", tail, tabGap)
	}
	// The newest tab shows whole, without the wheel: the strip follows it.
	last := place{a.state.ActiveSpace().ID, rels[len(rels)-1]}
	if !a.activateTab(last) {
		t.Fatal("could not activate the last tab")
	}
	settleTabs(tt)
	r := a.tabElems[len(a.tabElems)-1].LayoutBounds()
	t.Logf("last tab %+v at x %v", r, scroll.X())
	if r.X < strip.X-0.5 || r.X+r.W > strip.X+strip.W+0.5 {
		t.Errorf("the open tab %+v is not whole in the strip %+v", r, strip)
	}
	if scroll.X() <= 0 {
		t.Errorf("the strip did not scroll to the open tab: x %v", scroll.X())
	}
	// The wheel scrolls the strip back, as MyGo's scrolling does.
	tt.Scroll(ui.Point{X: strip.X + strip.W/2, Y: strip.Y + strip.H/2}, -40, 0)
	settleTabs(tt)
	if scroll.X() >= scroll.MaxX() {
		t.Errorf("the wheel left the strip at %v of %v", scroll.X(), scroll.MaxX())
	}
}

// A window that narrows under tabs that fit brings the open one back into
// view, as a new tab does.
func TestTabStripRevealsOpenTabWhenNarrowing(t *testing.T) {
	a, tt := newTestApp(t)
	rels := openTabsIn(t, a, 5)
	tt.Resize(1440, 870)
	settleTabs(tt)
	if strip := tabStripBox(t, tt); strip.W != 5*tabMaxWidth {
		t.Fatalf("strip is %v wide at 1440, want its %v of tabs", strip.W, 5*tabMaxWidth)
	}
	middle := place{a.state.ActiveSpace().ID, rels[3]}
	if !a.activateTab(middle) {
		t.Fatal("could not activate the fourth tab")
	}
	settleTabs(tt)
	scroll := a.session(a.state.ActiveSpace().ID).tabScrollState()
	if scroll.X() != 0 || scroll.MaxX() != 0 {
		t.Fatalf("a strip that fits scrolls to %v of %v", scroll.X(), scroll.MaxX())
	}
	tt.Resize(640, 870)
	settleTabs(tt)
	strip := tabStripBox(t, tt)
	r := a.tabElems[3].LayoutBounds()
	t.Logf("strip %+v, tab 3 %+v at x %v of %v", strip, r, scroll.X(), scroll.MaxX())
	if scroll.MaxX() <= 0 {
		t.Fatal("the narrowed strip does not scroll")
	}
	if r.X < strip.X-0.5 || r.X+r.W > strip.X+strip.W+0.5 {
		t.Errorf("the open tab %+v is not whole in the narrowed strip %+v", r, strip)
	}
}

// Each space keeps where its strip was scrolled to, as its tabs are its own.
func TestTabStripScrollIsKeptPerSpace(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	rels := openTabsIn(t, a, 6)
	tt.Resize(640, 870)
	a.activateTab(place{first.ID, rels[len(rels)-1]})
	settleTabs(tt)
	at := a.session(first.ID).tabScrollState().X()
	if at <= 0 {
		t.Fatalf("the first space's strip does not scroll: x %v", at)
	}
	second := a.state.Add("Second", t.TempDir())
	a.switchSpace(second.ID)
	settleTabs(tt)
	if x := a.session(second.ID).tabScrollState().X(); x != 0 {
		t.Errorf("the second space's strip starts at %v", x)
	}
	a.switchSpace(first.ID)
	settleTabs(tt)
	if x := a.session(first.ID).tabScrollState().X(); x != at {
		t.Errorf("the first space's strip came back at %v, want %v", x, at)
	}
}

// TestTabStripSnapshot renders a wide and a narrow strip for a visual check.
func TestTabStripSnapshot(t *testing.T) {
	dir := snapshotDir(t, "snapshot only")
	a, tt := newTestApp(t)
	openTabsIn(t, a, 4)
	tt.Resize(1440, 870)
	settleTabs(tt)
	savePNG(t, filepath.Join(dir, "tabstrip-1440-4.png"), tt)

	a, tt = newTestApp(t)
	openTabsIn(t, a, 6)
	tt.Resize(640, 870)
	a.activateTab(place{a.state.ActiveSpace().ID, "Tab5.md"})
	settleTabs(tt)
	savePNG(t, filepath.Join(dir, "tabstrip-640-6.png"), tt)
}
