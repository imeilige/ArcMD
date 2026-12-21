// Package automation stores and runs ArcMD's background document jobs.
// The daily journal is the first job: it rolls a previous daily note forward
// and optionally snapshots tasks from an external MCP server.
package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/mcpclient"
	"github.com/Ciao1019/ArcMD/internal/tasks"
)

// CurrentVersion is the automations.json format version.
const CurrentVersion = 1

const (
	DefaultAt            = "00:05"
	DefaultHeading       = "滴答清单"
	DefaultEnvSecret     = "daily-journal-mcp.json"
	DefaultTimeoutSecond = 30

	// MCPSectionMarker marks the block owned by an external task source, so
	// it is replaced even after the heading is renamed.
	MCPSectionMarker = "<!-- arcmd:mcp-source -->"
)

// Config is the persisted automation configuration.
type Config struct {
	Version int   `json:"version"`
	Daily   Daily `json:"daily,omitempty"`
}

// Daily is the daily journal automation.
type Daily struct {
	Enabled bool         `json:"enabled,omitempty"`
	SpaceID string       `json:"spaceId,omitempty"`
	At      string       `json:"at,omitempty"`
	Source  string       `json:"source,omitempty"` // previous | template
	Policy  tasks.Policy `json:"policy,omitempty"`
	MCP     MCP          `json:"mcp,omitzero"`
}

