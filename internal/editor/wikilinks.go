package editor

import (
	"sort"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/wiki"
	"github.com/egoist/mygo/ui"
)

// WikiItem is a document offered to complete a [[link]] with: its name and
// where it is.
type WikiItem struct {
	Name, Hint string
}

// wikiState is the completion list of a [[link]] being typed: start is the
// offset of its "[[", typed what follows up to the caret, and dismissed the
// start Escape closed it at.
type wikiState struct {
	open          bool
	start         int
	typed         string
	index         int
	dismissed     int
	items         []WikiItem
	reveal        bool
	scroll        ui.ScrollState
	embed         bool
	heading       bool
	replace       int
	target        string
	raw           string
	dismissedRaw  string
	dismissSticky bool
}

// wikiSpans splits a run's span where it holds [[links]] and #tags, which
// show as links and as tags; code shows them as written.
func (e *Editor) wikiSpans(span ui.Span, run document.Run, kind string, baseSize float32, t *ui.Theme) []ui.Span {
	text := run.Text
	if run.Style.Code || run.Style.Kbd || kind == "code" || kind == "raw" || kind == "math" || !strings.ContainsAny(text, "[#") {
		return []ui.Span{span}
	}
	type mark struct {
		start, end int
		tag        bool
		name       string
	}
	var marks []mark
	for _, l := range wiki.Links(text) {
		marks = append(marks, mark{start: l.Start, end: l.End})
	}
	for _, tg := range wiki.Tags(text) {
		inside := false
		for _, m := range marks {
			if tg.Start >= m.start && tg.Start < m.end {
				inside = true
			}
		}
		if !inside {
			marks = append(marks, mark{start: tg.Start, end: tg.End, tag: true, name: tg.Name})
		}
	}
	if len(marks) == 0 {
		return []ui.Span{span}
	}
	sort.Slice(marks, func(i, j int) bool { return marks[i].start < marks[j].start })
	var out []ui.Span
	piece := func(s string, style func(*ui.Span)) {
		if s == "" {
			return
		}
		sp := span
		sp.Text = s
		if style != nil {
			style(&sp)
		}
		out = append(out, sp)
	}
	last := 0
	for _, m := range marks {
		piece(text[last:m.start], nil)
		if m.tag {
			badge := e.page.TagBadge(m.name, t)
			piece(text[m.start:m.end], func(s *ui.Span) {
				if s.Size == 0 && baseSize > 0 {
					s.Size = baseSize * 0.86
				}
				s.Color = badge.Text
				s.Background = badge.Fill
				s.Radius = 5
				s.Weight = max(s.Weight, 500)
				s.PaddingX = inlineTagPadX
				s.PaddingY = 1.5
			})
		} else {
			bracket := func(s *ui.Span) { s.Color = e.page.Caption }
			piece("[[", bracket)
			piece(text[m.start+2:m.end-2], func(s *ui.Span) {
				s.Color, s.Underline, s.DecorationColor = t.Accent, true, t.Accent.Alpha(.35)
			})
			piece("]]", bracket)
		}
		last = m.end
	}
	piece(text[last:], nil)
	return out
}

// runAt is the text of the run at the offset at, and the run's start in
// the document.
func (e *Editor) runAt(at int) (string, int, bool) {
	leaf := e.Engine.LeafAt(at)
	if k := leaf.Block.Kind; k == "code" || k == "raw" || k == "math" {
		return "", 0, false
	}
	offset := leaf.Start
	for _, run := range leaf.Block.Runs {
		n := document.Len(run.Text)
		if at <= offset+n && at >= offset {
			if run.Style.Code || run.Style.Kbd {
				return "", 0, false
			}
			return run.Text, offset, true
		}
		offset += n
	}
	return "", 0, false
}

// wikiAt is the target of the [[link]] at the offset at, if any.
func (e *Editor) wikiAt(at int) string {
	text, start, ok := e.runAt(at)
	if !ok {
		return ""
	}
	for _, l := range wiki.Links(text) {
		a, z := start+document.Len(text[:l.Start]), start+document.Len(text[:l.End])
		if at > a && at < z {
			return l.Target
		}
	}
	return ""
}

// tagAt is the #tag at the offset at, if any.
func (e *Editor) tagAt(at int) string {
	text, start, ok := e.runAt(at)
	if !ok {
		return ""
	}
	for _, tg := range wiki.Tags(text) {
		a, z := start+document.Len(text[:tg.Start]), start+document.Len(text[:tg.End])
		if at >= a && at <= z {
			return tg.Name
		}
	}
	return ""
}

