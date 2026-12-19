// Package i18n says ArcMD's interface in the language the reader picked:
// the interface is written in Simplified Chinese, and T looks each message
// up in the language shown, falling back to the Simplified Chinese where a
// translation is missing. It does not depend on the UI, so every package
// can use it.
package i18n

import (
	"runtime"
	"strings"
	"sync/atomic"
)

// Languages are the languages the interface is written in, by BCP 47 tag.
var Languages = []string{"zh-Hans", "zh-Hant", "en"}

// current is the language shown, "zh-Hans", "zh-Hant" or "en".
var current atomic.Value

func init() { current.Store("zh-Hans") }

// mergeTranslations adds extra's entries to dst without replacing ones the
// main table already has, so feature files can keep their own translations.
func mergeTranslations(dst, extra map[string]string) {
	for k, v := range extra {
		if _, ok := dst[k]; ok {
			continue
		}
		dst[k] = v
	}
}

// SetLanguage shows the interface in tag: English for any "en" tag,
// Traditional Chinese for a Traditional Chinese tag, Simplified Chinese
// otherwise.
func SetLanguage(tag string) {
	switch {
	case strings.HasPrefix(strings.ToLower(tag), "en"):
		current.Store("en")
	case traditional(tag):
		current.Store("zh-Hant")
	default:
		current.Store("zh-Hans")
	}
}

// traditional reports whether the Chinese tag is written in Traditional
// characters: an explicit Hant script, or with no script a region that
// writes Traditional (Taiwan, Hong Kong, Macau). The script wins over the
// region, so zh-Hans-HK is Simplified.
func traditional(tag string) bool {
	parts := strings.FieldsFunc(strings.ToLower(tag), func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 0 || parts[0] != "zh" {
		return false
	}
	for _, p := range parts[1:] {
		switch p {
		case "hant":
			return true
		case "hans":
			return false
		}
	}
	for _, p := range parts[1:] {
		switch p {
		case "tw", "hk", "mo":
			return true
		}
	}
	return false
}

// Language is the language shown.
func Language() string { return current.Load().(string) }

// English reports whether the interface shows English.
func English() bool { return Language() == "en" }

// Traditional reports whether the interface shows Traditional Chinese.
func Traditional() bool { return Language() == "zh-Hant" }

// T says the message zh, written in Simplified Chinese, in the language
// shown.
func T(zh string) string {
	var table map[string]string
	switch Language() {
	case "en":
		table = en
	case "zh-Hant":
		table = zhHant
	default:
		return zh
	}
	if s, ok := table[zh]; ok {
		return s
	}
	return zh
}

// Pick chooses the system's language among those the interface is written
// in: the first preferred one that is Chinese or English, else English.
func Pick(preferred []string) string {
	for _, p := range preferred {
		low := strings.ToLower(p)
		switch {
		case strings.HasPrefix(low, "zh"):
			if traditional(p) {
				return "zh-Hant"
			}
			return "zh-Hans"
		case strings.HasPrefix(low, "en"):
			return "en"
		}
	}
	return "en"
}

// RevealInFileManager returns the platform-appropriate label for revealing a
// file or folder in the system file manager.
func RevealInFileManager() string {
	switch runtime.GOOS {
	case "darwin":
		return T("在访达中显示")
	case "windows":
		return T("在资源管理器中显示")
	default:
		return T("在文件管理器中显示")
	}
}

// RevealInFileManagerPrefix returns the platform-appropriate label prefix
// before a named item (for example in accessibility labels).
func RevealInFileManagerPrefix() string {
	switch runtime.GOOS {
	case "darwin":
		return T("在访达中显示 ")
	case "windows":
		return T("在资源管理器中显示 ")
	default:
		return T("在文件管理器中显示 ")
	}
}

// RevealDocumentInFileManager returns the platform-appropriate label for
// revealing the active document in the system file manager.
func RevealDocumentInFileManager() string {
	switch runtime.GOOS {
	case "darwin":
		return T("在访达中显示文档")
	case "windows":
		return T("在资源管理器中显示文档")
	default:
		return T("在文件管理器中显示文档")
	}
}
