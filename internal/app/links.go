package app

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/fuzzy"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/search"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
	"github.com/egoist/mygo/ui"
)

// Links between documents are [[Name]] in their text (package wiki): ⌘-click
// opens the document named, or makes it when there is none; typing [[
// offers the documents; below each document are the ones linking to it;
// renaming a document renames the links to it.

func (a *App) spacesActiveFirst() []*space.Space {
	active := a.state.ActiveSpace()
	order := slices.Clone(a.state.Spaces)
	slices.SortStableFunc(order, func(x, y *space.Space) int {
		return b2i(y == active) - b2i(x == active)
	})
	return order
}

// eachDoc calls fn with every document of every space, the active space's
// first, until fn returns false.
func (a *App) eachDoc(fn func(sp *space.Space, n *vault.Node) bool) {
	active := a.state.ActiveSpace()
	for _, sp := range a.spacesActiveFirst() {
		var nodes []*vault.Node
		if sp == active {
			nodes = a.tree
		} else {
			nodes, _ = a.treeOf(sp)
		}
		if !visitDocNodes(nodes, func(n *vault.Node) bool { return fn(sp, n) }) {
			return
		}
	}
}

func visitDocNodes(nodes []*vault.Node, visit func(*vault.Node) bool) bool {
	for _, n := range nodes {
		if n.Dir {
			if !visitDocNodes(n.Children, visit) {
				return false
			}
		} else if !visit(n) {
			return false
		}
	}
	return true
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// findNamed resolves relative to the document's own space, even when a
// favorite is displayed in another space. Other spaces keep their saved order.
func (a *App) findNamed(name string) (*space.Space, string, bool) {
	id := a.state.ActiveSpace().ID
	if a.doc != nil {
		id = a.doc.space.ID
	}
	return a.findNamedFrom(id, name)
}

func (a *App) findNamedFrom(id, name string) (*space.Space, string, bool) {
	var candidates []place
	a.eachDoc(func(sp *space.Space, n *vault.Node) bool {
		if wiki.Same(n.Title(), name) {
			candidates = append(candidates, place{sp.ID, n.Path})
		}
		return true
	})
	priority := func(spaceID string) int {
		if spaceID == id {
			return -1
		}
		return slices.IndexFunc(a.state.Spaces, func(sp *space.Space) bool { return sp.ID == spaceID })
	}
	slices.SortFunc(candidates, func(x, y place) int {
		if d := priority(x.space) - priority(y.space); d != 0 {
			return d
		}
		return strings.Compare(x.rel, y.rel)
	})
	if len(candidates) == 0 {
		return nil, "", false
	}
	return a.state.Get(candidates[0].space), candidates[0].rel, true
}

// renameSources captures resolution before the file name changes. Identical
// labels in another space must keep referring to that space's own document.
func (a *App) renameSources(sp *space.Space, rel string) map[string]bool {
	allowed := map[string]bool{}
	for _, source := range a.state.Spaces {
		target, file, ok := a.findNamedFrom(source.ID, vault.Title(rel))
		allowed[source.ID] = ok && target == sp && file == rel
	}
	return allowed
}

// openWiki opens the document a [[link]] names, or makes it beside the
// open document when there is none.
func (a *App) openWiki(name string) {
	if sp, rel, ok := a.findNamed(name); ok {
		a.openAnywhere(sp.ID, rel)
		return
	}
	a.newDocNamed(a.currentDir(), name)
}

// newDocNamed makes a document titled name in the folder dir of the active
// space and opens it, its title written.
func (a *App) newDocNamed(dir, name string) {
	sp := a.state.ActiveSpace()
	if sp == nil || sp.IsExternal() || !a.flush() {
		return
	}
	doc := model.New()
	title := model.NewBlock("heading", strings.TrimSpace(name))
	title.Level = 1
	doc.Blocks = []*model.Block{title, model.NewBlock("paragraph", "")}
	err := doc.Validate()
	if err == nil {
		text := a.exportNewMarkdown(doc)
		var rel string
		if rel, err = vault.CreateFile(sp.Root, dir, name, ".md", text); err == nil {
			a.refreshTree()
			a.open(rel)
			if a.doc != nil && a.doc.rel == rel {
				a.doc.ensureBodyParagraph()
				end := a.doc.ed.Len()
				a.doc.ed.SetSelection(end, end)
				a.doc.ed.RequestFocus = true
			}
			return
		}
	}
	a.notify("新建「%s」失败。%v", name, err)
}

// wikiSuggest lists the documents whose names match what is typed of a
// [[link]], the best first.
func (a *App) wikiSuggest(typed string) []editor.WikiItem {
	return a.wikiSuggestFor(a.doc, typed)
}

func (a *App) wikiSuggestFor(d *document, typed string) []editor.WikiItem {
	type scored struct {
		item  editor.WikiItem
		score int
	}
	var out []scored
	seen := map[string]bool{}
	self := ""
	if d != nil {
		self = d.title()
	}
	a.eachDoc(func(sp *space.Space, n *vault.Node) bool {
		title := n.Title()
		key := strings.ToLower(title)
		if seen[key] || wiki.Same(title, self) && typed == "" {
			return true
		}
		s := 0
		if typed != "" {
			var ok bool
			if s, ok = fuzzy.Score(typed, title); !ok {
				return true
			}
		}
		seen[key] = true
		hint := sp.Name
		if dir := path.Dir(n.Path); dir != "." {
			hint += " / " + dir
		}
		out = append(out, scored{editor.WikiItem{Name: title, Hint: hint}, s})
		return true
	})
	slices.SortStableFunc(out, func(x, y scored) int { return y.score - x.score })
	items := make([]editor.WikiItem, 0, 8)
	for _, s := range out[:min(len(out), 8)] {
		items = append(items, s.item)
	}
	return items
}

// openTag shows the documents of a #tag in the command bar.
func (a *App) openTag(tag string) {
	a.openPalette()
	if a.split != nil {
		a.palette.pane = a.split.panes[a.split.active]
	}
	a.palette.query = "#" + tag
}

// live is the open document as search sees it.
func (a *App) live() *search.Live {
	if d := a.doc; d != nil && d.loadErr == nil {
		text, spans := d.plainTextAndCodeSpans()
		return &search.Live{Space: d.space.ID, Path: d.rel, Text: text, CodeSpans: spans}
	}
	return nil
}

// tagResults are the command bar's results for a query starting with #:
// the documents of the tag typed, then the tags matching it.
func (a *App) tagResults(q string) []action {
	name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q), "#"))
	var out []action
	if name != "" && a.tagCount(name) > 0 {
		tag := name
		out = append(out, action{kind: i18n.T("命令"), title: i18n.T("重命名或合并标签 #") + tag + "…", run: func() { a.openTagRename(tag) }})
	}
	if name != "" {
		for _, h := range a.liveIndex().Tagged(name, nil) {
			id, rel := h.Space, h.Path
			hint := a.docHint(id, rel)
			out = append(out, action{kind: i18n.T("标签"), title: vault.Title(rel), hint: hint, doc: place{id, rel},
				snippet: h.Snippet, match: h.Match, run: func() { a.openAnywhere(id, rel) }})
		}
	}
	for _, tc := range a.liveIndex().Tags(nil) {
		if name != "" {
			if _, ok := fuzzy.Score(name, tc.Name); !ok || strings.EqualFold(tc.Name, name) {
				continue
			}
		}
		tag := tc.Name
		out = append(out, action{kind: i18n.T("标签"), title: "#" + tag, hint: fmt.Sprintf(i18n.T("%d 篇文档"), tc.Count), run: func() {
			a.palette.open = true
			a.palette.query = "#" + tag
		}})
	}
	return out[:min(len(out), paletteLimit+searchLimit)]
}