func (e *Editor) wikiAtPoint(x, y float32) string {
	at, ok := e.IndexForPoint(ui.Point{X: x, Y: y})
	if !ok {
		return ""
	}
	text, start, ok := e.runAt(at)
	if !ok {
		return ""
	}
	for _, l := range wiki.Links(text) {
		a, z := start+document.Len(text[:l.Start]), start+document.Len(text[:l.End])
		if at >= a && at <= z && e.pointInTextRange(x, y, a, z) {
			return l.Target
		}
	}
	return ""
}

const inlineTagPadX = float32(5.5)

func (e *Editor) tagAtPoint(x, y float32) string {
	at, ok := e.IndexForPoint(ui.Point{X: x, Y: y})
	if !ok {
		return ""
	}
	text, start, ok := e.runAt(at)
	if !ok {
		return ""
	}
	for _, tg := range wiki.Tags(text) {
		a, z := start+document.Len(text[:tg.Start]), start+document.Len(text[:tg.End])
		if at >= a && at <= z && e.pointInTextRangePad(x, y, a, z, inlineTagPadX) {
			return tg.Name
		}
	}
	return ""
}

// watchWiki opens the completion list while a [[link]] is typed before a
// collapsed caret.
func (e *Editor) watchWiki(suggest func(string) []WikiItem, suggestHeadings func(target, typed string) []WikiItem) {
	w := &e.wiki
	wasOpen := w.open
	w.open = false
	if (suggest == nil && suggestHeadings == nil) || !e.focused || e.Anchor != e.Caret || e.mark != nil || e.slashOpen {
		return
	}
	leaf := e.Engine.LeafAt(e.Caret)
	if k := leaf.Block.Kind; k == "code" || k == "raw" || k == "math" {
		return
	}
	text := leaf.Block.Text()
	before := text[:document.ByteOffset(text, e.Caret-leaf.Start)]
	at, typed, embed, ok := wiki.Open(before)
	if !ok {
		return
	}
	start := leaf.Start + document.Len(before[:at])
	raw := typed
	if start == w.dismissed && (w.dismissSticky || raw == w.dismissedRaw) {
		return
	}
	heading := false
	target := ""
	replace := start + 2
	if embed {
		if name, rest, has := strings.Cut(typed, "#"); has {
			target, typed = strings.TrimSpace(name), strings.TrimSpace(rest)
			heading = true
			replace = start + 2 + document.Len(name) + 1
		}
	}
	if typed != w.typed || start != w.start || w.items == nil || heading != w.heading || embed != w.embed {
		w.items = nil
		switch {
		case heading && suggestHeadings != nil:
			w.items = suggestHeadings(target, typed)
		case !heading && suggest != nil:
			w.items = suggest(typed)
		}
		if t := strings.TrimSpace(typed); t != "" && !heading && !embed && suggest != nil {
			exact := false
			for _, it := range w.items {
				exact = exact || wiki.Same(it.Name, t)
			}
			if !exact {
				w.items = append(w.items, WikiItem{Name: t, Hint: i18n.T("新建文档")})
			}
		}
		w.index = 0
		w.reveal = true
		w.scroll = ui.ScrollState{}
	}
	w.embed, w.heading, w.replace, w.target, w.raw = embed, heading, replace, target, raw
	w.start, w.typed, w.open = start, typed, len(w.items) > 0
	if w.open && !wasOpen {
		w.reveal = true
		w.scroll = ui.ScrollState{}
	}
	w.index = max(0, min(w.index, len(w.items)-1))
}

// completeWiki finishes the link being typed with the item's name.
func (e *Editor) completeWiki(it WikiItem) {
	w := &e.wiki
	from := w.replace
	leaf := e.Engine.LeafAt(e.Caret)
	text := leaf.Block.Text()
	after := text[document.ByteOffset(text, e.Caret-leaf.Start):]
	end, insert := e.Caret, it.Name+"]]"
	keepInside := false
	if w.embed && strings.HasPrefix(after, "]]") {
		// Keep the caret inside the auto-paired brackets so typing "#"
		// continues the embed.
		insert = it.Name
	} else if w.embed && !w.heading {
		// When auto-pairing is off, close the brackets and place the caret
		// before "]]" so typing "#" opens heading suggestions immediately.
		keepInside = true
	} else if strings.HasPrefix(after, "]]") {
		end += 2
	}
	e.ReplaceText(&ui.TextInputRange{Start: from, End: end}, insert)
	if keepInside {
		pos := from + document.Len(it.Name)
		e.SetSelection(pos, pos)
	}
	w.open, w.items, w.typed = false, nil, ""
	w.dismissed, w.dismissedRaw = w.start, it.Name
	w.dismissSticky = false
	if w.heading {
		w.dismissedRaw = w.target + "#" + it.Name
	}
}

