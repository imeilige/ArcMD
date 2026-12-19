package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"文档标签": "Document tabs", "关闭标签": "Close tab", "固定标签": "Pin tab", "取消固定标签": "Unpin tab",
	})
	mergeTranslations(zhHant, map[string]string{
		"文档标签": "文件分頁", "关闭标签": "關閉分頁", "固定标签": "固定分頁", "取消固定标签": "取消固定分頁",
	})
}
