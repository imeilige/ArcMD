package app

import (
	"fmt"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/diag"
	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/templates"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
)

type cachedImageRefCount struct {
	gen    uint64
	revSum uint64
	count  int
}

func (a *App) spaceEditorRevSum(sp *space.Space) uint64 {
	var sum uint64
	for _, d := range a.residentDocuments() {
		if d.space != sp || d.loadErr != nil {
			continue
		}
		if d.ed != nil {
			sum += d.ed.Revision()
		}
		if d.source {
			sum += d.sourceVersion
		}
	}
	return sum
}

func (a *App) cachedLocalImageRefCount(sp *space.Space, targetEval string) int {
	start := time.Now()
	defer diag.Slow("app.image_refs", start, 5*time.Millisecond, func() string { return fmt.Sprintf("target=%q", filepath.Base(targetEval)) })
	if sp == nil || sp.IsExternal() {
		return 0
	}
	key := sp.ID + "\x00" + targetEval
	revSum := a.spaceEditorRevSum(sp)
	if a.imgRefCache != nil {
		if c, ok := a.imgRefCache[key]; ok && c.gen == a.imgRefGen && c.revSum == revSum {
			return c.count
		}
	}
	refs := a.collectSpaceAttachmentRefsForTarget(sp, targetEval)
	count := refs[targetEval]
	if a.imgRefCache == nil {
		a.imgRefCache = make(map[string]cachedImageRefCount)
	}
	a.imgRefCache[key] = cachedImageRefCount{gen: a.imgRefGen, revSum: revSum, count: count}
	return count
}

// collectSpaceAttachmentRefs counts local space-relative asset references across
// every resident document (plus optional undo/redo stacks), every markdown/arcmd
// /database file on disk, and space templates. Keys are canonicalPath(full).
func (a *App) collectSpaceAttachmentRefs(sp *space.Space, includeUndo bool) map[string]int {
	return a.collectSpaceAttachmentRefsExcept(sp, includeUndo, "")
}

func (a *App) collectSpaceAttachmentRefsExcept(sp *space.Space, includeUndo bool, excludeRel string) map[string]int {
	return a.collectSpaceAttachmentRefsMatching(sp, includeUndo, excludeRel, "")
}

func (a *App) collectSpaceAttachmentRefsForTarget(sp *space.Space, targetEval string) map[string]int {
	return a.collectSpaceAttachmentRefsMatching(sp, false, "", targetEval)
}

func textMayReferenceImage(text, targetEval string) bool {
	base := filepath.Base(targetEval)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return true
	}
	if strings.Contains(text, base) || strings.Contains(text, neturl.PathEscape(base)) {
		return true
	}
	return strings.Contains(strings.ToLower(text), strings.ToLower(base))
}

