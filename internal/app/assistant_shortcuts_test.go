package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

func TestAssistantShortcutsSelectedText(t *testing.T) {
	var nilEd *editor.Editor
	if got := nilEd.SelectedText(); got != "" {
		t.Fatalf("nil editor SelectedText() = %q; want empty", got)
	}

	ed := editor.New("Hello **bold** world\n\nSecond paragraph\n\n- First item\n- Second item")

	// Collapsed caret returns empty.
	ed.SetSelection(0, 0)
	if got := ed.SelectedText(); got != "" {
		t.Fatalf("collapsed SelectedText() = %q; want empty", got)
	}

	// Single-block partial selection strips Markdown formatting cleanly.
	start := ui.UTF16Len("Hello ")
	end := ui.UTF16Len("Hello bold")
	ed.SetSelection(start, end)
	if got := ed.SelectedText(); got != "bold" {
		t.Fatalf("single-block SelectedText() = %q; want %q", got, "bold")
	}

	// Reversed selection yields the same text.
	ed.SetSelection(end, start)
	if got := ed.SelectedText(); got != "bold" {
		t.Fatalf("reversed SelectedText() = %q; want %q", got, "bold")
	}

	// Multi-block selection across paragraphs and list items.
	leaves := ed.Doc.Leaves()
	if len(leaves) < 4 {
		t.Fatalf("expected at least 4 leaves, got %d", len(leaves))
	}
	ed.SetSelection(leaves[0].Start+ui.UTF16Len("Hello "), leaves[2].End)
	gotMulti := ed.SelectedText()
	wantMulti := "bold world\n\nSecond paragraph\n\nFirst item"
	if gotMulti != wantMulti {
		t.Fatalf("multi-block SelectedText() = %q; want %q", gotMulti, wantMulti)
	}

	// Block selection (Notion-style) extracts whole selected blocks cleanly.
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		editor.View(c, ed, editor.Options{Width: w, Theme: c.Theme()})
	}, 800, 600)
	tt.Frame()
	ed.SetSelection(0, 0)
	ed.SelectBlocks(ed.Doc.Blocks[0].ID, ed.Doc.Blocks[1].ID)
	gotBlocks := ed.SelectedText()
	wantBlocks := "Hello bold world\n\nSecond paragraph"
	if gotBlocks != wantBlocks {
		t.Fatalf("block selection SelectedText() = %q; want %q", gotBlocks, wantBlocks)
	}
}

func TestAssistantShortcutsContextMenuAndCallback(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("润色后的内容如下。"),
		reply("改写后的表达。"),
	}}
	a, tt := qaApp(t, model)
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, "这是一段需要润色的测试文本。\n\n第二段内容。")
	a.doc.ed.SetSelection(0, 0)
	tt.Frame()

	// Verify editorOptionsFor wires OnAskAssistant.
	opts := a.editorOptionsFor(nil, 800, false, a.doc)
	if opts.OnAskAssistant == nil {
		t.Fatal("editorOptionsFor.OnAskAssistant is nil")
	}

	// 1. Collapsed selection: right-click shows single "向助手提问…" item (no "交给助手" submenu).
	edR, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface 文档")
	}
	rect, _, ok := a.doc.ed.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	if !ok {
		t.Fatal("missing caret bounds")
	}
	tt.RightClickAt(edR.X+rect.X+4, edR.Y+rect.Y+rect.H/2)
	if _, hasSub := tt.Access("交给助手"); hasSub {
		t.Fatal("expected no 交给助手 submenu when selection is empty")
	}
	if err := tt.Click("向助手提问…"); err != nil {
		t.Fatalf("click 向助手提问…: %v", err)
	}
	tt.Frame()
	if !a.qa.open {
		t.Fatal("expected 向助手提问… to open assistant panel")
	}
	if len(model.reqs) != 0 {
		t.Fatalf("expected 向助手提问… not to auto-send, got %d requests", len(model.reqs))
	}

	// Close panel before testing selection submenu.
	a.qa.open = false
	tt.Frame()

	// 2. Non-empty selection: right-click shows "交给助手" submenu with all 5 items.
	selText := "需要润色的测试文本"
	selStart := ui.UTF16Len("这是一段")
	selEnd := selStart + ui.UTF16Len(selText)
	a.doc.ed.SetSelection(selStart, selEnd)
	tt.Frame()
	if got := a.doc.ed.SelectedText(); got != selText {
		t.Fatalf("SelectedText() = %q; want %q", got, selText)
	}
	edR, ok = tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface 文档")
	}
	selRect, _, ok := a.doc.ed.BoundsForRange(ui.TextInputRange{Start: selStart, End: selStart})
	if !ok {
		t.Fatal("missing selection bounds")
	}
	tt.RightClickAt(edR.X+selRect.X+4, edR.Y+selRect.Y+selRect.H/2)
	if err := tt.Click("交给助手"); err != nil {
		t.Fatalf("open 交给助手 submenu: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"润色选区", "改写表达", "翻译选区", "总结选区", "向助手提问…"} {
		if _, ok := tt.Access(want); !ok {
			t.Fatalf("交给助手 submenu missing %q", want)
		}
	}
	if err := tt.Click("润色选区"); err != nil {
		t.Fatalf("click 润色选区: %v", err)
	}
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !a.qa.open {
		t.Fatal("expected 润色选区 to open assistant panel")
	}
	if len(model.reqs) != 1 {
		t.Fatalf("expected 1 model request after 润色选区, got %d", len(model.reqs))
	}
	if !strings.Contains(model.reqs[0].System, selText) {
		t.Fatalf("expected selected text %q in system prompt, got:\n%s", selText, model.reqs[0].System)
	}

	// 3. Direct callback wiring check for rewrite action.
	opts.OnAskAssistant("rewrite", selText)
	tt.Frame()
	tt.Advance(2 * time.Second)
	if len(model.reqs) != 2 {
		t.Fatalf("expected 2 model requests after rewrite callback, got %d", len(model.reqs))
	}
}

