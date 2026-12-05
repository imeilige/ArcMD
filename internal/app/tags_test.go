package app

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
	"github.com/egoist/mygo/ui"
)

func TestRenameTagEverywhere(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	for name, md := range map[string]string{"A.md": "# 甲\n\n今天 #工作 很忙", "Journal/B.md": "# 乙\n\n#工作/2026 和 #职场\n\n```\n#工作 in code\n```"} {
		vault.Write(root(a), name, md)
	}
	a.refreshTree()
	a.open("A.md")
	a.refreshSearch()
	tt.Frame()
	a.openPalette()
	a.palette.query = "#工作"
	tt.Frame()
	if err := tt.Click("重命名或合并标签 #工作…"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	a.tagRename.to = "职场"
	tt.Frame()
	if !tt.HasText("已有标签 #职场（1 篇），将合并为一个。") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(a.doc.ed.Text(), "#职场 很忙") {
		t.Fatal("open document", a.doc.ed.Text())
	}
	b, _ := vault.Read(root(a), "Journal/B.md")
	if !strings.Contains(b, "#职场/2026") || !strings.Contains(b, "#工作 in code") {
		t.Fatal("other document; code unchanged", b)
	}
	if !tt.HasText("已合并到 #职场，共 2 篇文档") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	b, _ = vault.Read(root(a), "Journal/B.md")
	if !strings.Contains(b, "#工作/2026") || !strings.Contains(a.doc.ed.Text(), "#工作 很忙") {
		t.Fatal("undo")
	}
}

func TestTagRenameUpdatesFooterAfterAutosaveAndReload(t *testing.T) {
	a, tt := newTestApp(t)
	doc := editor.ImportMarkdown("# 标签测试\n\n😀 #very-long-tag-name <!-- note -->。\n")
	raw, err := doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "TagReview.arcmd", raw); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	a.open("TagReview.arcmd")
	tt.Frame()
	if !slices.Contains(a.doc.footer.tags, "very-long-tag-name") {
		t.Fatalf("expected initial footer tag, got %v", a.doc.footer.tags)
	}

	// Simulate real desktop async background saves & search refreshes.
	posted := make(chan func(), 16)
	a.search.async = true
	a.runAsync = func(fn func()) { posted <- fn }

	a.renameTag("very-long-tag-name", "short")
	tt.Frame()
	if !slices.Contains(a.doc.footer.tags, "short") || slices.Contains(a.doc.footer.tags, "very-long-tag-name") {
		t.Fatalf("footer did not update right after renameTag: %v", a.doc.footer.tags)
	}

	// Drain initial refreshSearch (which read the pre-save disk file), then let async autosave write.
	(<-posted)()
	tt.Advance(autosaveDelay + 100*time.Millisecond)
	tt.Frame()
	if !a.doc.saving {
		t.Fatal("expected async autosave to start")
	}
	// Apply async autosave completion WITHOUT yet finishing the post-save refreshSearch.
	(<-posted)()
	tt.Frame()
	if a.doc.dirty() {
		t.Fatal("expected document clean after async autosave")
	}
	if !slices.Contains(a.doc.footer.tags, "short") || slices.Contains(a.doc.footer.tags, "very-long-tag-name") {
		t.Fatalf("footer reverted to old tag after autosave before search refresh completed: %v", a.doc.footer.tags)
	}

	// Press Ctrl+R (reload from disk) and confirm footer still shows the new tag.
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
	if !slices.Contains(a.doc.footer.tags, "short") || slices.Contains(a.doc.footer.tags, "very-long-tag-name") {
		t.Fatalf("footer showed stale tag after Ctrl+R reload: %v", a.doc.footer.tags)
	}
	// Drain every pending background search refresh before exiting so TempDir cleanup is clean.
	for a.search.busy || len(posted) > 0 {
		(<-posted)()
	}
	tt.Frame()
	if !slices.Contains(a.doc.footer.tags, "short") || slices.Contains(a.doc.footer.tags, "very-long-tag-name") {
		t.Fatalf("footer stale after background search refresh settled: %v", a.doc.footer.tags)
	}
}

func relativeLuminance(c ui.Color) float64 {
	return 0.2126*srgbChanToLinear(c.R) + 0.7152*srgbChanToLinear(c.G) + 0.0722*srgbChanToLinear(c.B)
}

