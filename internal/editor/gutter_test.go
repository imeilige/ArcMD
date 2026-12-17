package editor

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOutlineToggleSharesBlockPlusCenter(t *testing.T) {
	doc := New("# Title\n\n## Section\n\nParagraph text\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n")
	for _, width := range []int{760, 1200, 1800} {
		full := width == 1800
		t.Run(fmt.Sprintf("width-%d-full-%v", width, full), func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				w, _ := c.Size()
				View(c, doc, Options{Width: w, Theme: c.Theme(), Outline: true, SetOutline: func(bool) {}, FullWidth: full})
			}, width, 700)
			tt.Frame()
			openAt, ok := tt.Find("展开目录")
			if !ok {
				t.Fatalf("width %d: outline toggle not found: %q", width, tt.Texts())
			}
			openCenter := openAt.X + openAt.W/2
			if len(doc.handles) < 4 {
				t.Fatalf("width %d: want heading, paragraph and table handles, got %d", width, len(doc.handles))
			}
			for _, handle := range doc.handles {
				plus := handle.plus()
				plusCenter := plus.X + plus.W/2
				if math.Abs(float64(openCenter-plusCenter)) > 0.5 {
					t.Fatalf("width %d: outline center %v and %s plus center %v differ", width, openCenter, doc.Doc.Blocks[handle.index].Kind, plusCenter)
				}
				if plus.X < 0 {
					t.Fatalf("width %d: %s plus clipped at %v", width, doc.Doc.Blocks[handle.index].Kind, plus)
				}
			}
		})
	}
}
