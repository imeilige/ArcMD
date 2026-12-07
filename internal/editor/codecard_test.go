package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
)

func findCodeDecoration(t *testing.T, e *Editor, id string) decoration {
	t.Helper()
	for i := range e.decorations {
		d := *e.indexedDecoration(i)
		if d.kind == "code" && (id == "" || d.id == id) {
			return d
		}
	}
	t.Fatalf("missing code decoration for id=%q", id)
	return decoration{}
}

func doubleClickAt(tt *ui.Tester, x, y float32) {
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
}

func TestCodeCardLabelGeometryFollowsLocaleAndZoom(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	for _, locale := range []string{"zh-Hans", "en", "zh-Hans"} {
		i18n.SetLanguage(locale)
		for _, zoom := range []float32{1, 1.75, 1} {
			font := ui.Font{Family: "system-ui", Size: 11.5 * zoom, Weight: 500}
			copyW, _ := ui.ShapeText(i18n.T("复制"), font, 0).Size()
			copiedW, _ := ui.ShapeText(i18n.T("已复制"), font, 0).Size()
			want := max(58*zoom, max(copyW, copiedW)+12*zoom+4*zoom+16*zoom)
			if got := codeCopyPillWidth(zoom); got != want {
				t.Fatalf("%s at zoom %g: copy pill width = %g, want %g", locale, zoom, got, want)
			}
		}
	}
}

func TestCodeCardWrapButtonTracksLayoutMode(t *testing.T) {
	ed, tt := newTester("```go\nvar x = 1\n```\n\nParagraph after code")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	id := ed.Doc.Blocks[0].ID
	for _, noWrap := range []bool{false, true} {
		d := findCodeDecoration(t, ed, id)
		if d.codeNoWrap != noWrap || ed.isCodeNoWrap(ed.Doc.Blocks[0]) != noWrap {
			t.Fatalf("code wrap mode after layout: decoration=%v, want %v", d.codeNoWrap, noWrap)
		}
		button := wrapButton(d)
		body, ok := tt.Find("文档")
		if !ok || button.W <= 0 {
			t.Fatal("missing code wrap button bounds")
		}
		x, y := body.X+button.X+button.W/2, body.Y+button.Y+button.H/2
		tt.Move(x, y)
		tt.ClickAt(x, y)
		tt.Frame()
		if findCodeDecoration(t, ed, id).codeNoWrap == noWrap || ed.isCodeNoWrap(ed.Doc.Blocks[0]) == noWrap {
			t.Fatalf("click did not change code wrap mode from %v", noWrap)
		}
	}
}

