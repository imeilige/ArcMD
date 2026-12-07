package editor

import (
	"bytes"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/tex"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const integralSource = `\int_0^\infty x^2 e^{-x} dx = 2`
const integralMarkdown = "$$\n" + integralSource + "\n$$"

func TestIntegralMarkdownLayout(t *testing.T) {
	if err := loadMathFonts(); err != nil {
		t.Fatal(err)
	}
	e, _ := newTester(integralMarkdown)
	if len(e.Doc.Blocks) != 1 || e.Doc.Blocks[0].Kind != "math" || e.Doc.Blocks[0].Text() != integralSource {
		t.Fatalf("imported blocks: %+v", e.Doc.Blocks)
	}
	if len(e.rows) != 1 || e.rows[0].math == nil || e.rows[0].mathErr != "" {
		t.Fatalf("integral did not render: %+v", e.rows)
	}
	var integral, infinity bool
	for _, op := range e.rows[0].math.Ops {
		if op.Error {
			t.Fatalf("unsupported formula token: %q", op.Text)
		}
		integral = integral || op.Text == "∫"
		infinity = infinity || op.Text == "∞"
	}
	if !integral || !infinity {
		t.Fatal("integral or upper limit missing")
	}
}

func TestMathReadingAndEditing(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	r := e.rows[1]
	if !r.mathHidden || r.mathPanel != 0 {
		t.Fatal("formula is boxed while reading")
	}
	bounds, _ := tt.Find("文档")
	x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8
	nextY, rev := e.rows[2].rect.Y, e.Revision()
	tt.ClickAt(x, y)
	if r = e.rows[1]; !r.mathHidden || r.mathPanel != 0 || e.sourcePreview.id != r.leaf.Block.ID || e.rows[2].rect.Y != nextY || e.Revision() != rev {
		t.Fatal("first click should select the formula without expanding, reflowing, or editing it")
	}
	tt.Advance(time.Second)
	tt.ClickAt(x, y)
	r = e.rows[1]
	if r.mathHidden || r.mathPanel == 0 || r.y <= r.rect.Y+r.mathTop || e.Revision() != rev {
		t.Fatal("second click did not reveal the unified preview and source card without editing")
	}
	e.SetSelection(r.leaf.End, r.leaf.End)
	tt.Frame()
	tt.Type("+1")
	if e.maths[r.leaf.Block.ID].src != integralSource+"+1" {
		t.Fatal("preview did not update while typing")
	}
	e.SetSelection(e.Len(), e.Len())
	tt.Frame()
	if !e.rows[1].mathHidden || e.rows[1].mathPanel != 0 {
		t.Fatal("source panel remained after leaving the formula")
	}
}

func TestDisplayMathOpensOnActivation(t *testing.T) {
	const source = `\begin{array}{c|c|c}
a & b & c\\
\hline
1 & 2 & 3\\
4 & 5 & 6
\end{array}`
	for _, method := range []string{"double click", "enter", "request focus"} {
		t.Run(method, func(t *testing.T) {
			e := New("Before\n\n$$\n" + source + "\n$$\n\nAfter")
			tt := ui.NewTesterWith(func(c *ui.Context) {
				w, _ := c.Size()
				View(c, e, Options{Width: w, Theme: c.Theme()})
			}, 900, 650, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			r := e.rows[1]
			if e.Focused() || !r.mathHidden || r.math == nil || r.mathErr != "" {
				t.Fatal("expected an unfocused, collapsed array")
			}
			rev := e.Revision()
			switch method {
			case "double click", "enter":
				bounds, ok := tt.Find("文档")
				if !ok {
					t.Fatal("no writing surface")
				}
				x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8
				tt.ClickAt(x, y)
				if method == "double click" {
					tt.ClickAt(x, y)
				} else {
					tt.Key(0, ui.KeyEnter)
				}
			case "request focus":
				e.SetSelection(r.leaf.Start, r.leaf.Start)
				e.RequestFocus = true
				tt.Frame()
			}
			// Advance only scheduled frames; a forced Frame masks a missed request.
			tt.Advance(32 * time.Millisecond)
			r = e.rows[1]
			if !e.Focused() || r.mathHidden || r.mathPanel == 0 || e.Caret < r.leaf.Start || e.Caret > r.leaf.End || e.Revision() != rev {
				t.Fatalf("array activation failed: focused=%v hidden=%v panel=%g caret=%d revision=%d want=%d", e.Focused(), r.mathHidden, r.mathPanel, e.Caret, e.Revision(), rev)
			}
		})
	}
}

func TestDisplayMathPreviewUsesReadOnlySelectionHighlight(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no writing surface")
	}
	r := e.rows[1]
	x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop
	leftX, ruleY := int(bounds.X+r.rect.X+10), int(y-1)
	before := tt.Image()
	tt.ClickAt(x, y+8)
	selected := tt.Image()
	color := selected.RGBAAt(int(x), ruleY)
	if color == before.RGBAAt(int(x), ruleY) || selected.RGBAAt(leftX, ruleY) != before.RGBAAt(leftX, ruleY) || len(e.BlockSelection()) != 0 {
		t.Fatal("selection should highlight just the formula without selecting the whole block")
	}
	e.SetReadOnly(true)
	e.SetSelection(r.leaf.Start, r.leaf.End)
	tt.Frame()
	if locked := tt.Image().RGBAAt(int(x), ruleY); locked != color {
		t.Fatalf("preview highlight %v differs from read-only selection %v", color, locked)
	}
}

func TestDisplayMathClickSelectionIsLimitedToTheTarget(t *testing.T) {
	e, tt := newTester(integralMarkdown + "\n\n$$\nx^2\n$$")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click := func(i int) {
		t.Helper()
		bounds, ok := tt.Find("文档")
		if !ok {
			t.Fatal("no writing surface")
		}
		r := e.rows[i]
		tt.ClickAt(bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8)
	}
	click(0)
	click(1)
	if !e.rows[0].mathHidden || !e.rows[1].mathHidden || e.sourcePreview.id != e.rows[1].leaf.Block.ID {
		t.Fatal("clicking a different formula should move the selection without opening either formula")
	}
	e.SetReadOnly(true)
	tt.Frame()
	click(1)
	click(1)
	if !e.rows[1].mathHidden || e.rows[1].mathPanel != 0 {
		t.Fatal("double click opened a read-only formula")
	}
}

func TestDisplayMathSourceDragSelection(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	bounds, _ := tt.Find("文档")
	r := e.rows[1]
	x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	r = e.rows[1]
	if r.mathHidden || r.mathPanel == 0 {
		t.Fatal("source did not open")
	}
	const selected = "x^2"
	start := strings.Index(integralSource, selected)
	end := start + len(selected)
	a, z := r.layout.Caret(start), r.layout.Caret(end)
	x, y = bounds.X+r.x, bounds.Y+r.y
	sampleX, sampleY := int(x+(a.X+z.X)/2), int(y+a.Y+a.H-2)
	before := tt.Image().RGBAAt(sampleX, sampleY)
	tt.Press(x+a.X, y+a.Y+a.H/2)
	tt.Move(x+z.X, y+z.Y+z.H/2)
	tt.Release(x+z.X, y+z.Y+z.H/2)
	if got := e.Selection().Range; got.Start != r.leaf.Start+start || got.End != r.leaf.Start+end {
		t.Fatalf("wrong source selection: %+v", got)
	}
	if after := tt.Image().RGBAAt(sampleX, sampleY); after == before {
		t.Fatal("source selection is not visible above the editing card")
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != selected {
		t.Fatalf("copied %q, want %q", got, selected)
	}
}

func TestSubstackMathEditingAndRoundTrip(t *testing.T) {
	const source = `r(x)=\prod_{\substack{p\le A\\ p\text{ 为素数}\\p\mid x}}p,`
	const md = "Before $" + source + "$ after.\n\n$$\n" + source + "\n$$"
	e, tt := newTester(md)
	check := func(e *Editor) {
		t.Helper()
		if len(e.rows) != 2 || len(e.rows[0].layout.objects) != 1 || e.rows[1].math == nil || e.rows[1].mathErr != "" {
			t.Fatal("expected the substack to render inline and as display math")
		}
		o := e.rows[0].layout.objects[0]
		if o.box == nil || e.rows[1].leaf.Block.Text() != source {
			t.Fatal("formula source did not survive import")
		}
		for _, box := range []*tex.Box{o.box, e.rows[1].math} {
			var rowBaselines []float32
			for _, op := range box.Ops {
				if op.Error {
					t.Fatalf("unrendered TeX command %q", op.Text)
				}
				if op.Text == "≤" || op.Text == " 为素数" || op.Text == "∣" {
					rowBaselines = append(rowBaselines, op.Y)
				}
			}
			if len(rowBaselines) != 3 || rowBaselines[0] >= rowBaselines[1] || rowBaselines[1] >= rowBaselines[2] {
				t.Fatalf("expected three distinct rows, got baselines %v", rowBaselines)
			}
		}
	}
	check(e)
	r := e.rows[0]
	o := r.layout.objects[0]
	bounds, _ := tt.Find("文档")
	tt.ClickAt(bounds.X+r.x+o.rect.X+o.rect.W/2, bounds.Y+r.y+o.rect.Y+o.rect.H/2)
	tt.Frame()
	if e.inlineMath.blockID != r.leaf.Block.ID || e.inlineMath.source != source {
		t.Fatal("click did not reveal the original substack's inline source")
	}
	e.SetSelection(r.leaf.End, r.leaf.End)
	tt.Frame()
	tt.Type("!")
	out := ExportMarkdown(e.Doc)
	if !strings.Contains(out, "$"+source+"$ after.!") {
		t.Fatalf("editing prose escaped the formula's line breaks: %q", out)
	}
	roundTrip, _ := newTester(out)
	check(roundTrip)
}

func TestMathAccentsHaveVisibleClearance(t *testing.T) {
	for _, src := range []string{`\vec{F}`, `\hat\theta`, `\hat{x}`, `\boldsymbol{\hat\theta}`} {
		t.Run(src, func(t *testing.T) {
			ed := New("")
			formula, err := tex.LayoutInline(src, 20, ed.mathMeasurer())
			if err != nil {
				t.Fatal(err)
			}
			theme := ui.LightTheme()
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Size(80, 64).Background(ui.RGB(255, 255, 255)).Draw(func(p *ui.Painter, bounds ui.Rect) {
					ed.paintFormula(p, formula, bounds.X+24, bounds.Y+40, theme)
				})
			}, 80, 64)
			for _, scale := range []float32{1, 2} {
				tt.SetScale(scale)
				tt.Frame()
				img := tt.Image()
				gaps := formulaInkGaps(img, 0, img.Bounds().Dx())
				if len(gaps) != 1 || gaps[0] > int(4*scale) {
					t.Fatalf("at %.0fx, want a small gap between the accent and its base; got %v", scale, gaps)
				}
			}
		})
	}
}

