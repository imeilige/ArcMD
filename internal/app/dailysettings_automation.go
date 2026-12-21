package app

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/automation"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/tasks"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsDailyAutomation configures the daily rollover and its optional
// external MCP task source. The UI names no provider; TickTick is only one
// possible MCP server.
func (a *App) settingsDailyAutomation(pal settingsLook) {
	settingsSection(pal, i18n.T("自动创建"), i18n.T("到点后创建今日日记；应用晚启动时会补跑。已经存在的日记不会被覆盖。"))
	settingsToggleRow(pal, "daily-auto-enabled", i18n.T("每天自动创建今日日记"),
		i18n.T("从上一篇日记结转，并按规则处理已完成和已废弃任务。"),
		&a.auto.Daily.Enabled, func() {
			if a.auto.Daily.Enabled && strings.TrimSpace(a.auto.Daily.SpaceID) == "" {
				if sp := a.state.ActiveSpace(); sp != nil {
					a.auto.Daily.SpaceID = sp.ID
				}
			}
			a.saveAutomation()
		})
	if !a.auto.Daily.Enabled {
		return
	}
	settingsDivider(pal)
	a.dailyAutomationTimeRow(pal)
	settingsDivider(pal)
	a.dailyAutomationRunRow(pal)
	settingsDivider(pal)
	a.dailyAutomationSpaceRow(pal)
	settingsDivider(pal)
	a.dailyAutomationSourceRow(pal)
	settingsDivider(pal)
	a.dailyAutomationPolicyRow(pal, tasks.Done, i18n.T("已完成"))
	settingsDivider(pal)
	a.dailyAutomationPolicyRow(pal, tasks.Canceled, i18n.T("已废弃"))
	settingsDivider(pal)
	a.dailyAutomationMCPRows(pal)
	settingsCallout(pal, "daily-auto-closed", iconClock,
		i18n.T("ArcMD 关闭时不会运行；需要时可以把这个任务交给系统定时任务执行 arcmd automation:run。"))
	if a.autoStatus != "" {
		settingsCallout(pal, "daily-auto-status", iconRefresh, a.autoStatus)
	}
	if a.autoErr != "" {
		settingsCallout(pal, "daily-auto-error", iconAlert, a.autoErr)
	}
}

func (a *App) dailyAutomationTimeRow(pal settingsLook) {
	ui.Row().Key("daily-auto-time").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("执行时间")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("24 小时制，例如 00:05。")).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		settingsInputStyle(a.textInput(&a.auto.Daily.At), pal).
			Style(style.Width(86)).Placeholder(automation.DefaultAt).Label(i18n.T("执行时间")).
			OnChange(func() {
				if _, _, err := automation.ParseClock(a.auto.Daily.At); err == nil {
					a.saveAutomation()
					a.autoAttempted = ""
				}
			})
	})
}

func (a *App) dailyAutomationRunRow(pal settingsLook) {
	label := i18n.T("立即运行")
	if a.autoBusy {
		label = i18n.T("正在生成…")
	}
	ui.Row().Key("daily-auto-run").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("立即运行")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("不用等到执行时间；已经存在的日记不会被覆盖。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		settingsBtn(pal, "daily-auto-run-btn", label, sbtnSecondary, a.autoBusy).OnClick(func() {
			a.startDailyAutomation(today())
		})
	})
}

func (a *App) dailyAutomationSpaceRow(pal settingsLook) {
	sp := a.automationSpace()
	label := i18n.T("当前空间")
	if sp != nil {
		label = sp.Name
	}
	ui.Row().Key("daily-auto-space").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("目标空间")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("自动化始终在这个空间里创建日记。")).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		a.settingsMenuBtn(pal, "daily-auto-space-menu", label, func(m *editor.PopupMenu) {
			for _, candidate := range a.state.Spaces {
				candidate := candidate
				if candidate.IsExternal() {
					continue
				}
				menuChoiceItem(m, candidate.Name, sp != nil && sp.ID == candidate.ID).OnClick(func() {
					a.auto.Daily.SpaceID = candidate.ID
					a.saveAutomation()
					a.autoAttempted = ""
				})
			}
		})
	})
}

