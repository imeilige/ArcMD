package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCmdXCutsCurrentParagraph(t *testing.T) {
	e, tt := newTester("First\n\nSecond\n\nThird")
	focus(e, tt)
	e.SetSelection(8, 8) // inside Second
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyX)
	if got := blockTexts(e); got != "First,Third" {
		t.Fatalf("Cmd+X removed %q, want the current paragraph gone", got)
	}
	if got := tt.Clipboard(); got != "Second" {
		t.Fatalf("clipboard after cutting the line = %q; want %q", got, "Second")
	}
	next, ok := e.Engine.LeafByID(e.Doc.Blocks[1].ID)
	if !ok || e.Caret != next.Start {
		t.Fatalf("caret after cutting = %d; want the start of the next paragraph (%d)", e.Caret, next.Start)
	}

	tt.Key(ui.Cmd, ui.KeyZ)
	if got := blockTexts(e); got != "First,Second,Third" {
		t.Fatalf("undo after cutting the line = %q", got)
	}
}

func TestCmdXCutsOneLineInsideCodeBlock(t *testing.T) {
	e, tt := newTester("```go\na\nb\nc\n```")
	focus(e, tt)
	e.SetSelection(2, 2) // start of the middle line
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyX)
	if got := e.Doc.Blocks[0].Text(); got != "a\nc" {
		t.Fatalf("code block after cutting its middle line = %q; want %q", got, "a\nc")
	}
	if got := tt.Clipboard(); got != "b" {
		t.Fatalf("clipboard after cutting the code line = %q; want %q", got, "b")
	}
	if len(e.Doc.Blocks) != 1 || e.Doc.Blocks[0].Kind != "code" {
		t.Fatalf("cutting one line should keep the code block: %+v", e.Doc.Blocks)
	}

	tt.Key(ui.Cmd, ui.KeyZ)
	if got := e.Doc.Blocks[0].Text(); got != "a\nb\nc" {
		t.Fatalf("undo after cutting the code line = %q", got)
	}
}