func formulaInkGaps(img *image.RGBA, left, right int) []int {
	prev := -1
	var gaps []int
	for y := range img.Bounds().Dy() {
		for x := left; x < right; x++ {
			if img.RGBAAt(x, y).R < 200 {
				if prev >= 0 && y > prev+1 {
					gaps = append(gaps, y-prev-1)
				}
				prev = y
				break
			}
		}
	}
	return gaps
}

func TestMathFractionsHaveVisibleClearance(t *testing.T) {
	for _, src := range []string{`b=\frac{1}{\sqrt3}`, `\frac{k}{\theta}`} {
		t.Run(src, func(t *testing.T) {
			ed := New("")
			for _, mode := range []struct {
				size   float32
				layout func(string, float32, tex.Measure) (tex.Box, error)
			}{
				{16 * 1.1, tex.LayoutInline},
				{mathSize, tex.Layout},
			} {
				formula, err := mode.layout(src, mode.size, ed.mathMeasurer())
				if err != nil {
					t.Fatal(err)
				}
				bar := formula.Ops[len(formula.Ops)-1]
				if bar.Kind != "rule" {
					t.Fatalf("fraction bar missing: %+v", bar)
				}
				const originX, originY = 16, 40
				theme := ui.LightTheme()
				tt := ui.NewTester(func(c *ui.Context) {
					ui.Box(c).Size(100, 80).Background(ui.RGB(255, 255, 255)).Draw(func(p *ui.Painter, bounds ui.Rect) {
						ed.paintFormula(p, formula, bounds.X+originX, bounds.Y+originY, theme)
					})
				}, 100, 80)
				for _, scale := range []float32{1, 2} {
					tt.SetScale(scale)
					tt.Frame()
					left := int(math.Ceil(float64((originX + bar.X) * scale)))
					right := int((originX + bar.X + bar.W) * scale)
					if gaps := formulaInkGaps(tt.Image(), left, right); len(gaps) != 2 {
						t.Fatalf("size %.2f at %.0fx: want visible gaps above and below the fraction bar, got %v", mode.size, scale, gaps)
					}
				}
			}
		})
	}
}

