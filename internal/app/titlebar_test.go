package app

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Windows keeps three 46-DIP caption buttons at the right of the client
// area, even with a hidden title bar. Tester does not draw those buttons.
var windowsTitleBar = ui.TitleBar{Height: 32, Right: 138}

func titleBarTestApp(t *testing.T, mode string, width int, bar ui.TitleBar) (*App, *ui.Tester) {
	t.Helper()
	a, tt := newTestApp(t)
	tt.SetTitleBar(bar)
	tt.SetSize(width, 760)
	switch mode {
	case "folded":
		a.sidebarHidden = true
	case "focus":
		a.toggleFocus()
	case "split", "split-folded", "split-vertical":
		a.openSplit(a.state.ActiveSpace(), "Journal/Ideas.md", false, false)
		a.sidebarHidden = mode == "split-folded"
		a.split.vertical = mode == "split-vertical"
	}
	settle(tt)
	if mode == "focus" {
		tt.Move(float32(width)/2, 16)
		tt.Advance(time.Second)
		tt.Frame()
	}
	return a, tt
}

func TestTitleBarControlsStayClear(t *testing.T) {
	for _, profile := range []struct {
		name string
		bar  ui.TitleBar
	}{
		{"windows", windowsTitleBar},
		{"macos", ui.TitleBar{Height: 46, Left: 78}},
		{"fullscreen", ui.TitleBar{}},
	} {
		for _, mode := range []string{"normal", "folded", "focus", "split", "split-folded", "split-vertical"} {
			for _, width := range []int{640, 1240} {
				t.Run(fmt.Sprintf("%s/%s/%d", profile.name, mode, width), func(t *testing.T) {
					a, tt := titleBarTestApp(t, mode, width, profile.bar)
					labels := []string{"后退", "前进", "文档路径", "更多格式", "更多"}
					if !a.focus && a.split == nil {
						if _, ok := tt.Find("重新载入"); ok {
							t.Fatal("toolbar should not show reload button")
						}
					}
					if a.focus {
						labels = []string{"退出专注模式"}
					} else if a.split != nil {
						labels = []string{"分屏 1 文档路径", "分屏 2 文档路径", "关闭分屏 1", "关闭分屏 2"}
						if a.folded() {
							labels = append(labels, "展开侧边栏", "更多")
						}
					}
					for _, label := range labels {
						r, ok := tt.Find(label)
						if !ok || r.W <= 0 || r.H <= 0 {
							t.Fatalf("%q is missing or empty: %+v", label, r)
						}
						if r.Y < profile.bar.Height && (r.X < profile.bar.Left || r.X+r.W > float32(width)-profile.bar.Right) {
							t.Errorf("%q overlaps native window controls: bounds %+v, title bar %+v", label, r, profile.bar)
						}
					}
				})
			}
		}
	}
}

type testCaption struct {
	fullscreen, maximized bool
	minimized, closed     int
}

func TestFoldedSidebarButtonPrecedesTabs(t *testing.T) {
	for _, mode := range []string{"folded", "split-folded"} {
		t.Run(mode, func(t *testing.T) {
			bar := ui.TitleBar{Height: 54, Left: 78}
			a, tt := titleBarTestApp(t, mode, 1200, bar)
			button, found := tt.Find("展开侧边栏")
			list, ok := tt.AccessByRole(ui.RoleTabList, "文档标签")
			if !found || !ok || button.X < bar.Left || button.X+button.W > list.Bounds.X || button.Y < list.Bounds.Y || button.Y+button.H > list.Bounds.Y+list.Bounds.H {
				t.Fatalf("expand button not between native controls and tabs: button=%v tabs=%v", button, list.Bounds)
			}
			if mode == "folded" {
				back, ok := tt.Find("后退")
				if !ok || back.X > 10 || back.Y < list.Bounds.Y+list.Bounds.H {
					t.Fatalf("path row retains title bar inset: %v", back)
				}
			}
			if err := tt.Click("展开侧边栏"); err != nil || a.folded() {
				t.Fatalf("expand failed: %v", err)
			}
			settle(tt)
			foldedCenterY := button.Y + button.H/2
			button, found = tt.Find("收起侧边栏")
			if !found || button.X+button.W > sidebarWidth || button.Y >= bar.Height {
				t.Fatalf("collapse button not in sidebar header: %v", button)
			}
			if expandedCenterY := button.Y + button.H/2; expandedCenterY != foldedCenterY {
				t.Fatalf("sidebar button moved vertically: folded=%v expanded=%v", foldedCenterY, expandedCenterY)
			}
		})
	}
}

