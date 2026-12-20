package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"文档标签": "Document tabs", "关闭标签": "Close tab", "固定标签": "Pin tab", "取消固定标签": "Unpin tab",
		"关闭其他标签":        "Close other tabs",
		"关闭右侧标签":        "Close tabs to the right",
		"关闭所有未固定标签":     "Close all unpinned tabs",
		"关闭其他标签（含固定标签）": "Close other tabs (including pinned)",
		"关闭所有标签（含固定标签）": "Close all tabs (including pinned)",
		"新建标签":          "New tab", "新建主页标签": "New home tab",
	})
	mergeTranslations(zhHant, map[string]string{
		"文档标签": "文件分頁", "关闭标签": "關閉分頁", "固定标签": "固定分頁", "取消固定标签": "取消固定分頁",
		"关闭其他标签":        "關閉其他分頁",
		"关闭右侧标签":        "關閉右側分頁",
		"关闭所有未固定标签":     "關閉所有未固定分頁",
		"关闭其他标签（含固定标签）": "關閉其他分頁（含固定分頁）",
		"关闭所有标签（含固定标签）": "關閉所有分頁（含固定分頁）",
		"新建标签":          "新增分頁", "新建主页标签": "新增主頁分頁",
	})
}
