package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// SessionStoreVersion is the on-disk JSON schema version for stored sessions.
	SessionStoreVersion = 1
	// MaxStoredTurns caps how many recent turns are kept per space on disk.
	MaxStoredTurns = 50

	maxStoredStepResultBytes  = 8_000
	maxStoredToolMessageBytes = 16_000
	maxStoredTextBytes        = 64_000
)

// StoredStep is the JSON-persisted form of a single tool call step.
type StoredStep struct {
	Call   ToolCall `json:"call"`
	Done   bool     `json:"done"`
	Failed bool     `json:"failed,omitempty"`
	Result string   `json:"result,omitempty"`
}

// StoredActionCard is the JSON-persisted form of an action result card.
type StoredActionCard struct {
	ID         string `json:"id,omitempty"`
	Tool       string `json:"tool"`
	Action     string `json:"action"`
	Op         string `json:"op,omitempty"`
	Title      string `json:"title,omitempty"`
	Path       string `json:"path,omitempty"`
	OutPath    string `json:"outPath,omitempty"`
	Detail     string `json:"detail,omitempty"`
	SpaceID    string `json:"spaceID,omitempty"`
	Undoable   bool   `json:"undoable,omitempty"`
	Undone     bool   `json:"undone,omitempty"`
	CreatedNew bool   `json:"createdNew,omitempty"`
	HasBefore  bool   `json:"hasBefore,omitempty"`
}

// StoredTurn is one persisted user turn (question, tool steps, action cards, and answer).
type StoredTurn struct {
	Question string             `json:"question"`
	Start    int                `json:"start"`
	Steps    []StoredStep       `json:"steps,omitempty"`
	Actions  []StoredActionCard `json:"actions,omitempty"`
	Answer   string             `json:"answer,omitempty"`
	Stopped  bool               `json:"stopped,omitempty"`
	Error    string             `json:"error,omitempty"`
}

// StoredSession holds one space's persisted assistant conversation.
type StoredSession struct {
	Version   int          `json:"version"`
	SessionID string       `json:"sessionID,omitempty"`
	SpaceID   string       `json:"spaceID"`
	Mode      Mode         `json:"mode,omitempty"`
	UpdatedAt time.Time    `json:"updatedAt,omitempty"`
	History   []Message    `json:"history,omitempty"`
	Turns     []StoredTurn `json:"turns,omitempty"`
}

// SessionStore persists per-space assistant conversations as atomic JSON files
// inside Dir. When Dir is empty, Load/Save/Clear are safe no-ops.
type SessionStore struct {
	Dir string
}

