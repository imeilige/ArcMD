package tex

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type arrayFormat struct {
	align      []alignment
	boundaries []arrayBoundary
	horizontal []string
}

type arrayBoundary struct {
	rules  string
	gap    float32
	setGap bool
}

type arrayColumnToken struct {
	kind byte
	gap  float32
}

func parseArrayFormat(spec string) *arrayFormat {
	f := &arrayFormat{}
	var buf [24]arrayColumnToken
	tokens, ok := arrayColumnTokens(spec, 0, buf[:0])
	if !ok {
		// Older versions ignored the preamble. Keep displaying the cells when it is unsupported.
		return f
	}
	var columns int
	for _, token := range tokens {
		if token.kind == 'l' || token.kind == 'c' || token.kind == 'r' {
			columns++
		}
	}
	if columns == 0 {
		return f
	}
	f.align = make([]alignment, 0, columns)
	f.boundaries = make([]arrayBoundary, columns+1)
	for _, token := range tokens {
		b := &f.boundaries[len(f.align)]
		switch token.kind {
		case '@':
			b.gap += token.gap
			b.setGap = true
			continue
		case '|':
			b.rules += "|"
			continue
		case ':':
			b.rules += ":"
			continue
		}
		align := alignCenter
		switch token.kind {
		case 'l':
			align = alignLeft
		case 'r':
			align = alignRight
		}
		f.align = append(f.align, align)
	}
	return f
}

func arrayColumnTokens(spec string, depth int, tokens []arrayColumnToken) ([]arrayColumnToken, bool) {
	// Repetition can expand a short preamble into arbitrarily many columns or rules.
	const maxTokens = 1024
	if depth >= maxNestingDepth {
		return nil, false
	}
	p := parser{src: spec}
	for p.pos < len(spec) {
		kind := p.peek()
		switch kind {
		case 'l', 'c', 'r', '|', ':', '@':
			p.pos++
			token := arrayColumnToken{kind: kind}
			if kind == '@' {
				arg, ok := p.arraySpecGroup()
				if !ok {
					return nil, false
				}
				token.gap, ok = arrayGap(arg)
				if !ok {
					return nil, false
				}
			}
			tokens = append(tokens, token)
			if len(tokens) > maxTokens {
				return nil, false
			}
		case '*':
			p.pos++
			countSpec, ok := p.arraySpecGroup()
			if !ok {
				return nil, false
			}
			count, err := strconv.Atoi(strings.TrimSpace(countSpec))
			if err != nil || count < 0 {
				return nil, false
			}
			pattern, ok := p.arraySpecGroup()
			if !ok {
				return nil, false
			}
			part, ok := arrayColumnTokens(pattern, depth+1, nil)
			if !ok {
				return nil, false
			}
			if len(part) == 0 {
				continue
			}
			if count > (maxTokens-len(tokens))/len(part) {
				return nil, false
			}
			for range count {
				tokens = append(tokens, part...)
			}
		default:
			r, n := utf8.DecodeRuneInString(spec[p.pos:])
			if !unicode.IsSpace(r) {
				return nil, false
			}
			p.pos += n
		}
	}
	return tokens, true
}

func (p *parser) arraySpecGroup() (string, bool) {
	p.skipSpace()
	if p.peek() != '{' {
		return "", false
	}
	s, err := p.rawArgument()
	return s, err == nil
}

func arrayGap(src string) (float32, bool) {
	p := parser{src: src}
	var gap float32
	p.skipSpace()
	for p.pos < len(p.src) {
		if p.peek() != '\\' {
			return 0, false
		}
		space, ok := spaces[p.command()]
		if !ok {
			return 0, false
		}
		gap += space
		p.skipSpace()
	}
	return gap, true
}

func (p *parser) arrayRowRules() string {
	var first string
	var repeated strings.Builder
	for {
		p.skipSpace()
		pos := p.pos
		var rule string
		if p.peek() == '\\' {
			switch p.command() {
			case "hline":
				rule = "|"
			case "hdashline":
				rule = ":"
			}
		}
		if rule == "" {
			p.pos = pos
			if repeated.Len() == 0 {
				return first
			}
			return repeated.String()
		}
		if first == "" {
			first = rule
			continue
		}
		if repeated.Len() == 0 {
			repeated.WriteString(first)
		}
		repeated.WriteString(rule)
	}
}

func arrayRuleBand(count int, th float32) float32 {
	return float32(count)*th + float32(max(0, count-1))*th*2
}

type arrayVerticalRule struct {
	x      float32
	dashed bool
}

func (f *arrayFormat) columns(widths []float32, size, th float32) (width float32, starts []float32, rules []arrayVerticalRule) {
	starts = make([]float32, len(widths))
	var cursor float32
	for j := 0; j <= len(widths); j++ {
		var b arrayBoundary
		if j < len(f.boundaries) {
			b = f.boundaries[j]
		}
		gap := size
		if b.setGap {
			gap = size * b.gap
		} else if j == 0 || j == len(widths) {
			gap /= 2
		}
		// Edge gaps are one-sided. Interior rules sit between the two half-gaps.
		before := gap / 2
		switch j {
		case 0:
			before = 0
		case len(widths):
			before = gap
		}
		cursor = max(0, cursor+before)
		for k := range len(b.rules) {
			rules = append(rules, arrayVerticalRule{x: cursor + float32(k)*3*th, dashed: b.rules[k] == ':'})
		}
		cursor = max(0, cursor+arrayRuleBand(len(b.rules), th))
		width = max(width, cursor)
		cursor = max(0, cursor+gap-before)
		width = max(width, cursor)
		if j < len(widths) {
			starts[j] = cursor
			cursor += widths[j]
			width = max(width, cursor)
		}
	}
	return width, starts, rules
}

func (f *arrayFormat) columnAlignment(j int) alignment {
	if j < len(f.align) {
		return f.align[j]
	}
	return alignCenter
}

func (f *arrayFormat) rowRules(i int) string {
	if i < len(f.horizontal) {
		return f.horizontal[i]
	}
	return ""
}

func (b *Box) arrayHorizontalRules(rules string, midY, x, w, th float32) {
	y := midY - arrayRuleBand(len(rules), th)/2
	for i := range len(rules) {
		op := Op{Kind: "rule", X: x, Y: y + float32(i)*3*th, W: w, H: th}
		if rules[i] == ':' {
			op.Kind = "dash-h"
		}
		b.Ops = append(b.Ops, op)
	}
}

// DashRects emits the filled rectangles of a dash-h or dash-v op.
func (op Op) DashRects(draw func(x, y, w, h float32)) {
	vertical := op.Kind == "dash-v"
	length, thickness := op.W, op.H
	if vertical {
		length, thickness = op.H, op.W
	}
	// Longer rules use longer dashes so extreme dimensions cannot generate unbounded ops.
	const maxDashes = 256
	step := max(5*thickness, length/maxDashes)
	for i := range maxDashes {
		start := float32(i) * step
		if !(start < length) {
			break
		}
		dash := min(step*0.6, length-start)
		if vertical {
			draw(op.X, op.Y+start, op.W, dash)
		} else {
			draw(op.X+start, op.Y, dash, op.H)
		}
	}
}
