package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/update"
	"github.com/egoist/mygo/ui"
)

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

func TestWhatsNewFromSettingsAndFallback(t *testing.T) {
	a, tt := newTestApp(t)
	opened := []string{}
	a.updates.openURL = func(url string) { opened = append(opened, url) }
	a.openSettings(tabGeneral)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	scrollSettingsTo(t, tt, "更新日志")
	if err := tt.Click("更新日志"); err != nil {
		t.Fatalf("click 更新日志: %v", err)
	}
	tt.Frame()
	if a.settingsOpen {
		t.Fatal("opening built-in changelog from settings should close settings")
	}
	if !a.updates.whatsNewOpen || a.updates.whatsNewEd == nil || !a.updates.whatsNewEd.ReadOnly {
		t.Fatalf("whats-new doc did not open from settings: open=%v ed=%v", a.updates.whatsNewOpen, a.updates.whatsNewEd)
	}
	if err := tt.Click("Welcome"); err != nil {
		t.Fatalf("click Welcome: %v", err)
	}
	tt.Frame()
	if a.updates.whatsNewOpen {
		t.Fatal("opening sidebar doc should close built-in changelog")
	}

	a.openWhatsNew("9.9.9-test")
	tt.Frame()
	if !a.updates.whatsNewOpen || a.updates.whatsNewEd == nil || !a.updates.whatsNewEd.ReadOnly {
		t.Fatalf("fallback whats-new doc did not open")
	}
	if got := a.updates.whatsNewEd.Text(); !strings.Contains(got, "暂无该版本的内置更新日志。") {
		t.Fatalf("fallback whats-new text mismatch: %q", got)
	}
	tt.Click("在 GitHub 查看")
	tt.Frame()
	if len(opened) != 1 || opened[0] != update.ReleaseURL("9.9.9-test") {
		t.Fatalf("opened %q", opened)
	}
	if err := tt.Click("关闭更新日志"); err != nil {
		t.Fatalf("click 关闭更新日志: %v", err)
	}
	tt.Frame()
	if a.updates.whatsNewOpen {
		t.Fatal("closing should dismiss the built-in changelog")
	}
}
