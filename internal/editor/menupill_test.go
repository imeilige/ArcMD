package editor

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGlassMenuPillStateMotionClampingScrollAndReduceMotion(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	accent := ui.RGB(16, 185, 129)
	danger := ui.RGB(220, 38, 38)
	parentHover := ui.RGBA(255, 255, 255, 0.12)
	pos := ui.Point{X: 200, Y: 100}

	var st glassMenuPillState

	// 1. First frame with active target snaps immediately (never flies in from 0,0).
	row0 := glassMenuPillTarget{active: true, rowID: 0, rect: ui.Rect{X: 6, Y: 6, W: 220, H: 30}, color: accent, radius: 8}
	r, c, rad, vis, anim := st.step(t0, pos, row0, false)
	if !vis || anim || r != row0.rect || c != accent || rad != 8 {
		t.Fatalf("first frame = rect=%v col=%v rad=%v vis=%v anim=%v; want exact snap", r, c, rad, vis, anim)
	}

	// 2. Adjacent row move glides with cubic ease-out, already most of the
	// way under the newly highlighted row on its first frame (menuPillLead).
	row1 := glassMenuPillTarget{active: true, rowID: 1, rect: ui.Rect{X: 6, Y: 38, W: 220, H: 30}, color: accent, radius: 8}
	r0, _, _, vis, anim := st.step(t0, pos, row1, false)
	if !vis || !anim || r0.Y <= 6+16 || r0.Y >= 38 {
		t.Fatalf("start of adjacent move: rect=%v vis=%v anim=%v; want past halfway (Y in (22, 38)) and animating", r0, vis, anim)
	}
	// Idempotent repeat paint with identical timestamp.
	r0Again, _, _, _, animAgain := st.step(t0, pos, row1, false)
	if r0Again != r0 || !animAgain {
		t.Fatalf("duplicate paint same timestamp changed state: got %v (anim=%v), want %v", r0Again, animAgain, r0)
	}

	rMid, _, _, vis, anim := st.step(t0.Add(20*time.Millisecond), pos, row1, false)
	if !vis || !anim || rMid.Y <= r0.Y || rMid.Y >= 38 {
		t.Fatalf("mid adjacent move (20ms): Y=%.2f anim=%v; want eased intermediate in (%.2f, 38)", rMid.Y, anim, r0.Y)
	}

	// 3. Mid-flight retargeting into danger row continues from live interpolated Y and blends color.
	row2Danger := glassMenuPillTarget{active: true, rowID: 2, rect: ui.Rect{X: 6, Y: 70, W: 220, H: 30}, color: danger, radius: 8}
	rRetarget, cRetarget, _, _, anim := st.step(t0.Add(20*time.Millisecond), pos, row2Danger, false)
	if !anim || rRetarget.Y <= rMid.Y || rRetarget.Y >= 70 || cRetarget == danger {
		t.Fatalf("retarget start = Y=%.2f col=%v anim=%v; want on from Y=%.2f toward 70, color not yet red", rRetarget.Y, cRetarget, anim, rMid.Y)
	}
	rBlend, cBlend, _, _, anim := st.step(t0.Add(30*time.Millisecond), pos, row2Danger, false)
	if !anim || rBlend.Y <= rRetarget.Y || rBlend.Y >= 70 {
		t.Fatalf("retarget mid = Y=%.2f anim=%v; want between %.2f and 70", rBlend.Y, anim, rRetarget.Y)
	}
	if cBlend.R <= accent.R || cBlend.R >= danger.R {
		t.Fatalf("danger color blend mid = %+v; want R between %d and %d", cBlend, accent.R, danger.R)
	}
	rSettled, cSettled, _, vis, anim := st.step(t0.Add(130*time.Millisecond), pos, row2Danger, false)
	if !vis || anim || rSettled != row2Danger.rect || cSettled != danger {
		t.Fatalf("settled danger = rect=%v col=%v vis=%v anim=%v; want settled red at row2", rSettled, cSettled, vis, anim)
	}

	// 4. Long vertical jump across disabled items glides continuously at full alpha with quartic ease-out.
	rowFar := glassMenuPillTarget{active: true, rowID: 8, rect: ui.Rect{X: 6, Y: 262, W: 220, H: 30}, color: accent, radius: 8}
	rFarStart, cFarStart, _, vis, anim := st.step(t0.Add(140*time.Millisecond), pos, rowFar, false)
	if !vis || !anim {
		t.Fatalf("long jump start: vis=%v anim=%v; want visible & animating", vis, anim)
	}
	if rFarStart.Y <= row2Danger.rect.Y || rFarStart.Y >= rowFar.rect.Y {
		t.Fatalf("long jump start Y = %.2f; want on from %.2f toward %.2f", rFarStart.Y, row2Danger.rect.Y, rowFar.rect.Y)
	}
	if cFarStart.A != 255 {
		t.Fatalf("long jump start alpha = %d; want full 255 opacity", cFarStart.A)
	}
	rFarMid, _, _, vis, anim := st.step(t0.Add(160*time.Millisecond), pos, rowFar, false)
	if !vis || !anim || rFarMid.Y <= rFarStart.Y || rFarMid.Y >= 262 {
		t.Fatalf("long jump mid (20ms): Y=%.2f anim=%v; want fast quartic progress in (%.2f, 262)", rFarMid.Y, anim, rFarStart.Y)
	}
	rFarEnd, cFarEnd, _, _, anim := st.step(t0.Add(260*time.Millisecond), pos, rowFar, false)
	if anim || rFarEnd != rowFar.rect || cFarEnd != accent {
		t.Fatalf("long jump settled = rect=%v col=%v anim=%v; want settled at rowFar", rFarEnd, cFarEnd, anim)
	}

	// 5. Same-row scroll tracks immediately without lag.
	rowScrolled := rowFar
	rowScrolled.rect.Y -= 24
	rScr, _, _, _, anim := st.step(t0.Add(270*time.Millisecond), pos, rowScrolled, false)
	if anim || rScr != rowScrolled.rect {
		t.Fatalf("same-row scroll = rect=%v anim=%v; want immediate tracking at %v", rScr, anim, rowScrolled.rect)
	}

	// 6. Same-row color dim (entering submenu) transitions smoothly to parentHover.
	rowDim := rowScrolled
	rowDim.color = parentHover
	_, _, _, _, anim = st.step(t0.Add(280*time.Millisecond), pos, rowDim, false)
	if !anim {
		t.Fatal("expected color dim transition to animate")
	}
	_, cDimEnd, _, vis, anim := st.step(t0.Add(380*time.Millisecond), pos, rowDim, false)
	if !vis || anim || cDimEnd != parentHover {
		t.Fatalf("settled parent dim = col=%v vis=%v anim=%v; want %v", cDimEnd, vis, anim, parentHover)
	}

	// 7. Unhighlighting fades out smoothly and stops animating.
	_, _, _, vis, anim = st.step(t0.Add(390*time.Millisecond), pos, glassMenuPillTarget{}, false)
	if !vis || !anim {
		t.Fatalf("fade-out start: vis=%v anim=%v; want visible & animating", vis, anim)
	}
	_, _, _, vis, anim = st.step(t0.Add(470*time.Millisecond), pos, glassMenuPillTarget{}, false)
	if vis || anim {
		t.Fatalf("fade-out settled: vis=%v anim=%v; want hidden & stopped", vis, anim)
	}

	// 8. Re-anchoring panel (switching to another submenu) snaps without sliding.
	_, _, _, _, _ = st.step(t0.Add(480*time.Millisecond), pos, row0, false)
	_, _, _, _, _ = st.step(t0.Add(560*time.Millisecond), pos, row0, false)
	newPos := ui.Point{X: 200, Y: 220}
	rRe, _, _, vis, anim := st.step(t0.Add(570*time.Millisecond), newPos, row1, false)
	if !vis || anim || rRe != row1.rect {
		t.Fatalf("submenu re-anchor = rect=%v vis=%v anim=%v; want immediate snap at %v", rRe, vis, anim, row1.rect)
	}

	// 9. ReduceMotion snaps immediately with no extra animation frames.
	rRM, cRM, _, vis, anim := st.step(t0.Add(580*time.Millisecond), newPos, row2Danger, true)
	if !vis || anim || rRM != row2Danger.rect || cRM != danger {
		t.Fatalf("ReduceMotion = rect=%v col=%v vis=%v anim=%v; want immediate snap", rRM, cRM, vis, anim)
	}
}

