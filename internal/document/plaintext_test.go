package document

import (
	"strings"
	"testing"
)

// PlainText walks the tree itself; it must say what the leaves say.
func TestPlainTextMatchesLeaves(t *testing.T) {
	table := Table(2, 2)
	table.Children[0].Children[0].Runs = []Run{{Text: "a"}, {Text: "b", Style: Style{Bold: true}}}
	table.Children[0].Children[0].ColSpan = 2
	table.Children[1].Children[1].Runs = []Run{{Text: "d"}}
	cols := Columns()
	cols.Children[1].Children[0].Runs = []Run{{Text: "right"}}
	d := &Document{Blocks: []*Block{NewBlock("heading", "Title"), table, cols, NewBlock("paragraph", "")}}
	var parts []string
	for _, l := range d.Leaves() {
		parts = append(parts, l.Block.Text())
	}
	if got, want := d.PlainText(), strings.Join(parts, "\n"); got != want {
		t.Fatalf("plain text %q, leaves %q", got, want)
	}
	if (&Document{}).PlainText() != "" {
		t.Fatal("empty document has text")
	}
}

func TestHasKind(t *testing.T) {
	cols := Columns()
	d := &Document{Blocks: []*Block{NewBlock("paragraph", "x"), cols}}
	if d.HasKind("footnote") || !d.HasKind("column") || !d.HasKind("paragraph") {
		t.Fatal("kinds before")
	}
	cols.Children[0].Children = append(cols.Children[0].Children, &Block{ID: NewID(), Kind: "footnote", NoteLabel: "1"})
	if !d.HasKind("footnote") {
		t.Fatal("nested footnote not found")
	}
}

func TestPlainTextAndCodeSpans(t *testing.T) {
	table := Table(1, 2)
	table.Children[0].Children[0].Runs = []Run{
		{Text: "prose "},
		{Text: "#cellcode", Style: Style{Code: true}},
	}
	table.Children[0].Children[1].Runs = []Run{
		{Text: "#celltag"},
	}

	callout := &Block{
		ID:   NewID(),
		Kind: "callout",
		Children: []*Block{
			NewBlock("code", "#in-callout-code"),
			NewBlock("paragraph", "#in-callout-prose"),
		},
	}

	p := &Block{
		ID:   NewID(),
		Kind: "paragraph",
		Runs: []Run{
			{Text: "before "},
			{Text: "#code1", Style: Style{Code: true}},
			{Text: "#kbd1", Style: Style{Kbd: true}},
			{Text: " #prose-tag"},
		},
	}

	d := &Document{Blocks: []*Block{
		NewBlock("code", "#include \"simdjson/jsonparser.h\""),
		NewBlock("raw", "<div>#rawtag</div>"),
		NewBlock("math", "#mathvar"),
		p,
		callout,
		table,
	}}

	plain, spans := d.PlainTextAndCodeSpans()
	if plain != d.PlainText() {
		t.Fatalf("PlainTextAndCodeSpans text mismatch:\ngot:  %q\nwant: %q", plain, d.PlainText())
	}
	var got []string
	for _, sp := range spans {
		got = append(got, plain[sp[0]:sp[1]])
	}
	want := []string{
		"#include \"simdjson/jsonparser.h\"",
		"<div>#rawtag</div>",
		"#mathvar",
		"#code1#kbd1",
		"#in-callout-code",
		"#cellcode",
	}
	if len(got) != len(want) {
		t.Fatalf("code spans = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("span[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
