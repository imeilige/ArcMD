package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

// TestUnifiedPopupSnapshot renders the menus and dialogs of issue #140 side
// by side so their surfaces, highlights and buttons can be compared.
func TestUnifiedPopupSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the unified menus and dialogs")
	hover := func(tt *ui.Tester, label string) {
		if r, ok := tt.Find(label); ok {
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			settle(tt)
		}
	}
	for _, tc := range []struct {
		name string
		dark bool
		open func(t *testing.T, a *App, tt *ui.Tester)
	}{
		{"format-menu", false, func(t *testing.T, a *App, tt *ui.Tester) {
			if err := tt.Click("更多格式"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			hover(tt, "手绘标注")
			hover(tt, "荧光笔")
		}},
		{"format-menu-dark", true, func(t *testing.T, a *App, tt *ui.Tester) {
			if err := tt.Click("更多格式"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			hover(tt, "段落")
		}},
		{"more-menu", false, func(t *testing.T, a *App, tt *ui.Tester) {
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			hover(tt, "导出")
			hover(tt, "导出 PDF")
		}},
		{"more-menu-dark", true, func(t *testing.T, a *App, tt *ui.Tester) {
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			hover(tt, "版本历史…")
		}},
		{"sidebar-menu", false, func(t *testing.T, a *App, tt *ui.Tester) {
			if err := tt.RightClick("Ideas"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			hover(tt, "重命名…")
		}},
		{"custom-toolbar", false, func(t *testing.T, a *App, tt *ui.Tester) {
			a.openCustomToolbar()
			settle(tt)
		}},
		{"settings-appearance", false, func(t *testing.T, a *App, tt *ui.Tester) {
			a.openSettings(tabAppearance)
			settle(tt)
			scrollSettingsTo(t, tt, "自定义工具栏…")
		}},
		{"settings-spaces", false, func(t *testing.T, a *App, tt *ui.Tester) {
			a.openSettings(tabSpaces)
			settle(tt)
		}},
		{"image-export", false, func(t *testing.T, a *App, tt *ui.Tester) {
			a.openLongImageExport()
			settle(tt)
		}},
		{"palette", false, func(t *testing.T, a *App, tt *ui.Tester) {
			a.openPalette()
			settle(tt)
		}},
		{"body-menu", false, func(t *testing.T, a *App, tt *ui.Tester) {
			focusDocument(a, tt)
			r, ok := tt.Find("文档")
			if !ok {
				t.Fatal("missing 文档")
			}
			tt.RightClickAt(r.X+r.W/2, r.Y+200)
			settle(tt)
			hover(tt, "粘贴")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			a.state.ActiveSpace().SetTheme(space.Theme{Colors: []string{"#7FA287"}, Appearance: space.AppearanceAuto, Intensity: 0.6})
			tt.SetSize(1120, 760)
			if tc.dark {
				tt.SetDark(true)
			}
			settle(tt)
			tc.open(t, a, tt)
			f, err := os.Create(filepath.Join(dir, "issue140-"+tc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