func (a *App) collectSpaceAttachmentRefsMatching(sp *space.Space, includeUndo bool, excludeRel, onlyTarget string) map[string]int {
	counts := map[string]int{}
	if sp == nil || sp.IsExternal() {
		return counts
	}

	addRef := func(docRel, raw string) {
		u := strings.TrimSpace(raw)
		if u == "" || isRemoteImageURL(u) || strings.HasPrefix(strings.ToLower(u), "data:") {
			return
		}
		if target, _, isSection := wiki.ParseSectionRef(u); isSection {
			u = target
			if u == "" {
				return
			}
		}
		if full, err := resolveSpaceImage(sp, docRel, u); err == nil {
			target := canonicalPath(full)
			if onlyTarget == "" || target == onlyTarget {
				counts[target]++
			}
		}
	}

	checkModelDoc := func(rel string, doc *model.Document) {
		if doc == nil {
			return
		}
		addRef(rel, doc.Cover)
		var walk func([]*model.Block)
		walk = func(blocks []*model.Block) {
			for _, b := range blocks {
				if b.Kind == "image" {
					addRef(rel, b.URL)
				}
				for _, r := range b.Runs {
					if r.Image.URL != "" {
						addRef(rel, r.Image.URL)
					}
					if r.Style.Link != "" {
						addRef(rel, r.Style.Link)
					}
				}
				walk(b.Children)
			}
		}
		walk(doc.Blocks)
	}

	checkFrontmatter := func(rel string, text string) {
		if onlyTarget != "" && !textMayReferenceImage(text, onlyTarget) {
			return
		}
		fm, _, hasFM, _ := database.SplitFrontmatter(text)
		if !hasFM || fm == nil {
			return
		}
		for _, k := range []string{"cover", "Cover", "image", "files", "attachments"} {
			if fv, ok := fm.Get(k); ok {
				if fv.Kind == database.FMList {
					for _, item := range fv.List {
						addRef(rel, item)
					}
				} else if fv.Scalar != "" {
					addRef(rel, fv.Scalar)
				}
			}
		}
		// Scan raw YAML lines for any relative image/asset paths in custom keys.
		for _, line := range strings.Split(fm.Format(), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "- ") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
				val = strings.Trim(val, `"'`)
				if isImage(val) || strings.Contains(val, "/") {
					addRef(rel, val)
				}
				continue
			}
			if _, after, ok := strings.Cut(trimmed, ":"); ok {
				val := strings.TrimSpace(after)
				val = strings.Trim(val, `"'`)
				if val != "" && (isImage(val) || strings.Contains(val, "/")) {
					addRef(rel, val)
				}
			}
		}
	}

	checkMarkdownText := func(rel, text string) {
		if onlyTarget != "" && !textMayReferenceImage(text, onlyTarget) {
			return
		}
		checkFrontmatter(rel, text)
		if doc, err := imageDocument(rel, text); err == nil {
			checkModelDoc(rel, doc)
		}
	}

	resident := map[string]bool{}
	for _, d := range a.residentDocuments() {
		if d.space != sp || d.loadErr != nil || (excludeRel != "" && d.rel == excludeRel) {
			continue
		}
		resident[d.rel] = true
		if d.source && d.sourceHasPendingEdits() {
			checkMarkdownText(d.rel, d.sourceEffectiveText())
			continue
		}
		if d.diskText != "" && vault.IsMarkdown(d.rel) {
			checkFrontmatter(d.rel, d.diskText)
		}
		if d.ed != nil {
			checkModelDoc(d.rel, d.ed.Doc)
			if includeUndo {
				curSet := map[string]bool{}
				d.ed.Doc.MapImages(func(u string) string {
					if u != "" {
						curSet[u] = true
					}
					return u
				})
				for _, u := range d.ed.ImageURLs() {
					if !curSet[u] {
						addRef(d.rel, u)
					}
				}
			}
		}
		if d.isDatabase() {
			db := d.dbView.Store.Database()
			if db != nil {
				addRef(d.rel, db.Cover)
			}
			for _, rec := range d.dbView.Store.Records() {
				addRef(d.rel, rec.Cover)
				for _, val := range rec.Props {
					for _, f := range val.List {
						addRef(d.rel, f)
					}
					if val.Text != "" {
						addRef(d.rel, val.Text)
					}
				}
			}
		}
	}

	docs, err := vault.List(sp.Root)
	if err == nil {
		skip := func(entry vault.Doc) bool {
			return (excludeRel != "" && entry.Path == excludeRel) || resident[entry.Path] || vault.IsWhiteboard(entry.Path) || vault.IsPDF(entry.Path) || vault.IsBook(entry.Path) || vault.IsMDZ(entry.Path)
		}
		for _, entry := range docs {
			if skip(entry) {
				continue
			}
			if onlyTarget != "" {
				type candidate struct{ path, text string }
				workers := min(max(runtime.GOMAXPROCS(0), 1), 8)
				jobs := make(chan vault.Doc)
				found := make(chan candidate)
				var wg sync.WaitGroup
				for range workers {
					wg.Add(1)
					go func() {
						defer wg.Done()
						for entry := range jobs {
							text, err := vault.Read(sp.Root, entry.Path)
							if err == nil && textMayReferenceImage(text, onlyTarget) {
								found <- candidate{path: entry.Path, text: text}
							}
						}
					}()
				}
				go func() {
					for _, entry := range docs {
						if !skip(entry) {
							jobs <- entry
						}
					}
					close(jobs)
					wg.Wait()
					close(found)
				}()
				for c := range found {
					if vault.IsDatabase(c.path) {
						if db, err := database.DecodeDatabaseMarkdown(c.text); err == nil && db != nil {
							addRef(c.path, db.Cover)
						}
					} else {
						checkMarkdownText(c.path, c.text)
					}
				}
				break
			}
			if vault.IsDatabase(entry.Path) {
				text, rerr := vault.Read(sp.Root, entry.Path)
				if rerr != nil {
					continue
				}
				if db, derr := database.DecodeDatabaseMarkdown(text); derr == nil && db != nil {
					addRef(entry.Path, db.Cover)
				}
				continue
			}
			text, rerr := vault.Read(sp.Root, entry.Path)
			if rerr != nil {
				continue
			}
			checkMarkdownText(entry.Path, text)
		}
	}

	if tpls, terr := templates.List(sp.Root); terr == nil {
		for _, tpl := range tpls {
			if excludeRel != "" && tpl.Path == excludeRel {
				continue
			}
			text, rerr := vault.Read(sp.Root, tpl.Path)
			if rerr != nil {
				continue
			}
			if onlyTarget == "" || textMayReferenceImage(text, onlyTarget) {
				checkMarkdownText(tpl.Path, text)
			}
		}
	}

	return counts
}

// canSafelyMutateSpaceImage reports whether src resolves to a regular file strictly
// inside d.space.Root and is referenced at most once in the entire space.
func (a *App) canSafelyMutateSpaceImage(d *document, src string) (full, relSlash string, ok bool) {
	if d == nil || d.space == nil || d.space.IsExternal() || src == "" || isRemoteImageURL(src) || strings.HasPrefix(strings.ToLower(strings.TrimSpace(src)), "data:") {
		return "", "", false
	}
	if _, _, isSection := wiki.ParseSectionRef(src); isSection {
		return "", "", false
	}
	resolved, err := resolveSpaceImage(d.space, d.rel, src)
	if err != nil || resolved == "" {
		return "", "", false
	}
	rootEval := canonicalPath(d.space.Root)
	targetEval := canonicalPath(resolved)
	relToRoot, relErr := filepath.Rel(rootEval, targetEval)
	if relErr != nil || !filepath.IsLocal(relToRoot) || relToRoot == "." {
		return "", "", false
	}
	if info, stErr := os.Lstat(resolved); stErr != nil || !info.Mode().IsRegular() {
		return "", "", false
	}
	if a.cachedLocalImageRefCount(d.space, targetEval) > 1 {
		return "", "", false
	}
	return resolved, filepath.ToSlash(relToRoot), true
}

func isSVGPathOrName(p string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(p)), ".svg")
}