// Footer content follows document/index revisions, not redraws or pane widths.
type pageFooterCache struct {
	ready        bool
	liveRevision uint64
	location     place
	tags         []string
	hits         []search.Hit
}

// footerSettle is how long footers wait for typing on a long page to
// pause before they reread it: the page's tags and the live search index
// both need its whole text, which on a long page costs more than a frame.
const footerSettle = 400 * time.Millisecond

// footerLong is how many bytes of text make a page long enough for the
// footers to wait for it; a shorter page is reread at each keystroke.
const footerLong = 8 << 10

// settledFooter is footerData, except that while a long page is being
// typed in, footers keep what they last read until the typing pauses.
func (a *App) settledFooter(c *ui.Context, d *document) *pageFooterCache {
	cache := &d.footer
	if cache.ready && cache.location == (place{d.space.ID, d.rel}) {
		if wait := a.liveTyping(c); wait > 0 {
			c.After(wait)
			return cache
		}
	}
	return a.footerData(d)
}

// liveTyping is how long until a long page whose edits the live index
// has not read yet has gone unchanged for footerSettle; 0 when none has.
func (a *App) liveTyping(c *ui.Context) time.Duration {
	var wait time.Duration
	for _, d := range a.residentDocuments() {
		if d.loadErr != nil || d.isWhiteboard() || d.isDatabase() || d.ed.ByteLen() < footerLong {
			continue
		}
		rev := d.ed.Revision()
		if rev != d.typedRev {
			d.typedRev, d.typedAt = rev, c.Now()
		}
		if stamp, ok := a.search.liveDocs[d]; ok && stamp.revision == rev || !ok && !d.dirty() && d.savedSeq <= a.search.indexedSeq {
			continue
		}
		wait = max(wait, footerSettle-c.Now().Sub(d.typedAt))
	}
	return wait
}

