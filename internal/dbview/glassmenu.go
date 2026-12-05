package dbview

import (
	"runtime"
	"sync"
	"time"

	uiglass "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const dbSubMenuOffset float32 = 11

// menuAccent, when set, fills the highlighted row of every database menu,
// so they match the host's menus; zero is the theme's accent.
var menuAccent ui.Color

// SetMenuAccent sets the fill of the highlighted row of database menus to
// the host's menu accent (zero for the theme's accent). The host calls it
// on the UI thread as its accent changes.
func SetMenuAccent(c ui.Color) { menuAccent = c }

func menuAccentOf(t *ui.Theme) ui.Color {
	if menuAccent.A != 0 {
		return menuAccent
	}
	return t.Accent
}

// dbGlassTransition fades and grows a menu's panel in, as the editor's
// glass menus: it neither slides nor resizes, since MyGo shows every
// submenu of a level in one panel.
var dbGlassTransition = ui.ElementTransition{
	Duration: 110 * time.Millisecond,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.9, Scale: 0.96, Y: 3},
}

var (
	dbDangerMu      sync.Mutex
	dbDangerTracker = struct {
		submenuDepth int
		hiActive     bool
		hiDepth      int
	}{hiDepth: -1}
)

func resetDBDangerHighlight() {
	dbDangerMu.Lock()
	dbDangerTracker.submenuDepth = 0
	dbDangerTracker.hiActive = false
	dbDangerTracker.hiDepth = -1
	dbDangerMu.Unlock()
}

func consumeDBDangerHighlight() (active bool, depth int) {
	dbDangerMu.Lock()
	active, depth = dbDangerTracker.hiActive, dbDangerTracker.hiDepth
	dbDangerTracker.hiActive = false
	dbDangerTracker.hiDepth = -1
	dbDangerMu.Unlock()
	return active, depth
}

func dbSubmenuOpenedLeft(at, self ui.Anchor) bool {
	return at == ui.AnchorTopStart || at == ui.AnchorBottomStart || at == ui.AnchorTopLeft || at == ui.AnchorBottomLeft ||
		self == ui.AnchorTopEnd || self == ui.AnchorBottomEnd || self == ui.AnchorTopRight || self == ui.AnchorBottomRight
}

func dbSubmenuOpenedBottom(at ui.Anchor) bool {
	return at == ui.AnchorBottomEnd || at == ui.AnchorBottomStart || at == ui.AnchorBottomLeft || at == ui.AnchorBottomRight
}

func applyDBSubmenuGap(panel ui.Element, preferLeft bool) (openedLeft bool) {
	if preferLeft {
		panel.Attach(ui.AnchorTopStart, ui.AnchorTopEnd)
	}
	panel.AttachEdgeMargin(15)
	at, self := panel.AttachedAnchors()
	openedLeft = dbSubmenuOpenedLeft(at, self)
	openedBottom := dbSubmenuOpenedBottom(at)
	dx := dbSubMenuOffset
	if openedLeft {
		dx = -dbSubMenuOffset
	}
	dy := float32(-2)
	if openedBottom {
		dy = 2
	}
	panel.Left(dx).Top(dy).DrawOver(func(pt *ui.Painter, _ ui.Rect) {
		curAt, curSelf := panel.AttachedAnchors()
		if dbSubmenuOpenedLeft(curAt, curSelf) != openedLeft || dbSubmenuOpenedBottom(curAt) != openedBottom {
			pt.After(0)
		}
	})
	return openedLeft
}