// MCP configures one external stdio MCP task source. It is deliberately
// generic: switching from TickTick to another server is a configuration
// change, not a daily-journal code change.
type MCP struct {
	Enabled        bool              `json:"enabled,omitempty"`
	Command        string            `json:"command,omitempty"`
	Args           []string          `json:"args,omitempty"`
	Tool           string            `json:"tool,omitempty"`
	ToolArgs       string            `json:"toolArgs,omitempty"`
	TasksPath      string            `json:"tasksPath,omitempty"`
	TargetHeading  string            `json:"targetHeading,omitempty"`
	Fields         map[string]string `json:"fields,omitempty"`
	StatusMap      map[string]string `json:"statusMap,omitempty"`
	EnvSecret      string            `json:"envSecret,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	Env            map[string]string `json:"-"`
	ClientVersion  string            `json:"-"`
}

// Default returns the default automation configuration.
func Default() Config {
	return Config{
		Version: CurrentVersion,
		Daily: Daily{
			At:     DefaultAt,
			Source: "previous",
			MCP: MCP{
				TasksPath:      "tasks",
				TargetHeading:  DefaultHeading,
				ToolArgs:       "{}",
				EnvSecret:      DefaultEnvSecret,
				TimeoutSeconds: DefaultTimeoutSecond,
			},
		},
	}
}

// Normalize fills defaults and clamps invalid values.
func (c *Config) Normalize() {
	if c.Version < 1 {
		c.Version = CurrentVersion
	}
	d := &c.Daily
	if strings.TrimSpace(d.At) == "" {
		d.At = DefaultAt
	}
	if _, _, err := ParseClock(d.At); err != nil {
		d.At = DefaultAt
	}
	if d.Source != "template" {
		d.Source = "previous"
	}
	if d.Policy.Rules == nil {
		d.Policy.Rules = map[string]tasks.Disposition{}
	}
	m := &d.MCP
	if strings.TrimSpace(m.TasksPath) == "" {
		m.TasksPath = "tasks"
	}
	if strings.TrimSpace(m.TargetHeading) == "" {
		m.TargetHeading = DefaultHeading
	}
	if strings.TrimSpace(m.ToolArgs) == "" {
		m.ToolArgs = "{}"
	}
	if strings.TrimSpace(m.EnvSecret) == "" {
		m.EnvSecret = DefaultEnvSecret
	}
	if m.TimeoutSeconds < 5 || m.TimeoutSeconds > 300 {
		m.TimeoutSeconds = DefaultTimeoutSecond
	}
}

// ParseClock parses HH:MM, returning hour and minute.
func ParseClock(s string) (hour, minute int, err error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("time must be HH:MM")
	}
	hour, err = strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	minute, err = strconv.Atoi(parts[1])
	if err != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("time must be HH:MM")
	}
	return hour, minute, nil
}

// DueOn returns the configured local time on day.
func (d Daily) DueOn(day time.Time) time.Time {
	hour, minute, err := ParseClock(d.At)
	if err != nil {
		hour, minute = 0, 5
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, day.Location())
}

// DayKey is the target date idempotency key, in the given location.
func DayKey(now time.Time) string { return now.Format("2006-01-02") }

// Store reads and writes automations.json.
type Store struct{ Path string }

// Load reads the configuration; a missing file is the default.
func (s Store) Load() (Config, error) {
	data, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Default(), fmt.Errorf("automations: %w", err)
	}
	if c.Version > CurrentVersion {
		return Default(), fmt.Errorf("automations: unsupported version %d", c.Version)
	}
	c.Normalize()
	return c, nil
}

// Save writes the configuration atomically.
func (s Store) Save(c Config) error {
	c.Normalize()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.Path, append(data, '\n'), 0o600)
}

// Note is one previous daily note.
type Note struct {
	Path string
	Body string
}

// BuildRequest is the pure input to a daily journal build.
type BuildRequest struct {
	Now       time.Time
	TargetRel string
	Title     string
	Previous  *Note
	Template  string
	Policy    tasks.Policy
	MCP       *MCP
	MCPEnv    map[string]string
}

// BuildResult is the generated document and a short execution summary.
type BuildResult struct {
	Body      string
	Stats     tasks.RolloverStats
	TaskCount int
	Warnings  []string
}

// Build creates the next daily note body. A local rollover is the source of
// truth for local tasks; an MCP source is a current snapshot and is appended
// as its own section rather than copied forward.
func Build(ctx context.Context, req BuildRequest) (BuildResult, error) {
	var out BuildResult
	body := req.Template
	if req.Previous != nil {
		var stats tasks.RolloverStats
		prevBody := req.Previous.Body
		if req.MCP != nil {
			// A disabled source still removes its marked block, so stale
			// external tasks do not become local ones; the heading fallback
			// only applies while the source is enabled.
			heading := ""
			if req.MCP.Enabled {
				heading = req.MCP.TargetHeading
			}
			prevBody = stripMarkdownSection(prevBody, heading)
		}
		body, stats = tasks.RolloverMarkdown(prevBody, req.Policy)
		body = replaceLeadingTitle(body, req.Title)
		out.Stats = stats
	}
	body = strings.TrimRight(body, "\r\n")
	if req.MCP != nil && req.MCP.Enabled {
		list, err := FetchMCPTasks(ctx, *req.MCP, req.MCPEnv)
		if err != nil {
			out.Warnings = append(out.Warnings, err.Error())
		} else {
			var keep []tasks.Task
			for _, t := range list {
				action := req.Policy.Action(t.Status)
				if action == tasks.Carry || action == tasks.Review {
					keep = append(keep, t)
				}
			}
			keep = tasks.Dedupe(keep)
			out.TaskCount = len(keep)
			if len(keep) > 0 {
				if body != "" {
					body += "\n\n"
				}
				body += MCPSectionMarker + "\n## " + strings.TrimSpace(req.MCP.TargetHeading) + "\n\n"
				for _, t := range keep {
					body += renderTask(t) + "\n"
				}
			}
		}
	}
	if body == "" {
		body = "# " + DayKey(req.Now) + "\n"
	}
	body = strings.TrimRight(body, "\r\n") + "\n"
	out.Body = body
	return out, nil
}

func replaceLeadingTitle(body, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return body
	}
	lines := strings.Split(body, "\n")
	start := 0
	first := 0
	for first < len(lines) && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	if first < len(lines) && strings.TrimSpace(lines[first]) == "---" {
		for i := first + 1; i < len(lines); i++ {
			if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
				start = i + 1
				break
			}
		}
	}
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "# ") {
			prefix := ""
			trimmed := strings.TrimLeft(line, " \t")
			if len(line) > len(trimmed) {
				prefix = line[:len(line)-len(trimmed)]
			}
			lines[i] = prefix + "# " + title
		}
		break
	}
	return strings.Join(lines, "\n")
}

// stripMarkdownSection removes one H2 section, so an external task source is
// rebuilt from its current snapshot instead of copying yesterday's stale copy.
// The marker wins over the heading so renaming the heading does not orphan
// the previous block.
func stripMarkdownSection(body, heading string) string {
	heading = strings.TrimSpace(heading)
	if heading == "" && !strings.Contains(body, MCPSectionMarker) {
		return body
	}
	want := "## " + heading
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == MCPSectionMarker {
			start = i
			break
		}
	}
	if start < 0 && heading != "" {
		for i, line := range lines {
			if strings.TrimSpace(line) == want {
				start = i
				break
			}
		}
	}
	if start < 0 {
		return body
	}
	end := len(lines)
	sectionHeading := start < len(lines) && strings.TrimSpace(lines[start]) == MCPSectionMarker
	inBody := false
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		headingLine := strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "# ")
		if sectionHeading && !inBody {
			if trimmed == "" {
				continue
			}
			if headingLine {
				// The marker's own heading, not the next section.
				inBody = true
				continue
			}
			inBody = true
		}
		if headingLine {
			end = i
			break
		}
	}
	lines = append(lines[:start], lines[end:]...)
	return strings.Join(lines, "\n")
}

func renderTask(t tasks.Task) string {
	line := tasks.RenderCheckboxLine(t, 0, "-")
	var meta []string
	if strings.TrimSpace(t.Project) != "" {
		meta = append(meta, strings.TrimSpace(t.Project))
	}
	if strings.TrimSpace(t.Due) != "" {
		meta = append(meta, "截止 "+strings.TrimSpace(t.Due))
	}
	if len(meta) > 0 {
		line += " · " + strings.Join(meta, " · ")
	}
	return line
}

// FetchMCPTasks starts a stdio MCP server, calls its configured tool and maps
// the returned JSON array into tasks. Only read-only discovery/call methods
// are used; the client has no write path of its own.
func FetchMCPTasks(ctx context.Context, cfg MCP, env map[string]string) ([]tasks.Task, error) {
	if strings.TrimSpace(cfg.Command) == "" {
		return nil, fmt.Errorf("MCP 启动命令为空")
	}
	if strings.TrimSpace(cfg.Tool) == "" {
		return nil, fmt.Errorf("MCP 工具名为空")
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = DefaultTimeoutSecond * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c, err := mcpclient.Start(callCtx, mcpclient.ServerConfig{
		Command:       cfg.Command,
		Args:          cfg.Args,
		Env:           env,
		Timeout:       timeout,
		ClientVersion: cfg.ClientVersion,
	})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var args any = map[string]any{}
	if strings.TrimSpace(cfg.ToolArgs) != "" {
		if err := json.Unmarshal([]byte(cfg.ToolArgs), &args); err != nil {
			return nil, fmt.Errorf("MCP 工具参数不是有效 JSON: %w", err)
		}
	}
	res, err := c.CallTool(callCtx, cfg.Tool, args)
	if err != nil {
		return nil, err
	}
	raw, err := res.JSON()
	if err != nil {
		return nil, err
	}
	return decodeTasks(raw, cfg)
}

func decodeTasks(raw json.RawMessage, cfg MCP) ([]tasks.Task, error) {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("decode MCP tasks: %w", err)
	}
	node := root
	if p := strings.TrimSpace(cfg.TasksPath); p != "" {
		if v, ok := lookup(root, p); ok {
			node = v
		}
	}
	if arr, ok := node.([]any); !ok {
		if arr = findTaskArray(root); arr == nil {
			return nil, fmt.Errorf("MCP 结果中没有任务数组")
		} else {
			node = arr
		}
	}
	arr, _ := node.([]any)
	out := make([]tasks.Task, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		t := mapTask(m, cfg)
		if strings.TrimSpace(t.Title) != "" {
			out = append(out, t)
		}
	}
	return out, nil
}

func mapTask(m map[string]any, cfg MCP) tasks.Task {
	title := stringField(m, cfg.Fields["title"], "title", "name", "content", "subject", "text")
	id := stringField(m, cfg.Fields["id"], "id", "taskId", "task_id", "_id")
	due := stringField(m, cfg.Fields["due"], "dueDate", "due_date", "due", "startDate", "start_date")
	project := stringField(m, cfg.Fields["project"], "projectName", "project", "listName", "list", "folderName")
	rawStatus := valueField(m, cfg.Fields["status"], "status", "state", "isCompleted", "completed", "done", "checked")
	status := tasks.Unknown
	switch v := rawStatus.(type) {
	case bool:
		if v {
			status = tasks.Done
		} else {
			status = tasks.Todo
		}
	case float64:
		raw := strconv.FormatFloat(v, 'f', -1, 64)
		if mapped, ok := cfg.StatusMap[raw]; ok {
			status = tasks.StatusFromString(mapped)
		} else {
			status = tasks.FromNumber(v)
		}
	case string:
		if mapped, ok := cfg.StatusMap[v]; ok {
			status = tasks.StatusFromString(mapped)
		} else {
			status = tasks.StatusFromString(v)
		}
	}
	if status == tasks.Unknown {
		if completed := stringField(m, "", "completedAt", "completed_at", "finishedAt"); completed != "" {
			status = tasks.Done
		}
	}
	return tasks.Task{
		ID:      id,
		Title:   title,
		Status:  status,
		Due:     due,
		Project: project,
		Source:  "mcp",
	}
}

func lookup(root any, path string) (any, bool) {
	cur := root
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func findTaskArray(root any) []any {
	switch v := root.(type) {
	case []any:
		return v
	case map[string]any:
		for _, key := range []string{"tasks", "items", "data", "list", "records", "results"} {
			if arr, ok := v[key].([]any); ok {
				return arr
			}
		}
	}
	return nil
}

func valueField(m map[string]any, configured string, keys ...string) any {
	if strings.TrimSpace(configured) != "" {
		if v, ok := lookup(m, configured); ok {
			return v
		}
	}
	for _, key := range keys {
		if v, ok := lookup(m, key); ok {
			return v
		}
	}
	return nil
}

func stringField(m map[string]any, configured string, keys ...string) string {
	v := valueField(m, configured, keys...)
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}