func TestBoxedBorderKeepsPixelWidthAtFractionalOffsets(t *testing.T) {
	formula, err := tex.Layout(`\boxed{}`, 24, tex.Measure{Text: func(_ tex.Face, _ string, size float32, _, _ bool) (float32, float32, float32) {
		return size * 0.5, size * 0.8, size * 0.2
	}})
	if err != nil {
		t.Fatal(err)
	}
	ed := New("")
	theme := ui.LightTheme()
	baseline := float32(40)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(100, 80).Background(ui.RGB(255, 255, 255)).Draw(func(p *ui.Painter, bounds ui.Rect) {
			ed.paintFormula(p, formula, bounds.X+26, bounds.Y+baseline, theme)
		})
	}, 100, 80)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		tt.SetScale(scale)
		want := int(math.Round(float64(scale)))
		for offset := range 8 {
			baseline = 40 + float32(offset)/(8*scale)
			tt.Frame()
			image := tt.Image()
			sampleX := int((26 + formula.W/2) * scale)
			top, bottom := 0, 0
			for pixelY := range image.Bounds().Dy() {
				if image.RGBAAt(sampleX, pixelY).R >= 128 {
					continue
				}
				if float32(pixelY) < baseline*scale {
					top++
				} else {
					bottom++
				}
			}
			if top != want || bottom != want {
				t.Fatalf("scale %g, offset %d: border thickness top=%d bottom=%d, want %d pixels each", scale, offset, top, bottom, want)
			}
		}
	}
}

