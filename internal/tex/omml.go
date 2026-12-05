package tex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ToOMML parses TeX math source and serializes it as Office Math Markup Language (OMML).
// When display is true, returns "<m:oMathPara><m:oMath>...</m:oMath></m:oMathPara>";
// when display is false, returns "<m:oMath>...</m:oMath>".
// Assumes the enclosing XML document binds xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math".
func ToOMML(src string, display bool) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", errors.New("tex: empty math source")
	}
	p := &parser{src: src}
	lines, err := p.lines(nil)
	if err != nil {
		return "", err
	}
	if p.pos < len(p.src) {
		return "", fmt.Errorf("tex: unexpected %q", p.src[p.pos:])
	}
	body := renderLinesOMML(lines, display)
	if body == "" {
		body = placeholderRun()
	}
	if display {
		return "<m:oMathPara><m:oMath>" + body + "</m:oMath></m:oMathPara>", nil
	}
	return "<m:oMath>" + body + "</m:oMath>", nil
}

func renderLinesOMML(rawLines []parsedLine, display bool) string {
	if len(rawLines) > 2 && len(rawLines[len(rawLines)-1].nodes) == 0 {
		rawLines = rawLines[:len(rawLines)-1]
	}
	if len(rawLines) == 1 {
		clean, tagNodes := extractTags(rawLines[0].nodes)
		if len(tagNodes) == 0 {
			return renderNodes(clean, display, false)
		}
		// If clean is already a single unscripted eqArr environment (e.g. \begin{align}...\end{align}\tag{1}),
		// wrap or render cleanly inside <m:eqArr>.
		return "<m:eqArr><m:e>" + renderLineWithTag(clean, tagNodes, display) + "</m:e></m:eqArr>"
	}
	var b strings.Builder
	b.WriteString("<m:eqArr>")
	for _, line := range rawLines {
		clean, tagNodes := extractTags(line.nodes)
		b.WriteString("<m:e>")
		b.WriteString(renderLineWithTag(clean, tagNodes, display))
		b.WriteString("</m:e>")
	}
	b.WriteString("</m:eqArr>")
	return b.String()
}

func renderLineWithTag(clean, tagNodes []*node, display bool) string {
	mathPart := renderNodes(clean, display, false)
	if len(tagNodes) == 0 {
		if mathPart == "" {
			return placeholderRun()
		}
		return mathPart
	}
	tagPart := renderNodes(tagNodes, false, false)
	if mathPart == "" {
		if tagPart == "" {
			return placeholderRun()
		}
		return tagPart
	}
	if tagPart == "" {
		return mathPart
	}
	return mathPart + normalTextRun("\u2003\u2003", false, false) + tagPart
}

func renderNodesOrPlaceholder(nodes []*node, display, bold bool) string {
	s := renderNodes(nodes, display, bold)
	if s == "" {
		return placeholderRun()
	}
	return s
}

func renderNodes(nodes []*node, display, bold bool) string {
	var b strings.Builder
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		if op, ok := resolveOperator(n, bold); ok {
			operand := consumeOperand(nodes[i+1:], op.kind == "big" || op.limits)
			i += len(operand)
			b.WriteString(renderOperatorOMML(op, operand, display, bold))
			continue
		}
		b.WriteString(renderAtomOMML(n, display, bold))
	}
	return b.String()
}

type resolvedOp struct {
	kind       string // "big" or "func"
	text       string
	opBold     bool
	scriptBold bool
	limits     bool
	hasSub     bool
	sub        []*node
	hasSup     bool
	sup        []*node
}

