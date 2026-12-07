package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/update"
	"github.com/egoist/mygo/ui"
)

func TestNoOnlineUpdateControls(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	a.openSettings(tabGeneral)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	for _, text := range []string{"自动更新 ArcMD", "检查更新…", "在后台下载新版本"} {
		if tt.HasText(text) {
			t.Fatalf("settings still shows online update control %q: %q", text, tt.Texts())
		}
	}

	a.settingsOpen = false
	a.openPalette()
	a.palette.query = "更新日志"
	tt.Frame()
	if !tt.HasText("查看更新日志") {
		t.Fatalf("command bar should keep release notes: %q", tt.Texts())
	}
	a.palette.query = "检查更新"
	tt.Frame()
	if tt.HasText("检查更新…") {
		t.Fatalf("command bar still offers online update checks: %q", tt.Texts())
	}
}

func TestWhatsNewReadOnlyAndFallback(t *testing.T) {
	a, tt := newTestApp(t)
	var opened []string
	a.updates.openURL = func(url string) { opened = append(opened, url) }

	a.openWhatsNew(Version)
	tt.Frame()
	if !a.updates.whatsNewOpen || a.updates.whatsNewEd == nil || !a.updates.whatsNewEd.ReadOnly {
		t.Fatalf("whats-new doc did not open: open=%v ed=%v", a.updates.whatsNewOpen, a.updates.whatsNewEd)
	}
	docText := a.updates.whatsNewEd.Text()
	tt.Type("edit attempt")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if a.updates.whatsNewEd.Text() != docText || !a.updates.whatsNewEd.ReadOnly {
		t.Fatal("built-in changelog must remain strictly read-only")
	}
	tt.Click("在 GitHub 查看")
	tt.Frame()
	if len(opened) != 1 || opened[0] != update.ReleaseURL(Version) {
		t.Fatalf("opened %q", opened)
	}
	tt.Click("关闭更新日志")
	tt.Frame()
	if a.updates.whatsNewOpen {
		t.Fatal("关闭更新日志 should close the built-in changelog")
	}

	a.openWhatsNew("9.9.9-test")
	tt.Frame()
	if got := a.updates.whatsNewEd.Text(); !strings.Contains(got, "暂无该版本的内置更新日志。") {
		t.Fatalf("fallback whats-new text mismatch: %q", got)
	}
	tt.Click("在 GitHub 查看")
	tt.Frame()
	if len(opened) != 2 || opened[1] != update.ReleaseURL("9.9.9-test") {
		t.Fatalf("opened %q", opened)
	}
}

func TestAboutSponsorModal(t *testing.T) {
	a, tt := newTestApp(t)
	a.openSettings(tabAbout)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("请作者喝杯咖啡") {
		t.Fatalf("about footer missing sponsor button: %q", tt.Texts())
	}
	tt.Click("请作者喝杯咖啡")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !a.updates.sponsorOpen || !tt.HasText("喜欢 ArcMD 吗？") || !tt.HasText("微信赞赏码") || !tt.HasText("Cizai_") || !tt.HasText("微信扫一扫 · 赞赏作者") {
		t.Fatalf("about sponsor modal: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.updates.sponsorOpen {
		t.Fatal("Esc should close sponsor modal")
	}
	if !a.settingsOpen {
		t.Fatal("Esc closing top sponsor modal should keep settings open")
	}
}
