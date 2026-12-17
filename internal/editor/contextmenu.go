package editor

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Ciao1019/ArcMD/internal/diag"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	uiglass "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	contextMenuWidth    float32 = 248
	contextSubMenuWidth float32 = 160
	contextMenuRadius   float32 = 14
	contextRowRadius    float32 = 8
	contextRowHeight    float32 = 30
	// contextSubMenuOffset offsets the submenu panel relative to its trigger
	// item: 6px parent padding + 1px parent border + 4px visible gap = 11 DIP.
	// AttachTo mirrors this offset automatically when flipping to the left.
	contextSubMenuOffset float32 = 11
)

// contextBgSwatches are the 7 quick-pick block background colors shown inline
// as circular dots inside the body context menu ("" clears the background).
var contextBgSwatches = []string{"", "purple", "red", "orange", "yellow", "green", "blue"}

type glassMenuPalette struct {
	dark           bool
	glassTint      ui.Color
	clarity        float32
	sheenTop       ui.Color
	sheenBot       ui.Color
	rimGrad        ui.LinearGradient
	shadow         ui.Color
	text           ui.Color
	icon           ui.Color
	muted          ui.Color
	disabled       ui.Color
	sep            ui.Color
	accent         ui.Color
	onAccent       ui.Color
	onAccentMuted  ui.Color
	dangerInk      ui.Color
	dangerFill     ui.Color
	onDanger       ui.Color
	quickActiveBg  ui.Color
	quickActiveInk ui.Color
	hoverBg        ui.Color
	ringColor      ui.Color
}

func glassMenuColors(t *ui.Theme, pg Page) glassMenuPalette {
	white := ui.RGB(255, 255, 255)
	black := ui.RGB(0, 0, 0)
	accent := pg.Marker
	if accent.A == 0 {
		accent = t.Accent
	}
	onAccent := pg.OnMarker
	if onAccent.A == 0 || (t.Dark && onAccent == t.Background) {
		onAccent = white
	}
	if pg.MenuAccent.A != 0 {
		accent, onAccent = pg.MenuAccent, white
	}
	dangerFill := ui.RGB(220, 38, 38)
	dangerInk := t.Danger
	if dangerInk.A == 0 {
		if t.Dark {
			dangerInk = ui.RGB(248, 113, 113)
		} else {
			dangerInk = dangerFill
		}
	}
	if t.Dark {
		text := t.Text.Mix(white, 0.22)
		return glassMenuPalette{
			dark:      true,
			glassTint: ui.RGBA(44, 47, 56, 0.44),
			clarity:   0.25,
			sheenTop:  white.Alpha(0.11),
			sheenBot:  white.Alpha(0.01),
			rimGrad: ui.LinearGradient{
				Angle: 145,
				Stops: []ui.GradientStop{
					{Color: white.Alpha(0.32), At: 0},
					{Color: white.Alpha(0.10), At: 0.48},
					{Color: white.Alpha(0.20), At: 1},
				},
			},
			shadow:         black.Alpha(0.50),
			text:           text,
			icon:           text.Alpha(0.86),
			muted:          text.Alpha(0.54),
			disabled:       text.Alpha(0.35),
			sep:            white.Alpha(0.13),
			accent:         accent,
			onAccent:       onAccent,
			onAccentMuted:  onAccent.Alpha(0.84),
			dangerInk:      dangerInk,
			dangerFill:     dangerFill,
			onDanger:       white,
			quickActiveBg:  accent.Alpha(0.26),
			quickActiveInk: accent.Mix(onAccent, 0.42),
			hoverBg:        white.Alpha(0.10),
			ringColor:      white.Alpha(0.92),
		}
	}
	popover := pg.Popover
	if popover.A == 0 {
		popover = white
	}
	icon := pg.CodeText
	if icon.A == 0 {
		icon = t.Text.Alpha(0.82)
	}
	muted := pg.Caption
	if muted.A == 0 {
		muted = t.TextMuted
	}
	return glassMenuPalette{
		dark:      false,
		glassTint: popover.Alpha(0.58),
		clarity:   0.20,
		sheenTop:  white.Alpha(0.42),
		sheenBot:  white.Alpha(0.06),
		rimGrad: ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.96), At: 0},
				{Color: t.Text.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.76), At: 1},
			},
		},
		shadow:         t.Text.Alpha(0.16),
		text:           t.Text,
		icon:           icon,
		muted:          muted,
		disabled:       t.Text.Alpha(0.34),
		sep:            t.Text.Alpha(0.09),
		accent:         accent,
		onAccent:       onAccent,
		onAccentMuted:  onAccent.Alpha(0.86),
		dangerInk:      dangerInk,
		dangerFill:     dangerFill,
		onDanger:       white,
		quickActiveBg:  accent.Alpha(0.14),
		quickActiveInk: accent,
		hoverBg:        t.Text.Alpha(0.06),
		ringColor:      t.Text.Alpha(0.72),
	}
}

func styleGlassSurface(panel ui.Element, pal glassMenuPalette, drawExtra ...func(*ui.Painter, ui.Rect)) ui.Element {
	var extra func(*ui.Painter, ui.Rect)
	if len(drawExtra) > 0 {
		extra = drawExtra[0]
	}
	return panel.Background(ui.Transparent).NoShadow().Radius(contextMenuRadius).
		Material(uiglass.Glass{Style: uiglass.Regular, Tint: pal.glassTint, Clarity: pal.clarity}).
		BorderWidth(1).BorderLinearGradient(pal.rimGrad).
		Shadow(0, 14, 34, -6, pal.shadow).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.FillGradient(r, ui.LinearGradient{
				Angle: 135,
				Stops: []ui.GradientStop{
					{Color: pal.sheenTop, At: 0},
					{Color: ui.Transparent, At: 0.50},
					{Color: pal.sheenBot, At: 1},
				},
			}, contextMenuRadius)
			if extra != nil {
				extra(pt, r)
			}
		}).
		Transition(popoverTransition)
}

// glassMenuTransition is how a glass menu's panel comes in: it fades and
// grows in, but neither slides nor resizes. MyGo shows every submenu of a
// level in one panel, so moving it smeared one submenu into the next across
// the rows the pointer passed. It has no Exit: a leaving copy would paint
// the submenu's DrawOver with an element of a past pass.
var glassMenuTransition = ui.ElementTransition{
	Duration: 110 * time.Millisecond,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.9, Scale: 0.96, Y: 3},
}

func styleGlassMenuPanel(panel ui.Element, width float32, pal glassMenuPalette, drawExtra ...func(*ui.Painter, ui.Rect)) {
	if width > 0 {
		panel.Width(width)
	} else {
		panel.MinWidth(196)
	}
	styleGlassSurface(panel.Padding(6).Gap(2), pal, drawExtra...).Transition(glassMenuTransition)
}

// Metrics of every glass menu, for hosts that build their own panels.
const (
	GlassMenuRadius    = contextMenuRadius
	GlassMenuRowRadius = contextRowRadius
	GlassMenuRowHeight = contextRowHeight
)

// GlassMenuLook is the palette every glass menu shares, for hosts that
// build their own menu panels (the app's "⋯" menu) to match the menus
// built here.
type GlassMenuLook struct {
	Text, Icon, Muted, Disabled, Separator ui.Color
	// Accent fills the highlighted row, OnAccent and OnAccentMuted are its
	// label and its shortcut; Hover is the fill of a row under the pointer
	// that is not highlighted, as an open submenu's parent.
	Accent, OnAccent, OnAccentMuted, Hover ui.Color
}

