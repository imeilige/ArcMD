package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func TestCropImageKeepsTheOriginal(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
	os.WriteFile(filepath.Join(root(a), "assets", "photo.png"), buf.Bytes(), 0o644)
	doc := model.New()
	img := model.NewBlock("image", "")
	img.URL = "assets/photo.png"
	doc.Blocks = []*model.Block{model.NewBlock("paragraph", "x"), img}
	text, _ := doc.Encode()
	vault.Write(root(a), "Pic.arcmd", text)
	a.refreshTree()
	a.open("Pic.arcmd")
	tt.Frame()
	a.cropImage(a.doc, img.ID, img.URL, image.Rect(5, 5, 25, 15), false)
	got := a.doc.ed.Doc.Blocks[1].URL
	if got != "assets/photo-裁剪.png" {
		t.Fatal("the picture points at the cut", got)
	}
	f, err := os.Open(filepath.Join(root(a), "assets", "photo-裁剪.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 20 || cfg.Height != 10 {
		t.Fatal("cut size", cfg, err)
	}
	if _, err := os.Stat(filepath.Join(root(a), "assets", "photo.png")); err != nil {
		t.Fatal("the original stays")
	}
	a.doc.ed.Undo()
	if a.doc.ed.Doc.Blocks[1].URL != "assets/photo.png" {
		t.Fatal("undo")
	}
	// Cropping a "-裁剪" copy strips the existing suffix instead of stacking "-裁剪-裁剪.png".
	a.cropImage(a.doc, img.ID, "assets/photo.png", image.Rect(5, 5, 25, 15), false)
	a.cropImage(a.doc, img.ID, a.doc.ed.Doc.Blocks[1].URL, image.Rect(0, 0, 10, 5), false)
	if second := a.doc.ed.Doc.Blocks[1].URL; second != "assets/photo-裁剪-3.png" {
		t.Fatalf("expected stripped crop suffix assets/photo-裁剪-3.png, got %q", second)
	}
}

func TestCropImageOverwriteSingleRefAndFallbackMultiRef(t *testing.T) {
	a, tt := newTestApp(t)
	var trashed []string
	a.trashFile = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	tt.Frame()

	os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	_ = os.WriteFile(filepath.Join(root(a), "assets", "solo.png"), pngBuf.Bytes(), 0o644)

	var jpgBuf bytes.Buffer
	srcJpg := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			srcJpg.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	_ = jpeg.Encode(&jpgBuf, srcJpg, &jpeg.Options{Quality: 90})
	_ = os.WriteFile(filepath.Join(root(a), "assets", "photo.jpg"), jpgBuf.Bytes(), 0o644)

	doc := model.New()
	img1 := model.NewBlock("image", "")
	img1.URL = "assets/solo.png"
	img2 := model.NewBlock("image", "")
	img2.URL = "assets/photo.jpg"
	doc.Blocks = []*model.Block{img1, img2}
	text, _ := doc.Encode()
	vault.Write(root(a), "Solo.arcmd", text)
	a.refreshTree()
	a.open("Solo.arcmd")
	tt.Frame()

	// Single-ref PNG overwrites in place, keeps URL, backs up original into trashbin.
	a.cropImage(a.doc, img1.ID, "assets/solo.png", image.Rect(2, 2, 22, 12), true)
	if a.doc.ed.Doc.Blocks[0].URL != "assets/solo.png" {
		t.Fatalf("expected URL unchanged, got %q", a.doc.ed.Doc.Blocks[0].URL)
	}
	data, err := os.ReadFile(filepath.Join(root(a), "assets", "solo.png"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 20 || cfg.Height != 10 {
		t.Fatalf("overwritten PNG dimensions=%+v err=%v", cfg, err)
	}
	if len(trashed) != 1 {
		t.Fatalf("expected original backed up & trashed once, got %v", trashed)
	}

	// Single-ref JPEG overwrites in place as valid JPEG.
	a.cropImage(a.doc, img2.ID, "assets/photo.jpg", image.Rect(0, 0, 16, 12), true)
	jpgAfter, err := os.ReadFile(filepath.Join(root(a), "assets", "photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	jcfg, jformat, jerr := image.DecodeConfig(bytes.NewReader(jpgAfter))
	if jerr != nil || jformat != "jpeg" || jcfg.Width != 16 || jcfg.Height != 12 {
		t.Fatalf("expected valid 16x12 jpeg, got %+v fmt=%q err=%v", jcfg, jformat, jerr)
	}

	// Multi-ref: another document references assets/solo.png -> overwrite=true safely falls back to copy.
	vault.Write(root(a), "Other.md", "![dup](assets/solo.png)\n")
	a.refreshTree()
	a.cropImage(a.doc, img1.ID, "assets/solo.png", image.Rect(0, 0, 10, 5), true)
	if a.doc.ed.Doc.Blocks[0].URL != "assets/solo-裁剪.png" {
		t.Fatalf("multi-ref overwrite=true should create copy, got %q", a.doc.ed.Doc.Blocks[0].URL)
	}
}
