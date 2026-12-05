package app

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/fuzzy"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// Keyboard shortcuts that can be rebound: every command here has an ID
// prefs.json keys its shortcut by, its default keys, and whether the
// editor takes it. A rebound command answers only to its new key.

type binding struct {
	id, label string
	defaults  []editor.Combo
	// editor commands are the editor's (editor.DefaultBindings).
	editor bool
}

func combo(mods ui.Modifiers, key ui.Key) editor.Combo { return editor.Combo{Mods: mods, Key: key} }

// ctrlCmd is Control+Command on macOS (where Cmd is Super) and Ctrl+Alt
// elsewhere (where Cmd is already Ctrl, so Ctrl|Cmd would collapse to Ctrl).
func ctrlCmd() ui.Modifiers {
	if ui.Cmd == ui.Super {
		return ui.Ctrl | ui.Cmd
	}
	return ui.Ctrl | ui.Alt
}

func zoomInDefaults() []editor.Combo {
	if ui.Cmd == ui.Super {
		return []editor.Combo{combo(ui.Cmd, ui.KeyEqual), combo(ui.Cmd|ui.Shift, ui.KeyEqual)}
	}
	return []editor.Combo{combo(ui.Cmd, ui.KeyEqual)}
}

// bindings are the commands that can be rebound, in the order the
// settings list them.
var bindings = []binding{
	{id: "palette", label: "命令栏", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyK), combo(ui.Cmd, ui.KeyL), combo(ui.Cmd, ui.KeyP)}},
	{id: "close-tab", label: "关闭标签", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyW)}},
	{id: "new-doc", label: "新建文档", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyN)}},
	{id: "new-board", label: "新建白板", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyB)}},
	{id: "new-database", label: "新建数据库", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyG)}},
	{id: "new-folder", label: "新建文件夹", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyN)}},
	{id: "daily", label: "今日笔记", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyT)}},
	{id: "replace-all", label: "在所有文档中查找和替换", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyR)}},
	{id: "sidebar", label: "收起/展开侧边栏", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyBackslash)}},
	{id: "focus", label: "专注模式", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyF)}},
	{id: "settings", label: "设置", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyComma)}},
	{id: "source", label: "富文本 ⇄ Markdown 源码", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyM)}},
	{id: "back", label: "后退", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyBracketLeft)}},
	{id: "forward", label: "前进", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyBracketRight)}},
	{id: "reload", label: "从磁盘重新载入", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyR)}},
	{id: "prev-space", label: "上一个空间", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyLeft)}},
	{id: "next-space", label: "下一个空间", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyRight)}},
	{id: "library", label: "资料库", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyL)}},
	{id: "overview", label: "所有空间", defaults: []editor.Combo{combo(ctrlCmd(), ui.KeyS)}},
	{id: "space-home", label: "空间书桌", defaults: []editor.Combo{combo(ctrlCmd(), ui.KeyH)}},
	{id: "split-add", label: "添加分屏", defaults: []editor.Combo{combo(ui.Ctrl|ui.Shift, ui.KeyEqual)}},
	{id: "split-close", label: "关闭此分屏", defaults: []editor.Combo{combo(ui.Ctrl|ui.Shift, ui.KeyMinus)}},
	{id: "split-next", label: "下一个分屏", defaults: []editor.Combo{combo(ui.Ctrl|ui.Shift, ui.KeyTab)}},
	{id: "save", label: "立即保存", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyS)}},
	{id: "outline", label: "展开/收起目录", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyO)}},
	{id: "mindmap", label: "思维导图", defaults: []editor.Combo{combo(ctrlCmd(), ui.KeyM)}},
	{id: "minimap", label: "文档小地图"},
	{id: "full-width", label: "切换全宽显示", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyP)}},
	{id: "zoom-in", label: "放大页面", defaults: zoomInDefaults()},
	{id: "zoom-out", label: "缩小页面", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyMinus)}},
	{id: "zoom-reset", label: "重置页面缩放", defaults: []editor.Combo{combo(ui.Cmd, ui.Key0)}},
	{id: "bookmark", label: "添加/移除书签", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyD)}},
	{id: "bookmarks", label: "书签列表", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyD)}},
	{id: "prev-bookmark", label: "上一个书签", defaults: []editor.Combo{combo(ctrlCmd(), ui.KeyUp)}},
	{id: "next-bookmark", label: "下一个书签", defaults: []editor.Combo{combo(ctrlCmd(), ui.KeyDown)}},
	{id: "ask", label: "问答", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyJ)}},
	{id: "history", label: "版本历史", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyY)}},
	{id: "export-pdf", label: "导出 PDF", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyE)}},
	{id: "bold", label: "粗体", editor: true},
	{id: "italic", label: "斜体", editor: true},
	{id: "underline", label: "下划线", editor: true},
	{id: "strike", label: "删除线", editor: true},
	{id: "code", label: "行内代码", editor: true},
	{id: "clear-format", label: "清除样式", editor: true},
	{id: "copy-plain", label: "复制为纯文本", editor: true},
	{id: "heading-0", label: "正文", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key0)}, editor: true},
	{id: "heading-1", label: "标题 1", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key1)}, editor: true},
	{id: "heading-2", label: "标题 2", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key2)}, editor: true},
	{id: "heading-3", label: "标题 3", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key3)}, editor: true},
	{id: "heading-4", label: "标题 4", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key4)}, editor: true},
	{id: "heading-5", label: "标题 5", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key5)}, editor: true},
	{id: "heading-6", label: "标题 6", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key6)}, editor: true},
	{id: "find", label: "查找", editor: true},
	{id: "replace", label: "查找和替换", editor: true},
	{id: "newline", label: "在下方新建段落", editor: true},
}