func TestScaledVerticalArrayRulesStayVisible(t *testing.T) {
	ed := New("")
	theme := ui.LightTheme()
	for _, tc := range []struct {
		name string
		op   tex.Op
	}{
		{"solid", tex.Op{Kind: "rule", X: 20, Y: -40, W: 1, H: 80}},
		{"dashed", tex.Op{Kind: "dash-v", X: 20, Y: -40, W: 1, H: 80}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := tex.Box{W: 40, Ascent: 40, Descent: 40, Ops: []tex.Op{tc.op}}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Size(60, 60).Background(ui.RGB(255, 255, 255)).Draw(func(p *ui.Painter, bounds ui.Rect) {
					ed.paintFormulaScaled(p, box, bounds.X+10, bounds.Y+30, 0.3, theme)
				})
			}, 60, 60)
			tt.SetScale(1)
			tt.Frame()
			img := tt.Image()
			darkest := uint8(255)
			for py := 18; py < 42; py++ {
				for px := 14; px <= 18; px++ {
					darkest = min(darkest, img.RGBAAt(px, py).R)
				}
			}
			// At 0.3x without hairline clamping, a 1px vertical rule becomes 0.3px wide
			// and stays pale (>160); clamping its thickness to 0.85 keeps it clearly dark.
			if darkest > 100 {
				t.Fatalf("%s vertical rule faded at 0.3x scale: darkest R=%d", tc.name, darkest)
			}
		})
	}
}