func (a *App) dailyAutomationSourceRow(pal settingsLook) {
	label := i18n.T("上一篇日记")
	if a.auto.Daily.Source == "template" {
		label = i18n.T("仅使用模板")
	}
	ui.Row().Key("daily-auto-source").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("内容来源")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("「上一篇日记」会寻找最近 30 天内最后一篇存在的日记。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		a.settingsMenuBtn(pal, "daily-auto-source-menu", label, func(m *editor.PopupMenu) {
			menuChoiceItem(m, i18n.T("上一篇日记"), a.auto.Daily.Source != "template").OnClick(func() {
				a.auto.Daily.Source = "previous"
				a.saveAutomation()
				a.autoAttempted = ""
			})
			menuChoiceItem(m, i18n.T("仅使用模板"), a.auto.Daily.Source == "template").OnClick(func() {
				a.auto.Daily.Source = "template"
				a.saveAutomation()
				a.autoAttempted = ""
			})
		})
	})
}

func (a *App) dailyAutomationPolicyRow(pal settingsLook, status tasks.Status, label string) {
	action := a.auto.Daily.Policy.Action(status)
	actionLabel := i18n.T("移除")
	if action == tasks.Archive {
		actionLabel = i18n.T("归档")
	}
	if action == tasks.Carry {
		actionLabel = i18n.T("带入")
	}
	ui.Row().Key("daily-auto-policy-"+string(status)).Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("这一状态的任务在生成下一篇日记时怎么处理。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		a.settingsMenuBtn(pal, "daily-auto-policy-menu-"+string(status), actionLabel, func(m *editor.PopupMenu) {
			for _, choice := range []struct {
				action tasks.Disposition
				label  string
			}{
				{tasks.Drop, i18n.T("移除")},
				{tasks.Archive, i18n.T("归档到折叠区")},
				{tasks.Carry, i18n.T("仍然带入")},
			} {
				choice := choice
				menuChoiceItem(m, choice.label, action == choice.action).OnClick(func() {
					if a.auto.Daily.Policy.Rules == nil {
						a.auto.Daily.Policy.Rules = map[string]tasks.Disposition{}
					}
					a.auto.Daily.Policy.Rules[string(status)] = choice.action
					a.saveAutomation()
					a.autoAttempted = ""
				})
			}
		})
	})
}

