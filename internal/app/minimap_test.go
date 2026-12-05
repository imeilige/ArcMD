package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestAppearanceDocumentMinimap(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1500, 860)
	settle(tt)
	if a.prefs.Minimap {
		t.Fatal("minimap should default off")
	}
	if _, ok := tt.Find("文档小地图导航"); ok {
		t.Fatal("minimap is visible before it is enabled")
	}

	a.openSettings(tabAppearance)
	tt.Frame()
	scrollSettingsTo(t, tt, "文档小地图")
	if err := tt.Click("文档小地图"); err != nil {
		t.Fatal(err)
	}
	if !a.prefs.Minimap {
		t.Fatal("toggle did not turn the minimap on")
	}
	saved, err := (prefs.Store{Path: a.prefStore.Path}).Load()
	if err != nil || !saved.Minimap {
		t.Fatalf("minimap was not saved: %v %v", saved.Minimap, err)
	}

	a.settingsOpen = false
	settle(tt)
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap is not shown after enabling it")
	}

	a.openSettings(tabAppearance)
	tt.Frame()
	scrollSettingsTo(t, tt, "恢复默认外观")
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.Minimap {
		t.Fatal("reset appearance did not clear the minimap")
	}
}

func TestMinimapPaletteShortcutAndSourceMode(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1500, 860)
	settle(tt)

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	a.palette.query = "显示文档小地图"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.prefs.Minimap {
		t.Fatal("palette command did not enable the minimap")
	}
	saved, err := (prefs.Store{Path: a.prefStore.Path}).Load()
	if err != nil || !saved.Minimap {
		t.Fatalf("palette toggle was not saved: %v %v", saved.Minimap, err)
	}
	settle(tt)

	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	settle(tt)
	if _, ok := tt.Find("文档小地图导航"); ok {
		t.Fatal("source mode should not show the minimap")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	settle(tt)
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap did not return after source mode")
	}

	a.prefs.Keys = map[string]string{"minimap": "Cmd+Alt+Shift+M"}
	a.savePrefs()
	tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyM)
	settle(tt)
	if a.prefs.Minimap {
		t.Fatal("bound shortcut did not toggle the minimap")
	}

	w := &docWindow{doc: a.doc}
	a.windows = append(a.windows, w)
	wt := ui.NewTester(func(c *ui.Context) { a.windowView(c, w) }, 1200, 800)
	wt.Frame()
	wt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyM)
	wt.Frame()
	if !a.prefs.Minimap {
		t.Fatal("detached window did not handle the minimap shortcut")
	}
	if _, ok := wt.Find("文档小地图导航"); !ok {
		t.Fatal("detached window did not render the minimap after shortcut toggle")
	}
}