func TestMathFenceTyping(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	tt.Type("$$")
	tt.Key(0, ui.KeyEnter)
	tt.Type(integralSource)
	tt.Key(0, ui.KeyEnter)
	tt.Type("$$")
	tt.Key(0, ui.KeyEnter)
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[0].Kind != "math" || e.Doc.Blocks[0].Text() != integralSource || !e.rows[0].mathHidden {
		t.Fatal("typed fences did not produce a rendered formula")
	}
}

func TestBareModStaysRenderableWhileTyping(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	typeKeys(tt, "$$")
	typeKeys(tt, `\mod`)
	if r := e.rows[0]; r.math == nil || r.mathErr != "" || len(r.math.Ops) != 1 || r.math.Ops[0].Text != "mod" {
		t.Fatalf("bare \\mod must render while editing: %+v", r)
	}
	const suffix = ` p^2`
	typeKeys(tt, suffix)
	tt.Key(0, ui.KeyTab)
	if r := e.rows[0]; r.math == nil || r.mathErr != "" || len(r.math.Ops) != 3 || r.leaf.Block.Text() != `\mod`+suffix {
		t.Fatalf("modulus must render after leaving the source: %+v", r)
	}
}

func TestMathPasteContexts(t *testing.T) {
	for _, kind := range []string{"paragraph", "code", "raw", "math", "cell"} {
		t.Run(kind, func(t *testing.T) {
			e, tt := newTester("")
			if kind == "cell" {
				e.Engine.Insert(document.Table(1, 1))
			} else {
				e.Engine.SetKind(kind, 0)
			}
			focus(e, tt)
			tt.SetClipboardData(transfer.New(transfer.NewItem(
				transfer.Bytes(transfer.Text, []byte(integralMarkdown)),
				transfer.Bytes(transfer.HTML, []byte("<pre><code>"+integralMarkdown+"</code></pre>")),
			)))
			tt.Key(ui.Cmd, ui.KeyV)
			got := e.Engine.LeafAt(e.Caret).Block
			want := integralMarkdown
			if kind == "paragraph" || kind == "math" {
				want = integralSource
				if got.Kind != "math" {
					t.Fatal("formula lost its block type")
				}
			}
			if got.Text() != want {
				t.Fatalf("paste into %s: %q", kind, got.Text())
			}
		})
	}
	for _, source := range []string{"$$\nx^2", "Price $5 and $6", "```tex\n" + integralMarkdown + "\n```", "`$$x^2$$`"} {
		if pastedMath(source) != nil {
			t.Errorf("interpreted literal text as math: %q", source)
		}
	}
	for _, source := range []string{integralMarkdown, strings.ReplaceAll(integralMarkdown, "\n", "\r\n"), `\[x^2\]`, "Before\n\n" + integralMarkdown + "\n\nAfter"} {
		if pastedMath(source) == nil {
			t.Errorf("did not recognize formula: %q", source)
		}
	}
}

func TestMathMovesWithPrecedingText(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown)
	focus(e, tt)
	e.SetSelection(6, 6)
	tt.Frame()
	tt.Type(strings.Repeat(" more text", 24))
	pixels := append([]byte(nil), tt.Image().Pix...)
	e.ready = false
	tt.Frame()
	if !bytes.Equal(pixels, tt.Image().Pix) {
		t.Fatal("formula did not move with the paragraph during incremental layout")
	}
}