func TestCodeCardFoldChevronPreviewBadgeAndHeaderDoubleClick(t *testing.T) {
	md := "# Title\n\n```go\npackage main\n\nfunc greet() string {\n\treturn \"hello\"\n}\n```\n\nSibling paragraph stays visible."
	e, tt := newTester(md)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	bounds, _ := tt.Find("文档")
	codeBlock := e.Doc.Blocks[1]
	siblingBlock := e.Doc.Blocks[2]

	unfoldedDec := findCodeDecoration(t, e, codeBlock.ID)
	unfoldedH := unfoldedDec.rect.H
	if unfoldedH <= 100 {
		t.Fatalf("expected multi-line unfolded card height > 100, got %v", unfoldedH)
	}

	// 1. Click fold chevron -> folds card to 68px without hiding sibling paragraph.
	fb := codeFoldButton(unfoldedDec)
	tt.ClickAt(bounds.X+fb.X+fb.W/2, bounds.Y+fb.Y+fb.H/2)
	tt.Frame()

	if !e.IsCodeFolded(codeBlock.ID) || !codeBlock.Folded {
		t.Fatal("expected code block to be folded after clicking fold chevron")
	}
	if _, hidden := e.Doc.HiddenBlocks()[siblingBlock.ID]; hidden {
		t.Fatal("folding a code block must never hide sibling blocks")
	}
	if _, ok := e.rowIDs[siblingBlock.ID]; !ok {
		t.Fatal("sibling paragraph row disappeared when code block folded")
	}
	foldedDec := findCodeDecoration(t, e, codeBlock.ID)
	if math.Abs(float64(foldedDec.rect.H-68)) > 0.5 {
		t.Fatalf("expected folded card height 68, got %v", foldedDec.rect.H)
	}
	badge := codeFoldedBadgeRect(foldedDec)
	if badge.W <= 0 {
		t.Fatal("expected folded line-count badge rect to be visible")
	}

	// 2. Click folded 1-line preview strip -> unfolds card.
	preview := codeFoldedPreviewRect(foldedDec)
	tt.ClickAt(bounds.X+preview.X+preview.W/2, bounds.Y+preview.Y+preview.H/2)
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected clicking folded preview strip to unfold code block")
	}
	if gotH := findCodeDecoration(t, e, codeBlock.ID).rect.H; math.Abs(float64(gotH-unfoldedH)) > 0.5 {
		t.Fatalf("expected unfolded height %v, got %v", unfoldedH, gotH)
	}

	// 3. Double-click empty header space -> folds, and double-click again -> unfolds!
	curDec := findCodeDecoration(t, e, codeBlock.ID)
	lb := languageButton(curDec)
	cb := copyButton(curDec)
	emptyHeaderX := (lb.X + lb.W + cb.X) / 2
	emptyHeaderY := curDec.rect.Y + 18

	doubleClickAt(tt, bounds.X+emptyHeaderX, bounds.Y+emptyHeaderY)
	tt.Frame()
	if !e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected double-clicking empty header space to fold code block")
	}

	foldedDec = findCodeDecoration(t, e, codeBlock.ID)
	badge = codeFoldedBadgeRect(foldedDec)
	emptyFoldedX := (lb.X + lb.W + badge.X) / 2
	doubleClickAt(tt, bounds.X+emptyFoldedX, bounds.Y+foldedDec.rect.Y+18)
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected double-clicking empty header space on folded card to unfold")
	}

	// 4. Fold again, then click the "N 行" badge -> unfolds.
	e.ToggleCodeFold(codeBlock.ID)
	tt.Frame()
	foldedDec = findCodeDecoration(t, e, codeBlock.ID)
	badge = codeFoldedBadgeRect(foldedDec)
	tt.ClickAt(bounds.X+badge.X+badge.W/2, bounds.Y+badge.Y+badge.H/2)
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected clicking folded line-count badge to unfold")
	}
}

