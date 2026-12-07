package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/history"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
)

type movingDocument struct {
	rel, original string
	urls          map[string]string
	covers        map[string]string
	live          *document
}

// moveWithResources keeps pictures, covers, undo states and snapshots with
// their documents. Shared source images are copied, never removed. File moves
// are rolled back if a resource cannot be published; originals on another disk
// remain untouched until the caller trashes them after this function succeeds.
func (a *App) moveWithResources(src *space.Space, rel string, dst *space.Space, dir string) (to string, copied bool, err error) {
	if dst.IsExternal() {
		return "", false, errors.New(i18n.T("外部空间只记录文件，不能作为移动目标。"))
	}
	if !a.flush() {
		return "", false, errors.New(i18n.T("请先保存文档并解决文件冲突"))
	}
	docs, err := a.movingDocuments(src, rel)
	if err != nil {
		return "", false, err
	}
	sectionTargets := map[*movingDocument]map[string]place{}
	for _, doc := range docs {
		for raw := range doc.urls {
			if sp, target, _, err := a.resolveNoteSection(&document{space: src, rel: doc.rel}, raw); err == nil {
				if sectionTargets[doc] == nil {
					sectionTargets[doc] = map[string]place{}
				}
				sectionTargets[doc][raw] = place{sp.ID, target}
			}
		}
	}
	sourceRoot, sourcePath, err := fileLocation(src, rel)
	if err != nil {
		return "", false, err
	}
	_, oldExclusiveAssetsFull, hasExclusiveAssets := vault.ExclusiveDocAssets(sourceRoot, sourcePath)
	a.releasePDFHandles(src, rel)
	if src.ID == dst.ID {
		to, err = vault.Move(sourceRoot, sourcePath, dir)
	} else {
		to, copied, err = vault.MoveTo(sourceRoot, sourcePath, dst.Root, dir)
	}
	if err != nil || to == rel && src.Root == dst.Root {
		a.reopenResidentPDFs(src, rel)
		return to, copied, err
	}
	var created []string
	var rewritten []*movingDocument
	defer func() {
		if err == nil {
			return
		}
		// Restore only files written by this operation before moving back.
		for _, d := range rewritten {
			if restoreErr := vault.Write(dst.Root, to+d.rel[len(rel):], d.original); restoreErr != nil {
				err = errors.Join(err, fmt.Errorf(i18n.T("恢复原文：%w"), restoreErr))
			}
		}
		for _, p := range created {
			_ = os.Remove(p)
		}
		if !copied {
			old, _ := vault.Resolve(sourceRoot, sourcePath)
			moved, _ := vault.Resolve(dst.Root, to)
			if _, statErr := os.Lstat(old); errors.Is(statErr, fs.ErrNotExist) {
				if rollbackErr := os.Rename(moved, old); rollbackErr != nil {
					err = errors.Join(err, fmt.Errorf(i18n.T("移回原位置：%w"), rollbackErr))
				} else {
					a.reopenResidentPDFs(src, rel)
				}
			} else {
				err = errors.Join(err, errors.New(i18n.T("原位置已被占用，文档仍保留在目标位置")))
			}
		} else {
			// This is an unpublished copy; the user's original still exists.
			p, _ := vault.Resolve(dst.Root, to)
			_ = os.RemoveAll(p)
			a.reopenResidentPDFs(src, rel)
		}
	}()
	var migratedFromExclusive []string
	for _, d := range docs {
		target := to + d.rel[len(rel):]
		targetDir := path.Dir(target)
		for old := range d.urls {
			if _, _, section := wiki.ParseSectionRef(old); section {
				if source, ok := sectionTargets[d][old]; ok {
					sp, targetRel := a.state.Get(source.space), source.rel
					if sp == src && within(targetRel, rel) {
						sp, targetRel = dst, to+targetRel[len(rel):]
					}
					d.urls[old] = noteSectionURL(old, sp, targetRel, dst)
				}
				continue
			}
			oldBase, oldFrag, hasFrag := strings.Cut(old, "#")
			if vault.IsWhiteboard(oldBase) || vault.IsPDF(oldBase) || vault.IsBook(oldBase) {
				clean := strings.TrimPrefix(path.Clean(unescapeImagePath(oldBase)), "/")
				if !underAssetsOrAttachmentFolder(clean, attachmentFolder(src)) {
					continue
				}
			}
			file, resolveErr := resolveSpaceImage(src, d.rel, oldBase)
			if resolveErr != nil {
				continue
			}
			asset, relErr := filepath.Rel(sourceRoot, file)
			if relErr != nil {
				return to, copied, relErr
			}
			asset = filepath.ToSlash(asset)
			// Whether the picture belongs to the space's attachment folder,
			// and where it ends up: pictures inside a moved folder already
			// live at its new path, the others stay put.
			inFolder := underAttachmentFolder(asset, attachmentFolder(src))
			destRel := asset
			if !copied && within(asset, sourcePath) {
				destRel = to + asset[len(sourcePath):]
				file, resolveErr = vault.Resolve(dst.Root, destRel)
				if resolveErr != nil {
					return to, copied, resolveErr
				}
			}
			data, readErr := os.ReadFile(file)
			if errors.Is(readErr, fs.ErrNotExist) {
				continue
			} // an already missing picture stays missing
			if readErr != nil {
				return to, copied, readErr
			}
			var newURL string
			var coverRel string
			switch {
			case src.ID == dst.ID && inFolder:
				// An attachment of a space with an attachment folder stays
				// in it; only the URL follows the document's new directory,
				// so nothing is copied twice.
				newURL = docRelativeURL(targetDir, destRel)
				coverRel = destRel
			default:
				// The picture is copied beside the document at its new
				// place — or into the destination space's attachment folder
				// when that space has one — under the name it can keep, or
				// a numbered one when the name is taken by other content.
				// An assets/ or source-folder prefix has no meaning there
				// and is left out.
				folderMode := attachmentFolder(dst) != ""
				destDir, useFolder := targetDir, false
				destAssetsName := assetsDir
				orig := oldBase
				rebasedOrig := false
				cleanRel := path.Clean(strings.ReplaceAll(unescapeImagePath(oldBase), `\`, "/"))
				fromDocAssets := firstPathSegEqualFold(cleanRel, vault.DocAssetsDirName(d.rel))
				if folderMode {
					destDir, useFolder = attachmentFolder(dst), true
					clean := cleanRel
					for strings.HasPrefix(clean, "../") {
						clean = strings.TrimPrefix(clean, "../")
					}
					orig = clean
					switch {
					case attachmentFolder(src) != "" && attachmentFolder(src) != "." && strings.HasPrefix(asset, attachmentFolder(src)+"/"):
						orig = strings.TrimPrefix(asset, attachmentFolder(src)+"/")
					default:
						if rest, stripped := stripLeadingAssetsSegment(clean); stripped {
							orig = rest
						}
					}
				} else if perDocAssets(dst) || fromDocAssets {
					destAssetsName = vault.DocAssetsDirName(target)
					rest := path.Base(cleanRel)
					if r, stripped := stripLeadingAssetsSegment(cleanRel); stripped {
						rest = r
					}
					orig = path.Join(destAssetsName, rest)
					rebasedOrig = true
				}
				fileRel, made, firstUsed, copyErr := publishCopyIn(dst.Root, destDir, orig, destAssetsName, data, useFolder)
				if copyErr != nil {
					return to, copied, copyErr
				}
				if made != "" {
					created = append(created, made)
				}
				coverRel = fileRel
				if hasExclusiveAssets && strings.HasPrefix(file, oldExclusiveAssetsFull+string(filepath.Separator)) {
					migratedFromExclusive = append(migratedFromExclusive, file)
				}
				switch {
				case useFolder:
					newURL = docRelativeURL(targetDir, fileRel)
				case firstUsed:
					if !rebasedOrig {
						newURL = oldBase // the picture sits where the URL points
					} else {
						newURL = escapeImagePath(orig)
					}
				default:
					newURL = escapeImagePath(path.Join(destAssetsName, path.Base(fileRel)))
				}
			}
			if hasFrag {
				newURL += "#" + oldFrag
			}
			d.urls[old] = newURL
			if _, isCover := d.covers[old]; isCover {
				switch {
				case model.ValidCover(newURL):
					d.covers[old] = newURL
				case coverRel != "" && model.ValidCover(escapeImagePath(coverRel)):
					d.covers[old] = escapeImagePath(coverRel)
				}
			}
		}
		text, rewriteErr := relocateText(d.rel, d.original, d.urls, d.covers)
		if rewriteErr != nil {
			return to, copied, rewriteErr
		}
		if text != d.original {
			if err = vault.Write(dst.Root, target, text); err != nil {
				return to, copied, err
			}
			rewritten = append(rewritten, d)
		}
	}
	err = history.CopyTo(a.historyRoot(src), rel, a.historyRoot(dst), to, func(name, text string) (string, error) {
		for _, d := range docs {
			if d.rel == name {
				return relocateText(name, text, d.urls, d.covers)
			}
		}
		return text, nil
	})
	if err != nil {
		return to, copied, err
	}
	for _, d := range docs {
		if d.live == nil {
			continue
		}
		if d.live.isWhiteboard() || d.live.isPDF() || d.live.isBook() || d.live.isMDZ() || d.live.isDatabase() {
			if d.live.isWhiteboard() || d.live.isDatabase() {
				d.live.diskText = d.original
			}
			continue
		}
		d.live.ed.RelocateImages(d.urls, d.covers)
		text, _ := relocateText(d.rel, d.original, d.urls, d.covers)
		d.live.diskText = text
		d.live.baseline, _ = d.live.ed.Committed().Digest()
		d.live.rememberBaseline(d.live.ed.Committed())
		if d.live.source {
			d.live.refreshSourceFromModel()
		}
	}
	if cleanupErr := history.Forget(a.historyRoot(src), rel); cleanupErr != nil {
		a.notify("文档和历史已移动；原位置的历史副本未能清理。%v", cleanupErr)
	}
	if !copied && hasExclusiveAssets {
		finishMovedExclusiveDocAssets(oldExclusiveAssetsFull, dst.Root, to, attachmentFolder(dst) == "", migratedFromExclusive)
	}
	a.invalidateResolvedImages()
	a.relinkNoteSectionFiles(noteSectionMove{src, dst, rel, to}, true)
	return to, copied, nil
}

func (a *App) movingDocuments(sp *space.Space, rel string) ([]*movingDocument, error) {
	file, err := resolveFile(sp, rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	paths := []vault.Doc{{Path: rel}}
	if info.IsDir() {
		paths, err = vault.List(file)
		if err != nil {
			return nil, err
		}
		for i := range paths {
			paths[i].Path = path.Join(rel, paths[i].Path)
		}
	}
	var docs []*movingDocument
	for _, p := range paths {
		if !vault.IsDocument(p.Path) {
			continue
		}
		live := a.residentDocument(sp.ID, p.Path)
		if live != nil {
			live.waitAsyncSave()
			if live.sourceHasPendingEdits() {
				live.syncSourceToModel()
			}
		}
		if vault.IsPDF(p.Path) || vault.IsBook(p.Path) || vault.IsMDZ(p.Path) {
			docs = append(docs, &movingDocument{rel: p.Path, urls: map[string]string{}, covers: map[string]string{}, live: live})
			continue
		}
		text, err := readFile(sp, p.Path)
		if err != nil {
			return nil, err
		}
		d := &movingDocument{rel: p.Path, original: text, urls: map[string]string{}, covers: map[string]string{}, live: live}
		if vault.IsWhiteboard(p.Path) || vault.IsDatabase(p.Path) {
			docs = append(docs, d)
			continue
		}
		collect := func(text string) error {
			doc, err := imageDocument(p.Path, text)
			if err != nil {
				return err
			}
			doc.MapImages(func(url string) string { d.urls[url] = url; return url })
			if doc.Cover != "" {
				d.covers[doc.Cover] = doc.Cover
			}
			return nil
		}
		if err := collect(text); err != nil {
			return nil, err
		}
		if d.live != nil {
			for _, url := range d.live.ed.ImageURLs() {
				d.urls[url] = url
			}
			if cover := d.live.ed.Doc.Cover; cover != "" {
				d.covers[cover] = cover
			}
		}
		histRoot := a.historyRoot(sp)
		versions, err := history.List(histRoot, p.Path)
		if err != nil {
			return nil, err
		}
		for _, v := range versions {
			text, err := history.Read(histRoot, p.Path, v)
			if err != nil {
				return nil, err
			}
			if err := collect(text); err != nil {
				return nil, err
			}
		}
		docs = append(docs, d)
	}
	return docs, nil
}

func imageDocument(rel, text string) (*model.Document, error) {
	if vault.IsWhiteboard(rel) || vault.IsPDF(rel) || vault.IsBook(rel) || vault.IsMDZ(rel) {
		return model.New(), nil
	}
	if vault.IsMarkdown(rel) {
		if strings.HasPrefix(strings.TrimSpace(text), "{") {
			if doc, err := model.Decode(text); err == nil {
				return doc, nil
			}
		}
		return editor.ImportMarkdown(text), nil
	}
	return model.Decode(text)
}

func relocateText(rel, text string, urls map[string]string, covers ...map[string]string) (string, error) {
	if vault.IsWhiteboard(rel) || vault.IsPDF(rel) || vault.IsBook(rel) || vault.IsMDZ(rel) || vault.IsDatabase(rel) {
		return text, nil
	}
	changed := false
	for old, newURL := range urls {
		changed = changed || old != newURL
	}
	if !changed {
		return text, nil
	}
	mapURLs := func(doc *model.Document) {
		oldCover := doc.Cover
		doc.MapImages(func(url string) string {
			if to, ok := urls[url]; ok {
				return to
			}
			return url
		})
		if oldCover != "" && len(covers) > 0 && covers[0] != nil {
			if to, ok := covers[0][oldCover]; ok {
				doc.Cover = to
			}
		}
	}
	if vault.IsMarkdown(rel) {
		if strings.HasPrefix(strings.TrimSpace(text), "{") {
			if doc, err := model.Decode(text); err == nil {
				mapURLs(doc)
				return doc.Encode()
			}
		}
		doc := editor.ImportMarkdown(text)
		mapURLs(doc)
		if err := doc.Validate(); err != nil {
			return "", err
		}
		return editor.ExportMarkdown(doc), nil
	}
	doc, err := model.Decode(text)
	if err != nil {
		return "", err
	}
	mapURLs(doc)
	return doc.Encode()
}

// publishCopy copies data into the folder destDir of root at the document
// relative path the URL decoded names, or, when that is taken by other
// content or escapes the space, under a numbered name — inside destDir
// itself when it is an attachment folder, in its assets folder otherwise.
// It returns the space-relative file location, the file it created (empty
// when the file was already there with the same content) and whether the
// first candidate was used.
func publishCopy(root, destDir, original string, data []byte, folderMode bool) (fileRel, made string, firstUsed bool, err error) {
	return publishCopyIn(root, destDir, original, assetsDir, data, folderMode)
}

func publishCopyIn(root, destDir, original, assetsFolderName string, data []byte, folderMode bool) (fileRel, made string, firstUsed bool, err error) {
	if assetsFolderName == "" {
		assetsFolderName = assetsDir
	}
	decoded := unescapeImagePath(original)
	// Inside an attachment folder the copy keeps the name the URL points
	// at, minus parent segments: ../top.png names the space's root of the
	// old arrangement, and the copy belongs at the folder's top, never
	// outside it.
	cleaned := path.Clean(decoded)
	if folderMode {
		for strings.HasPrefix(cleaned, "../") {
			cleaned = cleaned[len("../"):]
		}
		if cleaned == ".." {
			cleaned = "."
		}
	}
	ext := vault.FileExt(decoded)
	stem := strings.TrimSuffix(assetName(path.Base(decoded)), ext)
	numbered := func(i int) string {
		name := fmt.Sprintf("%s-%d%s", stem, i, ext)
		if folderMode {
			return path.Join(destDir, name)
		}
		return path.Join(destDir, assetsFolderName, name)
	}
	for i := 0; ; i++ {
		rel := numbered(i)
		if i == 0 && cleaned != "." && cleaned != "" {
			rel = path.Join(destDir, cleaned)
		}
		full, resErr := vault.Resolve(root, rel)
		if resErr != nil {
			if i == 0 {
				// Parent references may have been readable outside the
				// source Space. Copy them into the destination, never
				// outside it.
				continue
			}
			return "", "", false, resErr
		}
		old, readErr := os.ReadFile(full)
		if readErr == nil {
			if bytes.Equal(old, data) {
				return rel, "", i == 0, nil
			}
			continue
		}
		if !errors.Is(readErr, fs.ErrNotExist) {
			return "", "", false, readErr
		}
		if err := fsutil.CreateFileAtomic(full, data, 0o644); errors.Is(err, fs.ErrExist) {
			continue
		} else if err != nil {
			return "", "", false, err
		}
		return rel, full, i == 0, nil
	}
}

func underAssetsOrAttachmentFolder(clean, folder string) bool {
	if underAttachmentFolder(clean, folder) {
		return true
	}
	clean = path.Clean(strings.ReplaceAll(clean, `\`, "/"))
	seg, _, _ := strings.Cut(clean, "/")
	return vault.IsAssetsDirName(seg)
}

func stripLeadingAssetsSegment(clean string) (string, bool) {
	if seg, rest, ok := strings.Cut(clean, "/"); ok && vault.IsAssetsDirName(seg) && rest != "" && rest != "." {
		return rest, true
	}
	return clean, false
}

func firstPathSegEqualFold(clean, want string) bool {
	if clean == "" || want == "" {
		return false
	}
	seg, rest, ok := strings.Cut(clean, "/")
	return ok && rest != "" && strings.EqualFold(seg, want)
}

func finishMovedExclusiveDocAssets(oldAssetsFull, dstRoot, dstDocRel string, keepBesideDoc bool, migrated []string) {
	for _, f := range migrated {
		_ = os.Remove(f)
	}
	if keepBesideDoc && vault.IsDocument(dstDocRel) {
		if dstAssetsFull, err := vault.Resolve(dstRoot, vault.DocAssetsRel(dstDocRel)); err == nil && dstAssetsFull != oldAssetsFull {
			if entries, rErr := os.ReadDir(oldAssetsFull); rErr == nil {
				for _, e := range entries {
					if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
						continue
					}
					srcFile := filepath.Join(oldAssetsFull, e.Name())
					dstFile := filepath.Join(dstAssetsFull, e.Name())
					if _, stErr := os.Lstat(dstFile); errors.Is(stErr, fs.ErrNotExist) {
						if mkErr := os.MkdirAll(dstAssetsFull, 0o755); mkErr == nil {
							_ = os.Rename(srcFile, dstFile)
						}
					}
				}
			}
		}
	}
	if entries, err := os.ReadDir(oldAssetsFull); err == nil && len(entries) == 0 {
		_ = os.Remove(oldAssetsFull)
	}
}

// renameWithResources renames rel to name in sp and, when rel is a document
// with an exclusive sibling "<oldStem>.assets" directory, renames/merges that
// directory to "<newStem>.assets" and rebases image, cover, history, and live
// editor references accordingly.
func (a *App) renameWithResources(sp *space.Space, rel, name string) (string, error) {
	if sp == nil || sp.IsExternal() || !vault.IsDocument(rel) {
		return renameFile(sp, rel, name)
	}
	_, oldAssetsFull, hasExclusive := vault.ExclusiveDocAssets(sp.Root, rel)
	to, err := renameFile(sp, rel, name)
	if err != nil || to == rel || !hasExclusive || vault.Title(rel) == vault.Title(to) {
		return to, err
	}
	oldAssetsDir := vault.DocAssetsDirName(rel)
	newAssetsDir := vault.DocAssetsDirName(to)
	newAssetsRel := vault.DocAssetsRel(to)
	newAssetsFull, rErr := vault.Resolve(sp.Root, newAssetsRel)
	if rErr != nil {
		return to, nil
	}

	entryMap := map[string]string{}
	renamedAssets := false
	if _, stErr := os.Lstat(newAssetsFull); errors.Is(stErr, fs.ErrNotExist) {
		if mvErr := os.Rename(oldAssetsFull, newAssetsFull); mvErr == nil {
			a.markSelfWrite(newAssetsFull)
			renamedAssets = true
		}
	} else if nfi, stErr := os.Lstat(newAssetsFull); stErr == nil && nfi.IsDir() {
		if entries, dErr := os.ReadDir(oldAssetsFull); dErr == nil {
			renamedAssets = true
			for _, e := range entries {
				if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
					continue
				}
				srcFile := filepath.Join(oldAssetsFull, e.Name())
				data, readErr := os.ReadFile(srcFile)
				if readErr != nil {
					continue
				}
				fileRel, made, _, cpErr := publishCopyIn(sp.Root, parentDir(to), path.Join(newAssetsDir, e.Name()), newAssetsDir, data, false)
				if cpErr != nil {
					continue
				}
				if made != "" {
					a.markSelfWrite(made)
				}
				entryMap[e.Name()] = path.Base(fileRel)
				_ = os.Remove(srcFile)
			}
			if rem, remErr := os.ReadDir(oldAssetsFull); remErr == nil && len(rem) == 0 {
				_ = os.Remove(oldAssetsFull)
			}
		}
	}
	if !renamedAssets {
		return to, nil
	}

	mapOne := func(raw string) string {
		if _, _, section := wiki.ParseSectionRef(raw); section {
			return raw
		}
		base, frag, hasFrag := strings.Cut(raw, "#")
		clean := path.Clean(strings.ReplaceAll(unescapeImagePath(base), `\`, "/"))
		if !firstPathSegEqualFold(clean, oldAssetsDir) {
			return raw
		}
		_, rest, _ := strings.Cut(clean, "/")
		if mapped, ok := entryMap[rest]; ok {
			rest = mapped
		}
		next := escapeImagePath(path.Join(newAssetsDir, rest))
		if hasFrag {
			next += "#" + frag
		}
		return next
	}

	live := a.residentDocument(sp.ID, rel)
	if live != nil {
		live.waitAsyncSave()
	}

	urls := map[string]string{}
	collectFromText := func(text string) {
		if doc, dErr := imageDocument(to, text); dErr == nil {
			doc.MapImages(func(u string) string {
				if next := mapOne(u); next != u {
					urls[u] = next
				}
				return u
			})
		}
	}

	diskText, readErr := vault.Read(sp.Root, to)
	if readErr == nil {
		collectFromText(diskText)
	}
	if live != nil && !live.isWhiteboard() && !live.isPDF() && !live.isBook() && !live.isMDZ() && !live.isDatabase() {
		for _, u := range live.ed.ImageURLs() {
			if next := mapOne(u); next != u {
				urls[u] = next
			}
		}
	}
	histRoot := a.historyRoot(sp)
	if versions, hErr := history.List(histRoot, rel); hErr == nil {
		for _, v := range versions {
			if hText, rErr := history.Read(histRoot, rel, v); rErr == nil {
				collectFromText(hText)
			}
		}
	}

	if len(urls) > 0 {
		if readErr == nil {
			if rewritten, wErr := relocateText(to, diskText, urls); wErr == nil && rewritten != diskText {
				if vault.Write(sp.Root, to, rewritten) == nil {
					diskText = rewritten
				}
			}
		}
		_ = history.CopyTo(histRoot, rel, histRoot, to, func(hName, hText string) (string, error) {
			return relocateText(hName, hText, urls)
		})
		_ = history.Forget(histRoot, rel)

		if live != nil && !live.isWhiteboard() && !live.isPDF() && !live.isBook() && !live.isMDZ() && !live.isDatabase() {
			wasClean := !live.changed()
			live.ed.RelocateImages(urls)
			if readErr == nil {
				live.diskText = diskText
			}
			if wasClean {
				live.baseline, _ = live.ed.Committed().Digest()
				live.rememberBaseline(live.ed.Committed())
				if live.source {
					live.refreshSourceFromModel()
				}
			}
		}
	}
	a.invalidateResolvedImages()
	return to, nil
}

func rewriteRestoredDocAssets(root, oldRel, newRel string) {
	oldDir := vault.DocAssetsDirName(oldRel)
	newDir := vault.DocAssetsDirName(newRel)
	if oldDir == newDir {
		return
	}
	text, err := vault.Read(root, newRel)
	if err != nil {
		return
	}
	doc, err := imageDocument(newRel, text)
	if err != nil {
		return
	}
	urls := map[string]string{}
	doc.MapImages(func(raw string) string {
		if _, _, section := wiki.ParseSectionRef(raw); section {
			return raw
		}
		base, frag, hasFrag := strings.Cut(raw, "#")
		clean := path.Clean(strings.ReplaceAll(unescapeImagePath(base), `\`, "/"))
		if !firstPathSegEqualFold(clean, oldDir) {
			return raw
		}
		_, rest, _ := strings.Cut(clean, "/")
		next := escapeImagePath(path.Join(newDir, rest))
		if hasFrag {
			next += "#" + frag
		}
		if next != raw {
			urls[raw] = next
		}
		return raw
	})
	if len(urls) == 0 {
		return
	}
	if rewritten, err := relocateText(newRel, text, urls); err == nil && rewritten != text {
		_ = vault.Write(root, newRel, rewritten)
	}
}
