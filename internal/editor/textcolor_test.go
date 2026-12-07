package editor

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func runColors(runs []document.Run) string {
	parts := make([]string, 0, len(runs))
	for _, r := range runs {
		parts = append(parts, r.Text+"="+r.Style.Color)
	}
	return strings.Join(parts, " ")
}

// Light gray written in Markdown is a color (#114); imported rich text keeps
// filtering it. Every other boundary is shared.
func TestMatchTextColorCSSLightGrayBoundary(t *testing.T) {
	cases := []struct {
		val, markdown, pasted string
	}{
		{"#000000", "", ""},
		{"#333333", "", ""},
		{"#595959", "", ""},
		{"#5A5A5A", "gray", "gray"},
		{"#C8C8C8", "gray", "gray"},
		{"#C9C9C9", "gray", ""},
		{"#D8D8D8", "gray", ""},
		{"#EBEBEB", "gray", ""},
		{"#ECECEC", "", ""},
		{"#FFFFFF", "", ""},
		{"#00FF00", "green", "green"},
	}
	for _, tc := range cases {
		if got := matchTextColorCSS(tc.val, true); got != tc.markdown {
			t.Errorf("Markdown %s = %q; want %q", tc.val, got, tc.markdown)
		}
		if got := matchTextColorCSS(tc.val, false); got != tc.pasted {
			t.Errorf("pasted %s = %q; want %q", tc.val, got, tc.pasted)
		}
	}
}

func TestMarkdownLightGrayHTMLColors(t *testing.T) {
	cases := []struct{ name, md string }{
		{"font hex", `<font color="#D8D8D8">浅灰</font>`},
		{"font rgb", `<font color="rgb(216,216,216)">浅灰</font>`},
		{"span hex", `<span style="color:#D8D8D8">浅灰</span>`},
		{"span rgb", `<span style="color: rgb(216, 216, 216)">浅灰</span>`},
	}
	for _, tc := range cases {
		doc := ImportMarkdown(tc.md)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != "paragraph" {
			t.Fatalf("%s: blocks = %+v; want one paragraph", tc.name, doc.Blocks)
		}
		if got := runColors(doc.Blocks[0].Runs); got != "浅灰=gray" {
			t.Fatalf("%s: %s: runs %q; want %q", tc.name, tc.md, got, "浅灰=gray")
		}
		reopened := ImportMarkdown(ExportMarkdown(doc))
		if got := runColors(reopened.Blocks[0].Runs); got != "浅灰=gray" {
			t.Fatalf("%s: %s: reopened runs %q; want %q", tc.name, tc.md, got, "浅灰=gray")
		}
	}
}

func TestMarkdownLightGrayColorsAcrossBlockKinds(t *testing.T) {
	md := "<p align=\"left\"><span style=\"color:#D8D8D8\">段落</span></p>\n\n" +
		"<table><tr><td><font color=\"#D8D8D8\">单元格</font></td></tr></table>\n\n" +
		"<details>\n<summary><span style=\"color:rgb(216,216,216)\">摘要</span></summary>\n\n内容\n\n</details>"
	doc := ImportMarkdown(md)
	kinds := make([]string, 0, len(doc.Blocks))
	for _, b := range doc.Blocks {
		kinds = append(kinds, b.Kind)
	}
	if got, want := strings.Join(kinds, ","), "paragraph,table,toggle,paragraph"; got != want {
		t.Fatalf("block kinds = %q; want %q", got, want)
	}
	if got := runColors(doc.Blocks[0].Runs); got != "段落=gray" {
		t.Fatalf("HTML paragraph runs = %q", got)
	}
	if got := runColors(doc.Blocks[1].Children[0].Children[0].Runs); got != "单元格=gray" {
		t.Fatalf("HTML table cell runs = %q", got)
	}
	if got := runColors(doc.Blocks[2].Runs); got != "摘要=gray" {
		t.Fatalf("toggle title runs = %q", got)
	}
}

