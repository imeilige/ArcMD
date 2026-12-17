package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func minimapTester(markdown string, minimap bool) (*Editor, *ui.Tester) {
	e := New(markdown)
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: c.Theme(), Minimap: minimap})
	}, 900, 650)
	tt.Frame()
	return e, tt
}

func longMarkdown(paragraphs int) string {
	var b strings.Builder
	for i := 0; i < paragraphs; i++ {
		fmt.Fprintf(&b, "## Section %d\n\nParagraph %d with enough text to wrap across the page and make the document scroll while the minimap shows the whole of it.\n\n", i+1, i+1)
	}
	return b.String()
}

func TestMinimapReserveNarrowAndAccessibility(t *testing.T) {
	e, tt := minimapTester(longMarkdown(20), true)
	if want := float32(900 - minimapWidth); e.width != want {
		t.Fatalf("width with minimap = %v, want %v", e.width, want)
	}
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap is not accessible by name")
	}

	tt.SetSize(560, 650)
	tt.Frame()
	if e.width != 560 {
		t.Fatalf("narrow width = %v, want 560", e.width)
	}
	if _, ok := tt.Find("文档小地图导航"); ok {
		t.Fatal("minimap should hide in a narrow pane")
	}

	off, ttOff := minimapTester(longMarkdown(20), false)
	if off.width != 900 {
		t.Fatalf("width without minimap = %v, want 900", off.width)
	}
	if _, ok := ttOff.Find("文档小地图导航"); ok {
		t.Fatal("minimap should be off by default")
	}
}

func TestMinimapWithRightOutline(t *testing.T) {
	e := New("# Title\n\n## A heading\n\nSome text under the heading.\n\n## Another\n\nMore text.")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width: w, Theme: c.Theme(), Minimap: true,
			Outline: true, SetOutline: func(bool) {},
			OutlineRight: true,
		})
	}, 900, 650)
	tt.Frame()
	if want := float32(900 - outlineWidth - minimapWidth); e.width != want {
		t.Fatalf("width with a right outline and minimap = %v, want %v", e.width, want)
	}
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap hidden beside a right outline")
	}
}

func TestMinimapProfileToneAndCache(t *testing.T) {
	md := "# Title\n\nA paragraph of text.\n\n## Heading\n\nMore text.\n\n```go\nfmt.Println(1)\n```\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n" + longMarkdown(12)
	e, tt := minimapTester(md, true)
	profile := e.minimapProfile()
	var heading, text, fill bool
	for _, row := range profile.rows {
		switch row.tone {
		case minimapToneHeading:
			heading = true
		case minimapToneText:
			text = true
		case minimapToneFill:
			fill = true
		}
	}
	if !heading || !text || !fill {
		t.Fatalf("profile tones missing: heading=%v text=%v fill=%v", heading, text, fill)
	}

	builds := e.minimap.builds
	tt.Frame()
	e.Scroll.Y = 200
	tt.Frame()
	if e.minimap.builds != builds {
		t.Fatalf("profile rebuilt without a geometry change: %d -> %d", builds, e.minimap.builds)
	}

	tt.SetSize(880, 650)
	tt.Frame()
	if e.minimap.builds == builds {
		t.Fatal("profile did not rebuild after the width changed")
	}
}