func resolveOperator(n *node, outerBold bool) (resolvedOp, bool) {
	switch n.kind {
	case "big", "func":
		return resolvedOp{
			kind:       n.kind,
			text:       n.text,
			opBold:     outerBold,
			scriptBold: outerBold,
			limits:     n.limits,
			hasSub:     n.hasSub,
			sub:        n.sub,
			hasSup:     n.hasSup,
			sup:        n.sup,
		}, true
	case "bold":
		cur := n
		for cur.kind == "bold" && len(cur.args) > 0 && len(cur.args[0]) == 1 {
			if cur != n && (cur.hasSup || cur.hasSub) {
				return resolvedOp{}, false
			}
			inner := cur.args[0][0]
			if (n.hasSup || n.hasSub) && (inner.hasSup || inner.hasSub) {
				return resolvedOp{}, false
			}
			cur = inner
		}
		if cur.kind != "big" && cur.kind != "func" {
			return resolvedOp{}, false
		}
		if n.hasSup || n.hasSub {
			return resolvedOp{
				kind:       cur.kind,
				text:       cur.text,
				opBold:     true,
				scriptBold: outerBold,
				limits:     n.limits,
				hasSub:     n.hasSub,
				sub:        n.sub,
				hasSup:     n.hasSup,
				sup:        n.sup,
			}, true
		}
		return resolvedOp{
			kind:       cur.kind,
			text:       cur.text,
			opBold:     true,
			scriptBold: true,
			limits:     cur.limits,
			hasSub:     cur.hasSub,
			sub:        cur.sub,
			hasSup:     cur.hasSup,
			sup:        cur.sup,
		}, true
	}
	return resolvedOp{}, false
}

func effectiveKind(n *node) string {
	for n.kind == "bold" && len(n.args) > 0 && len(n.args[0]) == 1 && !n.hasSup && !n.hasSub {
		n = n.args[0][0]
	}
	return n.kind
}

func effectiveText(n *node) string {
	for n.kind == "bold" && len(n.args) > 0 && len(n.args[0]) == 1 && !n.hasSup && !n.hasSub {
		n = n.args[0][0]
	}
	return n.text
}

func isMultiplicativeBin(txt string) bool {
	switch txt {
	case "·", "×", "∗", "∘", "∙":
		return true
	}
	return false
}

func consumeOperand(rest []*node, greedyTerm bool) []*node {
	parenDepth := 0
	hasRealAtom := false
	closedParen := false
	count := 0
	for j, m := range rest {
		k := effectiveKind(m)
		if k == "tag" {
			break
		}
		if parenDepth == 0 {
			if !greedyTerm && closedParen {
				break
			}
			if k == "rel" || k == "xarrow" || k == "punct" || k == "close" || k == "mod" || k == "pmod" || k == "pod" || k == "bmod" ||
				(k == "stacklabel" && class(m) == "rel") {
				break
			}
			if k == "bin" {
				txt := effectiveText(m)
				if !hasRealAtom && (txt == "+" || txt == "−" || txt == "-" || txt == "±" || txt == "∓") {
					count = j + 1
					continue
				}
				if greedyTerm && isMultiplicativeBin(txt) {
					count = j + 1
					continue
				}
				break
			}
			if !greedyTerm && hasRealAtom && (k == "func" || k == "big") {
				break
			}
		}
		if k == "open" {
			parenDepth++
		} else if k == "close" && parenDepth > 0 {
			parenDepth--
			if parenDepth == 0 {
				closedParen = true
			}
		} else if k == "delim" && parenDepth == 0 {
			closedParen = true
		}
		if k != "space" {
			hasRealAtom = true
		}
		count = j + 1
	}
	if !hasRealAtom {
		return nil
	}
	return rest[:count]
}