func (a *App) footerData(d *document) *pageFooterCache {
	ix := a.liveIndex()
	location := place{d.space.ID, d.rel}
	cache := &d.footer
	stale := d.savedSeq > a.search.indexedSeq
	if !cache.ready || cache.liveRevision != a.search.liveRevision || cache.location != location {
		var tags []string
		hasTags := false
		if !d.dirty() && !stale {
			tags, hasTags = ix.TagsOf(location.space, location.rel)
		}
		if !hasTags {
			text, spans := d.plainTextAndCodeSpans()
			tags = wiki.TagNamesExcluding(text, spans)
		}
		*cache = pageFooterCache{ready: true, liveRevision: a.search.liveRevision, location: location,
			tags: tags,
			hits: ix.Backlinks(d.title(), search.Live{Space: location.space, Path: location.rel}, nil)}
	}
	return cache
}

// pageFooter is drawn below the open document: its tags and the documents
// linking to it.
func (a *App) pageFooter(c *ui.Context) {
	a.pageFooterFor(c, a.doc)
}

func (a *App) pageFooterFor(c *ui.Context, d *document) {
	if d == nil || d.isWhiteboard() || d.isDatabase() {
		return
	}
	t := c.Theme()
	pg := pageStyle(a.paperDark)
	data := a.settledFooter(c, d)
	tags, hits := data.tags, data.hits
	if len(hits) == 0 && len(tags) == 0 && d.ed.Blank() {
		return // a blank page shows its starter alone
	}
	ui.Column(c).Gap(10).Children(func() {
		ui.Box(c).Height(1).Background(t.Border.Alpha(0.6))
		if len(tags) > 0 {
			ui.Row(c.Key("page-tags")).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconHash).FontSize(14).TextColor(t.TextMuted)
				for _, tag := range tags {
					bs := a.tagBadgeFor(d, tag, a.paperDark)
					bg := bs.Fill
					chip := ui.ButtonBase(c.Key("tag:" + tag)).Height(24).PaddingStart(9).PaddingEnd(10).Gap(5).Radius(6).
						AlignItems(ui.Center).Label(i18n.T("标签 ") + tag).Cursor(ui.CursorPointer)
					if chip.Hovered() {
						bg = bs.HoverFill
					}
					chip.Background(bg)
					chip.Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(bs.Dot)
						ui.Text(c, tag).FontSize(12).FontWeight(500).TextColor(bs.Text).SingleLine()
					})
					if chip.Clicked() {
						a.activateDocument(d)
						a.openTag(tag)
					}
					a.contextMenu(c, chip, func(m *ui.Menu) {
						if menuItem(m, iconHash, i18n.T("查看使用此标签的文档")).Chosen() {
							a.activateDocument(d)
							a.openTag(tag)
						}
						if menuItem(m, iconPencil, i18n.T("重命名或合并标签…")).Chosen() {
							a.openTagRename(tag)
						}
					})
				}
			})
		}
		expanded := a.prefs.BacklinksExpanded != d.backlinksToggled
		label := i18n.T("反向链接")
		if len(hits) > 0 {
			label = fmt.Sprintf(i18n.T("反向链接 · %d"), len(hits))
		}
		toggle := ui.ButtonBase(c.Key("backlinks-toggle")).Padding(4, 6).Radius(6).Gap(6).
			AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Label(label).Expanded(expanded)
		if toggle.Hovered() {
			toggle.Background(pg.Hover)
		}
		toggle.Children(func() {
			chevron := iconChevronRight
			if expanded {
				chevron = iconChevronDown
			}
			ui.Icon(c, chevron).FontSize(12).TextColor(t.TextMuted)
			ui.Icon(c, iconLink).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(t.TextMuted)
		})
		if toggle.Clicked() {
			d.backlinksToggled = !d.backlinksToggled
		}
		if !expanded {
			return
		}
		if len(hits) == 0 {
			ui.Text(c, i18n.T("还没有文档链接到这里。在其他文档中输入 [[ 即可链接到「")+d.title()+"」。").FontSize(13).TextColor(t.TextMuted.Alpha(0.8))
			return
		}
		for _, h := range hits {
			id, rel := h.Space, h.Path
			row := ui.ButtonBase(c.Key("backlink:"+id+"/"+rel)).Padding(8, 10).Radius(8).Gap(4).Label(i18n.T("打开 ") + vault.Title(rel)).
				Cursor(ui.CursorPointer).AlignItems(ui.Stretch)
			if row.Hovered() {
				row.Background(pg.Hover)
			}
			row.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						fileIcon(c, rel, a.iconTitle(id, rel), 16)
						ui.Text(c, docName(vault.Title(rel))).FontSize(14).SingleLine().Shrink(1).MinWidth(0)
						if hint := a.docHint(id, rel); hint != "" {
							ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
						}
					})
					s, m := h.Snippet, h.Match
					ui.RichText(c,
						ui.Span{Text: s[:m[0]]},
						ui.Span{Text: s[m[0]:m[1]], Color: t.Accent},
						ui.Span{Text: s[m[1]:]},
					).FontSize(13).TextColor(t.TextMuted).SingleLine().MinWidth(0)
				})
			})
			if row.Clicked() {
				a.navigateInPane(d, func() { a.openAnywhere(id, rel) })
			}
		}
	})
}

