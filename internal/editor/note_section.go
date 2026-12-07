package editor

import (
	"fmt"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/wiki"
	"github.com/egoist/mygo/ui"
)

type NoteSection struct {
	Document *document.Document
	Revision uint64
	Key      string
	Options  Options
}

type noteSectionCache struct {
	ref      string
	layout   string
	revision uint64
	key      string
	err      string
	editor   *Editor
	options  Options
	folded   bool
}

func isNoteSectionEmbed(block *document.Block) bool {
	if block == nil || block.Kind != "image" {
		return false
	}
	_, _, ok := wiki.ParseSectionRef(block.URL)
	return ok
}

func (e *Editor) noteSectionsStale() bool {
	if e.loadNoteSection == nil {
		return len(e.noteSections) > 0
	}
	for _, cached := range e.noteSections {
		section, err := e.loadNoteSection(cached.ref)
		message := e.noteSectionState(cached.ref, &section, err)
		if cached.revision != section.Revision || cached.key != section.Key || cached.err != message {
			return true
		}
		if cached.folded {
			continue
		}
		if child := cached.editor; child != nil {
			for _, resource := range child.images {
				if resource.Loading {
					child.ready = false
					return true
				}
			}
			if !child.ready || child.noteSectionsStale() || child.embeddedResourcesStale() {
				return true
			}
		}
	}
	return false
}

func (e *Editor) noteSectionState(ref string, section *NoteSection, err error) string {
	if section.Key == "" {
		section.Key = ref
	}
	if len(e.noteAncestors) >= 8 || e.noteAncestors[section.Key] {
		return i18n.T("章节引用循环或层数过深")
	}
	if err != nil {
		return err.Error()
	}
	if section.Document == nil {
		return i18n.T("无法读取引用章节")
	}
	return ""
}

func (e *Editor) layoutNoteSection(r *row, options Options, gap float32) float32 {
	ref := r.leaf.Block.URL
	id := r.leaf.Block.ID
	if e.noteSections == nil {
		e.noteSections = map[string]*noteSectionCache{}
	}
	var section NoteSection
	var loadErr error
	if e.loadNoteSection != nil {
		section, loadErr = e.loadNoteSection(ref)
	}
	message := e.noteSectionState(ref, &section, loadErr)
	layout := fmt.Sprintf("%.3f/%.3f/%.3f/%.3f/%s", r.rect.W, options.FontSize, options.LineHeight, options.Zoom, options.FontFamily)
	cacheKey := ref + "\x00" + layout
	cached := e.noteSections[cacheKey]
	if cached == nil || cached.revision != section.Revision || cached.key != section.Key || cached.err != message {
		if cached != nil && cached.editor != nil {
			cached.editor.ClearImages()
		}
		cached = &noteSectionCache{ref: ref, layout: layout, revision: section.Revision, key: section.Key, err: message}
		if message == "" {
			cached.editor = FromOwnedDocument(section.Document.Clone())
			cached.editor.SetReadOnly(true)
			cached.editor.printing = true
			cached.editor.noteSectionChild = true
			cached.editor.hideFrontmatter = true
			cached.editor.noteAncestors = map[string]bool{section.Key: true}
			for key := range e.noteAncestors {
				cached.editor.noteAncestors[key] = true
			}
		}
		e.noteSections[cacheKey] = cached
	}
	cached.folded = e.noteFolded[id]
	r.noteSection = cached
	r.noteSectionKey = cacheKey
	if cached.folded {
		r.rect.H = 36 + gap
		return r.rect.H
	}
	height := float32(88)
	if child := cached.editor; child != nil {
		childOptions := section.Options
		childOptions.Width = max(80, r.rect.W)
		childOptions.Theme, childOptions.Page = options.Theme, options.Page
		childOptions.FontSize, childOptions.LineHeight, childOptions.FontFamily, childOptions.Zoom = options.FontSize, options.LineHeight, options.FontFamily, options.Zoom
		childOptions.FullWidth, childOptions.HideFrontmatter = true, true
		child.loadNoteSection = childOptions.LoadNoteSection
		child.loadWhiteboard, child.loadPDF, child.loadBook = childOptions.LoadWhiteboard, childOptions.LoadPDF, childOptions.LoadBook
		child.loadDatabase, child.databaseSnapshot = childOptions.LoadDatabase, childOptions.DatabaseSnapshot
		child.loadBookExternalImg = childOptions.LoadBookExternalImg
		child.layout(childOptions)
		child.viewport = child.contentEnd
		cached.options = childOptions
		height = 36 + child.contentEnd + 12
	}
	r.rect.H = height + gap
	return r.rect.H
}

