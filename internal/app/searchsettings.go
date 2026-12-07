package app

import (
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// settingsSearchIndex edits the folders and suffixes whose documents are
// listed by name but not read into the full-text index.
func (a *App) settingsSearchIndex(c *ui.Context, pal settingsLook) {
	if a.prefs == nil {
		return
	}
	rules := &a.prefs.SearchIndex
	settingsSection(c, pal, i18n.T("索引"), "")
	settingsSubsection(c, pal, i18n.T("搜索索引"),
		i18n.T("大文件夹或压缩包可以只索引文件名：命令栏仍能按标题找到它们，但不会读取正文。"))

	if len(rules.NameOnlyFolders) == 0 {
		ui.Row(c.Key("search-name-only-folders-empty")).Padding(14, 0).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFolder).FontSize(15).TextColor(pal.muted).Shrink(0)
			ui.Text(c, i18n.T("没有仅索引文件名的文件夹")).FontSize(12.5).TextColor(pal.muted).Grow(1)
		})
	} else {
		for i, folder := range rules.NameOnlyFolders {
			index := i
			path := folder
			ui.Row(c.Key("search-name-only-folder-"+strconv.Itoa(index))).Padding(14, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconFolder).FontSize(15).TextColor(pal.muted).Shrink(0)
				ui.Text(c, shortPath(path)).FontSize(12.5).TextColor(pal.text).Grow(1).MinWidth(0).SingleLine().Tooltip(path)
				if settingsBtn(c, pal, "remove-"+strconv.Itoa(index), i18n.T("移除"), sbtnGhost, false).Clicked() {
					next := make([]string, 0, len(rules.NameOnlyFolders)-1)
					next = append(next, rules.NameOnlyFolders[:index]...)
					next = append(next, rules.NameOnlyFolders[index+1:]...)
					rules.NameOnlyFolders = next
					a.saveSearchIndex()
				}
			})
		}
	}
	ui.Row(c.Key("search-name-only-add-folder")).Padding(8, 0, 12, 0).AlignItems(ui.End).Children(func() {
		if settingsBtn(c, pal, "add-folder", i18n.T("添加文件夹…"), sbtnSecondary, false).Clicked() {
			a.chooseSearchNameOnlyFolder()
		}
	})
	settingsDivider(c, pal)

	settingsSubsection(c, pal, i18n.T("仅索引文件名的后缀"),
		i18n.T("输入一个后缀后点击添加；例如 .pdf、.epub、.zip。"))
	if len(rules.NameOnlyExtensions) == 0 {
		ui.Row(c.Key("search-name-only-extensions-empty")).Padding(14, 0).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFileType).FontSize(15).TextColor(pal.muted).Shrink(0)
			ui.Text(c, i18n.T("没有仅索引文件名的后缀")).FontSize(12.5).TextColor(pal.muted).Grow(1)
		})
	} else {
		for i, ext := range rules.NameOnlyExtensions {
			index := i
			value := ext
			ui.Row(c.Key("search-name-only-extension-"+strconv.Itoa(index))).Padding(14, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconFileType).FontSize(15).TextColor(pal.muted).Shrink(0)
				ui.Text(c, value).FontSize(12.5).TextColor(pal.text).Grow(1).MinWidth(0).SingleLine()
				if settingsBtn(c, pal, "remove-ext-"+strconv.Itoa(index), i18n.T("移除"), sbtnGhost, false).Clicked() {
					next := make([]string, 0, len(rules.NameOnlyExtensions)-1)
					next = append(next, rules.NameOnlyExtensions[:index]...)
					next = append(next, rules.NameOnlyExtensions[index+1:]...)
					rules.NameOnlyExtensions = next
					a.saveSearchIndex()
				}
			})
		}
	}
	ui.Row(c.Key("search-name-only-add-extension")).Padding(8, 0, 12, 0).Gap(8).AlignItems(ui.Center).Children(func() {
		inp, menuOpen := a.textInputMenu(c.Key("extension"), &a.searchExtBuf)
		settingsInputStyle(inp, pal).Grow(1).Placeholder(".pdf").Label(i18n.T("后缀，例如 .pdf"))
		add := func() {
			next := prefs.NormalizeNameOnlyExtensions(a.searchExtBuf)
			if len(next) == 0 {
				return
			}
			ext := next[0]
			a.searchExtBuf = ""
			for _, existing := range rules.NameOnlyExtensions {
				if existing == ext {
					return
				}
			}
			rules.NameOnlyExtensions = append(rules.NameOnlyExtensions, ext)
			a.saveSearchIndex()
		}
		if !menuOpen && inp.Submitted() {
			add()
		}
		if settingsBtn(c, pal, "add-extension", i18n.T("添加"), sbtnSecondary, false).Clicked() {
			add()
		}
	})
	settingsCallout(c, pal, "search-index-hint", iconSearch,
		i18n.T("规则改变后索引会在后台重建。仅文件名的文档不会贡献正文命中、双链或标签。"))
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
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     i18n.T("选择仅索引文件名的文件夹"),
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := strings.TrimSpace(paths[0])
		if chosen == "" {
			return
		}
		win.Update(func() {
			if a.prefs == nil {
				return
			}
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