// iconTitle is a document's title with its page icon before it, which
// docIcon shows in place of the letter.
func (a *App) iconTitle(spaceID, rel string) string {
	title := vault.Title(rel)
	icon := ""
	if d := a.residentDocument(spaceID, rel); d != nil && d.loadErr == nil && !d.isWhiteboard() && !d.isDatabase() {
		icon = d.ed.Doc.Icon
	} else {
		icon = a.search.index.Icon(spaceID, rel)
	}
	if icon == "" || leadingEmoji(title) != "" {
		return title
	}
	return icon + " " + title
}

// relink renames the links to the document titled from in every document
// linking to it to to, the open one through its editor, and says how many
// changed.
func (a *App) relink(from, to string, allowed map[string]bool) {
	if wiki.Same(from, to) || from == "" || to == "" {
		return
	}
	rename := func(s string) string {
		out, _ := wiki.Rename(s, from, to)
		return out
	}
	changed := 0
	resident := map[place]bool{}
	for _, d := range a.residentDocuments() {
		resident[place{d.space.ID, d.rel}] = true
		if allowed[d.space.ID] && d.loadErr == nil && !d.isDatabase() && wiki.LinksTo(d.plainText(), from) {
			if d.isWhiteboard() {
				if !d.boardReadOnly && d.board.RewriteWikiLinks(from, to) {
					changed++
					if err := d.save(); err != nil {
						a.notify("保存「%s」失败。%v", d.title(), err)
					}
				}
			} else {
				if d.sourceHasPendingEdits() {
					d.syncSourceToModel()
				}
				if d.ed.Engine.MapText(rename) {
					if d.source {
						d.refreshSourceFromModel()
					}
					changed++
				}
			}
		}
	}
	var files []place
	seenFile := map[place]bool{}
	a.eachDoc(func(sp *space.Space, n *vault.Node) bool {
		if allowed[sp.ID] {
			p := place{sp.ID, n.Path}
			seenFile[p] = true
			files = append(files, p)
		}
		return true
	})
	for _, sp := range a.state.Spaces {
		if !allowed[sp.ID] || sp.IsExternal() {
			continue
		}
		if docs, err := vault.List(sp.Root); err == nil {
			for _, d := range docs {
				p := place{sp.ID, d.Path}
				if !seenFile[p] {
					seenFile[p] = true
					files = append(files, p)
				}
			}
		}
	}
	for _, file := range files {
		if resident[file] || !vault.IsDocument(file.rel) || vault.IsPDF(file.rel) || vault.IsBook(file.rel) || vault.IsMDZ(file.rel) || vault.IsDatabase(file.rel) {
			continue
		}
		sp := a.state.Get(file.space)
		text, err := readFile(sp, file.rel)
		if err != nil || (!vault.IsWhiteboard(file.rel) && !wiki.LinksTo(text, from)) {
			continue
		}
		d := a.openDoc(sp, file.rel, text, false)
		if d.loadErr != nil {
			continue
		}
		if vault.IsWhiteboard(file.rel) && !wiki.LinksTo(d.plainText(), from) {
			continue
		}
		var ok bool
		if d.isWhiteboard() {
			ok = d.board.RewriteWikiLinks(from, to)
		} else {
			ok = d.ed.Engine.MapText(rename)
		}
		if !ok {
			continue
		}
		if err := d.save(); err != nil {
			a.notify("更新 %s 的双链失败。%v", file.rel, err)
			continue
		}
		changed++
	}

	if changed > 0 {
		a.refreshSearch()
		a.notify("已更新 %d 篇文档中指向「%s」的链接。", changed, to)
	}
}