func dbGlassPanelStyle(t *ui.Theme, width float32) func(ui.Element, ...func(*ui.Painter, ui.Rect)) {
	white := ui.RGB(255, 255, 255)
	black := ui.RGB(0, 0, 0)
	var (
		tint     ui.Color
		clarity  float32
		sheenTop ui.Color
		sheenBot ui.Color
		rimGrad  ui.LinearGradient
		shadow   ui.Color
	)
	if t.Dark {
		tint = ui.RGBA(44, 47, 56, 0.44)
		clarity = 0.25
		sheenTop = white.Alpha(0.11)
		sheenBot = white.Alpha(0.01)
		rimGrad = ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.32), At: 0},
				{Color: white.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.20), At: 1},
			},
		}
		shadow = black.Alpha(0.50)
	} else {
		tint = white.Alpha(0.58)
		clarity = 0.20
		sheenTop = white.Alpha(0.42)
		sheenBot = white.Alpha(0.06)
		rimGrad = ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.96), At: 0},
				{Color: t.Text.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.76), At: 1},
			},
		}
		shadow = t.Text.Alpha(0.16)
	}
	const radius float32 = 14
	return func(panel ui.Element, drawExtra ...func(*ui.Painter, ui.Rect)) {
		if width > 0 {
			panel.Width(width)
		} else {
			panel.MinWidth(188)
		}
		var extra func(*ui.Painter, ui.Rect)
		if len(drawExtra) > 0 {
			extra = drawExtra[0]
		}
		panel.Background(ui.Transparent).NoShadow().Radius(radius).Padding(6).Gap(2).
			Material(uiglass.Glass{Style: uiglass.Regular, Tint: tint, Clarity: clarity}).
			BorderWidth(1).BorderLinearGradient(rimGrad).
			Shadow(0, 14, 34, -6, shadow).
			Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.FillGradient(r, ui.LinearGradient{
					Angle: 135,
					Stops: []ui.GradientStop{
						{Color: sheenTop, At: 0},
						{Color: ui.Transparent, At: 0.50},
						{Color: sheenBot, At: 1},
					},
				}, radius)
				if extra != nil {
					extra(pt, r)
				}
			}).
			Transition(dbGlassTransition)
	}
}

func dbGlassMenuOptions(c *ui.Context) ui.PopoverMenuOptions {
	return dbGlassMenuOptionsWithDir(c, false)
}

func dbGlassMenuOptionsWithDir(c *ui.Context, preferLeftSubmenus bool) ui.PopoverMenuOptions {
	resetDBDangerHighlight()
	t := c.Theme()
	stylePanel := dbGlassPanelStyle(t, 0)
	dangerFill := ui.RGB(220, 38, 38)
	white := ui.RGB(255, 255, 255)
	panelLevel := -1
	dangerActive := false
	dangerDepth := -1
	prevSubOpenedLeft := false
	var levels []*dbMenuPanelFrame
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			panelLevel++
			if panelLevel == 0 {
				dangerActive, dangerDepth = consumeDBDangerHighlight()
				prevSubOpenedLeft = preferLeftSubmenus
				levels = levels[:0]
			}
			level := panelLevel
			frame := &dbMenuPanelFrame{level: level}
			levels = append(levels, frame)
			pillSt := ui.Local(panel, dbMenuPillKey{}, func() dbMenuPillState { return dbMenuPillState{} })
			stylePanel(panel, func(pt *ui.Painter, r ui.Rect) {
				childHi := level+1 < len(levels) && levels[level+1].hasHi
				tgt := frame.resolveTarget(r, childHi, menuAccentOf(t), dangerFill, t.SurfaceHover)
				paintDBMenuPill(pt, r, 14, pillSt, tgt)
			})
			if panelLevel > 0 {
				prevSubOpenedLeft = applyDBSubmenuGap(panel, prevSubOpenedLeft)
			}
		},
		Item: func(item ui.Element) {
			item.Height(30).Padding(0, 10).Radius(8)
			if panelLevel < 0 || panelLevel >= len(levels) {
				return
			}
			frame := levels[panelLevel]
			idx := frame.rowCount
			frame.rowCount++
			if item.Highlighted() && !item.IsDisabled() {
				isDanger := dangerActive && panelLevel == dangerDepth
				frame.hasHi = true
				frame.hiItem = item
				frame.hiRow = idx
				frame.hiDanger = isDanger
				item.Background(ui.Transparent)
				if isDanger {
					item.TextColor(white)
				}
			}
		},
	}
}

func dbGlassMenuBtnOptions(c *ui.Context, base ...ui.PopoverMenuButtonOptions) ui.PopoverMenuButtonOptions {
	var out ui.PopoverMenuButtonOptions
	if len(base) > 0 {
		out = base[0]
	}
	preferLeft := out.Self == ui.AnchorTopEnd || out.Self == ui.AnchorBottomEnd ||
		out.Self == ui.AnchorTopRight || out.Self == ui.AnchorBottomRight
	opts := dbGlassMenuOptionsWithDir(c, preferLeft)
	out.Panel = opts.Panel
	out.Item = opts.Item
	return out
}