func TestFoldedSidebarCanExpandWithoutTabs(t *testing.T) {
	a, tt := titleBarTestApp(t, "folded", 1200, ui.TitleBar{Height: 46, Left: 78})
	a.closeActiveTab()
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleTabList, "文档标签"); ok {
		t.Fatal("tab strip remained after last tab closed")
	}
	button, ok := tt.Find("展开侧边栏")
	if !ok || button.X < 78 || button.Y >= 46 {
		t.Fatalf("empty space lost its title bar button: %v", button)
	}
	if err := tt.Click("展开侧边栏"); err != nil || a.folded() {
		t.Fatalf("expand failed: %v", err)
	}
}

func (w *testCaption) IsFullScreen() bool { return w.fullscreen }
func (w *testCaption) IsMaximized() bool  { return w.maximized }
func (w *testCaption) Minimize()          { w.minimized++ }
func (w *testCaption) ToggleMaximize()    { w.maximized = !w.maximized }
func (w *testCaption) Close()             { w.closed++ }

func TestClientCaptionStaysReachable(t *testing.T) {
	a, tt := titleBarTestApp(t, "split", 640, ui.TitleBar{})
	w := &testCaption{}
	a.testCaptionWindow = w
	captionBottom := float32(46)
	if a.tabsShown() {
		captionBottom += tabBarHeight
	}
	click := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok || r.W < 30 || r.X < 0 || r.X+r.W > 640 || r.Y+r.H > captionBottom {
			t.Fatalf("%q outside visible caption area: %+v", label, r)
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	click("最大化窗口")
	click("还原窗口")
	if w.maximized {
		t.Fatal("restore did not leave maximized mode")
	}
	a.openLibrary(libSpaces)
	settle(tt)
	a.qa.open = true
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	click("最小化窗口")
	settle(tt)
	click("关闭窗口")
	if w.minimized != 1 || w.closed != 1 {
		t.Fatalf("caption actions: minimize=%d, close=%d", w.minimized, w.closed)
	}
	w.fullscreen = true
	tt.Frame()
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("caption buttons remain visible in fullscreen")
	}
}

func assertNear(t *testing.T, name string, got, want, tol float32) {
	t.Helper()
	if float32(math.Abs(float64(got-want))) > tol {
		t.Errorf("%s = %.2f, want %.2f (±%.2f)", name, got, want, tol)
	}
}

