package editor

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/ui"
)

func TestGlassContextMenuQuickFormatSwatchesBookmarkAndInsert(t *testing.T) {
	marks := map[string]string{}
	e := New("Hello world\n\nSecond paragraph")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width:       w,
			Theme:       c.Theme(),
			Bookmarks:   marks,
			BookmarkKey: "Ctrl+D",
			ToggleBookmark: func(id string) {
				if _, ok := marks[id]; ok {
					delete(marks, id)
				} else {
					marks[id] = ""
				}
			},
		})
	}, 960, 680)
	focus(e, tt)

	start := ui.UTF16Len("Hello ")
	end := ui.UTF16Len("Hello world")
	e.SetSelection(start, end)
	tt.Frame()
	rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: start, End: start})
	if !ok {
		t.Fatal("missing bounds for selection")
	}

	// Quick format strip applies bold and closes the menu.
	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	if !e.ctxMenuOpen {
		t.Fatal("expected glass context menu to open on right click")
	}
	if err := tt.Click("加粗"); err != nil {
		t.Fatalf("click 加粗: %v", err)
	}
	tt.Frame()
	if e.ctxMenuOpen {
		t.Fatal("expected context menu to close after clicking 加粗")
	}
	if len(e.Doc.Blocks[0].Runs) < 2 || !e.Doc.Blocks[0].Runs[1].Style.Bold {
		t.Fatalf("expected bold run, got %+v", e.Doc.Blocks[0].Runs)
	}

	// Inline circular block background swatches stay open (KeepOpen) for live switching.
	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	if err := tt.Click("块背景色：深紫"); err != nil {
		t.Fatalf("click 块背景色：深紫: %v", err)
	}
	tt.Frame()
	if got := e.Doc.Blocks[0].Background; got != "purple" {
		t.Fatalf("block 0 background = %q; want purple", got)
	}
	if !e.ctxMenuOpen {
		t.Fatal("expected swatch click to keep glass context menu open")
	}
	if err := tt.Click("块背景色：深蓝"); err != nil {
		t.Fatalf("click 块背景色：深蓝: %v", err)
	}
	tt.Frame()
	if got := e.Doc.Blocks[0].Background; got != "blue" {
		t.Fatalf("block 0 background after switch = %q; want blue", got)
	}
	if err := tt.Click("清除背景"); err != nil {
		t.Fatalf("click 清除背景: %v", err)
	}
	tt.Frame()
	if got := e.Doc.Blocks[0].Background; got != "" {
		t.Fatalf("block 0 background after clear = %q; want empty", got)
	}

	// Toggle bookmark from the context menu.
	if err := tt.Click("添加书签"); err != nil {
		t.Fatalf("click 添加书签: %v", err)
	}
	tt.Frame()
	if _, marked := marks[e.Doc.Blocks[0].ID]; !marked {
		t.Fatal("expected block 0 to be bookmarked")
	}

	// Reopening shows 移除书签, and hovering/clicking 插入元素 reveals the submenu.
	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	if _, ok := tt.Access("移除书签"); !ok {
		t.Fatal("expected 移除书签 when block is already bookmarked")
	}
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"表格", "代码块", "公式", "高亮块", "引用", "分隔线"} {
		if _, ok := tt.Access(want); !ok {
			t.Fatalf("insert submenu missing %q", want)
		}
	}
	if err := tt.Click("表格"); err != nil {
		t.Fatalf("click 表格 in insert submenu: %v", err)
	}
	tt.Frame()
	foundTable := false
	for _, b := range e.Doc.Blocks {
		if b.Kind == "table" {
			foundTable = true
			break
		}
	}
	if !foundTable {
		t.Fatalf("expected table inserted from context submenu, blocks=%d", len(e.Doc.Blocks))
	}

	// Multi-block selection updates every selected block via inline circular swatch.
	e.SelectBlocks(e.Doc.Blocks[0].ID, e.Doc.Blocks[len(e.Doc.Blocks)-1].ID)
	tt.Frame()
	tt.RightClickAt(rect.X+4, rect.Y+rect.H/2)
	if err := tt.Click("块背景色：深绿"); err != nil {
		t.Fatalf("multi-block swatch click: %v", err)
	}
	tt.Frame()
	if got := e.Doc.Blocks[0].Background; got != "green" {
		t.Fatalf("multi-block[0] background = %q; want green", got)
	}
	if got := e.Doc.Blocks[len(e.Doc.Blocks)-1].Background; got != "green" {
		t.Fatalf("multi-block[last] background = %q; want green", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.ctxMenuOpen {
		t.Fatal("expected Escape to close glass context menu")
	}
}

func TestGlassContextMenuQARegressions(t *testing.T) {
	// P1-1: Copying rich formatted text inside ArcMD and choosing "粘贴为纯文本"
	// pastes clean plain text without Markdown syntax markers (** / * / []()).
	e, tt := newTester("含 **加粗文字**、*斜体文字* 与 [一个链接](https://example.com)\n\n目标行")
	focus(e, tt)

	firstLeaf := e.Engine.LeafAtIndex(0)
	e.SetSelection(firstLeaf.Start, firstLeaf.End)
	tt.Frame()
	r0, _, ok := e.BoundsForRange(ui.TextInputRange{Start: firstLeaf.Start + 2, End: firstLeaf.Start + 2})
	if !ok {
		t.Fatal("missing bounds for first paragraph")
	}
	tt.RightClickAt(r0.X+4, r0.Y+r0.H/2)
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click 复制: %v", err)
	}

	secondLeaf := e.Engine.LeafAtIndex(1)
	e.SetSelection(secondLeaf.End, secondLeaf.End)
	tt.Frame()
	r1, _, ok := e.BoundsForRange(ui.TextInputRange{Start: secondLeaf.End, End: secondLeaf.End})
	if !ok {
		t.Fatal("missing bounds for second paragraph")
	}
	tt.RightClickAt(r1.X+2, r1.Y+r1.H/2)
	if err := tt.Click("粘贴为纯文本"); err != nil {
		t.Fatalf("click 粘贴为纯文本: %v", err)
	}
	wantPlain := "目标行含 加粗文字、斜体文字 与 一个链接"
	if got := e.Doc.Blocks[1].Text(); got != wantPlain {
		t.Fatalf("paste plain from in-app rich copy = %q; want %q", got, wantPlain)
	}
	for _, run := range e.Doc.Blocks[1].Runs {
		if run.Style.Bold || run.Style.Italic || run.Style.Link != "" {
			t.Fatalf("paste plain should not carry rich styles: %+v", e.Doc.Blocks[1].Runs)
		}
	}

	// P2-1 & P2-3: Submenu leaves a visible ~4 DIP gap when opening right AND
	// when flipping left near the right window edge, and omits ambiguous ">" hint.
	tt.RightClickAt(220, 120)
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu (right): %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.HasText(">") {
		t.Fatalf("insert submenu should not render ambiguous '>' hint text; texts=%q", tt.Texts())
	}
	triggerR, ok1 := tt.Find("插入元素")
	tableR, ok2 := tt.Find("表格")
	if !ok1 || !ok2 {
		t.Fatalf("missing submenu rects: trigger=%v table=%v", ok1, ok2)
	}
	// Main panel right edge is trigger right edge + 6px padding + 1px border;
	// submenu panel left edge is table item left edge - 6px padding - 1px border.
	mainRight := triggerR.X + triggerR.W + 7
	subLeft := tableR.X - 7
	if gap := subLeft - mainRight; gap < 3 || gap > 5 {
		t.Fatalf("right-opening submenu gap = %.2f DIP (mainRight=%.1f subLeft=%.1f); want ~4 DIP", gap, mainRight, subLeft)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Near right window edge (width=900): submenu flips to the left with ~4 DIP gap too.
	tt.RightClickAt(600, 120)
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu (left flip): %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	triggerL, ok1 := tt.Find("插入元素")
	tableL, ok2 := tt.Find("表格")
	if !ok1 || !ok2 {
		t.Fatalf("missing flipped submenu rects: trigger=%v table=%v", ok1, ok2)
	}
	mainLeft := triggerL.X - 7
	subRight := tableL.X + tableL.W + 7
	if gap := mainLeft - subRight; gap < 3 || gap > 5 {
		t.Fatalf("left-flipped submenu gap = %.2f DIP (subRight=%.1f mainLeft=%.1f); want ~4 DIP", gap, subRight, mainLeft)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// P2-2: Inside a code block, hide the quick-formatting strip (and color dots)
	// while keeping clipboard & insert actions available.
	ce, ctt := newTester("```go\nfunc main() {}\n```")
	focus(ce, ctt)
	codeStart := ui.UTF16Len("func ")
	codeEnd := ui.UTF16Len("func main")
	ce.SetSelection(codeStart, codeEnd)
	ctt.Frame()
	if _, found := ctt.Access("加粗"); found {
		t.Fatal("code block selection should not show floating selection bar")
	}
	cr, _, ok := ce.BoundsForRange(ui.TextInputRange{Start: codeStart, End: codeStart})
	if !ok {
		t.Fatal("missing bounds inside code block")
	}
	ctt.RightClickAt(cr.X+4, cr.Y+cr.H/2)
	for _, hidden := range []string{"加粗", "斜体", "下划线", "删除线", "行内代码", "添加链接", "清除样式", "清除背景"} {
		if _, found := ctt.Access(hidden); found {
			t.Fatalf("code block context menu should hide %q", hidden)
		}
	}
	for _, shown := range []string{"剪切", "复制", "复制为纯文本", "粘贴", "粘贴为纯文本", "插入元素", "全选"} {
		if _, found := ctt.Access(shown); !found {
			t.Fatalf("code block context menu missing %q", shown)
		}
	}
}

func TestWhiteboardInlineTextRightClickStaysOpen(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			scene := whiteboard.NewScene()
			box := whiteboard.NewElement(whiteboard.KindRectangle, 220, 180, 220, 100)
			box.Text = "Hello board"
			scene.Elements = append(scene.Elements, box)

			board := NewBoard(scene)
			tt := ui.NewTester(func(c *ui.Context) {
				BoardView(c, board, BoardOptions{Theme: c.Theme()})
			}, 960, 640)
			if dark {
				tt.SetDark(true)
			}
			board.RequestFocus = true
			tt.Frame()
			tt.Frame()

			board.startTextEdit(box)
			tt.Frame()
			tt.Frame()
			if board.editingID != box.ID {
				t.Fatalf("expected inline text edit to be active for %q, got %q", box.ID, board.editingID)
			}

			// Right-click inside the inline TextArea: must keep editing open and show the glass edit menu.
			cx, cy := whiteboard.ElementBounds(box).Center()
			sx, sy := board.sceneToScreen(board.lastRect, cx, cy)
			tt.RightClickAt(sx, sy)
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if board.editingID != box.ID {
				t.Fatalf("right-clicking whiteboard inline TextArea prematurely exited editing (dark=%v)", dark)
			}
			selectAllR, ok := tt.Find("全选")
			if !ok {
				selectAllR, ok = tt.Find("Select All")
			}
			if !ok {
				t.Fatalf("expected Liquid Glass edit menu on whiteboard inline TextArea; texts=%q", tt.Texts())
			}

			// Clicking 全选 closes the menu, returns focus to the TextArea, and keeps editing active.
			tt.ClickAt(selectAllR.X+selectAllR.W/2, selectAllR.Y+selectAllR.H/2)
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if board.editingID != box.ID {
				t.Fatalf("clicking 全选 inside whiteboard TextArea menu exited editing")
			}

			// Re-open edit menu and press Escape once: must close ONLY the menu, keeping editing active.
			tt.RightClickAt(sx, sy)
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if !tt.HasText("全选") && !tt.HasText("Select All") {
				t.Fatalf("whiteboard edit menu did not reopen; texts=%q", tt.Texts())
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if board.editingID != box.ID {
				t.Fatalf("first Escape closed whiteboard inline text edit instead of only closing the edit menu")
			}
			if tt.HasText("全选") || tt.HasText("Select All") {
				t.Fatal("Escape did not close the whiteboard TextArea edit menu")
			}

			// Clicking outside commits and exits inline text editing cleanly.
			tt.ClickAt(40, 40)
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if board.editingID != "" {
				t.Fatalf("clicking outside did not commit whiteboard inline text edit (editingID=%q)", board.editingID)
			}
		})
	}
}

