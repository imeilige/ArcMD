package document

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestImageReplacementRandomUndoSequence(t *testing.T) {
	e := NewEngine(New())
	b := NewBlock("image", "Description")
	b.URL = "missing.png"
	e.Insert(b)
	encoded, _ := e.Doc.Encode()
	states := []string{encoded}
	rng := rand.New(rand.NewSource(93))
	for i := 0; i < 40; i++ {
		if rng.Intn(3) == 0 {
			e.SetSelection(0, 0)
			e.Replace(0, 0, "字")
		} else {
			if !e.ReplaceImage(b.ID, e.Doc.Blocks[0].URL, fmt.Sprintf("assets/%d.png", i)) {
				t.Fatal("valid replacement rejected")
			}
		}
		encoded, err := e.Doc.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(encoded); err != nil {
			t.Fatal("replacement produced an invalid document", err)
		}
		states = append(states, encoded)
	}
	for i := len(states) - 2; i >= 0; i-- {
		e.Undo()
		if encoded, _ := e.Doc.Encode(); encoded != states[i] {
			t.Fatalf("undo %d lost image data", i)
		}
	}
	for i := 1; i < len(states); i++ {
		e.Redo()
		if encoded, _ := e.Doc.Encode(); encoded != states[i] {
			t.Fatalf("redo %d lost image data", i)
		}
	}
}

func TestReplaceImageKeepsIdentityUndoAndEncoding(t *testing.T) {
	e := NewEngine(New())
	b := NewBlock("image", "A description")
	b.URL = "missing.png"
	e.Insert(b)
	before, _ := e.Doc.Encode()
	if !e.ReplaceImage(b.ID, "missing.png", "assets/fixed.png") {
		t.Fatal("replace")
	}
	if e.Doc.Blocks[0].ID != b.ID || e.Doc.Blocks[0].Text() != "A description" {
		t.Fatal("replacement changed image identity or description")
	}
	text, err := e.Doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Decode(text)
	if err != nil || doc.Blocks[0].URL != "assets/fixed.png" {
		t.Fatal("replacement did not round trip", err)
	}
	e.Undo()
	if got, _ := e.Doc.Encode(); got != before {
		t.Fatal("undo changed more than the image source")
	}
	e.Redo()
	if e.ReplaceImage(b.ID, "missing.png", "stale.png") || e.ReplaceImage("deleted", "assets/fixed.png", "other.png") {
		t.Fatal("stale image replacement accepted")
	}
}

func TestRelocateImagesKeepsUndoAndRoundTrip(t *testing.T) {
	doc := New()
	picture := NewBlock("image", "A picture")
	picture.URL = "assets/old.png"
	doc.Blocks = append(doc.Blocks, picture)
	doc.Cover = "assets/old.png"
	e := NewEngine(doc)
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 30; i++ {
		e.SetSelection(rng.Intn(Len(e.Doc.Blocks[0].Text())+1), 0)
		e.Replace(e.Anchor, e.Caret, "x")
		if i%5 == 0 {
			e.SetCover("")
			e.SetCover("assets/old.png")
		}
	}
	e.Undo()
	e.RelocateImages(map[string]string{"assets/old.png": "assets/moved.png"})
	check := func() {
		t.Helper()
		e.Doc.MapImages(func(url string) string {
			if url == "assets/old.png" {
				t.Fatal("old URL restored")
			}
			return url
		})
		text, err := e.Doc.Encode()
		if err != nil {
			t.Fatal(err)
		}
		round, err := Decode(text)
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := round.Encode(); again != text {
			t.Fatal("round trip changed document")
		}
	}
	check()
	for e.CanUndo() {
		e.Undo()
		check()
	}
	for e.CanRedo() {
		e.Redo()
		check()
	}
}

