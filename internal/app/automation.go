package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/automation"
	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/mcpclient"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/templates"
)

var errDailyExists = errors.New("today's daily note already exists")

// autoRetryDelay keeps a failed run from retrying on every frame. A later
// attempt still re-checks the target, so a retry can never overwrite a note.
const autoRetryDelay = 10 * time.Minute

func (a *App) automationSecrets() prefs.Secrets {
	return prefs.Secrets{Dir: filepath.Join(a.cfg.ConfigDir, "credentials")}
}

// loadAutomation loads automations.json and its separate MCP environment
// secret. The config itself contains no credentials.
func (a *App) loadAutomation() {
	cfg, err := a.autoStore.Load()
	if err != nil {
		a.auto = automation.Default()
		a.autoBroken = true
		a.notify("读取自动化设置失败，本次使用默认设置。%v", err)
	} else {
		a.auto = cfg
	}
	a.auto.Normalize()
	a.autoMCPArgs = strings.Join(a.auto.Daily.MCP.Args, "\n")
	if strings.TrimSpace(a.autoMCPArgs) == "" {
		a.autoMCPArgs = ""
	}
	a.autoMCPToolArgs = a.auto.Daily.MCP.ToolArgs
	a.autoMCPStatusMap = ""
	if len(a.auto.Daily.MCP.StatusMap) > 0 {
		if raw, err := json.MarshalIndent(a.auto.Daily.MCP.StatusMap, "", "  "); err == nil {
			a.autoMCPStatusMap = string(raw)
		}
	}
	a.autoMCPEnv = ""
	if key := strings.TrimSpace(a.auto.Daily.MCP.EnvSecret); key != "" {
		if raw, err := a.automationSecrets().Get(key); err == nil {
			a.autoMCPEnv = string(raw)
		}
	}
}

// saveAutomation persists the UI fields and the MCP environment secret.
func (a *App) saveAutomation() {
	if a.autoBroken {
		a.notify("自动化设置文件无法读取，修改不会保存。")
		return
	}
	a.auto.Normalize()
	a.auto.Daily.MCP.Args = splitArgs(a.autoMCPArgs)
	a.auto.Daily.MCP.ToolArgs = strings.TrimSpace(a.autoMCPToolArgs)
	if a.auto.Daily.MCP.ToolArgs == "" {
		a.auto.Daily.MCP.ToolArgs = "{}"
	}
	if !json.Valid([]byte(a.auto.Daily.MCP.ToolArgs)) {
		a.notify("MCP 工具参数不是有效 JSON，未保存。")
		return
	}
	if raw := strings.TrimSpace(a.autoMCPStatusMap); raw != "" {
		var statusMap map[string]string
		if err := json.Unmarshal([]byte(raw), &statusMap); err != nil {
			a.notify("MCP 状态映射不是有效 JSON，未保存。")
			return
		}
		a.auto.Daily.MCP.StatusMap = statusMap
	} else {
		a.auto.Daily.MCP.StatusMap = nil
	}
	if env := strings.TrimSpace(a.autoMCPEnv); env != "" {
		if !json.Valid([]byte(env)) {
			a.notify("MCP 环境变量不是有效 JSON，未保存。")
			return
		}
		if err := a.automationSecrets().Set(a.auto.Daily.MCP.EnvSecret, []byte(env+"\n")); err != nil {
			a.notify("保存 MCP 环境变量失败。%v", err)
			return
		}
	} else if key := strings.TrimSpace(a.auto.Daily.MCP.EnvSecret); key != "" {
		_ = a.automationSecrets().Delete(key)
	}
	if err := a.autoStore.Save(a.auto); err != nil {
		a.notify("保存自动化设置失败。%v", err)
		return
	}
	a.autoBroken = false
}

func splitArgs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 1 {
		return strings.Fields(out[0])
	}
	return out
}

func (a *App) automationMCPEnv() map[string]string {
	raw := strings.TrimSpace(a.autoMCPEnv)
	if raw == "" {
		return nil
	}
	var env map[string]string
	if json.Unmarshal([]byte(raw), &env) != nil {
		return nil
	}
	return env
}

func (a *App) automationSpace() *space.Space {
	if a.state == nil {
		return nil
	}
	id := strings.TrimSpace(a.auto.Daily.SpaceID)
	if id == "" {
		return a.state.ActiveSpace()
	}
	return a.state.Get(id)
}

// dailyRun is everything the build needs, captured on the UI thread before
// the MCP call runs in the background.
type dailyRun struct {
	space    *space.Space
	target   string
	req      automation.BuildRequest
	warnings []string
}