// Load reads the persisted session for spaceID. It returns (nil, nil) if Dir is
// empty, spaceID is blank, or no saved session exists yet.
func (s SessionStore) Load(spaceID string) (*StoredSession, error) {
	if strings.TrimSpace(s.Dir) == "" || strings.TrimSpace(spaceID) == "" {
		return nil, nil
	}
	data, err := os.ReadFile(s.filePath(spaceID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var sess StoredSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	if sess.SpaceID == "" {
		sess.SpaceID = spaceID
	}
	if sess.Mode != "" {
		sess.Mode = NormalizeMode(sess.Mode)
	}
	for i := range sess.Turns {
		if sess.Turns[i].Start < 0 {
			sess.Turns[i].Start = 0
		}
		if sess.Turns[i].Start > len(sess.History) {
			sess.Turns[i].Start = len(sess.History)
		}
	}
	return &sess, nil
}

// Save atomically persists sess to disk, capping stored turns to MaxStoredTurns
// and trimming oversized step/tool payloads without mutating sess in place.
func (s SessionStore) Save(sess *StoredSession) error {
	if strings.TrimSpace(s.Dir) == "" {
		return nil
	}
	if sess == nil || strings.TrimSpace(sess.SpaceID) == "" {
		return errors.New("agent: session spaceID is required")
	}
	clean := sanitizeStoredSession(sess)
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(s.filePath(clean.SpaceID), data)
}

// Clear deletes the persisted session file for spaceID, if present.
func (s SessionStore) Clear(spaceID string) error {
	if strings.TrimSpace(s.Dir) == "" || strings.TrimSpace(spaceID) == "" {
		return nil
	}
	err := os.Remove(s.filePath(spaceID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s SessionStore) filePath(spaceID string) string {
	return filepath.Join(s.Dir, sanitizeSpaceFilename(spaceID)+".json")
}

func sanitizeSpaceFilename(spaceID string) string {
	trimmed := strings.TrimSpace(spaceID)
	var b strings.Builder
	needsHash := false
	for _, r := range trimmed {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
			needsHash = true
		}
	}
	base := strings.Trim(b.String(), "_")
	if len(base) > 48 {
		base = base[:48]
		needsHash = true
	}
	if base == "" || isWindowsReservedName(base) {
		needsHash = true
	}
	if !needsHash {
		return base
	}
	sum := sha256.Sum256([]byte(spaceID))
	suffix := hex.EncodeToString(sum[:6])
	if base == "" || isWindowsReservedName(base) {
		return "space_" + suffix
	}
	return base + "_" + suffix
}

func isWindowsReservedName(name string) bool {
	switch strings.ToUpper(name) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

func sanitizeStoredSession(src *StoredSession) StoredSession {
	out := StoredSession{
		Version:   src.Version,
		SessionID: src.SessionID,
		SpaceID:   src.SpaceID,
		Mode:      src.Mode,
		UpdatedAt: src.UpdatedAt,
	}
	if out.Version <= 0 {
		out.Version = SessionStoreVersion
	}
	if out.Mode != "" {
		out.Mode = NormalizeMode(out.Mode)
	}
	if out.UpdatedAt.IsZero() {
		out.UpdatedAt = time.Now().UTC()
	}

	turns := make([]StoredTurn, len(src.Turns))
	copy(turns, src.Turns)

	history := make([]Message, len(src.History))
	copy(history, src.History)

	// Cap to the most recent MaxStoredTurns turns and align History accordingly.
	if len(turns) > MaxStoredTurns {
		turns = turns[len(turns)-MaxStoredTurns:]
		cut := turns[0].Start
		switch {
		case cut > 0 && cut <= len(history):
			history = history[cut:]
			for i := range turns {
				turns[i].Start -= cut
				if turns[i].Start < 0 {
					turns[i].Start = 0
				}
			}
		case cut > len(history):
			history = nil
			for i := range turns {
				turns[i].Start = 0
			}
		}
	}

	if len(history) > 0 {
		cleanHist := make([]Message, 0, len(history))
		for _, m := range history {
			m.responses = nil
			limit := maxStoredTextBytes
			if m.Role == ToolRole {
				limit = maxStoredToolMessageBytes
			}
			m.Text = capBytes(m.Text, limit)
			m.Reasoning = capBytes(m.Reasoning, maxStoredTextBytes)
			if len(m.Calls) > 0 {
				calls := make([]ToolCall, len(m.Calls))
				for i, tc := range m.Calls {
					tc.Args = capBytes(tc.Args, maxStoredToolMessageBytes)
					calls[i] = tc
				}
				m.Calls = calls
			} else {
				m.Calls = nil
			}
			cleanHist = append(cleanHist, m)
		}
		out.History = cleanHist
	}

	if len(turns) > 0 {
		cleanTurns := make([]StoredTurn, 0, len(turns))
		for _, t := range turns {
			if t.Start < 0 {
				t.Start = 0
			}
			if t.Start > len(out.History) {
				t.Start = len(out.History)
			}
			t.Question = capBytes(t.Question, maxStoredTextBytes)
			t.Answer = capBytes(t.Answer, maxStoredTextBytes)
			t.Error = capBytes(t.Error, maxStoredStepResultBytes)
			if len(t.Steps) > 0 {
				steps := make([]StoredStep, len(t.Steps))
				for i, st := range t.Steps {
					st.Call.Args = capBytes(st.Call.Args, maxStoredStepResultBytes)
					st.Result = capBytes(st.Result, maxStoredStepResultBytes)
					steps[i] = st
				}
				t.Steps = steps
			} else {
				t.Steps = nil
			}
			if len(t.Actions) > 0 {
				actions := make([]StoredActionCard, len(t.Actions))
				copy(actions, t.Actions)
				t.Actions = actions
			} else {
				t.Actions = nil
			}
			cleanTurns = append(cleanTurns, t)
		}
		out.Turns = cleanTurns
	}

	return out
}

func capBytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return truncateUTF8(s, maxBytes) + "\n...(truncated)"
}

func writeFileAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".session-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpPath, 0o600)
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}
