package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Light gray written as HTML in Markdown stays gray when the document is saved
// and opened again, both for a block that keeps its source and for one that is
// written out again (#114).
func TestLightGrayHTMLColorSurvivesSaveAndReopen(t *testing.T) {
	a, tt := newTestApp(t)
	source := "# 标题\n\n<font color=\"#D8D8D8\">浅灰</font>\n\n<span style=\"color:rgb(216,216,216)\">灰字</span> 尾巴\n"
	if err := writeNative(root(a), "Issue114.md", source); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	a.open("Issue114.md")
	lightGray := func() bool {
		blocks := a.doc.ed.Doc.Blocks
		return len(blocks) == 3 && len(blocks[1].Runs) > 0 && len(blocks[2].Runs) > 0 &&
			blocks[1].Runs[0].Style.Color == "gray" && blocks[2].Runs[0].Style.Color == "gray"
	}
	if !lightGray() {
		t.Fatalf("light gray was not read as a color: %+v", a.doc.ed.Doc.Blocks)
	}

	// Editing the last block makes the save write it out again; the untouched
	// block keeps the source it was read from.
	caretAtEnd(a, tt)
	tt.Type("。")
	saveSettle(tt)
	saved, err := os.ReadFile(filepath.Join(root(a), "Issue114.md"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(saved); !strings.Contains(text, `<font color="#D8D8D8">浅灰</font>`) || !strings.Contains(text, `data-color="gray"`) {
		t.Fatalf("saved Markdown lost the light gray:\n%s", text)
	}

	a.reload()
	if !lightGray() {
		t.Fatalf("reopened document lost the light gray: %+v", a.doc.ed.Doc.Blocks)
	}
	if last := a.doc.ed.Doc.Blocks[len(a.doc.ed.Doc.Blocks)-1]; !strings.HasSuffix(last.Text(), "尾巴。") {
		t.Fatalf("reopened document is not the saved one: %q", last.Text())
	}
}