func TestBlockAlignAndImageWidthClearHeightUndo(t *testing.T) {
	e := NewEngine(New())
	img := NewBlock("image", "pic")
	img.URL = "assets/a.png"
	img.ImageWidth = 300
	img.ImageHeight = 180
	e.Insert(img)
	imgID := e.Doc.Blocks[0].ID

	if !e.SetBlockAlign(imgID, "left") || e.Doc.Blocks[0].Align != "left" {
		t.Fatal("SetBlockAlign left failed")
	}
	if e.SetBlockAlign(imgID, "left") {
		t.Fatal("redundant SetBlockAlign should return false")
	}
	if e.SetBlockAlign(imgID, "invalid") {
		t.Fatal("invalid align should be rejected")
	}
	e.SetImageWidth(imgID, 420)
	if e.Doc.Blocks[0].ImageWidth != 420 || e.Doc.Blocks[0].ImageHeight != 0 {
		t.Fatalf("SetImageWidth should clear ImageHeight, got %v x %v", e.Doc.Blocks[0].ImageWidth, e.Doc.Blocks[0].ImageHeight)
	}
	e.SetImageWidth(imgID, 0)
	if e.Doc.Blocks[0].ImageWidth != 0 || e.Doc.Blocks[0].ImageHeight != 0 {
		t.Fatalf("SetImageWidth(0) should reset both, got %v x %v", e.Doc.Blocks[0].ImageWidth, e.Doc.Blocks[0].ImageHeight)
	}

	e.Undo()
	if e.Doc.Blocks[0].ImageWidth != 420 {
		t.Fatalf("undo width got %v, want 420", e.Doc.Blocks[0].ImageWidth)
	}
	e.Undo()
	if e.Doc.Blocks[0].ImageWidth != 300 || e.Doc.Blocks[0].ImageHeight != 180 {
		t.Fatalf("undo height restore got %v x %v", e.Doc.Blocks[0].ImageWidth, e.Doc.Blocks[0].ImageHeight)
	}
	e.Undo()
	if e.Doc.Blocks[0].Align != "" {
		t.Fatalf("undo align got %q", e.Doc.Blocks[0].Align)
	}

	e.ReadOnly = true
	if e.SetBlockAlign(imgID, "right") {
		t.Fatal("readOnly SetBlockAlign should fail")
	}
	e.SetImageWidth(imgID, 200)
	if e.Doc.Blocks[0].ImageWidth != 300 {
		t.Fatal("readOnly SetImageWidth should be ignored")
	}
}

func TestInlineImageReplaceSizeDeleteAndReadOnly(t *testing.T) {
	p := NewBlock("paragraph", "")
	p.Runs = []Run{
		{Text: "hi "},
		InlineImageRun(InlineImage{URL: "assets/old.png", Alt: "badge", Width: 24, Height: 24}, Style{Link: "https://example.com"}),
		{Text: " end"},
	}
	doc := &Document{Format: "arcmd", Version: CurrentVersion, Blocks: []*Block{p}}
	e := NewEngine(doc)
	at := Len("hi ")

	if !e.ReplaceInlineImage(at, "assets/old.png", "assets/new.png") {
		t.Fatal("ReplaceInlineImage failed")
	}
	gotRun := e.Doc.Blocks[0].Runs[1]
	if gotRun.Image.URL != "assets/new.png" || gotRun.Image.Alt != "badge" || gotRun.Style.Link != "https://example.com" {
		t.Fatalf("ReplaceInlineImage corrupted run: %+v", gotRun)
	}
	if e.ReplaceInlineImage(at, "assets/old.png", "assets/stale.png") {
		t.Fatal("stale expectedURL should fail")
	}

	if !e.SetInlineImageSize(at, 120, 0) {
		t.Fatal("SetInlineImageSize failed")
	}
	gotRun = e.Doc.Blocks[0].Runs[1]
	if gotRun.Image.Width != 120 || gotRun.Image.Height != 0 {
		t.Fatalf("SetInlineImageSize got %v x %v", gotRun.Image.Width, gotRun.Image.Height)
	}

	if !e.DeleteInlineImage(at) {
		t.Fatal("DeleteInlineImage failed")
	}
	if e.Doc.Blocks[0].Text() != "hi  end" {
		t.Fatalf("after DeleteInlineImage text = %q", e.Doc.Blocks[0].Text())
	}

	e.Undo()
	if len(e.Doc.Blocks[0].Runs) < 2 || e.Doc.Blocks[0].Runs[1].Image.URL != "assets/new.png" {
		t.Fatalf("undo DeleteInlineImage failed: %+v", e.Doc.Blocks[0].Runs)
	}
	e.Undo()
	if e.Doc.Blocks[0].Runs[1].Image.Width != 24 || e.Doc.Blocks[0].Runs[1].Image.Height != 24 {
		t.Fatalf("undo SetInlineImageSize failed: %+v", e.Doc.Blocks[0].Runs[1].Image)
	}
	e.Undo()
	if e.Doc.Blocks[0].Runs[1].Image.URL != "assets/old.png" {
		t.Fatalf("undo ReplaceInlineImage failed: %+v", e.Doc.Blocks[0].Runs[1].Image)
	}

	e.ReadOnly = true
	if e.ReplaceInlineImage(at, "assets/old.png", "assets/ro.png") || e.SetInlineImageSize(at, 80, 0) || e.DeleteInlineImage(at) {
		t.Fatal("readOnly inline image mutations should fail")
	}
}
