package i18n

func init() {
	cliStrings := map[string]string{
		"命令行工具 (arcmd)":      "Command Line Tool (arcmd)",
		"已注册":                "Registered",
		"需重启终端":              "Restart Terminal",
		"未在 PATH 中":          "Not in PATH",
		"PATH 中可用":           "Available in PATH",
		"未注册":                "Not Registered",
		"可在终端直接运行 arcmd（%s）": "Run arcmd directly in your terminal (%s)",
		"已写入 %s，新开终端窗口后即可直接运行 arcmd":              "Installed at %s; open a new terminal to run arcmd",
		"已注册到 %s，但该目录尚未加入当前 PATH":                 "Registered at %s, but its directory is not in PATH",
		"当前 PATH 中已有外部管理的 arcmd（%s）":              "An externally managed arcmd is already in PATH (%s)",
		"将 arcmd 注册到系统 PATH，便于在终端或本机 Agent 中直接调用": "Register arcmd on your system PATH for terminals and local agents",
		"注册到 PATH":           "Register to PATH",
		"重新注册":               "Re-register",
		"处理中…":               "Working…",
		"取消注册":               "Unregister",
		"复制命令":               "Copy Command",
		"已复制 CLI 命令。":        "Copied CLI command.",
		"注册 arcmd CLI 失败。%v": "Failed to register arcmd CLI. %v",
		"已注册 arcmd 到 %s，新开终端后生效。": "Registered arcmd at %s; open a new terminal to take effect.",
		"已注册 arcmd 到 %s。":         "Registered arcmd at %s.",
		"取消注册 arcmd CLI 失败。%v":    "Failed to unregister arcmd CLI. %v",
		"已取消注册 arcmd CLI。":        "Unregistered arcmd CLI.",
	}
	for k, v := range cliStrings {
		en[k] = v
	}
}
