package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"搜索索引": "Search indexing",
		"大文件夹或压缩包可以只索引文件名；正文、双链和标签不会加入全文索引。": "Large folders or archives can index filenames only; body text, links and tags stay out of full-text search.",
		"添加文件夹…":       "Add folder…",
		"选择仅索引文件名的文件夹": "Choose a filename-only folder",
		"后缀，例如 .pdf":   "Extension, e.g. .pdf",
		"添加":           "Add",
		"移除":           "Remove",
		"规则改变后索引会在后台重建。": "The index rebuilds in the background after rules change.",
	})
	mergeTranslations(zhHant, map[string]string{
		"搜索索引": "搜尋索引",
		"大文件夹或压缩包可以只索引文件名；正文、双链和标签不会加入全文索引。": "大型資料夾或壓縮檔可以只索引檔名；正文、雙鏈和標籤不會加入全文索引。",
		"添加文件夹…":       "加入資料夾…",
		"选择仅索引文件名的文件夹": "選擇僅索引檔名的資料夾",
		"后缀，例如 .pdf":   "副檔名，例如 .pdf",
		"添加":           "加入",
		"移除":           "移除",
		"规则改变后索引会在后台重建。": "規則變更後會在背景重建索引。",
	})
}
