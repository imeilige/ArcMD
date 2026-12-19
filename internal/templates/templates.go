// Package templates keeps a space's document templates and makes daily
// notes. Templates are Markdown documents in the space's hidden
// .arcmd/templates folder (legacy .arcmd templates are also read); making a
// document from one gives every block a fresh ID and fills in the
// placeholders {{date}}, {{time}}, {{weekday}} and {{title}}. It does not
// depend on the UI.
package templates

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// Dir is the folder of a space's templates, relative to its root.
const Dir = ".arcmd/templates"

// DailyDir is the folder daily notes go in, and DailyTemplate the name of
// the template a daily note starts from when the space has one.
const (
	DailyDir      = "日记"
	DailyTemplate = "日记"
)

// DailyDirHant is the daily notes' folder for an interface shown in
// Traditional Chinese.
const DailyDirHant = "日記"

// IsDailyTemplate reports whether a template named name is the one daily
// notes start from, whatever language the interface showed when it was
// made: 日记, 日記 or Daily.
func IsDailyTemplate(name string) bool {
	for _, n := range []string{DailyTemplate, DailyDirHant, "Daily"} {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	return false
}

// FindDaily prefers the template named for the current language, then
// accepts a daily template created in another language.
func FindDaily(list []Template) (Template, bool) {
	if t, ok := Find(list, Folder()); ok {
		return t, true
	}
	for _, t := range list {
		if IsDailyTemplate(t.Name) {
			return t, true
		}
	}
	return Template{}, false
}

// DefaultDatePattern names a daily note unless the user picks another.
const DefaultDatePattern = "YYYY-MM-DD"

// DefaultTitlePattern is the daily note's heading unless the user picks
// another: the same Chinese date as before, or its English form.
func DefaultTitlePattern() string {
	if English {
		return "dddd, MMMM D, YYYY"
	}
	return "YYYY年M月D日 dddd"
}

// DatePatterns are the date formats the settings offer beside a custom one.
// A slash makes folders, as YYYY/YYYY-MM-DD keeps a year's notes together.
var DatePatterns = []string{
	"YYYY-MM-DD",
	"YYYY.MM.DD",
	"YYYY/MM/DD",
	"YYYYMMDD",
	"YYYY/YYYY-MM-DD",
}

// Template is one template: its name (the file's, without .arcmd) and
// where it is in the space.
type Template struct {
	Name, Path string
}

// List returns the templates of the space at root, by name. A space
// without templates has none, which is not an error.
func List(root string) ([]Template, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(Dir)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Template
	seen := map[string]int{}
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(path.Ext(name))
		if e.IsDir() || strings.HasPrefix(name, ".") || (ext != ".md" && ext != ".arcmd") {
			continue
		}
		base := strings.TrimSuffix(name, path.Ext(name))
		key := strings.ToLower(base)
		item := Template{Name: base, Path: path.Join(Dir, name)}
		if idx, exists := seen[key]; exists {
			if ext == ".md" {
				out[idx] = item
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Find returns the template called name, if the space has one.
func Find(list []Template, name string) (Template, bool) {
	for _, t := range list {
		if strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return Template{}, false
}

var weekdays = []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
var shortWeekdays = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
var monthNames = []string{"一月", "二月", "三月", "四月", "五月", "六月", "七月", "八月", "九月", "十月", "十一月", "十二月"}
var shortMonths = []string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}

// Weekday names the day of now in Chinese.
func Weekday(now time.Time) string { return weekdays[now.Weekday()] }

func fullWeekday(now time.Time) string {
	if English {
		return now.Format("Monday")
	}
	return weekdays[now.Weekday()]
}

func shortWeekday(now time.Time) string {
	if English {
		return now.Format("Mon")
	}
	return shortWeekdays[now.Weekday()]
}

func fullMonth(now time.Time) string {
	if English {
		return now.Format("January")
	}
	return monthNames[int(now.Month())-1]
}

func shortMonth(now time.Time) string {
	if English {
		return now.Format("Jan")
	}
	return shortMonths[int(now.Month())-1]
}

type dateToken struct {
	key   string
	value func(time.Time) string
}

var dateTokens = []dateToken{
	{"YYYY", func(t time.Time) string { return t.Format("2006") }},
	{"MMMM", func(t time.Time) string { return fullMonth(t) }},
	{"dddd", func(t time.Time) string { return fullWeekday(t) }},
	{"MMM", func(t time.Time) string { return shortMonth(t) }},
	{"ddd", func(t time.Time) string { return shortWeekday(t) }},
	{"YY", func(t time.Time) string { return t.Format("06") }},
	{"MM", func(t time.Time) string { return t.Format("01") }},
	{"DD", func(t time.Time) string { return t.Format("02") }},
	{"HH", func(t time.Time) string { return t.Format("15") }},
	{"mm", func(t time.Time) string { return t.Format("04") }},
	{"ss", func(t time.Time) string { return t.Format("05") }},
	{"M", func(t time.Time) string { return t.Format("1") }},
	{"D", func(t time.Time) string { return t.Format("2") }},
	{"H", func(t time.Time) string { return t.Format("15") }},
	{"s", func(t time.Time) string { return t.Format("5") }},
}

// FormatDate fills a daily note pattern: YYYY, YY, MMMM, MMM, MM, M, DD,
// D, dddd, ddd, HH, H, mm and ss. Other text, as 年 and 月, is kept.
func FormatDate(pattern string, now time.Time) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		pattern = DefaultDatePattern
	}
	var b strings.Builder
	for i := 0; i < len(pattern); {
		if pattern[i] < utf8.RuneSelf {
			matched := false
			for _, tok := range dateTokens {
				if strings.HasPrefix(pattern[i:], tok.key) {
					b.WriteString(tok.value(now))
					i += len(tok.key)
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(pattern[i:])
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

func safePathSegment(seg string) string {
	seg = strings.TrimSpace(seg)
	if seg == ".." {
		return seg
	}
	seg = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || strings.ContainsRune(`<>:"|?*`, r):
			return '-'
		case unicode.IsSpace(r):
			return r
		default:
			return r
		}
	}, seg)
	return strings.TrimRight(seg, " .")
}

// cleanDailyDir cleans a folder relative to a space root; "." and "/" name
// the root, and an empty folder keeps the language's default Daily folder.
func cleanDailyDir(dir string) string {
	dir = strings.TrimSpace(strings.ReplaceAll(dir, `\`, "/"))
	if dir == "" {
		return Folder()
	}
	if dir == "." || dir == "/" {
		return ""
	}
	var parts []string
	for _, seg := range strings.Split(dir, "/") {
		seg = safePathSegment(seg)
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return Folder()
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "/")
}

// CleanDailyDir is cleanDailyDir for the settings' preview: the default
// folder for an empty setting, and "" for the space root.
func CleanDailyDir(dir string) string { return cleanDailyDir(dir) }

// dailyFileName formats the name of a daily note and keeps a custom
// pattern's slashes as folders; patterns that try to leave the space fall
// back to the standard date.
func dailyFileName(pattern string, now time.Time) string {
	raw := strings.ReplaceAll(FormatDate(pattern, now), `\`, "/")
	var parts []string
	for _, seg := range strings.Split(raw, "/") {
		seg = safePathSegment(seg)
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return now.Format("2006-01-02")
		}
		parts = append(parts, seg)
	}
	if len(parts) == 0 {
		return now.Format("2006-01-02")
	}
	name := strings.Join(parts, "/")
	if ext := path.Ext(name); strings.EqualFold(ext, ".md") {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

// DailyPathFor is where a daily note goes: dir relative to the space root
// (empty for the language's Daily folder, "." or "/" for the root) and the
// date pattern naming it.
func DailyPathFor(dir, pattern string, now time.Time) string {
	return path.Join(cleanDailyDir(dir), dailyFileName(pattern, now)+".md")
}

// Fill replaces the placeholders in text: {{date}} as 2006-01-02,
// {{time}} as 15:04, {{weekday}} and {{title}}.
func Fill(text string, now time.Time, title string) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	return strings.NewReplacer(
		"{{date}}", now.Format("2006-01-02"),
		"{{time}}", now.Format("15:04"),
		"{{weekday}}", Weekday(now),
		"{{title}}", title,
	).Replace(text)
}

// Instantiate makes a new document from a template: a copy with fresh
// IDs, its placeholders filled in, and no history of where it came from.
func Instantiate(tmpl *document.Document, now time.Time, title string) *document.Document {
	doc := tmpl.Clone()
	doc.ImportSource = ""
	doc.Frontmatter = Fill(doc.Frontmatter, now, title)
	doc.Version = document.CurrentVersion
	var walk func([]*document.Block)
	walk = func(blocks []*document.Block) {
		for _, b := range blocks {
			b.ID = document.NewID()
			document.MapBlockRunText(b, nil, func(s string) string { return Fill(s, now, title) })
			walk(b.Children)
		}
	}
	walk(doc.Blocks)
	if len(doc.Blocks) == 0 {
		doc.Blocks = []*document.Block{document.NewBlock("paragraph", "")}
	}
	return doc
}

// DailyName is the file name, without extension, of the daily note of now.
func DailyName(now time.Time) string { return now.Format("2006-01-02") }

// DailyPath is where the daily note of now goes in a space.
func DailyPath(now time.Time) string { return DailyPathFor("", DefaultDatePattern, now) }

// English names the daily notes' folder and titles in English, for an
// interface shown in English: the folder Daily, titles as Thursday,
// November 12, 2026.
var English = false

// Traditional names the daily notes' folder 日記, for an interface shown
// in Traditional Chinese. English wins when both are set.
var Traditional = false

// Folder is the daily notes' folder in the language shown.
func Folder() string {
	switch {
	case English:
		return "Daily"
	case Traditional:
		return DailyDirHant
	}
	return DailyDir
}

// PathFor is where the daily note of now goes, in the language shown.
func PathFor(now time.Time) string { return DailyPathFor("", DefaultDatePattern, now) }

// DailyTitle is the title of the daily note of now, as 2026年11月12日 星期四.
func DailyTitle(now time.Time) string {
	if English {
		return now.Format("Monday, January 2, 2006")
	}
	return now.Format("2006年1月2日") + " " + Weekday(now)
}

// Daily makes the daily note of now, from tmpl when the space has a daily
// template (nil for none). Its title is the day's, unless the template
// gives a title of its own.
func Daily(tmpl *document.Document, now time.Time) *document.Document {
	return DailyTitled(tmpl, now, DailyTitle(now))
}

// DailyTitled makes the daily note of now with the title the user's title
// pattern gives, from tmpl when the space has a daily template.
func DailyTitled(tmpl *document.Document, now time.Time, title string) *document.Document {
	if title == "" {
		title = DailyTitle(now)
	}
	if tmpl != nil {
		doc := Instantiate(tmpl, now, title)
		if first := doc.Blocks[0]; first.Kind == "heading" && first.Text() == "" {
			first.Runs = []document.Run{{Text: title}}
		}
		return doc
	}
	doc := document.New()
	head := document.NewBlock("heading", title)
	head.Level = 1
	doc.Blocks = []*document.Block{head, document.NewBlock("paragraph", "")}
	return doc
}
