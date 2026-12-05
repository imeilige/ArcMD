package editor

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

func assertUniformLineEnding(t *testing.T, text string, want LineEnding) {
	t.Helper()
	switch want {
	case LineEndingCRLF:
		for i := 0; i < len(text); i++ {
			if text[i] == '\n' && (i == 0 || text[i-1] != '\r') {
				t.Fatalf("found bare LF at byte %d in CRLF output: %q", i, text)
			}
			if text[i] == '\r' && (i+1 >= len(text) || text[i+1] != '\n') {
				t.Fatalf("found bare CR at byte %d in CRLF output: %q", i, text)
			}
		}
		if !strings.HasSuffix(text, "\r\n") {
			t.Fatalf("expected CRLF trailing newline, got: %q", text)
		}
	case LineEndingLF:
		if strings.ContainsRune(text, '\r') {
			t.Fatalf("found CR in LF output: %q", text)
		}
		if !strings.HasSuffix(text, "\n") {
			t.Fatalf("expected LF trailing newline, got: %q", text)
		}
	default:
		t.Fatalf("unexpected target line ending %q", want)
	}
}

func TestDetectResolveAndNormalizeLineEndings(t *testing.T) {
	detectCases := []struct {
		name string
		in   string
		want LineEnding
	}{
		{"empty", "", LineEndingAuto},
		{"single line", "# Hello", LineEndingAuto},
		{"pure lf", "a\nb\nc\n", LineEndingLF},
		{"pure crlf", "a\r\nb\r\nc\r\n", LineEndingCRLF},
		{"mixed crlf majority", "a\r\nb\r\nc\n", LineEndingCRLF},
		{"mixed lf majority", "a\nb\nc\r\n", LineEndingLF},
		{"tie crlf first", "a\r\nb\n", LineEndingCRLF},
		{"tie lf first", "a\nb\r\n", LineEndingLF},
		{"bare cr only", "a\rb", LineEndingAuto},
	}
	for _, tc := range detectCases {
		t.Run("detect/"+tc.name, func(t *testing.T) {
			if got := DetectLineEnding(tc.in); got != tc.want {
				t.Fatalf("DetectLineEnding(%q) = %q; want %q", tc.in, got, tc.want)
			}
		})
	}

	if got := ResolveLineEnding(LineEndingAuto, "a\r\nb\r\n"); got != LineEndingCRLF {
		t.Fatalf("ResolveLineEnding(auto, crlf) = %q", got)
	}
	if got := ResolveLineEnding(LineEndingAuto, "a\nb\n"); got != LineEndingLF {
		t.Fatalf("ResolveLineEnding(auto, lf) = %q", got)
	}
	if got := ResolveLineEnding(LineEndingAuto, "single"); got != LineEndingLF {
		t.Fatalf("ResolveLineEnding(auto, single) = %q", got)
	}
	if got := ResolveLineEnding(LineEndingLF, "a\r\nb\r\n"); got != LineEndingLF {
		t.Fatalf("ResolveLineEnding(lf, crlf) = %q", got)
	}
	if got := ResolveLineEnding(LineEndingCRLF, "a\nb\n"); got != LineEndingCRLF {
		t.Fatalf("ResolveLineEnding(crlf, lf) = %q", got)
	}

	mixed := "one\r\ntwo\nthree\rfour\r\n"
	if got := NormalizeLineEndings(mixed, LineEndingLF); got != "one\ntwo\nthree\nfour\n" {
		t.Fatalf("NormalizeLineEndings(LF) = %q", got)
	}
	if got := NormalizeLineEndings(mixed, LineEndingCRLF); got != "one\r\ntwo\r\nthree\r\nfour\r\n" {
		t.Fatalf("NormalizeLineEndings(CRLF) = %q", got)
	}
	alreadyLF := "alpha\nbeta\n"
	if got := NormalizeLineEndings(alreadyLF, LineEndingLF); got != alreadyLF {
		t.Fatalf("already LF changed: %q", got)
	}
	alreadyCRLF := "alpha\r\nbeta\r\n"
	if got := NormalizeLineEndings(alreadyCRLF, LineEndingCRLF); got != alreadyCRLF {
		t.Fatalf("already CRLF changed: %q", got)
	}
}

