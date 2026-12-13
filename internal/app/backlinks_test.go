package app

import (
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestBacklinksCollapse(t *testing.T) {
	a, _ := newTestApp(t)
	writeElsewhere(t, a, "Referrer.md", "# Referrer\n\nSee [[Ideas]].")
	a.refreshTree()
	a.refreshSearch()
	a.open("Journal/Ideas.md")
	target := a.doc
	tt := ui.NewTester(func(c *ui.Context) { a.pageFooterFor(c, target) }, 820, 420)
	tt.Frame()
	if !tt.HasText("反向链接 · 1") || tt.HasText("打开 Referrer") {
		t.Fatalf("backlinks should start collapsed: %q", tt.Texts())
	}
	if err := tt.Click("反向链接 · 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("打开 Referrer") {
		t.Fatalf("click did not expand backlinks: %q", tt.Texts())
	}
	if a.prefs.BacklinksExpanded || target.dirty() {
		t.Fatal("temporary expansion changed preferences or document contents")
	}
	a.open("Welcome.md")
	other := a.doc
	otherTester := ui.NewTester(func(c *ui.Context) { a.pageFooterFor(c, other) }, 820, 420)
	otherTester.Frame()
	if other.backlinksToggled || otherTester.HasText("还没有文档链接到这里。在其他文档中输入 [[ 即可链接到「Welcome」。") {
		t.Fatal("expansion leaked to another document")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if tt.HasText("打开 Referrer") {
		t.Fatal("Space did not collapse the focused heading")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("打开 Referrer") {
		t.Fatal("Enter did not expand the focused heading")
	}
}

func TestBacklinksEmptyAndTags(t *testing.T) {
	a, _ := newTestApp(t)
	target := openDocument(a.state.ActiveSpace(), "Tagged.md", "# Tagged\n\n#agent", false)
	tt := ui.NewTester(func(c *ui.Context) { a.pageFooterFor(c, target) }, 820, 420)
	tt.Frame()
	if !tt.HasText("标签 agent") || !tt.HasText("反向链接") || tt.HasText("还没有文档链接到这里。在其他文档中输入 [[ 即可链接到「Tagged」。") {
		t.Fatalf("collapsed empty footer: %q", tt.Texts())
	}
	if err := tt.Click("反向链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("还没有文档链接到这里。在其他文档中输入 [[ 即可链接到「Tagged」。") {
		t.Fatalf("expanded empty footer: %q", tt.Texts())
	}
	target = openDocument(a.state.ActiveSpace(), "Blank.md", "", false)
	tt.Frame()
	if tt.HasText("反向链接") {
		t.Fatal("blank document should not have a footer")
	}
}

func TestBacklinksDefaultSetting(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	a.doc.backlinksToggled = true
	a.openSettings(tabGeneral)
	tt.Frame()
	scrollSettingsTo(t, tt, "默认展开反向链接")
	if err := tt.Click("默认展开反向链接"); err != nil {
		t.Fatal(err)
	}
	if !a.prefs.BacklinksExpanded || a.doc.backlinksToggled {
		t.Fatal("setting did not apply to the open document")
	}
	saved, err := a.prefStore.Load()
	if err != nil || !saved.BacklinksExpanded {
		t.Fatalf("setting was not persisted: %+v, %v", saved, err)
	}
	a.settingsOpen = false
	settle(tt)
	if !tt.HasText("还没有文档链接到这里。在其他文档中输入 [[ 即可链接到「Welcome」。") {
		t.Fatalf("setting did not expand the document footer: %q", tt.Texts())
	}
	a.openSettings(tabGeneral)
	tt.Frame()
	scrollSettingsTo(t, tt, "默认展开反向链接")
	if err := tt.Click("默认展开反向链接"); err != nil {
		t.Fatal(err)
	}
	saved, err = (prefs.Store{Path: a.prefStore.Path}).Load()
	if err != nil || saved.BacklinksExpanded {
		t.Fatalf("collapsed default was not persisted: %+v, %v", saved, err)
	}
}

func TestBacklinksCollapseSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render collapsible backlinks")
	for _, appearance := range []string{"light", "dark"} {
		for _, expanded := range []bool{false, true} {
			name := appearance + "-collapsed"
			if expanded {
				name = appearance + "-expanded"
			}
			t.Run(name, func(t *testing.T) {
				a, tt := newTestApp(t)
				writeElsewhere(t, a, "Agent.md", "# Agent\n\n#agent\n\n以大模型作为核心决策大脑，感知环境、自主规划、调用工具，直到完成用户的目标。")
				writeElsewhere(t, a, "工作流.md", "# 工作流\n\n通过 [[Agent]] 规划任务并调用工具。")
				a.refreshTree()
				a.refreshSearch()
				a.open("Agent.md")
				a.prefs.BacklinksExpanded = expanded
				tt.SetDark(appearance == "dark")
				settle(tt)
				savePNG(t, filepath.Join(dir, "backlinks-"+name+".png"), tt)
			})
		}
	}
}
