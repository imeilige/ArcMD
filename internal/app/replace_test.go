package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestReplaceFold(t *testing.T) {
	if s, n := replaceFold("Go go GO 狗", "go", "Rust"); s != "Rust Rust Rust 狗" || n != 3 {
		t.Fatal(s, n)
	}
	if s, n := replaceFold("abc", "x", "y"); s != "abc" || n != 0 {
		t.Fatal(s, n)
	}
}

func TestPushReplaceHistory(t *testing.T) {
	var list []string
	for i := 0; i < prefs.HistoryLimit+2; i++ {
		list = pushReplaceHistory(list, fmt.Sprintf("term%d", i))
	}
	if len(list) != prefs.HistoryLimit || list[0] != "term11" || list[prefs.HistoryLimit-1] != "term2" {
		t.Fatalf("history = %q", list)
	}
	list = pushReplaceHistory(list, " term5 ")
	if len(list) != prefs.HistoryLimit || list[0] != "term5" {
		t.Fatalf("history after a repeat = %q", list)
	}
	n := 0
	for _, term := range list {
		if term == "term5" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("term5 appears %d times: %q", n, list)
	}
}

func TestFindReplaceHistoryAfterIdle(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	tt.Type("旧名字")
	if err := tt.Click("替换为"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("新名字")
	tt.Frame()
	if err := tt.Click("所有空间"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	tt.Advance(replaceHistoryIdle - time.Second)
	if a.replace.find != "旧名字" || a.replace.with != "新名字" {
		t.Fatalf("fields moved before ten minutes: %q %q", a.replace.find, a.replace.with)
	}
	tt.Advance(2 * time.Second)
	if a.replace.find != "" || a.replace.with != "" {
		t.Fatalf("fields kept their text after ten minutes: %q %q", a.replace.find, a.replace.with)
	}
	if len(a.prefs.FindHistory) != 1 || a.prefs.FindHistory[0] != "旧名字" {
		t.Fatalf("find history = %q", a.prefs.FindHistory)
	}
	if len(a.prefs.ReplaceHistory) != 1 || a.prefs.ReplaceHistory[0] != "新名字" {
		t.Fatalf("replace history = %q", a.prefs.ReplaceHistory)
	}
	tt.Frame()
	if !tt.HasText("旧名字") || !tt.HasText("新名字") {
		t.Fatalf("history chips missing: %q", tt.Texts())
	}

	// A chip puts its term back, and the Clear at the end of that row only
	// clears the row it belongs to.
	if err := tt.Click("旧名字"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.replace.find != "旧名字" {
		t.Fatalf("chip did not fill the field: %q", a.replace.find)
	}
	info, ok := tt.AccessByRole(ui.RoleButton, "清空查找历史")
	if !ok {
		t.Fatal("the find history has no Clear")
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if len(a.prefs.FindHistory) != 0 {
		t.Fatalf("find history not cleared: %q", a.prefs.FindHistory)
	}
	if len(a.prefs.ReplaceHistory) != 1 {
		t.Fatalf("clearing find history cleared replace history too: %q", a.prefs.ReplaceHistory)
	}
	saved, err := (prefs.Store{Path: a.prefStore.Path}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.FindHistory) != 0 || len(saved.ReplaceHistory) != 1 || saved.ReplaceHistory[0] != "新名字" {
		t.Fatalf("saved histories = %q / %q", saved.FindHistory, saved.ReplaceHistory)
	}
}

func TestReplaceHistoryKeepsTextAfterWindowCloses(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	tt.Type("alpha")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.replace.open {
		t.Fatal("Escape did not close the window")
	}
	if a.replace.find != "alpha" {
		t.Fatalf("the closed window forgot its text: %q", a.replace.find)
	}
	tt.Advance(replaceHistoryIdle + time.Second)
	if a.replace.find != "" || len(a.prefs.FindHistory) != 1 || a.prefs.FindHistory[0] != "alpha" {
		t.Fatalf("closed window text did not become history: %q %q", a.replace.find, a.prefs.FindHistory)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	if !tt.HasText("alpha") {
		t.Fatalf("history did not survive reopening the window: %q", tt.Texts())
	}
}

func TestReplaceHistoryKeepsFocusedText(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	tt.Type("alpha")
	tt.Frame()
	tt.Advance(replaceHistoryIdle + time.Minute)
	if a.replace.find != "alpha" || len(a.prefs.FindHistory) != 0 {
		t.Fatalf("a focused field was archived: %q %q", a.replace.find, a.prefs.FindHistory)
	}
}

func TestReplaceAcrossDocumentsAndUndo(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	for name, md := range map[string]string{"A.md": "# 甲\n\n旧名字出现一次", "Journal/B.md": "# 乙\n\n**旧名字**和旧名字"} {
		if err := vault.Write(root(a), name, md); err != nil {
			t.Fatal(err)
		}
	}
	if err := vault.Write(root(a), "Broken.arcmd", `{"format":"arcmd","version":99,"blocks":[]}`); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("A.md")
	a.refreshSearch()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	if !a.replace.open {
		t.Fatal("⇧⌘R opens the window")
	}
	a.replace.find, a.replace.with = "旧名字", "新名字"
	tt.Frame()
	if !tt.HasText("2 篇文档，共 3 处") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("全部替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(a.doc.ed.Text(), "新名字出现一次") {
		t.Fatal("the open document", a.doc.ed.Text())
	}
	b, _ := vault.Read(root(a), "Journal/B.md")
	if strings.Contains(b, "旧名字") || !strings.Contains(b, "**新名字**") {
		t.Fatal("the other document keeps its marks", b)
	}
	if !tt.HasText("已在 2 篇文档中替换 3 处") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	b, _ = vault.Read(root(a), "Journal/B.md")
	if !strings.Contains(b, "**旧名字**") || !strings.Contains(a.doc.ed.Text(), "旧名字出现一次") {
		t.Fatal("undo puts both back")
	}
}

func TestExportHTML(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	a.exportHTML()
	a.exportHTML()
	page, err := os.ReadFile(filepath.Join(root(a), "Welcome.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	if !strings.HasPrefix(s, "<!doctype html>") || !strings.Contains(s, "<title>Welcome</title>") || !strings.Contains(s, "<h1>Welcome to ArcMD</h1>") {
		t.Fatal(s[:200])
	}
	if _, err := os.Stat(filepath.Join(root(a), "Welcome 2.html")); err != nil {
		t.Fatal("a second export is numbered, never replacing the first")
	}
}