// Reproduces issue #135: editing a single unordered list item in a CRLF
// Markdown document containing untouched code blocks, tables, frontmatter, and
// raw HTML must never produce mixed CRLF + LF output.
func TestExportMarkdownCRLFUniformAfterEdit(t *testing.T) {
	lines := []string{
		"---",
		"title: Windows CRLF Doc",
		"tags: [git, windows]",
		"---",
		"",
		"# 标题",
		"",
		"普通段落内容。",
		"",
		"- 列表项一",
		"- 列表项二",
		"",
		"```go",
		"package main",
		"func main() {}",
		"```",
		"",
		"| 列1 | 列2 |",
		"|---|---|",
		"| 内容1 | 内容2 |",
		"| 最后一行 | 内容 |",
		"",
		"<!-- raw-note",
		"second line -->",
	}
	crlfSource := strings.Join(lines, "\r\n") + "\r\n"

	doc := ImportMarkdown(crlfSource)
	// Imported in-memory blocks should not carry stray CR bytes.
	for _, b := range doc.Blocks {
		if strings.ContainsRune(b.Text(), '\r') {
			t.Fatalf("imported block %q contains CR: %q", b.Kind, b.Text())
		}
	}

	// Mutate only the second list item, matching issue #135's exact steps.
	edited := false
	for _, b := range doc.Blocks {
		if b.Kind == "bullet" && b.Text() == "列表项二" {
			b.Runs = []document.Run{{Text: "列表项二（已修改）"}}
			edited = true
			break
		}
	}
	if !edited {
		t.Fatal("failed to locate target list item")
	}

	// Auto mode preserves CRLF across every single line (no mixed LF).
	gotAuto := ExportMarkdown(doc)
	assertUniformLineEnding(t, gotAuto, LineEndingCRLF)
	wantAuto := strings.Replace(crlfSource, "- 列表项二\r\n", "- 列表项二（已修改）\r\n", 1)
	if gotAuto != wantAuto {
		t.Fatalf("auto CRLF export diff:\ngot:  %q\nwant: %q", gotAuto, wantAuto)
	}

	// Explicit LF converts everything cleanly to LF.
	gotLF := ExportMarkdownWithLineEnding(doc, LineEndingLF)
	assertUniformLineEnding(t, gotLF, LineEndingLF)
	if gotLF != strings.ReplaceAll(wantAuto, "\r\n", "\n") {
		t.Fatalf("explicit LF export diff:\ngot:  %q", gotLF)
	}

	// Explicit CRLF matches auto CRLF.
	gotCRLF := ExportMarkdownWithLineEnding(doc, LineEndingCRLF)
	assertUniformLineEnding(t, gotCRLF, LineEndingCRLF)
	if gotCRLF != wantAuto {
		t.Fatalf("explicit CRLF export diff:\ngot:  %q\nwant: %q", gotCRLF, wantAuto)
	}
}

func TestExportMarkdownLineEndingEdgeCases(t *testing.T) {
	// Unedited CRLF file without trailing newline gets a CRLF terminator, not bare LF.
	noTrail := "# Title\r\n\r\nBody"
	doc := ImportMarkdown(noTrail)
	got := ExportMarkdown(doc)
	assertUniformLineEnding(t, got, LineEndingCRLF)
	if got != "# Title\r\n\r\nBody\r\n" {
		t.Fatalf("unedited CRLF without trailing newline = %q", got)
	}

	// Already-mixed file (like one corrupted by earlier versions) becomes uniform on export.
	mixed := "# Title\n\n- item 1\n- item 2\n\n```go\r\nx := 1\r\n```\n"
	mixedDoc := ImportMarkdown(mixed)
	mixedDoc.Blocks[1].Runs = []document.Run{{Text: "item 1 edited"}}
	gotMixedAuto := ExportMarkdown(mixedDoc)
	assertUniformLineEnding(t, gotMixedAuto, LineEndingLF)
	gotMixedCRLF := ExportMarkdownWithLineEnding(mixedDoc, LineEndingCRLF)
	assertUniformLineEnding(t, gotMixedCRLF, LineEndingCRLF)

	// Fresh document without ImportSource follows preference (auto -> LF, crlf -> CRLF).
	fresh := document.New()
	h := document.NewBlock("heading", "Fresh")
	h.Level = 1
	fresh.Blocks = []*document.Block{h, document.NewBlock("paragraph", "Body")}
	assertUniformLineEnding(t, ExportMarkdownWithLineEnding(fresh, LineEndingAuto), LineEndingLF)
	assertUniformLineEnding(t, ExportMarkdownWithLineEnding(fresh, LineEndingLF), LineEndingLF)
	gotFreshCRLF := ExportMarkdownWithLineEnding(fresh, LineEndingCRLF)
	assertUniformLineEnding(t, gotFreshCRLF, LineEndingCRLF)
	if gotFreshCRLF != "# Fresh\r\n\r\nBody\r\n" {
		t.Fatalf("fresh CRLF = %q", gotFreshCRLF)
	}
}