func contrastRatio(a, b ui.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestSpaceTagBadgesHarmonyContrastAndSpaceFollow(t *testing.T) {
	// 1. Subtags share the same slot as their parent tag and case-fold cleanly.
	if got, want := wiki.TagSlot("工作/2026", editor.TagPaletteSize), wiki.TagSlot("工作", editor.TagPaletteSize); got != want {
		t.Fatalf("subtag slot %d != root slot %d", got, want)
	}
	if got, want := wiki.TagSlot("#ClaudeCode", editor.TagPaletteSize), wiki.TagSlot("claudecode", editor.TagPaletteSize); got != want {
		t.Fatalf("case-folded slot %d != %d", got, want)
	}

	// 2. Across every preset page (Brand, Brand pairs, Pastel, Drab, Greyscale)
	// in both light and dark paper modes, every slot keeps WCAG AA contrast and
	// tight perceptual lightness cohesion ("颜色差距不要太大").
	for _, dark := range []bool{false, true} {
		docTh := documentTheme(dark)
		for _, page := range space.PresetPages {
			for _, sw := range page.Swatches {
				th := space.Theme{Colors: sw, Intensity: 1.0, Appearance: space.AppearanceLight}
				if dark {
					th.Appearance = space.AppearanceDark
				}
				look := lookOf(th, dark)
				pal := spaceTagBadges(look, docTh.Background, docTh.Text, dark)
				var minFillL, maxFillL float64 = 1, 0
				for i, bs := range pal {
					cr := contrastRatio(bs.Text, bs.Fill)
					if cr < 4.5 {
						t.Fatalf("page=%s swatch=%v dark=%v slot=%d: text/fill contrast %.2f < 4.5", page.Name, sw, dark, i, cr)
					}
					l, _, _ := colorToOKLab(bs.Fill)
					minFillL = min(minFillL, l)
					maxFillL = max(maxFillL, l)
				}
				if maxFillL-minFillL > 0.035 {
					t.Fatalf("page=%s swatch=%v dark=%v: fill lightness spread %.4f too wide", page.Name, sw, dark, maxFillL-minFillL)
				}
			}
		}
	}

	// 3. Changing the active space's theme updates footer & editor badge colors,
	// and clicking a dot badge in the footer opens the command palette for #tag.
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	sp.SetTheme(space.Theme{Colors: []string{"#F29BBB", "#EFB19B"}, Intensity: 1.0, Appearance: space.AppearanceLight})
	if err := vault.Write(root(a), "Tags.md", "# 标签样式\n\n正文里的 #独立开发 #Mac软件推荐 #Markdown #效率工具。\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	a.open("Tags.md")
	tt.SetSize(1180, 760)
	tt.Frame()

	rosePal := a.pageStyle(false).Tags
	sp.SetTheme(space.Theme{Colors: []string{"#34E895", "#38E5E7"}, Intensity: 1.0, Appearance: space.AppearanceLight})
	tt.Frame()
	mintPal := a.pageStyle(false).Tags
	if rosePal[0].Dot == mintPal[0].Dot || rosePal[0].Fill == mintPal[0].Fill {
		t.Fatalf("badge palette did not adapt to space theme change: rose=%+v mint=%+v", rosePal[0], mintPal[0])
	}
	// Ensure hue difference within a single space stays analogous (<= 55°).
	_, a0, b0 := colorToOKLab(mintPal[0].Dot)
	h0 := math.Atan2(b0, a0)
	for i, bs := range mintPal {
		if i == 3 {
			continue // soft tinted neutral slot
		}
		_, ai, bi := colorToOKLab(bs.Dot)
		diff := math.Abs(math.Remainder(math.Atan2(bi, ai)-h0, 2*math.Pi)) * (180 / math.Pi)
		if diff > 55 {
			t.Fatalf("slot %d hue drifted %.1f° away from space anchor (> 55°)", i, diff)
		}
	}

	if err := tt.Click("标签 独立开发"); err != nil {
		t.Fatalf("click footer badge: %v", err)
	}
	tt.Frame()
	if !a.palette.open || a.palette.query != "#独立开发" {
		t.Fatalf("clicking footer badge did not open #独立开发 palette: open=%v query=%q", a.palette.open, a.palette.query)
	}
}

func TestTagBadgeSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render tag badges")
	sampleMD := "# ArcMD v0.5.0 发布手记\n\n" +
		"- **Amphibious Databases (`.db.md`)**: 9 native 120Hz views where every record stays a plain `.md` file.\n" +
		"- **Local Coding Agent MCP (`arcmd mcp`)**: live edits stream over local IPC with full undo preserved.\n\n" +
		"行内标签预览：#独立开发 #Mac软件推荐 #Markdown #笔记软件 #效率工具 #ClaudeCode #多维表格 #开源项目 #Golang #程序员日常\n"

	cases := []struct {
		name   string
		colors []string
		dark   bool
	}{
		{"badge-rose-light", []string{"#F29BBB", "#EFB19B"}, false},
		{"badge-sky-light", []string{"#6CBAD9", "#7F7EDC"}, false},
		{"badge-mint-light", []string{"#34E895", "#38E5E7"}, false},
		{"badge-rose-dark", []string{"#F29BBB", "#EFB19B"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			sp := a.state.ActiveSpace()
			appMode := space.AppearanceLight
			if tc.dark {
				appMode = space.AppearanceDark
			}
			sp.SetTheme(space.Theme{Colors: tc.colors, Intensity: 0.9, Appearance: appMode})
			if err := vault.Write(root(a), "Release.md", sampleMD); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.refreshSearch()
			a.open("Release.md")
			tt.SetSize(1120, 700)
			tt.SetDark(tc.dark)
			tt.Frame()
			tt.Frame()
			savePNG(t, filepath.Join(dir, tc.name+".png"), tt)
		})
	}
}

func TestCodeBlockHashNotTreatedAsTag(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()

	md := "# 26 - 如何提高 JSON 解析的性能?\n\n" +
		"```cpp\n" +
		"#include \"simdjson/jsonparser.h\"\n" +
		"```\n\n" +
		"使用 `#define FOO` 的宏定义，参考 #性能优化。\n"
	if err := vault.Write(root(a), "26 - 如何提高 JSON 解析的性能.md", md); err != nil {
		t.Fatal(err)
	}

	// Also test .arcmd format containing a code block with #include and prose #归档.
	arcmdDoc := editor.ImportMarkdown("# ArcMD 代码测试\n\n```c\n#include <stdio.h>\n```\n\n正文 #归档\n")
	arcmdRaw, err := arcmdDoc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "CodeArcmd.arcmd", arcmdRaw); err != nil {
		t.Fatal(err)
	}

	a.refreshTree()
	a.refreshSearch()
	a.open("26 - 如何提高 JSON 解析的性能.md")
	tt.Frame()

	// 1. Command palette "#include" must NOT offer tag rename or tag hits.
	a.openPalette()
	a.palette.query = "#include"
	tt.Frame()
	if tt.HasText("重命名或合并标签 #include…") {
		t.Fatalf("palette unexpectedly offered tag rename for #include: %v", tt.Texts())
	}
	if hits := a.liveIndex().Tagged("include", nil); len(hits) != 0 {
		t.Fatalf("Tagged(include) = %+v, want empty", hits)
	}

	// 2. Full-text search for "simdjson" inside the code block MUST still work.
	if hits := a.textHits("simdjson"); len(hits) != 1 || hits[0].Path != "26 - 如何提高 JSON 解析的性能.md" {
		t.Fatalf("textHits(simdjson) = %+v, want 1 hit", hits)
	}

	// 3. Command palette "#性能优化" MUST find the document and offer rename.
	a.palette.query = "#性能优化"
	tt.Frame()
	if !tt.HasText("重命名或合并标签 #性能优化…") || !tt.HasText("26 - 如何提高 JSON 解析的性能") {
		t.Fatalf("palette missing #性能优化 tag results: %v", tt.Texts())
	}
	a.palette.open = false
	tt.Frame()

	// 4. Footer tags across clean .md, live rich edits, pending source edits, and .arcmd.
	assertFooter := func(label string, want []string) {
		t.Helper()
		if !slices.Equal(a.doc.footer.tags, want) {
			t.Fatalf("%s: footer.tags = %v, want %v", label, a.doc.footer.tags, want)
		}
	}
	assertFooter("clean-md", []string{"性能优化"})

	// Live unsaved rich edit.
	end := a.doc.ed.Len()
	a.doc.ed.Replace(end, end, " #新增")
	tt.Frame()
	assertFooter("live-rich", []string{"性能优化", "新增"})

	// Switch to source mode with pending edits.
	a.toggleSource()
	tt.Frame()
	a.doc.preview += "\n```\n#pragma once\n```\n#源码标签\n"
	tt.Frame()
	gotSourceTags, ok := a.liveIndex().TagsOf(a.doc.space.ID, a.doc.rel)
	if !ok || !slices.Equal(gotSourceTags, []string{"性能优化", "新增", "源码标签"}) {
		t.Fatalf("pending-source liveIndex.TagsOf = %v (ok=%v), want [性能优化 新增 源码标签]", gotSourceTags, ok)
	}
	if ft := a.footerData(a.doc).tags; !slices.Equal(ft, []string{"性能优化", "新增", "源码标签"}) {
		t.Fatalf("pending-source footerData.tags = %v, want [性能优化 新增 源码标签]", ft)
	}
	a.toggleSource()
	tt.Frame()

	// .arcmd document.
	a.open("CodeArcmd.arcmd")
	tt.Frame()
	assertFooter("arcmd", []string{"归档"})

	// 5. Readonly doc with #include ONLY in a code block must NOT be counted as skipped.
	a.open("26 - 如何提高 JSON 解析的性能.md")
	tt.Frame()
	a.doc.ed.ReadOnly = true
	a.renameTag("include", "header")
	tt.Frame()
	if !tt.HasText("没有文档使用 #include。") {
		t.Fatalf("readonly doc with #include only in code block was not ignored: %v", tt.Texts())
	}
}
