package editor

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/dbview"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/egoist/mygo/ui"
)

func noteSectionForTest(e *Editor, ref string) *noteSectionCache {
	for _, cached := range e.noteSections {
		if cached.ref == ref {
			return cached
		}
	}
	return nil
}

func TestNoteSectionMarkdownRoundTrip(t *testing.T) {
	for _, ref := range []string{"笔记#架构", "notes/设计.md#系统 设计"} {
		source := "before\n\n![[" + ref + "]]\n\nafter\n"
		doc := ImportMarkdown(source)
		if len(doc.Blocks) != 3 || doc.Blocks[1].Kind != "image" || doc.Blocks[1].URL != ref {
			t.Fatalf("section embed not imported: %+v", doc.Blocks)
		}
		doc.Blocks[1].Runs = nil
		if got := ExportMarkdown(doc); !strings.Contains(got, "![["+ref+"]]") {
			t.Fatalf("section reference lost after edit: %q", got)
		}
	}
}

func TestNoteSectionAsyncImagesRefreshWithoutSourceEdit(t *testing.T) {
	ed := New("![[Source#Details]]")
	loaded := false
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 100, 200)))
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("## Details\n\n![asset](asset.png)"), Key: ref, Revision: 1, Options: Options{LoadImage: func(string) ImageResource {
				if !loaded {
					return ImageResource{Loading: true, Width: 10, Height: 10}
				}
				return ImageResource{Bitmap: bitmap, Width: 100, Height: 200}
			}}}, nil
		}})
	}, 800, 700)
	tester.Frame()
	before := ed.rows[0].rect.H
	loaded = true
	tester.Frame()
	if ed.rows[0].rect.H <= before {
		t.Fatal("async image completion did not update embedded layout")
	}
	if ed.noteSectionsStale() {
		t.Fatal("loaded image kept embed stale")
	}
}

func TestNoteSectionRenderingRefreshAndOpen(t *testing.T) {
	ed := New("before\n\n![[Source#Details]]\n\nafter")
	revision := uint64(1)
	missing := false
	opened := ""
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			if missing {
				return NoteSection{}, errors.New("missing source")
			}
			doc := ImportMarkdown("## Details\n\nVisible content\n\n### Child\n\nMore content")
			if revision > 1 {
				doc.Blocks = append(doc.Blocks, document.NewBlock("paragraph", strings.Repeat("updated content ", 20)))
			}
			return NoteSection{Document: doc, Revision: revision, Key: "source#Details"}, nil
		}, OpenNoteSection: func(ref string) { opened = ref }})
	}, 800, 700)
	tester.Frame()
	entry := noteSectionForTest(ed, "Source#Details")
	if entry == nil || entry.editor == nil || !entry.editor.ReadOnly || len(ed.rows) != 3 {
		t.Fatal("missing read-only embedded editor")
	}
	height := ed.rows[1].rect.H
	revision++
	tester.Frame()
	if ed.rows[1].rect.H <= height {
		t.Fatal("source revision did not relayout embed")
	}
	if err := tester.Click("打开引用章节 Source#Details"); err != nil || opened != "Source#Details" {
		t.Fatalf("open source: %q %v", opened, err)
	}
	missing = true
	tester.Frame()
	if noteSectionForTest(ed, "Source#Details").err == "" {
		t.Fatal("deleted source did not invalidate cache")
	}
	missing = false
	tester.Frame()
	if noteSectionForTest(ed, "Source#Details").err != "" {
		t.Fatal("source recovery did not refresh")
	}
}

func TestNoteSectionControlsLeaveOrdinaryRowsUntouched(t *testing.T) {
	ed := New("before\n\n![[Source#Details]]\n\nafter")
	options := Options{Width: 800, Theme: ui.LightTheme()}
	ed.layout(options)
	if len(ed.rows) != 3 || ed.rows[1].noteSection == nil {
		t.Fatal("fixture did not produce one section between two paragraphs")
	}
	opened := ""
	ed.openNoteSection = func(ref string) { opened = ref }
	stale := ed.Revision() + 1
	ed.rows[0].leafRevision = stale
	ed.rows[2].leafRevision = stale
	tester := ui.NewTester(func(c *ui.Context) {
		ed.noteSectionControls(c, options)
	}, 800, 700)
	tester.Frame()
	if ed.rows[0].leafRevision != stale || ed.rows[2].leafRevision != stale {
		t.Fatal("chapter controls refreshed ordinary rows")
	}
	if err := tester.Click("打开引用章节 Source#Details"); err != nil || opened != "Source#Details" {
		t.Fatalf("open indexed section: %q %v", opened, err)
	}

	ed.Engine.ReplaceDocument(ImportMarkdown("plain text"))
	ed.layout(options)
	ed.rows[0].leafRevision = ed.Revision() + 1
	stale = ed.rows[0].leafRevision
	tester.Frame()
	if ed.rows[0].leafRevision != stale || tester.HasText("打开引用章节 Source#Details") {
		t.Fatal("chapter controls accessed rows after the section was removed")
	}
}

