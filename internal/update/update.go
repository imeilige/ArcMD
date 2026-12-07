// Package update holds ArcMD's built-in release notes. It does not check for
// or install online updates.
package update

import "strings"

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