func TestCodeCardPointerKeepsActiveAppearance(t *testing.T) {
	const code = "var value = 1"
	e, tt := newTester("Before\n\n```go\n" + code + "\n```\n\n```go\nvar other = 2\n```\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a, b := e.Doc.Blocks[1].ID, e.Doc.Blocks[2].ID
	surface, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	appearance := func(id string) [4]uint32 {
		d := findCodeDecoration(t, e, id)
		img := tt.Image()
		pixel := func(x, y float32) uint32 {
			p := img.RGBAAt(int(surface.X+x), int(surface.Y+y))
			return uint32(p.R)<<16 | uint32(p.G)<<8 | uint32(p.B)
		}
		colors := [4]uint32{pixel(d.rect.X+d.rect.W-1, d.rect.Y+d.rect.H/2)}
		for i := range 3 {
			dot := codeWindowDotRect(d, i)
			colors[i+1] = pixel(dot.X+dot.W/2, dot.Y+dot.H/2)
		}
		return colors
	}
	check := func(label string, id string, want [4]uint32) {
		t.Helper()
		if got := appearance(id); got != want {
			t.Fatalf("%s: got %06x, want %06x (border, red, yellow, green)", label, got, want)
		}
	}
	point := func(id string) (float32, float32) {
		r := e.indexedRow(e.rowIDs[id])
		return surface.X + r.x + 8, surface.Y + r.y + 7
	}
	x, y := point(a)
	bx, by := point(b)
	marginX, marginY := surface.X+e.padding/2, y
	idle := appearance(a)
	tt.Move(x, y)
	lit := appearance(a)
	for i, c := range lit {
		if c == idle[i] {
			t.Fatalf("hover did not light sample %d (border, red, yellow, green)", i)
		}
	}

	tt.Press(x, y)
	check("a press inside the card", a, lit)
	tt.Move(bx, by)
	check("dragging the selection into B", a, lit)
	check("B must not light during the drag", b, idle)
	tt.Release(bx, by)
	check("A after release over B", a, idle)
	check("B after release over B", b, lit)

	// Keeping the caret in A should not take the highlight from the pointer.
	tt.ClickAt(x, y)
	d := findCodeDecoration(t, e, a)
	copy := copyButton(d)
	anchor, caret := e.Positions()
	cx, cy := surface.X+copy.X+copy.W/2, surface.Y+copy.Y+copy.H/2
	tt.Press(cx, cy)
	check("pressing Copy", a, lit)
	tt.Release(cx, cy)
	check("releasing Copy", a, lit)
	if got := tt.Clipboard(); got != code {
		t.Fatalf("clipboard = %q, want %q", got, code)
	}
	if a, c := e.Positions(); a != anchor || c != caret || !e.Focused() {
		t.Fatal("copy moved the caret or took focus from the writing surface")
	}
	tt.Move(bx, by)
	tt.Key(0, ui.KeyRight)
	check("A when hovering B with the caret in A", a, idle)
	check("B when hovering B with the caret in A", b, lit)
	tt.Move(marginX, marginY)
	check("A when the pointer is in the margin", a, idle)
	check("B when the pointer is in the margin", b, idle)

	// The right-click origin, not the retained selection, owns the highlight.
	tt.Press(x, y)
	tt.Move(x+30, y)
	tt.Release(x+30, y)
	anchor, caret = e.Positions()
	if anchor == caret {
		t.Fatal("expected a text selection in A")
	}
	tt.RightClickAt(bx, by)
	tt.Move(marginX, marginY)
	if !e.ctxMenuOpen {
		t.Fatal("expected the context menu")
	}
	check("the menu must not light the selected card", a, idle)
	check("the menu keeps its origin lit", b, lit)
	tt.Key(0, ui.KeyEscape)
	check("A when the menu closes", a, idle)
	check("B when the menu closes", b, idle)
	if a, c := e.Positions(); a != anchor || c != caret || !e.Focused() {
		t.Fatal("opening and closing the context menu should preserve text selection")
	}

	h := e.indexedHandle(e.handleIDs[a]).rect
	hx, hy := surface.X+h.X+h.W/2, surface.Y+h.Y+h.H/2
	tt.Press(hx, hy)
	check("holding the block handle", a, lit)
	tt.Move(marginX, hy-8)
	if e.dragID != a || !e.dragActive {
		t.Fatal("expected to be dragging A by its handle")
	}
	check("dragging A by its handle", a, lit)
	check("B must not light during a block drag", b, idle)
	tt.Release(marginX, hy-8)
	check("A after releasing the handle in the margin", a, idle)
	check("B after releasing the handle in the margin", b, idle)
}

func TestCodeBlockMenuCopyKeepsTextSelection(t *testing.T) {
	const code = "var value = 1"
	e, tt := newTester("Before\n\n```go\n" + code + "\n```\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	id := e.Doc.Blocks[1].ID
	surface, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	r := e.indexedRow(e.rowIDs[id])
	x, y := surface.X+r.x, surface.Y+r.y+7
	tt.Press(x+40, y)
	tt.Move(x+8, y)
	tt.Release(x+8, y)
	anchor, caret := e.Positions()
	if anchor <= caret {
		t.Fatal("expected a backwards code text selection")
	}
	h := e.indexedHandle(e.handleIDs[id]).rect
	tt.ClickAt(surface.X+h.X+h.W/2, surface.Y+h.Y+h.H/2)
	if !e.menuOpen {
		t.Fatal("expected the block handle menu to open")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != code {
		t.Fatalf("clipboard = %q, want the full code %q", got, code)
	}
	if a, c := e.Positions(); a != anchor || c != caret || !e.Focused() {
		t.Fatalf("copy lost the original selection: (%d, %d), want (%d, %d)", a, c, anchor, caret)
	}
}

func TestCodeCardFoldWithCaretInsideAndAutoUnfoldOnEditFindAndMenu(t *testing.T) {
	md := "Before\n\n```python\ndef compute(x):\n    return x * 42\n```\n\nAfter"
	e, tt := newTester(md)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)

	bounds, _ := tt.Find("文档")
	codeBlock := e.Doc.Blocks[1]
	codeLeaf, ok := e.Engine.LeafByID(codeBlock.ID)
	if !ok {
		t.Fatal("missing code leaf")
	}

	// Place caret inside the code block, then fold via header chevron:
	// it MUST stay folded across frames without revealCaret bouncing it back open!
	e.SetSelection(codeLeaf.Start+3, codeLeaf.Start+3)
	tt.Frame()

	d := findCodeDecoration(t, e, codeBlock.ID)
	fb := codeFoldButton(d)
	tt.ClickAt(bounds.X+fb.X+fb.W/2, bounds.Y+fb.Y+fb.H/2)
	for range 3 {
		tt.Frame()
	}
	if !e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("folding while caret is inside code block must not bounce back open")
	}

	// Typing while caret is inside the folded code block immediately unfolds and inserts text.
	tt.Type("_ok")
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("typing inside folded code block should auto-unfold it")
	}
	if !strings.Contains(e.Doc.Blocks[1].Text(), "def_ok compute") {
		t.Fatalf("unexpected text after auto-unfold edit: %q", e.Doc.Blocks[1].Text())
	}

	// Fold via ToggleFoldAtCaret, then jump via FindText -> auto-unfolds!
	e.ToggleFoldAtCaret()
	tt.Frame()
	if !e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected ToggleFoldAtCaret to fold active code block")
	}
	e.FindText("42")
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected FindText matching inside folded code block to auto-unfold it")
	}
	e.closeFind()
	tt.Frame()

	// Fold via Block Menu ("折叠代码") and unfold via Block Menu ("展开代码").
	e.OpenBlockMenu(codeBlock.ID, "")
	tt.Frame()
	if err := tt.Click("折叠代码"); err != nil {
		t.Fatalf("click 折叠代码 in block menu: %v", err)
	}
	tt.Frame()
	if !e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected block menu 折叠代码 to fold code block")
	}

	e.OpenBlockMenu(codeBlock.ID, "")
	tt.Frame()
	if err := tt.Click("展开代码"); err != nil {
		t.Fatalf("click 展开代码 in block menu: %v", err)
	}
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected block menu 展开代码 to unfold code block")
	}

	// Programmatic text edit on a folded code block preserves incremental vs full handle Y.
	e.ToggleCodeFold(codeBlock.ID)
	tt.Frame()
	if leaf, ok := e.Engine.LeafByID(codeBlock.ID); ok {
		e.Engine.Replace(leaf.End, leaf.End, "\n    pass")
		e.sync()
		e.revealKey = [2]uint64{e.Revision(), uint64(e.Caret)}
		tt.Frame()
		incHandleY := e.handles[1].rect.Y
		e.ready = false
		tt.Frame()
		fullHandleY := e.handles[1].rect.Y
		if math.Abs(float64(incHandleY-fullHandleY)) > 0.01 {
			t.Fatalf("folded code incremental handle Y = %v, want full %v", incHandleY, fullHandleY)
		}
		e.ToggleCodeFold(codeBlock.ID)
		tt.Frame()
	}

	// Fold again, move caret to "Before", then press Down arrow into code block -> auto-unfolds!
	e.ToggleCodeFold(codeBlock.ID)
	e.SetSelection(0, 0)
	e.revealKey = [2]uint64{e.Revision(), 0}
	tt.Frame()
	if !e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected code block to remain folded while caret is in Before paragraph")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if e.IsCodeFolded(codeBlock.ID) {
		t.Fatal("expected arrow navigation into folded code block to auto-unfold it")
	}
}