func TestNoteSectionFoldCollapsesContent(t *testing.T) {
	ed := New("![[Source#Details]]")
	ref := "Source#Details"
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("## Details\n\nA long paragraph that is part of the embedded section body."), Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	if len(ed.rows) != 1 {
		t.Fatalf("expected one embedded-section row, got %d", len(ed.rows))
	}
	id := ed.Doc.Blocks[0].ID
	expanded := ed.rows[0].rect.H
	if expanded <= 40 {
		t.Fatalf("expanded embed too short: %v", expanded)
	}

	ed.toggleNoteSectionFold(id)
	tester.Frame()
	if ed.rows[0].rect.H >= expanded {
		t.Fatalf("folded embed kept its content height: folded=%v expanded=%v", ed.rows[0].rect.H, expanded)
	}
	if !noteSectionForTest(ed, ref).folded {
		t.Fatal("cache did not record folded state")
	}

	ed.toggleNoteSectionFold(id)
	tester.Frame()
	if ed.rows[0].rect.H != expanded {
		t.Fatalf("expanding did not restore height: got %v want %v", ed.rows[0].rect.H, expanded)
	}
	if noteSectionForTest(ed, ref).folded {
		t.Fatal("cache kept folded state after expanding")
	}
}

func TestNoteSectionFoldButtonToggles(t *testing.T) {
	ed := New("![[Source#Details]]")
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("## Details\n\nBody"), Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	id := ed.Doc.Blocks[0].ID
	expanded := ed.rows[0].rect.H
	if err := tester.Click("折叠嵌入章节"); err != nil {
		t.Fatalf("click fold button: %v", err)
	}
	tester.Frame()
	if !ed.noteFolded[id] || ed.rows[0].rect.H >= expanded {
		t.Fatal("fold button did not collapse the section")
	}
	if err := tester.Click("展开嵌入章节"); err != nil {
		t.Fatalf("click expand button: %v", err)
	}
	tester.Frame()
	if ed.noteFolded[id] || ed.rows[0].rect.H != expanded {
		t.Fatal("expand button did not restore the section")
	}
}

func TestNoteSectionCopyUsesEmbeddedSelection(t *testing.T) {
	ed := New("![[Source#Details]]")
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("Status\n\n✅ 完成\n\n⭐ 重要、紧急\n\n👥 会议"), Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	child := noteSectionForTest(ed, "Source#Details").editor
	if child == nil {
		t.Fatal("missing embedded child editor")
	}
	text := child.Text()
	start := strings.Index(text, "重要、紧急")
	if start < 0 {
		t.Fatalf("embedded text missing selected phrase: %q", text)
	}
	end := start + len("重要、紧急")
	child.SetSelection(document.Len(text[:start]), document.Len(text[:end]))
	focus(ed, tester)
	tester.Frame()
	for _, tc := range []struct {
		name string
		copy func()
	}{
		{"shortcut", func() { tester.Key(ui.Cmd, ui.KeyC) }},
		{"menu", func() { tester.Command("copy") }},
		{"shortcut with parent selection", func() {
			ed.SetSelection(0, document.Len(ed.Text()))
			tester.Key(ui.Cmd, ui.KeyC)
		}},
		{"menu with parent selection", func() {
			ed.SetSelection(0, document.Len(ed.Text()))
			tester.Command("copy")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tester.SetClipboard("")
			tc.copy()
			tester.Frame()
			if copied := tester.Clipboard(); copied != "重要、紧急" {
				t.Fatalf("selected embedded text copied as %q", copied)
			}
		})
	}
}

