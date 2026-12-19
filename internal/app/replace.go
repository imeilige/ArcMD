package app

// Find and replace across documents (⇧⌘R, the command bar): the text is
// found as the find box finds it, ignoring case, in the active space or
// every space, each document listed with how many times and where; 全部替换
// changes every native document, an open one through its editor as one
// step of its history, the others on disk past the conflict check, and a
// toast offers to put them back. Markdown documents are listed but kept
// byte for byte, as everywhere else: they change once converted.

import (
	"fmt"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/search"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// replaceState is the window of the find and replace across documents.
type replaceState struct {
	open       bool
	find, with string
	// everywhere searches every space, not only the active one.
	everywhere bool
	// findFocused and withFocused are what the window showed last frame.
	// findIdle and withIdle are when each field last kept no focus, so text
	// left in one for replaceHistoryIdle moves to its history and clears.
	findFocused, withFocused bool
	findIdle, withIdle       time.Time
}

// replaceLimit is how many documents the window lists and changes at most.
const replaceLimit = 500

// replaceHistoryIdle is how long a field keeps its text without focus
// before it moves to the history and clears.
const replaceHistoryIdle = 10 * time.Minute

// openReplaceAll shows the window, starting from the open document's
// selection when it has one.
func (a *App) openReplaceAll() {
	defer a.modelChanged()
	a.replace.open = true
	if d := a.doc; d != nil && d.loadErr == nil {
		if d.source && d.sourceInit {
			if sel := runeSlice(d.preview, d.sourceSelStart, d.sourceSelEnd); sel != "" && !strings.ContainsAny(sel, "\n\r") && utf8.RuneCountInString(sel) <= 80 {
				a.replace.find = sel
			}
			return
		}
		if sel := d.ed.Selection().Range; sel.Start != sel.End {
			if text, _ := d.ed.TextForRange(sel); !strings.ContainsAny(text, "\n ") && utf8.RuneCountInString(text) <= 80 {
				a.replace.find = text
			}
		}
	}
}

// replaceHits are the documents holding what is to be found, in scope.
func (a *App) replaceHits() []search.Hit {
	r := &a.replace
	if !search.Worth(r.find) {
		return nil
	}
	active := a.state.ActiveSpace()
	var out []search.Hit
	for _, h := range a.liveIndex().Search(r.find, nil, replaceLimit) {
		if r.everywhere || active != nil && h.Space == active.ID {
			out = append(out, h)
		}
	}
	return out
}

// replaceFold replaces every match of find in s, ignoring case as the
// find box does, and says how many there were.
func replaceFold(s, find, with string) (string, int) {
	q := []rune(strings.Map(unicode.ToLower, find))
	if len(q) == 0 {
		return s, 0
	}
	runes := []rune(s)
	var out strings.Builder
	n := 0
	for i := 0; i < len(runes); {
		if i+len(q) <= len(runes) {
			ok := true
			for j, r := range q {
				if unicode.ToLower(runes[i+j]) != r {
					ok = false
					break
				}
			}
			if ok {
				out.WriteString(with)
				i += len(q)
				n++
				continue
			}
		}
		out.WriteRune(runes[i])
		i++
	}
	if n == 0 {
		return s, 0
	}
	return out.String(), n
}

// replacedFile is a document changed on disk, with its text before and
// after, to put back when nothing changed it since.
type replacedFile struct {
	space, rel    string
	before, after string
}

// replaceEverywhere replaces in every native document of the hits, and
// offers to undo it.
func (a *App) replaceEverywhere() {
	r := a.replace
	find := strings.TrimSpace(r.find)
	hits := a.replaceHits()
	if find == "" || len(hits) == 0 {
		return
	}
	resident := map[place]*document{}
	for _, d := range a.residentDocuments() {
		if d.loadErr == nil {
			resident[place{d.space.ID, d.rel}] = d
		}
	}
	count, docs, skipped, failed := 0, 0, 0, 0
	var files []replacedFile
	var edited []*document
	for _, h := range hits {
		sp := a.state.Get(h.Space)
		if sp == nil {
			continue
		}
		n := 0
		change := func(s string) string {
			out, k := replaceFold(s, find, r.with)
			n += k
			return out
		}
		if sp.IsReadOnly(h.Path) || vault.IsPDF(h.Path) || vault.IsBook(h.Path) || vault.IsMDZ(h.Path) {
			skipped++
			continue
		}
		if d := resident[place{h.Space, h.Path}]; d != nil {
			if d.isPDF() || d.isBook() || d.isMDZ() || d.isDatabase() {
				skipped++
				continue
			}
			if d.isWhiteboard() {
				if d.boardReadOnly {
					skipped++
					continue
				}
				if d.board.MapText(change) {
					count, docs = count+n, docs+1
					edited = append(edited, d)
				}
				continue
			}
			if d.ed.ReadOnly {
				skipped++
				continue
			}
			if d.sourceHasPendingEdits() {
				d.syncSourceToModel()
			}
			if d.ed.Engine.MapText(change) {
				if d.source {
					d.refreshSourceFromModel()
				}
				count, docs = count+n, docs+1
				edited = append(edited, d)
			}
			continue
		}
		before, err := readFile(sp, h.Path)
		if err != nil {
			failed++
			continue
		}
		d := a.openDoc(sp, h.Path, before, false)
		if d.loadErr != nil {
			continue
		}
		if d.isDatabase() {
			continue
		}
		var ok bool
		if d.isWhiteboard() {
			ok = d.board.MapText(change)
		} else {
			ok = d.ed.Engine.MapText(change)
		}
		if !ok {
			continue
		}
		if err := d.save(); err != nil {
			failed++
			a.notify("替换 %s 失败。%v", h.Path, err)
			continue
		}
		after, _ := readFile(sp, d.rel)
		files = append(files, replacedFile{sp.ID, d.rel, before, after})
		count, docs = count+n, docs+1
	}
	a.refreshSearch()
	note := ""
	if skipped > 0 {
		note = fmt.Sprintf(i18n.T("，跳过 %d 篇只读文档"), skipped)
	}
	if failed > 0 {
		note += fmt.Sprintf(i18n.T("，%d 篇失败"), failed)
	}
	if docs == 0 {
		a.notify("没有可替换的文档%s。", note)
		return
	}
	a.replace.open = false
	a.offerUndo(fmt.Sprintf(i18n.T("已在 %d 篇文档中替换 %d 处%s"), docs, count, note), "「"+find+"」→「"+r.with+"」", func() {
		a.undoReplace(files, edited)
	})
}

// undoReplace puts back the documents a replace changed: the open ones
// through their editors' undo, the others when they still hold what the
// replace wrote.
func (a *App) undoReplace(files []replacedFile, edited []*document) {
	for _, d := range edited {
		if d.isWhiteboard() {
			d.board.Undo()
		} else {
			d.ed.Undo()
			if d.source {
				d.refreshSourceFromModel()
			}
		}
	}
	kept := 0
	for _, f := range files {
		sp := a.state.Get(f.space)
		if sp == nil || sp.IsReadOnly(f.rel) {
			kept++
			continue
		}
		now, err := readFile(sp, f.rel)
		if err != nil || now != f.after {
			kept++ // changed since: leave it
			continue
		}
		if err := writeFile(sp, f.rel, f.before); err != nil {
			kept++
		}
	}
	a.refreshSearch()
	if kept > 0 {
		a.notify("%d 篇文档在替换后又被修改，没有撤销。", kept)
	}
}

// replaceHistoryTick moves text left in a field without focus for
// replaceHistoryIdle to that field's history, and clears it, whether the
// window is open or closed: closing the window keeps what was typed in
// memory until the time is up.
func (a *App) replaceHistoryTick(c *ui.Context) {
	if a.prefs == nil {
		return
	}
	r := &a.replace
	now := c.Now()
	findFocused, withFocused := false, false
	if r.open {
		findFocused, withFocused = r.findFocused, r.withFocused
	}
	changed := a.replaceFieldIdle(c, now, findFocused, &r.find, &a.prefs.FindHistory, &r.findIdle)
	changed = a.replaceFieldIdle(c, now, withFocused, &r.with, &a.prefs.ReplaceHistory, &r.withIdle) || changed
	if changed {
		a.savePrefs()
		a.modelChanged()
	}
}

// replaceFieldIdle handles one field; it reports whether its history
// changed.
func (a *App) replaceFieldIdle(c *ui.Context, now time.Time, focused bool, value *string, history *[]string, idle *time.Time) bool {
	if focused || strings.TrimSpace(*value) == "" {
		*idle = time.Time{}
		return false
	}
	if idle.IsZero() {
		*idle = now
		c.After(replaceHistoryIdle, a.modelChanged)
		return false
	}
	if left := replaceHistoryIdle - now.Sub(*idle); left > 0 {
		return false
	}
	*history = pushReplaceHistory(*history, *value)
	*value = ""
	*idle = time.Time{}
	return true
}

// pushReplaceHistory puts term first in list, dropping its earlier copy,
// and keeps the most recent prefs.HistoryLimit terms.
func pushReplaceHistory(list []string, term string) []string {
	term = strings.TrimSpace(term)
	if term == "" {
		return list
	}
	out := make([]string, 0, prefs.HistoryLimit)
	out = append(out, term)
	for _, old := range list {
		if old == term {
			continue
		}
		out = append(out, old)
		if len(out) == prefs.HistoryLimit {
			break
		}
	}
	return out
}

// historyChipFill and historyChipHover are the quiet pills of the find
// and replace history, under the inputs they belong to.
func historyChipFill(t *ui.Theme) style.Color  { return t.Text.Alpha(0.05) }
func historyChipHover(t *ui.Theme) style.Color { return t.Text.Alpha(0.10) }

// replaceView is the window.
func (a *App) replaceView() {
	c := ui.Current()
	r := &a.replace
	if !r.open {
		return
	}

	w, h := c.Size().Peek().Width, c.Size().Peek().Height
	a.spaceModal("replace-all", &r.open, func(t *ui.Theme) {
		ui.Column().Key("replace-body").Style(style.Width(min(620, w-t.Space(20))), style.Height(min(520, h-t.Space(20)))).Style(style.Gap(12)).Children(func() {
			ui.Text(i18n.T("在所有文档中查找和替换")).Style(style.FontSize(16), style.FontWeight(600))
			var findField, withField ui.Element
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(i18n.T("查找")).Style(style.Width(36), style.TextColor(t.TextMuted))
					findField = a.textInput(&r.find).Placeholder(i18n.T("要查找的文字（不区分大小写）")).Style(style.Grow(1)).AutoFocus().Label(i18n.T("查找"))
				})
				r.findFocused = findField.FocusWithin()
				a.replaceHistoryStrip("replace-find-history", i18n.T("查找历史"), i18n.T("清空查找历史"), a.prefs.FindHistory, func(term string) {
					r.find = term
					findField.Focus()
				}, func() {
					a.prefs.FindHistory = nil
					a.savePrefs()
					a.modelChanged()
				})
			})
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(i18n.T("替换")).Style(style.Width(36), style.TextColor(t.TextMuted))
					withField = a.textInput(&r.with).Placeholder(i18n.T("替换为（留空即删除）")).Style(style.Grow(1)).Label(i18n.T("替换为"))
				})
				r.withFocused = withField.FocusWithin()
				a.replaceHistoryStrip("replace-with-history", i18n.T("替换历史"), i18n.T("清空替换历史"), a.prefs.ReplaceHistory, func(term string) {
					r.with = term
					withField.Focus()
				}, func() {
					a.prefs.ReplaceHistory = nil
					a.savePrefs()
					a.modelChanged()
				})
			})
			scope := 0
			if r.everywhere {
				scope = 1
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T("范围")).Style(style.Width(36), style.TextColor(t.TextMuted))
				choice := ui.NewSignal(scope)
				ui.Segmented(choice, i18n.T("当前空间"), i18n.T("所有空间")).Key("replace-scope").Label(i18n.T("范围")).OnChange(func() { r.everywhere = choice.Peek() == 1; a.modelChanged() })
			})
			ui.DynamicOn(func() struct {
				query string
				all   bool
			} {
				a.watchModel()
				return struct {
					query string
					all   bool
				}{r.find, r.everywhere}
			}, func(struct {
				query string
				all   bool
			}) {
				hits := a.replaceHits()
				total := 0
				for _, hit := range hits {
					total += hit.Count
				}
				ui.ScrollView().Key("replace-hits").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Gap(2)).Children(func() {
						switch {
						case !search.Worth(r.find):
							ui.Text(i18n.T("输入至少两个字符（或一个汉字）开始查找。")).Style(style.FontSize(13), style.TextColor(t.TextMuted), style.Padding(16, 4))
						case len(hits) == 0:
							ui.Text(i18n.T("没有找到「")+strings.TrimSpace(r.find)+"」。").Style(style.FontSize(13), style.TextColor(t.TextMuted), style.Padding(16, 4))
						}
						for _, hit := range hits {
							a.replaceRow(hit)
						}
					})
				})
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					summary := ""
					if len(hits) > 0 {
						summary = fmt.Sprintf(i18n.T("%d 篇文档，共 %d 处"), len(hits), total)
					}
					ui.Text(summary).Style(style.FontSize(12), style.TextColor(t.TextMuted), style.Grow(1))
					a.button("replace-cancel", i18n.T("取消"), sbtnSecondary, false).OnClick(func() {
						r.open = false
					})
					a.button("replace-go", i18n.T("全部替换"), sbtnPrimary, len(hits) == 0).OnClick(func() {
						a.replaceEverywhere()
					})
				})
			})
		})
	})
}