// relinkWhiteboardEmbed updates ![[old.excalidraw]] / ![](...) references in
// Markdown documents when a whiteboard file is renamed or moved inside sp.
func (a *App) relinkWhiteboardEmbed(sp *space.Space, oldRel, newRel string) {
	if sp == nil || oldRel == "" || newRel == "" || oldRel == newRel {
		return
	}
	if !vault.IsWhiteboard(oldRel) && !vault.IsPDF(oldRel) && !vault.IsBook(oldRel) {
		return
	}
	oldBase := path.Base(oldRel)
	newBase := path.Base(newRel)
	matchURL := func(docRel, raw string) (string, bool) {
		rawBase, frag, hasFrag := strings.Cut(raw, "#")
		if !vault.IsWhiteboard(rawBase) && !vault.IsPDF(rawBase) && !vault.IsBook(rawBase) {
			return "", false
		}
		clean := unescapeImagePath(strings.TrimSpace(rawBase))
		cleanNoSlash := strings.TrimPrefix(path.Clean(clean), "/")
		docDir := path.Dir(docRel)
		joined := cleanNoSlash
		if docDir != "." && !strings.HasPrefix(clean, "/") {
			joined = path.Clean(path.Join(docDir, clean))
		}
		if clean != oldBase && cleanNoSlash != oldRel && joined != oldRel {
			return "", false
		}
		var out string
		switch {
		case clean == oldBase && path.Dir(oldRel) == path.Dir(newRel):
			out = newBase
		case strings.HasPrefix(clean, "/"):
			out = "/" + newRel
		default:
			out = newRel
		}
		if hasFrag {
			out += "#" + frag
		}
		return out, true
	}
	resident := map[string]bool{}
	for _, d := range a.residentDocuments() {
		if d.space != sp {
			continue
		}
		resident[d.rel] = true
		if d.loadErr != nil || d.isWhiteboard() || d.isPDF() || d.isBook() || d.isMDZ() || d.isDatabase() || d.ed.ReadOnly {
			continue
		}
		urls := map[string]string{}
		for _, u := range d.ed.ImageURLs() {
			if nu, ok := matchURL(d.rel, u); ok {
				urls[u] = nu
			}
		}
		if len(urls) > 0 {
			d.ed.RelocateImages(urls)
		}
	}
	if sp.IsExternal() {
		return
	}
	docs, err := vault.List(sp.Root)
	if err != nil {
		return
	}
	for _, info := range docs {
		if resident[info.Path] || vault.IsWhiteboard(info.Path) || vault.IsPDF(info.Path) || vault.IsBook(info.Path) || vault.IsMDZ(info.Path) || vault.IsDatabase(info.Path) {
			continue
		}
		text, rErr := readFile(sp, info.Path)
		if rErr != nil || !strings.Contains(text, oldBase) {
			continue
		}
		d := a.openDoc(sp, info.Path, text, false)
		if d.loadErr != nil {
			continue
		}
		urls := map[string]string{}
		for _, u := range d.ed.ImageURLs() {
			if nu, ok := matchURL(info.Path, u); ok {
				urls[u] = nu
			}
		}
		if len(urls) > 0 {
			d.ed.RelocateImages(urls)
			_ = d.save()
		}
	}
}

type noteSectionMove struct {
	src, dst *space.Space
	from, to string
}

