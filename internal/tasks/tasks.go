// Package tasks defines the small, source-independent task vocabulary used
// by automations. A source adapts its own records to Task; a policy decides
// whether a task is carried, archived, dropped or left for review.
package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"
)

// Status is the source-independent lifecycle of a task.
type Status string

const (
	Todo       Status = "todo"
	InProgress Status = "in_progress"
	Waiting    Status = "waiting"
	Done       Status = "done"
	Canceled   Status = "canceled"
	Deferred   Status = "deferred"
	Unknown    Status = "unknown"
)

// Disposition is what a rollover does with a task in a given status.
type Disposition string

const (
	Carry   Disposition = "carry"
	Archive Disposition = "archive"
	Drop    Disposition = "drop"
	Review  Disposition = "review"
)

// Task is one task from a local note or an external service.
type Task struct {
	ID        string            `json:"id,omitempty"`
	Title     string            `json:"title"`
	Status    Status            `json:"status"`
	RawStatus string            `json:"rawStatus,omitempty"`
	Due       string            `json:"due,omitempty"`
	Project   string            `json:"project,omitempty"`
	Source    string            `json:"source,omitempty"`
	URL       string            `json:"url,omitempty"`
	Meta      map[string]string `json:"meta,omitempty"`
}

// Key returns a stable key for deduplication. A source ID is preferred;
// otherwise the normalized title, due date and project form a fingerprint.
func (t Task) Key() string {
	if id := strings.TrimSpace(t.ID); id != "" {
		return "id:" + id
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{
		normalizeTitle(t.Title),
		strings.TrimSpace(t.Due),
		strings.TrimSpace(t.Project),
	}, "\x00")))
	return "text:" + hex.EncodeToString(sum[:8])
}

// NormalizeTitle folds case, whitespace and invisible punctuation so that
// the same task arriving from two sources is recognized.
func NormalizeTitle(s string) string { return normalizeTitle(s) }

func normalizeTitle(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// Policy maps statuses to dispositions. Missing statuses keep the safe
// defaults: open work is carried, completed/canceled work is removed and
// unknown work is carried rather than silently lost.
type Policy struct {
	Rules map[string]Disposition `json:"rules,omitempty"`
}

// Action returns the disposition for status.
func (p Policy) Action(status Status) Disposition {
	if p.Rules != nil {
		if d, ok := p.Rules[string(status)]; ok {
			switch Disposition(strings.ToLower(strings.TrimSpace(string(d)))) {
			case Carry, Archive, Drop, Review:
				return Disposition(strings.ToLower(strings.TrimSpace(string(d))))
			}
		}
	}
	switch status {
	case Todo, InProgress, Waiting, Deferred:
		return Carry
	case Done, Canceled:
		return Drop
	default:
		return Carry
	}
}

// StatusFromCheckbox maps a Markdown checkbox character to a status.
func StatusFromCheckbox(r rune) Status {
	switch r {
	case ' ', '\t':
		return Todo
	case 'x', 'X':
		return Done
	case '/':
		return InProgress
	case '?':
		return Waiting
	case '>':
		return Deferred
	case '-', '~':
		return Canceled
	default:
		return Unknown
	}
}

// CheckboxForStatus returns the canonical Markdown checkbox character.
func CheckboxForStatus(s Status) rune {
	switch s {
	case Todo:
		return ' '
	case InProgress:
		return '/'
	case Waiting:
		return '?'
	case Done:
		return 'x'
	case Canceled:
		return '-'
	case Deferred:
		return '>'
	default:
		return ' '
	}
}

// StatusFromString maps common provider spellings to a canonical status.
// Unknown provider values remain Unknown; callers should carry those rather
// than assuming they are finished.
func StatusFromString(raw string) Status {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer("-", "_", " ", "_").Replace(s)
	switch s {
	case "todo", "to_do", "open", "new", "pending", "unchecked", "not_started", "backlog":
		return Todo
	case "in_progress", "doing", "started", "active", "progress":
		return InProgress
	case "waiting", "blocked", "on_hold", "hold":
		return Waiting
	case "done", "complete", "completed", "closed", "finished", "checked", "success":
		return Done
	case "canceled", "cancelled", "cancel", "abandoned", "dropped", "deleted",
		"won't_do", "wont_do", "wont", "rejected", "obsolete":
		return Canceled
	case "deferred", "postponed", "migrated", "snoozed", "later":
		return Deferred
	default:
		return Unknown
	}
}

// FromNumber maps the common 0/1/2 provider convention without pretending
// it is universal; callers can override it with an explicit StatusMap.
func FromNumber(n float64) Status {
	switch int(n) {
	case 0:
		return Todo
	case 1:
		return InProgress
	case 2:
		return Done
	case 3:
		return Canceled
	default:
		return Unknown
	}
}

// Dedupe merges task lists by Key. The first occurrence wins; later copies
// only fill missing fields.
func Dedupe(lists ...[]Task) []Task {
	byKey := make(map[string]int)
	var out []Task
	for _, list := range lists {
		for _, t := range list {
			key := t.Key()
			if i, ok := byKey[key]; ok {
				if out[i].Title == "" {
					out[i].Title = t.Title
				}
				if out[i].Status == Unknown && t.Status != Unknown {
					out[i].Status = t.Status
				}
				if out[i].Due == "" {
					out[i].Due = t.Due
				}
				if out[i].Project == "" {
					out[i].Project = t.Project
				}
				if out[i].URL == "" {
					out[i].URL = t.URL
				}
				continue
			}
			byKey[key] = len(out)
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Due != out[j].Due {
			if out[i].Due == "" {
				return false
			}
			if out[j].Due == "" {
				return true
			}
			return out[i].Due < out[j].Due
		}
		return normalizeTitle(out[i].Title) < normalizeTitle(out[j].Title)
	})
	return out
}