func renderOperatorOMML(op resolvedOp, operand []*node, display, outerBold bool) string {
	cleanOp := sanitizeXML(op.text)
	// Single-character N-ary operators (\sum, \prod, \int, \bigcup, \bigoplus, etc.) use <m:nary>.
	if op.kind == "big" && utf8.RuneCountInString(cleanOp) == 1 {
		var b strings.Builder
		b.WriteString("<m:nary><m:naryPr><m:chr m:val=\"")
		b.WriteString(escapeXMLAttr(cleanOp))
		b.WriteString("\"/><m:limLoc m:val=\"")
		if op.limits && display {
			b.WriteString("undOvr")
		} else {
			b.WriteString("subSup")
		}
		b.WriteString("\"/>")
		if !op.hasSub {
			b.WriteString("<m:subHide m:val=\"1\"/>")
		}
		if !op.hasSup {
			b.WriteString("<m:supHide m:val=\"1\"/>")
		}
		b.WriteString("</m:naryPr>")
		if op.hasSub {
			b.WriteString("<m:sub>")
			b.WriteString(renderNodesOrPlaceholder(op.sub, false, op.scriptBold))
			b.WriteString("</m:sub>")
		} else {
			b.WriteString("<m:sub/>")
		}
		if op.hasSup {
			b.WriteString("<m:sup>")
			b.WriteString(renderNodesOrPlaceholder(op.sup, false, op.scriptBold))
			b.WriteString("</m:sup>")
		} else {
			b.WriteString("<m:sup/>")
		}
		b.WriteString("<m:e>")
		if len(operand) > 0 {
			b.WriteString(renderNodesOrPlaceholder(operand, display, outerBold))
		} else {
			b.WriteString(placeholderRun())
		}
		b.WriteString("</m:e></m:nary>")
		return b.String()
	}

	// Multi-letter operators (\lim, \limsup, \max, \sin, \cos, \operatorname{...}) NEVER use <m:nary>.
	opRun := mathRun(cleanOp, false, op.opBold, true)
	if opRun == "" {
		opRun = placeholderRun()
	}
	fName := opRun
	if op.limits && (op.hasSub || op.hasSup) {
		if op.hasSub {
			fName = "<m:limLow><m:e>" + fName + "</m:e><m:lim>" + renderNodesOrPlaceholder(op.sub, false, op.scriptBold) + "</m:lim></m:limLow>"
		}
		if op.hasSup {
			fName = "<m:limUpp><m:e>" + fName + "</m:e><m:lim>" + renderNodesOrPlaceholder(op.sup, false, op.scriptBold) + "</m:lim></m:limUpp>"
		}
	} else if op.hasSub || op.hasSup {
		fName = wrapScripts(fName, op.sub, op.hasSub, op.sup, op.hasSup, op.scriptBold)
	}
	if len(operand) > 0 {
		return "<m:func><m:fName>" + fName + "</m:fName><m:e>" + renderNodesOrPlaceholder(operand, display, outerBold) + "</m:e></m:func>"
	}
	return fName
}

func renderHBraceOMML(n *node, display, bold bool) string {
	over := strings.HasPrefix(n.text, "over")
	chr := "⏟"
	if over {
		chr = "⏞"
	}
	if strings.HasSuffix(n.text, "bracket") {
		if over {
			chr = "⎴"
		} else {
			chr = "⎵"
		}
	}
	var body string
	if len(n.args) > 0 {
		body = renderNodesOrPlaceholder(n.args[0], true, bold)
	} else {
		body = placeholderRun()
	}
	hasSub, sub := n.hasSub, n.sub
	hasSup, sup := n.hasSup, n.sup
	var g string
	if over {
		g = "<m:groupChr><m:groupChrPr><m:chr m:val=\"" + chr + "\"/><m:pos m:val=\"top\"/><m:vertJc m:val=\"bot\"/></m:groupChrPr><m:e>" + body + "</m:e></m:groupChr>"
		if hasSup {
			g = "<m:limUpp><m:e>" + g + "</m:e><m:lim>" + renderNodesOrPlaceholder(sup, false, bold) + "</m:lim></m:limUpp>"
			hasSup, sup = false, nil
		}
	} else {
		g = "<m:groupChr><m:groupChrPr><m:chr m:val=\"" + chr + "\"/><m:pos m:val=\"bot\"/><m:vertJc m:val=\"top\"/></m:groupChrPr><m:e>" + body + "</m:e></m:groupChr>"
		if hasSub {
			g = "<m:limLow><m:e>" + g + "</m:e><m:lim>" + renderNodesOrPlaceholder(sub, false, bold) + "</m:lim></m:limLow>"
			hasSub, sub = false, nil
		}
	}
	if hasSub || hasSup {
		return wrapScripts(g, sub, hasSub, sup, hasSup, bold)
	}
	return g
}

