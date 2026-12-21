package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/automation"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func TestDailyAutomationRollsPreviousNoteForward(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	now := time.Date(2026, 12, 21, 0, 5, 0, 0, time.Local)
	oldToday := today
	today = func() time.Time { return now }
	t.Cleanup(func() { today = oldToday })

	a.auto.Daily.Enabled = true
	a.auto.Daily.SpaceID = sp.ID
	a.auto.Daily.Source = "previous"
	a.auto.Daily.MCP.Enabled = false
	prevRel := a.dailyNoteRel(now.AddDate(0, 0, -1))
	prev := "# 2026-12-20\n\n- [ ] carry\n- [x] done\n- [-] abandoned\n- [/] doing\n"
	if err := vault.Write(sp.Root, prevRel, prev); err != nil {
		t.Fatal(err)
	}

	got, err := a.ctlAutomationRun(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["created"] != true {
		t.Fatalf("run result = %+v", m)
	}
	target := a.dailyNoteRel(now)
	text, err := vault.Read(sp.Root, target)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2026年12月21日", "carry", "doing"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"2026-12-20", "done", "abandoned"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("unexpected %q in\n%s", unwanted, text)
		}
	}

	again, err := a.ctlAutomationRun(nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.(map[string]any)["created"] != false {
		t.Fatalf("second run should be idempotent: %+v", again)
	}
}

func TestDailySettingsShowsAutomation(t *testing.T) {
	a, tt := newTestApp(t)
	a.auto.Daily.Enabled = true
	a.autoAttempted = automation.DayKey(today())
	a.openSettings(tabDaily)
	tt.Frame()
	if !tt.HasText("自动创建") || !tt.HasText("每天自动创建今日日记") || !tt.HasText("立即运行") {
		t.Fatalf("automation settings missing: %s", tt.Texts())
	}
}

func TestDailyAutomationStatusMapRoundTrip(t *testing.T) {
	a, _ := newTestApp(t)
	a.autoMCPStatusMap = `{"2":"done","5":"canceled"}`
	a.saveAutomation()
	got, err := a.autoStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Daily.MCP.StatusMap["2"] != "done" || got.Daily.MCP.StatusMap["5"] != "canceled" {
		t.Fatalf("status map = %+v", got.Daily.MCP.StatusMap)
	}

	a.autoMCPStatusMap = "{not json"
	a.saveAutomation()
	unchanged, err := a.autoStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Daily.MCP.StatusMap["2"] != "done" {
		t.Fatalf("invalid JSON overwrote the stored map: %+v", unchanged.Daily.MCP.StatusMap)
	}
	if !strings.Contains(string(mustRead(t, a.autoStore.Path)), `"2": "done"`) {
		t.Fatalf("automations.json lost the status map:\n%s", mustRead(t, a.autoStore.Path))
	}
}

func TestAutomationScheduleRespectsTimeAndRetry(t *testing.T) {
	a, _ := newTestApp(t)
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	a.auto.Daily.Enabled = true
	a.auto.Daily.At = "08:00"

	start, wait := a.automationSchedule(at.Add(-2 * time.Hour))
	if start || wait <= 0 {
		t.Fatalf("before the run time: start=%v wait=%v", start, wait)
	}
	if start, _ := a.automationSchedule(at); !start {
		t.Fatal("at the run time the first run should start")
	}

	a.autoAttempted = automation.DayKey(at)
	if start, _ := a.automationSchedule(at.Add(time.Hour)); start {
		t.Fatal("the same day should not run twice")
	}
	a.autoRetryAt = at.Add(autoRetryDelay)
	start, wait = a.automationSchedule(at.Add(time.Minute))
	if start || wait <= 0 {
		t.Fatalf("inside the retry window: start=%v wait=%v", start, wait)
	}
	if start, _ := a.automationSchedule(at.Add(autoRetryDelay)); !start {
		t.Fatal("after the retry delay the run should be attempted again")
	}

	a.autoAttempted = automation.DayKey(at)
	a.autoRetryAt = time.Time{}
	next := at.AddDate(0, 0, 1)
	if start, _ := a.automationSchedule(next); !start {
		t.Fatal("a new day should run again even though yesterday was attempted")
	}
}

func TestFailedManualRunSchedulesRetry(t *testing.T) {
	a, _ := newTestApp(t)
	a.auto.Daily.Enabled = true
	a.auto.Daily.SpaceID = "missing-space"
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	a.startDailyAutomation(now)
	if a.autoBusy {
		t.Fatal("a failed prepare should release the busy flag")
	}
	if a.autoAttempted != automation.DayKey(now) || a.autoRetryAt.IsZero() {
		t.Fatalf("failure was not recorded: attempted=%q retry=%v", a.autoAttempted, a.autoRetryAt)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDailySettingsAutomationSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render Settings › Daily Notes automation")
	a, tt := newTestApp(t)
	a.auto.Daily.Enabled = true
	a.autoAttempted = automation.DayKey(today())
	a.auto.Daily.SpaceID = a.state.ActiveSpace().ID
	a.auto.Daily.MCP.Enabled = true
	a.auto.Daily.MCP.Command = "npx"
	a.auto.Daily.MCP.Tool = "list_tasks"
	a.openSettings(tabDaily)
	tt.Resize(1200, 760)
	tt.Advance(400 * time.Millisecond)
	scrollSettingsTo(t, tt, "自动创建")
	savePNG(t, filepath.Join(dir, "settings-daily-automation.png"), tt)
	scrollSettingsTo(t, tt, "从外部 MCP 读取任务")
	savePNG(t, filepath.Join(dir, "settings-daily-mcp.png"), tt)
	scrollSettingsTo(t, tt, "状态映射")
	savePNG(t, filepath.Join(dir, "settings-daily-mcp-json.png"), tt)
	a.prefs.Language = "en"
	a.applyLanguage()
	t.Cleanup(func() {
		a.prefs.Language = ""
		a.applyLanguage()
	})
	tt.Advance(400 * time.Millisecond)
	scrollSettingsTo(t, tt, "Create automatically")
	savePNG(t, filepath.Join(dir, "settings-daily-en.png"), tt)
}
