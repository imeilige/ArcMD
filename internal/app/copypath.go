package app

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// relativeCopyPath formats rel inside a folder-backed space as a clean
// slash-separated path without a leading "./" or trailing "/". The built-in
// external space has no shared folder root, so relative paths do not apply.
func relativeCopyPath(sp *space.Space, rel string) (string, bool) {
	if sp == nil || sp.IsExternal() {
		return "", false
	}
	s := filepath.ToSlash(rel)
	if s == "" || path.IsAbs(s) || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", false
	}
	for seg := range strings.SplitSeq(s, "/") {
		if seg == ".." {
			return "", false
		}
	}
	clean := path.Clean(s)
	clean = strings.TrimPrefix(clean, "./")
	clean = strings.TrimSuffix(clean, "/")
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", false
	}
	return clean, true
}

// absoluteCopyPath resolves rel of sp to its clean absolute path on disk using
// the host platform's native path separator.
func absoluteCopyPath(sp *space.Space, rel string) (string, bool) {
	if sp == nil {
		return "", false
	}
	if sp.IsExternal() {
		full, err := vault.Files(sp.ExternalFiles).Resolve(rel)
		if err != nil {
			return "", false
		}
		return filepath.Clean(full), true
	}
	full, err := resolveFile(sp, rel)
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(full) {
		abs, err := filepath.Abs(full)
		if err != nil {
			return "", false
		}
		full = abs
	}
	return filepath.Clean(full), true
}

// formatEntryPaths collects relative or absolute paths for rels in order,
// deduplicating repeated entries while skipping invalid ones.
func formatEntryPaths(sp *space.Space, rels []string, absolute bool) []string {
	if sp == nil || len(rels) == 0 {
		return nil
	}
	out := make([]string, 0, len(rels))
	seen := make(map[string]bool, len(rels))
	for _, rel := range rels {
		var (
			p  string
			ok bool
		)
		if absolute {
			p, ok = absoluteCopyPath(sp, rel)
		} else {
			p, ok = relativeCopyPath(sp, rel)
		}
		if !ok || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// copyEntryPaths writes the formatted paths of rels to the system text
// clipboard (one per line) and shows a toast confirming the copy.
func (a *App) copyEntryPaths(c *ui.Context, sp *space.Space, rels []string, absolute bool) {
	if c == nil {
		return
	}
	paths := formatEntryPaths(sp, rels, absolute)
	if len(paths) == 0 {
		a.notify("无法获取路径。")
		return
	}
	c.WriteClipboard(strings.Join(paths, "\n"))
	switch {
	case absolute && len(paths) == 1:
		a.notify("已复制绝对路径")
	case absolute:
		a.notify("已复制 %d 个绝对路径", len(paths))
	case len(paths) == 1:
		a.notify("已复制相对路径")
	default:
		a.notify("已复制 %d 个相对路径", len(paths))
	}
}

// copyPathMenuItems appends the "Copy Relative Path" (for folder-backed spaces)
// and "Copy Absolute Path" entries to a sidebar context menu.
func (a *App) copyPathMenuItems(c *ui.Context, m *ui.Menu, sp *space.Space, rels []string) {
	disabled := sp == nil || len(rels) == 0
	if sp == nil || !sp.IsExternal() {
		if menuItem(m, iconLink, i18n.T("复制相对路径")).Disabled(disabled).Chosen() {
			a.copyEntryPaths(c, sp, rels, false)
		}
	}
	if menuItem(m, iconCopy, i18n.T("复制绝对路径")).Disabled(disabled).Chosen() {
		a.copyEntryPaths(c, sp, rels, true)
	}
}