func init() {
	defaults := editor.DefaultBindings()
	for i, b := range bindings {
		if b.editor {
			if c, ok := defaults[b.id]; ok {
				bindings[i].defaults = []editor.Combo{c}
			}
		}
	}
}

// fixedShortcuts are the keys that cannot be rebound, for the settings'
// list; AGENTS.md keeps them in its table too.
var fixedShortcuts = []struct{ keys, label string }{
	{"⌃1…⌃9 / ⌘1…⌘9", "切换到第 N 个空间"},
	{"⌃⇧1…⌃⇧4", "切换到第 N 个分屏"},
	{"⌘Z / ⇧⌘Z", "撤销 / 重做"},
	{"⌘ 点击", "打开链接、[[双链]] 或 #标签"},
	{"[[", "链接到其他文档"},
	{"Esc / ⇧↑ / ⇧↓", "选择内容块（选中后 ⇧⌘↑ / ⇧⌘↓ 一起移动）"},
}

// unbound is how prefs.json writes a command with no key.
const unbound = "none"

func bindingOf(id string) (binding, bool) {
	for _, b := range bindings {
		if b.id == id {
			return b, true
		}
	}
	return binding{}, false
}

// combos are the keys of the command with the ID: its own when rebound,
// else its defaults.
func (a *App) combos(id string) []editor.Combo {
	if a.prefs != nil {
		if s, ok := a.prefs.Keys[id]; ok {
			if c, ok := editor.ParseCombo(s); ok {
				return []editor.Combo{c}
			}
			return nil // unbound
		}
	}
	b, _ := bindingOf(id)
	return b.defaults
}

// pressed reports whether a key of the command with the ID was pressed.
func (a *App) pressed(c *ui.Context, id string) bool {
	for _, k := range a.combos(id) {
		if c.Shortcut(k.Mods, k.Key) {
			return true
		}
	}
	return false
}

// keyLabel shows the keys of the command with the ID, "" when it has none.
func (a *App) keyLabel(id string) string {
	var parts []string
	for _, k := range a.combos(id) {
		parts = append(parts, k.Label())
	}
	return strings.Join(parts, " / ")
}

// withKey is a tooltip with the command's key after it.
func (a *App) withKey(tip, id string) string {
	if k := a.keyLabel(id); k != "" {
		return tip + " (" + strings.Split(k, " / ")[0] + ")"
	}
	return tip
}