func TestClientCaptionAlignmentAndInset(t *testing.T) {
	modes := []struct {
		name       string
		setup      string
		neighbor   string
		rightInset float32
		qa         bool
		whatsNew   bool
	}{
		{"normal", "normal", "更多", windowCaptionInset, false, false},
		{"folded", "folded", "更多", windowCaptionInset, false, false},
		{"focus", "focus", "退出专注模式", windowCaptionInset, false, false},
		{"split", "split", "关闭分屏 2", windowCaptionInset + splitPaneBarInset, false, false},
		{"split-folded", "split-folded", "更多", windowCaptionInset, false, false},
		{"split-vertical", "split-vertical", "关闭分屏 1", windowCaptionInset + splitPaneBarInset, false, false},
		{"qa", "normal", "关闭助手", windowCaptionInset, true, false},
		{"split-whatsnew", "split", "更多", windowCaptionInset, false, true},
	}
	for _, tc := range modes {
		for _, width := range []int{640, 1240} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, width), func(t *testing.T) {
				a, tt := titleBarTestApp(t, tc.setup, width, ui.TitleBar{})
				w := &testCaption{}
				a.testCaptionWindow = w
				if tc.qa {
					a.qa.open = true
				}
				if tc.whatsNew {
					a.updates.whatsNewOpen = true
				}
				settle(tt)
				if tc.setup == "focus" {
					tt.Move(float32(width)/2, 16)
					tt.Advance(time.Second)
					tt.Frame()
				}

				minR, ok := tt.Find("最小化窗口")
				if !ok {
					t.Fatal("minimize button missing")
				}
				maxR, ok := tt.Find("最大化窗口")
				if !ok {
					t.Fatal("maximize button missing")
				}
				closeR, ok := tt.Find("关闭窗口")
				if !ok {
					t.Fatal("close button missing")
				}
				neighborLabel := tc.neighbor
				rightInset := tc.rightInset
				if a.splitViewActive() && a.folded() && !tc.qa {
					neighborLabel = "更多"
					rightInset = windowCaptionInset
				}
				neighbor, ok := tt.Find(neighborLabel)
				if !ok {
					t.Fatalf("neighbor button %q missing", neighborLabel)
				}

				neighborCY := neighbor.Y + neighbor.H/2
				assertNear(t, "minimize centerY", minR.Y+minR.H/2, neighborCY, 0.5)
				assertNear(t, "maximize centerY", maxR.Y+maxR.H/2, neighborCY, 0.5)
				assertNear(t, "close centerY", closeR.Y+closeR.H/2, neighborCY, 0.5)

				assertNear(t, "close right edge", closeR.X+closeR.W, float32(width)-rightInset, 0.5)
				assertNear(t, "min-max gap", maxR.X-(minR.X+minR.W), windowButtonGap, 0.5)
				assertNear(t, "max-close gap", closeR.X-(maxR.X+maxR.W), windowButtonGap, 0.5)
				if got := minR.X - (neighbor.X + neighbor.W); got < windowButtonsLead-0.5 {
					t.Errorf("gap between %q and minimize = %.2f, want >= %d (neighbor=%+v, min=%+v)", neighborLabel, got, windowButtonsLead, neighbor, minR)
				}

				w.fullscreen = true
				settle(tt)
				for _, label := range []string{"最小化窗口", "最大化窗口", "关闭窗口"} {
					if _, shown := tt.Find(label); shown {
						t.Errorf("%q still visible in fullscreen", label)
					}
				}
				reclaimed, ok := tt.Find(neighborLabel)
				if !ok {
					t.Fatalf("neighbor %q missing in fullscreen", neighborLabel)
				}
				if reclaimed.X-neighbor.X < windowButtonsWidth-1 {
					t.Errorf("fullscreen did not reclaim caption width: before=%+v, after=%+v", neighbor, reclaimed)
				}
			})
		}
	}
}

func TestClientCaptionCloseHoverDanger(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := titleBarTestApp(t, "normal", 1240, ui.TitleBar{})
			tt.SetDark(dark)
			a.testCaptionWindow = &testCaption{}
			settle(tt)

			closeR, ok := tt.Find("关闭窗口")
			if !ok {
				t.Fatal("close button missing")
			}
			tt.Move(closeR.X+closeR.W/2, closeR.Y+closeR.H/2)
			tt.Frame()

			img := tt.Image()
			// Sample inside the rounded button near its corner (away from the centered X stroke).
			sx := int(closeR.X + 4)
			sy := int(closeR.Y + 4)
			bg := img.RGBAAt(sx, sy)
			if int(bg.R) <= int(bg.G)+40 || int(bg.R) <= int(bg.B)+40 {
				t.Fatalf("hovered close button fill at (%d,%d) = %+v, want danger red", sx, sy, bg)
			}
			// Sample the center where the X diagonals cross: glyph ink should be light/white.
			cx := int(closeR.X + closeR.W/2)
			cy := int(closeR.Y + closeR.H/2)
			var maxBright int
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					p := img.RGBAAt(cx+dx, cy+dy)
					minCh := min(int(p.R), min(int(p.G), int(p.B)))
					if minCh > maxBright {
						maxBright = minCh
					}
				}
			}
			if maxBright < 200 {
				t.Fatalf("hovered close glyph min channel near (%d,%d) = %d, want bright white stroke", cx, cy, maxBright)
			}
		})
	}
}

