package i18n

func init() {
	mergeTranslations(en, map[string]string{
		"在侧边栏中显示":   "Show in the sidebar",
		"在侧边栏中显示空间": "Show the space in the sidebar",
	})
	mergeTranslations(zhHant, map[string]string{
		"在侧边栏中显示":   "在側邊欄中顯示",
		"在侧边栏中显示空间": "在側邊欄中顯示空間",
	})
}