// GlassMenuLookOf is the palette of the glass menus on t with pg.
func GlassMenuLookOf(t *ui.Theme, pg Page) GlassMenuLook {
	pal := glassMenuColors(t, pg)
	return GlassMenuLook{
		Text: pal.text, Icon: pal.icon, Muted: pal.muted, Disabled: pal.disabled, Separator: pal.sep,
		Accent: pal.accent, OnAccent: pal.onAccent, OnAccentMuted: pal.onAccentMuted, Hover: t.SurfaceHover,
	}
}

// StyleGlassMenuPanel gives panel the surface of every glass menu (glass,
// rim, shadow, corners, padding and entrance) on t with pg; drawExtra
// paints over it, as a sliding highlight. The caller sets the width.
func StyleGlassMenuPanel(panel ui.Element, t *ui.Theme, pg Page, drawExtra ...func(*ui.Painter, ui.Rect)) ui.Element {
	return styleGlassSurface(panel.Padding(6).Gap(2), glassMenuColors(t, pg), drawExtra...).Transition(glassMenuTransition)
}

// glassPopover styles a custom overlay menu panel with the same Liquid Glass
// surface, rounded corner clipping, and focus-preserving behavior as the
// editor's context menus.
func (e *Editor) glassPopover(c *ui.Context, el ui.Element, drawExtra ...func(*ui.Painter, ui.Rect)) (ui.Element, glassMenuPalette) {
	pal := glassMenuColors(c.Theme(), e.page)
	return styleGlassSurface(el, pal, drawExtra...).Clip().KeepFocus(), pal
}

// glassDangerTracker bridges GlassDangerMenuItem (invoked during Menu build)
// to GlassPopoverMenuOptions.Item (invoked immediately after during drawn menu
// layout on the same UI thread) so hovered destructive items render a crisp
// red capsule without affecting non-danger rows or expanded submenu triggers.
var (
	glassDangerMu      sync.Mutex
	glassDangerTracker = struct {
		submenuDepth int
		hiActive     bool
		hiDepth      int
	}{hiDepth: -1}
)

func resetGlassDangerHighlight() {
	glassDangerMu.Lock()
	glassDangerTracker.submenuDepth = 0
	glassDangerTracker.hiActive = false
	glassDangerTracker.hiDepth = -1
	glassDangerMu.Unlock()
}

func consumeGlassDangerHighlight() (active bool, depth int) {
	glassDangerMu.Lock()
	active, depth = glassDangerTracker.hiActive, glassDangerTracker.hiDepth
	glassDangerTracker.hiActive = false
	glassDangerTracker.hiDepth = -1
	glassDangerMu.Unlock()
	return active, depth
}

func submenuAnchorOpenedLeft(at, self ui.Anchor) bool {
	return at == ui.AnchorTopStart || at == ui.AnchorBottomStart || at == ui.AnchorTopLeft || at == ui.AnchorBottomLeft ||
		self == ui.AnchorTopEnd || self == ui.AnchorBottomEnd || self == ui.AnchorTopRight || self == ui.AnchorBottomRight
}

func submenuAnchorOpenedBottom(at ui.Anchor) bool {
	return at == ui.AnchorBottomEnd || at == ui.AnchorBottomStart || at == ui.AnchorBottomLeft || at == ui.AnchorBottomRight
}

func applyGlassSubmenuGap(panel ui.Element, preferLeft bool) (openedLeft bool) {
	if preferLeft {
		panel.Attach(ui.AnchorTopStart, ui.AnchorTopEnd)
	}
	panel.AttachEdgeMargin(15)
	at, self := panel.AttachedAnchors()
	openedLeft = submenuAnchorOpenedLeft(at, self)
	openedBottom := submenuAnchorOpenedBottom(at)
	dx := contextSubMenuOffset
	if openedLeft {
		dx = -contextSubMenuOffset
	}
	dy := float32(-2)
	if openedBottom {
		dy = 2
	}
	panel.Left(dx).Top(dy).DrawOver(func(pt *ui.Painter, _ ui.Rect) {
		curAt, curSelf := panel.AttachedAnchors()
		if submenuAnchorOpenedLeft(curAt, curSelf) != openedLeft || submenuAnchorOpenedBottom(curAt) != openedBottom {
			pt.After(0)
		}
	})
	return openedLeft
}

// GlassPopoverMenuOptions returns Liquid Glass panel and row styling for
// ui.PopoverMenu, matching the editor's body context menu across light, dark,
// and custom paper themes.
func GlassPopoverMenuOptions(t *ui.Theme, pg Page) ui.PopoverMenuOptions {
	return glassPopoverMenuOptions(t, pg, false)
}

func glassPopoverMenuOptions(t *ui.Theme, pg Page, preferLeftSubmenus bool) ui.PopoverMenuOptions {
	resetGlassDangerHighlight()
	pal := glassMenuColors(t, pg)
	panelLevel := -1
	dangerActive := false
	dangerDepth := -1
	prevSubOpenedLeft := false
	var levels []*glassMenuPanelFrame
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			start := time.Now()
			panelLevel++
			defer diag.Slow("menu.panel", start, 2*time.Millisecond, func() string {
				return fmt.Sprintf("level=%d", panelLevel)
			})
			if panelLevel == 0 {
				dangerActive, dangerDepth = consumeGlassDangerHighlight()
				prevSubOpenedLeft = preferLeftSubmenus
				levels = levels[:0]
			}
			level := panelLevel
			frame := &glassMenuPanelFrame{level: level}
			levels = append(levels, frame)
			pillSt := ui.Local(panel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
			styleGlassMenuPanel(panel, 0, pal, func(pt *ui.Painter, r ui.Rect) {
				childHi := level+1 < len(levels) && levels[level+1].hasHi
				tgt := frame.resolveTarget(r, childHi, pal.accent, pal.dangerFill, t.SurfaceHover)
				paintGlassMenuPill(pt, r, contextMenuRadius, pillSt, tgt)
			})
			if panelLevel > 0 {
				prevSubOpenedLeft = applyGlassSubmenuGap(panel, prevSubOpenedLeft)
			}
		},
		Item: func(item ui.Element) {
			item.Height(contextRowHeight).Padding(0, 10).Radius(contextRowRadius)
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
					item.TextColor(pal.onDanger)
				}
			}
		},
	}
}

// GlassPopoverMenuButtonOptions returns Liquid Glass panel and row styling for
// ui.PopoverMenuButton, preserving optional anchor/open settings from base.
func GlassPopoverMenuButtonOptions(t *ui.Theme, pg Page, base ...ui.PopoverMenuButtonOptions) ui.PopoverMenuButtonOptions {
	var out ui.PopoverMenuButtonOptions
	if len(base) > 0 {
		out = base[0]
	}
	preferLeft := out.Self == ui.AnchorTopEnd || out.Self == ui.AnchorBottomEnd ||
		out.Self == ui.AnchorTopRight || out.Self == ui.AnchorBottomRight
	opts := glassPopoverMenuOptions(t, pg, preferLeft)
	out.Panel = opts.Panel
	out.Item = opts.Item
	return out
}

type glassEditRowSpec struct {
	icon     *ui.SVG
	shortcut string
}

