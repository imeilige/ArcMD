package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/transfer"
)

func makeActionTestPNG(t *testing.T, w, h int, col color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageContextHostActionsCopySaveOpenDownloadAndTrash(t *testing.T) {
	a, tt := newTestApp(t)
	var trashed []string
	a.trashFile = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	tt.Frame()

	pngData := makeActionTestPNG(t, 24, 16, color.RGBA{R: 15, G: 110, B: 210, A: 255})
	svgData := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="16" viewBox="0 0 32 16"><rect width="32" height="16" fill="#16a34a"/></svg>`)
	os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(root(a), "assets", "local.png"), pngData, 0o644)
	_ = os.WriteFile(filepath.Join(root(a), "assets", "badge.svg"), svgData, 0o644)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngData)
	}))
	defer srv.Close()
	a.pluginsUI.httpClient = srv.Client()
	remoteURL := srv.URL + "/hero.png"

	md := "![Local](assets/local.png)\n\nInline ![Badge](assets/badge.svg) end\n\n![Remote](" + remoteURL + ")\n"
	vault.Write(root(a), "Actions.md", md)
	a.refreshTree()
	a.open("Actions.md")
	tt.Frame()

	// 1. Copy local PNG and local SVG to clipboard as PNG pixels.
	a.copyImageToClipboard(a.doc, "assets/local.png")
	clipBytes, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil || !bytes.HasPrefix(clipBytes, []byte("\x89PNG")) {
		t.Fatalf("copy PNG clipboard failed: err=%v len=%d", err, len(clipBytes))
	}
	a.copyImageToClipboard(a.doc, "assets/badge.svg")
	svgClip, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil {
		t.Fatalf("copy SVG clipboard failed: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(svgClip))
	if err != nil || cfg.Width != 32 || cfg.Height != 16 {
		t.Fatalf("rasterized SVG clipboard dims=%+v err=%v", cfg, err)
	}

	// 2. Save As writes exact file bytes.
	saveDst := filepath.Join(t.TempDir(), "exported.png")
	a.saveImageDialog = func(defaultName string, done func(string)) {
		if defaultName != "local.png" {
			t.Fatalf("expected defaultName local.png, got %q", defaultName)
		}
		done(saveDst)
	}
	a.saveImageAs(a.doc, "assets/local.png")
	if got, rerr := os.ReadFile(saveDst); rerr != nil || !bytes.Equal(got, pngData) {
		t.Fatalf("saveImageAs mismatch: err=%v len=%d", rerr, len(got))
	}

	// 3. Open External invokes shell hook for local path & remote URL.
	var opened []string
	a.openExternal = func(target string) { opened = append(opened, target) }
	a.openImageExternal(a.doc, "assets/local.png")
	a.openImageExternal(a.doc, remoteURL)
	if len(opened) != 2 || filepath.Base(opened[0]) != "local.png" || opened[1] != remoteURL {
		t.Fatalf("openImageExternal = %v", opened)
	}

	// 4. Download remote block image into Space assets and rewrite block URL.
	remoteBlock := a.doc.ed.Doc.Blocks[2]
	a.downloadRemoteImageToLocal(a.doc, remoteBlock.ID, -1, remoteURL)
	newRel := a.doc.ed.Doc.Blocks[2].URL
	if !strings.HasPrefix(newRel, "assets/") || newRel == remoteURL {
		t.Fatalf("downloadRemoteImageToLocal did not rewrite URL: %q", newRel)
	}
	if _, err := os.Stat(filepath.Join(root(a), filepath.FromSlash(newRel))); err != nil {
		t.Fatalf("downloaded file missing on disk: %v", err)
	}

	// 5. TrashImageFile deletes unique file after block removal, and refuses when still referenced.
	vault.Write(root(a), "RefOther.md", "![Shared](assets/badge.svg)\n")
	a.refreshTree()
	if _, _, ok := a.canSafelyMutateSpaceImage(a.doc, "assets/badge.svg"); ok {
		t.Fatal("shared badge.svg must not allow trash/overwrite")
	}

	// Remove block 0 (assets/local.png) and trash its file.
	blk0 := a.doc.ed.Doc.Blocks[0]
	a.doc.ed.Engine.DeleteBlocks([]string{blk0.ID})
	if !a.trashImageFile(a.doc, "assets/local.png") {
		t.Fatal("expected trashImageFile to succeed for unreferenced local.png")
	}
	if _, err := os.Stat(filepath.Join(root(a), "assets", "local.png")); !os.IsNotExist(err) {
		t.Fatal("local.png should be removed from disk")
	}
	if len(trashed) != 1 {
		t.Fatalf("expected trashed slice updated, got %v", trashed)
	}
	items, _ := a.bin.List(time.Now())
	if len(items) == 0 {
		t.Fatal("expected original image backed up in trashbin")
	}
	_ = model.New()
}

func TestImageReferenceTargetScan(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if err := os.MkdirAll(filepath.Join(root(a), "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(root(a), "assets", "shared photo.png")
	if err := os.WriteFile(imagePath, makeActionTestPNG(t, 24, 16, color.RGBA{R: 20, G: 80, B: 160, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"A.md":         "![encoded](assets/shared%20photo.png)\n",
		"B.md":         "![plain](assets/shared photo.png)\n",
		"Unrelated.md": strings.Repeat("No pictures here.\n", 200),
	} {
		if err := vault.Write(root(a), path, text); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshTree()
	a.open("A.md")
	tt.Frame()
	target := canonicalPath(imagePath)
	if !textMayReferenceImage("![encoded](assets/shared%20photo.png)", target) || textMayReferenceImage("nothing", target) {
		t.Fatal("target prefilter mishandled encoded filename")
	}
	if got := a.cachedLocalImageRefCount(a.doc.space, target); got != 2 {
		t.Fatalf("reference count = %d, want 2", got)
	}
	if err := vault.Write(root(a), "B.md", "Now unreferenced.\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	if got := a.cachedLocalImageRefCount(a.doc.space, target); got != 1 {
		t.Fatalf("updated reference count = %d, want 1", got)
	}
}

func TestTransformImageRotateFlipOverwriteAndFallback(t *testing.T) {
	// 1. Pixel-exact coordinate verification on an asymmetric 4x2 image.
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	tl := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	tr := color.RGBA{R: 0, G: 255, B: 0, A: 255}
	bl := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	br := color.RGBA{R: 255, G: 255, B: 0, A: 255}
	src.SetRGBA(0, 0, tl)
	src.SetRGBA(3, 0, tr)
	src.SetRGBA(0, 1, bl)
	src.SetRGBA(3, 1, br)

	cw := applyImageTransform(src, editor.ImageRotateCW)
	if cw.Bounds().Dx() != 2 || cw.Bounds().Dy() != 4 ||
		cw.RGBAAt(1, 0) != tl || cw.RGBAAt(1, 3) != tr || cw.RGBAAt(0, 0) != bl || cw.RGBAAt(0, 3) != br {
		t.Fatalf("RotateCW pixel mismatch: bounds=%v", cw.Bounds())
	}
	ccw := applyImageTransform(src, editor.ImageRotateCCW)
	if ccw.Bounds().Dx() != 2 || ccw.Bounds().Dy() != 4 ||
		ccw.RGBAAt(0, 3) != tl || ccw.RGBAAt(0, 0) != tr || ccw.RGBAAt(1, 3) != bl || ccw.RGBAAt(1, 0) != br {
		t.Fatalf("RotateCCW pixel mismatch: bounds=%v", ccw.Bounds())
	}
	r180 := applyImageTransform(src, editor.ImageRotate180)
	if r180.Bounds().Dx() != 4 || r180.Bounds().Dy() != 2 ||
		r180.RGBAAt(3, 1) != tl || r180.RGBAAt(0, 1) != tr || r180.RGBAAt(3, 0) != bl || r180.RGBAAt(0, 0) != br {
		t.Fatalf("Rotate180 pixel mismatch: bounds=%v", r180.Bounds())
	}
	fh := applyImageTransform(src, editor.ImageFlipH)
	if fh.RGBAAt(3, 0) != tl || fh.RGBAAt(0, 0) != tr || fh.RGBAAt(3, 1) != bl || fh.RGBAAt(0, 1) != br {
		t.Fatalf("FlipH pixel mismatch")
	}
	fv := applyImageTransform(src, editor.ImageFlipV)
	if fv.RGBAAt(0, 1) != tl || fv.RGBAAt(3, 1) != tr || fv.RGBAAt(0, 0) != bl || fv.RGBAAt(3, 0) != br {
		t.Fatalf("FlipV pixel mismatch")
	}

	// 2. Host integration: single-ref PNG/JPEG overwrite in place + trashbin backup + multi-ref fallback + inline image.
	a, tt := newTestApp(t)
	var trashed []string
	a.trashFile = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	tt.Frame()

	os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(root(a), "assets", "rot.png"), makeActionTestPNG(t, 20, 10, color.RGBA{R: 20, G: 80, B: 200, A: 255}), 0o644)
	_ = os.WriteFile(filepath.Join(root(a), "assets", "inl.png"), makeActionTestPNG(t, 12, 8, color.RGBA{R: 80, G: 180, B: 60, A: 255}), 0o644)

	var jpgBuf bytes.Buffer
	_ = jpeg.Encode(&jpgBuf, makeTestRGBA(20, 10, color.RGBA{R: 180, G: 90, B: 30, A: 255}), &jpeg.Options{Quality: 90})
	_ = os.WriteFile(filepath.Join(root(a), "assets", "rot.jpg"), jpgBuf.Bytes(), 0o644)

	vault.Write(root(a), "Rotate.md", "![Block](assets/rot.png)\n\n![Jpg](assets/rot.jpg)\n\nIn ![Inline](assets/inl.png) ok\n")
	a.refreshTree()
	a.open("Rotate.md")
	tt.Frame()

	// Rotate single-ref block PNG CW -> 10x20 in place.
	b0 := a.doc.ed.Doc.Blocks[0]
	a.transformImage(a.doc, b0.ID, -1, "assets/rot.png", editor.ImageRotateCW)
	if a.doc.ed.Doc.Blocks[0].URL != "assets/rot.png" {
		t.Fatalf("single-ref rotate changed URL to %q", a.doc.ed.Doc.Blocks[0].URL)
	}
	raw, err := os.ReadFile(filepath.Join(root(a), "assets", "rot.png"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 10 || cfg.Height != 20 {
		t.Fatalf("expected 10x20 rotated PNG, got %+v err=%v", cfg, err)
	}

	// Rotate single-ref JPEG CCW -> 10x20 JPEG in place.
	b1 := a.doc.ed.Doc.Blocks[1]
	a.transformImage(a.doc, b1.ID, -1, "assets/rot.jpg", editor.ImageRotateCCW)
	jraw, err := os.ReadFile(filepath.Join(root(a), "assets", "rot.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	jcfg, jfmt, jerr := image.DecodeConfig(bytes.NewReader(jraw))
	if jerr != nil || jfmt != "jpeg" || jcfg.Width != 10 || jcfg.Height != 20 {
		t.Fatalf("expected 10x20 rotated JPEG, got %+v fmt=%q err=%v", jcfg, jfmt, jerr)
	}

	// Rotate single-ref inline image -> 8x12 in place.
	inlineAt := a.doc.ed.Doc.Leaves()[2].Start + len("In ")
	a.transformImage(a.doc, "", inlineAt, "assets/inl.png", editor.ImageRotateCW)
	iraw, _ := os.ReadFile(filepath.Join(root(a), "assets", "inl.png"))
	icfg, err := png.DecodeConfig(bytes.NewReader(iraw))
	if err != nil || icfg.Width != 8 || icfg.Height != 12 {
		t.Fatalf("expected 8x12 rotated inline PNG, got %+v err=%v", icfg, err)
	}
	if len(trashed) != 3 {
		t.Fatalf("expected 3 trash backups for single-ref overwrites, got %v", trashed)
	}

	// Multi-ref: another doc references assets/rot.png -> saves copy without touching original or stacking suffix.
	vault.Write(root(a), "Shared.md", "![Use](assets/rot.png)\n")
	a.refreshTree()
	a.transformImage(a.doc, b0.ID, -1, "assets/rot.png", editor.ImageRotateCW)
	if got := a.doc.ed.Doc.Blocks[0].URL; got != "assets/rot-旋转.png" {
		t.Fatalf("expected multi-ref fallback assets/rot-旋转.png, got %q", got)
	}
	// When the rotated copy itself is also shared, flipping it strips "-旋转" instead of stacking "-旋转-翻转.png".
	vault.Write(root(a), "Shared2.md", "![Use2](assets/rot-旋转.png)\n")
	a.refreshTree()
	a.transformImage(a.doc, b0.ID, -1, a.doc.ed.Doc.Blocks[0].URL, editor.ImageFlipH)
	if got := a.doc.ed.Doc.Blocks[0].URL; got != "assets/rot-翻转.png" {
		t.Fatalf("expected stripped suffix assets/rot-翻转.png, got %q", got)
	}
}

func makeTestRGBA(w, h int, col color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, col)
		}
	}
	return img
}
