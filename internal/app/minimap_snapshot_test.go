package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func minimapSample() string {
	var b strings.Builder
	b.WriteString(writingSample)
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "\n\n## 章节 %d\n\n这是第 %d 节的正文，用来说明文档小地图如何缩略整篇文档，并在长文里保留段落、代码块与表格的轮廓。\n\n```go\nfunc section%d() string {\n    return \"keep it simple\"\n}\n```\n", i+1, i+1, i+1)
	}
	return b.String()
}

// TestMinimapSnapshot renders the overview strip on and off, in both paper
// colors, and the narrow case where it steps aside.
func TestMinimapSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the document minimap")
	for _, tc := range []struct {
		name          string
		on, dark      bool
		width, height int
		rightOutline  bool
		outlineOpen   bool
		openFind      bool
		typewriter    bool
		scrollY       float32
		sample        string
	}{
		{"minimap-off", false, false, 1240, 940, false, false, false, false, 1200, ""},
		{"minimap-on", true, false, 1240, 940, false, false, false, false, 1200, ""},
		{"minimap-on-dark", true, true, 1240, 940, false, false, false, false, 1200, ""},
		{"minimap-on-narrow", true, false, 620, 700, false, false, false, false, 1200, ""},
		{"minimap-on-right-outline", true, false, 1500, 940, true, true, false, false, 1200, ""},
		{"minimap-on-right-outline-closed", true, false, 1500, 940, true, false, false, false, 1200, ""},
		{"minimap-on-find", true, false, 1240, 820, false, false, true, false, 0, ""},
		{"minimap-on-short", true, false, 1240, 820, false, false, false, false, 0, "# 短文档测试\n\n这里只有一行非常简短的正文。"},
		{"minimap-on-typewriter-bottom", true, false, 1240, 820, false, false, false, true, 999999, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(tc.width, tc.height)
			tt.SetDark(tc.dark)
			a.prefs.Minimap = tc.on
			a.prefs.OutlineClosed = !tc.outlineOpen
			a.prefs.Typewriter = tc.typewriter
			if tc.rightOutline {
				a.prefs.OutlinePosition = "right"
			}
			sample := tc.sample
			if sample == "" {
				sample = minimapSample()
			}
			openSample(t, a, "Minimap.arcmd", sample)
			settle(tt)
			if tc.scrollY > 0 {
				a.doc.ed.Scroll.Y = tc.scrollY
			}
			if tc.openFind {
				a.doc.ed.OpenFind(false)
			}
			settle(tt)
			savePNG(t, filepath.Join(dir, tc.name+".png"), tt)
		})
	}
}
