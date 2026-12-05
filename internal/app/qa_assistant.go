package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/history"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/spacefs"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo"
)

// qaPendingApproval represents a destructive action awaiting user confirmation
// inside the assistant chat stream.
type qaPendingApproval struct {
	ID          string
	Tool        string
	Action      string
	Title       string
	Detail      string
	Path        string
	Destructive bool
	resolved    bool
	allowed     bool
	ch          chan bool
}

// qaActionCard records a completed write/export action performed by the
// assistant, rendered as an interactive card with Open and Undo buttons.
type qaActionCard struct {
	ID            string
	Tool          string
	Action        string
	Op            string
	Title         string
	Path          string
	OutPath       string
	Detail        string
	SpaceID       string
	Undoable      bool
	Undone        bool
	CreatedNew    bool
	BeforeContent string
	HasBefore     bool
}

// qaMode returns the active assistant mode, defaulting to full Space Assistant.
func (a *App) qaMode() agent.Mode {
	if a.qa.mode == "" {
		return agent.ModeAssistant
	}
	return agent.NormalizeMode(a.qa.mode)
}

// setQAMode switches between full Space Assistant and read-only Q&A mode.
func (a *App) setQAMode(m agent.Mode) {
	a.qa.mode = agent.NormalizeMode(m)
}

// qaRawSelection reads the active editor's current selection without dismissal
// filtering, capped to agent.MaxSelectionRunes.
func (a *App) qaRawSelection() string {
	d := a.doc
	if d == nil || d.loadErr != nil {
		return ""
	}
	if d.isWhiteboard() || d.isDatabase() || d.isPDF() || d.isBook() || d.isMDZ() {
		return ""
	}
	var raw string
	if d.source {
		raw = runeSlice(d.preview, d.sourceSelStart, d.sourceSelEnd)
		if strings.TrimSpace(raw) == "" && d.sourceSplit && d.sourcePreviewEd != nil {
			raw = d.sourcePreviewEd.SelectedText()
		}
	} else if ed := d.activeRichEditor(); ed != nil {
		raw = ed.SelectedText()
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	return capRunes(raw, agent.MaxSelectionRunes)
}

func capRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

// qaSelection returns the active editor's selected text unless the user
// dismissed the chip for this exact selection.
func (a *App) qaSelection() string {
	raw := a.qaRawSelection()
	if raw == "" {
		a.qa.selectionDismissed = ""
		return ""
	}
	if a.qa.selectionDismissed != "" {
		if raw == a.qa.selectionDismissed {
			return ""
		}
		a.qa.selectionDismissed = ""
	}
	return raw
}

// dismissQASelection hides the current selection chip until the selection changes.
func (a *App) dismissQASelection() {
	a.qa.selectionDismissed = a.qaRawSelection()
}

// openAssistantWithPrompt opens the assistant panel, prefills prompt, focuses
// the composer, and optionally sends it immediately in Assistant mode.
func (a *App) openAssistantWithPrompt(prompt string, autoSend bool) {
	a.qa.open = true
	if autoSend {
		a.qa.mode = agent.ModeAssistant
	}
	a.qa.selectionDismissed = ""
	a.qa.input = prompt
	a.qa.focusInput = true
	if autoSend && strings.TrimSpace(prompt) != "" {
		a.askQA()
	}
}

// qaApplySelectionQuickAction triggers a built-in writing/selection quick action
// (polish, rewrite, translate, summarize, or ask) from the composer chips or
// editor context menu.
func (a *App) qaApplySelectionQuickAction(kind string) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "ask", "":
		a.openAssistantWithPrompt("", false)
		return
	case "polish":
		a.qa.selectionDismissed = ""
		if a.qaSelection() != "" {
			a.openAssistantWithPrompt(i18n.T("请润色当前选中的内容，优化表达与流畅度，保持原意不变，并直接修改文档中对应段落。"), true)
		} else {
			a.openAssistantWithPrompt(i18n.T("请润色当前文档的内容，优化表达与流畅度，保持原意不变。"), true)
		}
	case "rewrite":
		a.qa.selectionDismissed = ""
		if a.qaSelection() != "" {
			a.openAssistantWithPrompt(i18n.T("请改写当前选中的内容，使其更清晰简洁、结构更有条理，并直接修改文档中对应段落。"), true)
		} else {
			a.openAssistantWithPrompt(i18n.T("请改写当前文档的内容，使其更清晰简洁、结构更有条理。"), true)
		}
	case "translate":
		a.qa.selectionDismissed = ""
		if a.qaSelection() != "" {
			a.openAssistantWithPrompt(i18n.T("请将当前选中的内容翻译为英文（若原文为英文则翻译为中文），保留原有格式与专业术语。"), true)
		} else {
			a.openAssistantWithPrompt(i18n.T("请将当前文档的内容翻译为英文（若原文为英文则翻译为中文），保留原有格式与专业术语。"), true)
		}
	case "summarize":
		a.qa.selectionDismissed = ""
		if a.qaSelection() != "" {
			a.openAssistantWithPrompt(i18n.T("请总结当前选中的内容，提炼核心要点与关键结论。"), true)
		} else {
			a.openAssistantWithPrompt(i18n.T("请总结当前文档的核心内容、关键结论与待办事项。"), true)
		}
	default:
		a.openAssistantWithPrompt("", false)
	}
}