func countAccentPixels(img *image.RGBA, r ui.Rect, accent ui.Color) int {
	n := 0
	x0, y0 := int(r.X)+4, int(r.Y)+4
	x1, y1 := int(r.X+r.W)-4, int(r.Y+r.H)-4
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			dr := int(c.R) - int(accent.R)
			dg := int(c.G) - int(accent.G)
			db := int(c.B) - int(accent.B)
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if dr <= 45 && dg <= 45 && db <= 45 {
				n++
			}
		}
	}
	return n
}

func TestGlassPopoverMenuSlidingPillSubmenuDimAndReduceMotion(t *testing.T) {
	accent := ui.RGB(16, 185, 129)
	makeTester := func(reduceMotion bool) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			th := *c.Theme()
			th.Accent = accent
			th.AccentText = ui.RGB(255, 255, 255)
			c.SetTheme(&th)
			btn := ui.Button(c, "菜单")
			btn.PopoverMenuButton(func(m *ui.Menu) {
				GlassMenuItem(m, iconCopy, "第一项").Chosen()
				GlassMenuItem(m, iconClipboard, "第二项").Chosen()
				GlassSubmenuItem(m, iconSquarePlus, "展开子菜单", func(sub *ui.Menu) {
					GlassMenuItem(sub, iconTable, "子项一").Chosen()
					GlassMenuItem(sub, iconCodeBlock, "子项二").Chosen()
				})
				GlassDangerMenuItem(m, iconTrash, "删除项").Chosen()
			}, GlassPopoverMenuButtonOptions(&th, Page{}))
		}, 640, 420)
		tt.SetDark(true)
		if reduceMotion {
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		}
		tt.Frame()
		return tt
	}

	// Normal motion: verify smooth sliding pill, submenu parent dimming, and danger red settle.
	tt := makeTester(false)
	if err := tt.Click("菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	r1, ok1 := tt.Find("第一项")
	r2, ok2 := tt.Find("第二项")
	rSub, ok3 := tt.Find("展开子菜单")
	rDel, ok4 := tt.Find("删除项")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("missing menu items: %v %v %v %v", ok1, ok2, ok3, ok4)
	}

	// Hover 第一项 and settle.
	tt.Move(r1.X+r1.W/2, r1.Y+r1.H/2)
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), r1, accent); got < 40 {
		t.Fatalf("settled 第一项 accent pixels = %d; want >= 40", got)
	}

	// Move to 第二项: at t=16ms pill is mid-flight (still partially overlapping gap / top of r2),
	// and after 120ms it settles cleanly on r2 with zero accent left on r1.
	tt.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	tt.Advance(20 * time.Millisecond)
	midImg := tt.Image()
	gapBand := ui.Rect{X: r1.X, Y: r1.Y + r1.H - 6, W: r1.W, H: 14}
	if got := countAccentPixels(midImg, gapBand, accent); got < 20 {
		t.Fatalf("expected sliding capsule across boundary at 20ms, got %d accent pixels in boundary band", got)
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	settledImg := tt.Image()
	if got := countAccentPixels(settledImg, r2, accent); got < 40 {
		t.Fatalf("settled 第二项 accent pixels = %d; want >= 40", got)
	}
	if got := countAccentPixels(settledImg, r1, accent); got > 0 {
		t.Fatalf("expected 第一项 cleared after settle, still had %d accent pixels", got)
	}

	// Hover 展开子菜单 -> move into 子项一: parent row dims out of bright accent while submenu item highlights.
	tt.Move(rSub.X+rSub.W/2, rSub.Y+rSub.H/2)
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	sub1, ok := tt.Find("子项一")
	if !ok {
		t.Fatalf("missing 子项一 in submenu; texts=%q", tt.Texts())
	}
	tt.Move(sub1.X+sub1.W/2, sub1.Y+sub1.H/2)
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	subImg := tt.Image()
	if got := countAccentPixels(subImg, sub1, accent); got < 40 {
		t.Fatalf("expected submenu item 子项一 highlighted with accent, got %d pixels", got)
	}
	if got := countAccentPixels(subImg, rSub, accent); got > 0 {
		t.Fatalf("expected parent submenu trigger 展开子菜单 to dim from bright accent to SurfaceHover, still had %d accent pixels", got)
	}

	// Move to 删除项: settles on crisp danger red.
	tt.Move(rDel.X+rDel.W/2, rDel.Y+rDel.H/2)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), rDel, ui.RGB(220, 38, 38)); got < 40 {
		t.Fatalf("settled 删除项 danger red pixels = %d; want >= 40", got)
	}

	// ReduceMotion: moving to 第二项 snaps immediately without advancing time.
	rm := makeTester(true)
	if err := rm.Click("菜单"); err != nil {
		t.Fatalf("open menu (ReduceMotion): %v", err)
	}
	rm.Frame()
	rm1, _ := rm.Find("第一项")
	rm2, _ := rm.Find("第二项")
	rm.Move(rm1.X+rm1.W/2, rm1.Y+rm1.H/2)
	rm.Frame()
	rm.Move(rm2.X+rm2.W/2, rm2.Y+rm2.H/2)
	rm.Frame()
	rmImg := rm.Image()
	if got := countAccentPixels(rmImg, rm2, accent); got < 40 {
		t.Fatalf("ReduceMotion immediate snap to 第二项 accent pixels = %d; want >= 40", got)
	}
	if got := countAccentPixels(rmImg, rm1, accent); got > 0 {
		t.Fatalf("ReduceMotion should leave 0 accent pixels on previous row 第一项, got %d", got)
	}
}