// menuKey gives a menu item the command's first key.
func (a *App) menuKey(item *ui.MenuItem, id string) *ui.MenuItem {
	if ks := a.combos(id); len(ks) > 0 {
		item.Shortcut(ks[0].Mods, ks[0].Key)
	}
	return item
}

func (a *App) ensureKeyCache() {
	n := 0
	if a.prefs != nil {
		n = len(a.prefs.Keys)
	}
	if a.keysCacheValid && a.keysCachePrefs == a.prefs && a.keysCacheGen == a.keyGen && a.keysCacheLen == n {
		return
	}
	var eb map[string]editor.Combo
	if a.prefs != nil && len(a.prefs.Keys) > 0 {
		eb = map[string]editor.Combo{}
		for _, b := range bindings {
			if !b.editor {
				continue
			}
			if _, ok := a.prefs.Keys[b.id]; ok {
				ks := a.combos(b.id)
				if len(ks) == 0 {
					eb[b.id] = editor.Combo{} // matches no key
					continue
				}
				eb[b.id] = ks[0]
			}
		}
	}
	var res []editor.Combo
	for _, id := range bookmarkKeys {
		res = append(res, a.combos(id)...)
	}
	res = append(res, a.combos("ask")...)
	res = append(res, a.combos("mindmap")...)
	if a.prefs != nil {
		for _, b := range bindings {
			if b.editor {
				continue
			}
			if _, ok := a.prefs.Keys[b.id]; ok {
				res = append(res, a.combos(b.id)...)
			}
		}
	}
	a.cachedEditorBindings = eb
	a.cachedReserved = res
	a.cachedBookmarkKey = a.shortKey("bookmark")
	a.keysCachePrefs = a.prefs
	a.keysCacheGen = a.keyGen
	a.keysCacheLen = n
	a.keysCacheValid = true
}

// editorBindings are the editor's commands rebound by the user.
func (a *App) editorBindings() map[string]editor.Combo {
	a.ensureKeyCache()
	return a.cachedEditorBindings
}

func (a *App) cachedBookmarkShortKey() string {
	a.ensureKeyCache()
	return a.cachedBookmarkKey
}

// rebind gives the command with the ID the key, or none, after checking no
// other command has it; it reports whether it did.
func (a *App) rebind(id string, k *editor.Combo) bool {
	if a.prefs == nil {
		return false
	}
	if k != nil {
		if !k.Valid() {
			a.notify("快捷键需要包含 ⌘、⌃ 或 ⌥（功能键除外）。")
			return false
		}
		for _, b := range bindings {
			if b.id == id {
				continue
			}
			for _, other := range a.combos(b.id) {
				if other == *k {
					a.notify("%s 已被「%s」使用。", k.Label(), i18n.T(b.label))
					return false
				}
			}
		}
		for _, f := range reservedCombos() {
			if f == *k {
				a.notify("%s 是固定的快捷键，不能使用。", k.Label())
				return false
			}
		}
	}
	if a.prefs.Keys == nil {
		a.prefs.Keys = map[string]string{}
	}
	switch b, _ := bindingOf(id); {
	case k == nil:
		a.prefs.Keys[id] = unbound
	case len(b.defaults) == 1 && b.defaults[0] == *k:
		delete(a.prefs.Keys, id)
	default:
		a.prefs.Keys[id] = k.String()
	}
	a.keyGen++
	a.savePrefs()
	return true
}

// resetKeys gives every command, or the one with the ID, its default keys.
func (a *App) resetKeys(id string) {
	if a.prefs == nil {
		return
	}
	if id == "" {
		a.prefs.Keys = nil
	} else {
		delete(a.prefs.Keys, id)
	}
	a.keyGen++
	a.savePrefs()
}

// isComboBound reports whether any rebindable command currently uses target.
func (a *App) isComboBound(target editor.Combo) bool {
	for _, b := range bindings {
		if a != nil && a.prefs != nil {
			if s, ok := a.prefs.Keys[b.id]; ok {
				if c, ok := editor.ParseCombo(s); ok && c == target {
					return true
				}
				continue
			}
		}
		for _, d := range b.defaults {
			if d == target {
				return true
			}
		}
	}
	return false
}

