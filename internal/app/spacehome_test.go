package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/templates"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSpaceHomeNavigationAndBack(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1360, 860)
	tt.Frame()

	if a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatalf("expected Welcome.md open initially, got %+v", a.doc)
	}

	// Click toolbar Space Desk button to leave document and view Space Desk.
	if err := tt.Click("空间书桌"); err != nil {
		t.Fatalf("click Space Desk toolbar button: %v", err)
	}
	tt.Frame()

	if a.doc != nil {
		t.Fatalf("expected a.doc == nil on Space Desk, got %+v", a.doc)
	}
	for _, want := range []string{"最近文档", "写作节奏", "记一笔"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on Space Desk: %v", want, tt.Texts())
		}
	}

	// Clicking Back returns to Welcome.md.
	if err := tt.Click("后退"); err != nil {
		t.Fatalf("click Back: %v", err)
	}
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatalf("expected Back to restore Welcome.md, got %+v", a.doc)
	}

	// Shortcut returns to Space Desk.
	tt.Key(ctrlCmd(), ui.KeyH)
	tt.Frame()
	if a.doc != nil {
		t.Fatalf("expected shortcut to open Space Desk, got %+v", a.doc)
	}

	// The desk has one entry for Welcome, separate from its sidebar favorite.
	heading, _ := tt.Find("最近文档")
	var matches []ui.Rect
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleButton && node.Name == "Welcome" && node.Bounds.X >= heading.X {
			matches = append(matches, node.Bounds)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("expected one Welcome card on the desk, got %v", matches)
	}
	card := matches[0]
	tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatal("recent card did not open Welcome.md")
	}
}