func TestGlassContextMenuRightClickDuringIMEComposition(t *testing.T) {
	e, tt := newTester("Hello")
	focus(e, tt)

	end := e.Len()
	e.SetSelection(end, end)
	e.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
	tt.Frame()

	if _, marked := e.MarkedRange(); !marked {
		t.Fatal("expected active marked text before right-click")
	}

	r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: end, End: end})
	if !ok {
		t.Fatal("missing bounds for composing range")
	}

	tt.RightClickAt(r.X+4, r.Y+r.H/2)
	if _, marked := e.MarkedRange(); marked {
		t.Fatal("expected marked text to be cleared once context menu opened")
	}
	if !e.ctxMenuOpen {
		t.Fatal("expected glass context menu to be open")
	}
	if _, found := tt.Access("粘贴为纯文本"); !found {
		t.Fatalf("expected glass context menu items after right-click; texts=%q", tt.Texts())
	}
	if got := e.Doc.Blocks[0].Text(); got != "Hellonihao" {
		t.Fatalf("document text after IME right-click = %q; want %q", got, "Hellonihao")
	}

	// Escape closes the menu and restores active IME text input on the editor.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.ctxMenuOpen {
		t.Fatal("expected Escape to close context menu")
	}
	active, noIME := tt.TextInputActive()
	if !active || noIME {
		t.Fatalf("after Escape: TextInputActive = (%v, %v); want (true, false)", active, noIME)
	}
}

