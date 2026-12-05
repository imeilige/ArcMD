package editor

import "strings"

// LineEnding selects the line terminator emitted when serializing Markdown.
type LineEnding string

const (
	// LineEndingAuto preserves the detected line ending of ImportSource (or
	// existing file text), falling back to LF for new or single-line documents.
	LineEndingAuto LineEnding = ""
	// LineEndingLF always emits Unix LF ("\n").
	LineEndingLF LineEnding = "lf"
	// LineEndingCRLF always emits Windows CRLF ("\r\n").
	LineEndingCRLF LineEnding = "crlf"
)

// DetectLineEnding inspects s and returns the dominant line terminator:
// LineEndingCRLF, LineEndingLF, or LineEndingAuto when s contains no LF/CRLF
// line breaks. When CRLF and bare LF counts tie, the first line break wins.
func DetectLineEnding(s string) LineEnding {
	var crlf, lf int
	var first LineEnding
	for i := 0; i < len(s); i++ {
		if s[i] != '\n' {
			continue
		}
		if i > 0 && s[i-1] == '\r' {
			crlf++
			if first == LineEndingAuto {
				first = LineEndingCRLF
			}
		} else {
			lf++
			if first == LineEndingAuto {
				first = LineEndingLF
			}
		}
	}
	switch {
	case crlf == 0 && lf == 0:
		return LineEndingAuto
	case crlf > lf:
		return LineEndingCRLF
	case lf > crlf:
		return LineEndingLF
	default:
		return first
	}
}

// ResolveLineEnding turns pref plus an optional original source string into a
// concrete target line ending (LineEndingLF or LineEndingCRLF).
func ResolveLineEnding(pref LineEnding, source string) LineEnding {
	switch pref {
	case LineEndingLF:
		return LineEndingLF
	case LineEndingCRLF:
		return LineEndingCRLF
	default:
		if DetectLineEnding(source) == LineEndingCRLF {
			return LineEndingCRLF
		}
		return LineEndingLF
	}
}

// NormalizeLineEndings converts every line break in s ("\r\n", bare "\r", and
// bare "\n") to target (LineEndingCRLF or LineEndingLF). Already-normalized
// strings are returned without allocating.
func NormalizeLineEndings(s string, target LineEnding) string {
	if s == "" {
		return ""
	}
	if target == LineEndingCRLF {
		return normalizeToCRLF(s)
	}
	return normalizeToLF(s)
}

func normalizeToLF(s string) string {
	firstCR := strings.IndexByte(s, '\r')
	if firstCR < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	start := 0
	for i := firstCR; i < len(s); i++ {
		if s[i] != '\r' {
			continue
		}
		b.WriteString(s[start:i])
		b.WriteByte('\n')
		if i+1 < len(s) && s[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
	b.WriteString(s[start:])
	return b.String()
}

func normalizeToCRLF(s string) string {
	needsChange := false
	extra := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			} else {
				needsChange = true
				extra++
			}
		case '\n':
			needsChange = true
			extra++
		}
	}
	if !needsChange {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + extra)
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
				continue
			}
			b.WriteString(s[start:i])
			b.WriteString("\r\n")
			start = i + 1
		case '\n':
			b.WriteString(s[start:i])
			b.WriteString("\r\n")
			start = i + 1
		}
	}
	b.WriteString(s[start:])
	return b.String()
}