func (e *Editor) embeddedResourcesStale() bool {
	if e.databaseSnapshot != nil || e.loadDatabase != nil {
		for _, cached := range e.databaseSnapshots {
			if e.databaseSnapshot != nil && e.databaseSnapshot(cached.target, cached.viewID) != cached.snapshot {
				return true
			}
			if e.loadDatabase != nil {
				_, _, revision, _ := e.loadDatabase(cached.target)
				if revision != cached.revision {
					return true
				}
			}
		}
	}
	if e.loadWhiteboard != nil {
		for url, cached := range e.embedBoards {
			if _, revision, err := e.loadWhiteboard(url); err == nil && revision != cached.rev {
				return true
			}
		}
	}
	if e.loadPDF != nil {
		for url, cached := range e.embedPDFs {
			if _, revision, err := e.loadPDF(url); err == nil && revision != cached.rev {
				return true
			}
		}
	}
	if e.loadBook != nil {
		for url, cached := range e.embedBooks {
			if _, revision, err := e.loadBook(url); err == nil && revision != cached.rev {
				return true
			}
		}
	}
	return false
}

func (e *Editor) paintNoteSection(painter *ui.Painter, bounds ui.Rect, r row, theme *ui.Theme) bool {
	if r.noteSection == nil {
		return false
	}
	box := r.rect
	deltaX, deltaY := e.visualOffset(r)
	box.X += bounds.X + deltaX
	box.Y += bounds.Y + deltaY
	box.H -= 8
	painter.Fill(box, theme.Background, 10)
	painter.Clip(box, 10, func() {
		if e.page.CodeCard.HeaderFill.A > 0 {
			painter.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: 36}, e.page.CodeCard.HeaderFill, 0)
		}
		painter.Line(box.X, box.Y+35.5, box.X+box.W, box.Y+35.5, 1, e.page.CodeBorder)
		label := ui.ShapeText(r.leaf.Block.URL, ui.Font{Family: "system-ui", Size: 12}, max(20, box.W-166))
		_, lh := label.Size()
		painter.TextLayout(label, box.X+40, box.Y+(36-lh)/2, theme.TextMuted)
		if r.noteSection.err != "" {
			message := ui.ShapeText(r.noteSection.err, ui.Font{Family: "system-ui", Size: 13}, max(20, box.W-28))
			painter.TextLayout(message, box.X+14, box.Y+46, theme.TextMuted)
		} else if child := r.noteSection.editor; child != nil && !r.noteSection.folded {
			contentTop := r.rect.Y + deltaY + 36
			child.Scroll.Y = min(child.contentEnd, max(0, e.Scroll.Y-contentTop))
			child.viewport = max(0, min(child.contentEnd, e.Scroll.Y+e.viewport-contentTop)-child.Scroll.Y)
			child.paint(painter, ui.Rect{X: box.X, Y: box.Y + 36, W: box.W, H: child.contentEnd}, theme, false)
		}
	})
	painter.Stroke(box, e.page.CodeBorder, 10, 1)
	return true
}

func (e *Editor) pruneNoteSections() {
	if len(e.noteSections) == 0 {
		return
	}
	used := make(map[string]bool, len(e.noteSectionRows))
	for _, index := range e.noteSectionRows {
		used[e.rows[index].noteSectionKey] = true
	}
	for key, cached := range e.noteSections {
		if !used[key] {
			if cached.editor != nil {
				cached.editor.ClearImages()
			}
			delete(e.noteSections, key)
		}
	}
}

