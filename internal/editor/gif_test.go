package editor

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/bookdoc"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func encodeTestAnimatedGIF(t *testing.T, w, h, frameCount, delayCS int) []byte {
	t.Helper()
	pal := color.Palette{
		color.RGBA{230, 30, 30, 255}, // 0: red
		color.RGBA{30, 80, 230, 255}, // 1: blue
		color.RGBA{30, 190, 60, 255}, // 2: green
	}
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: w, Height: h},
	}
	redFrame := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	blueFrame := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for i := range blueFrame.Pix {
		blueFrame.Pix[i] = 1
	}
	for i := range frameCount {
		if i%2 == 0 {
			g.Image = append(g.Image, redFrame)
		} else {
			g.Image = append(g.Image, blueFrame)
		}
		g.Delay = append(g.Delay, delayCS)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func renderBitmapSampleRGB(t *testing.T, bmp *ui.Bitmap, x, y int) (r, g, b uint8) {
	t.Helper()
	w, h := bmp.Size()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(float32(w), float32(h)).Draw(func(p *ui.Painter, rect ui.Rect) {
			p.Fill(rect, ui.RGB(0, 0, 0), 0)
			p.Image(bmp, rect, ui.FillBox)
		})
	}, w, h)
	tt.Frame()
	img := tt.Image()
	c := img.RGBAAt(x, y)
	return c.R, c.G, c.B
}

func alignGIFPhase(tt *ui.Tester, total, target time.Duration) {
	rem := time.Duration(tt.Now().UnixNano()) % total
	if rem < 0 {
		rem += total
	}
	delta := (target - rem + total) % total
	if delta > 0 {
		tt.Advance(delta)
	}
}

func assertMostlyRed(t *testing.T, label string, c color.RGBA) {
	t.Helper()
	if c.R < 170 || c.B > 100 {
		t.Fatalf("%s = %+v; want red frame", label, c)
	}
}

func assertMostlyBlue(t *testing.T, label string, c color.RGBA) {
	t.Helper()
	if c.B < 170 || c.R > 100 {
		t.Fatalf("%s = %+v; want blue frame", label, c)
	}
}

func TestDecodeGIFFramesDisposalAndDelays(t *testing.T) {
	pal := color.Palette{
		color.Transparent,            // 0
		color.RGBA{230, 30, 30, 255}, // 1: red
		color.RGBA{30, 80, 230, 255}, // 2: blue
		color.RGBA{30, 190, 60, 255}, // 3: green
	}
	f0 := image.NewPaletted(image.Rect(0, 0, 8, 8), pal)
	for i := range f0.Pix {
		f0.Pix[i] = 1 // solid red
	}
	// Frame 1 paints blue on left half and asks for DisposalPrevious so frame 2 sees red again.
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 8), pal)
	for i := range f1.Pix {
		f1.Pix[i] = 2
	}
	// Frame 2 paints green on right half only; left half must have been restored to red.
	f2 := image.NewPaletted(image.Rect(4, 0, 8, 8), pal)
	for i := range f2.Pix {
		f2.Pix[i] = 3
	}
	// Frame 3 paints over transparent cleared region after DisposalBackground on frame 2.
	f3 := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	for i := range f3.Pix {
		f3.Pix[i] = 2
	}

	g := &gif.GIF{
		Image:    []*image.Paletted{f0, f1, f2, f3},
		Delay:    []int{0, 1, 5, 20},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, gif.DisposalNone},
		Config:   image.Config{ColorModel: pal, Width: 8, Height: 8},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}

	frames, delays, origW, origH, ok := DecodeGIFFrames(buf.Bytes())
	if !ok || len(frames) != 4 || origW != 8 || origH != 8 {
		t.Fatalf("DecodeGIFFrames = (%d frames, %dx%d, ok=%v)", len(frames), origW, origH, ok)
	}
	wantDelays := []time.Duration{100 * time.Millisecond, 100 * time.Millisecond, 50 * time.Millisecond, 200 * time.Millisecond}
	for i, want := range wantDelays {
		if delays[i] != want {
			t.Fatalf("delays[%d] = %v; want %v", i, delays[i], want)
		}
	}

	r1, _, b1 := renderBitmapSampleRGB(t, frames[1], 1, 4)
	if b1 < 180 || r1 > 80 {
		t.Fatalf("frame 1 left pixel = (%d, %d); want blue", r1, b1)
	}
	r2, g2, b2 := renderBitmapSampleRGB(t, frames[2], 1, 4)
	if r2 < 180 || b2 > 80 {
		t.Fatalf("frame 2 left pixel after DisposalPrevious = (%d,%d,%d); want red", r2, g2, b2)
	}
	_, g2r, _ := renderBitmapSampleRGB(t, frames[2], 6, 4)
	if g2r < 150 {
		t.Fatalf("frame 2 right pixel = green %d; want green", g2r)
	}
	// Frame 2 had DisposalBackground on rect (4,0)-(8,8), so frame 3 right half should be cleared (not green).
	_, g3r, _ := renderBitmapSampleRGB(t, frames[3], 6, 4)
	if g3r > 80 {
		t.Fatalf("frame 3 right pixel after DisposalBackground = green %d; want cleared", g3r)
	}
}