func renderAtomOMML(n *node, display, bold bool) string {
	var base string
	switch n.kind {
	case "ord", "op", "bin", "rel", "open", "close", "punct":
		if n.text == "" {
			if n.hasSup || n.hasSub {
				base = placeholderRun()
			}
		} else {
			clean := sanitizeXML(n.text)
			if clean == "" {
				if n.hasSup || n.hasSub {
					base = placeholderRun()
				}
			} else {
				base = mathRun(clean, n.italic, bold, !n.italic && needsPlainStyle(clean))
			}
		}
	case "text":
		clean := sanitizeXML(n.text)
		base = normalTextRun(clean, n.italic, bold)
	case "space":
		sp := mapMathSpace(n.space)
		if sp != "" {
			base = normalTextRun(sp, false, false)
		} else if n.hasSup || n.hasSub {
			base = placeholderRun()
		}
	case "group":
		if len(n.args) > 0 {
			base = renderNodes(n.args[0], display, bold)
		}
		if base == "" && (n.hasSup || n.hasSub) {
			base = placeholderRun()
		}
	case "bold":
		if len(n.args) > 0 {
			base = renderNodes(n.args[0], display, true)
		}
		if base == "" && (n.hasSup || n.hasSub) {
			base = placeholderRun()
		}
	case "boxed":
		var inner string
		if len(n.args) > 0 {
			inner = renderNodesOrPlaceholder(n.args[0], true, bold)
		} else {
			inner = placeholderRun()
		}
		base = "<m:borderBox><m:e>" + inner + "</m:e></m:borderBox>"
	case "hbrace":
		return renderHBraceOMML(n, display, bold)
	case "stacklabel":
		if len(n.args) > 0 {
			base = renderNodesOrPlaceholder(n.args[0], display, bold)
		} else {
			base = placeholderRun()
		}
		if len(n.args) > 1 && len(n.args[1]) > 0 {
			label := renderNodesOrPlaceholder(n.args[1], false, bold)
			if n.text == "underset" {
				base = "<m:limLow><m:e>" + base + "</m:e><m:lim>" + label + "</m:lim></m:limLow>"
			} else {
				base = "<m:limUpp><m:e>" + base + "</m:e><m:lim>" + label + "</m:lim></m:limUpp>"
			}
		}
	case "substack":
		var sb strings.Builder
		sb.WriteString("<m:m><m:mPr><m:plcHide m:val=\"1\"/></m:mPr>")
		if len(n.args) == 0 {
			sb.WriteString("<m:mr><m:e/></m:mr>")
		}
		for _, line := range n.args {
			rowStr := renderNodes(line, false, bold)
			if rowStr == "" {
				sb.WriteString("<m:mr><m:e/></m:mr>")
			} else {
				sb.WriteString("<m:mr><m:e>")
				sb.WriteString(rowStr)
				sb.WriteString("</m:e></m:mr>")
			}
		}
		sb.WriteString("</m:m>")
		base = sb.String()
	case "bmod":
		base = mathRun("mod", false, bold, true)
	case "mod":
		base = normalTextRun("\u2003", false, false) + mathRun("mod", false, bold, true) + normalTextRun("\u2004", false, false)
	case "pmod", "pod":
		var inner string
		if len(n.args) > 0 {
			inner = renderNodesOrPlaceholder(n.args[0], display, bold)
		} else {
			inner = placeholderRun()
		}
		if n.kind == "pmod" {
			inner = mathRun("mod", false, bold, true) + normalTextRun("\u2004", false, false) + inner
		}
		base = normalTextRun("\u2003", false, false) + wrapDelim(inner, "(", ")")
	case "frac":
		var num, den []*node
		if len(n.args) > 0 {
			num = n.args[0]
		}
		if len(n.args) > 1 {
			den = n.args[1]
		}
		numStr := renderNodes(num, false, bold)
		denStr := renderNodes(den, false, bold)
		var f strings.Builder
		f.WriteString("<m:f>")
		if n.text == "binom" {
			f.WriteString("<m:fPr><m:type m:val=\"noBar\"/></m:fPr>")
		}
		if numStr == "" {
			f.WriteString("<m:num/>")
		} else {
			f.WriteString("<m:num>")
			f.WriteString(numStr)
			f.WriteString("</m:num>")
		}
		if denStr == "" {
			f.WriteString("<m:den/>")
		} else {
			f.WriteString("<m:den>")
			f.WriteString(denStr)
			f.WriteString("</m:den>")
		}
		f.WriteString("</m:f>")
		if n.text == "binom" {
			base = wrapDelim(f.String(), "(", ")")
		} else {
			base = f.String()
		}
	case "sqrt":
		var rad, idx []*node
		if len(n.args) > 0 {
			rad = n.args[0]
		}
		if len(n.args) > 1 {
			idx = n.args[1]
		}
		radStr := renderNodesOrPlaceholder(rad, display, bold)
		if len(idx) == 0 {
			base = "<m:rad><m:radPr><m:degHide m:val=\"1\"/></m:radPr><m:deg/><m:e>" + radStr + "</m:e></m:rad>"
		} else {
			degStr := renderNodesOrPlaceholder(idx, false, bold)
			base = "<m:rad><m:deg>" + degStr + "</m:deg><m:e>" + radStr + "</m:e></m:rad>"
		}
	case "big", "func":
		op, _ := resolveOperator(n, bold)
		return renderOperatorOMML(op, nil, display, bold)
	case "accent":
		var arg []*node
		if len(n.args) > 0 {
			arg = n.args[0]
		}
		base = renderAccentOMML(n.text, renderNodesOrPlaceholder(arg, display, bold))
	case "delim":
		var inner string
		if len(n.args) > 0 {
			inner = renderNodesOrPlaceholder(n.args[0], display, bold)
		} else {
			inner = placeholderRun()
		}
		base = wrapDelim(inner, n.open, n.close)
	case "matrix":
		base = renderMatrixOrEqArr(n, display, bold)
	case "not":
		var inner string
		if len(n.args) > 0 {
			inner = renderNodesOrPlaceholder(n.args[0], display, bold)
		} else {
			inner = placeholderRun()
		}
		base = "<m:borderBox><m:borderBoxPr><m:hideTop m:val=\"1\"/><m:hideBot m:val=\"1\"/><m:hideLeft m:val=\"1\"/><m:hideRight m:val=\"1\"/><m:strikeBLTR m:val=\"1\"/></m:borderBoxPr><m:e>" + inner + "</m:e></m:borderBox>"
	case "xarrow":
		base = renderXArrowOMML(n, bold)
	case "tag":
		if len(n.args) > 0 {
			tagContent := renderNodes(n.args[0], false, bold)
			if tagContent != "" {
				base = normalTextRun("\u2003", false, false) + tagContent
			}
		}
	case "error":
		clean := sanitizeXML(n.text)
		if clean != "" {
			base = mathRun(clean, false, bold, true)
		} else if n.hasSup || n.hasSub {
			base = placeholderRun()
		}
	default:
		clean := sanitizeXML(n.text)
		if clean != "" {
			base = mathRun(clean, n.italic, bold, !n.italic && needsPlainStyle(clean))
		} else if n.hasSup || n.hasSub {
			base = placeholderRun()
		}
	}
	if !n.hasSup && !n.hasSub {
		return base
	}
	if base == "" {
		base = placeholderRun()
	}
	return wrapScripts(base, n.sub, n.hasSub, n.sup, n.hasSup, bold)
}

