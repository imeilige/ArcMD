package editor

import (
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func parseListStartInput(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 999999 {
		return 0, false
	}
	return n, true
}

func (e *Editor) numberedMarkerLabel(r row) string {
	indent := r.leaf.Block.Indent
	if e.mapListNumber > 0 {
		indent = e.mapListIndent
	}
	return listNumber(max(1, r.number), indent) + "."
}

// The marker's right edge and line height are independent of text width.
// Reject pointer hits outside them before shaping the label.
func numberedMarkerLine(r row, line ui.Rect, z float32) ui.Rect {
	return ui.Rect{X: r.x - 2*z, Y: r.y + line.Y, H: max(line.H, 26*z)}
}

func numberedMarkerBox(line ui.Rect, label string, z float32) ui.Rect {
	w, _ := ui.ShapeRichText([]ui.Span{{Text: label, Size: 16 * z, Features: "tnum"}}, ui.Font{Size: 16 * z}, 0).Size()
	line.W = max(22*z, w+8*z)
	line.X -= line.W
	return line
}

func (e *Editor) numberedMarkerRect(r row) ui.Rect {
	if r.leaf.Block == nil || r.leaf.Block.Kind != "numbered" || r.layout == nil {
		return ui.Rect{}
	}
	z := e.zoomFactor()
	return numberedMarkerBox(numberedMarkerLine(r, r.layout.Caret(0), z), e.numberedMarkerLabel(r), z)
}

func (e *Editor) numberedMarkerHit(r row, x, y float32) ui.Rect {
	if r.leaf.Block == nil || r.leaf.Block.Kind != "numbered" || r.layout == nil {
		return ui.Rect{}
	}
	dx, dy := e.visualOffset(r)
	z := e.zoomFactor()
	if x > r.x-2*z+dx {
		return ui.Rect{}
	}
	line := numberedMarkerLine(r, r.layout.Caret(0), z)
	if y < line.Y+dy || y > line.Y+dy+line.H {
		return ui.Rect{}
	}
	box := numberedMarkerBox(line, e.numberedMarkerLabel(r), z)
	if x < box.X+dx || x > box.X+dx+box.W {
		return ui.Rect{}
	}
	return box
}

func (e *Editor) hoveredNumberedMarker() *row {
	if e.ReadOnly || e.printing || !e.pointerInside {
		return nil
	}
	for i := range e.visibleRows(1) {
		r := *e.indexedRow(i)
		if e.numberedMarkerHit(r, e.pointer.X, e.pointer.Y).W > 0 {
			return &r
		}
	}
	return nil
}

func (e *Editor) clickNumberedMarker(x, y float32) bool {
	if e.ReadOnly || e.printing {
		return false
	}
	for i := range e.visibleRows(1) {
		r := *e.indexedRow(i)
		if box := e.numberedMarkerHit(r, x, y); box.W > 0 {
			e.FocusBlock(r.leaf.Block.ID)
			e.openListNumPopover(r.leaf.Block.ID, r.number, box, false)
			return true
		}
	}
	return false
}

func (e *Editor) listNumInfo(id string) (b *document.Block, curNum, prevNum int, adjacent bool) {
	slice, idx := e.Engine.BlockSlice(id)
	if idx < 0 || idx >= len(slice) {
		return nil, 0, 0, false
	}
	b = slice[idx]
	if b == nil || b.Kind != "numbered" {
		return nil, 0, 0, false
	}
	nums := document.ListNumbers(slice[:idx+1])
	curNum = nums[idx]
	prevNum, adjacent = document.PreviousListNumber(slice, idx)
	return b, curNum, prevNum, adjacent
}

func (e *Editor) openListNumPopover(id string, curNum int, at ui.Rect, focusInput bool) {
	if e.ReadOnly || id == "" {
		return
	}
	if curNum <= 0 {
		if _, n, _, _ := e.listNumInfo(id); n > 0 {
			curNum = n
		}
	}
	e.menuOpen, e.menuSub = false, ""
	e.colorOpen, e.langOpen, e.slashOpen = false, false, false
	e.listNumOpen = true
	e.listNumOpened = false
	e.listNumID = id
	e.listNumAt = at
	e.listNumText = strconv.Itoa(max(1, curNum))
	e.listNumFocusInput = focusInput
	e.listNumRevision = e.Revision()
}

func (e *Editor) listNumPopover(c *ui.Context, surface ui.Element) {
	if !e.listNumOpen || e.ReadOnly {
		return
	}
	if e.Revision() != e.listNumRevision || c.Shortcut(0, ui.KeyEscape) {
		e.listNumOpen = false
		e.RequestFocus = true
		return
	}
	b, curNum, prevNum, adjacent := e.listNumInfo(e.listNumID)
	if b == nil {
		e.listNumOpen = false
		return
	}
	showContinue := prevNum > 0 && (!adjacent || b.Start > 0)
	showRestart := curNum > 1

	popW := float32(236)
	popH := float32(94)
	if showContinue {
		popH += 32
	}
	if showRestart {
		popH += 32
	}
	if showContinue || showRestart {
		popH += 9
	}

	bounds := e.surfaceBounds(surface)
	windowW, windowH := c.Size()
	anchor := ui.Rect{
		X: bounds.X + e.listNumAt.X,
		Y: bounds.Y + e.listNumAt.Y + e.ownerVisualDY(e.listNumID),
		W: e.listNumAt.W,
		H: e.listNumAt.H,
	}
	x, y, _ := placeMenu(anchor, popW, popH, 6, windowW, windowH)

	t := c.Theme()
	ui.Overlay(c, func() {
		panel := ui.Column(c.Key("list-num-popover")).Absolute().Left(x).Top(y).Width(popW).
			Padding(8).Gap(2).Background(e.page.Popover).Border(1, t.Border).Radius(6).
			Shadow(0, 4, 16, 0, t.Text.Alpha(.12)).Transition(popoverTransition)
		panel.Children(func() {
			if showContinue {
				hint := listNumber(prevNum+1, b.Indent) + "."
				if e.menuRow(c, "ln-continue", iconOrdered, e.page.CodeText, i18n.T("继续之前的编号"), hint, false).Clicked() {
					e.Engine.ContinueListNumbering(b.ID)
					e.sync()
					e.listNumOpen = false
					e.RequestFocus = true
					return
				}
			}
			if showRestart {
				hint := listNumber(1, b.Indent) + "."
				if e.menuRow(c, "ln-restart", iconSquarePlus, e.page.CodeText, i18n.T("开始新列表"), hint, false).Clicked() {
					e.Engine.SetListStart(b.ID, 1)
					e.sync()
					e.listNumOpen = false
					e.RequestFocus = true
					return
				}
			}
			if showContinue || showRestart {
				menuSeparator(c)
			}
			ui.Column(c).Padding(4, 6, 4, 6).Gap(6).Children(func() {
				ui.Text(c, i18n.T("修改编号值")).FontSize(12).FontWeight(500).TextColor(e.page.Caption)
				val, valid := parseListStartInput(e.listNumText)
				var apply bool
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					inp := e.textInput(c.Key("list-num-input"), &e.listNumText).Grow(1).MinWidth(0).
						Label(i18n.T("修改编号值")).Placeholder("1")
					if e.listNumFocusInput && !e.listNumOpened {
						inp.Focus()
						e.listNumOpened = true
					}
					btn := ui.PrimaryButton(c, i18n.T("确定")).Disabled(!valid)
					apply = inp.Submitted() || btn.Clicked()
				})
				if apply && valid {
					e.Engine.SetListStart(b.ID, val)
					e.sync()
					e.listNumOpen = false
					e.RequestFocus = true
					return
				}
				if !valid && strings.TrimSpace(e.listNumText) != "" {
					ui.Text(c, i18n.T("请输入 1–999999 的正整数")).FontSize(11.5).TextColor(c.Theme().Danger)
				}
			})
		})
		if panel.PressedOutside() {
			e.listNumOpen = false
			e.RequestFocus = true
		}
	})
}