func TestDecodeGIFFramesAdaptiveScaleOverOldBudget(t *testing.T) {
	t.Run("800x450x60 animates at full 800x450 instead of freezing under old 16M cap", func(t *testing.T) {
		data := encodeTestAnimatedGIF(t, 800, 450, 60, 5)
		frames, delays, origW, origH, ok := DecodeGIFFrames(data)
		if !ok {
			t.Fatal("DecodeGIFFrames rejected 800x450x60 GIF")
		}
		if len(frames) != 60 || len(delays) != 60 {
			t.Fatalf("len(frames)=%d len(delays)=%d; want 60", len(frames), len(delays))
		}
		if origW != 800 || origH != 450 {
			t.Fatalf("orig = %dx%d; want 800x450", origW, origH)
		}
		fw, fh := frames[0].Size()
		if fw != 800 || fh != 450 {
			t.Fatalf("frame size = %dx%d; want 800x450", fw, fh)
		}
	})

	t.Run("1200x900x80 adaptively downscales within gifMaxPixels budget", func(t *testing.T) {
		data := encodeTestAnimatedGIF(t, 1200, 900, 80, 5)
		frames, delays, origW, origH, ok := DecodeGIFFrames(data)
		if !ok {
			t.Fatal("DecodeGIFFrames rejected 1200x900x80 GIF")
		}
		if len(frames) != 80 || len(delays) != 80 {
			t.Fatalf("len(frames)=%d len(delays)=%d; want 80", len(frames), len(delays))
		}
		if origW != 1200 || origH != 900 {
			t.Fatalf("orig = %dx%d; want 1200x900", origW, origH)
		}
		fw, fh := frames[0].Size()
		if fw <= 0 || fh <= 0 || fw > gifMaxSide || fh > gifMaxSide {
			t.Fatalf("frame size = %dx%d out of bounds", fw, fh)
		}
		if total := int64(fw) * int64(fh) * int64(len(frames)); total > gifMaxPixels {
			t.Fatalf("total pixels %d exceeds gifMaxPixels %d", total, gifMaxPixels)
		}
	})
}

func TestDecodeGIFFramesLongAnimationSamplingPreservesDurationAndCompositing(t *testing.T) {
	const totalFrames = 420
	pal := color.Palette{
		color.Transparent,            // 0
		color.RGBA{230, 30, 30, 255}, // 1: red
		color.RGBA{30, 80, 230, 255}, // 2: blue
	}
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 24, Height: 16},
	}
	base := image.NewPaletted(image.Rect(0, 0, 24, 16), pal)
	for y := range 16 {
		for x := range 12 {
			base.SetColorIndex(x, y, 1) // left half red
		}
	}
	g.Image = append(g.Image, base)
	g.Delay = append(g.Delay, 5)
	g.Disposal = append(g.Disposal, gif.DisposalNone)

	// Frames 1..419 are delta sub-rects on the right half only.
	for i := 1; i < totalFrames; i++ {
		delta := image.NewPaletted(image.Rect(12, 0, 24, 16), pal)
		if i == totalFrames-1 {
			for p := range delta.Pix {
				delta.Pix[p] = 2 // final frame fills right half blue
			}
		} else {
			delta.SetColorIndex(12+(i%12), i%16, 2)
		}
		g.Image = append(g.Image, delta)
		g.Delay = append(g.Delay, 5)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}

	frames, delays, origW, origH, ok := DecodeGIFFrames(buf.Bytes())
	if !ok {
		t.Fatal("DecodeGIFFrames rejected 420-frame GIF")
	}
	if origW != 24 || origH != 16 {
		t.Fatalf("orig = %dx%d; want 24x16", origW, origH)
	}
	if len(frames) != gifMaxFrames || len(delays) != gifMaxFrames {
		t.Fatalf("sampled frames = %d; want %d", len(frames), gifMaxFrames)
	}
	var sum time.Duration
	for _, d := range delays {
		sum += d
	}
	wantTotal := time.Duration(totalFrames) * 50 * time.Millisecond
	if sum != wantTotal {
		t.Fatalf("total duration = %v; want %v", sum, wantTotal)
	}
	// Compositing every intermediate frame must keep left half red on the last kept frame.
	r, _, b := renderBitmapSampleRGB(t, frames[len(frames)-1], 4, 8)
	if r < 180 || b > 80 {
		t.Fatalf("last kept frame left pixel = (%d, %d); want red preserved from frame 0", r, b)
	}
}

