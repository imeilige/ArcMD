package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/templates"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func setToday(t *testing.T, at time.Time) {
	old := today
	today = func() time.Time { return at }
	t.Cleanup(func() { today = old })
}

func TestDailyNoteOpensOrMakesToday(t *testing.T) {
	setToday(t, time.Date(2026, 11, 12, 8, 0, 0, 0, time.Local))
	a, tt := newTestApp(t)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt, ui.KeyT)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "日记/2026-11-12.md" {
		t.Fatal("daily note not open", a.doc.rel)
	}
	if got := docTitle(a.doc.ed.Doc); got != "2026年11月12日 星期四" {
		t.Fatal("title", got)
	}
	if !tt.HasText("日记") {
		t.Fatal("the daily folder shows in the list")
	}
	// Written today, opened again: the same note, not a second one.
	a.doc.ed.ReplaceText(nil, "今天")
	if !a.flush() {
		t.Fatal("save")
	}
	a.open("Welcome.md")
	a.openDaily()
	tt.Frame()
	entries, _ := os.ReadDir(filepath.Join(root(a), "日记"))
	if a.doc.rel != "日记/2026-11-12.md" || len(entries) != 1 || !strings.Contains(a.doc.ed.Text(), "今天") {
		t.Fatal("opening again opens the same note", len(entries))
	}
}

func TestDailyNoteFromTemplateAndNewFromTemplate(t *testing.T) {
	setToday(t, time.Date(2026, 11, 13, 8, 0, 0, 0, time.Local))
	a, tt := newTestApp(t)
	tt.Frame()
	// The welcome page kept as a template, renamed to the daily one.
	a.saveAsTemplate()
	list := a.spaceTemplates(a.state.ActiveSpace())
	if len(list) != 1 {
		t.Fatal("saved template", list)
	}
	text, _ := vault.Read(root(a), list[0].Path)
	if err := vault.Write(root(a), templates.Dir+"/日记.md", strings.Replace(text, "Welcome to ArcMD", "{{date}} 的记录", 1)); err != nil {
		t.Fatal(err)
	}
	a.openDaily()
	tt.Frame()
	if !strings.Contains(a.doc.ed.Text(), "2026-11-13 的记录") {
		t.Fatal("daily note from the template", a.doc.ed.Text()[:40])
	}
	// From the palette, a template makes a new document in the folder,
	// named for its title once it is open.
	a.openPalette()
	a.palette.query = "从模板新建：日记"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "日记/2026-11-13 的记录.md" || !strings.Contains(a.doc.ed.Text(), "2026-11-13 的记录") {
		t.Fatal("new from template", a.doc.rel)
	}
	if tt.HasText("templates") {
		t.Fatal("the templates folder stays out of the list")
	}
}

func TestDailyNoteUsesConfiguredLocationNameTitleAndTemplate(t *testing.T) {
	setToday(t, time.Date(2026, 11, 12, 8, 0, 0, 0, time.Local))
	a, tt := newTestApp(t)
	a.prefs.DailyDir = "C 日记📝/2026"
	a.prefs.DailyFormat = "YYYYMMDD"
	a.prefs.DailyTitleFormat = "YYYY年MM月DD日"
	if err := os.MkdirAll(filepath.Join(root(a), "模板"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root(a), "模板", "每日.md"), []byte("# \n\n模板 {{date}} / {{title}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.prefs.DailyTemplatePath = "模板/每日.md"
	tt.Frame()
	a.openDaily()
	tt.Frame()
	if a.doc == nil || a.doc.rel != "C 日记📝/2026/20261112.md" {
		t.Fatalf("daily note path = %q", a.doc.rel)
	}
	if got := docTitle(a.doc.ed.Doc); got != "2026年11月12日" {
		t.Fatalf("daily note title = %q", got)
	}
	if text := a.doc.ed.Text(); !strings.Contains(text, "模板 2026-11-12 / 2026年11月12日") {
		t.Fatalf("daily note template not used: %q", text)
	}
	if _, err := os.Stat(filepath.Join(root(a), "C 日记📝", "2026", "20261112.md")); err != nil {
		t.Fatalf("daily note file missing: %v", err)
	}
}

func TestDailyNoteConfiguredExistingFileOpensUnchanged(t *testing.T) {
	setToday(t, time.Date(2026, 11, 12, 8, 0, 0, 0, time.Local))
	a, tt := newTestApp(t)
	a.prefs.DailyDir = "Daily"
	a.prefs.DailyFormat = "YYYY.MM.DD"
	a.prefs.DailyTitleFormat = "YYYYMMDD"
	if err := os.MkdirAll(filepath.Join(root(a), "Daily"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := "# 原有标题\n\n原有内容\n"
	if err := os.WriteFile(filepath.Join(root(a), "Daily", "2026.11.12.md"), []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.openDaily()
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Daily/2026.11.12.md" {
		t.Fatalf("existing daily note not opened: %+v", a.doc)
	}
	if got := docTitle(a.doc.ed.Doc); got != "原有标题" || !strings.Contains(a.doc.ed.Text(), "原有内容") {
		t.Fatalf("existing daily note changed: %q / %q", got, a.doc.ed.Text())
	}
}

func TestDailySettingsConfigureFormatsAndFolder(t *testing.T) {
	setToday(t, time.Date(2026, 11, 12, 8, 0, 0, 0, time.Local))
	a, tt := newTestApp(t)
	a.openSettings(tabDaily)
	settle(tt)
	if !tt.HasText("日期格式") || !tt.HasText("标题格式") || !tt.HasText("日记模板位置") {
		t.Fatalf("daily settings missing: %q", tt.Texts())
	}
	btn, ok := tt.AccessByRole(ui.RoleMenuButton, "日期格式")
	if !ok {
		t.Fatalf("date format menu missing: %+v", tt.AccessAll())
	}
	tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	if err := tt.ChooseMenuItem("20261112"); err != nil {
		t.Fatalf("choose date format: %v %v", err, tt.Menu())
	}
	tt.Frame()
	if a.prefs.DailyFormat != "YYYYMMDD" {
		t.Fatalf("date format = %q", a.prefs.DailyFormat)
	}

	if err := tt.Click("自定义日期格式"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("YYYY.MM.DD")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.prefs.DailyFormat != "YYYY.MM.DD" {
		t.Fatalf("custom date format = %q", a.prefs.DailyFormat)
	}

	if err := tt.Click("日记标题格式"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("YYYYMMDD 日记")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.prefs.DailyTitleFormat != "YYYYMMDD 日记" {
		t.Fatalf("title format = %q", a.prefs.DailyTitleFormat)
	}

	if err := tt.Click("日记目录"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("C 日记/2026")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.prefs.DailyDir != "C 日记/2026" {
		t.Fatalf("daily folder = %q", a.prefs.DailyDir)
	}
}
