package tasks

import (
	"strings"
	"unicode/utf8"
)

// Checkbox is a Markdown task line understood without importing the document
// model, so unknown checkbox states survive a rollover verbatim.
type Checkbox struct {
	Status Status
	Raw    rune
	Text   string
	Indent int
}

// ParseCheckboxLine parses a Markdown list task. It accepts indentation and
// blockquote markers, and returns the original status rune for custom states.
func ParseCheckboxLine(line string) (Checkbox, bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	indent := i
	for i < len(line) && line[i] == '>' {
		i++
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	if i >= len(line) {
		return Checkbox{}, false
	}
	switch line[i] {
	case '-', '*', '+':
		i++
	default:
		if line[i] < '0' || line[i] > '9' {
			return Checkbox{}, false
		}
		for i < len(line) && line[i] >= '0' && line[i] <= '9' {
			i++
		}
		if i >= len(line) || (line[i] != '.' && line[i] != ')') {
			return Checkbox{}, false
		}
		i++
	}
	if i >= len(line) || (line[i] != ' ' && line[i] != '\t') {
		return Checkbox{}, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i+2 >= len(line) || line[i] != '[' || line[i+2] != ']' {
		return Checkbox{}, false
	}
	r, w := utf8.DecodeRuneInString(line[i+1:])
	if r == utf8.RuneError || w != 1 || r == ']' {
		return Checkbox{}, false
	}
	after := i + 3
	if after < len(line) && line[after] != ' ' && line[after] != '\t' {
		return Checkbox{}, false
	}
	return Checkbox{
		Status: StatusFromCheckbox(r),
		Raw:    r,
		Text:   strings.TrimSpace(line[after:]),
		Indent: indent,
	}, true
}

// RolloverStats summarizes a Markdown rollover.
type RolloverStats struct {
	Kept     int
	Dropped  int
	Archived int
	Reviewed int
}

// RolloverMarkdown copies a previous daily note into the next one, applying
// a policy to task lines. Non-task content, frontmatter, code fences and
// custom checkbox characters are preserved. Archived lines are collected
// under a collapsed details block at the end.
func RolloverMarkdown(source string, policy Policy) (string, RolloverStats) {
	var stats RolloverStats
	if source == "" {
		return "", stats
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	fence := ""
	frontmatter := false
	frontmatterEnd := -1
	detailsDepth := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
				frontmatterEnd = i
				break
			}
		}
	}
	var kept, archived []string
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && strings.TrimSpace(line) == "---" && frontmatterEnd >= 0 {
			frontmatter = true
		}
		if frontmatter {
			kept = append(kept, line)
			if i == frontmatterEnd {
				frontmatter = false
			}
			continue
		}
		if f := markdownFence(trimmed); f != "" {
			if fence == "" {
				fence = f
			} else if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, string(fence[0])) == "" {
				fence = ""
			}
			kept = append(kept, line)
			continue
		}
		if fence != "" {
			kept = append(kept, line)
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "<details") {
			detailsDepth++
			kept = append(kept, line)
			continue
		}
		if strings.Contains(lower, "</details>") {
			if detailsDepth > 0 {
				detailsDepth--
			}
			kept = append(kept, line)
			continue
		}
		if detailsDepth > 0 {
			kept = append(kept, line)
			continue
		}
		box, ok := ParseCheckboxLine(line)
		if !ok {
			kept = append(kept, line)
			continue
		}
		switch policy.Action(box.Status) {
		case Drop:
			stats.Dropped++
		case Archive:
			stats.Archived++
			archived = append(archived, line)
		case Review:
			stats.Reviewed++
			kept = append(kept, line)
		default:
			stats.Kept++
			kept = append(kept, line)
		}
	}
	out := strings.Join(kept, "\n")
	if len(archived) > 0 {
		out = strings.TrimRight(out, "\n")
		if out != "" {
			out += "\n\n"
		}
		out += "<details>\n<summary>归档任务</summary>\n\n" +
			strings.Join(archived, "\n") + "\n\n</details>\n"
	}
	return out, stats
}

func markdownFence(trimmed string) string {
	switch {
	case strings.HasPrefix(trimmed, "```"):
		return "```"
	case strings.HasPrefix(trimmed, "~~~"):
		return "~~~"
	case trimmed == "$$":
		return "$$"
	default:
		return ""
	}
}

// RenderCheckboxLine writes a task with its canonical or preserved raw status.
func RenderCheckboxLine(t Task, indent int, marker string) string {
	if marker == "" {
		marker = "-"
	}
	r := CheckboxForStatus(t.Status)
	if t.RawStatus != "" {
		if rr, size := utf8.DecodeRuneInString(t.RawStatus); size == len(t.RawStatus) && rr != utf8.RuneError {
			r = rr
		}
	}
	return strings.Repeat(" ", max(0, indent)) + marker + " [" + string(r) + "] " + t.Title
}
