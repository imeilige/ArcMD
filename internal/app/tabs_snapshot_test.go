package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

func TestTabsSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render document tabs")
	for _, width := range []int{640, 800, 900, 1240} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			a, tt := newTestApp(t)
			for i := 1; i <= 20; i++ {
				rel := fmt.Sprintf("Folder/Document-%02d.md", i)
				if err := writeNative(root(a), rel, fmt.Sprintf("# Document %02d\n\nBody", i)); err != nil {
					t.Fatal(err)
				}
				a.open(rel)
			}
			a.session(a.state.ActiveSpace().ID).setTabFixed(
				place{space: a.state.ActiveSpace().ID, rel: "Folder/Document-02.md"}, true,
			)
			tt.SetSize(width, 800)
			settle(tt)
			if _, ok := tt.AccessByRole(ui.RoleTabList, "文档标签"); !ok {
				t.Fatal("document tab list not rendered")
			}
			lastTab, ok := tt.AccessByRole(ui.RoleTab, "Document-20.md")
			if !ok {
				t.Fatal("last document tab not rendered")
			}
			newTab, ok := tt.Access("新建标签")
			if !ok || newTab.Bounds.X < lastTab.Bounds.X+lastTab.Bounds.W {
				t.Fatalf("new-tab button is not after the final tab: button=%+v tab=%+v", newTab.Bounds, lastTab.Bounds)
			}
			savePNG(t, filepath.Join(dir, fmt.Sprintf("tabs-%d.png", width)), tt)
			if !a.activateTab(place{space: a.state.ActiveSpace().ID, rel: "Folder/Document-02.md"}) {
				t.Fatal("could not activate the fixed tab for its snapshot")
			}
			tt.Frame()
			savePNG(t, filepath.Join(dir, fmt.Sprintf("tabs-fixed-%d.png", width)), tt)
			var hoverTab ui.AccessInfo
			for _, access := range tt.AccessAll() {
				if access.Role == ui.RoleTab && strings.HasPrefix(access.Name, "Document-03.md") {
					hoverTab = access
					break
				}
			}
			if hoverTab.Role != ui.RoleTab {
				t.Fatal("could not find the tab to hover")
			}
			tt.Move(hoverTab.Bounds.X+hoverTab.Bounds.W/2, hoverTab.Bounds.Y+hoverTab.Bounds.H/2)
			tt.Frame()
			savePNG(t, filepath.Join(dir, fmt.Sprintf("tabs-hover-%d.png", width)), tt)
		})
	}
}

func TestTabsReferenceSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render reference tab states")
	for _, mode := range []string{"light", "dark"} {
		a, tt := newTestApp(t)
		sp := a.state.ActiveSpace()
		if mode == "dark" {
			sp.Theme.Appearance = space.AppearanceDark
			tt.SetDark(true)
		}
		a.session(sp.ID).setTabFixed(place{space: sp.ID, rel: a.doc.rel}, true)
		for _, rel := range []string{"日记/2026-11-19.md", "日记/2026-12-01.md"} {
			if err := writeNative(root(a), rel, "# 日记"); err != nil {
				t.Fatal(err)
			}
			a.open(rel)
		}
		a.activateTab(place{space: sp.ID, rel: "日记/2026-11-19.md"})
		settle(tt)
		current, ok := tt.AccessByRole(ui.RoleTab, "2026-11-19.md")
		if !ok || !current.Selected {
			t.Fatal("active tab missing")
		}
		frame := tt.Image()
		bounds := current.Bounds
		center := int(bounds.X + bounds.W/2)
		base := int(bounds.Y + bounds.H)
		if frame.RGBAAt(center, base-1) != frame.RGBAAt(center, base+1) {
			t.Fatal("active tab is not joined to the toolbar")
		}
		if frame.RGBAAt(center, int(bounds.Y)+2) != frame.RGBAAt(int(bounds.X)-4, int(bounds.Y)+2) {
			t.Fatal("active tab has a rectangular backing above its contour")
		}
		savePNG(t, filepath.Join(dir, "tabs-reference-"+mode+".png"), tt)
	}
}

func TestTabsHomeSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the home tab")
	for _, mode := range []string{"light", "dark"} {
		a, tt := newTestApp(t)
		sp := a.state.ActiveSpace()
		if mode == "dark" {
			sp.Theme.Appearance = space.AppearanceDark
			tt.SetDark(true)
		}
		tt.SetSize(900, 800)
		a.openHomeTab(true)
		settle(tt)
		if home, ok := tt.AccessByRole(ui.RoleTab, "主页"); !ok || !home.Selected {
			t.Fatalf("%s home tab missing: %v", mode, tt.Texts())
		}
		savePNG(t, filepath.Join(dir, "tabs-home-"+mode+".png"), tt)
	}
}