func (a *App) anyCmdDigitBound() bool {
	for _, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		if a.isComboBound(combo(ui.Cmd, k)) {
			return true
		}
	}
	return false
}

func (a *App) spaceSwitchShortcutKeys() string {
	if ui.Cmd != ui.Ctrl && a.anyCmdDigitBound() {
		return "⌃1…⌃9"
	}
	return "⌃1…⌃9 / ⌘1…⌘9"
}

// applyTyporaHeadings binds headings 1–6 to Cmd+1–Cmd+6, and binds正文 to Cmd+0
// when Cmd+0 is not currently bound (leaving ⌘0 on zoom-reset by default).
func (a *App) applyTyporaHeadings() {
	if a.prefs == nil {
		return
	}
	a.recording = ""
	if a.prefs.Keys == nil {
		a.prefs.Keys = map[string]string{}
	}
	targets := []struct {
		id  string
		key ui.Key
	}{
		{"heading-1", ui.Key1},
		{"heading-2", ui.Key2},
		{"heading-3", ui.Key3},
		{"heading-4", ui.Key4},
		{"heading-5", ui.Key5},
		{"heading-6", ui.Key6},
	}
	isTargetHeading := func(id string) bool {
		for _, t := range targets {
			if t.id == id {
				return true
			}
		}
		return false
	}
	var cleared []string
	seenCleared := map[string]bool{}
	for _, t := range targets {
		want := combo(ui.Cmd, t.key)
		for _, b := range bindings {
			if isTargetHeading(b.id) {
				continue
			}
			for _, other := range a.combos(b.id) {
				if other == want {
					a.prefs.Keys[b.id] = unbound
					if !seenCleared[b.id] {
						seenCleared[b.id] = true
						cleared = append(cleared, i18n.T(b.label))
					}
					break
				}
			}
		}
		a.prefs.Keys[t.id] = want.String()
	}
	cmd0 := combo(ui.Cmd, ui.Key0)
	if !a.isComboBound(cmd0) {
		a.prefs.Keys["heading-0"] = cmd0.String()
	}
	a.keyGen++
	a.savePrefs()
	if len(cleared) > 0 {
		a.notify("已清除冲突快捷键：%s。", strings.Join(cleared, "、"))
	}
}

// reservedCombos are the fixed keys a command cannot take.
func reservedCombos() []editor.Combo {
	out := []editor.Combo{combo(ui.Cmd, ui.KeyZ), combo(ui.Cmd|ui.Shift, ui.KeyZ), combo(ui.Cmd, ui.KeyC),
		combo(ui.Cmd, ui.KeyV), combo(ui.Cmd, ui.KeyX), combo(ui.Cmd, ui.KeyA), combo(ui.Cmd, ui.KeyQ)}
	if ui.Cmd != ui.Ctrl {
		for _, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
			out = append(out, combo(ui.Ctrl, k))
		}
	}
	for _, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		out = append(out, combo(ui.Ctrl|ui.Shift, k))
	}
	if ui.Cmd == ui.Super {
		out = append(out, combo(ui.Cmd, ui.KeyM), combo(ui.Cmd|ui.Alt, ui.KeyM))
	}
	return out
}

func shortcutGroupOf(b binding) string {
	if b.editor {
		return "writing"
	}
	switch b.id {
	case "sidebar", "focus", "source", "outline", "mindmap", "minimap", "full-width",
		"zoom-in", "zoom-out", "zoom-reset",
		"split-add", "split-close", "split-next",
		"bookmark", "bookmarks", "prev-bookmark", "next-bookmark":
		return "view"
	default:
		return "general"
	}
}

func matchShortcut(query, label, rawLabel, keys string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return true
	}
	if _, ok := fuzzy.Score(q, label+" "+rawLabel+" "+keys); ok {
		return true
	}
	ql := strings.ToLower(q)
	return strings.Contains(strings.ToLower(label), ql) ||
		strings.Contains(strings.ToLower(rawLabel), ql) ||
		strings.Contains(strings.ToLower(keys), ql)
}