func TestMinimapScrollMapping(t *testing.T) {
	const max = 1000
	for _, tc := range []struct {
		name                     string
		y, trackY, trackH, thumb float32
		grab, want               float32
	}{
		{"top", 20, 20, 200, 40, 20, 0},
		{"middle", 120, 20, 200, 40, 20, 1000 * 80 / 160},
		{"bottom", 220, 20, 200, 40, 20, max},
		{"above clamps", -50, 20, 200, 40, 20, 0},
		{"below clamps", 500, 20, 200, 40, 20, max},
		{"no scroll", 120, 20, 200, 200, 100, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := minimapScrollFor(tc.y, tc.trackY, tc.trackH, tc.thumb, tc.grab, max); got != tc.want {
				t.Fatalf("minimapScrollFor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMinimapClickDragAndFocus(t *testing.T) {
	e, tt := minimapTester(longMarkdown(80), true)
	focus(e, tt)
	r, ok := tt.Find("文档小地图导航")
	if !ok {
		t.Fatal("minimap not found")
	}
	if e.outlineState.scrollMax <= 0 {
		t.Fatal("test document does not scroll")
	}
	x := r.X + r.W/2
	tt.ClickAt(x, r.Y+r.H*0.8)
	tt.Frame()
	if e.Scroll.Y <= e.outlineState.scrollMax/2 {
		t.Fatalf("click near the bottom did not scroll: %v / %v", e.Scroll.Y, e.outlineState.scrollMax)
	}
	tt.ClickAt(x, r.Y+r.H*0.02)
	tt.Frame()
	if e.Scroll.Y > 20 {
		t.Fatalf("click near the top did not scroll home: %v", e.Scroll.Y)
	}
	tt.Wheel(x, r.Y+r.H/2, 0, 300)
	tt.Frame()
	if e.Scroll.Y <= 0 {
		t.Fatal("wheel over the minimap did not scroll the page")
	}
	tt.ClickAt(x, r.Y+r.H*0.02)
	tt.Frame()

	_, thumb := e.minimapGeometry()
	e.scrollGlide = scrollGlideState{active: true}
	e.outlineState.jump.id = "heading"
	startY := r.Y + thumb.Y + thumb.H/2
	tt.Press(x, startY)
	tt.Move(x, startY+thumb.H*2)
	tt.Frame()
	tt.Release(x, startY+thumb.H*2)
	tt.Frame()
	if e.Scroll.Y <= 0 {
		t.Fatal("dragging the thumb did not scroll")
	}
	if e.scrollGlide.active || e.outlineState.jump.id != "" {
		t.Fatal("minimap did not cancel the pending glide or jump")
	}
	if !e.focused {
		t.Fatal("minimap stole the editor focus")
	}
}

func TestMinimapLongDocumentProfileCache(t *testing.T) {
	e, tt := minimapTester(longMarkdown(5000), true)
	if !e.hasLazyY {
		t.Fatal("test document did not virtualize")
	}
	for range 2 {
		tt.Frame()
	}
	e.minimapProfile()
	builds := e.minimap.builds
	tt.Frame()
	e.Scroll.Y = 5000
	tt.Frame()
	if e.minimap.builds != builds {
		t.Fatalf("long-document profile rebuilt on scroll: %d -> %d", builds, e.minimap.builds)
	}
	if e.minimap.room != minimapWidth {
		t.Fatalf("minimap room = %v, want %v", e.minimap.room, minimapWidth)
	}
}

func TestMinimapDoesNotBlockRightOutlineExpandButton(t *testing.T) {
	e := New(longMarkdown(30))
	outlineOpen := false
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width: w, Theme: c.Theme(), Minimap: true,
			Outline: outlineOpen, SetOutline: func(v bool) { outlineOpen = v },
			OutlineRight: true,
		})
	}, 1100, 700)
	tt.Frame()
	e.Scroll.Y = 1200
	tt.Frame()

	openBtn, ok := tt.Find("展开目录")
	if !ok {
		t.Fatal("expand outline button not found")
	}
	miniRect, ok := tt.Find("文档小地图导航")
	if !ok {
		t.Fatal("minimap not found")
	}
	if miniRect.Y < openBtn.Y+openBtn.H {
		t.Fatalf("minimap overlaps right outline expand button: mini=%+v btn=%+v", miniRect, openBtn)
	}

	// Clicking the top margin above the minimap strip must not scroll.
	tt.ClickAt(miniRect.X+miniRect.W/2, 2)
	tt.Frame()
	if e.Scroll.Y != 1200 {
		t.Fatalf("click above minimap strip scrolled page: %v", e.Scroll.Y)
	}

	// Clicking the expand button must open the right outline without jumping scroll.
	tt.ClickAt(openBtn.X+openBtn.W/2, openBtn.Y+openBtn.H/2)
	tt.Frame()
	if !outlineOpen {
		t.Fatal("clicking right outline expand button did not open outline")
	}
	if e.Scroll.Y != 1200 {
		t.Fatalf("clicking right outline expand button jumped scroll to %v", e.Scroll.Y)
	}
}

func TestMinimapDragContinuesOutsideStrip(t *testing.T) {
	e, tt := minimapTester(longMarkdown(80), true)
	r, ok := tt.Find("文档小地图导航")
	if !ok {
		t.Fatal("minimap not found")
	}
	_, thumb := e.minimapGeometry()
	startX := r.X + r.W/2
	startY := r.Y + thumb.Y + thumb.H/2
	tt.Press(startX, startY)
	tt.Frame()
	tt.Move(startX-260, startY+220)
	tt.Frame()
	if e.Scroll.Y <= e.outlineState.scrollMax*0.2 {
		t.Fatalf("dragging horizontally outside the strip stopped scrolling: %v / %v", e.Scroll.Y, e.outlineState.scrollMax)
	}
	dragged := e.Scroll.Y
	tt.Release(startX-260, startY+220)
	tt.Frame()
	if e.minimap.dragging {
		t.Fatal("minimap remained in dragging state after release")
	}
	if e.Scroll.Y != dragged {
		t.Fatalf("release altered scroll: %v -> %v", dragged, e.Scroll.Y)
	}
}

