package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestSidebarDoubleClickDoesNotRename(t *testing.T) {
	for _, name := range []string{"Journal", "Ideas"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			sp := a.state.ActiveSpace()
			for click := 1; click <= 2; click++ {
				if err := tt.Click(name); err != nil {
					t.Fatal(err)
				}
				if a.renaming != "" || tt.Focused("名称") {
					t.Fatalf("click %d started renaming %q", click, a.renaming)
				}
				if name == "Journal" {
					if sp.IsExpanded("Journal") != (click == 2) {
						t.Fatalf("click %d did not toggle the folder", click)
					}
				} else if a.doc == nil || a.doc.rel != "Journal/Ideas.md" {
					t.Fatalf("click %d did not open the document", click)
				}
			}
			// Renaming remains an explicit action in the row's menu.
			if err := tt.RightClick(name); err != nil {
				t.Fatal(err)
			}
			if err := uitest.ChooseMenuItem(tt, "重命名…"); err != nil {
				t.Fatal(err)
			}
			if a.renaming == "" || !tt.Focused("名称") {
				t.Fatal("the context menu did not focus the rename field")
			}
		})
	}
}

func TestSidebarRenameTextContrastOnSelectedRow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		t.Run(mode, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetDark(dark)
			if err := tt.Click("Ideas"); err != nil {
				t.Fatal(err)
			}
			// Ideas is now the active, highlighted row (Selected=true).
			if err := tt.RightClick("Ideas"); err != nil {
				t.Fatal(err)
			}
			if err := uitest.ChooseMenuItem(tt, "重命名…"); err != nil {
				t.Fatal(err)
			}
			if a.renaming == "" {
				t.Fatal("expected Ideas to enter rename state")
			}
			// Hide blinking caret at phase=blink so only glyph ink is sampled on the left half.
			tt.Advance(600 * time.Millisecond)
			tt.Frame()

			field, ok := tt.Find("名称")
			if !ok || field.W < 40 || field.H < 16 {
				t.Fatalf("rename field bounds invalid: %+v, ok=%v", field, ok)
			}
			img := tt.Image()
			bounds := img.Bounds()
			scaleX := float32(bounds.Dx()) / 1200
			scaleY := float32(bounds.Dy()) / 760
			// Sample interior of the input box where "Ideas" glyphs sit (excluding border & caret).
			x0 := bounds.Min.X + int((field.X+5)*scaleX)
			x1 := bounds.Min.X + int((field.X+42)*scaleX)
			y0 := bounds.Min.Y + int((field.Y+4)*scaleY)
			y1 := bounds.Min.Y + int((field.Y+field.H-4)*scaleY)

			minLum, maxLum := 255.0, 0.0
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, b, _ := img.At(x, y).RGBA()
					lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257.0
					if lum < minLum {
						minLum = lum
					}
					if lum > maxLum {
						maxLum = lum
					}
				}
			}
			// Before the fix, Selected(true) set TextColor(AccentText=#ffffff) on the row,
			// drawing white text on a ~#f4f4f5 surface (maxLum-minLum < 15).
			if maxLum-minLum < 90 {
				t.Fatalf("%s rename field lacks readable text contrast: minLum=%.1f maxLum=%.1f", mode, minLum, maxLum)
			}
		})
	}
}

func TestSidebarDefaultWidth(t *testing.T) {
	_, tt := newTestApp(t)
	tt.Frame()
	home, ok := tt.Find("空间书桌")
	if !ok || home.X != 230 {
		t.Fatalf("default sidebar: home %+v", home)
	}
	if !tt.HasText("Journal") {
		t.Fatal("the sidebar is not docked")
	}
}

