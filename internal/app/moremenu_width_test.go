package app

import (
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// TestMoreMenuSubmenuFitsItsLabels checks that a submenu is wide enough for
// the rows it holds: the width a row leaves its label must be at least what
// the label takes drawn whole, so no label is cut to an ellipsis. The width
// is the panel's own, taken from what it renders, so this holds whatever
// font the reader's system draws the labels in, and in either language.
//
// It covers the import and the export submenus in both languages; the
// row only a database shows is covered by
// TestMoreMenuDatabaseSubmenuFitsItsLabels.
func TestMoreMenuSubmenuFitsItsLabels(t *testing.T) {
	for _, tc := range []struct {
		name     string
		language string
	}{
		{"en", "en"},
		{"zh-Hans", "zh-Hans"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prevLang := i18n.Language()
			defer i18n.SetLanguage(prevLang)
			a, tt, measure := newMoreMenuTestApp(t)
			tt.SetSize(1400, 800)
			a.prefs.Language = tc.language
			a.applyLanguage()
			tt.SetLocale(tc.language)
			settle(tt)

			// A plain document: the import submenu lists the Notion imports,
			// the export submenu its rows for a page.
			if err := tt.Click(i18n.T("更多")); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			checkSubmenuLabels(t, tt, measure, i18n.T("导入数据"), []string{
				i18n.T("导入文件夹…"),
				i18n.T("打开文件夹作为空间…"),
				i18n.T("从 CSV 导入数据库…"),
				i18n.T("从 Notion 导出导入 (ZIP)…"),
				i18n.T("从 Notion 导出导入 (文件夹)…"),
			})
			checkSubmenuLabels(t, tt, measure, i18n.T("导出"), []string{
				i18n.T("导出 PDF"),
				i18n.T("导出 Word (.docx)"),
				i18n.T("导出 Markdown 文件"),
			})
		})
	}
}

// TestMoreMenuDatabaseSubmenuFitsItsLabels covers the import row only a
// database document shows, "Import CSV into This Database…", which the
// import submenu adds in place of the CSV import for a page.
func TestMoreMenuDatabaseSubmenuFitsItsLabels(t *testing.T) {
	prevLang := i18n.Language()
	defer i18n.SetLanguage(prevLang)
	a, tt, measure := newMoreMenuTestApp(t)
	tt.SetSize(1400, 800)
	tt.SetLocale("en")
	_, dbRel := seedAppDatabase(t, a, "Roadmap")
	a.refreshTree()
	a.open(dbRel)
	tt.Frame()
	if !a.doc.isDatabase() {
		t.Fatal("expected a database document")
	}
	a.prefs.Language = "en"
	a.applyLanguage()
	settle(tt)

	if err := tt.Click(i18n.T("更多")); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	checkSubmenuLabels(t, tt, measure, i18n.T("导入数据"), []string{
		i18n.T("向当前数据库导入 CSV…"),
		i18n.T("从 Notion 导出导入 (文件夹)…"),
	})
}

// checkSubmenuLabels opens the submenu whose row is labeled trigger, and
// checks that each row leaves enough width for its label drawn whole.
// A label is measured while the frame is built, the only time its Context
// can measure text.
func checkSubmenuLabels(t *testing.T, tt *ui.Tester, measure func([]string) map[string]float32, trigger string, labels []string) {
	t.Helper()
	row, ok := tt.Find(trigger)
	if !ok {
		t.Fatalf("missing the %q row", trigger)
	}
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	settle(tt)
	settle(tt)

	widths := measure(labels)

	// tt.Find matches the submenu row itself (its outer Label), whose width
	// is already inside the panel's padding and border. Inside the row,
	// horizontal padding (9 each side), the icon (14.5), and the gap after
	// the icon (9) sit around the label.
	const rowInset = 2*9 + 14.5 + 9
	for _, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q in the submenu", label)
		}
		measured, ok := widths[label]
		if !ok {
			t.Fatalf("%q was not measured while the frame was built", label)
		}
		if held := r.W - rowInset; held+0.01 < measured {
			t.Fatalf("%q is cut: the submenu row holds %.1f DIP for a label, the label takes %.1f", label, held, measured)
		}
	}
	tt.Move(0, 0)
	settle(tt)
}

// newMoreMenuTestApp is newTestApp with a helper that measures label widths
// during a live View build, which is the only time a Context measures text.
func newMoreMenuTestApp(t testing.TB) (*App, *ui.Tester, func([]string) map[string]float32) {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Config{ConfigDir: filepath.Join(dir, "config"), DocumentsDir: filepath.Join(dir, "docs")})
	if err != nil {
		t.Fatal(err)
	}
	a.tour = tour{}
	a.tourSeen()
	a.qa.listModels = func(agent.Settings) ([]string, error) { return nil, errors.New("offline") }
	a.pluginsUI.sync = true
	a.pluginsUI.httpClient = &http.Client{Transport: offlineTransport{}}
	t.Cleanup(a.closePlugins)

	var onFrame func(*ui.Context)
	tt := ui.NewTester(func(c *ui.Context) {
		if onFrame != nil {
			onFrame(c)
		}
		a.View(c)
	}, 1200, 760)
	tt.SetLocale("zh-Hans")
	tt.SetTitleBar(ui.TitleBar{Height: 46, Left: 78})

	measure := func(labels []string) map[string]float32 {
		widths := make(map[string]float32, len(labels))
		onFrame = func(c *ui.Context) {
			for _, label := range labels {
				if w, _ := c.MeasureText(0, ui.Span{Text: label, Font: "system-ui", Size: 13}); w > 0 {
					widths[label] = w
				}
			}
		}
		tt.Frame()
		onFrame = nil
		return widths
	}
	return a, tt, measure
}