// resolveQAApproval resolves the pending destructive-action approval on turn.
func (a *App) resolveQAApproval(turn *qaTurn, allow bool) {
	if turn == nil || turn.pendingApproval == nil || turn.pendingApproval.resolved {
		return
	}
	pa := turn.pendingApproval
	pa.resolved = true
	pa.allowed = allow
	turn.actionVer++
	if pa.ch != nil {
		select {
		case pa.ch <- allow:
		default:
		}
	}
}

// openQAActionCard opens the created/edited document inside ArcMD or reveals an
// exported file on disk.
func (a *App) openQAActionCard(card *qaActionCard) {
	if card == nil {
		return
	}
	if strings.TrimSpace(card.OutPath) != "" {
		if _, err := os.Stat(card.OutPath); err != nil {
			a.notify("找不到导出的文件：%s", card.OutPath)
			return
		}
		if a.win != nil {
			mygo.Shell.ShowItemInFolder(card.OutPath)
		}
		a.notify("已导出到：%s", card.OutPath)
		return
	}
	if strings.TrimSpace(card.Path) == "" {
		return
	}
	spID := card.SpaceID
	if spID == "" {
		if sp := a.state.ActiveSpace(); sp != nil {
			spID = sp.ID
		}
	}
	if spID == "" || !a.openAnywhere(spID, card.Path) {
		a.notify("找不到文档：%s", card.Path)
	}
}

// undoQAActionCard reverts a document edit to its pre-action snapshot or safely
// moves a newly created document to ArcMD's Recently Deleted bin.
func (a *App) undoQAActionCard(card *qaActionCard) {
	if card == nil || card.Undone || !card.Undoable {
		return
	}
	spID := card.SpaceID
	if spID == "" {
		if sp := a.state.ActiveSpace(); sp != nil {
			spID = sp.ID
		}
	}
	sp := a.state.Get(spID)
	if sp == nil {
		a.notify("空间已不存在")
		return
	}
	switch {
	case card.HasBefore && card.Path != "":
		if err := a.commitMarkdownForControl(sp, card.Path, card.BeforeContent); err != nil {
			a.notify("无法撤销修改：%s", err.Error())
			return
		}
	case card.CreatedNew && card.Path != "":
		if _, err := a.safeTrashInSpace(sp, card.Path); err != nil {
			a.notify("无法撤销新建：%s", err.Error())
			return
		}
	default:
		return
	}
	card.Undone = true
	delete(a.qa.spaces, sp.ID)
	if s := a.qa.sessions[sp.ID]; s != nil {
		for _, t := range s.turns {
			for _, c := range t.actions {
				if c == card {
					t.actionVer++
					break
				}
			}
		}
		a.saveQASession(sp.ID, s)
	}
	title := card.Title
	if title == "" {
		title = vault.Title(card.Path)
	}
	a.notify("已撤销：%s", title)
}

// ---------------------------------------------------------------------------
// Main-thread ActionExecutor bridge, safety snapshots, approval & observer
// ---------------------------------------------------------------------------

type qaBeforeSnap struct {
	spaceID       string
	path          string
	content       string
	hasBefore     bool
	createdNew    bool
	existedBefore bool
}

type qaActionBridge struct {
	app          *App
	spaceID      string
	fs           *spacefs.FS
	turn         *qaTurn
	deliver      func(func())
	async        bool
	approveSem   chan struct{}
	seq          atomic.Uint64
	mu           sync.Mutex
	snapsByKey   map[string][]qaBeforeSnap
	snapsByAct   map[string][]qaBeforeSnap
	mutatedPaths map[string]bool
}

