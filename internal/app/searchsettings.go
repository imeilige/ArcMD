package app

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsSearchIndex configures documents that contribute only their names
// to the command bar index. This is useful for large folders and archives.
func (a *App) settingsSearchIndex(pal settingsLook) {
	if a.prefs == nil {
		return
	}
	rules := &a.prefs.SearchIndex
	settingsSection(pal, i18n.T("搜索索引"), i18n.T("大文件夹或压缩包可以只索引文件名；正文、双链和标签不会加入全文索引。"))
	settingsGroup("search-name-only-folders", func() {
		for i, folder := range rules.NameOnlyFolders {
			index, value := i, folder
			ui.Row().Key("search-folder-"+value).Style(style.Height(38), style.Padding(0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(iconFolder).Style(style.FontSize(15), style.TextColor(pal.muted), style.NoShrink(true))
				ui.Text(filepath.Base(value)).Style(style.FontSize(12.5), style.TextColor(pal.text), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Tooltip(value)
				settingsBtn(pal, "search-folder-remove-"+strconv.Itoa(index), i18n.T("移除"), sbtnGhost, false).OnClick(func() {
					rules.NameOnlyFolders = append(rules.NameOnlyFolders[:index], rules.NameOnlyFolders[index+1:]...)
					a.saveSearchIndex()
				})
			})
		}
		ui.Row().Style(style.Padding(8, 12), style.Justify(style.End)).Children(func() {
			settingsBtn(pal, "search-folder-add", i18n.T("添加文件夹…"), sbtnSecondary, false).OnClick(a.chooseSearchNameOnlyFolder)
		})
	})
	settingsDivider(pal)
	settingsGroup("search-name-only-extensions", func() {
		for i, ext := range rules.NameOnlyExtensions {
			index, value := i, ext
			ui.Row().Key("search-ext-"+value).Style(style.Height(38), style.Padding(0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(iconFileType).Style(style.FontSize(15), style.TextColor(pal.muted), style.NoShrink(true))
				ui.Text(value).Style(style.FontSize(12.5), style.TextColor(pal.text), style.Grow(1))
				settingsBtn(pal, "search-ext-remove-"+strconv.Itoa(index), i18n.T("移除"), sbtnGhost, false).OnClick(func() {
					rules.NameOnlyExtensions = append(rules.NameOnlyExtensions[:index], rules.NameOnlyExtensions[index+1:]...)
					a.saveSearchIndex()
				})
			})
		}
		ui.Row().Style(style.Padding(8, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
			input := a.textInput(&a.searchExtBuf)
			input.OnSubmit(func() { a.addSearchExtension() })
			settingsInputStyle(input, pal).Style(style.Grow(1)).Placeholder(".pdf")
			settingsBtn(pal, "search-ext-add", i18n.T("添加"), sbtnSecondary, false).OnClick(a.addSearchExtension)
		})
	})
	settingsCallout(pal, "search-index-hint", iconSearch, i18n.T("规则改变后索引会在后台重建。"))
}

func (a *App) addSearchExtension() {
	if a.prefs == nil {
		return
	}
	next := prefs.NormalizeNameOnlyExtensions(a.searchExtBuf)
	if len(next) == 0 {
		return
	}
	ext := next[0]
	for _, existing := range a.prefs.SearchIndex.NameOnlyExtensions {
		if existing == ext {
			a.searchExtBuf = ""
			return
		}
	}
	a.prefs.SearchIndex.NameOnlyExtensions = append(a.prefs.SearchIndex.NameOnlyExtensions, ext)
	a.searchExtBuf = ""
	a.saveSearchIndex()
}

func (a *App) saveSearchIndex() {
	if a.prefs == nil {
		return
	}
	a.savePrefs()
	a.refreshSearch()
}

func (a *App) chooseSearchNameOnlyFolder() {
	if a.win == nil || a.prefs == nil {
		return
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: i18n.T("选择仅索引文件名的文件夹"), Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := strings.TrimSpace(filepath.Clean(paths[0]))
		if chosen == "" || chosen == "." {
			return
		}
		win.Update(func() {
			for _, existing := range a.prefs.SearchIndex.NameOnlyFolders {
				if existing == chosen {
					return
				}
			}
			a.prefs.SearchIndex.NameOnlyFolders = append(a.prefs.SearchIndex.NameOnlyFolders, chosen)
			a.saveSearchIndex()
		})
	}()
}