// wikiKeys moves through the completion list: the arrows step, Enter and
// Tab complete, Escape closes.
func (e *Editor) wikiKeys(ev ui.InputEvent) bool {
	w := &e.wiki
	if !w.open || e.mark != nil || ev.Mods != 0 {
		return false
	}
	switch ev.Key {
	case ui.KeyEscape:
		w.open, w.dismissed, w.dismissedRaw = false, w.start, w.raw
		w.dismissSticky = true
	case ui.KeyDown:
		if len(w.items) == 0 {
			return false
		}
		w.index = min(len(w.items)-1, w.index+1)
		w.reveal = true
	case ui.KeyUp:
		if len(w.items) == 0 {
			return false
		}
		w.index = max(0, w.index-1)
		w.reveal = true
	case ui.KeyEnter, ui.KeyTab:
		if len(w.items) == 0 {
			return false
		}
		e.completeWiki(w.items[w.index])
	default:
		return false
	}
	return true
}

// wikiMenu is the completion list under the caret.
func (e *Editor) wikiMenu(c *ui.Context, surface ui.Element) {
	w := &e.wiki
	if !w.open || !e.focused {
		return
	}
	bounds := e.surfaceBounds(surface)
	caret, _, _ := e.BoundsForRange(e.Selection().Range)
	windowW, windowH := c.Size()
	const width, rowH = 280, 36
	height := float32(min(len(w.items), 8))*(rowH+2) + 44
	anchor := ui.Rect{X: bounds.X + caret.X, Y: bounds.Y + caret.Y, W: caret.W, H: caret.H}
	x, y, maxH := placeMenu(anchor, width, height, 4, windowW, windowH)
	title, label := i18n.T("链接到文档"), func(it WikiItem) string { return i18n.T("链接到 ") + it.Name }
	if w.embed {
		title, label = i18n.T("嵌入文档"), func(it WikiItem) string { return i18n.T("嵌入 ") + it.Name }
	}
	if w.heading {
		title, label = i18n.T("选择标题"), func(it WikiItem) string { return i18n.T("嵌入标题 ") + it.Name }
	}
	ui.Overlay(c, func() {
		menu := ui.Column(c.Key("wiki-menu")).Absolute().Left(x).Top(y).Width(width)
		panel, pal := e.glassPopover(c, menu)
		panel.Children(func() {
			ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(pal.muted).Padding(8, 12, 5, 12).AlignSelf(ui.Start)
			ui.Box(c).Height(1).Margin(0, 6).Background(pal.sep).Shrink(0)
			ui.Scroll(c.Key("wiki-scroll")).MaxHeight(min(8*(rowH+2)+10, max(rowH, maxH-34))).TrackScroll(&w.scroll).Children(func() {
				topAnchor := ui.Box(c.Key("wiki-top")).Height(0)
				var selectedEl ui.Element
				var hasSelected bool
				ui.Column(c).Padding(4, 6, 6, 6).Gap(2).Children(func() {
					for i, it := range w.items {
						selected := i == w.index
						isNew := it.Hint == i18n.T("新建文档")
						row := ui.ButtonBase(c.Key("wiki-row:"+it.Name+it.Hint)).Height(rowH).Padding(0, 10).Gap(9).Radius(contextRowRadius).
							KeepFocus().Label(label(it)).Cursor(ui.CursorPointer).AlignItems(ui.Center)
						fg, ic, mut := pal.text, pal.muted, pal.muted
						if isNew {
							ic = pal.accent
						}
						if selected {
							row.Background(pal.accent)
							fg, ic, mut = pal.onAccent, pal.onAccent, pal.onAccentMuted
						} else if row.Hovered() {
							row.Background(pal.hoverBg)
							if !isNew {
								ic = pal.icon
							}
						}
						row.Children(func() {
							icon := iconLink
							if isNew {
								icon = iconPlus
							}
							ui.Icon(c, icon).FontSize(15).TextColor(ic).Shrink(0)
							ui.Text(c, it.Name).FontSize(13).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
							if it.Hint != "" {
								ui.Text(c, it.Hint).FontSize(11.5).TextColor(mut).SingleLine().Shrink(1).MinWidth(0)
							}
						})
						if selected {
							selectedEl, hasSelected = row, true
						}
						if row.Clicked() {
							e.completeWiki(it)
							e.RequestFocus = true
						}
					}
				})
				bottomAnchor := ui.Box(c.Key("wiki-bottom")).Height(0)
				if w.reveal {
					w.reveal = false
					if len(w.items) > 0 {
						if w.index == 0 {
							topAnchor.ScrollIntoView()
						} else if w.index == len(w.items)-1 {
							bottomAnchor.ScrollIntoView()
						}
						if hasSelected {
							selectedEl.ScrollIntoView()
						}
					}
				}
			})
		})
	})
}