// settingsShortcuts lists the shortcuts with live search and open hairline
// sections directly on the clean settings sheet.
func (a *App) settingsShortcuts(c *ui.Context, pal settingsLook) {
	settingsLead(c, pal, i18n.T("点击快捷键后按下新的组合键；Esc 取消，⌫ 清除。所有功能也都能从命令栏找到。"))

	// Crisp framed search bar matching the Settings input language.
	ui.Box(c.Key("shortcut-search-wrap")).Padding(12, 0, 4, 0).Children(func() {
		searchBox := ui.Row(c.Key("shortcut-search-box")).Height(34).
			Padding(0, 8, 0, 11).Gap(8).Radius(9).AlignItems(ui.Center).
			Background(pal.inputBg).Border(1, pal.inputBorder).
			Shadow(0, 1, 2, 0, pal.inputShadow)
		searchBox.Children(func() {
			ui.Icon(c, iconSearch).FontSize(14).TextColor(pal.muted).Shrink(0)
			inp := a.textInput(c.Key("shortcut-search"), &a.shortcutQuery).
				Placeholder(i18n.T("搜索快捷键或命令…")).Label(i18n.T("搜索快捷键")).
				FontSize(13).Background(ui.Transparent).BorderWidth(0).
				Padding(4, 0).Grow(1).MinWidth(0)
			if inp.Focused() {
				searchBox.Border(1.5, pal.searchFocusRim)
			}
			if a.shortcutQuery != "" {
				clr := ui.ButtonBase(c.Key("shortcut-search-clear")).Size(20, 20).Radius(5).Center().
					Cursor(ui.CursorPointer).Label(i18n.T("清除搜索"))
				if clr.Hovered() {
					clr.Background(pal.segHoverBg)
				}
				clr.Children(func() {
					ui.Icon(c, iconX).FontSize(12).TextColor(pal.muted)
				})
				if clr.Clicked() {
					a.shortcutQuery = ""
				}
			}
		})
	})

	renderBindingRow := func(b binding) {
		id := b.id
		row := ui.Row(c.Key("key-row:" + id)).Height(42).Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			ui.Text(c, i18n.T(b.label)).FontSize(13.5).TextColor(pal.text).Grow(1).MinWidth(0).SingleLine()
			_, custom := a.prefs.Keys[id]
			if custom && a.recording != id {
				reset := ui.ButtonBase(c.Key("key-reset:" + id)).Height(24).PaddingX(8).Radius(6).
					Label(i18n.T("恢复默认：") + i18n.T(b.label)).Cursor(ui.CursorPointer)
				if reset.Hovered() {
					reset.Background(pal.segHoverBg)
				}
				reset.Children(func() { ui.Text(c, i18n.T("恢复默认")).FontSize(11.5).TextColor(pal.muted).NoWrap() })
				if reset.Clicked() {
					a.resetKeys(id)
				}
			}
			a.keyField(c, pal, b)
		})
	}

	q := strings.TrimSpace(a.shortcutQuery)
	totalMatched := 0

	if q == "" {
		groups := []struct {
			id    string
			title string
		}{
			{"general", i18n.T("文档与导航")},
			{"view", i18n.T("视图与分屏")},
			{"writing", i18n.T("写作与格式")},
		}
		for _, g := range groups {
			var items []binding
			for _, b := range bindings {
				if shortcutGroupOf(b) == g.id {
					items = append(items, b)
				}
			}
			if len(items) == 0 {
				continue
			}
			totalMatched += len(items)
			settingsSection(c, pal, g.title, "")
			for i, b := range items {
				if i > 0 {
					settingsDivider(c, pal)
				}
				renderBindingRow(b)
			}
		}
	} else {
		var matched []binding
		for _, b := range bindings {
			if matchShortcut(q, i18n.T(b.label), b.label, a.keyLabel(b.id)) {
				matched = append(matched, b)
			}
		}
		if len(matched) > 0 {
			totalMatched += len(matched)
			ui.Box(c).Height(6)
			for i, b := range matched {
				if i > 0 {
					settingsDivider(c, pal)
				}
				renderBindingRow(b)
			}
		}
	}

	var matchedFixed []struct{ keys, label string }
	for _, s := range fixedShortcuts {
		keys := s.keys
		if s.label == "切换到第 N 个空间" {
			keys = a.spaceSwitchShortcutKeys()
		}
		if matchShortcut(q, i18n.T(s.label), s.label, i18n.T(keys)) {
			matchedFixed = append(matchedFixed, struct{ keys, label string }{keys: keys, label: s.label})
		}
	}
	if len(matchedFixed) > 0 {
		totalMatched += len(matchedFixed)
		settingsSection(c, pal, i18n.T("固定快捷键"), "")
		for i, s := range matchedFixed {
			if i > 0 {
				settingsDivider(c, pal)
			}
			ui.Row(c.Key(s.label)).Height(42).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T(s.label)).FontSize(13.5).TextColor(pal.text).Grow(1).MinWidth(0).SingleLine()
				settingsKbd(c, pal, i18n.T(s.keys))
			})
		}
	}

	if totalMatched == 0 {
		ui.Row(c.Key("shortcut-empty")).Padding(32, 0).Center().Children(func() {
			ui.Text(c, i18n.T("没有匹配的快捷键")).FontSize(13).TextColor(pal.muted)
		})
	}
}