func (a *App) newQAActionBridge(spaceID string, fs *spacefs.FS, turn *qaTurn, deliver func(func()), async bool) *qaActionBridge {
	return &qaActionBridge{
		app:          a,
		spaceID:      spaceID,
		fs:           fs,
		turn:         turn,
		deliver:      deliver,
		async:        async,
		approveSem:   make(chan struct{}, 1),
		snapsByKey:   map[string][]qaBeforeSnap{},
		snapsByAct:   map[string][]qaBeforeSnap{},
		mutatedPaths: map[string]bool{},
	}
}

func (b *qaActionBridge) runOnMain(ctx context.Context, fn func() (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !b.async {
		return fn()
	}
	type result struct {
		val any
		err error
	}
	ch := make(chan result, 1)
	b.deliver(func() {
		if err := ctx.Err(); err != nil {
			ch <- result{err: err}
			return
		}
		v, err := fn()
		ch <- result{val: v, err: err}
	})
	select {
	case r := <-ch:
		return r.val, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *qaActionBridge) Execute(ctx context.Context, action string, params json.RawMessage) (any, error) {
	scoped := scopeControlParams(params, b.spaceID)
	return b.runOnMain(ctx, func() (any, error) {
		mutating := isMutatingControlAction(action, scoped)
		var snap qaBeforeSnap
		if mutating {
			snap = b.app.captureQABefore(b.spaceID, action, scoped)
		}
		res, err := b.app.handleControl(ControlRequest{Action: action, Params: scoped})
		if err != nil {
			return nil, err
		}
		if mutating {
			if p := extractResultString(res, "path", "to", "restoredPath", "trashed"); p != "" {
				snap.path = p
			}
			if snap.spaceID == "" {
				snap.spaceID = b.spaceID
			}
			if created, ok := extractResultBool(res, "created"); ok && created {
				snap.createdNew = true
				snap.hasBefore = false
			}
			if existed, ok := extractResultBool(res, "existed"); ok {
				if !existed {
					snap.createdNew = true
					snap.hasBefore = false
				}
			}
			b.recordSnap(action, snap)
			b.app.refreshQASpaceAfterMutation(b.spaceID, b.fs, b.snapshotMutatedPaths(snap.path))
		}
		return res, nil
	})
}

func (b *qaActionBridge) recordSnap(action string, snap qaBeforeSnap) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if snap.path != "" {
		k := action + "\x00" + snap.path
		b.snapsByKey[k] = append(b.snapsByKey[k], snap)
		b.mutatedPaths[snap.path] = true
	}
	b.snapsByAct[action] = append(b.snapsByAct[action], snap)
}

func (b *qaActionBridge) takeSnap(action, p string) (qaBeforeSnap, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p != "" {
		k := action + "\x00" + p
		if list := b.snapsByKey[k]; len(list) > 0 {
			snap := list[0]
			b.snapsByKey[k] = list[1:]
			b.dropFromActLocked(action, snap.path)
			return snap, true
		}
	}
	if list := b.snapsByAct[action]; len(list) > 0 {
		snap := list[0]
		b.snapsByAct[action] = list[1:]
		if snap.path != "" {
			k := action + "\x00" + snap.path
			if kl := b.snapsByKey[k]; len(kl) > 0 {
				b.snapsByKey[k] = kl[1:]
			}
		}
		return snap, true
	}
	return qaBeforeSnap{}, false
}

func (b *qaActionBridge) dropFromActLocked(action, p string) {
	list := b.snapsByAct[action]
	for i, s := range list {
		if s.path == p {
			b.snapsByAct[action] = append(list[:i], list[i+1:]...)
			return
		}
	}
}

func (b *qaActionBridge) snapshotMutatedPaths(extra string) map[string]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if extra != "" {
		b.mutatedPaths[extra] = true
	}
	out := make(map[string]bool, len(b.mutatedPaths))
	for k, v := range b.mutatedPaths {
		out[k] = v
	}
	return out
}