func (e *Editor) noteSectionControls(context *ui.Context, options Options) {
	for _, index := range e.noteSectionRows {
		r := e.indexedRow(index)
		id := r.leaf.Block.ID
		ref := r.leaf.Block.URL
		box := r.rect
		box.Y += e.ownerVisualDY(r.leaf.Owner)
		folded := e.noteFolded[id]
		foldIcon := iconChevron
		foldLabel := i18n.T("折叠嵌入章节")
		if folded {
			foldIcon = iconChevronRight
			foldLabel = i18n.T("展开嵌入章节")
		}
		fold := ui.ButtonBase(context.Key("note-fold:"+id)).Absolute().Left(box.X+8).Top(box.Y+7).Size(22, 22).Radius(5).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Label(foldLabel).Tooltip(foldLabel)
		if fold.Hovered() {
			fold.Background(e.page.Hover)
		}
		fold.Children(func() { ui.Icon(context, foldIcon).FontSize(12).TextColor(e.page.Caption) })
		if fold.Clicked() {
			e.toggleNoteSectionFold(id)
			continue
		}
		if e.openNoteSection == nil {
			continue
		}
		const revealW = float32(104)
		width := box.W
		if options.RevealNoteSection != nil {
			width = max(0, box.W-revealW-10)
		}
		button := ui.ButtonBase(context.Key("note-source:"+id)).Absolute().Left(box.X+38).Top(box.Y).Size(max(0, width-38), 36).
			Label(i18n.T("打开引用章节") + " " + ref).Tooltip(i18n.T("打开源文档并定位章节")).Cursor(ui.CursorPointer)
		if button.Clicked() {
			e.openNoteSection(ref)
		}
		if options.RevealNoteSection != nil && box.W >= revealW+20 {
			reveal := ui.ButtonBase(context.Key("note-reveal:"+id)).Absolute().Left(box.X+box.W-revealW-6).Top(box.Y+5).Size(revealW, 26).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Label(i18n.T("在文件夹中显示"))
			if reveal.Hovered() {
				reveal.Background(e.page.Hover)
			}
			reveal.Children(func() {
				ui.Text(context, i18n.T("在文件夹中显示")).FontSize(11).TextColor(context.Theme().TextMuted).SingleLine()
			})
			if reveal.Clicked() {
				options.RevealNoteSection(ref)
			}
		}
	}
}

// toggleNoteSectionFold collapses or expands the embedded section with block
// id in the current editing session, keeping the section header visible.
func (e *Editor) toggleNoteSectionFold(id string) {
	if e.noteFolded == nil {
		e.noteFolded = map[string]bool{}
	}
	e.noteFolded[id] = !e.noteFolded[id]
	e.ready = false
}

// noteSectionPointerInput routes pointer presses, drags and releases inside an
// expanded embedded section to its read-only child editor, so a reader can
// select and copy part of the quoted content.
func (e *Editor) noteSectionPointerInput(ev ui.InputEvent, read func() string, write func(string), open func(string)) bool {
	if e.printing || len(e.noteSections) == 0 {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		child, x0, y0 := e.noteSectionAt(ev.X, ev.Y)
		if child == nil {
			e.clearNoteSectionSelections(nil)
			return false
		}
		e.clearNoteSectionSelections(child)
		e.notePointerChild = child
		e.notePointerX, e.notePointerY = x0, y0
		if child.input(e.noteSectionEvent(ev, x0, y0, child), read, write, open) {
			return true
		}
		e.notePointerChild = nil
		return false
	case ui.InputPointerMove, ui.InputPointerUp:
		child := e.notePointerChild
		if child == nil {
			return false
		}
		handled := child.input(e.noteSectionEvent(ev, e.notePointerX, e.notePointerY, child), read, write, open)
		if ev.Kind == ui.InputPointerUp {
			e.notePointerChild = nil
		}
		return handled
	}
	return false
}