func TestPastePlainFromRichCopyHandlesInlineImagesTablesAndAtomicBlocks(t *testing.T) {
	// 1. Inline image alt expansion without leaking \uFFFC placeholder.
	e, tt := newTester("Status ![PASS](badge.png) end\n\nTarget:")
	focus(e, tt)
	firstLeaf := e.Engine.LeafAtIndex(0)
	e.SetSelection(firstLeaf.Start, firstLeaf.End)
	tt.Frame()
	e.command("copy", tt.Clipboard, tt.SetClipboard)

	targetLeaf := e.Engine.LeafAtIndex(1)
	e.SetSelection(targetLeaf.End, targetLeaf.End)
	e.command("pasteAndMatchStyle", tt.Clipboard, tt.SetClipboard)
	got := e.Doc.Blocks[1].Text()
	if strings.Contains(got, document.InlineImagePlaceholder) {
		t.Fatalf("paste plain leaked inline image placeholder: %q", got)
	}
	if want := "Target:Status PASS end"; got != want {
		t.Fatalf("paste plain with inline image = %q; want %q", got, want)
	}

	// 2. Table rich copy + paste as plain text preserves tab-separated rows inside a code block.
	te, ttt := newTester("| ColA | ColB |\n| --- | --- |\n| 1 | 2 |\n\n```txt\n\n```")
	focus(te, ttt)
	te.SelectBlocks(te.Doc.Blocks[0].ID, te.Doc.Blocks[0].ID)
	te.command("copy", ttt.Clipboard, ttt.SetClipboard)
	codeLeaf, ok := te.Engine.LeafByID(te.Doc.Blocks[1].ID)
	if !ok {
		t.Fatal("missing code leaf")
	}
	te.clearBlocks()
	te.SetSelection(codeLeaf.Start, codeLeaf.Start)
	te.command("pasteAndMatchStyle", ttt.Clipboard, ttt.SetClipboard)
	if gotTable, wantTable := te.Doc.Blocks[1].Text(), "ColA\tColB\n1\t2"; gotTable != wantTable {
		t.Fatalf("paste plain table into code = %q; want %q", gotTable, wantTable)
	}

	// 3. Atomic blocks (rule + embedded DB view + Excalidraw board) strip raw markup/JSON.
	dbEmbed := FormatDatabaseEmbed(DatabaseEmbedSpec{Target: "tasks.db.md"}, "")
	ae, att := newTester("---\n\n" + dbEmbed + "\n\n```excalidraw\n{\"type\":\"excalidraw\"}\n```\n\nKeep")
	focus(ae, att)
	ae.SelectBlocks(ae.Doc.Blocks[0].ID, ae.Doc.Blocks[2].ID)
	ae.command("copy", att.Clipboard, att.SetClipboard)
	keepLeaf, ok := ae.Engine.LeafByID(ae.Doc.Blocks[len(ae.Doc.Blocks)-1].ID)
	if !ok {
		t.Fatal("missing keep leaf")
	}
	ae.clearBlocks()
	ae.SetSelection(keepLeaf.End, keepLeaf.End)
	ae.command("pasteAndMatchStyle", att.Clipboard, att.SetClipboard)
	if gotKeep := ae.Doc.Blocks[len(ae.Doc.Blocks)-1].Text(); gotKeep != "Keep" {
		t.Fatalf("paste plain atomic blocks = %q; want %q", gotKeep, "Keep")
	}
}

func TestRightClickFoldedCodeCardDoesNotUnfold(t *testing.T) {
	e, tt := newTester("Intro paragraph\n\n```go\npackage main\nfunc main() {}\n```")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)

	codeID := e.Doc.Blocks[1].ID
	e.ToggleCodeFold(codeID)
	e.SetSelection(0, 0)
	tt.Frame()
	if !e.IsCodeFolded(codeID) {
		t.Fatal("expected code card to start folded")
	}

	codeLeaf, ok := e.Engine.LeafByID(codeID)
	if !ok {
		t.Fatal("missing code leaf")
	}
	r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: codeLeaf.Start, End: codeLeaf.Start})
	if !ok {
		t.Fatal("missing folded code card bounds")
	}

	tt.RightClickAt(r.X+24, r.Y+8)
	tt.Frame()
	if !e.ctxMenuOpen {
		t.Fatal("expected glass context menu to open on folded code card")
	}
	if !e.IsCodeFolded(codeID) {
		t.Fatal("right-clicking folded code card unexpectedly unfolded it")
	}
}