func TestGlassBodyContextMenuSlidingPillQuickStripAndSwatches(t *testing.T) {
	e := New("Hello world paragraph")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: c.Theme()})
	}, 960, 680)
	focus(e, tt)

	start := ui.UTF16Len("Hello ")
	end := ui.UTF16Len("Hello world")
	e.SetSelection(start, end)
	tt.Frame()
	rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: start, End: start})
	if !ok {
		t.Fatal("missing bounds for selection")
	}

	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	tt.Advance(150 * time.Millisecond)
	tt.Frame()

	boldR, ok1 := tt.Find("加粗")
	italicR, ok2 := tt.Find("斜体")
	copyR, ok3 := tt.Find("复制")
	pasteR, ok4 := tt.Find("粘贴")
	swatchR, ok5 := tt.Find("清除背景")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		t.Fatalf("missing body context menu items: %v %v %v %v %v", ok1, ok2, ok3, ok4, ok5)
	}

	// Hover across quick-format strip (horizontal glide), then down to rows, then onto swatch dot (fade out).
	tt.Move(boldR.X+boldR.W/2, boldR.Y+boldR.H/2)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	tt.Move(italicR.X+italicR.W/2, italicR.Y+italicR.H/2)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	tt.Move(copyR.X+copyR.W/2, copyR.Y+copyR.H/2)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	tt.Move(pasteR.X+pasteR.W/2, pasteR.Y+pasteR.H/2)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	// Hovering circular color swatch keeps menu open and fades pill out cleanly.
	tt.Move(swatchR.X+swatchR.W/2, swatchR.Y+swatchR.H/2)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if !e.ctxMenuOpen {
		t.Fatal("expected body context menu to remain open while hovering swatch")
	}
}