// replaceHistoryStrip draws the terms one field's history keeps as quiet
// chips, each putting its term back with a click, and one Clear at the end.
// It draws nothing before a term is remembered.
func (a *App) replaceHistoryStrip(key, label, clearLabel string, terms []string, use func(string), clear func()) {
	if len(terms) == 0 {
		return
	}
	c := ui.Current()
	t := c.Theme()
	ui.Row().Key(key).Style(style.MarginLeft(46), style.Wrap(true), style.Gap(6), style.Align(style.Center)).Label(label).Children(func() {
		for _, term := range terms {
			ui.ButtonBase().Key(key+":"+term).Style(style.Height(24), style.PaddingX(9), style.Radius(6),
				style.Align(style.Center), style.Background(historyChipFill(t)), style.Hover(style.Background(historyChipHover(t))),
				style.Cursor(style.CursorPointer)).Label(term).Tooltip(term).OnClick(func() { use(term) }).Children(func() {
				ui.Text(term).Style(style.FontSize(11.5), style.TextColor(t.TextMuted), style.SingleLine(true), style.MaxWidth(140))
			})
		}
		a.button(key+":clear", i18n.T("清空"), sbtnGhost, false).Label(clearLabel).OnClick(clear)
	})
}

// replaceRow is a document holding the text: its name, where it is, the
// count and the first match in its line; clicking opens it there.
func (a *App) replaceRow(hit search.Hit) {
	c := ui.Current()
	t := c.Theme()
	sp := a.state.Get(hit.Space)
	if sp == nil {
		return
	}
	row := ui.ButtonBase().Key("replace-hit:"+hit.Space+":"+hit.Path).Style(style.Padding(6, 10, 6, 10), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(i18n.T("打开 ") + vault.Title(hit.Path))
	row.Style(style.Hover(style.Background(hoverFill(t))))
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(docName(vault.Title(hit.Path))).Style(style.FontSize(14), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Text(placeHint(sp, hit.Path)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			ui.RichText(func() {
				ui.Text(hit.Snippet[:hit.Match[0]])
				ui.Text(hit.Snippet[hit.Match[0]:hit.Match[1]]).Style(style.TextColor(style.Palette.Text), style.FontWeight(600), style.Background(searchMark(t)), style.Radius(3))
				ui.Text(hit.Snippet[hit.Match[1]:])
			}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0))
		})
		ui.Textf(i18n.T("%d 处"), hit.Count).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
	})
	row.OnClick(func() {
		a.replace.open = false
		a.openAtText(hit.Space, hit.Path, a.replace.find)
	})
}

// placeHint is where a document is, for a list: its space and folder.
func placeHint(sp *space.Space, rel string) string {
	if dir := path.Dir(rel); dir != "." {
		return sp.Name + " / " + dir
	}
	return sp.Name
}