func TestRightClickDisplayMathPreviewDoesNotOpenSource(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no writing surface")
	}
	r := e.rows[1]
	x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8
	nextY, rev := e.rows[2].rect.Y, e.Revision()
	checkPreview := func(stage string) {
		t.Helper()
		if !e.rows[1].mathHidden || e.rows[1].mathPanel != 0 || e.rows[2].rect.Y != nextY || e.Revision() != rev {
			t.Fatalf("%s expanded the preview, reflowed the page, or edited the document", stage)
		}
	}
	tt.PressButton(1, x, y)
	checkPreview("right button down")
	tt.ReleaseButton(1, x, y)
	if !e.ctxMenuOpen {
		t.Fatal("expected the normal context menu")
	}
	checkPreview("context menu open")
	if copyItem, ok := tt.Access("复制"); !ok || !copyItem.Disabled {
		t.Fatal("right-clicking the preview should not select the whole formula for copying")
	}
	if pasteItem, ok := tt.Access("粘贴"); !ok || pasteItem.Disabled {
		t.Fatal("expected the normal paste command")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	checkPreview("context menu dismissed")
	tt.Advance(time.Second)
	tt.ClickAt(x, y)
	checkPreview("first left click")
	tt.ClickAt(x, y)
	if e.rows[1].mathHidden {
		t.Fatal("second left click did not open the source")
	}
}

func TestRightClickDisplayMathSourceKeepsTextSelection(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	r := e.rows[1]
	const selected = `\int`
	e.SetSelection(r.leaf.Start, r.leaf.Start+len(selected))
	tt.Frame()
	r = e.rows[1]
	if r.mathHidden {
		t.Fatal("expected the source to be open")
	}
	bounds, _ := tt.Find("文档")
	at := r.layout.Caret(1)
	tt.RightClickAt(bounds.X+r.x+at.X, bounds.Y+r.y+at.Y+at.H/2)
	tt.Frame()
	if !e.ctxMenuOpen || e.rows[1].mathHidden {
		t.Fatal("context menu closed the source")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != selected {
		t.Fatalf("copied %q, want just the text selection %q", got, selected)
	}
	r = e.rows[1]
	end := r.layout.Caret(len(integralSource))
	x, y := bounds.X+r.x+end.X, bounds.Y+r.y+end.Y+end.H/2
	tt.ClickAt(x, y)
	tt.SetClipboard("+1")
	tt.RightClickAt(x, y)
	if err := tt.Click("粘贴"); err != nil {
		t.Fatal(err)
	}
	if len(e.Doc.Blocks) != 3 || e.Doc.Blocks[1].Text() != integralSource+"+1" {
		t.Fatalf("paste should append to the source, got %q", e.Text())
	}
}

func TestContextMenuMultiBlockReadOnlyBookmarksAndSetReadOnly(t *testing.T) {
	marks := map[string]string{}
	e := New("First block\n\nSecond block\n\nThird block")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width:       w,
			Theme:       c.Theme(),
			Bookmarks:   marks,
			BookmarkKey: "Ctrl+D",
			ToggleBookmark: func(id string) {
				if _, ok := marks[id]; ok {
					delete(marks, id)
				} else {
					marks[id] = ""
				}
			},
		})
	}, 960, 680)
	focus(e, tt)

	// Place caret on block 2, then select blocks 0..1:
	// - Quick inline formatting strip must be hidden (not mutating stale caret).
	// - Bookmark must target blocks[0], not the stale caret on block 2.
	// - Insert submenu must clear multi-block selection and insert after blocks[1].
	thirdLeaf, _ := e.Engine.LeafByID(e.Doc.Blocks[2].ID)
	e.SetSelection(thirdLeaf.Start, thirdLeaf.Start)
	firstID, secondID := e.Doc.Blocks[0].ID, e.Doc.Blocks[1].ID
	e.SelectBlocks(firstID, secondID)
	tt.Frame()

	r0, _, ok := e.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	if !ok {
		t.Fatal("missing bounds for first block")
	}
	tt.RightClickAt(r0.X+8, r0.Y+r0.H/2)
	for _, hidden := range []string{"加粗", "斜体", "添加链接", "清除样式"} {
		if _, found := tt.Access(hidden); found {
			t.Fatalf("multi-block context menu should hide %q", hidden)
		}
	}
	if err := tt.Click("添加书签"); err != nil {
		t.Fatalf("click 添加书签 on multi-block selection: %v", err)
	}
	tt.Frame()
	if _, marked := marks[firstID]; !marked {
		t.Fatalf("expected multi-block bookmark to mark first selected block %q, marks=%v", firstID, marks)
	}

	tt.RightClickAt(r0.X+8, r0.Y+r0.H/2)
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("分隔线"); err != nil {
		t.Fatalf("click 分隔线: %v", err)
	}
	tt.Frame()
	if len(e.BlockSelection()) != 0 {
		t.Fatalf("expected multi-block selection cleared after insert, got %v", e.BlockSelection())
	}
	if len(e.Doc.Blocks) != 4 || e.Doc.Blocks[2].Kind != "rule" {
		t.Fatalf("expected rule inserted at index 2 after second selected block, got kinds=[%s,%s,%s,%s]",
			e.Doc.Blocks[0].Kind, e.Doc.Blocks[1].Kind, e.Doc.Blocks[2].Kind, e.Doc.Blocks[3].Kind)
	}

	// SetReadOnly(true) closes an open context menu immediately, and read-only
	// context menu still exposes bookmark toggling for locked documents.
	tt.RightClickAt(r0.X+8, r0.Y+r0.H/2)
	if !e.ctxMenuOpen {
		t.Fatal("expected context menu open before SetReadOnly")
	}
	e.SetReadOnly(true)
	if e.ctxMenuOpen {
		t.Fatal("SetReadOnly(true) did not close ctxMenuOpen")
	}
	e.SetSelection(0, 0)
	tt.Frame()
	tt.RightClickAt(r0.X+8, r0.Y+r0.H/2)
	if _, found := tt.Access("移除书签"); !found {
		t.Fatalf("expected read-only context menu to keep bookmark toggle; texts=%q", tt.Texts())
	}
	if err := tt.Click("移除书签"); err != nil {
		t.Fatalf("click 移除书签 in read-only mode: %v", err)
	}
	tt.Frame()
	if _, marked := marks[firstID]; marked {
		t.Fatal("expected read-only bookmark toggle to remove bookmark")
	}
}