func (b *qaActionBridge) approve(ctx context.Context, req agent.ApprovalRequest) (bool, error) {
	select {
	case b.approveSem <- struct{}{}:
		defer func() { <-b.approveSem }()
	case <-ctx.Done():
		return false, ctx.Err()
	}

	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = fmt.Sprintf("approval-%d", b.seq.Add(1))
	}
	pa := &qaPendingApproval{
		ID:          id,
		Tool:        req.Tool,
		Action:      req.Action,
		Title:       req.Title,
		Detail:      req.Detail,
		Path:        req.Path,
		Destructive: req.Destructive,
		ch:          make(chan bool, 1),
	}
	b.deliver(func() {
		b.turn.pendingApproval = pa
		b.turn.actionVer++
	})
	select {
	case ok := <-pa.ch:
		return ok, nil
	case <-ctx.Done():
		b.deliver(func() {
			if b.turn.pendingApproval == pa && !pa.resolved {
				pa.resolved = true
				pa.allowed = false
				b.turn.actionVer++
			}
		})
		return false, ctx.Err()
	}
}

func (b *qaActionBridge) observe(notice agent.ActionNotice, rawResult any) {
	resPath := strings.TrimSpace(notice.Path)
	if resPath == "" {
		resPath = extractResultString(rawResult, "path", "to", "restoredPath", "trashed")
	}
	outPath := strings.TrimSpace(notice.OutPath)
	if outPath == "" {
		outPath = extractResultString(rawResult, "out", "outPath")
	}
	snap, _ := b.takeSnap(notice.Action, resPath)
	if resPath == "" {
		resPath = snap.path
	}
	spID := snap.spaceID
	if spID == "" {
		spID = b.spaceID
	}
	title := strings.TrimSpace(notice.Title)
	if title == "" && resPath != "" {
		title = vault.Title(resPath)
	}
	if title == "" && outPath != "" {
		title = filepath.Base(outPath)
	}
	if title == "" {
		title = notice.Action
	}
	undoable := snap.hasBefore || (snap.createdNew && resPath != "")
	card := &qaActionCard{
		ID:            fmt.Sprintf("act-%d", b.seq.Add(1)),
		Tool:          notice.Tool,
		Action:        notice.Action,
		Op:            notice.Op,
		Title:         title,
		Path:          resPath,
		OutPath:       outPath,
		Detail:        notice.Detail,
		SpaceID:       spID,
		Undoable:      undoable,
		CreatedNew:    snap.createdNew,
		BeforeContent: snap.content,
		HasBefore:     snap.hasBefore,
	}
	b.deliver(func() {
		b.turn.actions = append(b.turn.actions, card)
		b.turn.actionVer++
	})
}

func scopeControlParams(params json.RawMessage, spaceID string) json.RawMessage {
	if strings.TrimSpace(spaceID) == "" {
		return params
	}
	var m map[string]any
	trimmed := strings.TrimSpace(string(params))
	if trimmed == "" || trimmed == "null" {
		m = map[string]any{}
	} else if err := json.Unmarshal(params, &m); err != nil || m == nil {
		return params
	}
	raw, ok := m["space"]
	if !ok || raw == nil || strings.TrimSpace(fmt.Sprint(raw)) == "" {
		m["space"] = spaceID
		if out, err := json.Marshal(m); err == nil {
			return out
		}
	}
	return params
}

func isMutatingControlAction(action string, params json.RawMessage) bool {
	switch strings.TrimSpace(action) {
	case "doc.create", "doc.edit", "daily.append", "daily.prepend",
		"tasks.update", "prop.set", "prop.remove",
		"whiteboard.write", "history.restore",
		"space.create", "space.update", "space.remove":
		return true
	case "doc.organize":
		var p struct {
			Op string `json:"op"`
		}
		_ = decodeParams(params, &p)
		return !strings.EqualFold(strings.TrimSpace(p.Op), "open")
	case "doc.delete":
		var p struct {
			Op string `json:"op"`
		}
		_ = decodeParams(params, &p)
		return !strings.EqualFold(strings.TrimSpace(p.Op), "list_trash")
	case "database.schema":
		var p struct {
			Op string `json:"op"`
		}
		_ = decodeParams(params, &p)
		op := strings.ToLower(strings.TrimSpace(p.Op))
		return op != "" && op != "read" && op != "get" && op != "inspect" && op != "list"
	case "database.records":
		var p struct {
			Op string `json:"op"`
		}
		_ = decodeParams(params, &p)
		op := strings.ToLower(strings.TrimSpace(p.Op))
		return op != "" && op != "query" && op != "list" && op != "read" && op != "get"
	default:
		return false
	}
}