func (a *App) prepareDailyRun(now time.Time) (*dailyRun, error) {
	sp := a.automationSpace()
	if sp == nil {
		return nil, errors.New("没有可用的空间")
	}
	if sp.IsExternal() {
		return nil, errors.New("外部空间不支持日记自动化")
	}
	if !a.flush() {
		return nil, errors.New("当前文档没有保存，已跳过本次自动化")
	}
	target := a.dailyNoteRel(now)
	if _, exists := a.dailyNotePath(sp, now); exists {
		return &dailyRun{space: sp, target: target}, errDailyExists
	}
	run := &dailyRun{space: sp, target: target}
	var previous *automation.Note
	if a.auto.Daily.Source != "template" {
		for days := 1; days <= 30; days++ {
			day := now.AddDate(0, 0, -days)
			rel, exists := a.dailyNotePath(sp, day)
			if !exists {
				continue
			}
			body, _, err := a.readMarkdownForControl(sp, rel)
			if err != nil {
				run.warnings = append(run.warnings, fmt.Sprintf("读取上一篇日记失败：%v", err))
				break
			}
			previous = &automation.Note{Path: rel, Body: body}
			break
		}
	}
	template := ""
	if previous == nil || a.auto.Daily.Source == "template" {
		template = a.dailyTemplateMarkdown(sp, now)
	}
	mcp := a.auto.Daily.MCP
	mcp.Env = nil
	mcp.ClientVersion = Version
	run.req = automation.BuildRequest{
		Now:       now,
		TargetRel: target,
		Title:     a.dailyNoteTitle(now),
		Previous:  previous,
		Template:  template,
		Policy:    a.auto.Daily.Policy,
		MCP:       &mcp,
		MCPEnv:    a.automationMCPEnv(),
	}
	return run, nil
}

func (a *App) dailyTemplateMarkdown(sp *space.Space, now time.Time) string {
	var tmpl *model.Document
	if a != nil {
		tmpl = a.dailyTemplate(sp)
	}
	doc := templates.DailyTitled(tmpl, now, a.dailyNoteTitle(now))
	if err := doc.Validate(); err != nil {
		return ""
	}
	return editor.ExportMarkdown(doc)
}

func (a *App) executeDailyRun(ctx context.Context, run *dailyRun) (automation.BuildResult, error) {
	result, err := automation.Build(ctx, run.req)
	if len(run.warnings) > 0 {
		result.Warnings = append(run.warnings, result.Warnings...)
	}
	return result, err
}

// finishDailyRun writes the generated body. It runs on the UI thread because
// createCaptureFile checks resident documents and updates the live tree.
func (a *App) finishDailyRun(run *dailyRun, result automation.BuildResult) (bool, error) {
	if run == nil {
		return false, errors.New("empty daily run")
	}
	created, err := a.createCaptureFile(run.space, run.target, result.Body)
	if err != nil {
		return false, err
	}
	if !created {
		return false, errDailyExists
	}
	a.noteExternalWrite(run.space, run.target)
	return true, nil
}

func (a *App) startDailyAutomation(now time.Time) {
	if a.autoBusy {
		return
	}
	a.autoBusy = true
	// Mark the day before the attempt so a failing manual run does not make
	// the tick retry on every frame; a manual click can still try again.
	a.autoAttempted = automation.DayKey(now)
	a.autoErr = ""
	a.autoStatus = i18n.T("正在生成今日日记…")
	run, err := a.prepareDailyRun(now)
	if err != nil {
		a.autoBusy = false
		a.autoErr = err.Error()
		if !errors.Is(err, errDailyExists) {
			a.autoStatus = i18n.T("跳过")
			a.autoRetryAt = now.Add(autoRetryDelay)
			a.notify("每日日记自动化失败。%v", err)
		} else {
			a.autoStatus = i18n.T("今日日记已存在")
		}
		return
	}
	post := a.asyncPost()
	finish := func(result automation.BuildResult, buildErr error) {
		if buildErr != nil {
			a.autoBusy = false
			a.autoErr = buildErr.Error()
			a.autoStatus = i18n.T("生成失败")
			a.autoRetryAt = today().Add(autoRetryDelay)
			a.notify("每日日记自动化失败。%v", buildErr)
			return
		}
		created, writeErr := a.finishDailyRun(run, result)
		a.autoBusy = false
		if writeErr != nil {
			if errors.Is(writeErr, errDailyExists) {
				a.autoStatus = i18n.T("今日日记已存在")
				return
			}
			a.autoErr = writeErr.Error()
			a.autoStatus = i18n.T("写入失败")
			a.autoRetryAt = today().Add(autoRetryDelay)
			a.notify("写入今日日记失败。%v", writeErr)
			return
		}
		if !created {
			a.autoStatus = i18n.T("今日日记已存在")
			return
		}
		a.autoStatus = i18n.T("已创建今日日记")
		for _, warning := range result.Warnings {
			a.autoErr = warning
			a.notify("今日日记已创建；任务来源失败：%s", warning)
		}
	}
	go func() {
		result, buildErr := a.executeDailyRun(context.Background(), run)
		if post == nil {
			finish(result, buildErr)
			return
		}
		post(func() { finish(result, buildErr) })
	}()
}

// automationSchedule decides whether a run should start now. When it should
// not, wait is how long until the next check matters (zero means "on the next
// frame", which the UI already renders on demand).
func (a *App) automationSchedule(now time.Time) (start bool, wait time.Duration) {
	if !a.auto.Daily.Enabled {
		return false, 0
	}
	due := a.auto.Daily.DueOn(now)
	if now.Before(due) {
		wait = due.Sub(now)
		if wait > time.Hour {
			wait = time.Hour
		}
		return false, wait
	}
	key := automation.DayKey(now)
	if a.autoAttempted == key {
		if a.autoRetryAt.IsZero() {
			return false, 0
		}
		if wait = a.autoRetryAt.Sub(now); wait > 0 {
			if wait > time.Hour {
				wait = time.Hour
			}
			return false, wait
		}
	}
	return true, 0
}

