package app

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestImageContextSuiteSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render image context suite")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	hover := func(tt *ui.Tester, label string) {
		if r, ok := tt.Find(label); ok {
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			settle(tt)
		}
	}

	setup := func(t *testing.T) (*App, *ui.Tester) {
		t.Helper()
		a, tt := newTestApp(t)
		a.state.ActiveSpace().SetTheme(space.Theme{Colors: []string{"#5B7CFA", "#7FA287"}, Appearance: space.AppearanceLight, Intensity: 0.65})
		tt.SetSize(1120, 740)

		hero := makeBookSnapshotPNG(t, 440, 220, color.RGBA{37, 99, 235, 255}, color.RGBA{239, 246, 255, 255}, color.RGBA{96, 165, 250, 255})
		badge := makeBookSnapshotPNG(t, 56, 24, color.RGBA{16, 138, 92, 255}, color.RGBA{236, 253, 245, 255}, color.RGBA{52, 211, 153, 255})
		orphan1 := makeBookSnapshotPNG(t, 120, 80, color.RGBA{180, 83, 9, 255}, color.RGBA{255, 251, 235, 255}, color.RGBA{245, 158, 11, 255})
		_ = os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
		_ = os.MkdirAll(filepath.Join(root(a), "Showcase.assets"), 0o755)
		_ = os.WriteFile(filepath.Join(root(a), "assets", "hero-card.png"), hero, 0o644)
		_ = os.WriteFile(filepath.Join(root(a), "assets", "inline-badge.png"), badge, 0o644)
		_ = os.WriteFile(filepath.Join(root(a), "assets", "old-draft-shot.png"), orphan1, 0o644)
		_ = os.WriteFile(filepath.Join(root(a), "Showcase.assets", "unused-banner.png"), orphan1, 0o644)

		md := "# 图片右键功能演示\n\n行内图标 ![Build](assets/inline-badge.png) 可直接右键调整大小、复制或替换。\n\n![展示卡片](assets/hero-card.png)\n"
		if err := vault.Write(root(a), "Showcase.md", md); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("Showcase.md")
		focusDocument(a, tt)
		settle(tt)
		return a, tt
	}

	saveShot := func(t *testing.T, tt *ui.Tester, name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("block-image-menu", func(t *testing.T) {
		_, tt := setup(t)
		r, ok := tt.Find("查看图片：hero-card.png")
		if !ok {
			t.Fatal("missing block image")
		}
		tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
		settle(tt)
		hover(tt, "旋转与翻转")
		hover(tt, "顺时针旋转 90°")
		saveShot(t, tt, "block-image-menu.png")
	})

	t.Run("inline-image-menu", func(t *testing.T) {
		a, tt := setup(t)
		docB, ok := tt.Find("文档")
		if !ok {
			t.Fatal("missing 文档")
		}
		leaves := a.doc.ed.Doc.Leaves()
		if len(leaves) >= 2 {
			at := leaves[1].Start + ui.UTF16Len("行内图标 ")
			rect, _, ok := a.doc.ed.BoundsForRange(ui.TextInputRange{Start: at, End: at + 1})
			if !ok {
				t.Fatal("missing bounds for inline image")
			}
			ix := docB.X + rect.X + rect.W/2
			iy := docB.Y + rect.Y + rect.H/2
			tt.Move(ix, iy)
			settle(tt)
			tt.RightClickAt(ix, iy)
			settle(tt)
			hover(tt, "调整大小")
			hover(tt, "宽 120px")
		}
		saveShot(t, tt, "inline-image-menu.png")
	})

	t.Run("crop-overwrite-dialog", func(t *testing.T) {
		a, tt := setup(t)
		var imgID string
		for _, b := range a.doc.ed.Doc.Blocks {
			if b.Kind == "image" {
				imgID = b.ID
				break
			}
		}
		if imgID == "" || !a.doc.ed.OpenCropper(imgID) {
			t.Fatal("OpenCropper failed")
		}
		settle(tt)
		if corner, ok := tt.Find("调整裁剪框"); ok {
			tt.Press(corner.X+7, corner.Y+7)
			tt.Move(corner.X+67, corner.Y+42)
			tt.Release(corner.X+67, corner.Y+42)
			settle(tt)
		}
		saveShot(t, tt, "crop-overwrite-dialog.png")
	})

	t.Run("unused-attachments-modal", func(t *testing.T) {
		a, tt := setup(t)
		a.openAttachmentCleanup(a.state.ActiveSpace())
		settle(tt)
		saveShot(t, tt, "unused-attachments-modal.png")
	})
}
