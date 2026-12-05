package dbview

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	dbMenuPillDuration        = 80 * time.Millisecond
	dbMenuPillMaxDuration     = 120 * time.Millisecond
	dbMenuPillFadeInDuration  = 55 * time.Millisecond
	dbMenuPillFadeOutDuration = 45 * time.Millisecond
	// dbMenuPillLead is how far into a move the capsule already is on the
	// frame the highlight moves: the row's label changes color in that frame,
	// so the capsule must be most of the way under it, and it keeps up with a
	// pointer sweeping the rows instead of trailing behind it.
	dbMenuPillLead           = 0.25
	dbMenuPillLongDist       = float32(64)
	dbMenuPillReattachDist   = float32(48)
	dbMenuPillEntryAlpha     = float32(0.78)
	dbMenuPillReanchorThresh = float32(24)
	dbMenuRowRadius          = float32(8)
)

type dbMenuPillKey struct{}

type dbMenuPillTarget struct {
	active bool
	rowID  int
	rect   ui.Rect
	color  ui.Color
	radius float32
}

type dbMenuPillState struct {
	seenFrame bool
	panelPos  ui.Point

	hasTarget  bool
	targetRow  int
	targetRect ui.Rect
	targetCol  ui.Color
	targetRad  float32

	moving   bool
	quartic  bool
	start    time.Time
	dur      time.Duration
	fromRect ui.Rect
	fromCol  ui.Color
	fromA    float32
	toA      float32

	curRect ui.Rect
	curCol  ui.Color
	curA    float32
}

type dbMenuPanelFrame struct {
	level      int
	rowCount   int
	hasHi      bool
	hiItem     ui.Element
	hiRow      int
	hiDanger   bool
	hiResolved bool
	hiRect     ui.Rect
}

func (f *dbMenuPanelFrame) resolveTarget(panelRect ui.Rect, childHighlighted bool, accent, danger, parentHover ui.Color) dbMenuPillTarget {
	if f == nil || !f.hasHi {
		return dbMenuPillTarget{}
	}
	if !f.hiResolved {
		f.hiRect = f.hiItem.LayoutBounds()
		f.hiResolved = true
	}
	if f.hiRect.W <= 0 || f.hiRect.H <= 0 {
		return dbMenuPillTarget{}
	}
	col := accent
	switch {
	case childHighlighted:
		col = parentHover
	case f.hiDanger:
		col = danger
	}
	return dbMenuPillTarget{
		active: true,
		rowID:  f.hiRow,
		rect: ui.Rect{
			X: f.hiRect.X - panelRect.X,
			Y: f.hiRect.Y - panelRect.Y,
			W: f.hiRect.W,
			H: f.hiRect.H,
		},
		color:  col,
		radius: dbMenuRowRadius,
	}
}

func (st *dbMenuPillState) advance(now time.Time) {
	if !st.moving {
		return
	}
	elapsed := now.Sub(st.start)
	if st.dur <= 0 || elapsed >= st.dur {
		st.curRect = st.targetRect
		st.curCol = st.targetCol
		st.curA = st.toA
		st.moving = false
		return
	}
	if elapsed <= 0 {
		return
	}
	u := float32(elapsed) / float32(st.dur)
	inv := 1 - u
	k := 1 - inv*inv*inv
	if st.quartic {
		k = 1 - inv*inv*inv*inv
	}
	st.curRect = dbLerpRect(st.fromRect, st.targetRect, k)
	st.curCol = dbMixPremulColor(st.fromCol, st.targetCol, k)
	st.curA = st.fromA + (st.toA-st.fromA)*k
}