func TestFrontmatterInlineEditorGlassMenuAndSubmenuReduceMotionFlip(t *testing.T) {
	// 1. YAML frontmatter editor right-click keeps editing open on first Escape.
	e, tt := newTester("---\ntitle: Glass\n---\n\nBody text")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	e.startFrontmatterEdit()
	tt.Frame()
	tt.Frame()
	if !e.header.fmEditing {
		t.Fatal("expected frontmatter editing active")
	}
	fmR, ok := tt.Find("元数据编辑器")
	if !ok {
		t.Fatalf("missing 元数据编辑器 bounds; texts=%q", tt.Texts())
	}
	tt.RightClickAt(fmR.X+24, fmR.Y+18)
	tt.Frame()
	if !e.header.fmEditing {
		t.Fatal("right-click inside frontmatter editor exited editing")
	}
	if !tt.HasText("全选") && !tt.HasText("Select All") {
		t.Fatalf("expected glass edit menu on frontmatter editor; texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !e.header.fmEditing {
		t.Fatal("first Escape closed frontmatter editor instead of only closing the edit menu")
	}

	// 2. PopoverMenu submenu near right edge settles without overlapping parent under ReduceMotion.
	ptt := ui.NewTester(func(c *ui.Context) {
		box := ui.Box(c.Key("right-edge-target")).Absolute().Left(760).Top(80).Size(120, 40).Label("右缘触发")
		box.PopoverMenu(func(m *ui.Menu) {
			GlassSubmenuItem(m, iconTable, "子菜单触发", func(sub *ui.Menu) {
				GlassMenuItem(sub, iconCopy, "子菜单操作项")
			})
			GlassDangerMenuItem(m, iconTrash, "危险删除")
		}, GlassPopoverMenuOptions(c.Theme(), Page{}))
	}, 900, 600)
	ptt.SetPreferences(ui.Preferences{ReduceMotion: true})
	ptt.Frame()
	ptt.RightClickAt(820, 100)
	ptt.Frame()
	trigR, ok := ptt.Find("子菜单触发")
	if !ok {
		t.Fatalf("missing 子菜单触发; texts=%q", ptt.Texts())
	}
	ptt.Move(trigR.X+trigR.W/2, trigR.Y+trigR.H/2)
	ptt.Frame()
	ptt.Frame()
	subItemR, ok := ptt.Find("子菜单操作项")
	if !ok {
		t.Fatalf("missing 子菜单操作项; texts=%q", ptt.Texts())
	}
	mainLeft := trigR.X - 7
	subRight := subItemR.X + subItemR.W + 7
	if gap := mainLeft - subRight; gap < 2.5 || gap > 5.5 {
		t.Fatalf("ReduceMotion left-flipped PopoverMenu submenu gap = %.2f DIP (subRight=%.1f mainLeft=%.1f); want ~4 DIP", gap, subRight, mainLeft)
	}

	// 3. Concurrent danger tracker safety under -race (construct Testers
	// sequentially since ui.NewTester initializes MyGo package-level frameStats).
	testers := make([]*ui.Tester, 4)
	for i := range testers {
		testers[i] = ui.NewTester(func(c *ui.Context) {
			b := ui.Box(c.Key("t")).Size(80, 30)
			b.PopoverMenu(func(m *ui.Menu) {
				GlassSubmenuItem(m, iconPlus, "More", func(sub *ui.Menu) {
					GlassDangerMenuItem(sub, iconTrash, "Delete")
				})
			}, GlassPopoverMenuOptions(c.Theme(), Page{}))
		}, 400, 300)
	}
	var wg sync.WaitGroup
	for _, gtt := range testers {
		wg.Add(1)
		go func(gtt *ui.Tester) {
			defer wg.Done()
			gtt.RightClickAt(20, 15)
			gtt.Frame()
		}(gtt)
	}
	wg.Wait()
}

func TestSelectionBarDropdownMenusStayOpenAndRestoreFocus(t *testing.T) {
	e := New("asdfasdf\n\nasdfa")
	extQuery := ""
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		ui.TextInput(c.Key("ext-input"), &extQuery).Absolute().Left(8).Top(8).Width(120).Label("外部输入框")
		View(c, e, Options{Width: w, Theme: c.Theme()})
	}, 960, 680)
	focus(e, tt)

	leaves := e.Doc.Leaves()
	if len(leaves) < 2 {
		t.Fatalf("expected 2 leaves, got %d", len(leaves))
	}
	start := leaves[1].Start + 2
	end := leaves[1].End
	e.SetSelection(start, end)
	tt.Frame()

	if _, ok := tt.Access("转换为"); !ok {
		t.Fatal("expected selection bar 转换为 button to be visible")
	}
	if _, ok := tt.Access("对齐方式"); !ok {
		t.Fatal("expected selection bar 对齐方式 button to be visible")
	}

	// 1. Clicking 转换为 keeps the dropdown open across frames and applies block type.
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("click 转换为: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("二级标题") {
		t.Fatalf("转换为 dropdown flashed closed after click; texts=%q", tt.Texts())
	}
	if err := tt.Click("二级标题"); err != nil {
		t.Fatalf("choose 二级标题: %v", err)
	}
	tt.Frame()
	if b := e.Doc.Blocks[len(e.Doc.Blocks)-1]; b.Kind != "heading" || b.Level != 2 {
		t.Fatalf("expected heading level 2, got kind=%q level=%d", b.Kind, b.Level)
	}
	if !e.Focused() {
		t.Fatal("expected editor surface to regain focus after choosing from 转换为")
	}

	// 2. Clicking 对齐方式 keeps the dropdown open across frames and applies alignment.
	if err := tt.Click("对齐方式"); err != nil {
		t.Fatalf("click 对齐方式: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("居中对齐") {
		t.Fatalf("对齐方式 dropdown flashed closed after click; texts=%q", tt.Texts())
	}
	if err := tt.Click("居中对齐"); err != nil {
		t.Fatalf("choose 居中对齐: %v", err)
	}
	tt.Frame()
	if b := e.Doc.Blocks[len(e.Doc.Blocks)-1]; b.Align != "center" {
		t.Fatalf("expected align=center, got %q", b.Align)
	}
	if !e.Focused() {
		t.Fatal("expected editor surface to regain focus after choosing from 对齐方式")
	}

	// 3. Switching directly from 转换为 to 对齐方式, then dismissing with Escape.
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("reopen 转换为: %v", err)
	}
	tt.Frame()
	if !tt.HasText("二级标题") {
		t.Fatal("expected 转换为 menu open")
	}
	if err := tt.Click("对齐方式"); err != nil {
		t.Fatalf("switch to 对齐方式: %v", err)
	}
	tt.Frame()
	if !tt.HasText("右对齐") {
		t.Fatalf("expected 对齐方式 menu open after direct switch; texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("右对齐") {
		t.Fatal("expected Escape to close 对齐方式 menu")
	}
	if !e.Focused() {
		t.Fatal("expected editor surface to regain focus after Escape")
	}
	if _, ok := tt.Access("转换为"); !ok {
		t.Fatal("expected selection bar to stay visible after Escape closes dropdown")
	}

	// 4. Toggling closed by clicking 转换为 again keeps selection bar and restores focus.
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("open 转换为 to toggle: %v", err)
	}
	tt.Frame()
	if !tt.HasText("二级标题") {
		t.Fatal("expected 转换为 menu open before toggle close")
	}
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("click 转换为 again to close: %v", err)
	}
	tt.Frame()
	if tt.HasText("二级标题") {
		t.Fatal("expected second click on 转换为 to close menu")
	}
	if !e.Focused() {
		t.Fatal("expected editor surface to regain focus after toggling 转换为 closed")
	}

	// 5. Clicking another selection-bar button (加粗) while 转换为 is open closes menu and formats text.
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("open 转换为 before clicking 加粗: %v", err)
	}
	tt.Frame()
	if err := tt.Click("加粗"); err != nil {
		t.Fatalf("click 加粗 while 转换为 open: %v", err)
	}
	tt.Frame()
	if tt.HasText("二级标题") {
		t.Fatal("expected 转换为 menu to close when clicking 加粗")
	}
	lastBlock := e.Doc.Blocks[len(e.Doc.Blocks)-1]
	hasBold := false
	for _, run := range lastBlock.Runs {
		if run.Style.Bold {
			hasBold = true
			break
		}
	}
	if !hasBold {
		t.Fatalf("expected selected run to become bold, got runs=%+v", lastBlock.Runs)
	}
	if !e.Focused() {
		t.Fatal("expected editor surface to remain focused after clicking 加粗")
	}

	// 6. Clicking an external input while 对齐方式 is open closes the menu without stealing focus back.
	if err := tt.Click("对齐方式"); err != nil {
		t.Fatalf("open 对齐方式 before external click: %v", err)
	}
	tt.Frame()
	if err := tt.Click("外部输入框"); err != nil {
		t.Fatalf("click 外部输入框: %v", err)
	}
	tt.Frame()
	if tt.HasText("居中对齐") {
		t.Fatal("expected 对齐方式 menu to close when clicking external input")
	}
	if e.Focused() {
		t.Fatal("expected editor surface not to steal focus from external input")
	}

	// 7. SetReadOnly(true) while 转换为 is open clears dropdown state immediately.
	focus(e, tt)
	e.SetSelection(start, end)
	tt.Frame()
	if err := tt.Click("转换为"); err != nil {
		t.Fatalf("open 转换为 before SetReadOnly: %v", err)
	}
	tt.Frame()
	if !e.selTurnOpen {
		t.Fatal("expected selTurnOpen to be true")
	}
	e.SetReadOnly(true)
	tt.Frame()
	if e.selTurnOpen || tt.HasText("二级标题") {
		t.Fatal("SetReadOnly(true) did not close selection-bar dropdown")
	}
}