func TestNoteSectionPointerSelectionCopiesThroughMenu(t *testing.T) {
	ed := New("![[Source#Details]]")
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("Status\n\n✅ 完成\n\n⭐ 重要、紧急\n\n👥 会议"), Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	child := noteSectionForTest(ed, "Source#Details").editor
	if child == nil {
		t.Fatal("missing embedded child editor")
	}
	rowIndex := -1
	for i := range child.rows {
		if strings.Contains(child.rows[i].leaf.Block.Text(), "重要、紧急") {
			rowIndex = i
			break
		}
	}
	if rowIndex < 0 {
		t.Fatal("embedded row with selected phrase not laid out")
	}
	row := child.rows[rowIndex]
	surface, ok := tester.Find("文档")
	if !ok {
		t.Fatal("missing document surface")
	}
	parent := ed.rows[0]
	dx, dy := ed.visualOffset(parent)
	x0 := surface.X + parent.rect.X + dx
	y0 := surface.Y + parent.rect.Y + dy + 36
	startX := x0 + row.rect.X + 2
	endX := x0 + row.rect.X + row.rect.W - 2
	y := y0 + row.y + row.size/2
	before := tester.Image()
	tester.Press(startX, y)
	tester.Move(endX, y)
	tester.Release(endX, y)
	tester.Frame()
	if sel := child.Selection().Range; sel.Start == sel.End {
		t.Fatal("dragging inside the embedded section selected nothing")
	}
	after := tester.Image()
	changed := 0
	for py := max(0, int(y-row.size/2)); py <= min(after.Bounds().Dy()-1, int(y+row.size/2)); py++ {
		for px := max(0, int(startX)); px <= min(after.Bounds().Dx()-1, int(endX)); px++ {
			if before.RGBAAt(px, py) != after.RGBAAt(px, py) {
				changed++
			}
		}
	}
	if changed < 50 {
		t.Fatalf("embedded selection is not highlighted: %d pixels changed", changed)
	}
	tester.SetClipboard("")
	tester.Command("copy")
	tester.Frame()
	copied := tester.Clipboard()
	if !strings.Contains(copied, "重要、紧急") {
		t.Fatalf("menu copy missed the selected embedded text: %q", copied)
	}
	if strings.Contains(copied, "完成") || strings.Contains(copied, "会议") {
		t.Fatalf("menu copy included unselected embedded content: %q", copied)
	}
}

func TestNoteSectionTypingAndComposition(t *testing.T) {
	for _, mode := range []string{"typing", "composition"} {
		t.Run(mode, func(t *testing.T) {
			ed, tester := newTester("")
			focus(ed, tester)
			if mode == "composition" {
				tester.Compose("![[笔记#架构]]", 10)
				if ed.Doc.Blocks[0].Kind != "paragraph" {
					t.Fatal("composition promoted before commit")
				}
				tester.Type("![[笔记#架构]]")
			} else {
				for _, character := range "![[笔记#架构]]" {
					tester.Type(string(character))
				}
			}
			if !isNoteSectionEmbed(ed.Doc.Blocks[0]) || ed.Doc.Blocks[0].URL != "笔记#架构" {
				t.Fatalf("not converted: %+v", ed.Doc.Blocks[0])
			}
			tester.Type("后续")
			if len(ed.Doc.Blocks) != 2 || ed.Doc.Blocks[1].Text() != "后续" {
				t.Fatal("typing changed embedded source")
			}
		})
	}
}

func TestNoteSectionAutoPairedClosersPromote(t *testing.T) {
	for _, mode := range []string{"typing", "composition"} {
		t.Run(mode, func(t *testing.T) {
			ed, tester := newTester("")
			focus(ed, tester)
			for _, part := range []string{"!", "[", "[", "日记模板.md", "#", "这是2级标题"} {
				if mode == "composition" && (part == "日记模板.md" || part == "这是2级标题") {
					tester.Compose(part, ui.UTF16Len(part))
				}
				tester.Type(part)
			}
			if ed.Text() != "![[日记模板.md#这是2级标题]]" {
				t.Fatalf("auto pair text: %q", ed.Text())
			}
			tester.Frame()
			tester.Advance(noteSectionIdle + 10*time.Millisecond)
			tester.Frame()
			if !isNoteSectionEmbed(ed.Doc.Blocks[0]) || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
				t.Fatalf("auto-paired closers stayed literal: %+v", ed.Doc.Blocks[0])
			}
		})
	}
}