func TestSidebarRenameAndModal(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if err := tt.RightClick("Ideas"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := uitest.ChooseMenuItem(tt, "重命名…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.renaming == "" || !tt.Focused("名称") {
		t.Fatalf("rename lost its focus: renaming=%q", a.renaming)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if a.renaming != "" {
		t.Fatal("canceling rename did not clear it")
	}
	tt.Key(ui.Cmd, ui.KeyP)
	if !a.palette.open {
		t.Fatal("the command bar did not open")
	}
}

func TestSpaceSwitchKeepsSidebar(t *testing.T) {
	a, tt := newTestApp(t)
	a.state.Favorites = nil // a favorite would stay open across the switch
	first := a.state.ActiveSpace()
	work := a.state.Add("Work", t.TempDir())
	a.modelChanged()
	tt.Frame()
	if err := tt.Click("切换到 Work"); err != nil {
		t.Fatal(err)
	}
	if a.state.ActiveSpace() != work || a.doc != nil {
		t.Fatal("space switch showed another space's document")
	}
	if err := tt.Click("切换到 Personal"); err != nil {
		t.Fatal(err)
	}
	if a.state.ActiveSpace() != first || a.doc.rel != "Welcome.md" {
		t.Fatal("switching back did not restore Personal")
	}
	if !tt.HasText("Journal") {
		t.Fatal("the sidebar left while switching spaces")
	}
}

func TestSpaceBarOverflowAndKeyboard(t *testing.T) {
	a, tt := newTestApp(t)
	for i := 1; i < 12; i++ {
		a.state.Add(fmt.Sprintf("Space %d", i), t.TempDir())
	}
	tt.Resize(640, 420)
	for _, label := range []string{"新建空间", "资料库"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > sidebarWidth {
			t.Fatalf("%s overflowed the sidebar: %+v", label, r)
		}
	}
	if err := tt.Click("切换到 Personal"); err != nil {
		t.Fatal(err)
	}
	// The active icon opens its picker. Dismissing it must return the
	// keyboard to the space bar, including its overflow navigation.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if a.state.ActiveSpace().Name != "Space 11" || a.spaceScroll.X() == 0 {
		t.Fatalf("keyboard could not reach the last space: %s, scroll %v", a.state.ActiveSpace().Name, a.spaceScroll.X())
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.state.ActiveSpace().Name != "Personal" || a.spaceScroll.X() != 0 {
		t.Fatal("switching with a shortcut did not reveal the active space")
	}
}

func TestSpaceRestoresEditorAndTreeScroll(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	work := a.state.Add("Work", t.TempDir())
	for i := 0; i < 35; i++ {
		if err := vault.Write(first.Root, fmt.Sprintf("Note %02d.md", i), "# Note\n"); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshTree()
	tt.Frame()
	tt.Scroll(ui.Point{X: 120, Y: 400}, 0, 350)
	tt.Advance(time.Second)
	scrolled := a.session(first.ID).tree.Y()
	if scrolled == 0 {
		t.Fatal("test did not scroll the file tree")
	}
	original := a.doc
	original.ed.ReplaceText(nil, "Saved ")
	original.ed.SetSelection(2, 5)
	tt.Key(ui.Cmd, ui.Key2)
	if a.state.ActiveSpace() != work || original.dirty() {
		t.Fatal("leaving the space did not save the edited document")
	}
	tt.Key(ui.Cmd, ui.Key1)
	anchor, caret := a.doc.ed.Positions()
	if a.doc != original || !a.doc.ed.CanUndo() || anchor != 2 || caret != 5 {
		t.Fatal("space switch discarded the editor's undo or selection")
	}
	if a.session(first.ID).tree.Y() != scrolled {
		t.Fatal("space switch discarded the file tree's scroll position")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	source := a.doc.ed
	tt.Key(ui.Cmd, ui.Key2)
	tt.Key(ui.Cmd, ui.Key1)
	if !a.doc.source || a.doc.ed != source {
		t.Fatal("space switch discarded source mode")
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(time.Second)
	tt.MoveTo(ui.Point{X: 3, Y: 400})
	tt.Advance(time.Second)
	if a.session(first.ID).tree.Y() != scrolled {
		t.Fatal("floating sidebar discarded the file tree's scroll position")
	}
}

func TestSpaceRestoreUsesChangedFile(t *testing.T) {
	a, tt := newTestApp(t)
	a.state.Favorites = nil // a favorite would stay open across the switch
	first := a.state.ActiveSpace()
	a.state.Add("Work", t.TempDir())
	original := a.doc
	tt.Key(ui.Cmd, ui.Key2)
	changed := "# Changed externally\n"
	if err := vault.Write(first.Root, "Welcome.md", changed); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.doc == original || a.doc.diskText != changed || a.doc.dirty() {
		t.Fatal("restored a stale editor over an externally changed file")
	}
	tt.Key(ui.Cmd, ui.Key2)
	if err := os.Remove(filepath.Join(first.Root, "Welcome.md")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.doc != nil || first.LastOpen != "" {
		t.Fatal("restored an externally deleted document")
	}
}

func TestSpaceKeepsCollapsedFolders(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	a.state.Add("Work", t.TempDir())
	if err := tt.Click("Ideas"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Journal"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.Key2)
	tt.Key(ui.Cmd, ui.Key1)
	if a.doc.rel != "Journal/Ideas.md" || first.IsExpanded("Journal") {
		t.Fatal("restoring the last document changed the space's collapsed folders")
	}
}

func TestSpaceSwitchStopsOnSaveFailure(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	a.state.Add("Work", t.TempDir())
	original, originalRoot, at := a.doc, first.Root, a.at
	original.ed.ReplaceText(nil, "Unsaved ")
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("blocks directory creation"), 0o600); err != nil {
		t.Fatal(err)
	}
	first.Root = filepath.Join(blocker, "space")
	tt.Key(ui.Cmd, ui.Key2)
	if a.state.ActiveSpace() != first || a.doc != original || !a.doc.dirty() || a.at != at || a.doc.saveErr == nil {
		t.Fatal("failed save discarded the document or changed the space")
	}
	first.Root = originalRoot
	tt.Key(ui.Cmd, ui.Key2)
	tt.Key(ui.Cmd, ui.Key1)
	if a.doc != original || a.doc.dirty() || a.doc.saveErr != nil {
		t.Fatal("retry did not save and restore the original editor")
	}
}

func TestSidebarHeaderNewAndDensitySetting(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	for i := 0; i < 30; i++ {
		if err := vault.Write(sp.Root, fmt.Sprintf("Doc %02d.md", i), "# Doc\n"); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshTree()
	settle(tt)

	// The single dashed "+ 新建" row sits in the sidebar (sticky when overflowing),
	// and the space header no longer holds a duplicate "+" button.
	if _, ok := tt.Find("快速新建"); ok {
		t.Fatal("unexpected quick-new '+' button in space header")
	}
	if _, ok := tt.Find("空间菜单"); !ok {
		t.Fatal("space menu button missing")
	}
	addRect, ok := tt.Find("新建")
	if !ok || addRect.W <= 0 || addRect.H != 32 {
		t.Fatalf("sidebar 新建 row missing or unexpected size: %+v", addRect)
	}
	if err := tt.Click("新建"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.newModal.open {
		t.Fatal("clicking sidebar 新建 row did not open the new modal")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	rowHeightOf := func(name string) float32 {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("row %q not found", name)
		}
		return r.H
	}
	if got := rowHeightOf("Journal"); got != 32 {
		t.Fatalf("default sidebar row height = %v, want 32", got)
	}

	// Switch sidebar row height in Settings -> Appearance.
	a.openSettings(tabAppearance)
	tt.Frame()
	scrollSettingsTo(t, tt, "紧凑")
	if err := tt.Click("紧凑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.SidebarDensity != "compact" || rowHeightOf("Journal") != 28 {
		t.Fatalf("compact density: pref=%q height=%v", a.prefs.SidebarDensity, rowHeightOf("Journal"))
	}
	scrollSettingsTo(t, tt, "舒适")
	if err := tt.Click("舒适"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.SidebarDensity != "comfortable" || rowHeightOf("Journal") != 40 {
		t.Fatalf("comfortable density: pref=%q height=%v", a.prefs.SidebarDensity, rowHeightOf("Journal"))
	}
	scrollSettingsTo(t, tt, "恢复默认外观")
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.SidebarDensity != "" || rowHeightOf("Journal") != 32 {
		t.Fatalf("reset appearance: pref=%q height=%v", a.prefs.SidebarDensity, rowHeightOf("Journal"))
	}
}

func TestSidebarNewDocStickyOnOverflow(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1200, 760)
	sp := a.state.ActiveSpace()
	tt.Frame()
	sess := a.session(sp.ID)
	if sess.stickyNewDoc {
		t.Fatalf("expected inline new-doc slot when list fits (MaxY=%v)", sess.tree.MaxY())
	}
	inlineRect, ok := tt.Find("新建")
	if !ok {
		t.Fatal("inline 新建 row missing")
	}
	journalRect, ok := tt.Find("Journal")
	if !ok {
		t.Fatal("Journal row missing")
	}
	if inlineRect.Y <= journalRect.Y {
		t.Fatalf("inline 新建 (%+v) should sit below Journal (%+v)", inlineRect, journalRect)
	}

	for i := 0; i < 35; i++ {
		name := fmt.Sprintf("Doc-%02d.md", i)
		if err := os.WriteFile(filepath.Join(sp.Root, name), []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshTree()
	for range 4 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}

	if !sess.stickyNewDoc {
		t.Fatalf("expected stickyNewDoc=true when list overflows (MaxY=%v)", sess.tree.MaxY())
	}
	newRect1, ok := tt.Find("新建")
	if !ok {
		t.Fatal("sticky 新建 row missing")
	}
	sess.tree.SetY(200)
	tt.Frame()
	if !sess.stickyNewDoc {
		t.Fatalf("stickyNewDoc oscillated off after scrolling (MaxY=%v)", sess.tree.MaxY())
	}
	newRect2, ok := tt.Find("新建")
	if !ok {
		t.Fatal("sticky 新建 row missing after scroll")
	}
	if newRect1.Y != newRect2.Y {
		t.Fatalf("sticky 新建 moved on scroll: before=%+v after=%+v", newRect1, newRect2)
	}
	if newRect2.Y+newRect2.H > 760 {
		t.Fatalf("sticky 新建 overflowed viewport: %+v", newRect2)
	}
}

func TestSidebarClickedRowSelectionBackgroundAndNoFocusRing(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetDark(dark)
			tt.Frame()

			// Sample chrome background just outside all 4 edges of the painted pill fr (Ideas is at depth 1 -> inset = rowIndent).
			ideasInfo, ok := tt.AccessByRole(ui.RoleTreeItem, "Ideas")
			if !ok {
				t.Fatalf("missing Ideas tree item, access=%v", tt.AccessAll())
			}
			inset := float32(rowIndent)
			insetY := a.sidebarRowInsetY()
			frX := ideasInfo.Bounds.X + inset
			frY := ideasInfo.Bounds.Y + insetY
			frW := ideasInfo.Bounds.W - inset
			frH := ideasInfo.Bounds.H - 2*insetY
			samplePts := []struct {
				name  string
				x, y  int
				limit int
			}{
				{"top", int(frX + frW/2), int(frY - 1), 12},
				{"bottom", int(frX + frW/2), int(frY + frH + 1), 30},
				{"left", int(frX - 1), int(frY + frH/2), 12},
				{"right", int(frX + frW + 1), int(frY + frH/2), 12},
			}
			imgBefore := tt.Image()
			beforeCols := make([]colorRGBA, len(samplePts))
			for i, pt := range samplePts {
				c := imgBefore.RGBAAt(pt.x, pt.y)
				beforeCols[i] = colorRGBA{c.R, c.G, c.B, c.A}
			}

			// Click Ideas so it becomes the selected document and gains keyboard focus for shortcuts.
			tt.ClickAt(ui.Point{X: ideasInfo.Bounds.X + ideasInfo.Bounds.W/2, Y: ideasInfo.Bounds.Y + ideasInfo.Bounds.H/2})
			tt.Advance(260 * time.Millisecond)
			tt.Frame()

			if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
				savePNG(t, filepath.Join(dir, "clicked-sidebar-row-"+name+".png"), tt)
			}

			if a.doc == nil || a.doc.rel != "Journal/Ideas.md" {
				t.Fatalf("expected Ideas opened, got %+v", a.doc)
			}
			ideasAfter, ok := tt.AccessByRole(ui.RoleTreeItem, "Ideas")
			if !ok || !ideasAfter.Focused || !ideasAfter.Selected {
				t.Fatalf("expected Ideas focused & selected after click, got %+v (ok=%v)", ideasAfter, ok)
			}
			if a.sidebarClickFocusEl == (ui.Element{}) {
				t.Fatal("expected sidebarClickFocusEl to stay bound to the newly mounted row")
			}

			// Clicking must keep Cmd+C shortcut active without painting a FocusRing border around fr.
			imgAfter := tt.Image()
			for i, pt := range samplePts {
				ringPixel := imgAfter.RGBAAt(pt.x, pt.y)
				before := beforeCols[i]
				diff := absDiffU8(ringPixel.R, before.R) + absDiffU8(ringPixel.G, before.G) + absDiffU8(ringPixel.B, before.B)
				if diff > pt.limit {
					t.Fatalf("unexpected focus border pixel at %s (%d,%d): before=%+v after=%+v (diff=%d > %d)", pt.name, pt.x, pt.y, before, ringPixel, diff, pt.limit)
				}
			}

			fillPixel := imgAfter.RGBAAt(int(ideasAfter.Bounds.X+ideasAfter.Bounds.W-20), int(ideasAfter.Bounds.Y+ideasAfter.Bounds.H/2))
			fillLum := int(fillPixel.R) + int(fillPixel.G) + int(fillPixel.B)
			if dark && fillLum > 240 {
				t.Fatalf("expected dark-mode glass fill on selected row, got bright pixel %+v (lum=%d)", fillPixel, fillLum)
			}
			if !dark && fillLum < 450 {
				t.Fatalf("expected light-mode glass fill on selected row, got dark pixel %+v (lum=%d)", fillPixel, fillLum)
			}

			// Cmd+C should still copy from the focused clicked row.
			tt.Key(ui.Cmd, ui.KeyC)
			tt.Frame()

			// Keyboard Tab clears click-focus suppression so keyboard navigation still shows FocusRing.
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			if a.sidebarClickFocusEl != (ui.Element{}) {
				t.Fatal("expected Tab to move focus off clicked row and clear sidebarClickFocusEl")
			}
		})
	}
}

type colorRGBA struct{ R, G, B, A uint8 }

func TestSidebarThemeSwitchUpdatesSelectedRowAndFavoriteTile(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetDark(false)
	tt.Frame()

	// Select Welcome (which is in Favorites) and switch to Ideas after expanding Journal.
	favInfo, ok := tt.AccessByRole(ui.RoleButton, "Welcome")
	if !ok {
		t.Fatalf("missing Welcome favorite tile, access=%v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: favInfo.Bounds.X + favInfo.Bounds.W/2, Y: favInfo.Bounds.Y + favInfo.Bounds.H/2})
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	// Verify favorite tile is bright in light mode and darkens when SetDark(true) runs.
	imgLight := tt.Image()
	favSampleX := int(favInfo.Bounds.X + favInfo.Bounds.W - 10)
	favSampleY := int(favInfo.Bounds.Y + 10)
	favLight := imgLight.RGBAAt(favSampleX, favSampleY)
	if lum := int(favLight.R) + int(favLight.G) + int(favLight.B); lum < 450 {
		t.Fatalf("expected light favorite tile fill, got %+v (lum=%d)", favLight, lum)
	}

	if err := tt.Click("Ideas"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	_ = a

	ideasInfo, ok := tt.AccessByRole(ui.RoleTreeItem, "Ideas")
	if !ok {
		t.Fatal("missing Ideas tree item")
	}
	rowSampleX := int(ideasInfo.Bounds.X + ideasInfo.Bounds.W - 20)
	rowSampleY := int(ideasInfo.Bounds.Y + ideasInfo.Bounds.H/2)
	rowLight := tt.Image().RGBAAt(rowSampleX, rowSampleY)
	if lum := int(rowLight.R) + int(rowLight.G) + int(rowLight.B); lum < 450 {
		t.Fatalf("expected light selected row fill, got %+v (lum=%d)", rowLight, lum)
	}

	tt.SetDark(true)
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	imgDark := tt.Image()
	favDark := imgDark.RGBAAt(favSampleX, favSampleY)
	rowDark := imgDark.RGBAAt(rowSampleX, rowSampleY)
	if lum := int(favDark.R) + int(favDark.G) + int(favDark.B); lum > 240 {
		t.Fatalf("favorite tile stayed light after SetDark(true): %+v (lum=%d)", favDark, lum)
	}
	if lum := int(rowDark.R) + int(rowDark.G) + int(rowDark.B); lum > 240 {
		t.Fatalf("selected sidebar row stayed light after SetDark(true): %+v (lum=%d)", rowDark, lum)
	}
}

func TestToolbarThemeSwitchUpdatesActiveButtonFill(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetDark(false)
	tt.Frame()

	a.openSpaceHome()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	homeBtn, ok := tt.AccessByRole(ui.RoleButton, "空间书桌")
	if !ok {
		t.Fatalf("missing Space Home toolbar button, access=%v", tt.AccessAll())
	}
	sampleX := int(homeBtn.Bounds.X + 3)
	sampleY := int(homeBtn.Bounds.Y + 3)
	lightPix := tt.Image().RGBAAt(sampleX, sampleY)
	if lum := int(lightPix.R) + int(lightPix.G) + int(lightPix.B); lum < 450 {
		t.Fatalf("expected light glass fill on active Space Home toolbar button, got %+v (lum=%d)", lightPix, lum)
	}

	tt.SetDark(true)
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	darkPix := tt.Image().RGBAAt(sampleX, sampleY)
	if lum := int(darkPix.R) + int(darkPix.G) + int(darkPix.B); lum > 240 {
		t.Fatalf("toolbar Space Home button stayed light after SetDark(true): %+v (lum=%d)", darkPix, lum)
	}
}

func TestSlashMenuLightSpaceOnDarkSystemUsesLightGlass(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetDark(true)
	sp := a.state.ActiveSpace()
	th := space.ThemeOf(sp)
	th.Appearance = space.AppearanceLight
	sp.Theme = &th
	a.saveState()
	a.modelChanged()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	// New document gives an empty white paragraph where "/" triggers slashMenu via DynamicOn.
	a.newDoc("")
	tt.Frame()
	if a.doc == nil || a.doc.ed == nil {
		t.Fatal("expected active editor after newDoc")
	}
	a.doc.ed.Focus()
	tt.Type("/")
	tt.Advance(260 * time.Millisecond)
	tt.Frame()

	if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
		savePNG(t, filepath.Join(dir, "slash-menu-dark-os-light-space.png"), tt)
	}

	rowRect, ok := tt.Find("表格")
	if !ok {
		t.Fatalf("expected slash menu item 表格, texts=%v", tt.Texts())
	}
	// Sample empty menu panel background to the right of the non-selected "折叠块" row (just below 表格)
	// so we inspect clean panel glass rather than any active highlight pill or text glyphs.
	foldRect, ok := tt.Find("折叠块")
	if !ok {
		t.Fatalf("expected slash menu item 折叠块, texts=%v", tt.Texts())
	}
	px := int(foldRect.X + foldRect.W + 40)
	py := int(foldRect.Y + foldRect.H/2)
	bg := tt.Image().RGBAAt(px, py)
	if bg.R < 235 || bg.G < 235 || bg.B < 235 {
		t.Fatalf("expected bright white light glass on slash menu under dark OS + light space, got %+v at (%d,%d) (row=%+v fold=%+v)", bg, px, py, rowRect, foldRect)
	}
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
