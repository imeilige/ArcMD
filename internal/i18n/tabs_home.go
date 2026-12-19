package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"主页":        "Home",
		"打开主页":      "Open Home",
		"在新标签中打开主页": "Open Home in New Tab",
	})
	mergeTranslations(zhHant, map[string]string{
		"主页":        "首頁",
		"打开主页":      "開啟首頁",
		"在新标签中打开主页": "在新分頁中開啟首頁",
	})
}