func TestSpaceHomeActionMorphLifecycle(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1360, 860)
	a.openSpaceHome()
	tt.Frame()

	// 1. Expand FAB -> Menu.
	if err := tt.Click("记一笔"); err != nil {
		t.Fatalf("click FAB: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	for _, want := range []string{"新建与速记", "随手速记", "新建文档", "新建白板", "问问空间"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in ActionMorph menu: %v", want, tt.Texts())
		}
	}

	// 2. Select Quick Note -> Composer.
	if err := tt.Click("随手速记"); err != nil {
		t.Fatalf("click Quick Note: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	// Empty submit triggers inline validation without closing.
	if err := tt.Click("记下"); err != nil {
		t.Fatalf("click empty Save: %v", err)
	}
	tt.Frame()
	if !tt.HasText("先写下一句内容再保存") {
		t.Fatalf("expected empty validation hint, got: %v", tt.Texts())
	}

	// Type draft, navigate Back to Menu, and verify draft persists when re-entering.
	const noteLine = "把空间书桌的四个面压进同一块弹簧容器里。"
	tt.Type(noteLine)
	tt.Frame()

	if err := tt.Click("返回动作菜单"); err != nil {
		t.Fatalf("click Back to actions: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.home.morphView != homeMorphMenu {
		t.Fatalf("expected menu state, got %v", a.home.morphView)
	}

	if err := tt.Click("随手速记"); err != nil {
		t.Fatalf("re-open Quick Note: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !strings.Contains(a.session(a.state.ActiveSpace().ID).morphDrafts[homeActNote].text, noteLine) {
		t.Fatalf("expected draft preserved, got %q", a.session(a.state.ActiveSpace().ID).morphDrafts[homeActNote].text)
	}

	// Submit Quick Note -> writes to today's daily note without leaving Space Desk.
	if err := tt.Click("记下"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	tt.Frame()
	if a.doc != nil {
		t.Fatalf("Quick Note must keep user on Space Desk, got %+v", a.doc)
	}
	if !tt.HasText("已记下") {
		t.Fatalf("expected success state '已记下', got: %v", tt.Texts())
	}

	dailyRel := templates.PathFor(today())
	saved, err := vault.Read(root(a), dailyRel)
	if err != nil {
		t.Fatalf("expected daily note %q created: %v", dailyRel, err)
	}
	if !strings.Contains(saved, noteLine) {
		t.Fatalf("daily note missing captured text: %q", saved)
	}

	// Advance past 1600ms reset -> folds back to resting FAB.
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.home.morphView != homeMorphFAB || !tt.HasText("记一笔") {
		t.Fatalf("expected morph surface reset to FAB, view=%v", a.home.morphView)
	}

	// 3. Create Markdown document via ActionMorph.
	if err := tt.Click("记一笔"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("新建文档"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Type("架构思考手稿")
	tt.Frame()
	if err := tt.Click("创建文稿"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := vault.Read(root(a), "架构思考手稿.md"); err != nil {
		t.Fatalf("expected 架构思考手稿.md created: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()

	// 4. Create Whiteboard via ActionMorph.
	if err := tt.Click("记一笔"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("新建白板"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Type("系统拓扑草图")
	tt.Frame()
	if err := tt.Click("创建白板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := vault.Read(root(a), "系统拓扑草图.excalidraw.svg"); err != nil {
		t.Fatalf("expected 系统拓扑草图.excalidraw.svg created: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()

	// 5. Ask Space opens Q&A panel with prefilled query.
	if err := tt.Click("记一笔"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("问问空间"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Type("最近写了哪些架构想法？")
	tt.Frame()
	if err := tt.Click("开始提问"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.qa.open || !strings.Contains(a.qa.input, "最近写了哪些架构想法？") {
		t.Fatalf("expected QA panel open with prefilled input, open=%v input=%q", a.qa.open, a.qa.input)
	}
}

func TestSpaceHomeRhythmUnlinkedAndEnglish(t *testing.T) {
	a, tt := newTestApp(t)
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	tt.SetSize(1360, 860)

	// Add a doc with an uncreated wikilink and a tag using ASCII identifiers so
	// English-mode check can assert zero Chinese UI characters remain.
	if err := vault.Write(root(a), "Notes.md", "# Notes\n\nExploring [[ConceptCard]] with #design tag.\n"); err != nil {
		t.Fatal(err)
	}
	a.search.writeSeq++
	a.refreshTree()
	a.refreshSearch()
	a.openSpaceHome()
	tt.Frame()

	// Switch rhythm tabs: 30d and Calendar.
	if err := tt.Click("30 天"); err != nil {
		t.Fatalf("click 30d tab: %v", err)
	}
	tt.Frame()
	if a.home.rangeMode != "30d" {
		t.Fatalf("expected 30d mode, got %q", a.home.rangeMode)
	}
	chart, ok := tt.Find("按日更新的文档数")
	if !ok {
		t.Fatal("missing activity chart")
	}
	tt.Move(chart.X+5, chart.Y+10)
	tt.Frame()
	if a.home.hoverBarIdx != 0 {
		t.Fatalf("hovering the first bar selected %d", a.home.hoverBarIdx)
	}

	if err := tt.Click("日历"); err != nil {
		t.Fatalf("click Calendar tab: %v", err)
	}
	tt.Frame()
	if a.home.rangeMode != "cal" || !tt.HasText("少") || !tt.HasText("多") {
		t.Fatalf("expected heatmap calendar legend, got %v", tt.Texts())
	}
	calendar, ok := tt.Find("文档更新日历")
	if !ok {
		t.Fatal("missing calendar")
	}
	tt.Move(calendar.X+26, calendar.Y+calendar.H-5)
	tt.Frame()
	if a.home.hoverCalIdx != 6 {
		t.Fatalf("hovering Saturday in the first week selected %d", a.home.hoverCalIdx)
	}

	// Open uncreated wikilinks popover and create [[ConceptCard]].
	if err := tt.Click("1 个双链待创建文档 →"); err != nil {
		t.Fatalf("click unlinked trigger: %v", err)
	}
	tt.Frame()
	if !tt.HasText("尚未创建文档的双链") || !tt.HasText("[[ConceptCard]]") {
		t.Fatalf("expected uncreated wikilinks popover, got %v", tt.Texts())
	}
	if err := tt.Click("新建 ConceptCard"); err != nil {
		t.Fatalf("click create ConceptCard: %v", err)
	}
	tt.Frame()
	if a.doc == nil || a.doc.rel != "ConceptCard.md" {
		t.Fatalf("expected ConceptCard.md opened, got %+v", a.doc)
	}

	// Return to Space Desk and switch interface language to English.
	a.openSpaceHome()
	i18n.SetLanguage("en")
	tt.SetLocale("en")
	tt.Frame()

	for _, want := range []string{"Recent Documents", "Writing Rhythm", "Capture"} {
		if !tt.HasText(want) {
			t.Fatalf("missing English label %q in %v", want, tt.Texts())
		}
	}
	for _, s := range tt.Texts() {
		for _, r := range s {
			if unicode.Is(unicode.Han, r) {
				t.Fatalf("untranslated Chinese text visible in English mode: %q", s)
			}
		}
	}
}

func TestSpaceHomeCaptureButtonFollowsDeskAppearance(t *testing.T) {
	a, tt := newTestApp(t)
	a.openSpaceHome()
	for _, appearance := range []string{space.AppearanceDark, space.AppearanceLight} {
		tt.SetDark(appearance == space.AppearanceLight)
		a.state.ActiveSpace().SetTheme(space.Theme{
			Colors: []string{"#F29BBB"}, Intensity: 0.8, Appearance: appearance,
		})
		tt.Frame()
		r, ok := tt.Find("记一笔")
		if !ok {
			t.Fatal("missing desk capture button")
		}
		img := tt.Image()
		pixel := func(x, y int) ui.Color {
			col := img.RGBAAt(x, y)
			return ui.RGB(col.R, col.G, col.B)
		}
		// Compare the rendered label to the padding above it, leaving out the icon and keycap.
		x, y := int(r.X), int(r.Y)
		bg := pixel(x+int(r.W/2), y+4)
		contrast := 1.0
		for py := y + 7; py < y+int(r.H)-7; py++ {
			for px := x + 28; px < x+int(r.W)-31; px++ {
				contrast = max(contrast, contrastRatio(pixel(px, py), bg))
			}
		}
		if contrast < 4.5 {
			t.Fatalf("%s desk capture text contrast %.2f", appearance, contrast)
		}
	}
}

func TestSpaceHomeTagFills(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1360, 860)
	if err := vault.Write(root(a), "Tags.md", "# Tags\n\n#设计\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	a.openSpaceHome()
	for _, appearance := range []string{space.AppearanceLight, space.AppearanceDark} {
		a.state.ActiveSpace().SetTheme(space.Theme{Colors: []string{"#7DAED5"}, Intensity: 1, Appearance: appearance})
		tt.Move(0, 0)
		tt.Frame()
		r, ok := tt.Find("#设计")
		if !ok {
			t.Fatal("missing home tag")
		}
		badge := a.tagBadge("设计", appearance == space.AppearanceDark)
		for i, want := range []ui.Color{badge.Fill, badge.HoverFill} {
			if i == 1 {
				tt.Move(r.X+r.W/2, r.Y+r.H/2)
				tt.Frame()
			}
			// Sample the padding above the label, clear of text and rounded corners.
			col := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+3))
			if got := ui.RGB(col.R, col.G, col.B); got != want {
				t.Fatalf("%s home tag fill = %v, want %v", appearance, got, want)
			}
		}
	}
}

func seedRichSpaceDesk(t *testing.T, a *App) {
	t.Helper()
	r := root(a)
	_ = os.Remove(filepath.Join(r, "Welcome.md"))
	_ = os.RemoveAll(filepath.Join(r, "Journal"))

	now := today()
	writeAged := func(rel, content string, daysAgo int, hour, min int) {
		if err := vault.Write(r, rel, content); err != nil {
			t.Fatal(err)
		}
		full, err := vault.Resolve(r, rel)
		if err != nil {
			t.Fatal(err)
		}
		d := now.AddDate(0, 0, -daysAgo)
		ts := time.Date(d.Year(), d.Month(), d.Day(), hour, min, 0, 0, now.Location())
		if err := os.Chtimes(full, ts, ts); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Active Markdown essay with [[wikilinks]] and #tags.
	writeAged("思考/原生界面的安静感.md", `# 原生界面的安静感

工具不该催促写作者。好的工作台像一张收拾干净的书桌，摊开昨天没写完的那几页手稿，[[视觉留白规范]] 与 [[双链图谱推演]] 自然相连。

当没有文档打开时，纸面保持克制的呼吸感，随时响应下一次落墨。#产品思考 #界面设计 #写作工具
`, 0, 10, 24)

	// 2. Excalidraw Whiteboard with starter hand-drawn shapes.
	boardSVG, err := whiteboard.ExportEmbeddedSVG(whiteboard.StarterScene(), whiteboardSVGPalette(pageStyle(false).Whiteboard))
	if err != nil {
		t.Fatal(err)
	}
	writeAged("架构/空间书桌交互流.excalidraw.svg", boardSVG, 0, 9, 15)

	// 3. Amphibious .db.md Database with snapshot rows.
	dbContent := `---
arcmd_db:
  version: 1
  views:
    - id: v1
      name: 全部阅读
      type: table
---

<!-- arcmd-db:snapshot:start -->
| 条目 | 状态 |
| --- | --- |
| [[设计心理学]] | 在读 |
| [[文字设计的秘密]] | 已读 |
| [[卡片笔记写作法]] | 待读 |
<!-- arcmd-db:snapshot:end -->
`
	writeAged("书单/年度阅读书单.db.md", dbContent, 1, 21, 40)

	// 4. Daily note from two days ago + additional past notes to populate 7d & 26w charts.
	writeAged("日记/本周随笔摘录.md", "# 本周随笔摘录\n\n安静地把复杂交互收进一个胶囊里，需要时再轻轻展开。#随笔 #产品思考\n\n"+strings.Repeat("这是一段用于模拟真实空间日常写作字数分布的正文段落。", 18), 2, 19, 10)
	writeAged("归档/阅读札记一.md", "# 阅读札记一\n\n#阅读笔记 "+strings.Repeat("记录下每一天的思考轨迹与灵感片段，积累成自己的知识库。", 28), 4, 20, 0)
	writeAged("归档/阅读札记二.md", "# 阅读札记二\n\n#阅读笔记 "+strings.Repeat("清晰的结构比繁复的装饰更耐看，也更经得起长久使用。", 16), 6, 18, 30)
	writeAged("归档/月度回顾一.md", "# 月度回顾一\n\n"+strings.Repeat("回顾过去几周的写作节奏，保持稳定的输出。", 34), 13, 21, 0)
	writeAged("归档/月度回顾二.md", "# 月度回顾二\n\n"+strings.Repeat("每一次整理笔记都是在重新梳理思路。", 25), 27, 20, 15)
	writeAged("归档/季度整编.md", "# 季度整编\n\n"+strings.Repeat("长周期的知识沉淀让零散的卡片逐渐长成完整的文章。", 42), 48, 17, 45)

	a.search.writeSeq++
	a.syncTree()
	a.refreshSearch()
}

func TestSpaceHomeSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render Space Desk snapshots")

	cases := []string{
		"desk-light",
		"desk-pink-glass",
		"desk-morph-menu",
		"desk-morph-composer",
		"desk-morph-success",
		"desk-dark-composer",
		"desk-calendar",
		"desk-compact",
		"desk-narrow",
		"desk-empty",
	}

	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(1440, 900)

			if name == "desk-empty" {
				_ = os.Remove(filepath.Join(root(a), "Welcome.md"))
				_ = os.RemoveAll(filepath.Join(root(a), "Journal"))
				a.search.writeSeq++
				a.syncTree()
				a.refreshSearch()
			} else {
				seedRichSpaceDesk(t, a)
			}

			a.openSpaceHome()
			tt.Frame()
			tt.Frame()

			switch name {
			case "desk-pink-glass":
				if sp := a.state.ActiveSpace(); sp != nil {
					sp.Color = "#F29BBB"
					sp.Theme = &space.Theme{Colors: []string{"#F29BBB"}, Intensity: 0.8, Noise: 0.25}
				}
				tt.Frame()

			case "desk-morph-menu":
				_ = tt.Click("记一笔")
				tt.Advance(500 * time.Millisecond)
				tt.Frame()

			case "desk-morph-composer":
				_ = tt.Click("记一笔")
				tt.Advance(400 * time.Millisecond)
				tt.Frame()
				_ = tt.Click("随手速记")
				tt.Advance(500 * time.Millisecond)
				tt.Frame()
				tt.Type("灵光一闪：把工具栏多余的卡片收进同一个弹簧胶囊里。")
				tt.Frame()

			case "desk-morph-success":
				_ = tt.Click("记一笔")
				tt.Advance(350 * time.Millisecond)
				tt.Frame()
				_ = tt.Click("随手速记")
				tt.Advance(400 * time.Millisecond)
				tt.Frame()
				tt.Type("记下一条今日灵感")
				tt.Frame()
				_ = tt.Click("记下")
				tt.Advance(360 * time.Millisecond)
				tt.Frame()

			case "desk-dark-composer":
				if sp := a.state.ActiveSpace(); sp != nil {
					sp.Color = "#F29BBB"
					sp.Theme = &space.Theme{Colors: []string{"#F29BBB", "#7C5CFF"}, Intensity: 0.85, Noise: 0.25}
				}
				tt.SetDark(true)
				tt.Frame()
				_ = tt.Click("记一笔")
				tt.Advance(400 * time.Millisecond)
				tt.Frame()
				_ = tt.Click("随手速记")
				tt.Advance(500 * time.Millisecond)
				tt.Frame()
				tt.Type("深色飞书纸面上的弹簧变形速记面板。")
				tt.Frame()

			case "desk-calendar":
				_ = tt.Click("日历")
				tt.Frame()

			case "desk-compact":
				tt.SetSize(1120, 760)
				tt.Frame()
			case "desk-narrow":
				tt.SetSize(800, 960)
				tt.Frame()
			}

			savePNG(t, filepath.Join(dir, name+".png"), tt)
		})
	}
}

func TestDefaultSpaceUsesSunCycleUntilCustomized(t *testing.T) {
	origToday := today
	t.Cleanup(func() { today = origToday })

	today = func() time.Time { return time.Date(2026, 12, 3, 5, 12, 0, 0, time.Local) }
	dir := t.TempDir()
	a, err := New(Config{ConfigDir: filepath.Join(dir, "config"), DocumentsDir: filepath.Join(dir, "docs")})
	if err != nil {
		t.Fatal(err)
	}
	a.tour = tour{}
	a.tourSeen()
	t.Cleanup(a.closePlugins)
	tt := ui.NewTester(a.View, 1200, 760)
	tt.SetLocale("zh-Hans")
	tt.SetDark(true) // even when OS is in dark mode, 05:12–20:05 keeps white document paper
	tt.Frame()

	sp := a.state.ActiveSpace()
	if sp == nil || sp.Theme == nil || !sp.Theme.IsTimeGradient() || sp.Theme.Intensity != 1 || sp.Theme.Noise != 1 {
		t.Fatalf("expected default Personal space to start with TimeGradient and max intensity/noise, got %+v", sp)
	}
	if len(a.look.stops) != 4 || a.look.stops[0] != ui.Hex("#1B1F4B") || a.look.stops[3] != ui.Hex("#F6B98A") {
		t.Fatalf("expected 05:12 Dawn 4-stop gradient, got %+v", a.look.stops)
	}
	if a.paperDark {
		t.Fatalf("expected white paper starting at 05:12 even under system dark mode")
	}

	// Advancing clock to 15:20 Afternoon updates look to Afternoon sky and keeps white paper.
	today = func() time.Time { return time.Date(2026, 12, 3, 15, 20, 0, 0, time.Local) }
	tt.Frame()
	if a.look.stops[0] != ui.Hex("#3A8FDB") || a.look.stops[3] != ui.Hex("#F7E9C9") || a.look.Dark || a.paperDark {
		t.Fatalf("expected 15:20 Afternoon gradient with white paper, got stops=%v lookDark=%v paperDark=%v", a.look.stops, a.look.Dark, a.paperDark)
	}

	// At 20:05 paper is still white; at 20:06 (past 20:05) paper turns dark; at 05:11 still dark.
	today = func() time.Time { return time.Date(2026, 12, 3, 20, 5, 0, 0, time.Local) }
	tt.Frame()
	if a.paperDark {
		t.Fatalf("expected white paper at 20:05")
	}
	today = func() time.Time { return time.Date(2026, 12, 3, 20, 6, 0, 0, time.Local) }
	tt.Frame()
	if !a.paperDark {
		t.Fatalf("expected dark paper past 20:05 (20:06)")
	}
	today = func() time.Time { return time.Date(2026, 12, 4, 5, 11, 0, 0, time.Local) }
	tt.Frame()
	if !a.paperDark {
		t.Fatalf("expected dark paper at 05:11 before 05:12")
	}

	// Customizing color via theme editor disables TimeGradient and persists custom color.
	a.editSpace(sp)
	tt.Frame()
	if err := tt.Click("将空间颜色设为 Brand 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if space.ThemeOf(sp).IsTimeGradient() {
		t.Fatalf("expected customizing swatch to disable TimeGradient: %+v", sp.Theme)
	}

	// Clicking Sun Cycle mode restores TimeGradient.
	a.editSpace(sp)
	tt.Frame()
	if err := tt.Click("随时间流转"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if !space.ThemeOf(sp).IsTimeGradient() || len(a.look.stops) != 4 {
		t.Fatalf("expected Sun Cycle restored, got %+v stops=%d", sp.Theme, len(a.look.stops))
	}
}

func TestSunCycleContrastAcross24Hours(t *testing.T) {
	contrast := func(fg, bg ui.Color) float64 {
		l1 := relLuminance(fg.Over(bg))
		l2 := relLuminance(bg)
		if l1 < l2 {
			l1, l2 = l2, l1
		}
		return (l1 + 0.05) / (l2 + 0.05)
	}
	gradAt := func(stops []ui.Color, y float32) ui.Color {
		pos := y * float32(len(stops)-1)
		i := min(len(stops)-2, int(pos))
		return mixColor(stops[i], stops[i+1], pos-float32(i))
	}

	var a App
	base := ui.LightTheme()
	for _, intensity := range []float64{1.0, 0.5} {
		th := space.Theme{Appearance: space.AppearanceAuto, TimeGradient: true, Intensity: intensity, Noise: 1}
		for m := 0; m < 24*60; m++ {
			at := time.Date(2026, 12, 3, m/60, m%60, 0, 0, time.Local)
			l := sunLookOf(th, false, at)
			if l.darkness != 0 && l.darkness != 1 {
				t.Fatalf("intensity=%.1f %02d:%02d darkness=%v, want 0 or 1", intensity, m/60, m%60, l.darkness)
			}
			for _, y := range []float32{0.0, 0.20} {
				bg := gradAt(l.stops, y)
				if c := contrast(l.text, bg); c < 3.3 {
					t.Fatalf("intensity=%.1f %02d:%02d y=%.2f text contrast=%.2f (< 3.3) dark=%v",
						intensity, m/60, m%60, y, c, l.Dark)
				}
				if c := contrast(l.muted, bg); c < 2.2 {
					t.Fatalf("intensity=%.1f %02d:%02d y=%.2f muted contrast=%.2f (< 2.2) dark=%v",
						intensity, m/60, m%60, y, c, l.Dark)
				}
			}
			desk := spaceDeskColors(l.Dark, l)
			deskLum := relLuminance(desk.ink)
			if l.Dark && deskLum <= 0.75 {
				t.Fatalf("intensity=%.1f %02d:%02d dark desk ink luminance=%.3f (<= 0.75)", intensity, m/60, m%60, deskLum)
			}
			if !l.Dark && deskLum >= 0.05 {
				t.Fatalf("intensity=%.1f %02d:%02d light desk ink luminance=%.3f (>= 0.05)", intensity, m/60, m%60, deskLum)
			}

			a.look = l
			barTheme := a.spaceBarTheme(spaceTheme(base, l))
			if c := contrast(barTheme.Text, l.stops[len(l.stops)-1]); c < 2.5 {
				t.Fatalf("intensity=%.1f %02d:%02d bottom bar text contrast=%.2f (< 2.5)", intensity, m/60, m%60, c)
			}
		}
	}
}

func TestSunCycleSnapshots(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render Sun Cycle snapshots")
	origToday := today
	t.Cleanup(func() { today = origToday })

	skies := []struct {
		name      string
		hour, min int
		themeCard bool
	}{
		{"sun-01-0512-dawn", 5, 12, false},
		{"sun-02-0604-sunrise", 6, 4, false},
		{"sun-02b-0640-sunrise-mid", 6, 40, false},
		{"sun-03-0730-earlylight", 7, 30, false},
		{"sun-04-0915-morning", 9, 15, false},
		{"sun-05-1200-noon", 12, 0, false},
		{"sun-06-1520-afternoon", 15, 20, false},
		{"sun-07-1740-golden", 17, 40, false},
		{"sun-07b-1807-sunset-mid", 18, 7, false},
		{"sun-08-1835-sunset", 18, 35, false},
		{"sun-09-1910-dusk", 19, 10, false},
		{"sun-10-2005-bluehour", 20, 5, false},
	}

	for _, sc := range skies {
		t.Run(sc.name, func(t *testing.T) {
			today = func() time.Time { return time.Date(2026, 12, 3, sc.hour, sc.min, 0, 0, time.Local) }
			a, tt := newTestApp(t)
			a.state.ActiveSpace().Theme.TimeGradient = true
			tt.SetSize(1440, 900)
			seedRichSpaceDesk(t, a)
			a.openSpaceHome()
			tt.Frame()
			tt.Frame()
			if sc.themeCard {
				a.editSpace(a.state.ActiveSpace())
				tt.Frame()
			}
			savePNG(t, filepath.Join(dir, sc.name+".png"), tt)
		})
	}
}

func TestSpaceHomeCaptureTargetsOnlyItsJournal(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	a.prefs.NoAutosave = true
	other := a.doc
	a.togglePin(sp, other.rel)
	before := other.diskText
	other.ed.SetSelection(2, 2)
	other.ed.ReplaceText(nil, "pending")
	a.openSpaceHome()

	at := today()
	templates.English = i18n.English()
	legacy := strings.TrimSuffix(templates.PathFor(at), ".md") + ".arcmd"
	if err := writeNative(sp.Root, legacy, "# Journal\n\nEarlier entry"); err != nil {
		t.Fatal(err)
	}
	a.open(legacy)
	journal := a.doc
	a.togglePin(sp, legacy)
	journal.ed.SetSelection(1, 1)
	a.openSpaceHome()

	rel, err := a.appendQuickCapture(sp, "new entry", 0, at)
	if err != nil || rel != legacy {
		t.Fatalf("capture path = %q, %v", rel, err)
	}
	if _, err := vault.Read(sp.Root, templates.PathFor(at)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected second daily note: %v", err)
	}
	if d := a.residentDocument(sp.ID, legacy); d != journal || !a.isOpen(sp, legacy) {
		t.Fatal("capture evicted the pinned editor")
	}
	if anchor, caret := journal.ed.Positions(); anchor != 1 || caret != 1 {
		t.Fatalf("capture moved the selection to %d,%d", anchor, caret)
	}
	if !strings.Contains(journal.ed.Text(), "new entry") {
		t.Fatal("open journal did not receive the capture")
	}
	journal.ed.Engine.Undo()
	if strings.Contains(journal.ed.Text(), "new entry") || !strings.Contains(journal.ed.Text(), "Earlier entry") {
		t.Fatal("capture was not one undoable edit")
	}
	a.prefs.LineEnding = "crlf"
	rel, err = a.createDeskDoc(sp, "Another", 1)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vault.Read(sp.Root, rel)
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, raw, editor.LineEndingCRLF)
	rel, err = a.createDeskBoard(sp, "Blank", 1)
	if err != nil {
		t.Fatal(err)
	}
	a.open(rel)
	if a.doc.board.ShowGrid {
		t.Fatal("blank board opened with a grid")
	}
	raw, err = vault.Read(sp.Root, other.rel)
	if err != nil || raw != before || !other.dirty() {
		t.Fatalf("unrelated pinned edit was saved: %v", err)
	}
}

func TestSpaceHomeCapturePreservesInbox(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	rel := "灵感摘录.md"
	const original = "# Inbox\r\n\r\nEarlier entry\r\n"
	if err := vault.Write(sp.Root, rel, original); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(sp.Root, rel)
	if err := os.Chmod(full, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(full, 0o600) })
	if _, readErr := os.ReadFile(full); errors.Is(readErr, os.ErrPermission) {
		if _, err := a.appendQuickCapture(sp, "failed capture", 1, today()); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("unreadable inbox: %v", err)
		}
	}
	if err := os.Chmod(full, 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := vault.Read(sp.Root, rel)
	if err != nil || raw != original {
		t.Fatalf("inbox changed after failed capture: %q, %v", raw, err)
	}
	if _, err := a.appendQuickCapture(sp, "next", 1, today()); err != nil {
		t.Fatal(err)
	}
	raw, err = vault.Read(sp.Root, rel)
	if err != nil || !strings.HasPrefix(raw, original) || strings.Count(raw, "next") != 1 {
		t.Fatalf("append: %q, %v", raw, err)
	}
	assertDiskLineEnding(t, raw, editor.LineEndingCRLF)
}

func TestSpaceHomeCaptureRespectsSourceEditsAndLock(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	a.prefs.NoAutosave = true
	a.openDaily()
	d := a.doc
	a.togglePin(sp, d.rel)
	a.toggleSource()
	d.preview += "\n<!-- keep formatting -->\n"
	pending, original := d.preview, d.diskText
	d.ed.SetReadOnly(true)
	a.openSpaceHome()
	capture := func() error { return a.appendDeskEntry(sp, d.rel, "capture", "\n\n") }
	if err := capture(); err == nil {
		t.Fatal("capture accepted a read-only journal")
	}
	if raw, err := vault.Read(sp.Root, d.rel); err != nil || raw != original || d.preview != pending {
		t.Fatal("read-only capture changed the journal or its pending source edits")
	}

	d.ed.SetReadOnly(false)
	const external = "# Changed on disk\n"
	if err := vault.Write(sp.Root, d.rel, external); err != nil {
		t.Fatal(err)
	}
	if err := capture(); !errors.Is(err, errConflict) {
		t.Fatalf("expected a conflict, got %v", err)
	}
	if raw, err := vault.Read(sp.Root, d.rel); err != nil || raw != external || d.preview != pending {
		t.Fatal("conflicting capture changed the disk content or source buffer")
	}

	if err := vault.Write(sp.Root, d.rel, original); err != nil {
		t.Fatal(err)
	}
	if err := capture(); err != nil {
		t.Fatal(err)
	}
	raw, err := vault.Read(sp.Root, d.rel)
	if err != nil || raw != pending+"\ncapture\n" || d.preview != raw || d.dirty() {
		t.Fatalf("captured source differs from the saved journal: %q, %v", raw, err)
	}
}

func TestSpaceHomeExcerptLimitsLongParagraphs(t *testing.T) {
	text := "# Heading\n\nShort\n" + strings.Repeat("文", 5000)
	if got := cleanHomeExcerpt(text, "Heading"); got != "Short "+strings.Repeat("文", 134) {
		t.Fatalf("expected a 140-character excerpt, got %d bytes", len(got))
	}
}

func TestSpaceHomeDraftsFollowTheirSpace(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.state.ActiveSpace()
	second := a.state.Add("Second", t.TempDir())
	a.openSpaceHome()
	openComposer := func() {
		tt.Frame()
		tt.Key(0, ui.KeyN)
		tt.Frame()
		if a.home.morphView != homeMorphComposer {
			t.Fatalf("composer did not open: view=%v modal=%v doc=%v", a.home.morphView, a.modalBlocksSidebarKeys(), a.doc != nil)
		}
	}
	openComposer()
	tt.Type("First space only")
	tt.Frame()
	a.switchSpace(second.ID)
	openComposer()
	if tt.HasText("First space only") || a.session(second.ID).morphDrafts[homeActNote].text != "" {
		t.Fatal("the second space inherited the first draft")
	}
	a.switchSpace(first.ID)
	openComposer()
	if a.session(first.ID).morphDrafts[homeActNote].text != "First space only" {
		t.Fatal("the first space lost its draft")
	}
}

func TestSpaceHomeUpdatesActivityAndPreview(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.Add("Notes", t.TempDir())
	for _, rel := range []string{"Older.md", "Latest.md"} {
		if err := vault.Write(sp.Root, rel, "# Note\n\n"+strings.Repeat("word ", 100)); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	setTime := func(rel string, stamp time.Time) {
		t.Helper()
		if err := os.Chtimes(filepath.Join(sp.Root, rel), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	setTime("Older.md", at.AddDate(0, 0, -1))
	setTime("Latest.md", at)
	a.switchSpace(sp.ID)
	a.home.justCaptured = "Older.md"
	a.refreshSearch()
	data := a.ensureSpaceHomeData(sp, at)
	if len(data.cards) != 2 || data.cards[0].rel != "Latest.md" || data.todayTouched != 1 || data.days7[5] != 1 || data.days7[6] != 1 {
		t.Fatalf("recent cards %v, activity %v", data.cards, data.days7)
	}
	if err := vault.Write(sp.Root, "Latest.md", "# Note\n\nExternal edit #updated"); err != nil {
		t.Fatal(err)
	}
	setTime("Latest.md", at)
	a.filesChanged(sp.ID, []mygo.FileEvent{{Op: mygo.FileWrite, Path: "Latest.md"}})
	data = a.ensureSpaceHomeData(sp, at)
	if len(data.tags) != 1 || data.tags[0].Name != "updated" || data.days7[6] != 1 {
		t.Fatalf("stale tags or activity %v, %v", data.tags, data.days7)
	}
}

func TestSpaceHomeBackgroundResultsFollowNavigation(t *testing.T) {
	a, _ := newTestApp(t)
	first := a.state.ActiveSpace()
	second := a.state.Add("Empty", t.TempDir())
	a.openSpaceHome()
	a.refreshSearch()
	done := make(chan func(), 1)
	a.search.async = true
	a.runAsync = func(update func()) { done <- update }
	now := today()
	if !a.ensureSpaceHomeData(first, now).loading {
		t.Fatal("first build blocked the UI")
	}
	a.switchSpace(second.ID)
	if !a.ensureSpaceHomeData(second, now).loading {
		t.Fatal("another space's data was displayed")
	}
	(<-done)()
	if !a.ensureSpaceHomeData(second, now).loading {
		t.Fatal("stale build replaced the empty space")
	}
	(<-done)()
	data := a.ensureSpaceHomeData(second, now)
	if data.loading || data.err != nil || data.totalDocs != 0 || a.home.cacheKey.spaceID != second.ID {
		t.Fatal("current space never received its own result")
	}
}

func TestSpaceHomeDatabasePreviewReadsOnlySnapshot(t *testing.T) {
	const source = "| Unrelated | Table |\n| --- | --- |\n| Other | Other |\n\n" +
		"<!-- arcmd-db:snapshot:start -->\n| Book | Status |\n| --- | --- |\n" +
		"| [My book](Book.md) | Done |\n<!-- arcmd-db:snapshot:end -->"
	rows := extractHomeDBRows(t.TempDir(), "Books.db.md", source)
	if len(rows) != 1 || rows[0].title != "My book" || rows[0].status != "Done" {
		t.Fatalf("snapshot preview rows: %+v", rows)
	}
}
