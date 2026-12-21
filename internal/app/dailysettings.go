package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/templates"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsDaily sets where a daily note lives, how it is named and titled,
// and the file it starts from.
func (a *App) settingsDaily(pal settingsLook) {
	now := today()
	settingsLead(pal, i18n.T("今日笔记放在当前空间的指定目录；已经存在的日记会直接打开，不会被覆盖。"))
	settingsSection(pal, i18n.T("命名与标题"), "")
	a.dailyDateRow(pal, now)
	settingsDivider(pal)
	a.dailyCustomFormatRow(pal, now)
	settingsDivider(pal)
	a.dailyTitleRow(pal, now)
	settingsSection(pal, i18n.T("位置与模板"), "")
	a.dailyDirRow(pal, now)
	settingsDivider(pal)
	a.dailyTemplateRow(pal)
	a.settingsDailyAutomation(pal)
	settingsCallout(pal, "daily-existing", iconCalendar,
		i18n.T("日记只会新建一次；之后再次打开只读取原文件。"))
}

// dailyDateRow chooses one of the date patterns; the menu shows each
// pattern's sample for today.
func (a *App) dailyDateRow(pal settingsLook, now time.Time) {
	current := strings.TrimSpace(a.dailyFormat())
	custom := !slices.Contains(templates.DatePatterns, current)
	label := templates.FormatDate(current, now)
	if label == "" || custom {
		label = i18n.T("自定义")
	}
	ui.Row().Key("daily-date").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("日期格式")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("选择日记的命名方式。")).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		btn := a.settingsMenuBtn(pal, "daily-date-menu", label, func(m *editor.PopupMenu) {
			for _, pattern := range templates.DatePatterns {
				pattern := pattern
				menuChoiceItem(m, templates.FormatDate(pattern, now), a.dailyFormat() == pattern).OnClick(func() {
					a.prefs.DailyFormat = pattern
					a.savePrefs()
				})
			}
			m.Separator()
			menuChoiceItem(m, i18n.T("自定义"), custom).OnClick(func() { a.dailyFormatFocus = true })
		})
		btn.Label(i18n.T("日期格式"))
	})
}

// dailyCustomFormatRow edits any pattern; the note previews the date and
// lists the tokens.
func (a *App) dailyCustomFormatRow(pal settingsLook, now time.Time) {
	pattern := a.dailyFormat()
	sample := templates.FormatDate(pattern, now)
	ui.Row().Key("daily-format-custom").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("自定义格式")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("样例：")+sample).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted)).
				Tooltip(i18n.T("可用 YYYY、YY、MMMM、MMM、MM、M、DD、D、dddd、ddd、HH、H、mm、ss；/ 会建立子文件夹。"))
		})
		input := settingsInputStyle(a.textInput(&a.prefs.DailyFormat), pal).
			Style(style.Width(176)).Placeholder(templates.DefaultDatePattern).Label(i18n.T("自定义日期格式"))
		if a.dailyFormatFocus {
			input = input.AutoFocus()
			a.dailyFormatFocus = false
		}
		input.OnChange(a.savePrefs)
	})
}

// dailyTitleRow edits the heading a new daily note gets; the note previews
// today's title.
func (a *App) dailyTitleRow(pal settingsLook, now time.Time) {
	format := a.dailyTitleFormat()
	sample := templates.FormatDate(format, now)
	ui.Row().Key("daily-title-format").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("标题格式")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("标题预览：")+sample).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		settingsInputStyle(a.textInput(&a.prefs.DailyTitleFormat), pal).
			Style(style.Width(198)).Placeholder(templates.DefaultTitlePattern()).Label(i18n.T("日记标题格式")).
			OnChange(a.savePrefs)
	})
}

