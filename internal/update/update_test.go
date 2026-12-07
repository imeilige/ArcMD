package update

import "testing"

func TestReleaseURL(t *testing.T) {
	if got := ReleaseURL(""); got != Repository+"/releases/latest" {
		t.Fatalf("latest release URL = %q", got)
	}
	if got := ReleaseURL("v1.6.1"); got != Repository+"/releases/tag/v1.6.1" {
		t.Fatalf("version release URL = %q", got)
	}
}

func TestReleaseNotes(t *testing.T) {
	changelog := "# Changelog\n\n## 1.6.1\n\n- New\n- Fixed\n\n## 1.6.0\n\n- Old\n"
	if got := ReleaseNotes(changelog, "v1.6.1"); got != "- New\n- Fixed" {
		t.Fatalf("release notes = %q", got)
	}
	if got := ReleaseNotes(changelog, "9.9.9"); got != "" {
		t.Fatalf("missing release notes = %q", got)
	}
}

func TestExtractReleaseMeta(t *testing.T) {
	meta, body := ExtractReleaseMeta("<!-- arcmd-release: icon=🧠 cover=gradient:sea -->\n\n## Notes")
	if meta.Icon != "🧠" || meta.Cover != "gradient:sea" || body != "## Notes" {
		t.Fatalf("meta=%+v body=%q", meta, body)
	}
}