func glassEditRowSpecs() []glassEditRowSpec {
	switch runtime.GOOS {
	case "darwin":
		return []glassEditRowSpec{
			{iconScissors, "⌘X"},
			{iconCopy, "⌘C"},
			{iconClipboard, "⌘V"},
			{iconSelectAll, "⌘A"},
		}
	case "windows":
		return []glassEditRowSpec{
			{iconUndo, "Ctrl+Z"},
			{iconScissors, "Ctrl+X"},
			{iconCopy, "Ctrl+C"},
			{iconClipboard, "Ctrl+V"},
			{iconTrash, "Del"},
			{iconSelectAll, "Ctrl+A"},
		}
	default:
		return []glassEditRowSpec{
			{iconScissors, "Ctrl+X"},
			{iconCopy, "Ctrl+C"},
			{iconClipboard, "Ctrl+V"},
			{iconTrash, "Del"},
			{iconSelectAll, "Ctrl+A"},
		}
	}
}

func glassReadOnlyEditRowSpecs() []glassEditRowSpec {
	if runtime.GOOS == "darwin" {
		return []glassEditRowSpec{
			{iconCopy, "⌘C"},
			{iconSelectAll, "⌘A"},
		}
	}
	return []glassEditRowSpec{
		{iconCopy, "Ctrl+C"},
		{iconSelectAll, "Ctrl+A"},
	}
}

// GlassEditMenuOptions returns Liquid Glass styling for ui.TextInput and
// ui.TextArea editing menus built with ui.Menu.EditItems, adding aligned
// vector Lucide icons and platform shortcut labels.
func GlassEditMenuOptions(t *ui.Theme, pg Page) ui.PopoverMenuOptions {
	pal := glassMenuColors(t, pg)
	specs := glassEditRowSpecs()
	roSpecs := glassReadOnlyEditRowSpecs()
	rowIdx := 0
	var frame *glassMenuPanelFrame
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			rowIdx = 0
			f := &glassMenuPanelFrame{}
			frame = f
			pillSt := ui.Local(panel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
			styleGlassMenuPanel(panel, 204, pal, func(pt *ui.Painter, r ui.Rect) {
				tgt := f.resolveTarget(r, false, pal.accent, pal.dangerFill, t.SurfaceHover)
				paintGlassMenuPill(pt, r, contextMenuRadius, pillSt, tgt)
			})
		},
		Item: func(item ui.Element) {
			idx := rowIdx
			rowIdx++
			item.Height(contextRowHeight).Padding(0, 64, 0, 33).Radius(contextRowRadius).FontSize(13)
			disabled := item.IsDisabled()
			highlighted := item.Highlighted()
			iconCol, mutCol := pal.icon, pal.muted
			switch {
			case disabled:
				iconCol, mutCol = pal.disabled, pal.disabled
			case highlighted:
				iconCol, mutCol = pal.onAccent, pal.onAccentMuted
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
	}
}

type glassEditMenuKey struct{}

type glassEditMenuState struct {
	wasOpen       bool
	closedOutside bool
}

// GlassTextInputWithMenu attaches a Liquid Glass editing context menu (with
// Lucide icons and platform shortcuts) to el and reports whether that menu
// currently owns focus (including the single pass while focus returns to el
// after choosing an edit command or pressing Escape). Blur-to-commit inline
// inputs should treat `in.Focused() || menuOpen` as focused so right-clicking
// inside the input never dismisses or commits the field.
func GlassTextInputWithMenu(el ui.Element, t *ui.Theme, pg Page) (ui.Element, bool) {
	st := ui.Local(el, glassEditMenuKey{}, func() glassEditMenuState { return glassEditMenuState{} })
	open := false
	opts := GlassEditMenuOptions(t, pg)
	origPanel := opts.Panel
	opts.Panel = func(panel ui.Element) {
		open = true
		if !st.wasOpen {
			st.closedOutside = false
			DismissNativeIME()
		} else if panel.PressedOutside() {
			st.closedOutside = true
		}
		if origPanel != nil {
			origPanel(panel)
		}
	}
	el.PopoverMenu(func(m *ui.Menu) { m.EditItems() }, opts)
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

// GlassTextInput attaches a Liquid Glass editing context menu (with Lucide
// icons and platform shortcuts) to a ui.TextInput or ui.TextArea element.
func GlassTextInput(el ui.Element, t *ui.Theme, pg Page) ui.Element {
	el, _ = GlassTextInputWithMenu(el, t, pg)
	return el
}

func (e *Editor) textInput(c *ui.Context, value *string) ui.Element {
	return GlassTextInput(ui.TextInput(c, value), c.Theme(), e.page)
}

func (e *Editor) textInputMenu(c *ui.Context, value *string) (ui.Element, bool) {
	return GlassTextInputWithMenu(ui.TextInput(c, value), c.Theme(), e.page)
}

func glassTextInput(c *ui.Context, value *string) ui.Element {
	return GlassTextInput(ui.TextInput(c, value), c.Theme(), Page{})
}

func glassTextArea(c *ui.Context, value *string) ui.Element {
	return GlassTextInput(ui.TextArea(c, value), c.Theme(), Page{})
}

func glassMenuItemContent(icon *ui.SVG, tint ui.Color, label string, reserveIcon, danger, checked bool) func(ui.MenuItemContent) {
	white := ui.RGB(255, 255, 255)
	return func(mc ui.MenuItemContent) {
		ui.Row(mc.Context).AlignItems(ui.Center).Gap(9).MinWidth(0).Children(func() {
			textCol := mc.Text
			if danger && mc.Highlighted && !mc.Disabled {
				textCol = white
			}
			if icon != nil {
				iconCol := textCol
				switch {
				case mc.Highlighted || mc.Disabled:
					iconCol = textCol
				case tint.A != 0:
					iconCol = tint
				case danger:
					iconCol = textCol
				default:
					iconCol = textCol.Alpha(0.84)
				}
				ui.Icon(mc.Context, icon).FontSize(14.5).TextColor(iconCol).Shrink(0)
			} else if reserveIcon {
				ui.Box(mc.Context).Size(14.5, 14.5).Shrink(0)
			}
			txt := ui.Text(mc.Context, label).FontSize(13).TextColor(textCol).SingleLine().MinWidth(0)
			if checked {
				// The check is in the label's color, as macOS draws it, so
				// that no menu shows a second accent beside its highlight.
				txt.Grow(1)
				ui.Icon(mc.Context, iconCheck).FontSize(13.5).TextColor(textCol).Shrink(0)
			}
		})
	}
}

// GlassMenuItem adds a menu item with a crisp vector Lucide icon (or aligned
// spacer when icon is nil) while preserving label matching for accessibility
// and ui.Tester.ChooseMenuItem.
func GlassMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return m.Item(label).Content(glassMenuItemContent(icon, ui.Color{}, label, true, false, false))
}

// GlassCheckMenuItem adds a toggle menu item with a leading vector Lucide icon
// and an inline trailing check glyph when checked is true. It avoids calling
// ui.MenuItem.Checked so MyGo does not prepend an empty 24-DIP left checkmark
// gutter across every row of an icon-bearing menu.
func GlassCheckMenuItem(m *ui.Menu, icon *ui.SVG, label string, checked bool) *ui.MenuItem {
	return m.Item(label).Content(glassMenuItemContent(icon, ui.Color{}, label, true, false, checked))
}

// GlassChoiceItem adds a text-only item, with the trailing check of
// GlassCheckMenuItem while checked, for menus whose items have no icons:
// its label starts at the row's edge instead of after an icon's room.
func GlassChoiceItem(m *ui.Menu, label string, checked bool) *ui.MenuItem {
	return m.Item(label).Content(glassMenuItemContent(nil, ui.Color{}, label, false, false, checked))
}

// GlassDangerMenuItem adds a destructive menu item that shows red text/icon at
// rest and switches to a crisp red capsule with white text/icon when hovered.
func GlassDangerMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	it := m.Item(label).Danger().Content(glassMenuItemContent(icon, ui.Color{}, label, true, true, false))
	if it.Highlighted() {
		glassDangerMu.Lock()
		glassDangerTracker.hiActive = true
		glassDangerTracker.hiDepth = glassDangerTracker.submenuDepth
		glassDangerMu.Unlock()
	}
	return it
}