func wrapScripts(base string, sub []*node, hasSub bool, sup []*node, hasSup bool, bold bool) string {
	switch {
	case hasSub && hasSup:
		return "<m:sSubSup><m:e>" + base + "</m:e><m:sub>" + renderNodesOrPlaceholder(sub, false, bold) + "</m:sub><m:sup>" + renderNodesOrPlaceholder(sup, false, bold) + "</m:sup></m:sSubSup>"
	case hasSub:
		return "<m:sSub><m:e>" + base + "</m:e><m:sub>" + renderNodesOrPlaceholder(sub, false, bold) + "</m:sub></m:sSub>"
	case hasSup:
		return "<m:sSup><m:e>" + base + "</m:e><m:sup>" + renderNodesOrPlaceholder(sup, false, bold) + "</m:sup></m:sSup>"
	default:
		return base
	}
}

func renderAccentOMML(acc, inner string) string {
	switch acc {
	case "line":
		return "<m:bar><m:barPr><m:pos m:val=\"top\"/></m:barPr><m:e>" + inner + "</m:e></m:bar>"
	case "under":
		return "<m:bar><m:barPr><m:pos m:val=\"bot\"/></m:barPr><m:e>" + inner + "</m:e></m:bar>"
	case "underleftarrow":
		return "<m:groupChr><m:groupChrPr><m:chr m:val=\"←\"/><m:pos m:val=\"bot\"/><m:vertJc m:val=\"top\"/></m:groupChrPr><m:e>" + inner + "</m:e></m:groupChr>"
	case "underrightarrow":
		return "<m:groupChr><m:groupChrPr><m:chr m:val=\"→\"/><m:pos m:val=\"bot\"/><m:vertJc m:val=\"top\"/></m:groupChrPr><m:e>" + inner + "</m:e></m:groupChr>"
	case "underleftrightarrow":
		return "<m:groupChr><m:groupChrPr><m:chr m:val=\"↔\"/><m:pos m:val=\"bot\"/><m:vertJc m:val=\"top\"/></m:groupChrPr><m:e>" + inner + "</m:e></m:groupChr>"
	}
	chr := mapAccentChar(acc)
	return "<m:acc><m:accPr><m:chr m:val=\"" + escapeXMLAttr(chr) + "\"/></m:accPr><m:e>" + inner + "</m:e></m:acc>"
}