func TestLiveTypedLightGrayHTMLCompiles(t *testing.T) {
	for _, src := range []string{`<font color="#D8D8D8">浅灰</font>`, `<span style="color:rgb(216,216,216)">浅灰</span>`} {
		e, tt := newTester("")
		focus(e, tt)
		typeKeys(tt, src)
		if got := runColors(e.Doc.Blocks[0].Runs); got != "浅灰=gray" {
			t.Fatalf("typed %s: runs %q; want %q", src, got, "浅灰=gray")
		}
	}
}

// Rich text imported from other pages keeps dropping light grays and default
// body ink, while real colors keep mapping.
func TestImportHTMLDropsLightGrayInk(t *testing.T) {
	doc := ImportHTML(`<p><span style="color:#D8D8D8">a</span><font color="rgb(216,216,216)">b</font><span style="color:#C9C9C9">c</span><span style="color:#000000">d</span><span style="color:#FFFFFF">e</span><span style="color:#245BDB">f</span><font color="red">g</font></p>`)
	if len(doc.Blocks) != 1 {
		t.Fatalf("blocks = %+v; want one paragraph", doc.Blocks)
	}
	if got, want := runColors(doc.Blocks[0].Runs), "abcde= f=blue g=red"; got != want {
		t.Fatalf("imported paragraph runs = %q; want %q", got, want)
	}

	table := ImportHTML(`<table><tr><td><span style="color:#D8D8D8">a</span><font color="rgb(216,216,216)">b</font><font color="#245BDB">c</font></td></tr></table>`)
	if len(table.Blocks) != 1 || table.Blocks[0].Kind != "table" {
		t.Fatalf("blocks = %+v; want one table", table.Blocks)
	}
	if got, want := runColors(table.Blocks[0].Children[0].Children[0].Runs), "ab= c=blue"; got != want {
		t.Fatalf("imported table cell runs = %q; want %q", got, want)
	}
}

// ⌘V tells the two sources apart: rich text from another app keeps dropping
// its default body ink, while HTML arriving as Markdown source is the author's.
func TestPasteColorsBySource(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.HTML, []byte(`<p><span style="color:#D8D8D8">浅灰</span><span style="color:red">红</span></p>`)),
		transfer.Bytes(transfer.Text, []byte("浅灰红")),
	)))
	tt.Key(ui.Cmd, ui.KeyV)
	if got, want := runColors(e.Doc.Blocks[0].Runs), "浅灰= 红=red"; got != want {
		t.Fatalf("pasted rich text runs = %q; want %q", got, want)
	}

	e, tt = newTester("")
	focus(e, tt)
	tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(`<span style="color:#D8D8D8">浅灰</span>`)),
	)))
	tt.Key(ui.Cmd, ui.KeyV)
	if got, want := runColors(e.Doc.Blocks[0].Runs), "浅灰=gray"; got != want {
		t.Fatalf("pasted Markdown source runs = %q; want %q", got, want)
	}
}

func TestUnsupportedHTMLColorsStayPlain(t *testing.T) {
	tags := []string{
		`<font color="not-a-color">x</font>`,
		`<font color="black">x</font>`,
		`<span style="color:hsl(120,100%,50%)">x</span>`,
		`<span style="color:rgba(0,0,0,0)">x</span>`,
	}
	for _, tag := range tags {
		docs := []*document.Document{
			ImportMarkdown(tag),
			ImportHTML("<p>" + tag + "</p>"),
			ImportHTML("<table><tr><td>" + tag + "</td></tr></table>"),
		}
		want := "x="
		for i, doc := range docs {
			runs := doc.Blocks[0].Runs
			if doc.Blocks[0].Kind == "table" {
				runs = doc.Blocks[0].Children[0].Children[0].Runs
			}
			if got := runColors(runs); got != want {
				t.Fatalf("%s: doc %d runs = %q; want %q", tag, i, got, want)
			}
		}
	}
}
