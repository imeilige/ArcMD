package editor

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

func TestInlineMathSourceScrolling(t *testing.T) {
	formula := `\boxed{\begin{aligned}` + strings.Repeat(`a_i+b_i+c_i+d_i+`, 8) + `\text{😀}\\` + strings.Repeat(`e_i+f_i+g_i+h_i+`, 8) + `1\end{aligned}}`
	e, tt := newTester("| Part | Formula |\n| --- | --- |\n| 15 | $" + formula + "$ |\n\n" + strings.Repeat("Another paragraph for scrolling.\n\n", 25))
	tt.SetSize(360, 360)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	var start int
	var cellID string
	for _, leaf := range e.Doc.Leaves() {
		if strings.HasPrefix(leaf.Block.Text(), "$"+formula) {
			start, cellID = leaf.Start+1, leaf.Block.ID
			break
		}
	}
	if cellID == "" {
		t.Fatal("missing formula cell")
	}
	e.SetSelection(start, start)
	tt.Frame()
	if e.inlinePopLayout == nil || e.inlineScroll.maxOffset <= 0 {
		t.Fatal("expected an overflowing inline source editor")
	}
	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	pop, source := e.inlinePopRect, e.inlinePopSource
	if pop.X < 0 || pop.X+pop.W > b.W || b.Y+pop.Y < e.scrollBounds.Y || b.Y+pop.Y+pop.H > e.scrollBounds.Y+e.scrollBounds.H {
		t.Fatalf("source editor escaped the viewport: pop=%+v surface=%+v viewport=%+v", pop, b, e.scrollBounds)
	}
	if pop.W <= e.indexedRow(e.rowIDs[cellID]).rect.W {
		t.Fatal("the editor should be allowed to cross cell boundaries")
	}

	x, y := b.X+source.X+source.W/2, b.Y+pop.Y+pop.H/2
	y0 := e.Scroll.Y
	before := tt.Image()
	// Scroll the text past both ends of the field with its caret unchanged.
	tt.Scroll(x, y, 280, 0)
	if e.inlineScroll.offset <= 0 || e.Caret != start || e.Scroll.Y != y0 {
		t.Fatalf("horizontal scroll changed the document/caret or did not pan the source: offset=%g caret=%d y=%g", e.inlineScroll.offset, e.Caret, e.Scroll.Y)
	}
	manual := e.inlineScroll.offset
	tt.Advance(800 * time.Millisecond)
	if e.inlineScroll.offset != manual {
		t.Fatal("the caret pulled the source back after a manual scroll")
	}
	if e.inlinePopRect != pop || e.inlinePopSource != source {
		t.Fatal("scrolling the source moved the field")
	}
	after := tt.Image()
	strips := []image.Rectangle{
		image.Rect(int(b.X+pop.X+5), int(y-9), int(b.X+source.X-2), int(y+9)),
		image.Rect(int(b.X+source.X+source.W+2), int(y-9), int(b.X+pop.X+pop.W-5), int(y+9)),
	}
	for _, strip := range strips {
		for py := strip.Min.Y; py < strip.Max.Y; py++ {
			for px := strip.Min.X; px < strip.Max.X; px++ {
				if before.RGBAAt(px, py) != after.RGBAAt(px, py) {
					t.Fatalf("source text or caret painted over a dollar delimiter at %d,%d", px, py)
				}
			}
		}
	}

	tt.HoldModifiers(ui.Shift)
	tt.Scroll(x, y, 0, 120)
	tt.HoldModifiers(0)
	if e.inlineScroll.offset <= manual || e.Scroll.Y != y0 {
		t.Fatal("Shift+wheel did not scroll the source horizontally")
	}
	tt.Key(0, ui.KeyRight)
	if caretX := e.inlinePopLayout.Caret(1).X; e.Caret != start+1 || caretX < e.inlineScroll.offset || e.inlineScroll.offset >= manual {
		t.Fatalf("moving the caret did not reveal it after manual scrolling: caret=%d offset=%g", e.Caret, e.inlineScroll.offset)
	}

	// Hit testing uses the same scrolled UTF-16 layout as the painted text.
	emoji := document.Len(formula[:strings.Index(formula, "😀")])
	emojiX := e.inlinePopLayout.Caret(emoji).X
	tt.Scroll(x, y, emojiX-source.W/2-e.inlineScroll.offset, 0)
	at := func(i int) float32 { return b.X + source.X - e.inlineScroll.offset + e.inlinePopLayout.Caret(i).X }
	a, z := at(emoji), at(emoji+2)
	tt.Press(a, y)
	tt.Move(z, y)
	tt.Release(z, y)
	if sel := e.Selection().Range; sel.Start != start+emoji || sel.End != start+emoji+2 {
		t.Fatalf("scrolled source did not select the emoji: %+v", sel)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "😀" {
		t.Fatalf("copied %q, want the selected emoji", tt.Clipboard())
	}

	// Dragging past the right dollar continues extending the selection.
	tt.Advance(600 * time.Millisecond)
	x0 := e.inlineScroll.offset
	tt.Press(x, y)
	edge := b.X + pop.X + pop.W + 5
	tt.Move(edge, y)
	tt.Advance(250 * time.Millisecond)
	tt.Release(edge, y)
	if e.inlineScroll.offset <= x0 || e.Scroll.Y != y0 || e.Caret <= e.Anchor {
		t.Fatal("drag at the source edge did not pan horizontally and extend selection")
	}

	end := start + document.Len(formula)
	e.SetSelection(end, end)
	tt.Frame()
	checkEnd := func() {
		t.Helper()
		caretX := e.inlinePopLayout.Caret(e.Caret-start).X - e.inlineScroll.offset
		if e.inlineScroll.offset <= 0 || caretX < 0 || caretX+inlineSourceCaretWidth > e.inlinePopSource.W+0.01 {
			t.Fatalf("caret at the end is clipped: x=%g width=%g offset=%g", caretX, e.inlinePopSource.W, e.inlineScroll.offset)
		}
	}
	checkEnd()
	tt.Type("+z")
	if e.Caret != end+2 || !strings.Contains(e.Text(), "+z$") {
		t.Fatal("typing at the scrolled end did not insert before the closing dollar")
	}
	checkEnd()

	tt.Scroll(x, y, 0, 60)
	if e.Scroll.Y <= y0 {
		t.Fatal("vertical wheel should still scroll the page")
	}
}

func TestInlineMathSourceFitsNarrowViewport(t *testing.T) {
	e, tt := newTester(`$x+y+z$`)
	tt.SetSize(112, 95)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	e.SetSelection(2, 2)
	tt.Frame()
	b, _ := tt.Find("文档")
	pop := e.inlinePopRect
	if e.inlinePopLayout == nil || pop.X < 0 || pop.X+pop.W > b.W || b.Y+pop.Y < 0 || b.Y+pop.Y+pop.H > e.viewport {
		t.Fatalf("narrow field clipped by the viewport: pop=%+v surface=%+v height=%g", pop, b, e.viewport)
	}
}
