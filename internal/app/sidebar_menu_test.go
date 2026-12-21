package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/egoist/mygo/ui"
)

// These cases lock the sidebar's menu behavior: a menu stays open while the
// pointer runs into a nested submenu, and the sort it picks lands on the
// space.

func TestSidebarSortSubmenu(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	if err := tt.RightClick("Journal"); err != nil {
		t.Fatal(err)
	}
	chooseNameSort(t, a, tt, "Journal")
}

func TestSidebarMenuDismissal(t *testing.T) {
	for _, how := range []string{"escape", "outside-click"} {
		t.Run(how, func(t *testing.T) {
			_, tt := newTestApp(t)
			settle(tt)
			if err := tt.RightClick("Journal"); err != nil {
				t.Fatal(err)
			}
			tt.MoveTo(ui.Point{X: 900, Y: 400})
			settle(tt)
			if !tt.HasText("排序方式") {
				t.Fatal("the sidebar menu closed when the pointer left it", uitest.Menu(tt))
			}
			if how == "outside-click" {
				tt.ClickAt(ui.Point{X: 900, Y: 400})
			} else {
				tt.Key(0, ui.KeyEscape)
			}
			settle(tt)
			if tt.HasText("排序方式") {
				t.Fatal("dismissing the menu left it open", how)
			}
		})
	}
}

func TestSidebarSpaceMenuButton(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	if err := tt.Hover("Personal"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("空间菜单"); err != nil {
		t.Fatal(err)
	}
	chooseNameSort(t, a, tt, "")
}

func TestSidebarKeyboardContextMenu(t *testing.T) {
	_, tt := newTestApp(t)
	settle(tt)
	if err := tt.Focus("Journal"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Shift, ui.KeyF10)
	settle(tt)
	if err := tt.Focus("排序方式"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	if !tt.HasText("按名称") {
		t.Fatal("the sort submenu did not open from the keyboard")
	}
	tt.Key(0, ui.KeyLeft)
	settle(tt)
	if !tt.HasText("排序方式") || tt.HasText("按名称") {
		t.Fatal("closing just the submenu did not retain the parent menu")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("排序方式") {
		t.Fatal("Escape did not close the keyboard-opened context menu")
	}
}

func chooseNameSort(t *testing.T, a *App, tt *ui.Tester, dir string) {
	t.Helper()
	sort, ok := tt.Find("排序方式")
	if !ok {
		t.Fatal("missing sort submenu", uitest.Menu(tt))
	}
	tt.MoveTo(sort.Center())
	settle(tt)
	choice, ok := tt.Find("按名称")
	if !ok {
		t.Fatal("missing name sort choice", uitest.Menu(tt))
	}
	p := choice.Center()
	tt.MoveTo(p)
	settle(tt)
	if !tt.HasText("按名称") {
		t.Fatal("moving into the sort submenu closed it")
	}
	tt.ClickAt(p)
	settle(tt)
	if got := a.state.ActiveSpace().SortOf(dir); got != "name" {
		t.Fatalf("sort choice was not applied: %q", got)
	}
	if tt.HasText("排序方式") {
		t.Fatal("choosing a sort did not close the menu")
	}
}

func TestSidebarSplitAndDatabaseMenus(t *testing.T) {
	for _, tc := range []struct {
		trigger, item string
		role          ui.AccessRole
		contextMenu   bool
		setup         func(*App)
	}{
		{"打开分屏 1：Welcome", "均分所有分屏", ui.RoleButton, true, func(a *App) {
			a.openSplit(a.state.ActiveSpace(), "Journal/Ideas.md", false, false)
		}},
		{"表格视图", "重命名视图…", ui.RoleTreeItem, true, func(a *App) { a.newDatabase("") }},
		{"新建视图", "甘特视图", ui.RoleMenuButton, false, func(a *App) { a.newDatabase("") }},
	} {
		t.Run(tc.trigger, func(t *testing.T) {
			a, tt := newTestApp(t)
			tc.setup(a)
			settle(tt)
			trigger, ok := tt.AccessByRole(tc.role, tc.trigger)
			if !ok {
				t.Fatalf("missing sidebar control %q", tc.trigger)
			}
			if tc.contextMenu {
				tt.RightClickAt(trigger.Bounds.Center())
			} else {
				tt.ClickAt(trigger.Bounds.Center())
			}
			tt.MoveTo(ui.Point{X: 900, Y: 400})
			settle(tt)
			if !tt.HasText(tc.item) {
				t.Fatalf("moving the pointer out of the sidebar closed %q", tc.item)
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
		})
	}
}
