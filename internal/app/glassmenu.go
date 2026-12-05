package app

import (
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

func (a *App) glassMenuOpts(c *ui.Context) ui.PopoverMenuOptions {
	t := c.Theme()
	return editor.GlassPopoverMenuOptions(t, a.pageStyle(t.Dark))
}

func (a *App) glassMenuBtnOpts(c *ui.Context, base ...ui.PopoverMenuButtonOptions) ui.PopoverMenuButtonOptions {
	t := c.Theme()
	return editor.GlassPopoverMenuButtonOptions(t, a.pageStyle(t.Dark), base...)
}

func (a *App) contextMenu(c *ui.Context, el ui.Element, build func(*ui.Menu)) ui.Element {
	return el.PopoverMenu(build, a.glassMenuOpts(c))
}

func (a *App) menuButton(c *ui.Context, el ui.Element, build func(*ui.Menu), base ...ui.PopoverMenuButtonOptions) ui.Element {
	return el.PopoverMenuButton(build, a.glassMenuBtnOpts(c, base...))
}

func menuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return editor.GlassMenuItem(m, icon, label)
}

func menuCheckItem(m *ui.Menu, icon *ui.SVG, label string, checked bool) *ui.MenuItem {
	return editor.GlassCheckMenuItem(m, icon, label, checked)
}

// menuChoiceItem is a text-only item with a trailing check while checked,
// for menus whose items have no icons.
func menuChoiceItem(m *ui.Menu, label string, checked bool) *ui.MenuItem {
	return editor.GlassChoiceItem(m, label, checked)
}

func menuDangerItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return editor.GlassDangerMenuItem(m, icon, label)
}

func submenuItem(m *ui.Menu, icon *ui.SVG, label string, build func(*ui.Menu)) *ui.MenuItem {
	return editor.GlassSubmenuItem(m, icon, label, build)
}

func (a *App) glassInput(c *ui.Context, el ui.Element) ui.Element {
	t := c.Theme()
	return editor.GlassTextInput(el, t, a.pageStyle(t.Dark))
}

func (a *App) glassInputMenu(c *ui.Context, el ui.Element) (ui.Element, bool) {
	t := c.Theme()
	return editor.GlassTextInputWithMenu(el, t, a.pageStyle(t.Dark))
}

func (a *App) textInput(c *ui.Context, value *string) ui.Element {
	return a.glassInput(c, ui.TextInput(c, value))
}

func (a *App) textInputMenu(c *ui.Context, value *string) (ui.Element, bool) {
	return a.glassInputMenu(c, ui.TextInput(c, value))
}

func (a *App) textArea(c *ui.Context, value *string) ui.Element {
	return a.glassInput(c, ui.TextArea(c, value))
}

func glassTextInput(c *ui.Context, value *string) ui.Element {
	return editor.GlassTextInput(ui.TextInput(c, value), c.Theme(), editor.Page{})
}
