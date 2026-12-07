package document

import "testing"

func TestQuoteFoldsConsecutiveQuotes(t *testing.T) {
	d := New()
	q1 := NewBlock("quote", "first line")
	q2 := NewBlock("quote", "second line")
	q3 := NewBlock("quote", "third line")
	after := NewBlock("paragraph", "after quote")
	d.Blocks = []*Block{q1, q2, q3, after}

	e := NewEngine(d)
	if !e.Doc.CanFold(q1.ID) || !e.Doc.FoldableBlocks()[q1.ID] {
		t.Fatal("a quote followed by another quote must fold")
	}
	if e.Doc.CanFold(q3.ID) || e.Doc.FoldableBlocks()[q3.ID] {
		t.Fatal("the last quote in a run has nothing to fold")
	}
	if e.Doc.CanFold(after.ID) || e.Doc.FoldableBlocks()[after.ID] {
		t.Fatal("a paragraph must not fold")
	}

	e.ToggleFold(q1.ID)
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("expected first quote to fold")
	}
	hidden := e.Doc.HiddenBlocks()
	if hidden[q2.ID] != q1.ID || hidden[q3.ID] != q1.ID {
		t.Fatalf("folded quote must hide following consecutive quotes, got hidden=%v", hidden)
	}
	if hidden[after.ID] != "" {
		t.Fatal("folded quote hid the following paragraph")
	}

	// A single quote has nothing to fold but can still be explicitly folded
	// once written; unfolding restores its sibling quotes.
	e.ToggleFold(q1.ID)
	if e.Doc.Blocks[0].Folded {
		t.Fatal("expected second ToggleFold to unfold")
	}
	if len(e.Doc.HiddenBlocks()) != 0 {
		t.Fatal("unfolded quote still hides blocks")
	}
}

func TestQuoteFoldRoundTripsAndValidates(t *testing.T) {
	d := New()
	q1 := NewBlock("quote", "first")
	q2 := NewBlock("quote", "second")
	d.Blocks = []*Block{q1, q2}
	e := NewEngine(d)
	e.ToggleFold(q1.ID)
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("expected quote to fold")
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("folded quote must be valid: %v", err)
	}
	encoded, err := e.Doc.Encode()
	if err != nil {
		t.Fatalf("encode folded quote: %v", err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatalf("decode folded quote: %v", err)
	}
	if !decoded.Blocks[0].Folded || decoded.Blocks[1].Folded {
		t.Fatalf("unexpected decoded fold states: %v, %v", decoded.Blocks[0].Folded, decoded.Blocks[1].Folded)
	}

	// A quote that stops being a quote clears its fold.
	e.SetBlocksKind([]string{q1.ID}, "paragraph", 0)
	if e.Doc.Blocks[0].Folded {
		t.Fatal("paragraph must not keep a quote's fold")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatalf("document invalid after quote became paragraph: %v", err)
	}
}
