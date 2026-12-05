package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func buildLongSampleEPUB(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addStored := func(name, content string) {
		hdr := &zip.FileHeader{Name: name, Method: zip.Store}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	addBytes := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	addStored("mimetype", "application/epub+zip")
	addBytes("META-INF/container.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`))

	addBytes("OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:arcmd-readingpos-epub</dc:identifier>
    <dc:title>长篇电子书测试</dc:title>
    <dc:creator>ArcMD</dc:creator>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch3" href="ch3.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="ch3"/>
  </spine>
</package>`))

	addBytes("OEBPS/nav.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<body>
  <nav epub:type="toc">
    <ol>
      <li><a href="ch1.xhtml">封面与前言</a></li>
      <li><a href="ch2.xhtml">第二章 深度阅读正文</a></li>
      <li><a href="ch3.xhtml">第三章 尾声</a></li>
    </ol>
  </nav>
</body>
</html>`))

	addBytes("OEBPS/ch1.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>封面与前言</title></head><body>
  <h1>封面与前言</h1>
  <p>这是本书的第一章封面页，用来验证切文稿或重启后不会错误跳回此处。</p>
</body></html>`))

	var ch2 strings.Builder
	ch2.WriteString(`<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>第二章 深度阅读正文</title></head><body><h1>第二章 深度阅读正文</h1>`)
	for i := 1; i <= 70; i++ {
		fmt.Fprintf(&ch2, "<p>第 %02d 段正文：为了验证 EPUB 章节内部滚动偏移量在切换文稿、前后导航以及重启应用后都可以准确恢复，这里填充足够多的高密度段落内容。</p>", i)
	}
	ch2.WriteString(`</body></html>`)
	addBytes("OEBPS/ch2.xhtml", []byte(ch2.String()))

	addBytes("OEBPS/ch3.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>第三章 尾声</title></head><body>
  <h1>第三章 尾声</h1>
  <p>全书完。</p>
</body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeLongMarkdown(title string, paragraphs int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	for i := 1; i <= paragraphs; i++ {
		fmt.Fprintf(&b, "第 %02d 段：这是一段用于测试文档垂直滚动记忆与前进后退恢复的文本内容，确保文档高度远超视口。\n\n", i)
	}
	return b.String()
}

func TestEPUBSwitchRestoresChapterAndScroll(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "长篇测试书.epub"), buildLongSampleEPUB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Other.md", makeLongMarkdown("Other", 20)); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	a.open("长篇测试书.epub")
	tt.Frame()
	tt.Frame()

	a.doc.book.GoToChapter(1, true)
	tt.Frame()
	tt.Frame()

	// Scroll down within chapter 2 using PageDown so real viewport scrolling is exercised.
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	tt.Frame()
	chBefore, scrollBefore := a.doc.book.Position()
	if chBefore != 1 || scrollBefore < 100 {
		t.Fatalf("expected chapter 1 with scroll >= 100, got ch=%d scroll=%.1f", chBefore, scrollBefore)
	}

	// Switch to another Markdown document and back.
	a.open("Other.md")
	tt.Frame()
	a.open("长篇测试书.epub")
	tt.Frame()
	tt.Frame()

	if a.doc == nil || !a.doc.isBook() {
		t.Fatalf("expected EPUB document active, got %+v", a.doc)
	}
	chAfter, scrollAfter := a.doc.book.Position()
	if chAfter != 1 || math.Abs(float64(scrollAfter-scrollBefore)) > 2 {
		t.Fatalf("expected restored chapter=1 scroll=%.1f, got ch=%d scroll=%.1f", scrollBefore, chAfter, scrollAfter)
	}

	// Manually returning to chapter 0 top clears the remembered progress.
	a.doc.book.GoToChapter(0, true)
	tt.Frame()
	tt.Frame()
	a.open("Other.md")
	tt.Frame()
	a.open("长篇测试书.epub")
	tt.Frame()
	tt.Frame()
	chCleared, scrollCleared := a.doc.book.Position()
	if chCleared != 0 || scrollCleared > 1 {
		t.Fatalf("expected cleared reading progress at chapter 0 top, got ch=%d scroll=%.1f", chCleared, scrollCleared)
	}
}

func TestHistoryBackForwardRemembersReadingPositions(t *testing.T) {
	a, tt := newTestApp(t)
	if err := vault.Write(root(a), "NoteA.md", makeLongMarkdown("Note A", 80)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root(a), "BookB.epub"), buildLongSampleEPUB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "NoteC.md", makeLongMarkdown("Note C", 80)); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	// Open NoteA and scroll down.
	a.open("NoteA.md")
	tt.Frame()
	tt.Frame()
	a.doc.ed.Scroll.Y = 320
	tt.Frame()

	// Open BookB, jump to chapter 2 and scroll down.
	a.open("BookB.epub")
	tt.Frame()
	tt.Frame()
	a.doc.book.GoToChapter(1, true)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	tt.Frame()
	bookCh, bookScroll := a.doc.book.Position()
	if bookCh != 1 || bookScroll < 100 {
		t.Fatalf("expected BookB chapter 1 scroll >= 100, got ch=%d scroll=%.1f", bookCh, bookScroll)
	}

	// Open NoteC and scroll down.
	a.open("NoteC.md")
	tt.Frame()
	tt.Frame()
	a.doc.ed.Scroll.Y = 420
	tt.Frame()

	// Back to BookB.
	a.goHistory(-1)
	tt.Frame()
	tt.Frame()
	if a.doc == nil || a.doc.rel != "BookB.epub" || !a.doc.isBook() {
		t.Fatalf("expected BookB on first back, got %+v", a.doc)
	}
	gotCh, gotScroll := a.doc.book.Position()
	if gotCh != 1 || math.Abs(float64(gotScroll-bookScroll)) > 2 {
		t.Fatalf("expected BookB ch=1 scroll=%.1f after back, got ch=%d scroll=%.1f", bookScroll, gotCh, gotScroll)
	}

	// Back to NoteA.
	a.goHistory(-1)
	tt.Frame()
	tt.Frame()
	if a.doc == nil || a.doc.rel != "NoteA.md" {
		t.Fatalf("expected NoteA on second back, got %+v", a.doc)
	}
	if math.Abs(float64(a.doc.ed.Scroll.Y-320)) > 2 {
		t.Fatalf("expected NoteA scroll=320 after back, got %.1f", a.doc.ed.Scroll.Y)
	}

	// Rapid forward twice without an intermediate frame must not overwrite BookB's saved position.
	a.goHistory(1)
	a.goHistory(1)
	tt.Frame()
	tt.Frame()
	if a.doc == nil || a.doc.rel != "NoteC.md" {
		t.Fatalf("expected NoteC after double forward, got %+v", a.doc)
	}
	if math.Abs(float64(a.doc.ed.Scroll.Y-420)) > 2 {
		t.Fatalf("expected NoteC scroll=420 after forward, got %.1f", a.doc.ed.Scroll.Y)
	}

	// Stepping back again must still land at BookB's chapter 2 scrolled offset.
	a.goHistory(-1)
	tt.Frame()
	tt.Frame()
	gotCh, gotScroll = a.doc.book.Position()
	if gotCh != 1 || math.Abs(float64(gotScroll-bookScroll)) > 2 {
		t.Fatalf("expected BookB ch=1 scroll=%.1f after rapid forward & back, got ch=%d scroll=%.1f", bookScroll, gotCh, gotScroll)
	}
}

func TestPDFSwitchAndHistoryRestoresPageAndScroll(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "Spec.pdf"), buildRichSamplePDF(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Notes.md", "# Notes\n\nBody.\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	a.open("Spec.pdf")
	tt.Frame()
	tt.Frame()
	a.doc.pdf.GoToPage(1, true)
	tt.Frame()
	tt.Frame()
	a.doc.pdf.Scroll.Y += 80
	tt.Frame()

	wantPage, wantFrac := a.doc.pdf.Position()
	if wantPage != 1 || wantFrac <= 0 {
		t.Fatalf("expected PDF page=1 frac>0, got page=%d frac=%.3f", wantPage, wantFrac)
	}

	a.open("Notes.md")
	tt.Frame()
	a.goHistory(-1)
	tt.Frame()
	tt.Frame()

	if a.doc == nil || !a.doc.isPDF() || a.doc.rel != "Spec.pdf" {
		t.Fatalf("expected Spec.pdf after back, got %+v", a.doc)
	}
	gotPage, gotFrac := a.doc.pdf.Position()
	if gotPage != wantPage || math.Abs(float64(gotFrac-wantFrac)) > 0.03 {
		t.Fatalf("expected PDF restored page=%d frac=%.3f, got page=%d frac=%.3f", wantPage, wantFrac, gotPage, gotFrac)
	}
}

func TestReadingPositionPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{ConfigDir: filepath.Join(dir, "config"), DocumentsDir: filepath.Join(dir, "docs")}

	a1, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a1.tour = tour{}
	a1.tourSeen()
	if sp := a1.state.ActiveSpace(); sp != nil && sp.Theme != nil {
		sp.Theme.TimeGradient = false
		sp.Theme.Noise = 0
	}
	a1.qa.listModels = func(agent.Settings) ([]string, error) { return nil, os.ErrNotExist }
	a1.pluginsUI.sync = true
	a1.pluginsUI.httpClient = &http.Client{Transport: offlineTransport{}}
	t.Cleanup(a1.closePlugins)

	if err := os.WriteFile(filepath.Join(root(a1), "Persist.epub"), buildLongSampleEPUB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	a1.refreshTree()
	tt1 := ui.NewTester(a1.View, 1200, 760)
	tt1.SetLocale("zh-Hans")
	tt1.SetTitleBar(ui.TitleBar{Height: 46, Left: 78})

	a1.open("Persist.epub")
	tt1.Frame()
	tt1.Frame()
	a1.doc.book.GoToChapter(1, true)
	tt1.Frame()
	tt1.Frame()
	tt1.Key(0, ui.KeyPageDown)
	tt1.Frame()
	tt1.Frame()

	wantCh, wantScroll := a1.doc.book.Position()
	if wantCh != 1 || wantScroll < 100 {
		t.Fatalf("expected chapter 1 scroll >= 100 before restart, got ch=%d scroll=%.1f", wantCh, wantScroll)
	}
	a1.flushReadingPositions()

	a2, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a2.tour = tour{}
	a2.tourSeen()
	if sp := a2.state.ActiveSpace(); sp != nil && sp.Theme != nil {
		sp.Theme.TimeGradient = false
		sp.Theme.Noise = 0
	}
	a2.qa.listModels = func(agent.Settings) ([]string, error) { return nil, os.ErrNotExist }
	a2.pluginsUI.sync = true
	a2.pluginsUI.httpClient = &http.Client{Transport: offlineTransport{}}
	t.Cleanup(a2.closePlugins)

	tt2 := ui.NewTester(a2.View, 1200, 760)
	tt2.SetLocale("zh-Hans")
	tt2.SetTitleBar(ui.TitleBar{Height: 46, Left: 78})
	tt2.Frame()
	tt2.Frame()

	if a2.doc == nil || !a2.doc.isBook() || a2.doc.rel != "Persist.epub" {
		t.Fatalf("expected Persist.epub restored on startup, got %+v", a2.doc)
	}
	gotCh, gotScroll := a2.doc.book.Position()
	if gotCh != wantCh || math.Abs(float64(gotScroll-wantScroll)) > 2 {
		t.Fatalf("expected persisted ch=%d scroll=%.1f after restart, got ch=%d scroll=%.1f", wantCh, wantScroll, gotCh, gotScroll)
	}
}

func TestExplicitChapterJumpOverridesSavedReadingPosition(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "Guide.epub"), buildLongSampleEPUB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Index.md", "# Index\n\n[Chapter 1](Guide.epub#chapter=1)\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	a.open("Guide.epub")
	tt.Frame()
	tt.Frame()
	a.doc.book.GoToChapter(1, true)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	tt.Frame()

	a.open("Index.md")
	tt.Frame()
	a.openBookFrom(a.doc, "Guide.epub#chapter=1", false)
	tt.Frame()
	tt.Frame()

	if a.doc == nil || !a.doc.isBook() || a.doc.rel != "Guide.epub" {
		t.Fatalf("expected Guide.epub open, got %+v", a.doc)
	}
	gotCh, gotScroll := a.doc.book.Position()
	if gotCh != 0 || gotScroll > 1 {
		t.Fatalf("expected explicit #chapter=1 jump at chapter 0 top, got ch=%d scroll=%.1f", gotCh, gotScroll)
	}
}

func TestReadingPositionFollowsRenameAndForgetOnTrash(t *testing.T) {
	a, tt := newTestApp(t)
	a.trashFile = func(p string) error { return os.RemoveAll(p) }
	sp := a.state.ActiveSpace()

	if err := os.WriteFile(filepath.Join(root(a), "OldBook.epub"), buildLongSampleEPUB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Scratch.md", "# Scratch\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	a.open("OldBook.epub")
	tt.Frame()
	tt.Frame()
	a.doc.book.GoToChapter(1, true)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	tt.Frame()
	wantCh, wantScroll := a.doc.book.Position()
	if wantCh != 1 || wantScroll < 100 {
		t.Fatalf("expected ch=1 scroll>=100 before rename, got ch=%d scroll=%.1f", wantCh, wantScroll)
	}

	a.open("Scratch.md")
	tt.Frame()

	// Rename OldBook.epub -> NewBook.epub
	a.renameIn(sp, "OldBook.epub")
	a.newName = "NewBook"
	a.commitRename()
	tt.Frame()

	if _, ok := a.readingPos[place{sp.ID, "OldBook.epub"}]; ok {
		t.Fatalf("expected OldBook.epub reading position moved away")
	}
	a.open("NewBook.epub")
	tt.Frame()
	tt.Frame()
	gotCh, gotScroll := a.doc.book.Position()
	if gotCh != wantCh || math.Abs(float64(gotScroll-wantScroll)) > 2 {
		t.Fatalf("expected renamed EPUB to keep ch=%d scroll=%.1f, got ch=%d scroll=%.1f", wantCh, wantScroll, gotCh, gotScroll)
	}

	// Trash NewBook.epub and verify reading position is forgotten.
	a.open("Scratch.md")
	tt.Frame()
	a.trash("NewBook.epub")
	tt.Frame()
	if _, ok := a.readingPos[place{sp.ID, "NewBook.epub"}]; ok {
		t.Fatalf("expected trashed NewBook.epub reading position forgotten")
	}
}