func (st *dbMenuPillState) step(now time.Time, panelPos ui.Point, tgt dbMenuPillTarget, reduceMotion bool) (rect ui.Rect, col ui.Color, rad float32, visible bool, animating bool) {
	if tgt.active && (tgt.rect.W <= 0 || tgt.rect.H <= 0) {
		tgt.active = false
	}
	reanchored := st.seenFrame && (dbAbs32(panelPos.X-st.panelPos.X) > dbMenuPillReanchorThresh || dbAbs32(panelPos.Y-st.panelPos.Y) > dbMenuPillReanchorThresh)

	if reduceMotion || !st.seenFrame || reanchored {
		st.seenFrame = true
		st.panelPos = panelPos
		st.moving = false
		if tgt.active {
			st.hasTarget = true
			st.targetRow = tgt.rowID
			st.targetRect = tgt.rect
			st.targetCol = tgt.color
			st.targetRad = tgt.radius
			st.curRect = tgt.rect
			st.curCol = tgt.color
			st.curA = 1
			st.toA = 1
			return st.curRect, st.curCol, st.targetRad, true, false
		}
		st.hasTarget = false
		st.curA = 0
		st.toA = 0
		return ui.Rect{}, ui.Color{}, 0, false, false
	}

	st.panelPos = panelPos
	st.advance(now)

	switch {
	case !tgt.active:
		if st.hasTarget {
			st.hasTarget = false
			if st.curA > 0.005 {
				st.moving = true
				st.quartic = false
				st.start = now
				st.dur = dbMenuPillFadeOutDuration
				st.fromRect = st.curRect
				st.targetRect = st.curRect
				st.fromCol = st.curCol
				st.targetCol = st.curCol
				st.fromA = st.curA
				st.toA = 0
			} else {
				st.curA = 0
				st.toA = 0
				st.moving = false
			}
		}

	case !st.hasTarget:
		st.hasTarget = true
		st.targetRow = tgt.rowID
		st.targetRect = tgt.rect
		st.targetCol = tgt.color
		st.targetRad = tgt.radius
		st.toA = 1
		reattachDist := float32(math.Hypot(float64(tgt.rect.X-st.curRect.X), float64(tgt.rect.Y-st.curRect.Y)))
		if st.curA <= 0.05 || reattachDist > dbMenuPillReattachDist {
			st.fromRect = tgt.rect
			st.curRect = tgt.rect
			st.fromCol = tgt.color
			st.curCol = tgt.color
			st.fromA = dbMenuPillEntryAlpha
			st.curA = dbMenuPillEntryAlpha
			st.start = now
			st.dur = dbMenuPillFadeInDuration
			st.quartic = false
			st.moving = true
		} else {
			st.beginMove(now, tgt)
		}

	case tgt.rowID == st.targetRow:
		dx := tgt.rect.X - st.targetRect.X
		dy := tgt.rect.Y - st.targetRect.Y
		if dx != 0 || dy != 0 || tgt.rect.W != st.targetRect.W || tgt.rect.H != st.targetRect.H {
			st.targetRect = tgt.rect
			if st.moving {
				st.fromRect.X += dx
				st.fromRect.Y += dy
				st.curRect.X += dx
				st.curRect.Y += dy
			} else {
				st.curRect = tgt.rect
			}
		}
		st.targetRad = tgt.radius
		if tgt.color != st.targetCol {
			st.fromRect = st.curRect
			st.fromCol = st.curCol
			st.fromA = st.curA
			st.targetCol = tgt.color
			st.toA = 1
			st.dur = dbMenuPillDuration
			st.start = now.Add(-time.Duration(float64(st.dur) * dbMenuPillLead))
			st.quartic = false
			st.moving = true
		}

	default:
		st.targetRow = tgt.rowID
		st.targetRect = tgt.rect
		st.targetCol = tgt.color
		st.targetRad = tgt.radius
		st.toA = 1
		st.beginMove(now, tgt)
	}

	// A move begun this frame shows its lead at once.
	st.advance(now)
	if st.curA <= 0.005 || st.curRect.W <= 0 || st.curRect.H <= 0 {
		return ui.Rect{}, ui.Color{}, 0, false, st.moving
	}
	return st.curRect, dbScaleColorAlpha(st.curCol, st.curA), st.targetRad, true, st.moving
}

func (st *dbMenuPillState) beginMove(now time.Time, tgt dbMenuPillTarget) {
	dy := tgt.rect.Y - st.curRect.Y
	dx := tgt.rect.X - st.curRect.X
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	st.fromRect = st.curRect
	st.fromCol = st.curCol
	st.fromA = st.curA
	st.curRect = st.fromRect
	st.curCol = st.fromCol
	st.curA = st.fromA
	dur := dbMenuPillDuration
	if dist > dbMenuPillLongDist {
		extra := (dist - dbMenuPillLongDist) / 360
		if extra > 1 {
			extra = 1
		}
		dur += time.Duration(extra * float32(dbMenuPillMaxDuration-dbMenuPillDuration))
		st.quartic = true
	} else {
		st.quartic = false
	}
	st.dur = dur
	st.start = now.Add(-time.Duration(float64(dur) * dbMenuPillLead))
	st.moving = true
}

func paintDBMenuPill(pt *ui.Painter, panelRect ui.Rect, panelRadius float32, st *dbMenuPillState, tgt dbMenuPillTarget) {
	if st == nil {
		return
	}
	rel, col, rad, visible, animating := st.step(pt.Now(), ui.Point{X: panelRect.X, Y: panelRect.Y}, tgt, pt.Preferences().ReduceMotion)
	if visible {
		clipRect := ui.Rect{
			X: panelRect.X + 1,
			Y: panelRect.Y + 1,
			W: max(panelRect.W-2, 0),
			H: max(panelRect.H-2, 0),
		}
		drawRect := ui.Rect{
			X: panelRect.X + rel.X,
			Y: panelRect.Y + rel.Y,
			W: rel.W,
			H: rel.H,
		}
		pt.Clip(clipRect, max(panelRadius-1, 0), func() {
			pt.Fill(drawRect, col, rad)
		})
	}
	if animating {
		pt.AnimationFrame()
	}
}

func dbAbs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func dbLerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{
		X: a.X + (b.X-a.X)*k,
		Y: a.Y + (b.Y-a.Y)*k,
		W: a.W + (b.W-a.W)*k,
		H: a.H + (b.H-a.H)*k,
	}
}

func dbMixPremulColor(a, b ui.Color, k float32) ui.Color {
	if k <= 0 {
		return a
	}
	if k >= 1 {
		return b
	}
	aa := float32(a.A) / 255
	ba := float32(b.A) / 255
	oa := aa + (ba-aa)*k
	if oa <= 0.0001 {
		return ui.Color{}
	}
	r := (float32(a.R)*aa + (float32(b.R)*ba-float32(a.R)*aa)*k) / oa
	g := (float32(a.G)*aa + (float32(b.G)*ba-float32(a.G)*aa)*k) / oa
	bl := (float32(a.B)*aa + (float32(b.B)*ba-float32(a.B)*aa)*k) / oa
	return ui.Color{
		R: dbClampByte(r),
		G: dbClampByte(g),
		B: dbClampByte(bl),
		A: dbClampByte(oa * 255),
	}
}

func dbScaleColorAlpha(c ui.Color, scale float32) ui.Color {
	if scale >= 1 {
		return c
	}
	if scale <= 0 {
		c.A = 0
		return c
	}
	c.A = dbClampByte(float32(c.A) * scale)
	return c
}

func dbClampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(float64(v)))
}