func TestCodeCardFluidMotionAndHeaderHeightToggle(t *testing.T) {
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, fmt.Sprintf("const item%02d = %d;", i, i*10))
	}
	md := "```ts\n" + strings.Join(lines, "\n") + "\n```\n\nBelow block"
	e, tt := compactTester(md, 920, 160, 0, ImageResource{})
	codeID := e.Doc.Blocks[0].ID

	// Hovering card animates hoverT smoothly (0 -> 1) when reduceMotion is false.
	d := findCodeDecoration(t, e, codeID)
	tt.Move(d.rect.X+40, d.rect.Y+18)
	tt.Frame()
	tt.Advance(45 * time.Millisecond)
	tt.Frame()
	_, _, midHover := e.codeVisualMetrics(findCodeDecoration(t, e, codeID))
	if midHover <= 0 || midHover >= 1 {
		t.Fatalf("expected intermediate hover animation value in (0,1), got %v", midHover)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	_, _, endHover := e.codeVisualMetrics(findCodeDecoration(t, e, codeID))
	if endHover < 0.99 {
		t.Fatalf("expected hover animation to settle at 1, got %v", endHover)
	}

	// Clicking header height-toggle pill expands tall block and animates card height smoothly.
	d = findCodeDecoration(t, e, codeID)
	hexp := codeHeaderExpandButton(d)
	if hexp.W <= 0 {
		t.Fatal("expected header expand button on tall compact code card")
	}
	tt.ClickAt(hexp.X+hexp.W/2, hexp.Y+hexp.H/2)
	tt.Frame()
	if e.IsCodeCompact(codeID) {
		t.Fatal("expected header expand pill click to expand tall code block")
	}
	dExpanded := findCodeDecoration(t, e, codeID)
	tt.Advance(35 * time.Millisecond)
	tt.Frame()
	animH, _, _ := e.codeVisualMetrics(dExpanded)
	if animH <= 200 || animH >= dExpanded.rect.H-1 {
		t.Fatalf("expected smooth intermediate expanded card height between 200 and %v, got %v", dExpanded.rect.H, animH)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	settledH, _, _ := e.codeVisualMetrics(findCodeDecoration(t, e, codeID))
	if math.Abs(float64(settledH-dExpanded.rect.H)) > 0.5 {
		t.Fatalf("expected settled height %v, got %v", dExpanded.rect.H, settledH)
	}

	// Folding animates openT (1 -> 0) and visual height smoothly, then settles at 68.
	e.ToggleCodeFold(codeID)
	tt.Frame()
	tt.Advance(35 * time.Millisecond)
	tt.Frame()
	foldAnimH, foldOpenT, _ := e.codeVisualMetrics(findCodeDecoration(t, e, codeID))
	if foldOpenT <= 0.01 || foldOpenT >= 0.99 || foldAnimH <= 70 {
		t.Fatalf("expected smooth fold transition in progress, got H=%v openT=%v", foldAnimH, foldOpenT)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	finalH, finalOpenT, _ := e.codeVisualMetrics(findCodeDecoration(t, e, codeID))
	if math.Abs(float64(finalH-68)) > 0.5 || finalOpenT != 0 {
		t.Fatalf("expected settled folded card (68, openT=0), got H=%v openT=%v", finalH, finalOpenT)
	}
	if e.motion.moving {
		t.Fatal("expected motion loop to stop once fold animation settled")
	}
}

func TestCodeCardExportsHTMLTokensAndVectorPDFUnfolded(t *testing.T) {
	md := "```python\n@dataclass\nclass Box:\n    ok = True\n    val = 1 + 2\n```\n"
	e := New(md)
	e.ToggleCodeFold(e.Doc.Blocks[0].ID)

	htmlOut := ExportHTMLPage(e.Doc, testHTMLTheme())
	for _, want := range []string{
		`arcmd-tok-deco`,
		`arcmd-tok-const`,
		`arcmd-tok-op`,
	} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("expected exported HTML to contain %q:\n%s", want, htmlOut)
		}
	}
	css := CodeTokenCSS(pageOf(Page{}, ui.LightTheme()).Tokens)
	for _, want := range []string{".arcmd-tok-const", ".arcmd-tok-deco", ".arcmd-tok-op"} {
		if !strings.Contains(css, want) {
			t.Fatalf("expected CodeTokenCSS to include %q:\n%s", want, css)
		}
	}

	// Vector PDF export forces printing=true, unfolding folded code blocks to full height.
	light := ui.LightTheme()
	opts := Options{Width: 820, Theme: light, CodeMaxHeight: 80}
	e.printing = true
	e.ready = false
	e.layout(opts)
	if e.rows[0].codeFolded || e.rows[0].codeCompact || e.rows[0].rect.H < 120 {
		t.Fatalf("expected printing layout to render folded code block at full unfolded height, got %+v", e.rows[0])
	}
	var pdfBuf strings.Builder
	pw := pdf.NewWriter(&pdfBuf, "CodeCard")
	pw.ReservePages(1)
	vp := pw.NewVectorPage(595, 842)
	e.ExportVectorPage(vp, opts, 0, 760, 0, 1, []float32{0}, 820, 1160, 40)
	if err := pw.FinishVectorPage(vp); err != nil {
		t.Fatalf("FinishVectorPage: %v", err)
	}
	if err := pw.Close(); err != nil || pdfBuf.Len() == 0 {
		t.Fatalf("expected valid vector PDF output, err=%v", err)
	}
}