func TestClientCaptionSnapOcclusion(t *testing.T) {
	a, _ := newTestApp(t)
	if a.captionBlocked() {
		t.Fatal("captionBlocked should be false by default")
	}
	a.library.open = true
	if a.captionBlocked() {
		t.Fatal("library sidebar should not block caption controls")
	}
	a.library.open = false
	a.spaceForm.open = true
	if a.captionBlocked() {
		t.Fatal("space draft sidebar should not block caption controls")
	}
	a.spaceForm.open = false

	a.settingsOpen = true
	if !a.captionBlocked() {
		t.Fatal("settings modal should block snap registration")
	}
	a.settingsOpen = false
	a.palette.open = true
	if !a.captionBlocked() {
		t.Fatal("command palette should block snap registration")
	}
	a.palette.open = false
	a.moreMenuOpen = true
	if !a.captionBlocked() {
		t.Fatal("more menu should block snap registration")
	}
	a.moreMenuOpen = false

	a.doc.ed.OpenPDFModal("pdf-block")
	if !a.captionBlocked() {
		t.Fatal("editor fullscreen modal should block snap registration")
	}
	a.openSplit(a.state.ActiveSpace(), "Journal/Ideas.md", false, false)
	if !a.captionBlocked() {
		t.Fatal("editor fullscreen modal in split pane should block snap registration")
	}
}

func TestClientCaptionDetachedWindow(t *testing.T) {
	a, _ := newTestApp(t)
	capWin := &testCaption{}
	a.testCaptionWindow = capWin
	dw := &docWindow{doc: a.doc}
	a.windows = append(a.windows, dw)
	wt := ui.NewTester(func(c *ui.Context) { a.windowView(c, dw) }, 900, 700)
	wt.SetTitleBar(ui.TitleBar{})
	wt.Frame()

	backR, ok := wt.Find("在主窗口中打开")
	if !ok {
		t.Fatal("window-main button missing")
	}
	minR, ok := wt.Find("最小化窗口")
	if !ok {
		t.Fatal("minimize button missing in detached window")
	}
	maxR, ok := wt.Find("最大化窗口")
	if !ok {
		t.Fatal("maximize button missing in detached window")
	}
	closeR, ok := wt.Find("关闭窗口")
	if !ok {
		t.Fatal("close button missing in detached window")
	}
	cy := backR.Y + backR.H/2
	assertNear(t, "detached minimize centerY", minR.Y+minR.H/2, cy, 0.5)
	assertNear(t, "detached maximize centerY", maxR.Y+maxR.H/2, cy, 0.5)
	assertNear(t, "detached close centerY", closeR.Y+closeR.H/2, cy, 0.5)
	assertNear(t, "detached divider gap", minR.X-(backR.X+backR.W), windowButtonsLead, 0.5)
	assertNear(t, "detached close right edge", closeR.X+closeR.W, 900-12, 0.5)
	if err := wt.Click("最大化窗口"); err != nil || !capWin.maximized {
		t.Fatalf("detached maximize click failed: err=%v maximized=%v", err, capWin.maximized)
	}
	if a.docCaptionBlocked(a.doc) {
		t.Fatal("docCaptionBlocked should be false by default")
	}
	a.unsaved.open = true
	a.unsaved.docs = []*document{a.doc}
	if !a.docCaptionBlocked(a.doc) {
		t.Fatal("unsaved prompt should block detached snap registration")
	}
	a.unsaved.open = false
	a.doc.ed.OpenPDFModal("pdf-block")
	if !a.docCaptionBlocked(a.doc) {
		t.Fatal("editor fullscreen modal should block detached snap registration")
	}
}

func TestClientCaptionSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render client window controls")
	cases := []struct {
		name       string
		mode       string
		dark       bool
		qa         bool
		hoverClose bool
		maximized  bool
	}{
		{"normal-dark", "normal", true, false, false, false},
		{"normal-dark-hover-close", "normal", true, false, true, false},
		{"normal-light-maximized", "normal", false, false, false, true},
		{"folded-dark", "folded", true, false, false, false},
		{"focus-dark", "focus", true, false, false, false},
		{"split-dark", "split", true, false, false, false},
		{"split-light", "split", false, false, false, false},
		{"qa-dark", "normal", true, true, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := titleBarTestApp(t, tc.mode, 1240, ui.TitleBar{})
			tt.SetDark(tc.dark)
			a.testCaptionWindow = &testCaption{maximized: tc.maximized}
			if tc.qa {
				a.qa.open = true
			}
			settle(tt)
			if tc.mode == "focus" {
				tt.Move(620, 16)
				tt.Advance(time.Second)
				tt.Frame()
			}
			if tc.hoverClose {
				if r, ok := tt.Find("关闭窗口"); ok {
					tt.Move(r.X+r.W/2, r.Y+r.H/2)
					tt.Frame()
				}
			}
			savePNG(t, filepath.Join(dir, "client-caption-"+tc.name+".png"), tt)
		})
	}
}

func TestWindowsTitleBarFullscreen(t *testing.T) {
	_, tt := titleBarTestApp(t, "folded", 1240, windowsTitleBar)
	// Display scaling must not turn the native button reserve into pixels.
	tt.SetScale(1.5)
	before, ok := tt.Find("更多")
	if !ok || before.X+before.W > 1240-windowsTitleBar.Right {
		t.Fatalf("toolbar overlaps caption buttons at 150%% scale: %+v", before)
	}
	if err := tt.Click("更多"); err != nil || !tt.HasText("设置…") {
		t.Fatalf("toolbar menu did not open: %v", err)
	}
	tt.CloseMenu()
	tt.SetTitleBar(ui.TitleBar{})
	after, ok := tt.Find("更多")
	if !ok || after.X-before.X < windowsTitleBar.Right-1 {
		t.Fatalf("fullscreen did not reclaim caption space: before %+v, after %+v", before, after)
	}
	tt.SetTitleBar(windowsTitleBar)
	restored, ok := tt.Find("更多")
	if !ok || restored.X+restored.W > 1240-windowsTitleBar.Right {
		t.Fatalf("leaving fullscreen overlaps caption buttons: %+v", restored)
	}
}

func TestWindowsTitleBarSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the Windows title bar layout")
	for _, mode := range []string{"normal", "folded", "focus", "split", "split-folded"} {
		for _, width := range []int{640, 1240} {
			name := fmt.Sprintf("%s-%d", mode, width)
			t.Run(name, func(t *testing.T) {
				_, tt := titleBarTestApp(t, mode, width, windowsTitleBar)
				savePNG(t, filepath.Join(dir, "windows-titlebar-"+name+".png"), tt)
			})
		}
	}
}

func TestLongDocumentNameKeepsToolbarReachable(t *testing.T) {
	a, tt := titleBarTestApp(t, "folded", 640, windowsTitleBar)
	a.doc.rel = "这是一篇标题很长很长的文档用于检查窄窗口中的工具栏不会丢失任何操作按钮.arcmd"
	settle(tt)
	for _, label := range []string{"文档路径", "更多格式", "更多"} {
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.X+r.W > 640-windowsTitleBar.Right {
			t.Fatalf("%s is unreachable: %+v", label, r)
		}
	}
}

func TestLongTitleSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render long document names")
	for _, width := range []int{640, 1240} {
		a, tt := titleBarTestApp(t, "folded", width, windowsTitleBar)
		a.doc.rel = "这是一篇标题很长很长的文档用于检查窄窗口中的工具栏不会丢失任何操作按钮.arcmd"
		settle(tt)
		savePNG(t, filepath.Join(dir, fmt.Sprintf("long-title-%d.png", width)), tt)
	}
}

