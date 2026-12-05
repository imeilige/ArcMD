package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func encodeAppTestAnimatedGIF(t *testing.T, w, h, frameCount, delayCS int) []byte {
	t.Helper()
	pal := color.Palette{
		color.RGBA{230, 30, 30, 255}, // red
		color.RGBA{30, 80, 230, 255}, // blue
	}
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: w, Height: h},
	}
	red := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	blue := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for i := range blue.Pix {
		blue.Pix[i] = 1
	}
	for i := range frameCount {
		if i%2 == 0 {
			g.Image = append(g.Image, red)
		} else {
			g.Image = append(g.Image, blue)
		}
		g.Delay = append(g.Delay, delayCS)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGIFFrames(t *testing.T) {
	pal := color.Palette{color.Transparent, color.Black, color.White}
	var g gif.GIF
	for i := 0; i < 3; i++ {
		img := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
		img.SetColorIndex(i, i, 1)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, []int{5, 0, 20}[i])
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	frames, delays, ok := gifFrames(buf.Bytes())
	if !ok || len(frames) != 3 || delays[0] != 50*time.Millisecond || delays[1] != 100*time.Millisecond || delays[2] != 200*time.Millisecond {
		t.Fatal(ok, len(frames), delays)
	}
	still := gif.GIF{Image: g.Image[:1], Delay: g.Delay[:1]}
	buf.Reset()
	gif.EncodeAll(&buf, &still)
	if _, _, ok := gifFrames(buf.Bytes()); ok {
		t.Fatal("a still GIF is not animated")
	}
	if _, _, ok := gifFrames([]byte("\x89PNG")); ok {
		t.Fatal("not a GIF")
	}
}

func TestInsertedLargeAnimatedGIFPlaysAndSurvivesPixelRelease(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 900)

	// 800x450 x 60 frames = 21.6M pixels, which previously exceeded the 16M cap
	// in v0.5.7 and froze permanently on frame 0.
	gifPath := filepath.Join(t.TempDir(), "recording.gif")
	gifBytes := encodeAppTestAnimatedGIF(t, 800, 450, 60, 10) // 100ms alternating red/blue
	if err := os.WriteFile(gifPath, gifBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	a.insertImages([]string{gifPath}, -1)
	tt.Frame()

	var imgURL string
	for _, leaf := range a.doc.ed.Doc.Leaves() {
		if leaf.Block.Kind == "image" {
			imgURL = leaf.Block.URL
			break
		}
	}
	if !strings.HasSuffix(imgURL, ".gif") {
		t.Fatalf("inserted image URL = %q; want .gif", imgURL)
	}

	res := a.doc.imageResource(imgURL)
	if len(res.Frames) != 60 || res.Width != 800 || res.Height != 450 {
		t.Fatalf("decoded GIF resource = frames:%d %dx%d; want 60 frames 800x450", len(res.Frames), res.Width, res.Height)
	}

	// Advance past the 200ms pixel-release window and verify animated GIFs keep
	// their frame pixels intact.
	tt.Advance(350 * time.Millisecond)
	if c, ok := a.doc.imgCache[imgURL]; ok && c.pixelsReleased {
		t.Fatal("releaseShownImagePixels should not release animated GIF frame 0")
	}

	r, ok := tt.Find("查看图片：recording.gif")
	if !ok {
		t.Fatal("inserted GIF control not found in rendered UI")
	}
	cx, cy := int(r.X+r.W/2), int(r.Y+r.H/2)

	// Align to frame 0 (even 100ms slot -> red), then step 100ms to frame 1 (odd -> blue).
	const twoFrames = 200 * time.Millisecond
	rem := time.Duration(tt.Now().UnixNano()) % twoFrames
	if rem < 0 {
		rem += twoFrames
	}
	if delta := (50*time.Millisecond - rem + twoFrames) % twoFrames; delta > 0 {
		tt.Advance(delta)
	}
	c0 := tt.Image().RGBAAt(cx, cy)
	if c0.R < 170 || c0.B > 100 {
		t.Fatalf("App rendered GIF frame 0 pixel = %+v; want red", c0)
	}

	tt.Advance(100 * time.Millisecond)
	c1 := tt.Image().RGBAAt(cx, cy)
	if c1.B < 170 || c1.R > 100 {
		t.Fatalf("App rendered GIF frame 1 pixel = %+v; want blue", c1)
	}
}

func TestPasteRawGIFBytesSavesGIFExtension(t *testing.T) {
	a, tt := newTestApp(t)
	gifBytes := encodeAppTestAnimatedGIF(t, 24, 24, 2, 10)
	a.pasteImage(gifBytes)
	tt.Frame()

	var imgURL string
	for _, leaf := range a.doc.ed.Doc.Leaves() {
		if leaf.Block.Kind == "image" {
			imgURL = leaf.Block.URL
			break
		}
	}
	if !strings.HasSuffix(imgURL, ".gif") {
		t.Fatalf("pasted GIF URL = %q; want .gif extension", imgURL)
	}
	res := a.doc.imageResource(imgURL)
	if len(res.Frames) != 2 {
		t.Fatalf("pasted GIF decoded %d frames; want 2", len(res.Frames))
	}
}