func TestAssistantShortcutsCommandPalette(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("文档总结完成。"),
		reply("选区润色完成。"),
		reply("待办整理完成。"),
	}}
	a, tt := qaApp(t, model)
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, "项目规划正文内容。")
	a.doc.ed.SetSelection(0, 0)
	tt.Frame()

	findInPalette := func(query, wantTitle string) bool {
		a.openPalette()
		a.palette.query = query
		for _, act := range a.results() {
			if act.title == wantTitle {
				return true
			}
		}
		return false
	}
	runInPalette := func(query, wantTitle string) {
		t.Helper()
		a.openPalette()
		a.palette.query = query
		for _, act := range a.results() {
			if act.title == wantTitle {
				a.runPaletteAction(act)
				return
			}
		}
		t.Fatalf("command %q not found for query %q", wantTitle, query)
	}

	// Legacy search keywords ("问答", "ask", "ai") still match "打开助手".
	for _, kw := range []string{"问答", "ask", "ai", "打开助手"} {
		if !findInPalette(kw, "打开助手") {
			t.Fatalf("query %q did not match 打开助手", kw)
		}
	}

	// 1. Open and close Assistant via Command Palette.
	runInPalette("ask", "打开助手")
	tt.Frame()
	if !a.qa.open {
		t.Fatal("打开助手 did not open assistant panel")
	}
	if !findInPalette("问答", "关闭助手") {
		t.Fatal("expected 关闭助手 when assistant panel is open")
	}
	runInPalette("关闭助手", "关闭助手")
	tt.Frame()
	if a.qa.open {
		t.Fatal("关闭助手 did not close assistant panel")
	}

	// 2. Toggle Assistant / Q&A-only mode.
	if a.qaMode() != agent.ModeAssistant {
		t.Fatalf("initial qaMode() = %q; want %q", a.qaMode(), agent.ModeAssistant)
	}
	runInPalette("切换助手", "切换助手 / 仅问答模式")
	tt.Frame()
	if a.qaMode() != agent.ModeAsk {
		t.Fatalf("after toggle qaMode() = %q; want %q", a.qaMode(), agent.ModeAsk)
	}
	runInPalette("仅问答", "切换助手 / 仅问答模式")
	tt.Frame()
	if a.qaMode() != agent.ModeAssistant {
		t.Fatalf("after second toggle qaMode() = %q; want %q", a.qaMode(), agent.ModeAssistant)
	}

	// 3. Summarize current document.
	runInPalette("总结当前文档", "让助手总结当前文档")
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !a.qa.open || len(model.reqs) != 1 {
		t.Fatalf("summarize command: open=%v reqs=%d; want open=true reqs=1", a.qa.open, len(model.reqs))
	}

	// 4. Polish selection with empty selection prompts gracefully without sending.
	a.doc.ed.SetSelection(0, 0)
	runInPalette("润色当前选区", "让助手润色当前选区")
	tt.Frame()
	if len(model.reqs) != 1 {
		t.Fatalf("polish without selection sent unexpected request: %d", len(model.reqs))
	}

	// 5. Polish selection with non-empty selection dispatches request.
	a.doc.ed.SetSelection(0, ui.UTF16Len("项目规划正文"))
	runInPalette("润色当前选区", "让助手润色当前选区")
	tt.Frame()
	tt.Advance(2 * time.Second)
	if len(model.reqs) != 2 {
		t.Fatalf("polish with selection: reqs=%d; want 2", len(model.reqs))
	}
	if !strings.Contains(model.reqs[1].System, "项目规划正文") {
		t.Fatalf("expected selection in polish request system prompt, got:\n%s", model.reqs[1].System)
	}

	// 6. Organize space tasks.
	runInPalette("整理空间待办", "让助手整理空间待办")
	tt.Frame()
	tt.Advance(2 * time.Second)
	if len(model.reqs) != 3 {
		t.Fatalf("organize tasks: reqs=%d; want 3", len(model.reqs))
	}
}
