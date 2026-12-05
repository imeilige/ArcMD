package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func assertDiskLineEnding(t *testing.T, text string, want editor.LineEnding) {
	t.Helper()
	switch want {
	case editor.LineEndingCRLF:
		for i := 0; i < len(text); i++ {
			if text[i] == '\n' && (i == 0 || text[i-1] != '\r') {
				t.Fatalf("disk file has bare LF at byte %d: %q", i, text)
			}
			if text[i] == '\r' && (i+1 >= len(text) || text[i+1] != '\n') {
				t.Fatalf("disk file has bare CR at byte %d: %q", i, text)
			}
		}
		if !strings.HasSuffix(text, "\r\n") {
			t.Fatalf("disk file missing CRLF suffix: %q", text)
		}
	case editor.LineEndingLF:
		if strings.ContainsRune(text, '\r') {
			t.Fatalf("disk file contains CR in LF mode: %q", text)
		}
		if !strings.HasSuffix(text, "\n") {
			t.Fatalf("disk file missing LF suffix: %q", text)
		}
	default:
		t.Fatalf("unexpected target line ending %q", want)
	}
}

// End-to-end reproduction of issue #135 across rich editing, sync save, and
// async autosave, plus explicit LF / CRLF preference overrides.
func TestLineEndingPreservedAndNormalizedOnRichSave(t *testing.T) {
	a, tt := newTestApp(t)
	crlfDoc := strings.Join([]string{
		"# Windows 文档",
		"",
		"- 第一项",
		"- 第二项",
		"",
		"```go",
		"fmt.Println(1)",
		"fmt.Println(2)",
		"```",
		"",
		"| 列1 | 列2 |",
		"|---|---|",
		"| 内容1 | 内容2 |",
		"| 最后一行 | 内容 |",
	}, "\r\n") + "\r\n"
	if err := vault.Write(root(a), "CRLF.md", crlfDoc); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("CRLF.md")
	tt.Frame()

	// Opening must not mark the document dirty or alter disk bytes.
	if a.doc.dirty() {
		t.Fatal("newly opened CRLF document unexpectedly marked dirty")
	}

	// Edit a list item in rich editor and let autosave persist it.
	leaves := a.doc.ed.Doc.Leaves()
	var listPos int
	found := false
	for _, leaf := range leaves {
		if leaf.Block.Kind == "bullet" && leaf.Block.Text() == "第二项" {
			listPos = leaf.End
			found = true
			break
		}
	}
	if !found {
		t.Fatal("target list item leaf not found")
	}
	focusDocument(a, tt)
	a.doc.ed.SetSelection(listPos, listPos)
	tt.Frame()
	tt.Type("补充")
	tt.Frame()
	tt.Advance(autosaveDelay + 100*time.Millisecond)
	tt.Frame()

	saved, err := vault.Read(root(a), "CRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, saved, editor.LineEndingCRLF)
	want := strings.Replace(crlfDoc, "- 第二项\r\n", "- 第二项补充\r\n", 1)
	if saved != want {
		t.Fatalf("auto-preserved CRLF mismatch:\ngot:  %q\nwant: %q", saved, want)
	}

	// Switching preference to LF writes uniform LF on next edit (including async autosave).
	a.prefs.LineEnding = "lf"
	a.search.async = true
	done := make(chan func(), 4)
	a.runAsync = func(fn func()) { done <- fn }
	tt.Type("!")
	tt.Frame()
	tt.Advance(autosaveDelay + 100*time.Millisecond)
	tt.Frame()
	if !a.doc.saving {
		t.Fatal("expected async autosave to start")
	}
	select {
	case fn := <-done:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("async autosave timed out")
	}
	savedLF, err := vault.Read(root(a), "CRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, savedLF, editor.LineEndingLF)
	if !strings.Contains(savedLF, "- 第二项补充!\n") {
		t.Fatalf("LF save missing edited text: %q", savedLF)
	}

	// Switching preference to CRLF converts back to uniform CRLF on next edit.
	a.search.async = false
	a.runAsync = nil
	a.prefs.LineEnding = "crlf"
	tt.Type("?")
	tt.Frame()
	a.saveNow()
	savedCRLF, err := vault.Read(root(a), "CRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, savedCRLF, editor.LineEndingCRLF)
	if !strings.Contains(savedCRLF, "- 第二项补充!?\r\n") {
		t.Fatalf("CRLF save missing edited text: %q", savedCRLF)
	}
}

// Source mode edits use LF inside the TextArea buffer, never falsely dirty a
// CRLF file on entry, and normalize uniformly back to CRLF on save and after
// switching back to rich mode.
func TestLineEndingSourceModeAndRoundTrip(t *testing.T) {
	a, tt := newTestApp(t)
	crlfDoc := "# 标题\r\n\r\n第一行\r\n\r\n```go\r\nprintln(1)\r\n```\r\n"
	if err := vault.Write(root(a), "SourceCRLF.md", crlfDoc); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("SourceCRLF.md")
	tt.Frame()

	// Enter source mode: buffer uses clean LF, document remains clean.
	a.toggleSource()
	tt.Frame()
	if strings.ContainsRune(a.doc.preview, '\r') {
		t.Fatalf("source buffer should normalize CR away: %q", a.doc.preview)
	}
	if a.doc.dirty() {
		t.Fatal("entering source mode on a clean CRLF document should not mark dirty")
	}

	// Edit in source mode (with LF newline) and save: disk stays uniform CRLF.
	a.doc.preview = "# 标题\n\n第一行\n新增一行\n\n```go\nprintln(1)\n```\n"
	a.doc.noteSourceText()
	tt.Frame()
	a.saveNow()
	savedSource, err := vault.Read(root(a), "SourceCRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, savedSource, editor.LineEndingCRLF)
	wantSource := "# 标题\r\n\r\n第一行\r\n新增一行\r\n\r\n```go\r\nprintln(1)\r\n```\r\n"
	if savedSource != wantSource {
		t.Fatalf("source save CRLF mismatch:\ngot:  %q\nwant: %q", savedSource, wantSource)
	}
	if a.doc.dirty() {
		t.Fatal("document should be clean after source save")
	}

	// Edit in source mode WITHOUT saving, return to rich mode, then save:
	// the remembered CRLF style must still be preserved.
	a.doc.preview = "# 标题\n\n第一行\n新增两行\n\n```go\nprintln(1)\n```\n"
	a.doc.noteSourceText()
	a.toggleSource()
	tt.Frame()
	if !a.doc.dirty() {
		t.Fatal("returning to rich mode with unsaved source edit should stay dirty")
	}
	a.saveNow()
	savedRich, err := vault.Read(root(a), "SourceCRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, savedRich, editor.LineEndingCRLF)
	if !strings.Contains(savedRich, "新增两行\r\n") {
		t.Fatalf("rich save after source switch lost edit or CRLF: %q", savedRich)
	}
	// Also verify async source autosave preserves CRLF cleanly.
	a.toggleSource()
	tt.Frame()
	a.search.async = true
	done := make(chan func(), 4)
	a.runAsync = func(fn func()) { done <- fn }
	a.doc.preview = "# 标题\n\n第一行\n新增三行\n\n```go\nprintln(1)\n```\n"
	a.doc.noteSourceText()
	tt.Frame()
	tt.Advance(autosaveDelay + 100*time.Millisecond)
	tt.Frame()
	if !a.doc.saving {
		t.Fatal("expected async source autosave to start")
	}
	select {
	case fn := <-done:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("async source autosave timed out")
	}
	savedAsyncSource, err := vault.Read(root(a), "SourceCRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, savedAsyncSource, editor.LineEndingCRLF)
	if !strings.Contains(savedAsyncSource, "新增三行\r\n") {
		t.Fatalf("async source save lost edit or CRLF: %q", savedAsyncSource)
	}
	if a.doc.dirty() {
		t.Fatal("document should be clean after async source save")
	}
}

// New documents, daily notes, exports, and global replace follow the active
// line-ending preference and preserve existing CRLF files in Auto mode.
func TestLineEndingNewDocExportAndGlobalReplace(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()

	// Default Auto creates LF new documents.
	a.newDoc("")
	tt.Frame()
	autoNew, err := vault.Read(root(a), a.doc.rel)
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, autoNew, editor.LineEndingLF)

	// CRLF preference creates CRLF new documents, daily notes, and Markdown exports.
	a.prefs.LineEnding = "crlf"
	a.newDoc("")
	tt.Frame()
	crlfNew, err := vault.Read(root(a), a.doc.rel)
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, crlfNew, editor.LineEndingCRLF)

	a.openDaily()
	tt.Frame()
	dailyText, err := vault.Read(root(a), a.doc.rel)
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, dailyText, editor.LineEndingCRLF)

	// Export Markdown honors the active document's target line ending (CRLF here).
	exportSrc := a.doc.title()
	a.exportMarkdown()
	exportedRel := ""
	for _, n := range a.docs {
		if strings.Contains(n.Path, exportSrc+" Export") {
			exportedRel = n.Path
			break
		}
	}
	if exportedRel == "" {
		t.Fatalf("exported Markdown file not found for %q", exportSrc)
	}
	exportedText, err := vault.Read(root(a), exportedRel)
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, exportedText, editor.LineEndingCRLF)

	// Global replace in Auto mode preserves CRLF on closed CRLF files.
	a.prefs.LineEnding = ""
	target := "# ReplaceDoc\r\n\r\nOldToken here\r\n\r\n```txt\r\nkeep line 1\r\nkeep line 2\r\n```\r\n"
	if err := vault.Write(root(a), "ClosedCRLF.md", target); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	a.replace.find = "OldToken"
	a.replace.with = "NewToken"
	a.replaceEverywhere()
	replaced, err := vault.Read(root(a), "ClosedCRLF.md")
	if err != nil {
		t.Fatal(err)
	}
	assertDiskLineEnding(t, replaced, editor.LineEndingCRLF)
	if replaced != strings.Replace(target, "OldToken", "NewToken", 1) {
		t.Fatalf("global replace altered CRLF or untouched lines:\ngot:  %q", replaced)
	}
}

func TestSettingsLineEndingControl(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	a, tt := newTestApp(t)
	tt.SetSize(1200, 760)
	settle(tt)

	a.openSettings(tabGeneral)
	scrollSettingsTo(t, tt, "换行符")
	if !tt.HasText("自动") || !tt.HasText("LF") || !tt.HasText("CRLF") {
		t.Fatalf("expected line ending segmented options in Settings > General")
	}

	if err := tt.Click("CRLF"); err != nil {
		t.Fatalf("click CRLF: %v", err)
	}
	tt.Frame()
	if a.prefs.LineEnding != "crlf" {
		t.Fatalf("LineEnding after clicking CRLF = %q; want crlf", a.prefs.LineEnding)
	}
	loaded, err := a.prefStore.Load()
	if err != nil || loaded.LineEnding != "crlf" {
		t.Fatalf("persisted LineEnding = %q, err=%v; want crlf", loaded.LineEnding, err)
	}

	if err := tt.Click("LF"); err != nil {
		t.Fatalf("click LF: %v", err)
	}
	tt.Frame()
	if a.prefs.LineEnding != "lf" {
		t.Fatalf("LineEnding after clicking LF = %q; want lf", a.prefs.LineEnding)
	}

	if err := tt.Click("自动"); err != nil {
		t.Fatalf("click 自动: %v", err)
	}
	tt.Frame()
	if a.prefs.LineEnding != "" {
		t.Fatalf("LineEnding after clicking 自动 = %q; want empty", a.prefs.LineEnding)
	}

	// Verify English translation renders cleanly too.
	a.prefs.Language = "en"
	a.applyLanguage()
	tt.Frame()
	scrollSettingsTo(t, tt, "Line Endings")
	if !tt.HasText("Auto") || !tt.HasText("LF") || !tt.HasText("CRLF") {
		t.Fatalf("expected English line ending options (Line Endings / Auto / LF / CRLF)")
	}
}
