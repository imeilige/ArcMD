package app

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/trashbin"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

// Recently deleted (package trashbin): what goes to the system's trash
// from ArcMD is copied first, so that the library's page can list it and
// put it back where it was for thirty days (library.go).

func (a *App) hasOtherDocRefsUnderDir(sp *space.Space, excludeDocRel, dirFull string) bool {
	if sp == nil || sp.IsExternal() || dirFull == "" {
		return false
	}
	dirCanon := canonicalPath(dirFull)
	prefix := dirCanon + string(filepath.Separator)
	refs := a.collectSpaceAttachmentRefsExcept(sp, false, excludeDocRel)
	for refCanon, n := range refs {
		if n > 0 && (refCanon == dirCanon || strings.HasPrefix(refCanon, prefix)) {
			return true
		}
	}
	return false
}

func (a *App) exclusiveDocAssetsForTrash(sp *space.Space, rel string) (assetsRel, assetsFull string, ok bool) {
	if sp == nil || sp.IsExternal() || !vault.IsDocument(rel) {
		return "", "", false
	}
	if ar, af, ok := vault.ExclusiveDocAssets(sp.Root, rel); ok {
		return ar, af, true
	}
	if ar, af, ok := vault.ExclusiveDocSubdirAssets(sp.Root, rel, attachmentAssetsName(sp)); ok {
		if !a.hasOtherDocRefsUnderDir(sp, rel, af) {
			return ar, af, true
		}
	}
	return "", "", false
}

// keepDeleted copies the file or folder at rel of the space before it goes
// to the trash; failing, only the trash has it.
func (a *App) keepDeleted(spaceID, spaceName, root, rel string) (trashbin.Item, bool) {
	var assetsRel string
	if sp := a.state.Get(spaceID); sp != nil && !sp.IsExternal() && vault.IsDocument(rel) {
		if ar, _, ok := a.exclusiveDocAssetsForTrash(sp, rel); ok {
			assetsRel = ar
		}
	}
	it, err := a.bin.AddWithAssets(spaceID, spaceName, root, rel, assetsRel, time.Now())
	if err != nil {
		if trashbin.TooLarge(err) {
			a.notify("「%s」太大，ArcMD 不保留副本，可在系统废纸篓中找回。", path.Base(rel))
		}
		return trashbin.Item{}, false
	}
	return it, true
}

// trashDocOrItem moves full to the system trash and, when rel exclusively owns
// a sibling "<stem>.assets" or "<assets>/<stem>" directory on disk, moves that
// directory to the trash alongside it.
func (a *App) trashDocOrItem(sp *space.Space, rel, full string) error {
	var assetsFull, assetsParent string
	if sp != nil && !sp.IsExternal() {
		if _, af, ok := a.exclusiveDocAssetsForTrash(sp, rel); ok {
			assetsFull = af
			if vault.IsDocument(rel) {
				if _, subFull, subOK := vault.ExclusiveDocSubdirAssets(sp.Root, rel, attachmentAssetsName(sp)); subOK && subFull == af {
					assetsParent = filepath.Dir(af)
				}
			}
		}
	}
	if err := a.trashItem(full); err != nil {
		return err
	}
	if assetsFull != "" {
		_ = a.trashItem(assetsFull)
		if assetsParent != "" {
			if entries, err := os.ReadDir(assetsParent); err == nil && len(entries) == 0 {
				_ = os.Remove(assetsParent)
			}
		}
	}
	return nil
}

// restoreDeleted puts the item back in its space, numbered when its name
// is taken, and opens it when it is a document of the active space.
func (a *App) restoreDeleted(it trashbin.Item) {
	sp := a.state.Get(it.Space)
	if sp == nil {
		a.notify("「%s」所在的空间「%s」已从 ArcMD 移除，无法恢复。", it.Name(), it.SpaceName)
		return
	}
	rel, err := a.bin.Restore(it, sp.Root)
	if err != nil {
		a.notify("恢复「%s」失败。%v", it.Name(), err)
		return
	}
	if it.Assets && rel != it.Path && vault.IsDocument(rel) {
		rewriteRestoredDocAssets(sp.Root, it.Path, rel, attachmentAssetsName(sp), it.AssetsRel)
	}
	a.invalidateResolvedImages()
	a.invalidateConflictsCache()
	a.library.items, a.library.err = a.bin.List(time.Now())
	if sp == a.state.ActiveSpace() {
		a.refreshTree()
		if dir := path.Dir(rel); dir != "." {
			sp.SetExpanded(dir, true)
		}
		if vault.IsDocument(rel) {
			a.closeLibrary()
			a.open(rel)
		}
	}
	a.notify("已恢复「%s」到 %s / %s", path.Base(rel), sp.Name, strings.TrimSuffix(rel, "/"+path.Base(rel)))
}