func TestNoteSectionPrefixBangPromotes(t *testing.T) {
	ed, tester := newTester("[[日记模板.md#这是2级标题]]")
	focus(ed, tester)
	ed.SetSelection(0, 0)
	tester.Frame()
	tester.Type("!")
	if !isNoteSectionEmbed(ed.Doc.Blocks[0]) || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
		t.Fatalf("prefix ! stayed literal: %+v", ed.Doc.Blocks[0])
	}
}

func TestEmbedCompletionOpensForDocuments(t *testing.T) {
	ed := New("")
	tester := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, ed, Options{Width: w, Theme: c.Theme(), WikiSuggest: func(string) []WikiItem {
			return []WikiItem{{Name: "日记模板", Hint: "Personal"}}
		}})
	}, 900, 650)
	tester.Frame()
	focus(ed, tester)
	for _, part := range []string{"!", "[", "["} {
		tester.Type(part)
	}
	tester.Frame()
	if !ed.wiki.open || len(ed.wiki.items) == 0 || !ed.wiki.embed {
		t.Fatalf("embed completion did not open: open=%v items=%d embed=%v", ed.wiki.open, len(ed.wiki.items), ed.wiki.embed)
	}
}

func TestEmbedCompletionPicksDocumentThenHeading(t *testing.T) {
	ed := New("")
	tester := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, ed, Options{Width: w, Theme: c.Theme(),
			WikiSuggest: func(typed string) []WikiItem {
				if typed != "" && !strings.Contains("日记模板", typed) {
					return nil
				}
				return []WikiItem{{Name: "日记模板", Hint: "Personal"}}
			},
			WikiHeadingSuggest: func(target, typed string) []WikiItem {
				if target != "日记模板" {
					t.Fatalf("heading target %q", target)
				}
				items := []WikiItem{{Name: "这是2级标题", Hint: "2 级标题"}, {Name: "这是5级标题", Hint: "5 级标题"}}
				if typed == "" {
					return items
				}
				var out []WikiItem
				for _, it := range items {
					if strings.Contains(it.Name, typed) {
						out = append(out, it)
					}
				}
				return out
			},
		})
	}, 900, 650)
	tester.Frame()
	focus(ed, tester)
	for _, part := range []string{"!", "[", "["} {
		tester.Type(part)
	}
	tester.Frame()
	if !ed.wiki.open || ed.wiki.heading {
		t.Fatalf("document completion: open=%v heading=%v", ed.wiki.open, ed.wiki.heading)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[日记模板]]" {
		t.Fatalf("document completion text %q", got)
	}
	tester.Type("#")
	tester.Frame()
	if !ed.wiki.open || !ed.wiki.heading || len(ed.wiki.items) != 2 {
		t.Fatalf("heading completion: open=%v heading=%v items=%d", ed.wiki.open, ed.wiki.heading, len(ed.wiki.items))
	}
	tester.Type("5级")
	tester.Frame()
	if len(ed.wiki.items) != 1 || ed.wiki.items[0].Name != "这是5级标题" {
		t.Fatalf("heading filter: %+v", ed.wiki.items)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[日记模板#这是5级标题]]" {
		t.Fatalf("heading completion text %q", got)
	}
	if ed.wiki.open {
		t.Fatal("menu stayed open")
	}
}

func TestNoteSectionTypingInsideCodeStaysLiteral(t *testing.T) {
	ed, tester := newTester("")
	focus(ed, tester)
	tester.Key(ui.Cmd, ui.KeyE)
	tester.Type("![[Source#Details]]")
	block := ed.Doc.Blocks[0]
	if block.Kind != "paragraph" || block.Text() != "![[Source#Details]]" || !block.Runs[0].Style.Code {
		t.Fatalf("inline code converted to embed: %+v", block)
	}
}

func TestNoteSectionCompositionUnmarkCommit(t *testing.T) {
	ed, tester := newTester("")
	focus(ed, tester)
	ref := "![[日记模板.md#这是2级标题]]"
	tester.Compose(ref, document.Len(ref))
	ed.UnmarkText()
	tester.Frame()
	if !isNoteSectionEmbed(ed.Doc.Blocks[0]) || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
		t.Fatalf("unmark commit stayed literal: %+v", ed.Doc.Blocks[0])
	}
}

