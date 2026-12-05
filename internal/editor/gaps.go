package editor

import (
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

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
	return r, ok && r.Contains(e.pointer.X, e.pointer.Y)
}

func (e *Editor) insertEmptyParagraphAt(index int) {
	e.UnmarkText()
	e.clearBlocks()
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