func TestCodeCardCursorFeedback(t *testing.T) {
	md := "# Title\n\n```java\npackage com.example;\n\nclass App {\n    public static void main(String[] args) {}\n}\n```\n\nAfter."
	e, tt := newTester(md)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	bounds, _ := tt.Find("文档")
	codeID := e.Doc.Blocks[1].ID
	d := findCodeDecoration(t, e, codeID)

	checkCursor := func(name string, x, y float32, want ui.Cursor) {
		t.Helper()
		tt.Move(bounds.X+x, bounds.Y+y)
		tt.Frame()
		if got := tt.Cursor(); got != want {
			t.Fatalf("%s: cursor = %v, want %v", name, got, want)
		}
	}
	center := func(r ui.Rect) (float32, float32) {
		return r.X + r.W/2, r.Y + r.H/2
	}

	// Unfolded editable code card controls.
	fb := codeFoldButton(d)
	checkCursor("fold chevron", fb.X+fb.W/2, fb.Y+fb.H/2, ui.CursorPointer)
	lb := codeLanguagePillRect(d, false)
	checkCursor("language pill", lb.X+lb.W/2, lb.Y+lb.H/2, ui.CursorPointer)
	cb := copyButton(d)
	checkCursor("copy pill", cb.X+cb.W/2, cb.Y+cb.H/2, ui.CursorPointer)
	if wb := wrapButton(d); wb.W > 0 {
		checkCursor("wrap pill", wb.X+wb.W/2, wb.Y+wb.H/2, ui.CursorPointer)
	}
	if codeHasWindowDots(d) {
		x, y := center(codeWindowDotRect(d, 0))
		checkCursor("red dot", x, y, ui.CursorDefault)
		x, y = center(codeWindowDotRect(d, 1))
		checkCursor("yellow dot", x, y, ui.CursorPointer)
		x, y = center(codeWindowDotRect(d, 2))
		checkCursor("green dot (non-expandable unfolded)", x, y, ui.CursorDefault)
	}
	// Empty header space uses default arrow rather than text I-beam.
	checkCursor("empty header bar", (lb.X+lb.W+cb.X)/2, d.rect.Y+codeHeaderHeight(1)/2, ui.CursorDefault)
	// Editable code body keeps text I-beam cursor.
	checkCursor("code body text", d.rect.X+60, d.rect.Y+codeHeaderHeight(1)+24, ui.CursorText)

	// Read-only mode: language label is non-interactive, while fold and copy remain pointers.
	e.ReadOnly = true
	tt.Frame()
	checkCursor("read-only language label", lb.X+lb.W/2, lb.Y+lb.H/2, ui.CursorDefault)
	checkCursor("read-only fold chevron", fb.X+fb.W/2, fb.Y+fb.H/2, ui.CursorPointer)
	checkCursor("read-only copy pill", cb.X+cb.W/2, cb.Y+cb.H/2, ui.CursorPointer)
	e.ReadOnly = false
	tt.Frame()

	// Folded code card: badge, preview bar, fold button, and green dot are pointers.
	e.ToggleCodeFold(codeID)
	tt.Frame()
	fd := findCodeDecoration(t, e, codeID)
	x, y := center(codeFoldButton(fd))
	checkCursor("folded chevron", x, y, ui.CursorPointer)
	if badge := codeFoldedBadgeRect(fd); badge.W > 0 {
		x, y = center(badge)
		checkCursor("folded badge", x, y, ui.CursorPointer)
	}
	x, y = center(codeFoldedPreviewRect(fd))
	checkCursor("folded preview strip", x, y, ui.CursorPointer)
	if codeHasWindowDots(fd) {
		x, y = center(codeWindowDotRect(fd, 2))
		checkCursor("green dot (folded)", x, y, ui.CursorPointer)
	}

	// Tall compact code card: header expand pill, footer expand pill, and green dot are pointers.
	var tall []string
	for i := 1; i <= 20; i++ {
		tall = append(tall, fmt.Sprintf("const item%02d = %d;", i, i))
	}
	ce, ctt := compactTester("```ts\n"+strings.Join(tall, "\n")+"\n```\n", 920, 160, 0, ImageResource{})
	ctt.SetPreferences(ui.Preferences{ReduceMotion: true})
	ctt.Frame()
	cBounds, _ := ctt.Find("文档")
	cd := findCodeDecoration(t, ce, ce.Doc.Blocks[0].ID)
	checkCompact := func(name string, r ui.Rect, want ui.Cursor) {
		t.Helper()
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("%s: empty rect", name)
		}
		ctt.Move(cBounds.X+r.X+r.W/2, cBounds.Y+r.Y+r.H/2)
		ctt.Frame()
		if got := ctt.Cursor(); got != want {
			t.Fatalf("%s: cursor = %v, want %v", name, got, want)
		}
	}
	checkCompact("header expand pill", codeHeaderExpandButton(cd), ui.CursorPointer)
	checkCompact("footer expand pill", ce.codeExpandRect(cd), ui.CursorPointer)
	checkCompact("green dot (expandable)", codeWindowDotRect(cd, 2), ui.CursorPointer)
}

func TestCodeCardSetReadOnlyClearsPressedHighlight(t *testing.T) {
	e, tt := newTester("```go\nvar x = 1\n```")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	id := e.Doc.Blocks[0].ID
	surface, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	r := e.indexedRow(e.rowIDs[id])
	tt.Press(surface.X+r.x+8, surface.Y+r.y+7)
	if e.pressedCodeID != id {
		t.Fatalf("pressedCodeID = %q, want %q", e.pressedCodeID, id)
	}
	e.SetReadOnly(true)
	tt.Frame()
	if e.pressedCodeID != "" {
		t.Fatalf("SetReadOnly did not clear pressedCodeID: %q", e.pressedCodeID)
	}
}