func mapAccentChar(acc string) string {
	switch acc {
	case "arrow":
		return "\u20d7"
	case "overleftarrow":
		return "\u20d6"
	case "overleftrightarrow":
		return "\u20e1"
	case "ˆ":
		return "\u0302"
	case "˜":
		return "\u0303"
	case "˙":
		return "\u0307"
	case "¨":
		return "\u0308"
	case "´":
		return "\u0301"
	case "`":
		return "\u0300"
	case "ˇ":
		return "\u030c"
	case "˘":
		return "\u0306"
	default:
		clean := sanitizeXML(acc)
		if r, size := utf8.DecodeRuneInString(clean); size > 0 && r != utf8.RuneError {
			return string(r)
		}
		return "\u0302"
	}
}

func renderXArrowOMML(n *node, bold bool) string {
	arrow := "⟶"
	switch n.text {
	case "xleftarrow":
		arrow = "⟵"
	case "xleftrightarrow":
		arrow = "⟷"
	}
	base := mathRun(arrow, false, bold, false)
	if len(n.args) > 0 && len(n.args[0]) > 0 {
		base = "<m:limUpp><m:e>" + base + "</m:e><m:lim>" + renderNodesOrPlaceholder(n.args[0], false, bold) + "</m:lim></m:limUpp>"
	}
	if len(n.args) > 1 && len(n.args[1]) > 0 {
		base = "<m:limLow><m:e>" + base + "</m:e><m:lim>" + renderNodesOrPlaceholder(n.args[1], false, bold) + "</m:lim></m:limLow>"
	}
	return base
}

func ommlDelimChar(s string) string {
	ch := firstRuneOrEmpty(sanitizeXML(s))
	switch ch {
	case "∣":
		return "|"
	case "∥":
		return "‖"
	default:
		return ch
	}
}

func wrapDelim(inner, openChr, closeChr string) string {
	openClean := ommlDelimChar(openChr)
	closeClean := ommlDelimChar(closeChr)
	return "<m:d><m:dPr><m:begChr m:val=\"" + escapeXMLAttr(openClean) + "\"/><m:endChr m:val=\"" + escapeXMLAttr(closeClean) + "\"/></m:dPr><m:e>" + inner + "</m:e></m:d>"
}

func firstRuneOrEmpty(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 || r == utf8.RuneError {
		return ""
	}
	return string(r)
}

func isEqArrEnv(env string) bool {
	switch env {
	case "aligned", "align", "align*", "flalign", "flalign*", "alignat", "alignat*", "split",
		"gathered", "gather", "gather*", "equation", "equation*", "multline", "multline*", "lines":
		return true
	}
	return false
}

