package app

import (
	"image"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

// near reports whether two colors differ by at most tol in every channel.
func near(a, b ui.Color, tol int) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= tol && int(y)-int(x) <= tol }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

func pixelAt(img image.Image, x, y float32) ui.Color {
	r, g, b, a := img.At(int(x), int(y)).RGBA()
	return ui.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

// Issue #140: the format menu, the "⋯" menu and the sidebar's menu
// highlight their rows in one color, the space's accent, and the main
// button of a dialog is that color too.
func TestMenusAndDialogsShareSpaceAccent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a, tt := newTestApp(t)
		a.state.ActiveSpace().SetTheme(space.Theme{Colors: []string{"#7FA287"}, Appearance: space.AppearanceAuto, Intensity: 0.6})
		tt.SetSize(1120, 760)
		tt.SetDark(dark)
		settle(tt)
		want := accentFill(a.look)

		highlight := func(open func() error, row string) ui.Color {
			t.Helper()
			if err := open(); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			r, ok := tt.Find(row)
			if !ok {
				t.Fatalf("dark=%v: missing row %q", dark, row)
			}
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			settle(tt)
			// Sample the row's own highlight just inside its right end,
			// clear of its icon, label and shortcut.
			r, _ = tt.Find(row)
			got := pixelAt(tt.Image(), r.X+r.W-4, r.Y+r.H/2)
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			return got
		}
		for _, tc := range []struct {
			name, row string
			open      func() error
		}{
			{"format menu", "段落", func() error { return tt.Click("更多格式") }},
			{"more menu", "打印…", func() error { return tt.Click("更多") }},
			{"sidebar menu", "重命名…", func() error { return tt.RightClick("Ideas") }},
		} {
			if got := highlight(tc.open, tc.row); !near(got, want, 6) {
				t.Errorf("dark=%v: %s highlight = %v, want the space's accent %v", dark, tc.name, got, want)
			}
		}

		a.openCustomToolbar()
		settle(tt)
		done, ok := tt.Find("完成")
		if !ok {
			t.Fatalf("dark=%v: custom toolbar has no 完成 button", dark)
		}
		// The primary face runs from the accent lightened at its top to the
		// accent at its foot.
		if got := pixelAt(tt.Image(), done.X+4, done.Y+done.H-4); !near(got, want, 14) {
			t.Errorf("dark=%v: 完成 button = %v, want the space's accent %v", dark, got, want)
		}
	}
}