func TestGlassBodyContextMenuSubmenuParentDimming(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			e := New("Hello world paragraph")
			accent := ui.RGB(16, 185, 129)
			tt := ui.NewTester(func(c *ui.Context) {
				th := *c.Theme()
				th.Accent = accent
				th.AccentText = ui.RGB(255, 255, 255)
				c.SetTheme(&th)
				w, _ := c.Size()
				View(c, e, Options{Width: w, Theme: &th})
			}, 960, 680)
			tt.SetDark(dark)
			focus(e, tt)

			rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
			if !ok {
				t.Fatal("missing caret bounds")
			}
			tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()

			insertR, ok := tt.Find("插入元素")
			if !ok {
				t.Fatalf("missing 插入元素; texts=%q", tt.Texts())
			}

			// Hover 插入元素: bright accent capsule + submenu opens.
			tt.Move(insertR.X+insertR.W/2, insertR.Y+insertR.H/2)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			if got := countAccentPixels(tt.Image(), insertR, accent); got < 40 {
				t.Fatalf("expected bright accent capsule on 插入元素, got %d pixels", got)
			}

			tableR, ok := tt.Find("表格")
			if !ok {
				t.Fatalf("missing 表格 in 插入元素 submenu; texts=%q", tt.Texts())
			}

			// Move into submenu onto 表格: submenu item highlights with accent,
			// while parent 插入元素 dims out of bright accent to SurfaceHover.
			tt.Move(tableR.X+tableR.W/2, tableR.Y+tableR.H/2)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			subImg := tt.Image()
			if got := countAccentPixels(subImg, tableR, accent); got < 40 {
				t.Fatalf("expected bright accent capsule on submenu item 表格, got %d pixels", got)
			}
			if got := countAccentPixels(subImg, insertR, accent); got > 0 {
				t.Fatalf("expected parent 插入元素 to dim out of bright accent when submenu item is highlighted, still had %d accent pixels", got)
			}

			// Exit submenu via Left arrow (as in TC-03): submenu closes and parent
			// 插入元素 immediately restores its bright accent capsule.
			tt.Key(0, ui.KeyLeft)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			if got := countAccentPixels(tt.Image(), insertR, accent); got < 40 {
				t.Fatalf("expected 插入元素 to restore bright accent capsule after exiting submenu, got %d pixels", got)
			}

			// Re-enter submenu onto 表格, then jump straight to 全选 on main panel:
			// 全选 must immediately render bright accent (not dimmed SurfaceHover).
			tt.Key(0, ui.KeyRight)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			selectAllR, ok := tt.Find("全选")
			if !ok {
				t.Fatalf("missing 全选; texts=%q", tt.Texts())
			}
			tt.Move(selectAllR.X+selectAllR.W/2, selectAllR.Y+selectAllR.H/2)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			if got := countAccentPixels(tt.Image(), selectAllR, accent); got < 40 {
				t.Fatalf("expected 全选 to highlight with bright accent when jumping from submenu, got %d pixels", got)
			}
		})
	}
}

