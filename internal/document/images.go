package document

import "slices"

// ReplaceImage changes one picture without losing its description or ID.
// expected prevents a delayed file picker from overwriting a newer choice.
func (e *Engine) ReplaceImage(id, expected, next string) bool {
	if e.ReadOnly {
		return false
	}
	parent, index := e.find(id)
	if parent == nil || (*parent)[index].Kind != "image" || (*parent)[index].URL != expected || next == "" {
		return false
	}
	e.Edit(func() { (*parent)[index].URL = next })
	return true
}

// inlineImageRunAt locates the inline image run at UTF-16 document offset at.
func (e *Engine) inlineImageRunAt(at int) (string, int, Run, bool) {
	leaf := e.LeafAt(at)
	if leaf.Block == nil || at < leaf.Start || at >= leaf.End {
		return "", -1, Run{}, false
	}
	local := at - leaf.Start
	pos := 0
	for i, r := range leaf.Block.Runs {
		n := Len(r.Text)
		if local >= pos && local < pos+n {
			if r.IsImage() {
				return leaf.Block.ID, i, r, true
			}
			break
		}
		pos += n
	}
	return "", -1, Run{}, false
}

// SetBlockAlign updates the alignment of block id ("", "left", "center", or
// "right") in a single undoable edit without moving the selection.
func (e *Engine) SetBlockAlign(id, align string) bool {
	if e.ReadOnly {
		return false
	}
	if align != "" && align != "left" && align != "center" && align != "right" {
		return false
	}
	parent, index := e.find(id)
	if parent == nil || (*parent)[index].Align == align {
		return false
	}
	e.Edit(func() {
		if p, i := e.find(id); p != nil {
			(*p)[i].Align = align
		}
	})
	return true
}

// SetInlineImageAlt updates the alt text of the inline image run at UTF-16
// document offset at without changing its placeholder, URL, dimensions, or link.
func (e *Engine) SetInlineImageAlt(at int, alt string) bool {
	if e.ReadOnly {
		return false
	}
	blockID, found, r, ok := e.inlineImageRunAt(at)
	if !ok || r.Image.Alt == alt {
		return false
	}
	e.Edit(func() {
		if l, ok := e.LeafByID(blockID); ok && found < len(l.Block.Runs) && l.Block.Runs[found].IsImage() {
			l.Block.Runs[found].Image.Alt = alt
		}
	})
	return true
}

// ReplaceInlineImage updates the URL of the inline image run at UTF-16 document
// offset at when it still points to expectedURL, preserving alt, dimensions,
// link, and text style in a single undoable edit.
func (e *Engine) ReplaceInlineImage(at int, expectedURL, nextURL string) bool {
	if e.ReadOnly || nextURL == "" {
		return false
	}
	blockID, found, r, ok := e.inlineImageRunAt(at)
	if !ok || r.Image.URL != expectedURL || expectedURL == nextURL {
		return false
	}
	e.Edit(func() {
		if l, ok := e.LeafByID(blockID); ok && found < len(l.Block.Runs) && l.Block.Runs[found].IsImage() {
			l.Block.Runs[found].Image.URL = nextURL
		}
	})
	return true
}

// SetInlineImageSize updates the preferred DIP dimensions of the inline image
// run at UTF-16 document offset at in a single undoable edit.
func (e *Engine) SetInlineImageSize(at int, width, height float32) bool {
	if e.ReadOnly || !(width >= 0 && width <= 10000) || !(height >= 0 && height <= 10000) {
		return false
	}
	blockID, found, r, ok := e.inlineImageRunAt(at)
	if !ok || (r.Image.Width == width && r.Image.Height == height) {
		return false
	}
	e.Edit(func() {
		if l, ok := e.LeafByID(blockID); ok && found < len(l.Block.Runs) && l.Block.Runs[found].IsImage() {
			l.Block.Runs[found].Image.Width = width
			l.Block.Runs[found].Image.Height = height
		}
	})
	return true
}

// DeleteInlineImage removes the inline image placeholder at UTF-16 document
// offset at as a single undoable edit.
func (e *Engine) DeleteInlineImage(at int) bool {
	if e.ReadOnly {
		return false
	}
	if _, _, _, ok := e.inlineImageRunAt(at); !ok {
		return false
	}
	e.Replace(at, at+1, "")
	return true
}

// MapImages changes image and cover URLs without touching text or selection.
func (d *Document) MapImages(change func(string) string) {
	if d.Cover != "" {
		d.Cover = change(d.Cover)
	}
	var walk func([]*Block)
	walk = func(blocks []*Block) {
		for _, b := range blocks {
			if b.Kind == "image" {
				b.URL = change(b.URL)
			}
			for i := range b.Runs {
				if b.Runs[i].Image.URL != "" {
					b.Runs[i].Image.URL = change(b.Runs[i].Image.URL)
				}
			}
			walk(b.Children)
		}
	}
	walk(d.Blocks)
}

// ImageURLs includes images reachable through undo and redo, so moving a
// document does not strand an attachment that an earlier edit can restore.
func (e *Engine) ImageURLs() []string {
	var urls []string
	addURL := func(url string) {
		if url != "" && !slices.Contains(urls, url) {
			urls = append(urls, url)
		}
	}
	collect := func(d *Document) {
		if d == nil {
			return
		}
		d.MapImages(func(url string) string {
			addURL(url)
			return url
		})
	}
	collectRuns := func(runs []Run) {
		for _, r := range runs {
			addURL(r.Image.URL)
		}
	}
	collect(e.Doc)
	for _, h := range e.undo {
		collect(h.state.Doc)
		collectRuns(h.runs)
	}
	for _, h := range e.redo {
		collect(h.state.Doc)
		collectRuns(h.runs)
	}
	return urls
}

// RelocateImages rebases all retained states as a file-system operation, not
// an editing step. Undo must never restore URLs relative to the old folder.
func (e *Engine) RelocateImages(urls map[string]string, covers ...map[string]string) {
	change := func(url string) string {
		if to, ok := urls[url]; ok {
			return to
		}
		return url
	}
	var coverChange map[string]string
	if len(covers) > 0 {
		coverChange = covers[0]
	}
	rebase := func(doc *Document) {
		if doc == nil {
			return
		}
		oldCover := doc.Cover
		doc.MapImages(change)
		if oldCover != "" && coverChange != nil {
			if to, ok := coverChange[oldCover]; ok {
				doc.Cover = to
			}
		}
	}
	e.notifyBeforeChange()
	rebase(e.Doc)
	for _, entries := range [][]historyEntry{e.undo, e.redo} {
		for ei := range entries {
			h := &entries[ei]
			rebase(h.state.Doc)
			for ri := range h.runs {
				if h.runs[ri].Image.URL != "" {
					h.runs[ri].Image.URL = change(h.runs[ri].Image.URL)
				}
			}
		}
	}
	e.revision++
}
