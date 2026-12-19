// Package update reads ArcMD's CHANGELOG for the read-only release notes.
// ArcMD does not update itself; new versions come from GitHub Releases.
package update

import (
	"regexp"
	"strings"
)

// Repository is where releases are published.
const Repository = "https://github.com/Ciao1019/ArcMD"

// ReleaseURL is the page of a release on GitHub, or of the latest one when
// version is empty.
func ReleaseURL(version string) string {
	if version == "" {
		return Repository + "/releases/latest"
	}
	return Repository + "/releases/tag/v" + strings.TrimPrefix(version, "v")
}

var (
	notesLink        = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	notesMarks       = regexp.MustCompile("\\*\\*|__|`")
	notesBullet      = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)
	notesBare        = regexp.MustCompile(`https?://\S+`)
	notesComment     = regexp.MustCompile(`<!--[\s\S]*?-->`)
	notesQuote       = regexp.MustCompile(`^\s*>\s?`)
	notesAlertHeader = regexp.MustCompile(`(?i)^\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$`)
	notesHTMLTag     = regexp.MustCompile(`<[^>]+>`)
)

// ReleaseMeta holds optional ArcMD page chrome metadata declared at the top of
// a CHANGELOG.md version section via an HTML comment:
//
//	<!-- arcmd-release: icon=🌅 cover=gradient:dawn -->
type ReleaseMeta struct {
	Icon  string
	Cover string
}

var validReleaseCovers = map[string]bool{
	"gradient:dawn":   true,
	"gradient:sea":    true,
	"gradient:forest": true,
	"gradient:dusk":   true,
	"gradient:sand":   true,
	"gradient:ink":    true,
}

// ExtractReleaseMeta parses an optional leading <!-- arcmd-release: ... -->
// directive from notes, returning resolved page chrome defaults alongside the
// remaining Markdown body.
func ExtractReleaseMeta(notes string) (ReleaseMeta, string) {
	meta := ReleaseMeta{Icon: "✨", Cover: "gradient:dawn"}
	norm := strings.ReplaceAll(notes, "\r\n", "\n")
	trimmed := strings.TrimLeft(norm, " \t\n")
	if trimmed == "" {
		return meta, ""
	}
	first, rest, hasRest := strings.Cut(trimmed, "\n")
	line := strings.TrimSpace(first)
	if strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "<!--"), "-->"))
		if body, ok := strings.CutPrefix(inner, "arcmd-release:"); ok {
			for _, tok := range strings.Fields(body) {
				k, v, ok := strings.Cut(tok, "=")
				if !ok {
					continue
				}
				v = strings.Trim(v, `"'`)
				switch k {
				case "icon":
					if v != "" {
						meta.Icon = v
					}
				case "cover":
					if validReleaseCovers[v] {
						meta.Cover = v
					}
				}
			}
			if !hasRest {
				return meta, ""
			}
			return meta, strings.TrimSpace(rest)
		}
	}
	return meta, strings.TrimSpace(norm)
}

// Lines turns release notes in Markdown into plain lines for the update
// window: headings as they are, list items with a bullet, links as their
// text, emphasis/code/HTML tags dropped, and runs of blank lines as one.
func Lines(notes string) []string {
	var out []string
	blank := true
	cleaned := notesComment.ReplaceAllString(strings.ReplaceAll(notes, "\r\n", "\n"), "")
	for _, line := range strings.Split(cleaned, "\n") {
		line = strings.TrimRight(line, " \t")
		if notesQuote.MatchString(line) {
			line = notesQuote.ReplaceAllString(line, "")
			if notesAlertHeader.MatchString(line) {
				continue
			}
		}
		line = notesHTMLTag.ReplaceAllString(line, "")
		if strings.TrimSpace(line) == "" {
			if !blank {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "#"):
			line = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		case notesBullet.MatchString(line):
			line = "• " + notesBullet.ReplaceAllString(line, "")
		default:
			line = trimmed
		}
		line = notesLink.ReplaceAllString(line, "$1")
		line = notesMarks.ReplaceAllString(line, "")
		line = strings.TrimSpace(notesBare.ReplaceAllStringFunc(line, func(u string) string {
			// GitHub's generated notes end items with the pull request's
			// address: its number reads better.
			if i := strings.LastIndex(u, "/pull/"); i >= 0 {
				return "#" + u[i+len("/pull/"):]
			}
			return u
		}))
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// ReleaseNotes returns the Markdown body for version from CHANGELOG.md,
// matching "## <version>" up to the next "## " heading (or EOF).
func ReleaseNotes(changelog, version string) string {
	want := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if want == "" {
		return ""
	}
	norm := strings.ReplaceAll(changelog, "\r\n", "\n")
	var body []string
	found := false
	for _, line := range strings.Split(norm, "\n") {
		if !found {
			if strings.TrimRight(line, " \t") == "## "+want {
				found = true
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		body = append(body, line)
	}
	if !found {
		return ""
	}
	return strings.TrimSpace(strings.Join(body, "\n"))
}