func noteSectionURL(raw string, targetSpace *space.Space, targetRel string, hostSpace *space.Space) string {
	target, _, ok := wiki.ParseSectionRef(raw)
	if !ok {
		return raw
	}
	if !vault.IsMarkdown(target) && strings.EqualFold(path.Ext(targetRel), ".md") {
		stripped := strings.TrimSuffix(targetRel, path.Ext(targetRel))
		if _, _, valid := wiki.ParseSectionRef(stripped + "#h"); valid {
			targetRel = stripped
		}
	}
	if targetSpace == hostSpace {
		targetRel = "/" + targetRel
	} else {
		targetRel = path.Base(targetRel)
	}
	_, suffix, _ := strings.Cut(raw, "#")
	return targetRel + "#" + suffix
}

func (a *App) rebaseNoteSection(raw string, src *space.Space, hostRel string, dst *space.Space, move noteSectionMove) string {
	sp, rel, _, err := a.resolveNoteSection(&document{space: src, rel: hostRel}, raw)
	if err != nil {
		return raw
	}
	if sp == move.src && within(rel, move.from) {
		sp, rel = move.dst, move.to+rel[len(move.from):]
	}
	return noteSectionURL(raw, sp, rel, dst)
}

func (a *App) noteSectionBeforeMove(source *document, raw string, move noteSectionMove, spaceDocs func(*space.Space) []vault.Doc) (*space.Space, string, bool) {
	target, _, ok := wiki.ParseSectionRef(raw)
	if !ok {
		return nil, "", false
	}
	exists := func(sp *space.Space, rel string) bool {
		if !isNoteSectionDocument(rel) {
			return false
		}
		physicalSpace, physicalRel := sp, rel
		if sp == move.src && within(rel, move.from) {
			physicalSpace, physicalRel = move.dst, move.to+rel[len(move.from):]
		} else if sp == move.dst && within(rel, move.to) {
			return false
		}
		full, err := resolveFile(physicalSpace, physicalRel)
		if err != nil {
			return false
		}
		info, err := os.Stat(full)
		return err == nil && !info.IsDir()
	}
	if !source.space.IsExternal() {
		docDir := path.Dir(source.rel)
		if docDir == "." {
			docDir = ""
		}
		var candidates []string
		rootRel := strings.TrimPrefix(target, "/")
		if !strings.HasPrefix(target, "/") && docDir != "" {
			candidates = append(candidates, path.Join(docDir, target))
		}
		if len(candidates) == 0 || candidates[0] != rootRel {
			candidates = append(candidates, rootRel)
		}
		for _, candidate := range candidates {
			for _, rel := range noteTargetCandidates(candidate) {
				if exists(source.space, rel) {
					return source.space, rel, true
				}
			}
		}
	}
	if strings.Contains(target, "/") {
		return nil, "", false
	}
	lookup := noteLookupName(target)
	var candidates []place
	for _, sp := range a.state.Spaces {
		for _, doc := range spaceDocs(sp) {
			id, rel := sp.ID, doc.Path
			if sp == move.dst && within(rel, move.to) {
				id, rel = move.src.ID, move.from+rel[len(move.to):]
			}
			if wiki.Same(vault.Title(rel), lookup) {
				candidates = append(candidates, place{id, rel})
			}
		}
	}
	priority := func(id string) int {
		if id == source.space.ID {
			return -1
		}
		return slices.IndexFunc(a.state.Spaces, func(sp *space.Space) bool { return sp.ID == id })
	}
	slices.SortFunc(candidates, func(first, second place) int {
		if diff := priority(first.space) - priority(second.space); diff != 0 {
			return diff
		}
		return strings.Compare(first.rel, second.rel)
	})
	if len(candidates) == 0 {
		return nil, "", false
	}
	first := candidates[0]
	if !isNoteSectionDocument(first.rel) {
		return nil, "", false
	}
	return a.state.Get(first.space), first.rel, true
}