func TestGlassBodyContextMenuLeaveToClearAndKeyboard(t *testing.T) {
	e := New("Hello world paragraph")
	accent := ui.RGB(16, 185, 129)
	tt := ui.NewTester(func(c *ui.Context) {
		th := *c.Theme()
		th.Accent = accent
		th.AccentText = ui.RGB(255, 255, 255)
		c.SetTheme(&th)
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: &th})
	}, 960, 680)
	focus(e, tt)

	// Collapse selection so 剪切 / 复制 / 复制为纯文本 are disabled rows.
	rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	if !ok {
		t.Fatal("missing caret bounds")
	}
	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	tt.Advance(150 * time.Millisecond)
	tt.Frame()

	boldR, ok1 := tt.Find("加粗")
	copyR, ok2 := tt.Find("复制")
	pasteR, ok3 := tt.Find("粘贴")
	pastePlainR, ok4 := tt.Find("粘贴为纯文本")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("missing items: %v %v %v %v", ok1, ok2, ok3, ok4)
	}

	// 1. Hover 加粗 -> accent capsule visible.
	tt.Move(boldR.X+boldR.W/2, boldR.Y+boldR.H/2)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), boldR, accent); got < 40 {
		t.Fatalf("expected accent on 加粗, got %d pixels", got)
	}

	// 2. Move off 加粗 onto disabled 复制 -> highlight clears promptly.
	tt.Move(copyR.X+copyR.W/2, copyR.Y+copyR.H/2)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), boldR, accent); got > 0 {
		t.Fatalf("expected 加粗 highlight to clear when pointer moves onto disabled 复制, still had %d accent pixels", got)
	}

	// 3. Move onto 粘贴 -> appears cleanly on 粘贴.
	tt.Move(pasteR.X+pasteR.W/2, pasteR.Y+pasteR.H/2)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), pasteR, accent); got < 40 {
		t.Fatalf("expected accent on 粘贴, got %d pixels", got)
	}

	// 4. Move onto disabled 复制 again -> 粘贴 clears.
	tt.Move(copyR.X+copyR.W/2, copyR.Y+copyR.H/2)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), pasteR, accent); got > 0 {
		t.Fatalf("expected 粘贴 highlight to clear on disabled row, still had %d accent pixels", got)
	}

	// 5. While pointer stays on disabled 复制, keyboard Down advances highlight visibly.
	tt.Key(0, ui.KeyDown)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if got := countAccentPixels(tt.Image(), pastePlainR, accent); got < 40 {
		t.Fatalf("expected keyboard Down to highlight 粘贴为纯文本 while pointer rests on disabled row, got %d pixels", got)
	}
}