func TestMathFitsNarrowPagesAndPrintsWithoutSource(t *testing.T) {
	e, tt := newTester("$$\n" + strings.Repeat("x+", 60) + "1\n$$")
	tt.SetSize(320, 650)
	focus(e, tt)
	tt.Frame()
	r := e.rows[0]
	if r.math.W*r.mathScale > r.rect.W-2*mathPaddingX+.01 {
		t.Fatal("preview overflows the narrow page")
	}
	e.Paginate(Options{Width: 320, Theme: &e.cacheTheme}, 600)
	if !e.rows[0].mathHidden || e.rows[0].mathPanel != 0 || len(e.PageText(0, 600)) != 0 {
		t.Fatal("printing included formula editing chrome or source")
	}
}

func TestMathErrorRecoversWhileEditing(t *testing.T) {
	e, tt := newTester("$$\n\\frac{a}\n$$")
	if e.rows[0].mathError == nil || e.rows[0].mathHidden {
		t.Fatal("invalid formula hid its source or error")
	}
	focus(e, tt)
	e.SetSelection(e.Len(), e.Len())
	tt.Frame()
	tt.Type("{b}")
	if e.rows[0].mathError != nil || e.rows[0].math == nil {
		t.Fatal("corrected formula did not recover its preview")
	}
	if got := ExportMarkdown(e.Doc); got != "$$\n\\frac{a}{b}\n$$\n" {
		t.Fatalf("formula export changed the source: %q", got)
	}
}

