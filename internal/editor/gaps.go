package editor

import (
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func (e *Editor) trailingTableBounds() (left, right, bottom float32, ok bool) {
	blocks := e.Doc.Blocks
	if e.ReadOnly || e.printing || len(blocks) == 0 || len(e.handles) == 0 {
		return 0, 0, 0, false
	}
	last := e.handles[len(e.handles)-1]
	b := blocks[len(blocks)-1]
	if last.index != len(blocks)-1 || last.id != b.ID || b.Kind != "table" {
		return 0, 0, 0, false
	}
	d, found := e.tableDecoration(b.ID)
	if !found {
		return 0, 0, 0, false
	}
	left = min(e.padding, d.rect.X)
	right = max(e.padding+e.bodyWidth(), d.rect.X+d.rect.W)
	return left, right, d.rect.Y + d.rect.H, true
}

// endParagraphRect is the explicit insertion affordance after a document
// ending in a block that cannot continue into regular prose by typing.
func (e *Editor) endParagraphRect() (ui.Rect, bool) {
	blocks := e.Doc.Blocks
	if e.ReadOnly || e.printing || len(blocks) == 0 || len(e.handles) == 0 {
		return ui.Rect{}, false
	}
	last := e.handles[len(e.handles)-1]
	b := blocks[len(blocks)-1]
	if last.index != len(blocks)-1 || last.id != b.ID {
		return ui.Rect{}, false
	}
	if b.Kind == "table" {
		if left, right, bottom, ok := e.trailingTableBounds(); ok {
			// layoutTable adds 22 DIP of bottom padding, so anchor the pill
			// directly below the table border instead of leaving a dead strip.
			return ui.Rect{X: left, Y: bottom + 8, W: right - left, H: 30}, true
		}
	}
	switch b.Kind {
	case "code", "raw", "math", "table", "columns", "image", "rule", "callout":
		return ui.Rect{X: e.padding, Y: e.contentEnd + 6, W: e.bodyWidth(), H: 30}, true
	}
	return ui.Rect{}, false
}

func (e *Editor) hoveredEndParagraph() (ui.Rect, bool) {
	if !e.pointerInside || e.dragging || e.dragID != "" || e.resizing != nil {
		return ui.Rect{}, false
	}
	r, ok := e.endParagraphRect()
	if !ok {
		return ui.Rect{}, false
	}
	if r.Contains(e.pointer.X, e.pointer.Y) {
		return r, true
	}
	if left, right, bottom, ok := e.trailingTableBounds(); ok {
		if e.pointer.X >= left && e.pointer.X <= right && e.pointer.Y > bottom && e.pointer.Y < e.footerTop() {
			return r, true
		}
	}
	return ui.Rect{}, false
}

// endParagraphHit reports whether a left click at (x, y) should append an
// empty paragraph at the end of the document. For a trailing table, any click
// below the table border inside the content span (outside an active footer)
// inserts a paragraph rather than snapping the caret back into the last row.
func (e *Editor) endParagraphHit(x, y float32) bool {
	r, ok := e.endParagraphRect()
	if !ok {
		return false
	}
	if r.Contains(x, y) {
		return true
	}
	if left, right, bottom, ok := e.trailingTableBounds(); ok {
		if x >= left && x <= right && y > bottom {
			if e.footerH <= 0 || y < e.footerTop() || y > e.footerTop()+e.footerH {
				return true
			}
		}
	}
	return false
}

func (e *Editor) insertEmptyParagraphAt(index int) {
	e.UnmarkText()
	e.clearBlocks()
	e.tableSel = tableSelection{}
	e.colorOpen, e.langOpen = false, false
	e.Engine.InsertAt(index, document.NewBlock("paragraph", ""))
	e.sync()
	e.RequestFocus, e.reveal, e.vertical = true, true, false
}

func (e *Editor) paintEndParagraph(p *ui.Painter, bounds ui.Rect) {
	r, ok := e.hoveredEndParagraph()
	if !ok {
		return
	}
	r.X += bounds.X
	r.Y += bounds.Y
	p.Fill(r, e.page.Hover, 6)
	p.Icon(iconPlus, ui.Rect{X: r.X + 10, Y: r.Y + (r.H-16)/2, W: 16, H: 16}, e.page.Caption)
	span := ui.Span{Text: i18n.T("点击添加段落"), Size: 14, Color: e.page.Caption}
	_, h := p.MeasureText(0, span)
	p.RichText(r.X+32, r.Y+(r.H-h)/2, 0, span)
}