func usesAmpersandAlign(env string) bool {
	switch env {
	case "aligned", "align", "align*", "flalign", "flalign*", "alignat", "alignat*", "split":
		return true
	}
	return false
}

func renderMatrixOrEqArr(n *node, display, bold bool) string {
	if isEqArrEnv(n.env) {
		var b strings.Builder
		b.WriteString("<m:eqArr>")
		if len(n.rows) == 0 {
			b.WriteString("<m:e>")
			b.WriteString(placeholderRun())
			b.WriteString("</m:e></m:eqArr>")
			return b.String()
		}
		ampAlign := usesAmpersandAlign(n.env)
		for _, row := range n.rows {
			var rowTagNodes []*node
			var rowBuf strings.Builder
			for j, cell := range row {
				cleanCell, tagNodes := extractTags(cell)
				if len(tagNodes) > 0 {
					if len(rowTagNodes) > 0 {
						rowTagNodes = append(rowTagNodes, &node{kind: "text", text: " "})
					}
					rowTagNodes = append(rowTagNodes, tagNodes...)
				}
				if ampAlign {
					if j > 0 && j%2 == 0 {
						rowBuf.WriteString(normalTextRun("\u2003\u2003", false, false))
					}
					cellStr := renderNodes(cleanCell, display, bold)
					if j%2 == 1 {
						cellStr = attachAln(cellStr)
					}
					rowBuf.WriteString(cellStr)
				} else {
					if j > 0 {
						rowBuf.WriteString(normalTextRun("\u2003", false, false))
					}
					rowBuf.WriteString(renderNodes(cleanCell, display, bold))
				}
			}
			if len(rowTagNodes) > 0 {
				if rowBuf.Len() > 0 {
					rowBuf.WriteString(normalTextRun("\u2003\u2003", false, false))
				}
				rowBuf.WriteString(renderNodes(rowTagNodes, false, bold))
			}
			b.WriteString("<m:e>")
			if rowBuf.Len() == 0 {
				b.WriteString(placeholderRun())
			} else {
				b.WriteString(rowBuf.String())
			}
			b.WriteString("</m:e>")
		}
		b.WriteString("</m:eqArr>")
		return b.String()
	}

	cols := 1
	for _, row := range n.rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	cellDisplay := n.env == "dcases"
	var b strings.Builder
	b.WriteString("<m:m><m:mPr><m:plcHide m:val=\"1\"/>")
	if n.env == "cases" || n.env == "dcases" || n.env == "rcases" {
		mcCols := min(cols, 255)
		b.WriteString("<m:mcs><m:mc><m:mcPr><m:count m:val=\"")
		b.WriteString(strconv.Itoa(mcCols))
		b.WriteString("\"/><m:mcJc m:val=\"left\"/></m:mcPr></m:mc></m:mcs>")
	}
	b.WriteString("</m:mPr>")
	if len(n.rows) == 0 {
		b.WriteString("<m:mr><m:e/></m:mr>")
	}
	for _, row := range n.rows {
		b.WriteString("<m:mr>")
		for j := 0; j < cols; j++ {
			if j >= len(row) {
				b.WriteString("<m:e/>")
				continue
			}
			cellStr := renderNodes(row[j], cellDisplay, bold)
			if cellStr == "" {
				b.WriteString("<m:e/>")
			} else {
				b.WriteString("<m:e>")
				b.WriteString(cellStr)
				b.WriteString("</m:e>")
			}
		}
		b.WriteString("</m:mr>")
	}
	b.WriteString("</m:m>")

	mStr := b.String()
	switch n.env {
	case "pmatrix":
		return wrapDelim(mStr, "(", ")")
	case "bmatrix":
		return wrapDelim(mStr, "[", "]")
	case "Bmatrix":
		return wrapDelim(mStr, "{", "}")
	case "vmatrix":
		return wrapDelim(mStr, "|", "|")
	case "Vmatrix":
		return wrapDelim(mStr, "‖", "‖")
	case "cases", "dcases":
		return wrapDelim(mStr, "{", "")
	case "rcases":
		return wrapDelim(mStr, "", "}")
	default:
		return mStr
	}
}