func TestNoteSectionPasteAndMatchStyle(t *testing.T) {
	ed, tester := newTester("")
	focus(ed, tester)
	tester.SetClipboard("![[日记模板.md#这是2级标题]]")
	tester.Key(ui.Cmd|ui.Shift, ui.KeyV)
	if !isNoteSectionEmbed(ed.Doc.Blocks[0]) {
		t.Fatalf("plain paste stayed literal: %+v", ed.Doc.Blocks[0])
	}
}

func TestNoteSectionImportedLiteralStaysLiteralAfterUnmark(t *testing.T) {
	ed := New(`!\[\[Source#Details]]`)
	ed.SetSelection(ed.Len(), ed.Len())
	ed.UnmarkText()
	if ed.Doc.Blocks[0].Kind != "paragraph" || ed.Doc.Blocks[0].Text() != "![[Source#Details]]" {
		t.Fatalf("unmark converted imported literal: %+v", ed.Doc.Blocks[0])
	}
}

func TestNoteSectionChineseTypingWithIME(t *testing.T) {
	ed, tester := newTester("")
	focus(ed, tester)
	for _, part := range []string{"!", "[", "[", "日记模板", ".md#", "这是2级标题", "]", "]"} {
		if strings.ContainsAny(part, "日这") {
			tester.Compose(part, document.Len(part))
		}
		tester.Type(part)
	}
	if !isNoteSectionEmbed(ed.Doc.Blocks[0]) || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
		t.Fatalf("Chinese typing stayed literal: %+v", ed.Doc.Blocks[0])
	}
}

func TestNoteSectionClosersInLiteralContexts(t *testing.T) {
	for _, source := range []string{"`![[Source#Details]]`", "prefix ![[Source#Details]]"} {
		ed := New(source)
		ed.SetSelection(ed.Len()-1, ed.Len()-1)
		if ed.skipNoteSectionCloser(nil, "]") {
			t.Fatalf("skipped literal closer in %q", source)
		}
	}
}

func TestNoteSectionEscapedSyntaxStaysLiteralAfterUnmark(t *testing.T) {
	ed := New("")
	ed.ReplaceText(nil, `\![[Source#Details]]`)
	ed.UnmarkText()
	if len(ed.Doc.Blocks) != 1 || ed.Doc.Blocks[0].Kind != "paragraph" || ed.Doc.Blocks[0].Text() != `\![[Source#Details]]` {
		t.Fatalf("unmark converted literal syntax: %+v", ed.Doc.Blocks)
	}
}

func TestNoteSectionCacheSeparatesWidthsAndPreservesZoom(t *testing.T) {
	ed := New("![[Source#Details]]\n\n![[Source#Details]]")
	ed.Doc.Blocks[1].Indent = 2
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), Zoom: 1.5, LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: ImportMarkdown("A paragraph long enough to wrap differently at different widths."), Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	if len(ed.noteSections) != 2 || ed.rows[0].noteSection == ed.rows[1].noteSection {
		t.Fatalf("same reference should keep per-layout child editors: cache=%d", len(ed.noteSections))
	}
	for _, row := range []row{ed.rows[0], ed.rows[1]} {
		if row.noteSection.editor.zoomFactor() != 1.5 {
			t.Fatalf("embedded zoom = %v; want 1.5", row.noteSection.editor.zoomFactor())
		}
	}
}

func TestNoteSectionNestedPDFRevisionInvalidatesParent(t *testing.T) {
	ed := New("![[Source#Details]]")
	revision := uint64(1)
	options := Options{Width: 800, Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown("![[file.pdf#page=1]]"), Key: ref, Revision: 1, Options: Options{
			LoadPDF: func(string) (*pdfdoc.Document, uint64, error) { return nil, revision, nil },
		}}, nil
	}}
	tester := ui.NewTester(func(context *ui.Context) { options.Theme = context.Theme(); View(context, ed, options) }, 800, 700)
	tester.Frame()
	revision++
	if !ed.noteSectionsStale() {
		t.Fatal("nested PDF revision change did not stale parent section")
	}
}

