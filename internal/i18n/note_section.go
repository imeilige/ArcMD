package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"折叠嵌入章节": "折叠嵌入章节",
		"展开嵌入章节": "展开嵌入章节",
		"复制引用内容": "复制引用内容",
	})
	mergeTranslations(zhHant, map[string]string{
		"折叠嵌入章节": "折疊嵌入章節",
		"展开嵌入章节": "展開嵌入章節",
		"复制引用内容": "複製引用內容",
	})
}