func TestGlassOverlayMenusPixelLegibilityAndInteractions(t *testing.T) {
	// Checks that a rendered selected accent capsule contains both strong accent
	// background pixels and bright contrasting glyph pixels (guarding against any
	// overlay pill covering white text/icons).
	assertAccentCapsuleLegible := func(t *testing.T, tt *ui.Tester, label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		img := tt.Image()
		b := img.Bounds()
		x0 := max(b.Min.X, int(r.X)+2)
		y0 := max(b.Min.Y, int(r.Y)+2)
		x1 := min(b.Max.X, int(r.X+r.W)-2)
		y1 := min(b.Max.Y, int(r.Y+r.H)-2)
		var accentPx, brightPx int
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				cr, cg, cb, _ := img.At(x, y).RGBA()
				r8, g8, b8 := cr>>8, cg>>8, cb>>8
				if b8 > 180 && b8 > r8+60 {
					accentPx++
				}
				if r8 > 220 && g8 > 220 && b8 > 220 {
					brightPx++
				}
			}
		}
		if accentPx < 40 || brightPx < 12 {
			t.Fatalf("%q selected capsule legibility check failed in %+v: accentPx=%d brightPx=%d", label, r, accentPx, brightPx)
		}
	}

	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			e := New("First paragraph\n\nSecond paragraph")
			tt := ui.NewTester(func(c *ui.Context) {
				w, _ := c.Size()
				View(c, e, Options{
					Width:  w,
					Theme:  c.Theme(),
					Attach: func() {},
					WikiSuggest: func(string) []WikiItem {
						return []WikiItem{
							{Name: "Project Plan", Hint: "Work"},
							{Name: "Roadmap", Hint: "Work"},
						}
					},
					EmojiSuggest: func(string) []EmojiItem {
						return []EmojiItem{{Emoji: "✨", Name: "sparkles"}}
					},
				})
			}, 900, 680)
			if dark {
				tt.SetDark(true)
			}
			tt.Frame()
			focus(e, tt)

			// 1. Slash menu: selected quick-strip button & selected direct row both show accent capsule + legible white glyphs.
			e.SetSelection(e.Len(), e.Len())
			tt.Key(0, ui.KeyEnter)
			tt.Type("/")
			tt.Advance(150 * time.Millisecond)
			tt.Key(0, ui.KeyRight)
			tt.Advance(150 * time.Millisecond)
			assertAccentCapsuleLegible(t, tt, "二级标题")
			entries := e.slashEntries()
			for e.slashIndex < len(entries)-1 && entries[e.slashIndex].item.name != "表格" {
				tt.Key(0, ui.KeyDown)
			}
			tt.Advance(150 * time.Millisecond)
			if entries[e.slashIndex].item.name != "表格" {
				t.Fatalf("failed to navigate to 表格, stopped at %q", entries[e.slashIndex].item.name)
			}
			assertAccentCapsuleLegible(t, tt, "表格")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if e.slashOpen || e.Doc.Blocks[len(e.Doc.Blocks)-1].Kind != "table" {
				t.Fatalf("slash Enter did not insert table: open=%v kind=%q", e.slashOpen, e.Doc.Blocks[len(e.Doc.Blocks)-1].Kind)
			}

			// 2. Wiki completion menu: selected row shows accent capsule + legible white text.
			e.SetSelection(0, 0)
			tt.Key(0, ui.KeyEnter)
			tt.Key(0, ui.KeyUp)
			tt.Type("[[")
			tt.Advance(150 * time.Millisecond)
			assertAccentCapsuleLegible(t, tt, "链接到 Project Plan")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if e.wiki.open || !strings.Contains(e.Text(), "[[Project Plan]]") {
				t.Fatalf("wiki completion failed: open=%v text=%q", e.wiki.open, e.Text())
			}

			// 3. Mention/emoji completion menu: selected row shows accent capsule + legible white text.
			tt.Type(" :sp")
			tt.Advance(150 * time.Millisecond)
			assertAccentCapsuleLegible(t, tt, ":sparkles:")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if e.complete.open || !strings.Contains(e.Text(), "✨") {
				t.Fatalf("emoji completion failed: open=%v text=%q", e.complete.open, e.Text())
			}

			// 4. Block menu: active submenu trigger shows accent capsule + legible white label,
			// and clicking alignment in the side submenu updates block alignment.
			e.Scroll.Y = 0
			tt.Frame()
			firstID := e.Doc.Blocks[0].ID
			e.OpenBlockMenu(firstID, "indent")
			tt.Frame()
			tt.Advance(150 * time.Millisecond)
			assertAccentCapsuleLegible(t, tt, "缩进和对齐")
			if err := tt.Click("居中对齐"); err != nil {
				t.Fatalf("click 居中对齐 in glass block side menu: %v", err)
			}
			tt.Frame()
			if e.menuOpen || e.Doc.Blocks[0].Align != "center" {
				t.Fatalf("block side menu align failed: open=%v align=%q", e.menuOpen, e.Doc.Blocks[0].Align)
			}
		})
	}
}