func TestToolbarKeepsWindowDragSpace(t *testing.T) {
	macBar := ui.TitleBar{Height: 46, Left: 78}
	rightEdgeOf := func(t *testing.T, tt *ui.Tester, bar ui.TitleBar) float32 {
		t.Helper()
		minX := float32(1e9)
		for _, info := range tt.AccessAll() {
			if info.Bounds.W <= 0 || info.Bounds.H <= 0 || info.Bounds.Y+info.Bounds.H <= bar.Height || info.Bounds.Y > bar.Height+50 {
				continue
			}
			// Any button to the right of the address bar belongs to the right toolbar group.
			if info.Name == "页面宽度" || info.Name == "思维导图" || info.Name == "更多格式" || info.Name == "问答" || info.Name == "更多" {
				if info.Bounds.X < minX {
					minX = info.Bounds.X
				}
			}
		}
		if minX >= 1e8 {
			t.Fatal("could not find right-side toolbar buttons")
		}
		return minX
	}

	for _, tc := range []struct {
		name        string
		mode        string
		longTitle   bool
		emptyDoc    bool
		dirtyDoc    bool
		minDragRoom float32
	}{
		{"folded-normal-title", "folded", false, false, false, 400},
		{"normal-sidebar-normal-title", "normal", false, false, false, 200},
		{"folded-long-title", "folded", true, false, false, 120},
		{"normal-sidebar-long-title", "normal", true, false, false, 80},
		{"folded-empty-doc", "folded", false, true, false, 400},
		{"folded-dirty-doc", "folded", false, false, true, 350},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := titleBarTestApp(t, tc.mode, 1240, macBar)
			switch {
			case tc.emptyDoc:
				a.doc = nil
				settle(tt)
			case tc.longTitle:
				a.doc.rel = "这是一篇标题很长很长非常长用于验证顶部工具栏始终保留窗口拖动空白的测试文档名称.arcmd"
				settle(tt)
			case tc.dirtyDoc:
				a.doc.ed.SetSelection(0, 0)
				a.doc.ed.ReplaceText(nil, "Hello ")
				tt.Frame()
				if !a.doc.dirty() || !tt.HasText("已修改") {
					t.Fatal("dirty status badge not shown in address pill")
				}
			}
			addr, ok := tt.Find("文档路径")
			if !ok || addr.W <= 0 {
				t.Fatalf("address bar missing: %+v", addr)
			}
			rightStart := rightEdgeOf(t, tt, macBar)
			dragW := rightStart - (addr.X + addr.W)
			if dragW < tc.minDragRoom {
				t.Fatalf("expected at least %.0fpx drag space to the right of address, got %.1fpx (addr=%+v, rightStart=%.1f)", tc.minDragRoom, dragW, addr, rightStart)
			}

			// Moving and clicking in the empty drag strip must not trigger hover cursor or open palette.
			dragX := addr.X + addr.W + dragW/2
			dragY := addr.Y + addr.H/2
			tt.Move(dragX, dragY)
			if got := tt.Cursor(); got == ui.CursorPointer {
				t.Fatalf("drag strip should not show pointer cursor, got %v", got)
			}
			tt.ClickAt(dragX, dragY)
			if a.palette.open {
				t.Fatal("clicking the toolbar drag strip opened the command palette")
			}

			// Right-clicking the drag strip still opens the toolbar context menu when a document is open.
			if !tc.emptyDoc {
				tt.RightClickAt(dragX, dragY)
				if !slices.Contains(tt.Menu(), "自定义工具栏…") {
					t.Fatalf("right-clicking toolbar drag strip did not open custom toolbar menu: %v", tt.Menu())
				}
				tt.CloseMenu()
			}

			// Clicking the compact address pill selects the document in the
			// sidebar: a folded sidebar unfolds and the document's row shows.
			tt.Move(addr.X+addr.W/2, dragY)
			if got := tt.Cursor(); got != ui.CursorPointer {
				t.Fatalf("address pill should show pointer cursor, got %v", got)
			}
			tt.ClickAt(addr.X+addr.W/2, dragY)
			if tc.emptyDoc {
				if !a.palette.open {
					t.Fatal("clicking the home address pill did not open the command palette")
				}
				return
			}
			if a.palette.open {
				t.Fatal("clicking the address pill opened the command palette")
			}
			settle(tt)
			if a.folded() {
				t.Fatal("clicking the address pill did not unfold the sidebar")
			}
		})
	}
}