// dailyDirRow sets the folder daily notes go in, relative to the current
// space, and previews today's path.
func (a *App) dailyDirRow(pal settingsLook, now time.Time) {
	dir := a.prefs.DailyDir
	preview := a.dailyNoteRel(now)
	ui.Row().Key("daily-dir").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("新笔记的存放位置")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("相对于当前空间的根目录；留空使用「日记」，输入 / 表示根目录。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
			ui.Text(i18n.T("今天：")+preview).Style(style.FontSize(12), style.TextColor(pal.muted), style.SingleLine(true)).Tooltip(preview)
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			settingsInputStyle(a.textInput(&a.prefs.DailyDir), pal).
				Style(style.Width(154)).Placeholder(templates.Folder()).Label(i18n.T("日记目录")).
				OnChange(a.savePrefs)
			settingsBtn(pal, "daily-dir-choose", i18n.T("选择…"), sbtnSecondary, false).OnClick(a.chooseDailyDir)
			if dir != "" {
				settingsBtn(pal, "daily-dir-reset", i18n.T("默认"), sbtnGhost, false).OnClick(func() {
					a.prefs.DailyDir = ""
					a.savePrefs()
				})
			}
		})
	})
}

// dailyTemplateRow chooses the file a new daily note starts from.
func (a *App) dailyTemplateRow(pal settingsLook) {
	name := ""
	if a.prefs != nil {
		name = strings.TrimSpace(a.prefs.DailyTemplatePath)
	}
	label := i18n.T("未选择文件")
	if name != "" {
		label = shortPath(name)
	}
	ui.Row().Key("daily-template").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("日记模板位置")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("未选择时使用空间模板中名为「日记」的文件；模板中的 {{title}} 会换成上面的标题。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
			ui.Text(label).Style(style.FontSize(12), style.TextColor(pal.muted), style.SingleLine(true)).Tooltip(name)
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			settingsBtn(pal, "daily-template-choose", i18n.T("选择文件…"), sbtnSecondary, false).OnClick(a.chooseDailyTemplate)
			if name != "" {
				settingsBtn(pal, "daily-template-clear", i18n.T("清除"), sbtnGhost, false).OnClick(func() {
					a.prefs.DailyTemplatePath = ""
					a.savePrefs()
				})
			}
		})
	})
}

func (a *App) chooseDailyDir() {
	if a.win == nil || a.prefs == nil {
		return
	}
	sp := a.state.ActiveSpace()
	if sp == nil || sp.IsExternal() {
		a.notify("请先打开一个可以写入的空间。")
		return
	}
	start := sp.Root
	if dir := templates.CleanDailyDir(a.prefs.DailyDir); dir != "" {
		start = filepath.Join(sp.Root, filepath.FromSlash(dir))
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             i18n.T("选择日记目录"),
			DefaultPath:       start,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		win.Update(func() {
			if a.prefs == nil {
				return
			}
			cur := a.state.ActiveSpace()
			if cur == nil || cur.ID != sp.ID {
				return
			}
			rel, ok := relativeInside(cur.Root, paths[0])
			if !ok {
				a.notify("日记目录需要在当前空间文件夹内。")
				return
			}
			if rel == "" {
				rel = "/"
			}
			a.prefs.DailyDir = rel
			a.savePrefs()
		})
	}()
}

func (a *App) chooseDailyTemplate() {
	if a.win == nil || a.prefs == nil {
		return
	}
	sp := a.state.ActiveSpace()
	start := ""
	if sp != nil && !sp.IsExternal() {
		start = sp.Root
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       i18n.T("选择日记模板"),
			DefaultPath: start,
			Filters: []mygo.FileFilter{{
				Name:       i18n.T("Markdown 模板"),
				Extensions: []string{"md", "arcmd"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		win.Update(func() {
			if a.prefs == nil {
				return
			}
			chosen := strings.TrimSpace(paths[0])
			if chosen == "" {
				return
			}
			if cur := a.state.ActiveSpace(); cur != nil && !cur.IsExternal() {
				if rel, ok := relativeInside(cur.Root, chosen); ok && rel != "" {
					chosen = rel
				}
			}
			a.prefs.DailyTemplatePath = chosen
			a.savePrefs()
		})
	}()
}

// relativeInside returns path relative to root when it is a descendant,
// "" for the root itself.
func relativeInside(root, name string) (string, bool) {
	rel, err := filepath.Rel(root, name)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return "", true
	}
	if rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}