func TestPasteIntegralMarkdown(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	before := e.Doc.Clone()
	tt.SetClipboard(integralMarkdown)
	tt.Key(ui.Cmd, ui.KeyV)
	if len(e.Doc.Blocks) != 1 || e.Doc.Blocks[0].Kind != "math" || e.Doc.Blocks[0].Text() != integralSource {
		t.Fatalf("paste left the formula as text: %+v", e.Doc.Blocks)
	}
	if e.rows[0].math == nil {
		t.Fatal("pasted formula has no preview")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !reflect.DeepEqual(e.Doc, before) {
		t.Fatal("paste was not undone in one step")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if e.Doc.Blocks[0].Kind != "math" {
		t.Fatal("redo lost the formula")
	}
}

func TestCopySingleMathBlock(t *testing.T) {
	e, tt := newTester(integralMarkdown + "\n\nDestination")
	focus(e, tt)
	e.SetSelection(0, ui.UTF16Len(integralSource))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	e.SetSelection(e.Len(), e.Len())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	blocks := e.Doc.Blocks
	if len(blocks) != 3 || blocks[1].Text() != "Destination" || blocks[2].Kind != "math" || blocks[2].Text() != integralSource {
		t.Fatalf("copy lost the math block: %+v", blocks)
	}
}

func TestDoubleDollarPredictsDisplayMath(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)

	// 1. Typing a single "$" on an empty paragraph predicts inline math.
	typeKeys(tt, "$")
	if e.Doc.Blocks[0].Kind != "paragraph" || e.inlineMath.blockID == "" || e.Text() != "$$" {
		t.Fatalf("single $ did not predict inline math: kind=%s inline=%+v text=%q", e.Doc.Blocks[0].Kind, e.inlineMath, e.Text())
	}

	// 2. Typing the second "$" immediately promotes to a display math card.
	typeKeys(tt, "$")
	if e.Doc.Blocks[0].Kind != "math" || e.Doc.Blocks[0].Text() != "" || e.rows[0].mathHidden || e.rows[0].mathPanel == 0 {
		t.Fatalf("second $ did not open display math card: kind=%s text=%q row=%+v", e.Doc.Blocks[0].Kind, e.Doc.Blocks[0].Text(), e.rows[0])
	}

	// 3. Typing TeX updates the live preview, and Tab exits to a paragraph below.
	typeKeys(tt, "a_x=b_y")
	if e.rows[0].math == nil || e.rows[0].mathErr != "" {
		t.Fatalf("display math preview failed: err=%q math=%v", e.rows[0].mathErr, e.rows[0].math)
	}
	tt.Key(0, ui.KeyTab)
	if !e.rows[0].mathHidden || len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
		t.Fatalf("Tab did not exit display math to a new paragraph: blocks=%+v hidden=%v", e.Doc.Blocks, e.rows[0].mathHidden)
	}

	// 4. Typing "$$" then Backspace rolls back to literal "$$", and typing "$" makes "$$$".
	typeKeys(tt, "$$")
	if e.Doc.Blocks[1].Kind != "math" {
		t.Fatalf("expected second paragraph to promote to math: %+v", e.Doc.Blocks[1])
	}
	tt.Key(0, ui.KeyBackspace)
	if e.Doc.Blocks[1].Kind != "paragraph" || e.Doc.Blocks[1].Text() != "$$" {
		t.Fatalf("Backspace did not roll back $$ fence: kind=%s text=%q", e.Doc.Blocks[1].Kind, e.Doc.Blocks[1].Text())
	}
	typeKeys(tt, "$")
	if e.Doc.Blocks[1].Kind != "paragraph" || e.Doc.Blocks[1].Text() != "$$$" {
		t.Fatalf("typing $ after rollback did not stay literal: kind=%s text=%q", e.Doc.Blocks[1].Kind, e.Doc.Blocks[1].Text())
	}

	// 5. Escape rolls back "$$" to literal "$$"; completing " a_x=b_y $$" compiles live and Enter exits below.
	tt.Key(0, ui.KeyEnter)
	typeKeys(tt, "$$")
	if e.Doc.Blocks[2].Kind != "math" {
		t.Fatalf("expected third paragraph to promote to math: %+v", e.Doc.Blocks[2])
	}
	tt.Key(0, ui.KeyEscape)
	if e.Doc.Blocks[2].Kind != "paragraph" || e.Doc.Blocks[2].Text() != "$$" {
		t.Fatalf("Escape did not roll back $$ fence: kind=%s text=%q", e.Doc.Blocks[2].Kind, e.Doc.Blocks[2].Text())
	}
	typeKeys(tt, " a_x=b_y $$")
	if e.Doc.Blocks[2].Kind != "math" || e.Doc.Blocks[2].Text() != "a_x=b_y" || e.rows[2].math == nil {
		t.Fatalf("single-line $$ a_x=b_y $$ did not live compile: block=%+v row=%+v", e.Doc.Blocks[2], e.rows[2])
	}
	tt.Key(0, ui.KeyEnter)
	if len(e.Doc.Blocks) != 4 || e.Doc.Blocks[3].Kind != "paragraph" || e.Engine.LeafAt(e.Caret).Block.ID != e.Doc.Blocks[3].ID {
		t.Fatalf("Enter after single-line math compile did not move caret below: blocks=%+v caret=%d", e.Doc.Blocks, e.Caret)
	}

	// 6. With NoAutoPair enabled, typing "$$ " still opens a display math block.
	e2 := New("")
	tt2 := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e2, Options{Width: w, Theme: c.Theme(), NoAutoPair: true})
	}, 900, 650)
	tt2.Frame()
	focus(e2, tt2)
	typeKeys(tt2, "$$ ")
	if e2.Doc.Blocks[0].Kind != "math" || e2.rows[0].mathHidden {
		t.Fatalf("NoAutoPair $$ + space did not open display math: kind=%s row=%+v", e2.Doc.Blocks[0].Kind, e2.rows[0])
	}
}