type dbEditRowSpec struct {
	icon     *ui.SVG
	shortcut string
}

func dbEditRowSpecs() []dbEditRowSpec {
	switch runtime.GOOS {
	case "darwin":
		return []dbEditRowSpec{
			{iconScissors, "⌘X"},
			{iconCopy, "⌘C"},
			{iconClipboard, "⌘V"},
			{iconSelectAll, "⌘A"},
		}
	case "windows":
		return []dbEditRowSpec{
			{iconUndo, "Ctrl+Z"},
			{iconScissors, "Ctrl+X"},
			{iconCopy, "Ctrl+C"},
			{iconClipboard, "Ctrl+V"},
			{iconTrash, "Del"},
			{iconSelectAll, "Ctrl+A"},
		}
	default:
		return []dbEditRowSpec{
			{iconScissors, "Ctrl+X"},
			{iconCopy, "Ctrl+C"},
			{iconClipboard, "Ctrl+V"},
			{iconTrash, "Del"},
			{iconSelectAll, "Ctrl+A"},
		}
	}
}

func dbReadOnlyEditRowSpecs() []dbEditRowSpec {
	if runtime.GOOS == "darwin" {
		return []dbEditRowSpec{
			{iconCopy, "⌘C"},
			{iconSelectAll, "⌘A"},
		}
	}
	return []dbEditRowSpec{
		{iconCopy, "Ctrl+C"},
		{iconSelectAll, "Ctrl+A"},
	}
}

type dbEditMenuKey struct{}

type dbEditMenuState struct {
	wasOpen       bool
	closedOutside bool
}

func dbGlassInputWithMenu(c *ui.Context, el ui.Element) (ui.Element, bool) {
	st := ui.Local(el, dbEditMenuKey{}, func() dbEditMenuState { return dbEditMenuState{} })
	open := false
	t := c.Theme()
	stylePanel := dbGlassPanelStyle(t, 204)
	specs := dbEditRowSpecs()
	roSpecs := dbReadOnlyEditRowSpecs()
	white := ui.RGB(255, 255, 255)
	textCol := t.Text
	if t.Dark {
		textCol = t.Text.Mix(white, 0.22)
	}
	onAccent := t.AccentText
	if onAccent.A == 0 {
		onAccent = white
	}
	rowIdx := 0
	var frame *dbMenuPanelFrame
	el.PopoverMenu(func(m *ui.Menu) { m.EditItems() }, ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			open = true
			if !st.wasOpen {
				st.closedOutside = false
				dismissNativeIME()
			} else if panel.PressedOutside() {
				st.closedOutside = true
			}
			rowIdx = 0
			f := &dbMenuPanelFrame{}
			frame = f
			pillSt := ui.Local(panel, dbMenuPillKey{}, func() dbMenuPillState { return dbMenuPillState{} })
			stylePanel(panel, func(pt *ui.Painter, r ui.Rect) {
				tgt := f.resolveTarget(r, false, menuAccentOf(t), ui.RGB(220, 38, 38), t.SurfaceHover)
				paintDBMenuPill(pt, r, 14, pillSt, tgt)
			})
		},
		Item: func(item ui.Element) {
			idx := rowIdx
			rowIdx++
			item.Height(30).Padding(0, 64, 0, 33).Radius(8).FontSize(13)
			disabled := item.IsDisabled()
			highlighted := item.Highlighted()
			iconCol, mutCol := textCol.Alpha(0.84), textCol.Alpha(0.54)
			switch {
			case disabled:
				iconCol, mutCol = textCol.Alpha(0.35), textCol.Alpha(0.35)
			case highlighted:
				iconCol, mutCol = onAccent, onAccent.Alpha(0.84)
				if frame != nil {
					frame.hasHi = true
					frame.hiItem = item
					frame.hiRow = idx
					item.Background(ui.Transparent)
				}
			}
			item.Draw(func(pt *ui.Painter, r ui.Rect) {
				activeSpecs := specs
				if rowIdx == len(roSpecs) {
					activeSpecs = roSpecs
				}
				if idx >= len(activeSpecs) {
					return
				}
				spec := activeSpecs[idx]
				if spec.icon != nil {
					pt.Icon(spec.icon, ui.Rect{X: r.X + 10, Y: r.Y + (r.H-14.5)/2, W: 14.5, H: 14.5}, iconCol)
				}
				if spec.shortcut != "" {
					sw, sh := pt.MeasureText(0, ui.Span{Text: spec.shortcut, Size: 11.5})
					pt.Text(r.X+r.W-10-sw, r.Y+(r.H-sh)/2, spec.shortcut, 11.5, mutCol)
				}
			})
		},
	})
	if open {
		st.wasOpen = true
		return el, true
	}
	if st.wasOpen {
		outside := st.closedOutside
		st.wasOpen = false
		st.closedOutside = false
		if !outside {
			el.Focus()
			return el, true
		}
	}
	return el, false
}