func TestSlashMenuRightClickStyleAndSubmenus(t *testing.T) {
	pdfCalled := 0
	e := New("")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width:      w,
			Theme:      c.Theme(),
			Attach:     func() {},
			AttachPDF:  func() { pdfCalled++ },
			AttachEPUB: func() {},
			AttachHTML: func() {},
			ListDatabases: func() []database.SpaceDBInfo {
				return []database.SpaceDBInfo{{RelPath: "Tasks.db.md", Title: "Tasks"}}
			},
			CreateDatabase: func(title string) (string, string, string, error) {
				return "New.db.md", "v1", "", nil
			},
		})
	}, 900, 650)
	tt.Frame()
	focus(e, tt)

	// 1. Default "/" layout is compact (<=slashMaxH, zero scroll) with 2×6 quick icons,
	// 5 direct frequent rows (including 折叠块 & 分栏), and 3 cascading submenu triggers.
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	if !e.slashOpen {
		t.Fatal("slash menu did not open")
	}
	entries := e.slashEntries()
	if got := slashDefaultMenuHeight(entries); got > slashMaxH {
		t.Fatalf("default slash menu too tall: %v DIP (want <= %d)", got, slashMaxH)
	}
	if len(entries) != 20 {
		t.Fatalf("expected 20 top-level slash entries (12 quick + 5 direct + 3 submenus), got %d", len(entries))
	}
	for _, label := range []string{"一级标题", "四级标题", "高亮块", "分隔线", "表格", "折叠块", "分栏", "公式", "链接到文档", "媒体与文档", "图表与白板", "数据库"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("expected %q to be visible in default slash menu", label)
		}
	}
	if e.slashScroll.Y != 0 {
		t.Fatalf("expected default slash menu to fit without scroll, got scroll.Y=%v", e.slashScroll.Y)
	}

	// 2. Quick-strip 2×6 navigation: Right clamps to index 11 (分隔线), Down from Row 1
	// moves to Row 2, Down from Row 2 jumps straight to 表格 (index 12), and Up mirrors back to 0.
	tt.Key(0, ui.KeyDown)
	if e.slashIndex != 6 || entries[e.slashIndex].item.kind != "bullet" {
		t.Fatalf("expected KeyDown from H1 to move to Row 2 col 0 (bullet, idx 6), got idx=%d kind=%q", e.slashIndex, entries[e.slashIndex].item.kind)
	}
	for range 10 {
		tt.Key(0, ui.KeyRight)
	}
	if e.slashIndex != 11 || entries[e.slashIndex].item.kind != "rule" {
		t.Fatalf("expected KeyRight to clamp on last quick icon (rule, index 11), got idx=%d kind=%q", e.slashIndex, entries[e.slashIndex].item.kind)
	}
	tt.Key(0, ui.KeyDown)
	if e.slashIndex != 12 || entries[e.slashIndex].item.name != "表格" {
		t.Fatalf("expected KeyDown from quick strip Row 2 to jump to 表格 (idx 12), got idx=%d name=%q", e.slashIndex, entries[e.slashIndex].item.name)
	}
	tt.Key(0, ui.KeyUp)
	if e.slashIndex != 6 {
		t.Fatalf("expected KeyUp from 表格 to return to quick strip Row 2 (idx 6), got idx=%d", e.slashIndex)
	}
	tt.Key(0, ui.KeyUp)
	if e.slashIndex != 0 || entries[e.slashIndex].item.name != "一级标题" {
		t.Fatalf("expected KeyUp from Row 2 to return to 一级标题 (idx 0), got idx=%d name=%q", e.slashIndex, entries[e.slashIndex].item.name)
	}

	// 3. Keyboard submenu navigation: Right/Enter opens, Down moves inside,
	// Escape/Left closes submenu without dismissing "/", Enter inserts item.
	for e.slashIndex < len(entries)-1 && (entries[e.slashIndex].submenu == nil || entries[e.slashIndex].submenu.id != "diagrams") {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(150 * time.Millisecond)
	if e.slashSub != "diagrams" || e.slashSubIndex != 0 || !tt.HasText("流程图") || !tt.HasText("手绘白板") {
		t.Fatalf("expected diagrams submenu open at index 0, sub=%q subIdx=%d", e.slashSub, e.slashSubIndex)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Advance(150 * time.Millisecond)
	if e.slashSubIndex != 2 {
		t.Fatalf("expected subIndex 2 (状态图), got %d", e.slashSubIndex)
	}
	// Escape closes submenu first while keeping slash menu open.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !e.slashOpen || e.slashSub != "" {
		t.Fatalf("Escape should close submenu first: open=%v sub=%q", e.slashOpen, e.slashSub)
	}
	// Enter opens submenu, Left closes it, then reopen and insert 流程图.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.slashSub != "diagrams" || e.slashSubIndex != 0 {
		t.Fatalf("Enter on submenu row should open submenu: sub=%q subIdx=%d", e.slashSub, e.slashSubIndex)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if !e.slashOpen || e.slashSub != "" {
		t.Fatalf("Left should close submenu: open=%v sub=%q", e.slashOpen, e.slashSub)
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.slashOpen || e.Doc.Blocks[0].Kind != "code" || e.Doc.Blocks[0].Language != "mermaid" {
		t.Fatalf("Enter inside submenu did not insert mermaid flowchart: open=%v kind=%q lang=%q", e.slashOpen, e.Doc.Blocks[0].Kind, e.Doc.Blocks[0].Language)
	}

	// 4. Pointer hover opens cascading submenu and clicking inserts PDF callback.
	e.SetSelection(e.Len(), e.Len())
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	subRow, ok := tt.Find("媒体与文档")
	if !ok {
		t.Fatal("missing 媒体与文档 submenu trigger")
	}
	tt.Move(subRow.X+subRow.W/2, subRow.Y+subRow.H/2)
	tt.Advance(150 * time.Millisecond)
	if e.slashSub != "media" || !tt.HasText("图片") || !tt.HasText("PDF 文档") {
		t.Fatalf("hovering 媒体与文档 did not open media submenu: sub=%q", e.slashSub)
	}
	pdfRow, ok := tt.Find("PDF 文档")
	if !ok {
		t.Fatal("missing PDF 文档 in media submenu")
	}
	tt.Move(pdfRow.X+pdfRow.W/2, pdfRow.Y+pdfRow.H/2)
	tt.Advance(150 * time.Millisecond)
	if e.slashSubIndex != 1 {
		t.Fatalf("hovering PDF 文档 did not update slashSubIndex: got %d", e.slashSubIndex)
	}
	tt.ClickAt(pdfRow.X+pdfRow.W/2, pdfRow.Y+pdfRow.H/2)
	tt.Frame()
	if e.slashOpen || pdfCalled != 1 {
		t.Fatalf("clicking PDF 文档 did not trigger AttachPDF: open=%v called=%d", e.slashOpen, pdfCalled)
	}

	// 5. Stationary pointer parked over a row when "/" opens must not hijack slashIndex 0.
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	formulaRow, ok := tt.Find("公式")
	if !ok {
		t.Fatal("missing 公式 row")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyBackspace)
	tt.Move(formulaRow.X+formulaRow.W/2, formulaRow.Y+formulaRow.H/2)
	tt.Frame()
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	if !e.slashOpen || e.slashIndex != 0 {
		t.Fatalf("stationary pointer hijacked fresh slash menu: open=%v idx=%d", e.slashOpen, e.slashIndex)
	}

	// 6. Filtered search flattens submenu items and supports category keywords.
	tt.Type("图表")
	tt.Frame()
	if e.slashSub != "" {
		t.Fatalf("filtered query should keep submenu closed, got %q", e.slashSub)
	}
	if !tt.HasText("流程图") || !tt.HasText("手绘白板") {
		t.Fatalf("category search 图表 did not flatten diagrams submenu: %v", tt.Texts())
	}
	for range 2 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("pdf")
	tt.Frame()
	if got := e.slashEntries(); len(got) == 0 || got[0].item.kind != "pdf" {
		t.Fatalf("expected pdf first in filtered search, got %+v", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if pdfCalled != 2 || e.slashOpen {
		t.Fatalf("Enter on filtered pdf did not trigger AttachPDF: called=%d open=%v", pdfCalled, e.slashOpen)
	}

	// 7. Narrow viewport keeps cascading submenu strictly inside window bounds.
	tt.SetSize(380, 500)
	tt.Frame()
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	for e.slashIndex < len(e.slashEntries())-1 && (e.slashEntries()[e.slashIndex].submenu == nil || e.slashEntries()[e.slashIndex].submenu.id != "media") {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(150 * time.Millisecond)
	imgRow, ok := tt.Find("图片")
	if !ok {
		t.Fatal("missing 图片 in media submenu")
	}
	if imgRow.X < 0 || imgRow.X+imgRow.W > 380 || imgRow.Y < 0 || imgRow.Y+imgRow.H > 500 {
		t.Fatalf("submenu item clipped out of 380x500 window: %+v", imgRow)
	}
}
