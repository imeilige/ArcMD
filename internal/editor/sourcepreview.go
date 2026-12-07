package editor

import (
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

// sourcePreview suppresses focus-driven expansion of a diagram or formula.
// A secondary click can set the menu's target without selecting the preview.
type sourcePreview struct {
	id       string
	selected bool
}

func (e *Editor) watchSourcePreview() {
	if e.sourcePreview.id == "" {
		return
	}
	leaf := e.Engine.LeafAt(e.Caret)
	if e.ReadOnly || e.printing || leaf.Block.ID != e.sourcePreview.id ||
		(leaf.Block.Kind != "math" && !isMermaidBlock(leaf.Block)) || e.Anchor != leaf.End || e.Caret != leaf.End {
		e.sourcePreview = sourcePreview{}
	}
}

func (e *Editor) activeSourceBlock(editing string) *document.Block {
	if (!e.focused && !(e.ctxMenuOpen && editing != "")) || e.printing || e.ReadOnly {
		return nil
	}
	leaf := e.Engine.LeafAt(e.Caret)
	if leaf.Block.ID != e.sourcePreview.id && (e.focused || leaf.Block.ID == editing) && e.Anchor >= leaf.Start && e.Anchor <= leaf.End {
		return leaf.Block
	}
	return nil
}

// clickSourcePreview gives Mermaid and display TeX the same pointer behavior:
// the first primary press selects the preview, a later press activates it.
func (e *Editor) clickSourcePreview(ev ui.InputEvent, at int) bool {
	if e.ReadOnly || e.printing || (ev.Button == 0 && ev.Mods != 0) {
		return false
	}
	r := e.rowAt(at)
	if r == nil || !(r.mathHidden && r.leaf.Block.Kind == "math" || r.mermaidHidden && r.mermaid != nil) {
		return false
	}
	// Nearest-row hit testing also reaches the space between blocks.
	dx, dy := e.visualOffset(*r)
	if !r.rect.Contains(ev.X-dx, ev.Y-dy) {
		return true
	}
	id, end := r.leaf.Block.ID, r.leaf.End
	if ev.Button == 1 {
		e.sourcePreview = sourcePreview{id: id, selected: e.sourcePreview.id == id && e.sourcePreview.selected}
		e.SetSelection(end, end)
		e.vertical = false
		return true
	}
	open := ev.Clicks >= 2 || (e.focused && e.sourcePreview.id == id && e.sourcePreview.selected)
	if open {
		e.sourcePreview = sourcePreview{}
	} else {
		e.sourcePreview = sourcePreview{id: id, selected: true}
	}
	e.SetSelection(end, end)
	e.RequestFocus, e.reveal = true, open
	e.dragging, e.vertical = false, false
	e.outlineState.jump = outlineJump{}
	e.markPop = markPopover{}
	return true
}