// GlassMenuItemTinted adds a menu item with a softly tinted vector Lucide icon
// that switches cleanly to the highlight contrast color on hover.
func GlassMenuItemTinted(m *ui.Menu, icon *ui.SVG, tint ui.Color, label string) *ui.MenuItem {
	return m.Item(label).Content(glassMenuItemContent(icon, tint, label, true, false, false))
}

// GlassSubmenuItem adds a submenu trigger item with a crisp vector Lucide icon.
func GlassSubmenuItem(m *ui.Menu, icon *ui.SVG, label string, build func(*ui.Menu)) *ui.MenuItem {
	return m.Submenu(label, func(sub *ui.Menu) {
		start := time.Now()
		defer diag.Slow("menu.submenu", start, 3*time.Millisecond, func() string {
			return fmt.Sprintf("label=%q", label)
		})
		glassDangerMu.Lock()
		glassDangerTracker.submenuDepth++
		glassDangerMu.Unlock()
		defer func() {
			glassDangerMu.Lock()
			glassDangerTracker.submenuDepth--
			glassDangerMu.Unlock()
		}()
		build(sub)
	}).Content(glassMenuItemContent(icon, ui.Color{}, label, true, false, false))
}

// GlassColorMenuItem adds a menu item with a circular color dot (or a hollow
// neutral ring when none is true) beside label, and the trailing check of
// GlassCheckMenuItem while checked.
func GlassColorMenuItem(m *ui.Menu, fill ui.Color, none bool, label string, checked bool) *ui.MenuItem {
	return m.Item(label).Content(func(mc ui.MenuItemContent) {
		ui.Row(mc.Context).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
			dot := ui.Box(mc.Context).Size(10, 10).Radius(5).Shrink(0)
			if none {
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
				dot.Background(fill).Border(0.75, borderCol)
			}
			txt := ui.Text(mc.Context, label).FontSize(13).TextColor(mc.Text).SingleLine().MinWidth(0)
			if checked {
				txt.Grow(1)
				ui.Icon(mc.Context, iconCheck).FontSize(13.5).TextColor(mc.Text).Shrink(0)
			}
		})
	})
}

func glassMenuSeparator(c *ui.Context, pal glassMenuPalette) {
	ui.Box(c).Height(1).Margin(3, 6).Background(pal.sep).Shrink(0)
}

func glassSwatchDotColor(name string, pal glassMenuPalette, pg Page) (fill, checkInk, border ui.Color) {
	white := ui.RGB(255, 255, 255)
	darkInk := ui.RGB(28, 30, 36)
	if name == "" {
		if pal.dark {
			return ui.RGBA(206, 210, 218, 0.88), darkInk, white.Alpha(0.24)
		}
		return ui.RGBA(220, 224, 232, 0.95), darkInk, ui.RGBA(15, 23, 42, 0.16)
	}
	base := pg.TextColors[name]
	if base.A == 0 {
		base = pg.CellFills[name]
	}
	if pal.dark {
		fill = base.Mix(white, 0.34)
		return fill, darkInk, white.Alpha(0.16)
	}
	fill = base.Mix(white, 0.40)
	return fill, darkInk, ui.RGBA(15, 23, 42, 0.14)
}

func blockSupportsInlineFormat(b *document.Block) bool {
	if b == nil || literalBlock(b.Kind) || b.Kind == "rule" || isAtomicVisualBlock(b) {
		return false
	}
	return true
}

func (e *Editor) canInlineFormat() bool {
	if e.ReadOnly || len(e.blocks.ids) > 0 {
		return false
	}
	sel := e.Selection().Range
	a := e.Engine.LeafAt(sel.Start)
	if sel.Start == sel.End {
		return blockSupportsInlineFormat(a.Block)
	}
	z := e.Engine.LeafAt(sel.End)
	if a.Block == z.Block {
		return blockSupportsInlineFormat(a.Block)
	}
	for i := 0; i < e.Engine.LeafCount(); i++ {
		leaf := e.Engine.LeafAtIndex(i)
		if leaf.End <= sel.Start {
			continue
		}
		if leaf.Start >= sel.End {
			break
		}
		if blockSupportsInlineFormat(leaf.Block) {
			return true
		}
	}
	return false
}

func (e *Editor) closeTransientPopupsForContextMenu() {
	e.menuOpen, e.menuID, e.menuSub = false, "", ""
	e.slashOpen = false
	e.resetSlashSub()
	e.linkOpen = false
	e.annotatePanel = false
	e.selTurnOpen, e.selAlignOpen = false, false
	e.colorOpen, e.langOpen, e.listNumOpen = false, false, false
	e.cellFillOpen = false
	e.markPop = markPopover{}
}

type glassBodySubKey struct{}

type glassBodySubState struct {
	openRow int
	subHi   bool
}

type inlineImageContext struct {
	active bool
	at     int
	image  document.InlineImage
	link   string
	res    ImageResource
	origin ui.Rect
}

type bodyMenuRowOpts struct {
	iconTint ui.Color
	shortcut string
	disabled bool
	submenu  bool
	danger   bool
	checked  bool
}