func TestMinimapFindBoxAvoidsOverlap(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rightOutline bool
		outlineOpen  bool
		wantMinRight float32
	}{
		{"minimap only", false, false, 16 + minimapWidth},
		{"right outline closed", true, false, 16 + minimapWidth},
		{"right outline open", true, true, 16 + minimapWidth + outlineWidth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(longMarkdown(20))
			tt := ui.NewTester(func(c *ui.Context) {
				w, _ := c.Size()
				View(c, e, Options{
					Width: w, Theme: c.Theme(), Minimap: true,
					Outline: tc.outlineOpen, SetOutline: func(bool) {},
					OutlineRight: tc.rightOutline,
				})
			}, 1240, 700)
			tt.Frame()
			e.OpenFind(false)
			tt.Frame()
			if got := e.findBoxRight(); got < tc.wantMinRight {
				t.Fatalf("findBoxRight() = %v, want >= %v", got, tc.wantMinRight)
			}
			miniRect, ok := tt.Find("文档小地图导航")
			if !ok {
				t.Fatal("minimap not found")
			}
			// Find box is 404 DIP wide at Right(findBoxRight()).
			findRightEdge := 1240 - e.findBoxRight()
			if findRightEdge > miniRect.X {
				t.Fatalf("find box right edge %v overlaps minimap X %v", findRightEdge, miniRect.X)
			}
		})
	}
}

func TestMinimapShortEmptyAndTypewriterScale(t *testing.T) {
	emptyEd, _ := minimapTester("", true)
	emptyProfile := emptyEd.minimapProfile()
	for i, row := range emptyProfile.rows {
		if row.tone != minimapToneNone {
			t.Fatalf("empty document drew minimap row %d with tone %v", i, row.tone)
		}
	}

	shortEd, _ := minimapTester("# Short Title\n\nOne brief paragraph.", true)
	shortProfile := shortEd.minimapProfile()
	filled := 0
	for _, row := range shortProfile.rows {
		if row.tone != minimapToneNone {
			filled++
		}
	}
	if filled == 0 {
		t.Fatal("short document profile has no rows")
	}
	// Content is well under half the 650 DIP viewport; it must not stretch across the track.
	if filled > minimapRows/2 {
		t.Fatalf("short document stretched across %d/%d rows", filled, minimapRows)
	}

	e := New(longMarkdown(20))
	typewriter := false
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: c.Theme(), Minimap: true, Typewriter: typewriter})
	}, 900, 650)
	tt.Frame()
	baseTotal := e.minimapTotalHeight()
	builds := e.minimap.builds
	typewriter = true
	tt.Frame()
	if e.minimapTotalHeight() <= baseTotal+100 {
		t.Fatalf("typewriter totalH did not grow with extra bottom padding: %v -> %v", baseTotal, e.minimapTotalHeight())
	}
	if e.minimap.builds <= builds {
		t.Fatal("profile cache did not invalidate when typewriter changed total height")
	}
}

func TestMinimapToggleResizesBodyWithoutPending(t *testing.T) {
	var b strings.Builder
	prose := strings.Repeat("Long continuous prose spanning multiple wrapped lines so width changes reflow offscreen blocks too. ", 4)
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "Paragraph %d %s\n\n", i, prose)
	}
	e := New(b.String())
	minimapOn := false
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: c.Theme(), Minimap: minimapOn, FullWidth: true})
	}, 700, 650)
	tt.Frame()
	beforeEnd := e.contentEnd
	beforeBody := e.bodyWidth()

	minimapOn = true
	tt.Frame()
	if e.resizePending {
		t.Fatal("toggling minimap left resizePending=true without scheduling a follow-up frame")
	}
	if e.bodyWidth() >= beforeBody || e.contentEnd < beforeEnd {
		t.Fatalf("expected the full-width body to narrow immediately: body=%v before=%v end=%v beforeEnd=%v", e.bodyWidth(), beforeBody, e.contentEnd, beforeEnd)
	}
	lastID := e.Doc.Blocks[len(e.Doc.Blocks)-1].ID
	if cached, ok := e.cache[lastID]; !ok || cached.width != e.bodyWidth() {
		t.Fatalf("offscreen block cache width = %v (ok=%v), want %v", cached.width, ok, e.bodyWidth())
	}
}

func TestMinimapVerticalResizeUpdatesScrollMaxImmediately(t *testing.T) {
	e, tt := minimapTester(longMarkdown(25), true)
	beforeMax := e.outlineState.scrollMax
	tt.SetSize(900, 420)
	tt.Frame()
	if e.outlineState.scrollMax <= beforeMax+200 {
		t.Fatalf("vertical resize did not immediately update scrollMax: %v -> %v", beforeMax, e.outlineState.scrollMax)
	}
	miniRect, ok := tt.Find("文档小地图导航")
	if !ok {
		t.Fatal("minimap not found after vertical resize")
	}
	tt.ClickAt(miniRect.X+miniRect.W/2, miniRect.Y+miniRect.H-6)
	if abs32(e.Scroll.Y-e.outlineState.scrollMax) > 1 {
		t.Fatalf("clicking bottom of minimap after vertical resize landed at %v, want %v", e.Scroll.Y, e.outlineState.scrollMax)
	}
}
