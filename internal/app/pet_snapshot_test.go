package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestPetSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render beaver pet snapshots")

	cases := []struct {
		name  string
		dark  bool
		setup func(a *App, tt *ui.Tester)
		check func(t *testing.T, a *App)
	}{
		{
			name: "pet-light-idle",
			dark: false,
			setup: func(a *App, tt *ui.Tester) {
				tt.Advance(200 * time.Millisecond)
			},
		},
		{
			name: "pet-light-yarn",
			dark: false,
			setup: func(a *App, tt *ui.Tester) {
				for range petStartActKeys {
					a.petOnActivity(editor.ActivityType)
					tt.Advance(30 * time.Millisecond)
				}
				tt.Advance(petYarnIntroDur + 1020*time.Millisecond)
			},
		},
		{
			name: "pet-dark-stroll",
			dark: true,
			setup: func(a *App, tt *ui.Tester) {
				for range petStartActKeys {
					a.petOnActivity(editor.ActivityType)
				}
				tt.Advance(petYarnDur)
				a.petOnActivity(editor.ActivityType)
				tt.Advance(petRestDur)
				a.petOnActivity(editor.ActivityType)
				tt.Advance(petStrollStandDur + 1000*time.Millisecond)
			},
		},
		{
			name: "pet-dark-sleep",
			dark: true,
			setup: func(a *App, tt *ui.Tester) {
				tt.Advance(36*time.Second + 800*time.Millisecond)
			},
			check: func(t *testing.T, a *App) {
				if c := a.pet.animation.shown.cell; c != petCellSleep1 && c != petCellSleep2 {
					t.Fatalf("expected curled sleep cell (%d or %d), got %d", petCellSleep1, petCellSleep2, c)
				}
			},
		},
		{
			name: "pet-light-poke",
			dark: false,
			setup: func(a *App, tt *ui.Tester) {
				a.petPoke(a.petNow())
				tt.Advance(180 * time.Millisecond)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newPetTestApp(t)
			if err := vault.Write(root(a), "PetDemo.md", "# 写作伴侣\n\n小海狸安静地坐在页面右下角，写作久了会坐在地上乖乖玩一会儿毛线球、或者慢慢溜达一圈。\n"); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.open("PetDemo.md")
			tt.SetSize(960, 640)
			if tc.dark {
				tt.SetDark(true)
			}
			focusDocument(a, tt)
			tc.setup(a, tt)
			tt.Frame()
			if tc.check != nil {
				tc.check(t, a)
			}
			savePNG(t, filepath.Join(dir, tc.name+".png"), tt)
		})
	}
}