func TestDisplayMathTagRendersFlushRight(t *testing.T) {
	if err := loadMathFonts(); err != nil {
		t.Fatal(err)
	}
	e, _ := newTester("$$\nE = mc^2 \\tag{3.1}\n$$")
	if len(e.rows) != 1 || e.rows[0].math == nil || e.rows[0].mathErr != "" {
		t.Fatalf("tagged formula failed to lay out: %+v", e.rows)
	}
	box := e.rows[0].math
	if box.W != e.rows[0].rect.W {
		t.Fatalf("expected tagged formula box to span column width %v, got %v", e.rows[0].rect.W, box.W)
	}
	var sawTag bool
	for _, op := range box.Ops {
		if op.Error {
			t.Fatalf("unexpected error token in tagged formula: %q", op.Text)
		}
		if op.Text == "3.1" && op.X > box.W*0.85 {
			sawTag = true
		}
	}
	if !sawTag {
		t.Fatalf("expected right-aligned tag '3.1' near right edge of box (%v), ops=%+v", box.W, box.Ops)
	}
}

func TestTableInlineFormulasAutoSizeAndExpandWithWindow(t *testing.T) {
	if err := loadMathFonts(); err != nil {
		t.Fatal(err)
	}
	md := strings.Join([]string{
		"| 个体 | 相对阶 | 名义输出方程 | 指令上限候选值 |",
		"| --- | --- | --- | --- |",
		`| 1 | 1 | $\dot{y}_1 = -0.6y_1 + a_1 u_1$ | 2.0 |`,
		`| 2 | 2 | $\ddot{y}_2 = -0.4y_2 - 0.8\dot{y}_2 + a_2 u_2$ | 2.5 |`,
		`| 3 | 3 | $y_3^{(3)} = -0.2y_3 - 0.6\dot{y}_3 - 0.9\ddot{y}_3 + a_3 u_3$ | 3.0 |`,
	}, "\n")
	e, _ := newTester(md)
	tblID := e.Doc.Blocks[0].ID
	d, ok := e.tableDecoration(tblID)
	if !ok || len(d.cols) != 5 {
		t.Fatalf("unexpected table decoration: %+v", d)
	}
	col0W := d.cols[1] - d.cols[0]
	col2W := d.cols[3] - d.cols[2]
	if col2W <= col0W*2 {
		t.Fatalf("formula column did not receive content-aware width: col0=%v col2=%v", col0W, col2W)
	}
	for _, r := range e.rows {
		if r.layout == nil {
			continue
		}
		for _, o := range r.layout.objects {
			if o.box != nil && o.scale < 0.999 {
				t.Fatalf("table formula scaled down (%v) despite ample table width: %+v", o.scale, d.cols)
			}
		}
	}

	// A multi-formula wide table expands past the 820 prose column when the window widens.
	wideMD := strings.Join([]string{
		"| 编号 | 状态动态方程 | 观测输出方程 | 鲁棒控制律 | 稳定性判据 |",
		"| --- | --- | --- | --- | --- |",
		`| 1 | $x_{k+1} = A_1 x_k + B_1 u_k + E_1 w_k + d_k$ | $y_k = C_1 x_k + D_1 u_k + F_1 v_k$ | $u_k = -K_1 \hat{x}_k + G_1 r_k - H_1 \hat{d}_k$ | $V(x_{k+1}) - V(x_k) \le -\alpha \|x_k\|^2$ |`,
	}, "\n")
	ew, ttw := newTester(wideMD)
	ttw.SetSize(960, 650)
	ttw.Frame()
	dNarrow, _ := ew.tableDecoration(ew.Doc.Blocks[0].ID)

	ttw.SetSize(1400, 650)
	ttw.Frame()
	dWide, _ := ew.tableDecoration(ew.Doc.Blocks[0].ID)
	if dWide.rect.W <= dNarrow.rect.W+100 {
		t.Fatalf("widening window did not expand wide formula table: narrow=%v wide=%v", dNarrow.rect.W, dWide.rect.W)
	}
}