func (e *Editor) bodyContextMenu(c *ui.Context, surface ui.Element, o Options, read func() string, write func(string)) {
	wasOpen := e.ctxMenuOpen
	m := ui.ContextMenuBase(c, surface, &e.ctxMenuOpen)
	if !wasOpen && e.ctxMenuOpen {
		e.contextCodeID = e.codeCardAt(e.pointer.X, e.pointer.Y)
		DismissNativeIME()
		e.UnmarkText()
		e.closeTransientPopupsForContextMenu()
		e.ctxInlineImg = inlineImageContext{}
		if obj, r, ok := e.inlineImageAtPoint(e.pointer.X, e.pointer.Y); ok {
			at := r.leaf.Start + obj.start
			selA, selZ := min(e.Anchor, e.Caret), max(e.Anchor, e.Caret)
			hasMultiSel := len(e.blocks.ids) > 0 || (selA != selZ && !(selA == at && selZ == r.leaf.Start+obj.end))
			if !hasMultiSel {
				surfB := surface.Bounds()
				origin := ui.Rect{
					X: surfB.X + r.x + obj.rect.X,
					Y: surfB.Y + r.y + obj.rect.Y - e.Scroll.Y,
					W: obj.rect.W,
					H: obj.rect.H,
				}
				e.ctxInlineImg = inlineImageContext{
					active: true,
					at:     at,
					image:  obj.image,
					link:   obj.imageLink,
					res:    obj.imageRes,
					origin: origin,
				}
			}
		}
	}
	if !m.Open() {
		e.ctxInlineImg = inlineImageContext{}
		return
	}

	t := c.Theme()
	pal := glassMenuColors(t, e.page)
	hasSelection := e.Anchor != e.Caret || len(e.blocks.ids) > 0
	hasCopyContent := hasSelection || e.noteSectionCopyChild() != nil
	noContent := e.Len() == 0 && len(e.blocks.ids) == 0

	// Resolve block background target: multi-block selection or caret block.
	var bgSupported bool
	var currentBg string
	var bgBlockID string
	blockIDs := e.BlockSelection()
	if !e.ReadOnly {
		if len(blockIDs) > 0 {
			bgSupported, currentBg = e.blocksBackgroundState(blockIDs)
		} else {
			leaf := e.Engine.LeafAt(e.Caret)
			if leaf.Block != nil && document.AllowsBlockBackground(leaf.Block.Kind) {
				bgSupported = true
				currentBg = leaf.Block.Background
				bgBlockID = leaf.Block.ID
			}
		}
	}

	var bmTarget *document.Block
	var bmMarked bool
	if e.bookmarks.toggle != nil {
		bmTarget = e.BookmarkTarget()
		if bmTarget != nil {
			_, bmMarked = e.bookmarks.marks[bmTarget.ID]
		}
	}

	var curPanelFrame *glassMenuPanelFrame
	var curHover *GlassMenuHover
	var subState *glassBodySubState
	curSubOpen := -1
	curSubHi := false

	menuRowOpts := func(item ui.Element, icon *ui.SVG, label string, opts bodyMenuRowOpts) (ui.Element, int) {
		item.Height(contextRowHeight).Padding(0, 10).Radius(contextRowRadius).
			AlignItems(ui.Center).Gap(10).Label(label).Disabled(opts.disabled).Shrink(0)
		if !opts.disabled {
			item.Cursor(ui.CursorPointer)
		}
		var rowID int
		if curPanelFrame != nil {
			rowID = curPanelFrame.rowCount
			curPanelFrame.rowCount++
		}
		fg, ic, mut := pal.text, opts.iconTint, pal.muted
		if opts.danger {
			fg, ic = pal.dangerInk, pal.dangerInk
		} else if ic.A == 0 {
			ic = pal.icon
		}
		holdSub := opts.submenu && subState != nil && curPanelFrame != nil && curPanelFrame.level == 0 && subState.openRow == rowID
		switch {
		case opts.disabled:
			fg, ic, mut = pal.disabled, pal.disabled, pal.disabled
		case curHover.ItemActive(item, rowID, opts.disabled, holdSub):
			dimmed := holdSub && subState.subHi
			pillCol := pal.accent
			if opts.danger {
				pillCol = pal.dangerFill
			} else if dimmed {
				pillCol = t.SurfaceHover
			}
			if curPanelFrame != nil {
				curPanelFrame.hasHi = true
				curPanelFrame.hiItem = item
				curPanelFrame.hiRow = rowID
				curPanelFrame.hiColor = pillCol
				curPanelFrame.hiDanger = opts.danger
			} else {
				item.Background(pillCol)
			}
			if !dimmed {
				if opts.danger {
					fg, ic, mut = pal.onDanger, pal.onDanger, pal.onDanger
				} else {
					fg, ic, mut = pal.onAccent, pal.onAccent, pal.onAccentMuted
				}
			}
		}
		item.Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(15).TextColor(ic)
			}
			ui.Text(c, label).FontSize(13).TextColor(fg).Grow(1).MinWidth(0).SingleLine()
			if opts.shortcut != "" {
				ui.Text(c, opts.shortcut).FontSize(11.5).TextColor(mut).NoWrap().Shrink(0).MarginStart(12)
			}
			if opts.checked {
				ui.Icon(c, iconCheck).FontSize(13).TextColor(fg).Shrink(0)
			}
			if opts.submenu {
				ui.Icon(c, iconChevronRight).FontSize(13).TextColor(mut).Shrink(0)
			}
		})
		return item, rowID
	}
	menuRow := func(item ui.Element, icon *ui.SVG, iconTint ui.Color, label, shortcut string, disabled, submenu bool) (ui.Element, int) {
		return menuRowOpts(item, icon, label, bodyMenuRowOpts{
			iconTint: iconTint,
			shortcut: shortcut,
			disabled: disabled,
			submenu:  submenu,
		})
	}

	m.Popup(func(panel ui.Element) {
		mainFrame := &glassMenuPanelFrame{level: 0}
		curPanelFrame = mainFrame
		curHover = LocalGlassMenuHover(panel)
		mainPill := ui.Local(panel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
		subState = ui.Local(panel, glassBodySubKey{}, func() glassBodySubState { return glassBodySubState{openRow: -1} })
		dimParent := subState.subHi
		styleGlassMenuPanel(panel, contextMenuWidth, pal, func(pt *ui.Painter, r ui.Rect) {
			tgt := mainFrame.resolveTarget(r, dimParent, pal.accent, pal.dangerFill, t.SurfaceHover)
			paintGlassMenuPill(pt, r, contextMenuRadius, mainPill, tgt)
		})

		if e.ctxInlineImg.active {
			imgCtx := e.ctxInlineImg
			src := imgCtx.image.URL
			isRemote := !imgCtx.res.Local && isRemoteHTTPImageURL(src)
			hasVisual := imgCtx.res.HasVisual()
			// Sync the latest inline image fields if the document still holds it.
			liveImg := imgCtx.image
			if img, _, ok := e.singleInlineImageInRange(ui.TextInputRange{Start: imgCtx.at, End: imgCtx.at + 1}); ok && img.URL == src {
				liveImg = img
			}

			openSubmenu := func(trigger ui.Element, rowID int, build func()) {
				m.Submenu(trigger, func(subPanel ui.Element) {
					curSubOpen = rowID
					savedFrame := curPanelFrame
					savedHover := curHover
					subFrame := &glassMenuPanelFrame{level: 1}
					curPanelFrame = subFrame
					curHover = LocalGlassMenuHover(subPanel)
					defer func() {
						curPanelFrame = savedFrame
						curHover = savedHover
					}()
					subPill := ui.Local(subPanel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
					styleGlassMenuPanel(subPanel, contextSubMenuWidth, pal, func(pt *ui.Painter, r ui.Rect) {
						tgt := subFrame.resolveTarget(r, false, pal.accent, pal.dangerFill, t.SurfaceHover)
						paintGlassMenuPill(pt, r, contextMenuRadius, subPill, tgt)
					})
					subPanel.AttachEdgeMargin(15).Margin(-7, 0, 0, 0).MarginStart(contextSubMenuOffset)
					build()
					curSubHi = subFrame.hasHi
				})
			}

			// 1. View & size.
			hasViewGroup := false
			if hasVisual {
				hasViewGroup = true
				zoomIt, _ := menuRow(m.Item(), iconMaximize, ui.Color{}, i18n.T("放大查看"), "", false, false)
				if zoomIt.Clicked() {
					name := strings.TrimSpace(liveImg.Alt)
					if name == "" {
						name = imageName(src)
					}
					e.openImageLightbox(c, name, imgCtx.res, imgCtx.origin, src, o)
				}
			} else if isRemote && o.ReloadImage != nil {
				hasViewGroup = true
				reloadIt, _ := menuRow(m.Item(), iconRefreshCW, ui.Color{}, i18n.T("重新加载"), "", false, false)
				if reloadIt.Clicked() {
					o.ReloadImage(src)
				}
			}
			if !e.ReadOnly && hasVisual {
				hasViewGroup = true
				sizeTrig, sizeRowID := menuRow(m.SubmenuItem(), iconFit, ui.Color{}, i18n.T("调整大小"), "", false, true)
				openSubmenu(sizeTrig, sizeRowID, func() {
					for _, sz := range []struct {
						label string
						w     float32
					}{
						{i18n.T("原始尺寸"), 0},
						{i18n.T("宽 64px"), 64},
						{i18n.T("宽 120px"), 120},
						{i18n.T("宽 240px"), 240},
						{i18n.T("宽 400px"), 400},
					} {
						checked := false
						if sz.w == 0 {
							checked = liveImg.Width == 0 && liveImg.Height == 0
						} else {
							checked = liveImg.Width == sz.w && liveImg.Height == 0
						}
						it, _ := menuRowOpts(m.Item(), nil, sz.label, bodyMenuRowOpts{checked: checked})
						if it.Clicked() {
							e.Engine.SetInlineImageSize(imgCtx.at, sz.w, 0)
							e.ready = false
							e.sync()
						}
					}
				})
			}

			// 2. Copy & export.
			absPath := ""
			if imgCtx.res.Local && o.ResolveImagePath != nil {
				absPath = o.ResolveImagePath(src)
			}
			mdText := inlineImageMarkdown(liveImg, imgCtx.link)
			if (hasVisual && (o.CopyImage != nil || o.SaveImageAs != nil)) || src != "" || absPath != "" || mdText != "" {
				if hasViewGroup {
					glassMenuSeparator(c, pal)
				}
				if hasVisual && o.CopyImage != nil {
					cpImg, _ := menuRow(m.Item(), iconCopy, ui.Color{}, i18n.T("复制图片"), "", false, false)
					if cpImg.Clicked() {
						o.CopyImage(src)
					}
				}
				if src != "" || absPath != "" || mdText != "" {
					cpMoreTrig, cpMoreRowID := menuRow(m.SubmenuItem(), iconLink, ui.Color{}, i18n.T("复制更多"), "", false, true)
					openSubmenu(cpMoreTrig, cpMoreRowID, func() {
						if src != "" {
							it, _ := menuRow(m.Item(), iconLink, ui.Color{}, imageCopyLinkLabel(src), "", false, false)
							if it.Clicked() {
								write(src)
							}
						}
						if absPath != "" {
							it, _ := menuRow(m.Item(), iconFolderOpen, ui.Color{}, i18n.T("复制绝对路径"), "", false, false)
							if it.Clicked() {
								write(absPath)
							}
						}
						if mdText != "" {
							it, _ := menuRow(m.Item(), iconFileCode, ui.Color{}, i18n.T("复制 Markdown"), "", false, false)
							if it.Clicked() {
								write(mdText)
							}
						}
					})
				}
				if hasVisual && o.SaveImageAs != nil {
					saveIt, _ := menuRow(m.Item(), iconDownload, ui.Color{}, i18n.T("另存为…"), "", false, false)
					if saveIt.Clicked() {
						o.SaveImageAs(src)
					}
				}
			}

			// 3. Edit & replace.
			canTransform := !e.ReadOnly && o.TransformImage != nil && imgCtx.res.Local && imgCtx.res.Bitmap != nil && len(imgCtx.res.Frames) == 0
			if !e.ReadOnly && (imgCtx.link != "" || canTransform || o.ReplaceInlineImage != nil) {
				glassMenuSeparator(c, pal)
				if imgCtx.link != "" {
					editLinkIt, _ := menuRow(m.Item(), iconPencil, ui.Color{}, i18n.T("编辑链接与说明…"), "", false, false)
					if editLinkIt.Clicked() {
						e.openLinkSpan(linkSpan{url: imgCtx.link, start: imgCtx.at, end: imgCtx.at + 1})
					}
				}
				if canTransform {
					rotTrig, rotRowID := menuRow(m.SubmenuItem(), iconRotateCw, ui.Color{}, i18n.T("旋转与翻转"), "", false, true)
					openSubmenu(rotTrig, rotRowID, func() {
						if it, _ := menuRow(m.Item(), iconRotateCw, ui.Color{}, i18n.T("顺时针旋转 90°"), "", false, false); it.Clicked() {
							o.TransformImage("", imgCtx.at, src, ImageRotateCW)
						}
						if it, _ := menuRow(m.Item(), iconRotateCcw, ui.Color{}, i18n.T("逆时针旋转 90°"), "", false, false); it.Clicked() {
							o.TransformImage("", imgCtx.at, src, ImageRotateCCW)
						}
						if it, _ := menuRow(m.Item(), iconRefreshCW, ui.Color{}, i18n.T("旋转 180°"), "", false, false); it.Clicked() {
							o.TransformImage("", imgCtx.at, src, ImageRotate180)
						}
						glassMenuSeparator(c, pal)
						if it, _ := menuRow(m.Item(), iconFlipHorizontal, ui.Color{}, i18n.T("水平翻转"), "", false, false); it.Clicked() {
							o.TransformImage("", imgCtx.at, src, ImageFlipH)
						}
						if it, _ := menuRow(m.Item(), iconFlipVertical, ui.Color{}, i18n.T("垂直翻转"), "", false, false); it.Clicked() {
							o.TransformImage("", imgCtx.at, src, ImageFlipV)
						}
					})
				}
				if o.ReplaceInlineImage != nil {
					repIt, _ := menuRow(m.Item(), iconImage, ui.Color{}, i18n.T("重新选择图片…"), "", false, false)
					if repIt.Clicked() {
						o.ReplaceInlineImage(imgCtx.at, src)
					}
				}
			}

			// 4. File & cloud actions.
			canUpload := !e.ReadOnly && o.UploadImageToHost != nil && imgCtx.res.Local && !isAbsoluteImageURL(src)
			canDownload := !e.ReadOnly && o.DownloadImageLocal != nil && isRemote
			hasTargetLink := imgCtx.link != "" && o.OpenLink != nil && safeLinkURL(imgCtx.link)
			hasFileGroup := (imgCtx.res.Local && (o.RevealImage != nil || o.OpenImageExternal != nil || canUpload)) ||
				(isRemote && (o.OpenImageExternal != nil || canDownload)) || hasTargetLink
			if hasFileGroup {
				glassMenuSeparator(c, pal)
				if imgCtx.res.Local {
					if o.RevealImage != nil {
						revIt, _ := menuRow(m.Item(), iconExternalLink, ui.Color{}, i18n.T("在文件夹中显示"), "", false, false)
						if revIt.Clicked() {
							o.RevealImage(src)
						}
					}
					if o.OpenImageExternal != nil {
						openExtIt, _ := menuRow(m.Item(), iconFolderOpen, ui.Color{}, i18n.T("用默认应用打开"), "", false, false)
						if openExtIt.Clicked() {
							o.OpenImageExternal(src)
						}
					}
					if canUpload {
						upIt, _ := menuRow(m.Item(), iconUploadCloud, ui.Color{}, i18n.T("上传到图床"), "", false, false)
						if upIt.Clicked() {
							o.UploadImageToHost("", imgCtx.at, src)
						}
					}
				} else if isRemote {
					if o.OpenImageExternal != nil {
						openBrIt, _ := menuRow(m.Item(), iconGlobe, ui.Color{}, i18n.T("在浏览器中打开"), "", false, false)
						if openBrIt.Clicked() {
							o.OpenImageExternal(src)
						}
					}
					if canDownload {
						dlIt, _ := menuRow(m.Item(), iconDownload, ui.Color{}, i18n.T("下载到本地附件"), "", false, false)
						if dlIt.Clicked() {
							o.DownloadImageLocal("", imgCtx.at, src)
						}
					}
				}
				if hasTargetLink {
					linkIt, _ := menuRow(m.Item(), iconExternalLink, ui.Color{}, i18n.T("打开目标链接"), "", false, false)
					if linkIt.Clicked() {
						o.OpenLink(strings.TrimSpace(imgCtx.link))
					}
				}
			}

			// 5. Delete.
			if !e.ReadOnly {
				glassMenuSeparator(c, pal)
				delIt, _ := menuRowOpts(m.Item(), iconTrash, i18n.T("删除"), bodyMenuRowOpts{danger: true})
				if delIt.Clicked() {
					e.Engine.DeleteInlineImage(imgCtx.at)
					e.ready = false
					e.sync()
					e.RequestFocus = true
				}
				if imgCtx.res.Local && o.CanTrashImage != nil && o.TrashImageFile != nil && o.CanTrashImage(src) {
					trashIt, _ := menuRowOpts(m.Item(), iconTrash, i18n.T("删除并移至废纸篓"), bodyMenuRowOpts{danger: true})
					if trashIt.Clicked() {
						if e.Engine.DeleteInlineImage(imgCtx.at) {
							o.TrashImageFile(src)
							e.ready = false
							e.sync()
						}
						e.RequestFocus = true
					}
				}
			}
			return
		}

		if e.canInlineFormat() {
			style := e.Engine.CurrentStyle()
			formatTip := func(name, command string) string {
				if command != "" {
					if combo := e.binding(command); combo.Valid() {
						return fmt.Sprintf("%s (%s)", name, combo.Label())
					}
				}
				return name
			}

			// Top quick-formatting icon strip (single compact row, keyboard Left/Right navigable).
			m.Group(func(row ui.Element) {
				row.Label(i18n.T("文本格式")).Gap(2).Padding(1, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center)
				quickBtn := func(key, label, tip string, icon *ui.SVG, active, checkable bool, run func()) {
					var btn ui.Element
					if checkable {
						btn = m.CheckItem(active)
					} else {
						btn = m.Item()
					}
					btnID := mainFrame.rowCount
					mainFrame.rowCount++
					btn.Size(30, 28).Radius(contextRowRadius).Center().
						Label(label).Tooltip(tip).Cursor(ui.CursorPointer)
					icColor := pal.icon
					switch {
					case curHover.ItemActive(btn, btnID, false, false):
						mainFrame.hasHi = true
						mainFrame.hiItem = btn
						mainFrame.hiRow = btnID
						mainFrame.hiColor = pal.accent
						icColor = pal.onAccent
					case active:
						btn.Background(pal.quickActiveBg)
						icColor = pal.quickActiveInk
					}
					btn.Children(func() {
						ui.Icon(c, icon).FontSize(15).TextColor(icColor)
					})
					if btn.Clicked() {
						run()
					}
				}
				quickBtn("bold", i18n.T("加粗"), formatTip(i18n.T("加粗"), "bold"), iconBold, style.Bold, true, func() {
					e.Wrap("**")
					e.RequestFocus = true
				})
				quickBtn("italic", i18n.T("斜体"), formatTip(i18n.T("斜体"), "italic"), iconItalic, style.Italic, true, func() {
					e.Wrap("*")
					e.RequestFocus = true
				})
				quickBtn("underline", i18n.T("下划线"), formatTip(i18n.T("下划线"), "underline"), iconUnderline, style.Underline, true, func() {
					e.Wrap("_")
					e.RequestFocus = true
				})
				quickBtn("strike", i18n.T("删除线"), formatTip(i18n.T("删除线"), "strike"), iconStrike, style.Strike, true, func() {
					e.Wrap("~~")
					e.RequestFocus = true
				})
				quickBtn("code", i18n.T("行内代码"), formatTip(i18n.T("行内代码"), "code"), iconCode, style.Code, true, func() {
					e.Wrap("`")
					e.RequestFocus = true
				})
				quickBtn("link", i18n.T("添加链接"), i18n.T("添加链接"), iconLink, style.Link != "", true, func() {
					e.EditLink()
				})
				quickBtn("clear", i18n.T("清除样式"), formatTip(i18n.T("清除样式"), "clear-format"), iconRemoveFormatting, false, false, func() {
					e.ClearFormatting()
				})
			})
			glassMenuSeparator(c, pal)
		}

		// Clipboard actions.
		if !e.ReadOnly {
			cut, _ := menuRow(m.Item(), iconScissors, ui.Color{}, i18n.T("剪切"), (Combo{Mods: ui.Cmd, Key: ui.KeyX}).Label(), !hasSelection, false)
			if cut.Clicked() {
				e.command("cut", read, write)
				e.RequestFocus = true
			}
		}
		copyItem, _ := menuRow(m.Item(), iconCopy, ui.Color{}, i18n.T("复制"), (Combo{Mods: ui.Cmd, Key: ui.KeyC}).Label(), !hasCopyContent, false)
		if copyItem.Clicked() {
			e.command("copy", read, write)
			e.RequestFocus = true
		}
		copyPlainKey := ""
		if combo := e.binding("copy-plain"); combo.Valid() {
			copyPlainKey = combo.Label()
		}
		copyPlainItem, _ := menuRow(m.Item(), iconFileDoc, ui.Color{}, i18n.T("复制为纯文本"), copyPlainKey, !hasCopyContent, false)
		if copyPlainItem.Clicked() {
			e.command("copyPlain", read, write)
			e.RequestFocus = true
		}
		if !e.ReadOnly {
			paste, _ := menuRow(m.Item(), iconClipboard, ui.Color{}, i18n.T("粘贴"), (Combo{Mods: ui.Cmd, Key: ui.KeyV}).Label(), false, false)
			if paste.Clicked() {
				e.command("paste", read, write)
				e.RequestFocus = true
			}
			pastePlain, _ := menuRow(m.Item(), iconClipboardType, ui.Color{}, i18n.T("粘贴为纯文本"), (Combo{Mods: ui.Cmd | ui.Shift, Key: ui.KeyV}).Label(), false, false)
			if pastePlain.Clicked() {
				e.command("pasteAndMatchStyle", read, write)
				e.RequestFocus = true
			}
		}

		if o.OnAskAssistant != nil {
			glassMenuSeparator(c, pal)
			selText := e.SelectedText()
			if strings.TrimSpace(selText) != "" {
				assistTrig, assistRowID := menuRow(m.SubmenuItem(), iconLaser, ui.Color{}, i18n.T("交给助手"), "", false, true)
				m.Submenu(assistTrig, func(subPanel ui.Element) {
					curSubOpen = assistRowID
					savedFrame := curPanelFrame
					savedHover := curHover
					subFrame := &glassMenuPanelFrame{level: 1}
					curPanelFrame = subFrame
					curHover = LocalGlassMenuHover(subPanel)
					defer func() {
						curPanelFrame = savedFrame
						curHover = savedHover
					}()
					subPill := ui.Local(subPanel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
					styleGlassMenuPanel(subPanel, max(contextSubMenuWidth, 180), pal, func(pt *ui.Painter, r ui.Rect) {
						tgt := subFrame.resolveTarget(r, false, pal.accent, pal.dangerFill, t.SurfaceHover)
						paintGlassMenuPill(pt, r, contextMenuRadius, subPill, tgt)
					})
					subPanel.AttachEdgeMargin(15).Margin(-7, 0, 0, 0).MarginStart(contextSubMenuOffset)
					addAssist := func(action, label string, icon *ui.SVG) {
						it, _ := menuRow(m.Item(), icon, ui.Color{}, label, "", false, false)
						if it.Clicked() {
							o.OnAskAssistant(action, selText)
						}
					}
					addAssist("polish", i18n.T("润色选区"), iconLaser)
					addAssist("rewrite", i18n.T("改写表达"), iconPencil)
					addAssist("translate", i18n.T("翻译选区"), iconGlobe)
					addAssist("summarize", i18n.T("总结选区"), iconFileDoc)
					glassMenuSeparator(c, pal)
					addAssist("ask", i18n.T("向助手提问…"), iconMessageCircle)
					curSubHi = subFrame.hasHi
				})
			} else {
				askItem, _ := menuRow(m.Item(), iconLaser, ui.Color{}, i18n.T("向助手提问…"), "", false, false)
				if askItem.Clicked() {
					o.OnAskAssistant("ask", "")
				}
			}
		}

		if bmTarget != nil || !e.ReadOnly {
			glassMenuSeparator(c, pal)

			// Bookmark toggle for the target block (also available on locked read-only pages).
			if bmTarget != nil {
				bmIcon := iconBookmark
				bmColor := ui.Color{}
				bmLabel := i18n.T("添加书签")
				if bmMarked {
					bmIcon = iconBookmarkFilled
					bmColor = pal.accent
					bmLabel = i18n.T("移除书签")
				}
				bm, _ := menuRow(m.Item(), bmIcon, bmColor, bmLabel, e.bookmarks.key, false, false)
				if bm.Clicked() {
					e.bookmarks.toggle(bmTarget.ID)
					e.RequestFocus = true
				}
			}

			if !e.ReadOnly {
				// Inline circular block background color swatches (KeepOpen for live glass preview).
				if bgSupported {
					m.Group(func(row ui.Element) {
						row.Label(i18n.T("块背景色")).Padding(4, 6).Justify(ui.SpaceBetween).AlignItems(ui.Center)
						for _, name := range contextBgSwatches {
							selected := currentBg == name
							label := i18n.T("清除背景")
							if name != "" {
								label = i18n.T("块背景色：") + ColorName(name, true)
							}
							dotID := mainFrame.rowCount
							mainFrame.rowCount++
							dot := m.RadioItem(selected).KeepOpen().Size(24, 24).Radius(12).Center().
								Label(label).Tooltip(strings.TrimPrefix(label, i18n.T("块背景色："))).Cursor(ui.CursorPointer)
							fill, checkInk, border := glassSwatchDotColor(name, pal, e.page)
							if curHover.ItemActive(dot, dotID, false, false) {
								dot.Border(1.5, pal.accent)
							} else if selected {
								dot.Border(1.5, pal.ringColor)
							}
							dot.Children(func() {
								circle := ui.Box(c).Size(18, 18).Radius(9).Center().Background(fill).Border(0.75, border)
								circle.Children(func() {
									if selected {
										ui.Icon(c, iconCheck).FontSize(11).TextColor(checkInk)
									}
								})
							})
							if dot.Clicked() {
								if len(blockIDs) > 0 {
									e.Engine.SetBlocksBackground(blockIDs, name)
								} else if bgBlockID != "" {
									e.Engine.SetBlockBackground(bgBlockID, name)
								}
								e.sync()
							}
						}
					})
				}

				// Insert submenu with softly tinted Lucide icons.
				insertTrigger, insertRowID := menuRow(m.SubmenuItem(), iconSquarePlus, ui.Color{}, i18n.T("插入元素"), "", false, true)
				m.Submenu(insertTrigger, func(subPanel ui.Element) {
					curSubOpen = insertRowID
					savedFrame := curPanelFrame
					savedHover := curHover
					subFrame := &glassMenuPanelFrame{level: 1}
					curPanelFrame = subFrame
					curHover = LocalGlassMenuHover(subPanel)
					defer func() {
						curPanelFrame = savedFrame
						curHover = savedHover
					}()
					subPill := ui.Local(subPanel, glassMenuPillKey{}, func() glassMenuPillState { return glassMenuPillState{} })
					styleGlassMenuPanel(subPanel, contextSubMenuWidth, pal, func(pt *ui.Painter, r ui.Rect) {
						tgt := subFrame.resolveTarget(r, false, pal.accent, pal.dangerFill, t.SurfaceHover)
						paintGlassMenuPill(pt, r, contextMenuRadius, subPill, tgt)
					})
					subPanel.AttachEdgeMargin(15).Margin(-7, 0, 0, 0).MarginStart(contextSubMenuOffset)
					addInsert := func(label, mdHint string, icon *ui.SVG, tintName string, run func()) {
						it, _ := menuRow(m.Item(), icon, e.tint(tintName), label, "", false, false)
						if mdHint != "" {
							it.Tooltip(label + "\n" + i18n.T("Markdown：") + i18n.T(mdHint))
						}
						if it.Clicked() {
							if len(blockIDs) > 0 {
								e.Engine.FocusBlock(blockIDs[len(blockIDs)-1])
								e.clearBlocks()
							}
							run()
							e.RequestFocus, e.reveal = true, true
							e.sync()
						}
					}
					addInsert(i18n.T("表格"), "", iconTable, "teal", func() {
						e.Engine.Insert(document.Table(3, 3))
					})
					addInsert(i18n.T("代码块"), "``` 空格", iconCodeBlock, "green", func() {
						e.Engine.Insert(document.NewBlock("code", ""))
					})
					addInsert(i18n.T("公式"), "$$", iconSigma, "teal", func() {
						e.Engine.Insert(document.NewBlock("math", ""))
					})
					addInsert(i18n.T("高亮块"), "", iconBulb, "orange", func() {
						e.Engine.Insert(document.NewBlock("callout", ""))
					})
					addInsert(i18n.T("引用"), "> 空格", iconQuote, "blue", func() {
						e.Engine.Insert(document.NewBlock("quote", ""))
					})
					addInsert(i18n.T("分隔线"), "---", iconRule, "orange", func() {
						e.Engine.Insert(document.NewBlock("rule", ""))
					})
					if e.attach != nil {
						addInsert(i18n.T("图片"), "", iconImage, "yellow", func() {
							e.attach()
						})
					}
					curSubHi = subFrame.hasHi
				})
			}
		}

		glassMenuSeparator(c, pal)

		selectAll, _ := menuRow(m.Item(), iconSelectAll, ui.Color{}, i18n.T("全选"), (Combo{Mods: ui.Cmd, Key: ui.KeyA}).Label(), noContent, false)
		if selectAll.Clicked() {
			if len(e.blocks.ids) > 0 {
				e.SelectAllBlocks()
			} else {
				e.SetSelection(0, e.Len())
				e.vertical = false
			}
			e.RequestFocus = true
		}
	})
	if subState != nil && (subState.openRow != curSubOpen || subState.subHi != curSubHi) {
		subState.openRow = curSubOpen
		subState.subHi = curSubHi
		c.AnimationFrame()
	}
}
