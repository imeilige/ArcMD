package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSidebarDragResizesPageAndPersists(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 760)
	settle(tt)

	before, ok := tt.Find("文档")
	if !ok {
		t.Fatal("document surface not found")
	}
	splitter, ok := tt.AccessByRole(ui.RoleSplitter, "调整侧边栏宽度")
	if !ok {
		t.Fatal("sidebar splitter not found")
	}
	x, y := splitter.Bounds.X+splitter.Bounds.W/2, float32(300)
	tt.Press(x, y)
	for i := 1; i <= 6; i++ {
		tt.Move(x+float32(i)*10, y)
		tt.Frame()
	}
	tt.Release(x+60, y)
	tt.Advance(slide + 50*time.Millisecond)
	tt.Frame()

	if got := a.prefs.EffectiveSidebarWidth(); got != 290 {
		t.Fatalf("sidebar width = %v; want 290", got)
	}
	saved, err := a.prefStore.Load()
	if err != nil || saved.EffectiveSidebarWidth() != 290 {
		t.Fatalf("saved sidebar width = %v, err=%v", saved.SidebarWidth, err)
	}
	after, ok := tt.Find("文档")
	if !ok || after.X != before.X+60 {
		t.Fatalf("document moved from %v to %v; want +60", before, after)
	}
}

func TestWideScreenFullWidthAndNarrowSidebarClamp(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.SidebarWidth = 360
	a.prefs.Page = "full"

	tt.SetSize(2560, 1440)
	settle(tt)
	if a.sidebarW != 360 {
		t.Fatalf("wide window sidebar = %v; want saved 360", a.sidebarW)
	}
	if body := a.doc.ed.BodyWidth(); body < 1760 {
		t.Fatalf("full-width body on a wide screen = %v; want > 1760", body)
	}

	// A narrow window may shrink the sidebar for this frame, but must always
	// leave the document a usable pane and must not rewrite the saved width.
	tt.SetSize(640, 720)
	settle(tt)
	if a.sidebarW > 320 {
		t.Fatalf("narrow window sidebar = %v; want <= 320", a.sidebarW)
	}
	if got := a.prefs.EffectiveSidebarWidth(); got != 360 {
		t.Fatalf("narrow clamp rewrote saved width to %v", got)
	}
}