func (a *App) relinkNoteSectionFiles(move noteSectionMove, skipMoving bool) {
	if move.src == nil || move.dst == nil || move.src.IsExternal() || move.dst.IsExternal() || vault.IsDocument(move.from) && !vault.IsMarkdown(move.from) {
		return
	}
	cachedDocs := map[string][]vault.Doc{}
	spaceDocs := func(sp *space.Space) []vault.Doc {
		if docs, ok := cachedDocs[sp.ID]; ok {
			return docs
		}
		var docs []vault.Doc
		if sp.IsExternal() {
			for rel := range sp.ExternalFiles {
				docs = append(docs, vault.Doc{Path: rel})
			}
		} else if list, err := vault.List(sp.Root); err == nil {
			docs = list
		}
		cachedDocs[sp.ID] = docs
		return docs
	}
	resident := map[place]bool{}
	rewrite := func(d *document) bool {
		if d.loadErr != nil || d.isWhiteboard() || d.isPDF() || d.isBook() || d.isMDZ() || d.isDatabase() || d.ed.ReadOnly {
			return false
		}
		before := &document{space: d.space, rel: d.rel}
		if d.space == move.dst && within(d.rel, move.to) {
			before.space, before.rel = move.src, move.from+d.rel[len(move.to):]
		}
		urls := map[string]string{}
		references := d.ed.ImageURLs()
		if d.sourceHasPendingEdits() {
			doc := editor.ImportMarkdown(d.preview)
			doc.MapImages(func(raw string) string {
				if !slices.Contains(references, raw) {
					references = append(references, raw)
				}
				return raw
			})
		}
		for _, raw := range references {
			sp, rel, ok := a.noteSectionBeforeMove(before, raw, move, spaceDocs)
			if !ok || sp != move.src || !within(rel, move.from) {
				continue
			}
			next := noteSectionURL(raw, move.dst, move.to+rel[len(move.from):], d.space)
			if next != raw {
				urls[raw] = next
			}
		}
		if len(urls) == 0 {
			return false
		}
		if d.sourceHasPendingEdits() {
			d.syncSourceToModel()
		}
		d.ed.RelocateImages(urls)
		if d.source {
			d.refreshSourceFromModel()
		}
		return true
	}
	for _, d := range a.residentDocuments() {
		resident[place{d.space.ID, d.rel}] = true
		if skipMoving && (d.space == move.src && within(d.rel, move.from) || d.space == move.dst && within(d.rel, move.to)) {
			continue
		}
		rewrite(d)
	}
	for _, sp := range a.state.Spaces {
		if sp.IsExternal() {
			continue
		}
		for _, info := range spaceDocs(sp) {
			isArcmd := strings.EqualFold(path.Ext(info.Path), ".arcmd")
			if resident[place{sp.ID, info.Path}] || skipMoving && sp == move.dst && within(info.Path, move.to) || (!vault.IsMarkdown(info.Path) && !isArcmd) {
				continue
			}
			text, err := readFile(sp, info.Path)
			if err != nil {
				continue
			}
			if isArcmd {
				if !strings.Contains(text, "#") || !strings.Contains(text, `"image"`) {
					continue
				}
			} else if !strings.Contains(text, "![[") || !strings.Contains(text, "#") {
				continue
			}
			d := a.openDoc(sp, info.Path, text, false)
			if rewrite(d) {
				if err := d.save(); err != nil {
					a.notify("更新 %s 的双链失败。%v", info.Path, err)
				}
			}
		}
	}
}

// previewWikiFor resolves in the source note's space and prefers live editors,
// so previews include unsaved changes without changing navigation or selection.
func (a *App) previewWikiFor(source *document, name string) editor.WikiPreview {
	p := editor.WikiPreview{Title: name, Missing: true}
	if source == nil {
		return p
	}
	sp, rel, ok := a.findNamedFrom(source.space.ID, name)
	if !ok {
		return p
	}
	p.Location = sp.Name + " / " + rel
	var plain string
	if d := a.residentDocument(sp.ID, rel); d != nil {
		if d.loadErr != nil {
			p.Text = i18n.T("无法读取这篇笔记")
			p.Missing = false
			return p
		}
		if d.isWhiteboard() {
			plain = d.board.Scene.PlainText()
		} else if d.isDatabase() {
			plain = d.plainText()
		} else {
			plain = d.ed.Committed().PlainText()
		}
	} else if indexed, ok := a.liveIndex().TextOf(sp.ID, rel); ok {
		plain = indexed
	} else {
		raw, err := readFile(sp, rel)
		if err != nil {
			p.Text = i18n.T("无法读取这篇笔记")
			p.Missing = false
			return p
		}
		extracted, err := extractText(rel, raw)
		if err != nil {
			p.Text = i18n.T("无法读取这篇笔记")
			p.Missing = false
			return p
		}
		plain = extracted.Text
	}
	text := []rune(plain)
	if len(text) > 500 {
		text = append(text[:500], '…')
	}
	p.Text, p.Missing = string(text), false
	return p
}
