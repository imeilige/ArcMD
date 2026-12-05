package tex

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestArrayColumnAlignmentAndRules(t *testing.T) {
	b := layout(t, `\begin{array}{l|c|r} aa & bb & cc \\ \hline x & y & z \end{array}`)
	if got := strings.Join(texts(b), ""); got != "aabbccxyz" {
		t.Fatalf("array text = %q", got)
	}
	var glyphs []Op
	var horizontal, vertical []Op
	for _, op := range b.Ops {
		switch {
		case op.Kind == "text":
			glyphs = append(glyphs, op)
		case op.Kind == "rule" && op.W > op.H:
			horizontal = append(horizontal, op)
		case op.Kind == "rule":
			vertical = append(vertical, op)
		}
	}
	if len(horizontal) != 1 || len(vertical) != 2 {
		t.Fatalf("wanted two vertical rules and one hline, got %+v, %+v", vertical, horizontal)
	}
	// The shorter cell stays at the left, advances halfway, or advances by a full letter.
	letter := glyphs[1].X - glyphs[0].X
	for j, offset := range []float32{0, letter / 2, letter} {
		if dx := glyphs[6+j].X - glyphs[2*j].X; dx < offset-0.001 || dx > offset+0.001 {
			t.Errorf("column %d is misaligned by %g; want %g", j, dx, offset)
		}
	}
	h := horizontal[0]
	if h.W != b.W || h.Y <= glyphs[0].Y+4 || h.Y+h.H >= glyphs[6].Y-16 {
		t.Fatalf("hline must span the grid between rows: %+v", h)
	}
	for j, v := range vertical {
		if v.X <= glyphs[2*j+1].X+10 || v.X+v.W >= glyphs[2*j+2].X || v.Y != -b.Ascent || v.H != b.Ascent+b.Descent {
			t.Fatalf("vertical rule does not separate the columns: %+v", v)
		}
	}
}

func TestArrayOuterAndRepeatedRules(t *testing.T) {
	b := layout(t, `\begin{array}{|c||c|}\hline\hline a & b \\ \hline\end{array}`)
	if strings.Join(texts(b), "") != "ab" || kinds(b, "rule") != 7 {
		t.Fatalf("bad outer or repeated rules: %+v", b.Ops)
	}
}

func TestArrayKeepsCellsWithIncompleteOrUnsupportedFormat(t *testing.T) {
	legacy := layout(t, `\begin{matrix}a & b\end{matrix}`)
	for _, spec := range []string{"", `p{2em}`, `>{\bfseries}c`, `c@{+}c`, `*{bad}{c}`, `*{1048576}{c}`} {
		t.Run(spec, func(t *testing.T) {
			if got := layout(t, `\begin{array}{`+spec+`}a & b\end{array}`); !reflect.DeepEqual(got, legacy) {
				t.Fatalf("want legacy matrix layout, got %+v", got)
			}
			const cells = `aa & b \\ \hline x & y & z`
			b := layout(t, `\begin{array}{`+spec+`}`+cells+`\end{array}`)
			want := layout(t, `\begin{array}{}`+cells+`\end{array}`)
			if !reflect.DeepEqual(b, want) || strings.Join(texts(b), "") != "aabxyz" || kinds(b, "rule") != 1 {
				t.Fatalf("fallback must keep the cells and horizontal rule: %+v", b.Ops)
			}
		})
	}
	b := layout(t, `\begin{array}{r|} aa & bb \\ x & y & z \end{array}`)
	if strings.Join(texts(b), "") != "aabbxyz" || kinds(b, "rule") != 1 {
		t.Fatalf("extra columns must not discard declared rules or cells: %+v", b.Ops)
	}
	var glyphs []Op
	for _, op := range b.Ops {
		if op.Kind == "text" {
			glyphs = append(glyphs, op)
		}
	}
	letter := glyphs[1].X - glyphs[0].X
	if !arrayNear(glyphs[4].X-glyphs[0].X, letter) || !arrayNear(glyphs[5].X-glyphs[2].X, letter/2) || glyphs[6].X <= glyphs[5].X {
		t.Fatalf("want right-aligned declared column followed by centered extra columns: %+v", glyphs)
	}
	if _, err := Layout(`\begin{array}{c@{}c}a&b`, 20, fixed); err == nil {
		t.Fatal("a missing end must still report a syntax error")
	}
}

func TestArrayRepeatedColumnsAndGapOverrides(t *testing.T) {
	const cells = `aa & ab & bc \\  d & e & f \end{array}`
	for _, pair := range [][2]string{{`*{3}{c}`, `ccc`}, {`*{2}{r@{}*{1}{|c}}l`, `r@{}|cr@{}|cl`}} {
		a := layout(t, `\begin{array}{`+pair[0]+`}`+cells)
		b := layout(t, `\begin{array}{`+pair[1]+`}`+cells)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s should lay out as %s", pair[0], pair[1])
		}
	}
	plain := layout(t, `\begin{array}{cc} a & b \end{array}`)
	tight := layout(t, `\begin{array}{c@{}c} a & b \end{array}`)
	noEdges := layout(t, `\begin{array}{@{}c@{}c@{}} a & b \end{array}`)
	wider := layout(t, `\begin{array}{c@{\qquad}c} a & b \end{array}`)
	if !arrayNear(plain.W-tight.W, 20) || !arrayNear(tight.W-noEdges.W, 20) || !arrayNear(wider.W-plain.W, 20) || !arrayNear(tight.Ops[1].X-tight.Ops[0].X, noEdges.W/2) {
		t.Fatalf("@ spacing must replace the default gaps: plain=%g tight=%g noEdges=%g wider=%g", plain.W, tight.W, noEdges.W, wider.W)
	}
}