// keyField shows a command's keys as a compact sculptural keycap; clicked, it records the next key pressed.
func (a *App) keyField(c *ui.Context, pal settingsLook, b binding) {
	const r float32 = 7
	recording := a.recording == b.id
	f := ui.Box(c.Key("key-field:"+b.id)).Height(26).MinWidth(40).Padding(0, 9.5).Radius(r).Center().Focusable().
		Role(ui.RoleButton).Label(i18n.T("更改快捷键：") + i18n.T(b.label)).Cursor(ui.CursorPointer).Shrink(0)
	switch {
	case recording:
		f.Background(pal.accentSoftBg).Border(1.5, pal.accent)
		if a.recordFocus {
			f.Focus()
			a.recordFocus = !f.Focused()
		}
		f.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputKeyDown {
				return false
			}
			switch {
			case ev.Key == ui.KeyEscape && ev.Mods == 0:
				a.recording = ""
			case (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0:
				if a.rebind(b.id, nil) {
					a.recording = ""
				}
			default:
				k := editor.Combo{Mods: ev.Mods, Key: ev.Key}
				if k.Valid() || ev.Mods != 0 {
					if a.rebind(b.id, &k) {
						a.recording = ""
					}
				}
			}
			return true
		})
		if !f.Focused() && !a.recordFocus {
			// Focus went elsewhere: stop recording.
			a.recording = ""
		}
	case f.Hovered():
		f.Background(pal.btnHover).Border(1, pal.accent.Alpha(0.60)).Shadow(0, 1.5, 0, 0, pal.kbdShadow)
	default:
		f.Shadow(0, 1.5, 0, 0, pal.kbdShadow).
			Draw(func(pt *ui.Painter, rect ui.Rect) {
				pt.FillGradient(rect, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: pal.kbdTop, At: 0},
						{Color: pal.kbdBot, At: 1},
					},
				}, r)
				pt.Stroke(rect, pal.kbdBorder, r, 1)
			})
	}
	f.Children(func() {
		switch label := a.keyLabel(b.id); {
		case recording:
			ui.Text(c, i18n.T("按下快捷键…")).FontSize(11.5).FontWeight(600).TextColor(pal.accent).NoWrap()
		case label == "":
			ui.Text(c, i18n.T("未设置")).FontSize(11.5).TextColor(pal.muted).NoWrap()
		default:
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(pal.kbdInk).NoWrap()
		}
	})
	if f.Clicked() && !recording {
		a.recording, a.recordFocus = b.id, true
	}
}
