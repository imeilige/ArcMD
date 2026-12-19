package update

import (
	"reflect"
	"testing"
)

func TestReleaseURL(t *testing.T) {
	if got := ReleaseURL("0.2.0"); got != "https://github.com/Ciao1019/ArcMD/releases/tag/v0.2.0" {
		t.Fatal(got)
	}
	if got := ReleaseURL("v0.2.0"); got != "https://github.com/Ciao1019/ArcMD/releases/tag/v0.2.0" {
		t.Fatal(got)
	}
	if got := ReleaseURL(""); got != "https://github.com/Ciao1019/ArcMD/releases/latest" {
		t.Fatal(got)
	}
}

func TestLines(t *testing.T) {
	notes := "## What's Changed\r\n\r\n\r\n* **Faster** search by @someone in https://github.com/Ciao1019/ArcMD/pull/12\n- See [the docs](https://example.com) and `code`\n1. First\n\nPlain text  \n\n"
	want := []string{
		"What's Changed",
		"",
		"• Faster search by @someone in #12",
		"• See the docs and code",
		"• First",
		"",
		"Plain text",
	}
	if got := Lines(notes); !reflect.DeepEqual(got, want) {
		t.Fatalf("Lines:\n got %q\nwant %q", got, want)
	}
	if got := Lines("\n\n"); len(got) != 0 {
		t.Fatalf("empty notes: %q", got)
	}
}

func TestReleaseNotes(t *testing.T) {
	changelog := "# Changelog\r\n\r\n" +
		"## 0.6.0\r\n\r\n" +
		"Summary line.\r\n\r\n" +
		"### 新功能\r\n\r\n" +
		"- Feature A\r\n\r\n" +
		"## 0.5.7\n\n" +
		"Middle release.\n\n" +
		"### 修复\n\n" +
		"- Fix B\n\n" +
		"## 0.5.6\n\n" +
		"Final release.\n"

	got060 := ReleaseNotes(changelog, "0.6.0")
	want060 := "Summary line.\n\n### 新功能\n\n- Feature A"
	if got060 != want060 {
		t.Fatalf("0.6.0 notes mismatch:\n got %q\nwant %q", got060, want060)
	}
	if gotV := ReleaseNotes(changelog, " v0.6.0 "); gotV != want060 {
		t.Fatalf("v-prefixed mismatch:\n got %q\nwant %q", gotV, want060)
	}

	got057 := ReleaseNotes(changelog, "0.5.7")
	want057 := "Middle release.\n\n### 修复\n\n- Fix B"
	if got057 != want057 {
		t.Fatalf("middle version mismatch:\n got %q\nwant %q", got057, want057)
	}

	if got056 := ReleaseNotes(changelog, "0.5.6"); got056 != "Final release." {
		t.Fatalf("final version mismatch: %q", got056)
	}
	if got := ReleaseNotes(changelog, "9.9.9"); got != "" {
		t.Fatalf("missing version should be empty, got %q", got)
	}
	if got := ReleaseNotes(changelog, ""); got != "" {
		t.Fatalf("empty version should be empty, got %q", got)
	}
}

func TestExtractReleaseMeta(t *testing.T) {
	raw := "\r\n<!-- arcmd-release: icon=🌅 cover=gradient:sea -->\r\n\r\n### 新功能\r\n\r\n- Item\r\n"
	meta, body := ExtractReleaseMeta(raw)
	if meta.Icon != "🌅" || meta.Cover != "gradient:sea" {
		t.Fatalf("explicit meta mismatch: %+v", meta)
	}
	if body != "### 新功能\n\n- Item" {
		t.Fatalf("body mismatch: %q", body)
	}

	metaDef, bodyDef := ExtractReleaseMeta("### 新功能\n\n- Item")
	if metaDef.Icon != "✨" || metaDef.Cover != "gradient:dawn" || bodyDef != "### 新功能\n\n- Item" {
		t.Fatalf("default meta mismatch: %+v body=%q", metaDef, bodyDef)
	}

	metaInvalid, _ := ExtractReleaseMeta("<!-- arcmd-release: icon=\"🚀\" cover=gradient:unknown -->\n\nBody")
	if metaInvalid.Icon != "🚀" || metaInvalid.Cover != "gradient:dawn" {
		t.Fatalf("invalid cover should fall back to gradient:dawn: %+v", metaInvalid)
	}
}

func TestLinesRichMarkdown(t *testing.T) {
	notes := "<!-- arcmd-release: icon=🌅 cover=gradient:dawn -->\n\n" +
		"> [!IMPORTANT]\n" +
		"> <span data-emoji=\"🚀\"></span>本版本推出 <mark>空间书桌</mark> 与 <span data-mark=\"wavy\" data-mark-color=\"blue\">24 小时主题</span>，快捷键 <kbd>⌘H</kbd>。\n\n" +
		"<div class=\"arcmd-columns\" data-widths=\"50,50\">\n\n" +
		"<div class=\"arcmd-column\">\n\n" +
		"### 亮点\n\n" +
		"- 支持 [#159](https://github.com/Ciao1019/ArcMD/pull/159)\n\n" +
		"</div>\n\n" +
		"</div>\n\n" +
		"<details>\n<summary>下载说明</summary>\n\n- macOS DMG\n\n</details>\n"

	want := []string{
		"本版本推出 空间书桌 与 24 小时主题，快捷键 ⌘H。",
		"",
		"亮点",
		"",
		"• 支持 #159",
		"",
		"下载说明",
		"",
		"• macOS DMG",
	}
	if got := Lines(notes); !reflect.DeepEqual(got, want) {
		t.Fatalf("Lines rich markdown:\n got %q\nwant %q", got, want)
	}
}