func (a *App) captureQABefore(spaceID, action string, params json.RawMessage) qaBeforeSnap {
	snap := qaBeforeSnap{spaceID: spaceID}
	recordHistory := func(sp *space.Space, rel, cur string) {
		if sp != nil && !sp.IsExternal() && cur != "" {
			_ = history.Record(a.historyRoot(sp), rel, cur, time.Now().Add(-time.Second), true)
		}
	}

	switch strings.TrimSpace(action) {
	case "doc.edit":
		var p struct {
			Space string `json:"space"`
			Path  string `json:"path"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		sp, err := a.resolveTargetSpace(p.Space)
		if err != nil {
			return snap
		}
		rel, err := normalizeDocRel(sp, p.Path)
		if err != nil || docKind(rel) != "markdown" {
			return snap
		}
		if cur, _, rErr := a.readMarkdownForControl(sp, rel); rErr == nil {
			snap.spaceID = sp.ID
			snap.path = rel
			snap.content = cur
			snap.hasBefore = true
			snap.existedBefore = true
			recordHistory(sp, rel, cur)
		}

	case "prop.set", "prop.remove", "history.restore":
		var p struct {
			Space string `json:"space"`
			Path  string `json:"path"`
			File  string `json:"file"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		sp, rel, err := a.resolveDocForControl(p.Space, p.Path, p.File, true)
		if err != nil || docKind(rel) != "markdown" {
			return snap
		}
		if cur, _, rErr := a.readMarkdownForControl(sp, rel); rErr == nil {
			snap.spaceID = sp.ID
			snap.path = rel
			snap.content = cur
			snap.hasBefore = true
			snap.existedBefore = true
			recordHistory(sp, rel, cur)
		}

	case "tasks.update":
		var p struct {
			Space string `json:"space"`
			Path  string `json:"path"`
			File  string `json:"file"`
			Daily bool   `json:"daily"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		var sp *space.Space
		var rel string
		var err error
		if p.Daily {
			sp, err = a.resolveTargetSpace(p.Space)
			if err != nil {
				return snap
			}
			var exists bool
			rel, exists = a.dailyNotePath(sp, today())
			if !exists {
				return snap
			}
		} else {
			sp, rel, err = a.resolveDocForControl(p.Space, p.Path, p.File, true)
			if err != nil {
				return snap
			}
		}
		if docKind(rel) != "markdown" {
			return snap
		}
		if cur, _, rErr := a.readMarkdownForControl(sp, rel); rErr == nil {
			snap.spaceID = sp.ID
			snap.path = rel
			snap.content = cur
			snap.hasBefore = true
			snap.existedBefore = true
			recordHistory(sp, rel, cur)
		}

	case "daily.append", "daily.prepend":
		var p struct {
			Space string `json:"space"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		sp, err := a.resolveTargetSpace(p.Space)
		if err != nil {
			return snap
		}
		snap.spaceID = sp.ID
		rel, exists := a.dailyNotePath(sp, today())
		snap.path = rel
		if exists {
			if cur, _, rErr := a.readMarkdownForControl(sp, rel); rErr == nil {
				snap.content = cur
				snap.hasBefore = true
				snap.existedBefore = true
				recordHistory(sp, rel, cur)
			}
		} else {
			snap.createdNew = true
		}

	case "doc.create":
		var p struct {
			Space     string `json:"space"`
			Path      string `json:"path"`
			Daily     bool   `json:"daily"`
			Overwrite bool   `json:"overwrite"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		sp, err := a.resolveTargetSpace(p.Space)
		if err != nil {
			return snap
		}
		snap.spaceID = sp.ID
		if p.Daily {
			rel, exists := a.dailyNotePath(sp, today())
			snap.path = rel
			if exists {
				if cur, _, rErr := a.readMarkdownForControl(sp, rel); rErr == nil {
					snap.content = cur
					snap.hasBefore = true
					snap.existedBefore = true
					recordHistory(sp, rel, cur)
				}
			} else {
				snap.createdNew = true
			}
			return snap
		}
		rawPath := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p.Path), `\`, "/"), "/")
		if rawPath == "" {
			snap.createdNew = true
			return snap
		}
		if vault.FileExt(rawPath) == "" {
			rawPath += ".md"
		}
		clean := path.Clean(rawPath)
		snap.path = clean
		if a.exists(sp, clean) || a.residentDocument(sp.ID, clean) != nil {
			if docKind(clean) == "markdown" {
				if cur, _, rErr := a.readMarkdownForControl(sp, clean); rErr == nil {
					snap.content = cur
					snap.hasBefore = true
					snap.existedBefore = true
					recordHistory(sp, clean, cur)
				}
			}
		} else {
			snap.createdNew = true
		}

	case "whiteboard.write":
		var p struct {
			Space string `json:"space"`
			Path  string `json:"path"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		sp, err := a.resolveTargetSpace(p.Space)
		if err != nil {
			return snap
		}
		snap.spaceID = sp.ID
		rawPath := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p.Path), `\`, "/"), "/")
		if rawPath == "" || !a.exists(sp, path.Clean(rawPath)) {
			snap.createdNew = true
		}

	case "database.schema":
		var p struct {
			Space string `json:"space"`
			Op    string `json:"op"`
		}
		if err := decodeParams(params, &p); err != nil {
			return snap
		}
		if sp, err := a.resolveTargetSpace(p.Space); err == nil {
			snap.spaceID = sp.ID
		}
		if strings.EqualFold(strings.TrimSpace(p.Op), "create") {
			snap.createdNew = true
		}
	}

	return snap
}

func (a *App) refreshQASpaceAfterMutation(spaceID string, activeFS *spacefs.FS, mutated map[string]bool) {
	sp := a.state.Get(spaceID)
	if sp == nil {
		return
	}
	if activeFS != nil {
		if sp.IsExternal() {
			files := sp.ExternalFiles
			if files == nil {
				files = map[string]string{}
			}
			activeFS.SetFiles(files)
		}
		live := map[string]*spacefs.Page{}
		for _, d := range a.residentDocuments() {
			if d.space != sp || d.loadErr != nil {
				continue
			}
			if d.isDatabase() {
				live[d.rel] = pageOfDatabaseStore(d.rel, d.dbView.Store)
				continue
			}
			if d.dirty() || mutated[d.rel] {
				if d.isWhiteboard() {
					live[d.rel] = pageOfWhiteboard(d.rel, d.board.Scene)
				} else if !d.isPDF() && !d.isBook() && !d.isMDZ() {
					live[d.rel] = pageOfDocument(d.rel, d.committedForRead())
				}
			}
		}
		for rel := range mutated {
			if rel == "" || live[rel] != nil || !vault.IsDocument(rel) {
				continue
			}
			if !a.exists(sp, rel) {
				continue
			}
			if raw, err := readDocSource(sp, rel); err == nil {
				if page, pErr := QAPage(rel, raw); pErr == nil && page != nil {
					live[rel] = page
				}
			}
		}
		activeFS.SetLive(live)
	}
	// Invalidate cached FS so future turns and citation lookups build a fresh cache.
	delete(a.qa.spaces, spaceID)
}

func extractResultString(res any, keys ...string) string {
	m, ok := res.(map[string]any)
	if !ok || m == nil {
		return ""
	}
	for _, k := range keys {
		if v, exists := m[k]; exists && v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func extractResultBool(res any, key string) (bool, bool) {
	m, ok := res.(map[string]any)
	if !ok || m == nil {
		return false, false
	}
	v, exists := m[key]
	if !exists {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// ---------------------------------------------------------------------------
// Conversation history persistence (per-space JSON via agent.SessionStore)
// ---------------------------------------------------------------------------

func (a *App) qaHistoryStore() (agent.SessionStore, bool) {
	if a.qa.disablePersist || strings.TrimSpace(a.cfg.ConfigDir) == "" {
		return agent.SessionStore{}, false
	}
	return agent.SessionStore{Dir: filepath.Join(a.cfg.ConfigDir, "qa-history")}, true
}

func (a *App) loadQASession(spaceID string, s *qaSession) {
	if s == nil || strings.TrimSpace(spaceID) == "" {
		return
	}
	store, ok := a.qaHistoryStore()
	if !ok {
		return
	}
	stored, err := store.Load(spaceID)
	if err != nil || stored == nil {
		return
	}
	s.id = stored.SessionID
	s.history = append([]agent.Message(nil), stored.History...)
	s.turns = make([]*qaTurn, 0, len(stored.Turns))
	for _, st := range stored.Turns {
		turn := &qaTurn{
			question: st.Question,
			start:    st.Start,
			answer:   st.Answer,
			stopped:  st.Stopped,
		}
		if st.Error != "" {
			turn.err = errors.New(st.Error)
		}
		for _, step := range st.Steps {
			turn.steps = append(turn.steps, &qaStep{
				call:   step.Call,
				done:   step.Done,
				failed: step.Failed,
				result: step.Result,
			})
		}
		for _, ac := range st.Actions {
			// BeforeContent is not persisted to disk; only CreatedNew cards
			// remain undoable after restart.
			undoable := ac.Undoable && !ac.Undone && ac.CreatedNew && ac.Path != ""
			turn.actions = append(turn.actions, &qaActionCard{
				ID:         ac.ID,
				Tool:       ac.Tool,
				Action:     ac.Action,
				Op:         ac.Op,
				Title:      ac.Title,
				Path:       ac.Path,
				OutPath:    ac.OutPath,
				Detail:     ac.Detail,
				SpaceID:    ac.SpaceID,
				Undoable:   undoable,
				Undone:     ac.Undone,
				CreatedNew: ac.CreatedNew,
				HasBefore:  ac.HasBefore,
			})
		}
		turn.stream.sync(turn.answer, a.now)
		s.turns = append(s.turns, turn)
	}
}

func (a *App) snapshotQASession(spaceID string, s *qaSession) *agent.StoredSession {
	if s == nil || strings.TrimSpace(spaceID) == "" {
		return nil
	}
	now := a.now
	if now.IsZero() {
		now = time.Now()
	}
	snap := &agent.StoredSession{
		Version:   agent.SessionStoreVersion,
		SessionID: s.id,
		SpaceID:   spaceID,
		Mode:      a.qaMode(),
		UpdatedAt: now,
		History:   append([]agent.Message(nil), s.history...),
		Turns:     make([]agent.StoredTurn, 0, len(s.turns)),
	}
	for _, t := range s.turns {
		st := agent.StoredTurn{
			Question: t.question,
			Start:    t.start,
			Answer:   t.answer,
			Stopped:  t.stopped,
		}
		if t.err != nil {
			st.Error = t.err.Error()
		}
		if len(t.steps) > 0 {
			st.Steps = make([]agent.StoredStep, 0, len(t.steps))
			for _, step := range t.steps {
				st.Steps = append(st.Steps, agent.StoredStep{
					Call:   step.call,
					Done:   step.done,
					Failed: step.failed,
					Result: step.result,
				})
			}
		}
		if len(t.actions) > 0 {
			st.Actions = make([]agent.StoredActionCard, 0, len(t.actions))
			for _, ac := range t.actions {
				st.Actions = append(st.Actions, agent.StoredActionCard{
					ID:         ac.ID,
					Tool:       ac.Tool,
					Action:     ac.Action,
					Op:         ac.Op,
					Title:      ac.Title,
					Path:       ac.Path,
					OutPath:    ac.OutPath,
					Detail:     ac.Detail,
					SpaceID:    ac.SpaceID,
					Undoable:   ac.Undoable,
					Undone:     ac.Undone,
					CreatedNew: ac.CreatedNew,
					HasBefore:  ac.HasBefore,
				})
			}
		}
		snap.Turns = append(snap.Turns, st)
	}
	return snap
}

func (a *App) saveQASession(spaceID string, s *qaSession) {
	store, ok := a.qaHistoryStore()
	if !ok {
		return
	}
	snap := a.snapshotQASession(spaceID, s)
	if snap == nil {
		return
	}
	if a.qa.persistMu == nil {
		a.qa.persistMu = &sync.Mutex{}
	}
	mu := a.qa.persistMu
	write := func() {
		mu.Lock()
		defer mu.Unlock()
		_ = store.Save(snap)
	}
	if a.qa.sync || a.win == nil {
		write()
		return
	}
	go write()
}

func (a *App) clearQASessionStore(spaceID string) {
	if strings.TrimSpace(spaceID) == "" {
		return
	}
	store, ok := a.qaHistoryStore()
	if !ok {
		return
	}
	if a.qa.persistMu == nil {
		a.qa.persistMu = &sync.Mutex{}
	}
	mu := a.qa.persistMu
	doClear := func() {
		mu.Lock()
		defer mu.Unlock()
		_ = store.Clear(spaceID)
	}
	if a.qa.sync || a.win == nil {
		doClear()
		return
	}
	go doClear()
}
