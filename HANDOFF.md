# ArcMD personal → upstream/main 移植计划

## 目标与分支

- 目标：把 `codex/personal` 的本地功能移植到 `upstream/main`（`a25af9b`，ArcMD 0.9.4）上，形成可继续维护的个人分支。
- 工作区：`/Users/guoli/Projects/github.com/imeilige/ArcMD-next`（独立 worktree，现有 `codex/personal` 不动）。
- 分支：`personal/next`，基线 `upstream/main@a25af9b`。
- 推送目标：仅 `origin`（`git@github.com:imeilige/ArcMD.git`）；禁止推 `upstream`。

## 已确认的决定

1. 下方「保留」清单全部保留。
2. 「上游已实现/已被取代」全部放弃本地版本。
3. 反向链接采用上游「设置里隐藏」方案，不移植本地「默认收起、可展开」。
4. 置顶区恢复上游 `PinsCollapsed` 折叠行为，不移植本地「始终展开」。
5. 插件自动更新不保留，删除自动更新相关逻辑；App 在线更新继续整体移除（安装器、检查/自动更新入口、清单与签名密钥），内部更新页只保留只读 CHANGELOG。

## 保留清单与状态

| 功能 | 来源提交 | 状态 | 验证 |
| --- | --- | --- | --- |
| 网页剪藏清理隐藏 tooltip/glossary | `d258761` | 已移植 `3c1ceb9` | `go test ./internal/clipper` 通过 |
| 可配置主窗口最小宽度 | `fa5f9d6` | 已移植 `b482777` | `go build ./...`；`go test ./internal/prefs ./internal/app -run 'Replace|Prefs|Settings|Window'` 通过 |
| 查找/替换历史 | `30c8864` | 已移植 `b482777` | 同上；尚未做真实界面目检 |
| `Cmd+X` 剪切整行 | `836e38e` | 已移植 `770b942` | `go test ./internal/editor -run TestCmdXCuts` 通过 |
| 今日笔记设置（目录/命名/标题/模板） | `0b08a86` | 已移植 `028e4e9` | `go test ./internal/templates ./internal/app -run 'Daily|Template|Settings'` 通过；尚未做真实界面目检 |
| 侧边栏「全部折叠」 | `0b08a86` | 已移植 `028e4e9` | 构建通过；尚未做真实界面目检 |
| 每空间文档标签页 | `06bd816` | 待移植 | — |
| 标签批量关闭命令 | `b2b6ea3` | 待移植 | — |
| Space Home 标签与标签拖拽排序 | `af83966` | 待移植 | — |
| 嵌入引用章节折叠 / 复制引用内容 | `f36dee3` | 待移植 | — |
| 搜索索引「仅索引文件名」规则 | `f36dee3` | 待移植 | — |
| 附件单目标引用扫描 | `29644e7` | 待移植 | — |
| `internal/diag` 慢操作日志 | `29644e7` | 待移植 | — |
| 可选内存 profile | `f36dee3` | 待移植 | — |
| 移除 App 在线更新与插件自动更新 | 本分支移植 | 已完成 `a5064f7` | `gofmt -l .`、`go build ./...`；`go test ./internal/app ./internal/update ./internal/plugin ./internal/prefs -count=1` 通过 |

## 放弃清单（上游已实现/已被取代）

- 侧边栏拖拽调宽：上游 `#221` / `#249` 已实现，本地重复实现放弃。
- HTML 代码块 `<` 卡死修复：上游 `#236`（`41507d2`）已修。
- 搜索索引磁盘缓存 + `FreeOSMemory`：上游 `RefreshToCache` + `FreeOSMemory` 已有。
- 45 秒定时归还堆内存：上游 `internal/app/memory.go` 的 heapTrim 已覆盖且更完整。
- 64 KB 代码块 / 4 万 span 高亮上限：上游明确移除 64 KB 限制并重写增量词法，本地限制放弃。

## 永久排除项（移植与后续同步时都要保持）

- 桌宠：`internal/app/pet*.go`、`internal/app/assets/beaver-pet.png`、`internal/app/assets/beaver.png`，以及相关设置、命令、i18n、编辑器输入钩子。
- App 在线更新：`internal/update/install.go`、`internal/update/install_test.go`、`mygo.Updater`、更新清单与签名密钥、「检查更新 / 自动更新」设置项与命令入口。
- 插件自动更新：后台自动检查/更新逻辑与设置项删除；手动检查/CLI 更新是否保留待实现时确认。

## 移植顺序（剩余）

1. 移除 App 在线更新与插件自动更新逻辑：已完成。
2. 嵌入引用章节折叠与复制选中内容（`editor/note_section.go`、`document/fold.go` 等）。
3. 搜索「仅索引文件名」设置（`searchsettings.go` + prefs 规则 + 索引过滤）。
4. 附件单目标扫描 + `internal/diag`。
5. 可选内存 profile。
6. 标签页（文档标签、Space Home 标签、批量关闭、拖拽排序）——最大一块，最后做。

## 验证约定

- 每个功能提交前至少：`gofmt -l .`、`go build ./...`、相关包 `go test`。
- 标签页完成后追加：`go test ./...`、`GOOS=linux go build ./...`、`GOOS=windows go build ./...`，并跑 Snapshot 目检标签条。
- 记录「已测试 / 未测试」：当前完成项只做了构建与包级测试，界面交互尚未逐项目检。

## 风险与注意

- 上游自 0.8.0 起是 MyGo 1.0 保留模式（signal / `ui.Show` / `ui.For` / `OnClick`），本地标签页代码是 0.11 即时模式，只能按新架构重写。
- 标签页会与上游的 Space Home、分屏、阅读位置、评论、知识卡片等交互，需逐屏验证。
- 不 rebase、不 `--force`、不改写历史、不推 tag、不把本地改动推到 `upstream`。