func TestArrayDashedRules(t *testing.T) {
	b := layout(t, `\begin{array}{c:c} a & b \\ \hdashline \hline c & d \end{array}`)
	if got := strings.Join(texts(b), ""); got != "abcd" {
		t.Fatalf("text = %q", got)
	}
	var horizontal, vertical Op
	for _, op := range b.Ops {
		switch op.Kind {
		case "dash-h":
			horizontal = op
		case "dash-v":
			vertical = op
		}
	}
	if kinds(b, "rule") != 1 || kinds(b, "dash-h") != 1 || kinds(b, "dash-v") != 1 || horizontal.W != b.W || vertical.H <= 0 {
		t.Fatalf("want one op for each solid or dashed rule: %+v", b.Ops)
	}
	for _, rule := range []Op{horizontal, vertical} {
		var count int
		var previousEnd float32
		rule.DashRects(func(x, y, w, h float32) {
			if x < rule.X || y < rule.Y || w <= 0 || h <= 0 || x+w > rule.X+rule.W+0.001 || y+h > rule.Y+rule.H+0.001 {
				t.Fatalf("dash outside rule: (%g, %g, %g, %g) in %+v", x, y, w, h, rule)
			}
			start, end := x, x+w
			if rule.Kind == "dash-v" {
				start, end = y, y+h
			}
			if count > 0 && start <= previousEnd {
				t.Fatal("adjacent dashes must have a gap")
			}
			count++
			previousEnd = end
		})
		if count < 2 {
			t.Fatal("dashed rule must draw multiple dashes")
		}
	}
}

func TestWideArrayWithRepeatedPreambleAndRaggedRows(t *testing.T) {
	const rows, cols = 18, 12
	const spec = `|*{3}{r:c@{}}l|l|c|`
	const expanded = `|r:c@{}r:c@{}r:c@{}l|l|c|`
	var body strings.Builder
	body.WriteString(`\hline `)
	cells := 0
	for row := range rows {
		width := cols - row%4
		for col := range width {
			if col > 0 {
				body.WriteByte('&')
			}
			fmt.Fprintf(&body, `x_{%d,%d}`, row+1, col+1)
			cells++
		}
		body.WriteString(`\\ `)
		if row%3 == 2 {
			body.WriteString(`\hdashline `)
		}
	}
	body.WriteString(`\hline \end{array}`)
	b := layout(t, `\begin{array}{`+spec+`}`+body.String())
	if want := layout(t, `\begin{array}{`+expanded+`}`+body.String()); !reflect.DeepEqual(b, want) {
		t.Fatal("repeated preamble does not match the expanded form")
	}
	if got := strings.Count(strings.Join(texts(b), ""), "x"); got != cells {
		t.Fatalf("rendered %d of %d cells", got, cells)
	}
	for _, op := range b.Ops {
		if op.Error {
			t.Fatalf("unsupported operation: %+v", op)
		}
		switch op.Kind {
		case "rule", "dash-h", "dash-v":
			if op.X < -0.001 || op.X+op.W > b.W+0.001 || op.Y < -b.Ascent-0.001 || op.Y+op.H > b.Descent+0.001 {
				t.Fatalf("rule outside the grid: %+v", op)
			}
		}
	}
}

func arrayNear(got, want float32) bool {
	return math.Abs(float64(got-want)) < 0.001
}

func TestArrayNegativeGapClampsOriginAndWidth(t *testing.T) {
	b := layout(t, `\left(\begin{array}{c*{20}{@{\!}}c}\hline 1 & 2 \\ \hline\end{array}\right)`)
	if b.W <= 0 {
		t.Fatalf("expected positive delimited array width, got %v", b.W)
	}
	var outlines []float32
	for _, op := range b.Ops {
		if op.Kind == "outline" {
			outlines = append(outlines, op.X)
		}
		if op.Kind == "rule" && (op.X < -0.001 || op.W <= 0 || op.X+op.W > b.W+0.001) {
			t.Fatalf("rule out of bounds: %+v in box W=%v", op, b.W)
		}
	}
	if len(outlines) != 2 || outlines[1] <= outlines[0] {
		t.Fatalf("expected right delimiter after left delimiter, got %v", outlines)
	}

	wide := layout(t, `\begin{array}{c*{8}{@{\!}}c}\text{longcell} & x\end{array}`)
	first := layout(t, `\text{longcell}`)
	if wide.W+0.001 < first.W {
		t.Fatalf("array width %v truncated wider first column %v", wide.W, first.W)
	}
}
