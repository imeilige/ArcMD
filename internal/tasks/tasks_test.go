package tasks

import (
	"strings"
	"testing"
)

func TestStatusParsingAndPolicy(t *testing.T) {
	cases := map[rune]Status{
		' ': Todo,
		'x': Done,
		'/': InProgress,
		'?': Waiting,
		'>': Deferred,
		'-': Canceled,
		'~': Canceled,
		'!': Unknown,
	}
	for raw, want := range cases {
		if got := StatusFromCheckbox(raw); got != want {
			t.Fatalf("StatusFromCheckbox(%q) = %q, want %q", raw, got, want)
		}
	}
	p := Policy{Rules: map[string]Disposition{
		string(Done):     Archive,
		string(Canceled): Drop,
	}}
	if got := p.Action(Done); got != Archive {
		t.Fatalf("done action = %q, want archive", got)
	}
	if got := p.Action(Canceled); got != Drop {
		t.Fatalf("canceled action = %q, want drop", got)
	}
	if got := p.Action(Unknown); got != Carry {
		t.Fatalf("unknown default = %q, want carry", got)
	}
}

func TestParseCheckboxLine(t *testing.T) {
	cases := []struct {
		line string
		ok   bool
		raw  rune
		text string
	}{
		{"- [ ] buy milk", true, ' ', "buy milk"},
		{"  - [x] done", true, 'x', "done"},
		{"> - [/] in progress", true, '/', "in progress"},
		{"1. [?] waiting", true, '?', "waiting"},
		{"- plain bullet", false, 0, ""},
		{"text [x] not a task", false, 0, ""},
	}
	for _, tc := range cases {
		got, ok := ParseCheckboxLine(tc.line)
		if ok != tc.ok {
			t.Fatalf("%q ok=%v, want %v", tc.line, ok, tc.ok)
		}
		if ok && (got.Raw != tc.raw || got.Text != tc.text) {
			t.Fatalf("%q = raw %q text %q", tc.line, got.Raw, got.Text)
		}
	}
}

func TestRolloverMarkdown(t *testing.T) {
	src := `# Yesterday

- [ ] carry me
- [x] finished
- [-] abandoned
- [/] still doing
- [~] also abandoned
  continuation stays
- [?] blocked

` + "```md\n- [x] code is untouched\n```" + `

> - [x] quoted task
`
	out, stats := RolloverMarkdown(src, Policy{})
	for _, want := range []string{"carry me", "still doing", "blocked", "code is untouched"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rollover dropped %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"finished", "abandoned", "also abandoned", "quoted task"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("rollover kept %q:\n%s", unwanted, out)
		}
	}
	if stats.Kept != 3 || stats.Dropped != 4 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestRolloverArchivesDone(t *testing.T) {
	src := "- [x] finished\n- [ ] open\n"
	out, stats := RolloverMarkdown(src, Policy{Rules: map[string]Disposition{
		string(Done): Archive,
	}})
	if stats.Archived != 1 || !strings.Contains(out, "<details>") || !strings.Contains(out, "finished") {
		t.Fatalf("archive failed: %+v\n%s", stats, out)
	}
}

func TestRolloverKeepsArchivedDetailsVerbatim(t *testing.T) {
	src := `<details>
<summary>归档任务</summary>

- [x] already archived
</details>

- [ ] open
`
	out, stats := RolloverMarkdown(src, Policy{})
	if !strings.Contains(out, "already archived") || stats.Dropped != 0 {
		t.Fatalf("archived details should be copied, not processed: %+v\n%s", stats, out)
	}
}

func TestRolloverFencesWithoutSwallowingTasks(t *testing.T) {
	src := `$$E=mc^2$$

- [x] finished
- [ ] open

$$
\frac{1}{2}
$$

- [x] also finished
`
	out, stats := RolloverMarkdown(src, Policy{})
	for _, want := range []string{"$$E=mc^2$$", "\\frac{1}{2}", "open"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rollover dropped %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"finished", "also finished"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("rollover kept %q:\n%s", unwanted, out)
		}
	}
	if stats.Dropped != 2 || stats.Kept != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}