func TestDecodeGIFFramesFallbackCanvasAndPartialFirstFrame(t *testing.T) {
	pal := color.Palette{
		color.Transparent,
		color.RGBA{230, 30, 30, 255},
		color.RGBA{30, 80, 230, 255},
	}
	f0 := image.NewPaletted(image.Rect(16, 12, 48, 36), pal)
	for i := range f0.Pix {
		f0.Pix[i] = 1
	}
	f1 := image.NewPaletted(image.Rect(0, 0, 64, 48), pal)
	for i := range f1.Pix {
		f1.Pix[i] = 2
	}
	g := &gif.GIF{
		Image:  []*image.Paletted{f0, f1},
		Delay:  []int{10, 10},
		Config: image.Config{ColorModel: pal, Width: 64, Height: 48},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	frames, _, origW, origH, ok := DecodeGIFFrames(buf.Bytes())
	if !ok || origW != 64 || origH != 48 {
		t.Fatalf("partial first frame = (%dx%d, ok=%v); want 64x48", origW, origH, ok)
	}
	if fw, fh := frames[0].Size(); fw != 64 || fh != 48 {
		t.Fatalf("frames[0].Size() = %dx%d; want full canvas 64x48", fw, fh)
	}

	// Also verify gifCanvasSize fallback when Config dimensions are zero.
	z := &gif.GIF{Image: []*image.Paletted{f0, f1}}
	if w, h := gifCanvasSize(z); w != 64 || h != 48 {
		t.Fatalf("gifCanvasSize(zero config) = %dx%d; want 64x48", w, h)
	}
}

func TestAnimatedFrameAtNegativeTimestamp(t *testing.T) {
	a := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	b := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	r := ImageResource{
		Bitmap: a,
		Frames: []*ui.Bitmap{a, b},
		Delays: []time.Duration{100 * time.Millisecond, 200 * time.Millisecond},
	}
	frame, next := r.frameAt(time.Unix(-1, -50_000_000))
	if frame == nil || next <= 0 {
		t.Fatalf("frameAt(negative) = (%v, %v); want valid frame and positive delay", frame, next)
	}
}

func TestAnimatedGIFPlaybackInBlockInlineLightboxAndCover(t *testing.T) {
	gifData := encodeTestAnimatedGIF(t, 160, 100, 2, 10) // 100ms red, 100ms blue (total 200ms)
	frames, delays, origW, origH, ok := DecodeGIFFrames(gifData)
	if !ok {
		t.Fatal("DecodeGIFFrames failed")
	}
	res := ImageResource{
		Bitmap: frames[0],
		Frames: frames,
		Delays: delays,
		Width:  origW,
		Height: origH,
		Local:  true,
	}
	const cycle = 200 * time.Millisecond

	t.Run("block image animates across frames and pauses on ReduceMotion", func(t *testing.T) {
		e, tt := imageTester("![anim](anim.gif)", 600, res, nil, nil)
		b := e.rows[0].picture.bounds
		cx, cy := int(b.X+b.W/2), int(b.Y+b.H/2)

		alignGIFPhase(tt, cycle, 50*time.Millisecond)
		assertMostlyRed(t, "block frame 0", tt.Image().RGBAAt(cx, cy))

		tt.Advance(100 * time.Millisecond)
		assertMostlyBlue(t, "block frame 1", tt.Image().RGBAAt(cx, cy))

		tt.Advance(100 * time.Millisecond)
		assertMostlyRed(t, "block frame 0 loop", tt.Image().RGBAAt(cx, cy))

		// Accessibility: ReduceMotion pins GIF to frame 0.
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Advance(100 * time.Millisecond)
		assertMostlyRed(t, "block ReduceMotion", tt.Image().RGBAAt(cx, cy))
	})

	t.Run("inline image animates across frames", func(t *testing.T) {
		e, tt := imageTester("Before ![anim](anim.gif) after", 600, res, nil, nil)
		if len(e.rows) == 0 || e.rows[0].layout == nil || len(e.rows[0].layout.objects) == 0 {
			t.Fatal("inline image object missing")
		}
		r := e.rows[0]
		o := r.layout.objects[0]
		cx := int(r.x + o.rect.X + o.rect.W/2)
		cy := int(r.y + o.rect.Y + o.rect.H/2)

		alignGIFPhase(tt, cycle, 50*time.Millisecond)
		assertMostlyRed(t, "inline frame 0", tt.Image().RGBAAt(cx, cy))

		tt.Advance(100 * time.Millisecond)
		assertMostlyBlue(t, "inline frame 1", tt.Image().RGBAAt(cx, cy))
	})

	t.Run("lightbox preview animates across frames", func(t *testing.T) {
		e, tt := imageTester("![anim](anim.gif)", 800, res, nil, nil)
		if err := tt.Click("查看图片：anim.gif"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		if !e.imageViewer.open {
			t.Fatal("lightbox did not open")
		}
		// Settle past the 180ms opening hero transition.
		tt.Advance(250 * time.Millisecond)
		cx, cy := 400, 450

		alignGIFPhase(tt, cycle, 50*time.Millisecond)
		assertMostlyRed(t, "lightbox frame 0", tt.Image().RGBAAt(cx, cy))

		tt.Advance(100 * time.Millisecond)
		assertMostlyBlue(t, "lightbox frame 1", tt.Image().RGBAAt(cx, cy))

		tt.Key(0, ui.KeyEscape)
		if e.imageViewer.open || len(e.imageViewer.frames) != 0 {
			t.Fatalf("closing lightbox should clear frames: open=%v frames=%d", e.imageViewer.open, len(e.imageViewer.frames))
		}
	})

	t.Run("document cover GIF animates across frames", func(t *testing.T) {
		e := New("# Title\n\nBody")
		e.Doc.Cover = "cover.gif"
		tt := ui.NewTester(func(c *ui.Context) {
			View(c, e, Options{
				Width:     600,
				Theme:     c.Theme(),
				LoadImage: func(string) ImageResource { return res },
			})
		}, 600, 600)
		tt.Frame()
		cr := e.header.coverRect
		if cr.W <= 0 || cr.H <= 0 {
			t.Fatalf("empty coverRect %+v", cr)
		}
		cx, cy := int(cr.X+cr.W/2), int(cr.Y+cr.H/2)

		alignGIFPhase(tt, cycle, 50*time.Millisecond)
		assertMostlyRed(t, "cover frame 0", tt.Image().RGBAAt(cx, cy))

		tt.Advance(100 * time.Millisecond)
		assertMostlyBlue(t, "cover frame 1", tt.Image().RGBAAt(cx, cy))
	})
}

func TestBookViewerDecodesAnimatedGIF(t *testing.T) {
	gifData := encodeTestAnimatedGIF(t, 40, 30, 2, 10)
	dataURI := "data:image/gif;base64," + base64.StdEncoding.EncodeToString(gifData)
	htmlSrc := []byte(`<!doctype html><html><head><meta charset="utf-8"><title>GIF Book</title></head><body><p><img src="` + dataURI + `" alt="anim"/></p></body></html>`)
	doc, err := bookdoc.OpenBytes("gif.html", htmlSrc)
	if err != nil {
		t.Fatalf("bookdoc.OpenBytes: %v", err)
	}
	t.Cleanup(func() { doc.Close() })

	v := NewBookViewer(doc, nil)
	res := v.loadBookImage(0, dataURI, nil)
	if len(res.Frames) != 2 || len(res.Delays) != 2 || res.Width != 40 || res.Height != 30 {
		t.Fatalf("loadBookImage = frames:%d delays:%d %dx%d; want 2 frames 40x30", len(res.Frames), len(res.Delays), res.Width, res.Height)
	}
	// Cached hit must keep Frames/Delays intact.
	cached := v.loadBookImage(0, dataURI, nil)
	if len(cached.Frames) != 2 || len(cached.Delays) != 2 {
		t.Fatalf("cached loadBookImage lost animation frames: %d", len(cached.Frames))
	}
}

func TestPasteClipboardGIFPreservesAnimation(t *testing.T) {
	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

	t.Run("local file:// .gif from chat app uses dropFiles instead of flattening to PNG", func(t *testing.T) {
		dir := t.TempDir()
		gifPath := filepath.Join(dir, "funny cat.gif")
		if err := os.WriteFile(gifPath, encodeTestAnimatedGIF(t, 16, 16, 2, 10), 0o600); err != nil {
			t.Fatal(err)
		}
		var dropped []string
		pastedPNG := 0
		e := New("")
		tt := ui.NewTester(func(c *ui.Context) {
			View(c, e, Options{
				Width:      600,
				Theme:      c.Theme(),
				DropFiles:  func(paths []string, _ int) { dropped = append(dropped, paths...) },
				PasteImage: func([]byte) { pastedPNG++ },
			})
		}, 600, 400)
		tt.Frame()
		focus(e, tt)

		fileURL := "file:///" + strings.TrimPrefix(filepath.ToSlash(gifPath), "/")
		fileURL = strings.ReplaceAll(fileURL, " ", "%20")
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.PNG, fakePNG),
			transfer.Bytes(transfer.HTML, []byte(`<img src="`+fileURL+`">`)),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if pastedPNG != 0 {
			t.Fatalf("pastedPNG = %d; want 0", pastedPNG)
		}
		if len(dropped) != 1 || filepath.Clean(dropped[0]) != filepath.Clean(gifPath) {
			t.Fatalf("dropped = %v; want [%s]", dropped, gifPath)
		}
	})

	t.Run("missing local file:// .gif falls back to PNG paste", func(t *testing.T) {
		dropped := 0
		pastedPNG := 0
		e := New("")
		tt := ui.NewTester(func(c *ui.Context) {
			View(c, e, Options{
				Width:      600,
				Theme:      c.Theme(),
				DropFiles:  func([]string, int) { dropped++ },
				PasteImage: func([]byte) { pastedPNG++ },
			})
		}, 600, 400)
		tt.Frame()
		focus(e, tt)

		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.PNG, fakePNG),
			transfer.Bytes(transfer.HTML, []byte(`<img src="file:///nonexistent-arcmd-test-path/gone.gif">`)),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if dropped != 0 || pastedPNG != 1 {
			t.Fatalf("dropped=%d pastedPNG=%d; want 0, 1", dropped, pastedPNG)
		}
	})

	t.Run("remote http(s) .gif from browser Copy Image keeps remote GIF URL instead of static PNG", func(t *testing.T) {
		pastedPNG := 0
		e := New("")
		tt := ui.NewTester(func(c *ui.Context) {
			View(c, e, Options{
				Width:      600,
				Theme:      c.Theme(),
				PasteImage: func([]byte) { pastedPNG++ },
			})
		}, 600, 400)
		tt.Frame()
		focus(e, tt)

		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.PNG, fakePNG),
			transfer.Bytes(transfer.HTML, []byte(`<meta charset='utf-8'><img src="https://example.com/media/cat.gif?v=2" alt="Cat"/>`)),
			transfer.Bytes(transfer.Text, []byte("https://example.com/media/cat.gif?v=2")),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if pastedPNG != 0 {
			t.Fatalf("pastedPNG = %d; want 0 (should preserve remote GIF URL)", pastedPNG)
		}
		if len(e.Doc.Blocks) != 1 || e.Doc.Blocks[0].Kind != "image" || e.Doc.Blocks[0].URL != "https://example.com/media/cat.gif?v=2" {
			t.Fatalf("blocks = %+v; want image block with remote GIF URL", e.Doc.Blocks)
		}
	})

	t.Run("linked remote .gif keeps inline image URL and link instead of static PNG", func(t *testing.T) {
		pastedPNG := 0
		e := New("")
		tt := ui.NewTester(func(c *ui.Context) {
			View(c, e, Options{
				Width:      600,
				Theme:      c.Theme(),
				PasteImage: func([]byte) { pastedPNG++ },
			})
		}, 600, 400)
		tt.Frame()
		focus(e, tt)

		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.PNG, fakePNG),
			transfer.Bytes(transfer.HTML, []byte(`<html><body><a href="https://example.com"><img src="https://example.com/cat.GIF" alt="Cat"></a></body></html>`)),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if pastedPNG != 0 {
			t.Fatalf("pastedPNG = %d; want 0", pastedPNG)
		}
		if len(e.Doc.Blocks) != 1 || len(e.Doc.Blocks[0].Runs) != 1 || !e.Doc.Blocks[0].Runs[0].IsImage() || e.Doc.Blocks[0].Runs[0].Image.URL != "https://example.com/cat.GIF" {
			t.Fatalf("blocks = %+v; want linked inline GIF", e.Doc.Blocks)
		}
	})
}
