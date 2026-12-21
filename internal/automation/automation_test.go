package automation

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStoreRoundTripAndDefaults(t *testing.T) {
	path := t.TempDir() + "/automations.json"
	s := Store{Path: path}
	c := Default()
	c.Daily.Enabled = true
	c.Daily.SpaceID = "work"
	c.Daily.At = "07:30"
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Daily.Enabled || got.Daily.SpaceID != "work" || got.Daily.At != "07:30" {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestBuildPreviousRollover(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 5, 0, 0, time.Local)
	prev := &Note{Path: "日记/2026-12-20.md", Body: `# 2026-12-20

- [ ] call client
- [x] finish report
- [-] old idea
- [/] write draft
`}
	res, err := Build(context.Background(), BuildRequest{
		Now:       now,
		TargetRel: "日记/2026-12-21.md",
		Title:     "2026-12-21",
		Previous:  prev,
		Policy:    Default().Daily.Policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"call client", "write draft", "2026-12-21"} {
		if !strings.Contains(res.Body, want) {
			t.Fatalf("missing %q:\n%s", want, res.Body)
		}
	}
	for _, unwanted := range []string{"finish report", "old idea", "2026-12-20"} {
		if strings.Contains(res.Body, unwanted) {
			t.Fatalf("unexpected %q:\n%s", unwanted, res.Body)
		}
	}
}

func TestBuildReplacesTitleUnderFrontmatter(t *testing.T) {
	prev := &Note{Body: "---\nnotebook: journal\n---\n\n# 2026-12-20\n\n- [ ] open\n- [x] done\n"}
	res, err := Build(context.Background(), BuildRequest{
		Now:      time.Date(2026, 12, 21, 0, 5, 0, 0, time.Local),
		Title:    "2026-12-21",
		Previous: prev,
		Policy:   Default().Daily.Policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Body, "# 2026-12-21") || strings.Contains(res.Body, "# 2026-12-20") {
		t.Fatalf("title not replaced:\n%s", res.Body)
	}
	if !strings.Contains(res.Body, "notebook: journal") {
		t.Fatalf("frontmatter lost:\n%s", res.Body)
	}
}

func TestDecodeTasksStatusMap(t *testing.T) {
	cfg := Default().Daily.MCP
	cfg.StatusMap = map[string]string{"2": "done", "3": "canceled"}
	raw := []byte(`{"tasks":[
		{"id":"a","title":"mapped done","status":2},
		{"id":"b","title":"mapped canceled","status":3}
	]}`)
	got, err := decodeTasks(raw, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Status != "done" || got[1].Status != "canceled" {
		t.Fatalf("tasks = %+v", got)
	}
	if got[0].RawStatus != "" {
		t.Fatalf("provider status leaked into the Markdown checkbox: %+v", got[0])
	}
}

func TestDecodeTasks(t *testing.T) {
	raw := []byte(`{"tasks":[
		{"id":"a","name":"Write docs","status":"open","dueDate":"2026-12-21","project":"ArcMD"},
		{"id":"b","title":"Finished","completed":true}
	]}`)
	got, err := decodeTasks(raw, Default().Daily.MCP)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Title != "Write docs" || got[0].Status != "todo" || got[1].Status != "done" {
		t.Fatalf("tasks = %+v", got)
	}
}

func TestBuildReplacesExternalSection(t *testing.T) {
	prev := &Note{Body: `# 2026-12-20

## 滴答清单
- [ ] stale external task

## Notes
- [ ] local task
`}
	mcp := Default().Daily.MCP
	mcp.Enabled = true
	mcp.Command = "/bin/false"
	mcp.Tool = "list"
	res, err := Build(context.Background(), BuildRequest{
		Now:      time.Now(),
		Previous: prev,
		Title:    "2026-12-21",
		Policy:   Default().Daily.Policy,
		MCP:      &mcp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Body, "stale external task") {
		t.Fatalf("old external section was carried:\n%s", res.Body)
	}
	if !strings.Contains(res.Body, "local task") {
		t.Fatalf("local task lost:\n%s", res.Body)
	}
}

func TestBuildReplacesMarkedSectionAfterHeadingRename(t *testing.T) {
	prev := &Note{Body: `# 2026-12-20

<!-- arcmd:mcp-source -->
## Old source
- [ ] stale external task

## Notes
- [ ] local task
`}
	mcp := Default().Daily.MCP
	mcp.Enabled = true
	mcp.Command = "/bin/false"
	mcp.Tool = "list"
	mcp.TargetHeading = "New source"
	res, err := Build(context.Background(), BuildRequest{
		Now:      time.Now(),
		Previous: prev,
		Title:    "2026-12-21",
		Policy:   Default().Daily.Policy,
		MCP:      &mcp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Body, "stale external task") {
		t.Fatalf("marked section survived a heading rename:\n%s", res.Body)
	}
	if !strings.Contains(res.Body, "local task") {
		t.Fatalf("local task lost:\n%s", res.Body)
	}
}

func TestBuildDropsMarkedSectionWhenSourceDisabled(t *testing.T) {
	prev := &Note{Body: `# 2026-12-20

<!-- arcmd:mcp-source -->
## 滴答清单
- [ ] stale external task

## 滴答清单
- [ ] my own section
`}
	mcp := Default().Daily.MCP
	mcp.Enabled = false
	res, err := Build(context.Background(), BuildRequest{
		Now:      time.Now(),
		Previous: prev,
		Title:    "2026-12-21",
		Policy:   Default().Daily.Policy,
		MCP:      &mcp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Body, "stale external task") {
		t.Fatalf("marked block survived a disabled source:\n%s", res.Body)
	}
	if !strings.Contains(res.Body, "my own section") {
		t.Fatalf("heading fallback ran while the source was disabled:\n%s", res.Body)
	}
}