func attachAln(cellOMML string) string {
	if strings.HasPrefix(cellOMML, "<m:r><m:rPr>") {
		if idx := strings.Index(cellOMML, "</m:rPr>"); idx >= 0 {
			return cellOMML[:idx] + "<m:aln/>" + cellOMML[idx:]
		}
	}
	if strings.HasPrefix(cellOMML, "<m:r><m:t") {
		return "<m:r><m:rPr><m:aln/></m:rPr>" + cellOMML[len("<m:r>"):]
	}
	return "<m:r><m:rPr><m:aln/></m:rPr><m:t>\u200b</m:t></m:r>" + cellOMML
}

func mapMathSpace(em float32) string {
	if em <= 0 {
		return ""
	}
	switch {
	case em < 0.20:
		return "\u2009"
	case em < 0.26:
		return "\u2005"
	case em < 0.75:
		return "\u2004"
	case em < 1.50:
		return "\u2003"
	default:
		return "\u2003\u2003"
	}
}

func needsPlainStyle(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || r == '∂' || r == '∇' || (r >= 0x2100 && r <= 0x214F) || (r >= 0x1D400 && r <= 0x1D7FF) {
			return true
		}
	}
	return false
}

func mathRun(cleanText string, italic, bold, forcePlain bool) string {
	if cleanText == "" {
		return ""
	}
	var sty string
	switch {
	case bold && italic:
		sty = "bi"
	case bold && !italic:
		sty = "b"
	case !bold && forcePlain:
		sty = "p"
	}
	var b strings.Builder
	b.WriteString("<m:r>")
	if sty != "" {
		b.WriteString("<m:rPr><m:sty m:val=\"")
		b.WriteString(sty)
		b.WriteString("\"/></m:rPr>")
	}
	if needsPreserveSpace(cleanText) {
		b.WriteString("<m:t xml:space=\"preserve\">")
	} else {
		b.WriteString("<m:t>")
	}
	b.WriteString(escapeXMLText(cleanText))
	b.WriteString("</m:t></m:r>")
	return b.String()
}

func normalTextRun(cleanText string, italic, bold bool) string {
	var sty string
	switch {
	case bold && italic:
		sty = "bi"
	case bold:
		sty = "b"
	case italic:
		sty = "i"
	}
	var b strings.Builder
	b.WriteString("<m:r><m:rPr><m:nor/>")
	if sty != "" {
		b.WriteString("<m:sty m:val=\"")
		b.WriteString(sty)
		b.WriteString("\"/>")
	}
	b.WriteString("</m:rPr><m:t xml:space=\"preserve\">")
	b.WriteString(escapeXMLText(cleanText))
	b.WriteString("</m:t></m:r>")
	return b.String()
}

func placeholderRun() string {
	return "<m:r><m:t>\u200b</m:t></m:r>"
}

func needsPreserveSpace(s string) bool {
	return strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") || strings.Contains(s, "  ") || strings.ContainsAny(s, "\t\n\r")
}

// sanitizeXML strips XML 1.0 illegal control characters (<0x20 except \t\n\r,
// plus 0xFFFE/0xFFFF, UTF-16 surrogates, and invalid UTF-8 bytes).
func sanitizeXML(s string) string {
	if s == "" {
		return ""
	}
	needsClean := false
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && width == 1) || !isValidXML10Rune(r) {
			needsClean = true
			break
		}
		i += width
	}
	if !needsClean {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		i += width
		if r == utf8.RuneError && width == 1 {
			continue
		}
		if isValidXML10Rune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isValidXML10Rune(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' {
		return true
	}
	if r < 0x20 {
		return false
	}
	if r >= 0xD800 && r <= 0xDFFF {
		return false
	}
	if r == 0xFFFE || r == 0xFFFF || r > 0x10FFFF {
		return false
	}
	return true
}

func escapeXMLText(s string) string {
	if !strings.ContainsAny(s, "&<>") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func escapeXMLAttr(s string) string {
	if !strings.ContainsAny(s, "&<>\"'\t\n\r") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		case '\t':
			b.WriteString("&#x9;")
		case '\n':
			b.WriteString("&#xA;")
		case '\r':
			b.WriteString("&#xD;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