// noteSectionAt returns the embedded child editor whose content holds the
// point, plus the child's origin in the parent surface coordinates.
func (e *Editor) noteSectionAt(x, y float32) (*Editor, float32, float32) {
	for i := range e.visibleRows(0) {
		r := e.indexedRow(i)
		if r.noteSection == nil || r.noteSection.folded || r.noteSection.editor == nil {
			continue
		}
		child := r.noteSection.editor
		if child.contentEnd <= 0 {
			continue
		}
		dx, dy := e.visualOffset(*r)
		x0, y0 := r.rect.X+dx, r.rect.Y+dy+36
		if x >= x0 && x <= x0+r.rect.W && y >= y0 && y <= y0+child.contentEnd {
			return child, x0, y0
		}
	}
	return nil, 0, 0
}

func (e *Editor) noteSectionEvent(ev ui.InputEvent, x0, y0 float32, child *Editor) ui.InputEvent {
	ev.X -= x0
	ev.Y = ev.Y - y0 + child.Scroll.Y
	return ev
}

// noteSectionCopyChild returns the first embedded child with a text selection.
func (e *Editor) noteSectionCopyChild() *Editor {
	for i := range e.rows {
		r := e.indexedRow(i)
		if r.noteSection == nil || r.noteSection.editor == nil {
			continue
		}
		child := r.noteSection.editor
		if sel := child.Selection().Range; sel.Start != sel.End {
			return child
		}
	}
	return nil
}

// clearNoteSectionSelections collapses every embedded child's selection except
// keep, so a stale selection never gets copied later.
func (e *Editor) clearNoteSectionSelections(keep *Editor) {
	for _, cached := range e.noteSections {
		child := cached.editor
		if child == nil || child == keep {
			continue
		}
		if sel := child.Selection().Range; sel.Start != sel.End {
			child.SetSelection(child.Anchor, child.Anchor)
		}
	}
}

// noteSectionIdle is how long typing must pause before a reference closed by
// auto-pairing becomes a card, so the heading can still grow character by
// character.
const noteSectionIdle = 450 * time.Millisecond

// noteSectionEmbedAtCaret reports the standalone section reference written in
// the paragraph at the caret. Inside is true when the caret sits just before
// auto-paired closing brackets rather than after them.
func (e *Editor) noteSectionEmbedAtCaret() (leaf document.Leaf, ref wiki.Embed, atEnd, ok bool) {
	if e.ReadOnly || e.Composing() || e.Anchor != e.Caret {
		return document.Leaf{}, wiki.Embed{}, false, false
	}
	leaf = e.Engine.LeafAt(e.Caret)
	if leaf.Block.Kind != "paragraph" {
		return document.Leaf{}, wiki.Embed{}, false, false
	}
	for _, run := range leaf.Block.Runs {
		if run.Text != "" && (run.Style.Code || run.Style.Kbd) {
			return document.Leaf{}, wiki.Embed{}, false, false
		}
	}
	text := leaf.Block.Text()
	raw := strings.TrimSpace(text)
	refs := wiki.Embeds(raw)
	if len(refs) != 1 || refs[0].Start != 0 || refs[0].End != len(raw) {
		return document.Leaf{}, wiki.Embed{}, false, false
	}
	leading := document.Len(text[:len(text)-len(strings.TrimLeft(text, " \t"))])
	inside := leaf.Start + leading + document.Len(raw) - len(`]]`)
	// Typing "!" in front of an existing [[link]] completes the embed at that
	// offset instead of the paragraph end.
	afterBang := leaf.Start + leading + 1
	if e.Caret == leaf.End || e.Caret == afterBang {
		return leaf, refs[0], true, true
	}
	if e.Caret == inside {
		return leaf, refs[0], false, true
	}
	return document.Leaf{}, wiki.Embed{}, false, false
}

