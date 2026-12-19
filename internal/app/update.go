package app

// The read-only release notes window and the community/sponsor cards.
// ArcMD does not update itself: new versions come from GitHub Releases.

import (
	"fmt"
	"strings"

	arcmd "github.com/Ciao1019/ArcMD"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/update"
	"github.com/egoist/mygo"
)

// updateState is the release-notes and community card state.
type updateState struct {
	communityOpen   bool
	sponsorOpen     bool
	whatsNewOpen    bool
	whatsNewVersion string
	whatsNewEd      *editor.Editor
	// openURL opens a page in the browser; tests replace it.
	openURL func(url string)
}

// openUpdatePage opens a page about ArcMD's releases in the browser.
func (a *App) openUpdatePage(url string) {
	if a.updates.openURL != nil {
		a.updates.openURL(url)
		return
	}
	mygo.Shell.OpenExternal(url)
}

// openCommunityGroup opens the community QR code dialog.
func (a *App) openCommunityGroup() {
	defer a.modelChanged()
	a.updates.communityOpen = true
}

// openSponsor opens the WeChat appreciation QR code dialog from Settings → About.
func (a *App) openSponsor() {
	defer a.modelChanged()
	a.updates.sponsorOpen = true
}

// openWhatsNew opens the built-in read-only changelog document for version
// (defaulting to the running Version) in the main document card.
func (a *App) openWhatsNew(version string) {
	defer a.modelChanged()
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" {
		v = Version
	}
	a.settingsOpen = false
	a.library.open = false
	u := &a.updates
	if u.whatsNewOpen && u.whatsNewVersion == v && u.whatsNewEd != nil {
		u.whatsNewEd.ReadOnly = true
		u.whatsNewEd.Focus()
		return
	}
	notes := update.ReleaseNotes(arcmd.Changelog, v)
	meta, body := update.ExtractReleaseMeta(notes)
	header := fmt.Sprintf("---\nicon: %q\ncover: %q\n---\n\n# ArcMD %s %s\n\n", meta.Icon, meta.Cover, v, i18n.T("更新日志"))
	var md string
	if body != "" {
		md = header + body + "\n"
	} else {
		md = header + fmt.Sprintf("%s [%s](%s)\n", i18n.T("暂无该版本的内置更新日志。"), i18n.T("在 GitHub 查看"), update.ReleaseURL(v))
	}
	ed := editor.New(md)
	ed.ReadOnly = true
	ed.Focus()
	u.whatsNewVersion = v
	u.whatsNewEd = ed
	u.whatsNewOpen = true
}

func (a *App) closeWhatsNew() {
	defer a.modelChanged()
	u := &a.updates
	u.whatsNewOpen = false
	u.whatsNewVersion = ""
	u.whatsNewEd = nil
}

func (a *App) whatsNewTitle() string {
	ver := a.updates.whatsNewVersion
	if ver == "" {
		ver = Version
	}
	return "ArcMD " + ver + " " + i18n.T("更新日志")
}