func dbGlassInput(c *ui.Context, el ui.Element) ui.Element {
	el, _ = dbGlassInputWithMenu(c, el)
	return el
}

func dbTextInput(c *ui.Context, value *string) ui.Element {
	return dbGlassInput(c, ui.TextInput(c, value))
}

func dbTextInputMenu(c *ui.Context, value *string) (ui.Element, bool) {
	return dbGlassInputWithMenu(c, ui.TextInput(c, value))
}

func dbTextArea(c *ui.Context, value *string) ui.Element {
	return dbGlassInput(c, ui.TextArea(c, value))
}

func dbMenuItemContent(icon *ui.SVG, label string, danger bool) func(ui.MenuItemContent) {
	white := ui.RGB(255, 255, 255)
	return func(mc ui.MenuItemContent) {
		ui.Row(mc.Context).AlignItems(ui.Center).Gap(9).MinWidth(0).Children(func() {
			textCol := mc.Text
			if danger && mc.Highlighted && !mc.Disabled {
				textCol = white
			}
			if icon != nil {
				iconCol := textCol
				if !mc.Highlighted && !mc.Disabled && !danger {
					iconCol = textCol.Alpha(0.84)
				}
				ui.Icon(mc.Context, icon).FontSize(14.5).TextColor(iconCol).Shrink(0)
			} else {
				ui.Box(mc.Context).Size(14.5, 14.5).Shrink(0)
			}
			ui.Text(mc.Context, label).FontSize(13).TextColor(textCol).SingleLine().MinWidth(0)
		})
	}
}

func dbMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return m.Item(label).Content(dbMenuItemContent(icon, label, false))
}

func dbDangerMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	it := m.Item(label).Danger().Content(dbMenuItemContent(icon, label, true))
	if it.Highlighted() {
		dbDangerMu.Lock()
		dbDangerTracker.hiActive = true
		dbDangerTracker.hiDepth = dbDangerTracker.submenuDepth
		dbDangerMu.Unlock()
	}
	return it
}

func dbSubmenuItem(m *ui.Menu, icon *ui.SVG, label string, build func(*ui.Menu)) *ui.MenuItem {
	return m.Submenu(label, func(sub *ui.Menu) {
		dbDangerMu.Lock()
		dbDangerTracker.submenuDepth++
		dbDangerMu.Unlock()
		defer func() {
			dbDangerMu.Lock()
			dbDangerTracker.submenuDepth--
			dbDangerMu.Unlock()
		}()
		build(sub)
	}).Content(dbMenuItemContent(icon, label, false))
}

func dbColorMenuItem(m *ui.Menu, dark bool, colorName string) *ui.MenuItem {
	label := colorLabel(colorName)
	dotCol := StatusDotColor(dark, colorName)
	isDefault := colorName == "default"
	return m.Item(label).Content(func(mc ui.MenuItemContent) {
		ui.Row(mc.Context).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
			dot := ui.Box(mc.Context).Size(10, 10).Radius(5).Shrink(0)
			if isDefault {
				ring := mc.Text.Alpha(0.45)
				if mc.Highlighted {
					ring = ui.RGB(255, 255, 255).Alpha(0.80)
				}
				dot.Border(1.25, ring)
			} else {
				borderCol := mc.Text.Alpha(0.18)
				if mc.Highlighted {
					borderCol = ui.RGB(255, 255, 255).Alpha(0.55)
				}
				dot.Background(dotCol).Border(0.75, borderCol)
			}
			ui.Text(mc.Context, label).FontSize(13).TextColor(mc.Text).SingleLine().MinWidth(0)
		})
	})
}