func (a *App) dailyAutomationMCPRows(pal settingsLook) {
	settingsToggleRow(pal, "daily-auto-mcp-enabled", i18n.T("从外部 MCP 读取任务"),
		i18n.T("每次运行时重新获取，不把来源绑定到滴答清单。"),
		&a.auto.Daily.MCP.Enabled, func() {
			a.saveAutomation()
			a.autoAttempted = ""
		})
	if !a.auto.Daily.MCP.Enabled {
		return
	}
	settingsDivider(pal)
	a.dailyAutomationInputRow(pal, "daily-auto-mcp-command", i18n.T("MCP 启动命令"), i18n.T("例如 npx；不会经过 shell。"),
		&a.auto.Daily.MCP.Command, "命令", func() { a.saveAutomation() })
	settingsDivider(pal)
	a.dailyAutomationInputRow(pal, "daily-auto-mcp-args", i18n.T("MCP 参数"), i18n.T("每行一个；只有一行时按空格分隔。"),
		&a.autoMCPArgs, "参数", func() { a.saveAutomation() })
	settingsDivider(pal)
	a.dailyAutomationTextAreaRow(pal, "daily-auto-mcp-env", i18n.T("环境变量"), i18n.T("JSON 对象，保存在本机 credentials 目录；例如 {\"API_KEY\":\"…\"}。"),
		&a.autoMCPEnv, "环境变量", func() { a.saveAutomation() })
	settingsDivider(pal)
	ui.Row().Key("daily-auto-mcp-tool").Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(i18n.T("读取任务工具")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(i18n.T("先测试连接，再从发现的工具中选择；也可以直接输入。")).
				Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		if len(a.autoTools) > 0 {
			label := a.auto.Daily.MCP.Tool
			if label == "" {
				label = i18n.T("选择工具")
			}
			a.settingsMenuBtn(pal, "daily-auto-mcp-tool-menu", label, func(m *editor.PopupMenu) {
				for _, tool := range a.autoTools {
					tool := tool
					label := tool.Name
					if tool.Description != "" {
						label += " · " + tool.Description
					}
					menuChoiceItem(m, label, a.auto.Daily.MCP.Tool == tool.Name).OnClick(func() {
						a.auto.Daily.MCP.Tool = tool.Name
						a.saveAutomation()
					})
				}
			})
		} else {
			settingsInputStyle(a.textInput(&a.auto.Daily.MCP.Tool), pal).
				Style(style.Width(168)).Placeholder("list_tasks").Label(i18n.T("读取任务工具")).
				OnChange(func() { a.saveAutomation() })
		}
		label := i18n.T("测试连接")
		if a.autoToolsBusy {
			label = i18n.T("连接中…")
		}
		settingsBtn(pal, "daily-auto-mcp-test", label, sbtnSecondary,
			a.autoToolsBusy || strings.TrimSpace(a.auto.Daily.MCP.Command) == "").OnClick(func() {
			a.testAutomationMCP()
		})
	})
	settingsDivider(pal)
	a.dailyAutomationInputRow(pal, "daily-auto-mcp-tool-args", i18n.T("工具参数"), i18n.T("JSON 对象；例如 {\"status\":\"open\"}。"),
		&a.autoMCPToolArgs, "工具参数", func() { a.saveAutomation() })
	settingsDivider(pal)
	a.dailyAutomationTextAreaRow(pal, "daily-auto-mcp-status-map", i18n.T("状态映射"),
		i18n.T("可选 JSON；把来源状态映射成 todo、done、canceled、deferred 等。"),
		&a.autoMCPStatusMap, `{"2":"done","3":"canceled"}`, func() { a.saveAutomation() })
	settingsDivider(pal)
	a.dailyAutomationInputRow(pal, "daily-auto-mcp-tasks-path", i18n.T("任务数组路径"),
		i18n.T("MCP 返回 JSON 中任务数组的位置，默认 tasks；也支持 data.items。"),
		&a.auto.Daily.MCP.TasksPath, "tasks", func() { a.saveAutomation() })
	settingsDivider(pal)
	a.dailyAutomationInputRow(pal, "daily-auto-mcp-heading", i18n.T("写入标题"), i18n.T("外部任务追加在今日日记的这个二级标题下。"),
		&a.auto.Daily.MCP.TargetHeading, "标题", func() { a.saveAutomation() })
	if a.autoToolsErr != "" {
		ui.Text(i18n.T("MCP 连接失败：")+a.autoToolsErr).
			Style(style.FontSize(12), style.TextColor(pal.errInk), style.Padding(4, 0)).Selectable()
	}
}

func (a *App) dailyAutomationInputRow(pal settingsLook, key, label, note string, value *string, placeholder string, changed func()) {
	ui.Row().Key(key).Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(note).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		settingsInputStyle(a.textInput(value), pal).
			Style(style.Width(168), style.Grow(1), style.MinWidth(0)).
			Placeholder(i18n.T(placeholder)).Label(label).OnChange(changed)
	})
}

// dailyAutomationTextAreaRow is the multi-line variant for JSON fields that
// rarely fit on one line.
func (a *App) dailyAutomationTextAreaRow(pal settingsLook, key, label, note string, value *string, placeholder string, changed func()) {
	ui.Row().Key(key).Style(style.Padding(14, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2.5)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
			ui.Text(note).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
		})
		a.textArea(value).
			Style(style.Height(64), style.Radius(8.5), style.Padding(8, 10), style.FontSize(12.5), style.Background(pal.inputBg),
				style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: pal.inputShadow}), style.Focused(style.Shadow(style.BoxShadow{})),
				style.Grow(1), style.MinWidth(0)).
			Placeholder(i18n.T(placeholder)).Label(label).OnChange(changed)
	})
}