func (e *Editor) convertNoteSection(leaf document.Leaf, ref wiki.Embed) {
	e.Engine.Edit(func() {
		leaf.Block.Kind = "image"
		leaf.Block.URL = ref.Target + "#" + ref.Heading
		leaf.Block.Runs = []document.Run{{Text: ref.Label}}
		e.SetSelection(leaf.Start, leaf.Start)
	})
	e.sync()
	e.ready = false
}

func (e *Editor) promoteNoteSection() {
	leaf, ref, atEnd, ok := e.noteSectionEmbedAtCaret()
	if !ok {
		e.notePendingID, e.notePendingWait = "", false
		return
	}
	if !atEnd {
		e.notePendingID, e.notePendingAt, e.notePendingWait = leaf.Block.ID, time.Time{}, false
		return
	}
	e.notePendingID, e.notePendingWait = "", false
	e.convertNoteSection(leaf, ref)
}

// FlushNoteSection turns a complete reference waiting on auto-paired closing
// brackets into a card now. Saving, mode switches, Enter and leaving the page
// call it so pending syntax is never exported as escaped text.
func (e *Editor) FlushNoteSection() {
	if e.notePendingID == "" {
		return
	}
	leaf, ref, _, ok := e.noteSectionEmbedAtCaret()
	if !ok || leaf.Block.ID != e.notePendingID {
		e.notePendingID, e.notePendingWait = "", false
		return
	}
	e.notePendingID, e.notePendingWait = "", false
	e.convertNoteSection(leaf, ref)
}

func (e *Editor) promoteIdleNoteSection(c *ui.Context) {
	if e.notePendingID == "" {
		return
	}
	leaf, ref, _, ok := e.noteSectionEmbedAtCaret()
	if !ok || leaf.Block.ID != e.notePendingID {
		e.notePendingID, e.notePendingWait = "", false
		return
	}
	now := c.Now()
	if !e.notePendingWait {
		e.notePendingAt, e.notePendingWait = now, true
		c.After(noteSectionIdle)
		return
	}
	if waited := now.Sub(e.notePendingAt); waited < noteSectionIdle {
		c.After(noteSectionIdle - waited)
		return
	}
	e.notePendingID, e.notePendingWait = "", false
	if e.loadNoteSection != nil {
		// A prefix of the heading can look complete while typing; convert at
		// idle only once the target really resolves. A missing target stays
		// literal until Enter, blur or save reports it as a card.
		if _, err := e.loadNoteSection(ref.Target + "#" + ref.Heading); err != nil {
			return
		}
	}
	e.convertNoteSection(leaf, ref)
}

func (e *Editor) UnmarkText() {
	composing := e.Composing()
	trackPairs := composing && e.pairRevision == e.Revision()
	e.Buffer.UnmarkText()
	if trackPairs {
		e.pairRevision = e.Revision()
		if e.Caret > 0 && e.slice(e.Caret-1, e.Caret) == ")" {
			e.compileTypedImage(e.Caret)
		}
	}
	if composing {
		e.promoteNoteSection()
	}
}

func (e *Editor) skipNoteSectionCloser(replacement *ui.TextInputRange, text string) bool {
	if e.noAutoPair || replacement != nil || text != "]" || e.Composing() || e.Anchor != e.Caret {
		return false
	}
	leaf := e.Engine.LeafAt(e.Caret)
	if leaf.Block.Kind != "paragraph" || e.Caret < leaf.End-2 || e.Caret >= leaf.End {
		return false
	}
	for _, run := range leaf.Block.Runs {
		if run.Style.Code || run.Style.Kbd {
			return false
		}
	}
	raw := leaf.Block.Text()
	refs := wiki.Embeds(raw)
	if len(refs) != 1 || refs[0].Start != 0 || refs[0].End != len(raw) || strings.Trim(e.slice(e.Caret, leaf.End), "]") != "" {
		return false
	}
	e.SetSelection(e.Caret+1, e.Caret+1)
	return true
}