func TestNoteSectionNestedDatabaseRevisionInvalidatesParent(t *testing.T) {
	ed := New("![[Source#Details]]")
	revision := uint64(1)
	options := Options{Width: 800, Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown(FormatDatabaseEmbed(DatabaseEmbedSpec{Target: "source.db.md", ViewID: "main"}, "Snapshot")), Key: ref, Revision: 1, Options: Options{
			LoadDatabase: func(string) (*database.Store, dbview.Options, uint64, error) {
				return nil, dbview.Options{}, revision, nil
			},
			DatabaseSnapshot: func(string, string) string { return fmt.Sprint("revision ", revision) },
		}}, nil
	}}
	tester := ui.NewTester(func(context *ui.Context) { options.Theme = context.Theme(); View(context, ed, options) }, 800, 700)
	tester.Frame()
	revision++
	if !ed.noteSectionsStale() {
		t.Fatal("nested database revision change did not stale parent section")
	}
}

func TestNoteSectionPaintCullsLongChild(t *testing.T) {
	ed := New("![[Source#Details]]")
	source := ImportMarkdown("## Details\n\n" + strings.Repeat("Long section paragraph\n\n", 1000))
	tester := ui.NewTester(func(context *ui.Context) {
		View(context, ed, Options{Width: 800, Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
			return NoteSection{Document: source, Key: ref, Revision: 1}, nil
		}})
	}, 800, 700)
	tester.Frame()
	child := noteSectionForTest(ed, "Source#Details").editor
	ed.Scroll.Y = child.contentEnd / 2
	tester.Frame()
	if child.Scroll.Y <= 0 || child.viewport > 700 {
		t.Fatalf("child did not inherit visible viewport: top=%v height=%v", child.Scroll.Y, child.viewport)
	}
	visible := 0
	for range child.visibleRows(40) {
		visible++
	}
	if visible == 0 || visible > 50 {
		t.Fatalf("paint visits %d of %d rows", visible, len(child.rows))
	}
}

func TestNoteSectionCyclesAndCachePruning(t *testing.T) {
	ed := New("![[Source#Details]]")
	var options Options
	options = Options{Width: 800, Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown("## Details\n\n![[Source#Details]]"), Revision: 1, Key: ref, Options: options}, nil
	}}
	ed.loadNoteSection = options.LoadNoteSection
	ed.layout(options)
	child := noteSectionForTest(ed, "Source#Details").editor
	if child == nil || noteSectionForTest(child, "Source#Details").err == "" {
		t.Fatal("cycle not stopped")
	}
	if ed.noteSectionsStale() {
		t.Fatal("unchanged cycle forces perpetual layout")
	}
	ed.Engine.ReplaceDocument(ImportMarkdown("Removed"))
	ed.layout(options)
	if len(ed.noteSections) != 0 {
		t.Fatal("removed embeds retained")
	}
}

func TestEmbedCompletionWithoutAutoPairAndNoCreateItem(t *testing.T) {
	ed := New("")
	ed.noAutoPair = true
	tester := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, ed, Options{Width: w, Theme: c.Theme(),
			WikiSuggest: func(typed string) []WikiItem {
				if typed != "" && !strings.Contains("2026.11.30", typed) {
					return nil
				}
				return []WikiItem{{Name: "2026.11.30", Hint: "Personal"}}
			},
			WikiHeadingSuggest: func(target, typed string) []WikiItem {
				if target != "2026.11.30" {
					return nil
				}
				return []WikiItem{{Name: "总结", Hint: "2 级标题"}}
			},
		})
	}, 900, 650)
	tester.Frame()
	focus(ed, tester)
	for _, part := range []string{"!", "[", "["} {
		tester.Type(part)
	}
	tester.Frame()
	tester.Type("不存在的笔记")
	tester.Frame()
	if ed.wiki.open {
		t.Fatalf("embed completion should not offer create-new-document item: %+v", ed.wiki.items)
	}

	ed.Engine.ReplaceDocument(ImportMarkdown(""))
	ed.SetSelection(0, 0)
	tester.Frame()
	for _, part := range []string{"!", "[", "["} {
		tester.Type(part)
	}
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[2026.11.30]]" {
		t.Fatalf("text after document pick without auto-pair = %q", got)
	}
	tester.Type("#")
	tester.Frame()
	if !ed.wiki.open || !ed.wiki.heading || len(ed.wiki.items) != 1 || ed.wiki.items[0].Name != "总结" {
		t.Fatalf("heading completion did not open without auto-pair: open=%v heading=%v items=%+v", ed.wiki.open, ed.wiki.heading, ed.wiki.items)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[2026.11.30#总结]]" {
		t.Fatalf("text after heading pick = %q", got)
	}
}
