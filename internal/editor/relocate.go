package editor

// RelocateImages keeps compositions and undo history attached to the same
// pictures after the host moves a document. No user edit is introduced.
func (e *Editor) RelocateImages(urls map[string]string, covers ...map[string]string) {
	e.Engine.RelocateImages(urls, covers...)
	if e.composition != nil {
		oldCover := e.composition.Doc.Cover
		e.composition.Doc.MapImages(func(url string) string {
			if to, ok := urls[url]; ok {
				return to
			}
			return url
		})
		if oldCover != "" && len(covers) > 0 && covers[0] != nil {
			if to, ok := covers[0][oldCover]; ok {
				e.composition.Doc.Cover = to
			}
		}
	}
	if e.leafComp != nil {
		for i := range e.leafComp.state.Runs {
			if url := e.leafComp.state.Runs[i].Image.URL; url != "" {
				if to, ok := urls[url]; ok {
					e.leafComp.state.Runs[i].Image.URL = to
				}
			}
		}
		e.leafComp.committedDoc = nil
	}
	clear(e.images)
	e.ready = false
	e.sync()
}