// automationTick runs once after the configured time, or catches up when the
// app is opened later. It is driven by the window's maintenance frames, not a
// ticker.
func (a *App) automationTick() {
	if a.autoBusy {
		return
	}
	now := today()
	start, wait := a.automationSchedule(now)
	if wait > 0 {
		a.wakeModelAfter(wait)
	}
	if !start {
		return
	}
	a.autoAttempted = automation.DayKey(now)
	a.autoRetryAt = time.Time{}
	a.startDailyAutomation(now)
}

func (a *App) testAutomationMCP() {
	if a.autoToolsBusy {
		return
	}
	cfg := a.auto.Daily.MCP
	cfg.Args = splitArgs(a.autoMCPArgs)
	cfg.ToolArgs = a.autoMCPToolArgs
	cfg.ClientVersion = Version
	a.autoToolsBusy = true
	a.autoToolsErr = ""
	env := a.automationMCPEnv()
	post := a.asyncPost()
	go func() {
		timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		client, err := mcpclient.Start(ctx, mcpclient.ServerConfig{
			Command:       cfg.Command,
			Args:          cfg.Args,
			Env:           env,
			Timeout:       timeout,
			ClientVersion: cfg.ClientVersion,
		})
		var list []mcpclient.Tool
		if err == nil {
			list, err = client.ListTools(ctx)
			_ = client.Close()
		}
		apply := func() {
			a.autoToolsBusy = false
			if err != nil {
				a.autoToolsErr = err.Error()
				a.notify("MCP 连接失败。%v", err)
				return
			}
			a.autoTools = list
			a.autoToolsErr = ""
			a.notify("已发现 %d 个 MCP 工具。", len(list))
		}
		if post == nil {
			apply()
		} else {
			post(apply)
		}
	}()
}

func (a *App) ctlAutomationRun(raw []byte) (any, error) {
	var p struct {
		Space string `json:"space"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.Space != "" {
		sp, err := a.resolveTargetSpace(p.Space)
		if err != nil {
			return nil, err
		}
		a.auto.Daily.SpaceID = sp.ID
	}
	now := today()
	run, err := a.prepareDailyRun(now)
	if errors.Is(err, errDailyExists) {
		return map[string]any{"created": false, "path": run.target, "reason": "exists"}, nil
	}
	if err != nil {
		return nil, err
	}
	result, err := a.executeDailyRun(context.Background(), run)
	if err != nil {
		return nil, err
	}
	created, err := a.finishDailyRun(run, result)
	if errors.Is(err, errDailyExists) {
		return map[string]any{"created": false, "path": run.target, "reason": "exists"}, nil
	}
	if err != nil {
		return nil, err
	}
	warnings := make([]any, 0, len(result.Warnings))
	for _, warning := range result.Warnings {
		warnings = append(warnings, warning)
	}
	return map[string]any{
		"created":  created,
		"path":     run.target,
		"tasks":    result.TaskCount,
		"warnings": warnings,
	}, nil
}

// handleAutomationRunAsync serves automation.run for a running window. The
// prepare and write steps touch UI state, so they hop to the main thread;
// the potentially slow MCP call in between runs off it.
func (a *App) handleAutomationRunAsync(ctx context.Context, raw []byte) (any, error) {
	var p struct {
		Space string `json:"space"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	prepared, err := a.invokeOnMain(ctx, func() (any, error) {
		if p.Space != "" {
			sp, err := a.resolveTargetSpace(p.Space)
			if err != nil {
				return nil, err
			}
			a.auto.Daily.SpaceID = sp.ID
		}
		return a.prepareDailyRun(today())
	})
	if errors.Is(err, errDailyExists) {
		path := ""
		if run, ok := prepared.(*dailyRun); ok && run != nil {
			path = run.target
		}
		return map[string]any{"created": false, "path": path, "reason": "exists"}, nil
	}
	if err != nil {
		return nil, err
	}
	run, ok := prepared.(*dailyRun)
	if !ok || run == nil {
		return nil, errors.New("empty daily run")
	}
	result, err := a.executeDailyRun(ctx, run)
	if err != nil {
		return nil, err
	}
	written, err := a.invokeOnMain(ctx, func() (any, error) {
		created, err := a.finishDailyRun(run, result)
		return created, err
	})
	if errors.Is(err, errDailyExists) {
		return map[string]any{"created": false, "path": run.target, "reason": "exists"}, nil
	}
	if err != nil {
		return nil, err
	}
	created, _ := written.(bool)
	warnings := make([]any, 0, len(result.Warnings))
	for _, warning := range result.Warnings {
		warnings = append(warnings, warning)
	}
	return map[string]any{
		"created":  created,
		"path":     run.target,
		"tasks":    result.TaskCount,
		"warnings": warnings,
	}, nil
}
