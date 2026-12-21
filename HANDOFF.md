# ArcMD personal → upstream/main 移植计划

## 目标与分支

- 目标：把 `codex/personal` 的本地功能移植到 `upstream/main`（`a25af9b`，ArcMD 0.9.4）上，形成可继续维护的个人分支。
- 工作区：`/Users/guoli/Projects/github.com/imeilige/ArcMD-next`（独立 worktree，现有 `codex/personal` 不动）。
- 分支：`personal/next`，基线 `upstream/main@a25af9b`。
- 推送目标：仅 `origin`（`git@github.com:imeilige/ArcMD.git`）；禁止推 `upstream`。

## 1.9.9：恢复侧边栏折叠与个人签名（2026-12-21）

- 用户确认 ArcMD 只在本机自用，不分发。`mygo.json` 的 `signingIdentity` 固定为 `Apple Development: m@zhangguoli.cn (7R7W6ZS8SW)`，删除 `notarize`，默认构建不再要求 Developer ID 或公证凭据。
- 撤销 1.9.7 的侧边栏折叠移除（`2028865`），恢复侧栏折叠、`⌘\`、左缘浮层、窄窗自动折叠与 `sidebarClosed` / `noSidebarAutoPeek`；路径行恢复为单行「空间 / 文件夹 / 文件」文本。与自动化冲突的 `internal/app/app.go` 初始化已同时保留 `a.loadAutomation()` 和 `a.sidebarHidden = a.prefs.SidebarClosed`。
- 1.9.8 的每日日记自动化保留，目标已存在时不覆盖，设置入口仍是「日记 › 自动创建」。
- 验证：`./tools/gofmt --check .`、`go vet ./...`、`go test ./... -count=1 -timeout 20m`、Linux/Windows 交叉编译全部通过；快照沿用 1.9.8 的每日日记自动化截图。
- 打包：`CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.14 build` 默认通过（无需 `-sign` / `-skip-notarize`）。产物 `dist/darwin-arm64/ArcMD.app`、`arcmd-1.9.9-arm64.dmg`、`SHA256SUMS`；二进制 SHA-256 `c192e9151bc02caaa0650cdcce239201136cfd8183f149bab9bed66521869b25`，DMG SHA-256 `69a450a374519c148aa39ec93c007b3d07547d7b433b2841a16b15aaccc6dceb`；`codesign --verify --deep --strict` 通过，版本 1.9.9，DMG 内含 `ArcMD.app` 与 `/Applications` 快捷方式。
- 1.9.8 备份在 `/Users/guoli/Documents/ArcMD-builds/pre-1.9.9-20261221/ArcMD.app`；旧安装包移到 `/tmp/ArcMD-1.9.8-installed-20261221.app`。已安装并重启 `/Applications/ArcMD.app`（PID `93594`），签名、版本和二进制 SHA 与 `dist` 一致，`spaces.json` 仍为 version 15 且 1 个空间，`crash.log` 为 0 字节。

## 1.9.8：每日日记自动化（2026-12-21）

- 从 `codex/personal`（1.7.0 / MyGo v0.11.1）移植到 `personal/next`（MyGo v1.0.0-beta.14）：`internal/tasks`、`internal/mcpclient`、`internal/automation` 保持纯领域包；`internal/app/automation.go` 按新 MyGo API 重写，设置页在 `internal/app/dailysettings_automation.go`，入口是「设置 › 日记 › 自动创建」。
- 设计不绑定滴答清单：MCP 命令、参数、工具、工具参数、任务数组路径和状态映射均可配置；来源状态先归一为 `todo` / `in_progress` / `waiting` / `done` / `canceled` / `deferred`，再由处置策略决定「移除 / 归档 / 仍然带入」。已完成和已废弃默认移除，规则可在设置里分别调整。
- 每日生成只新建目标日记，已存在时绝不覆盖；上一篇日记或模板作为正文来源，外部 MCP 任务每次重新取快照，并用 `<!-- arcmd:mcp-source -->` 标记整段重建。应用关闭时不运行；`arcmd automation:run` 可交给系统定时任务，窗口打开时经 IPC 同步运行，失败 10 分钟后重试。
- 验证：`gofmt -l .` 无输出，`go vet ./...`、`go test ./... -count=1 -timeout 15m`、Linux/Windows 交叉编译全部通过；快照 `/tmp/nextshots/settings-daily-automation.png`、`settings-daily-mcp-json.png`、`settings-daily-en.png` 已目检。
- 打包：`mygo.json` 里的 `Developer ID Application` 身份在本机钥匙串中已不存在，使用现有开发证书构建：

  ```sh
  CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.14 build \
    -sign "Apple Development: m@zhangguoli.cn (7R7W6ZS8SW)" -skip-notarize
  ```

- 产物固定在 `dist/darwin-arm64/`：`ArcMD.app`、`arcmd-1.9.8-arm64.dmg`、`SHA256SUMS`。二进制 SHA-256 `578ead5a25bba44f37e65993fb9cc45b84f98f626a639b8f4e5400e5afc9700d`，DMG SHA-256 `d374508ca29077bfb3a7e68904d7f581609496d1ae07dda05787aeb3e348cf26`；`codesign --verify --deep --strict` 通过，版本 1.9.8，`com.cizai.arcmd`，DMG 内含 `ArcMD.app` 与 `/Applications` 快捷方式。
- 1.9.7 备份在 `/Users/guoli/Documents/ArcMD-builds/pre-1.9.8-20261221/ArcMD.app`；旧安装包移到 `/tmp/ArcMD-1.9.7-installed-20261221.app`。已安装并重启 `/Applications/ArcMD.app`，签名、版本和二进制 SHA 与 `dist` 一致，`spaces.json` 仍为 version 15 且 1 个空间，`crash.log` 为 0 字节。
- 签名已由 1.9.9 接手：改为本机 Apple Development 证书并移除公证配置；这个个人分支不再以正式分发为目标。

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
| 每空间文档标签页 | `06bd816` | 已移植 `efc63c5` | 全量 `go test ./...` 通过；Snapshot `tab-strip.png` 目检 |
| 标签批量关闭命令 | `b2b6ea3` | 已移植 `3e6db90` | 同上；Snapshot `tab-batch-menu-640.png` 目检 |
| Space Home 标签与标签拖拽排序 | `af83966` | 已移植 `8e3b350` + `939d498` | 同上；拖拽顺序与落盘顺序有 Tester 测试 |
| 嵌入引用章节折叠 / 复制引用内容 | `f36dee3` | 已移植 `7533914` | `go test ./internal/editor ./internal/document` 通过 |
| 搜索索引「仅索引文件名」规则 | `f36dee3` | 已移植 `1bcda14` | `go test ./internal/search ./internal/prefs` 通过 |
| 附件单目标引用扫描 | `29644e7` | 已移植 `305ce93` | `go test ./internal/app -run 'Image|Attachment'` 通过 |
| `internal/diag` 慢操作日志 | `29644e7` | 已移植 `305ce93` | `go test ./internal/diag` 通过；`ARCMD_DIAG` 显式启用 |
| 可选内存 profile | `f36dee3` | 已移植 `d09ea6c` | `ARCMD_MEM_PROFILE_DIR` 显式启用；`-race` 通过 |

## 版本与收尾

- 版本按个人分支约定取 `1.9.5`（上游 0.9.5 的 `0.x.y` → `1.x.y`，首位恒为 1），已同步 `mygo.json`、`internal/app.Version`、`internal/agentmcp/mcp.go`、`README.md` / `README.en.md` 徽章与页脚、`docs/building.md`、`CHANGELOG.md`（`528ea27`）。
- `tools/ci` 不再收集更新清单/增量包（本分支没有在线更新），`TestUpdateFiles` 按此改写（`1606ca9`）。
- 标签条与窗口红绿灯对齐（分屏内标签条 36 高，与首行同中心线，`e41d50f`）；窄窗标签条限制在工具栏槽位内（`5ac71a8`）。

## 标签行改版（2026-12-20）

- 标签条从工具栏地址槽位移到工具栏之上的独立一行（`e75e42e`），地址/路径行恢复：普通模式自上而下为「标签行 46 → 路径行 46 → 文档卡片」，分屏时标签行立在面板上方。
- 标签样式按旧版：等宽（96–196）、选中项为白纸卡片（圆角 7、1px 描边、贴住轨道下缘）、未选中仅文字与分隔细线、固定标签显示图钉、末端「＋」新建主页标签。轨道色 `tabTrackColor`（纸面混 14% 空间外壳色）。
- 对齐修复（`6b631fe`）：此前 `TestSourceSplitTableAndCodeClickExactAlignment` 在末尾超出 8 DIP 容差（45 DIP）。实测根因不是标签行高度，而是源码点击后的两次偏移叠加：① 定位用的是点击处理时的滚动值，源码栏随后为露出光标自己又滚了 18.7 DIP；② 源码栏滚动触发的跟随逻辑用 `buildSourceScrollAnchors` 的按比例插值覆盖了刚做的精确对齐（−26.6 DIP）。现在点击驱动精确对齐时记下待定标记，等源码栏滚动落定后按落定滚动值重跑精确对齐（`realignClickedSourceLine`），不再退回插值。已实测源码与预览均落在 514.9 DIP，误差 0。
- 窄窗标签条与红绿灯重叠已修（`dfbc995`）：侧边栏折叠时标签行按 `bar.Left + 4 + 30 + 2` 让出窗口按钮与工具栏展开按钮，640 宽截图目检通过。

## 1.9.5 交互整理（2026-12-20）

- 标签条按用户给的屏幕占比重做（`777f44c`）：每个标签宽度 `clamp(可用宽度/n, 96, 196)`，标签条只占自己需要的宽度（不再撑满整行），连 96 都放不下时标签条横向滚动，打开的标签自动滚到可见处，滚动位置按空间记忆（`spaceSession.tabScroll`）；`internal/app/tabstrip_test.go` 覆盖宽度分配、滚动与自动露出。
- 「＋」恢复旧 `codex/personal` 的新建菜单（新建文档 / 白板 / 数据库），不再新建第二个「主页」标签（`4cba5cd`）。
- 删除前进/后退：工具栏与分屏面板的按钮、快捷键、命令栏条目与历史导航代码全部移除；`Cmd+W` 改为关闭当前标签（没有标签时关窗口），关窗口改为 `Shift+Cmd+W`。
- 空间主页「足迹」默认展开，用户收起后记住选择（`prefs.FootprintClosed`、`a.footprintOpen()`）；整块「文件夹近况」删除，含卡片、统计、抽屉与配色代码（`777f44c`）。
- 「清理未引用附件」整条链路删除（715 行 `attachments_cleanup.go` 移除，仍在用的引用扫描移到 `internal/app/attachmentrefs.go`，菜单/命令/弹窗/多选入口一并清理）。
- 设置侧栏「日记」补日历图标；截图 `/tmp/deskshots/settings-daily.png` 已目检。
- 侧边栏折叠时标签行与红绿灯不再重叠，工具栏不再重复预留窗口按钮空位（`dfbc995`）。

## 验证结果（2026-12-20）

## 1.9.7：去掉侧边栏折叠 + 路径可点（2026-12-21）

- **已被 1.9.9 撤销**：用户随后确认 1.9.7 删错了——他要的是空间名前面那个 ∨ 按钮，不是侧边栏收起整套。侧边栏折叠在 1.9.9 恢复，1.9.10 只摘掉 ∨ 与 `PinsCollapsed`。

- 侧边栏不再折叠（`9fbbfce`）：侧栏头部的「收起侧边栏」、折叠时工具栏与分屏面板的「展开侧边栏」、`⌘\`、左缘 peek 浮层、窄窗自动折叠、`sidebarClosed` / `noSidebarAutoPeek` 偏好与设置行全部删除；`folded()`、`narrow*`、`peek*`、`holdSidebarMenu` 一并清掉，dock 宽度只由拖拽与偏好决定。
- 路径面包屑（`internal/app/revealpath.go`）：点空间名回到列表顶部并清空选中；点文件夹展开祖先与自身、选中该行并滚到视口中间；点文件名定位到文档行；点胶囊空白处仍开命令栏。收藏磁贴、分屏组、跨空间文档没有独立行时回落命令栏。外部空间的空间 crumb 显示文件夹名而不是绝对路径。
- 已知取舍：`address` 外层改成 `RoleGroup`（嵌套 button 不合法，MyGo 又会把 button 子树从 a11y 树里裁掉），代价是胶囊本身不再是键盘焦点；真实 macOS a11y 树里 crumb 是否暴露给 VoiceOver 尚未逐项验证（Tester 里 `AccessByRole` 能取到）。

## 1.9.10：空间头部图标不再折叠置顶（2026-12-21）

- ① 去掉：`spaceHeader` 的图标恒画 `spaceGlyph`，不再悬停变 ∨、不再可点；`space.PinsCollapsed` 字段与侧栏、拖拽、多选、快照里的折叠分支删除，置顶区恒展开。测试新增 `TestHeaderIconDoesNotFoldPins`，删掉 `TestHeaderFoldsPins` / `TestFoldSlides`。
- ② 保留：侧边栏收起（`⌘\`、`▯|` 按钮、左缘浮层、窄窗自动折叠）在 1.9.9 已随 revert 恢复，本次未动。
- ③ 保留：`•••` 空间菜单未动。
- 路径面包屑随 1.9.9 的 revert 一起被撤掉，本次重新加回（`internal/app/revealpath.go` + `view.go` 的 `address()` + `sidebar.go` 的 `treeState.reveal`）；顺带修掉一个只在恢复折叠后才暴露的问题：列表走 `rowEls` 快照路径时定位钩子没被调用，导致点文件名后不滚动，现在两分支都会调 `revealPendingRow`（`TestPathCrumbScrollsToDocument` 重新变绿）。

## 验证结果（1.9.10）

- 已测试（`416957c` 之后重跑）：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test ./... -count=1` 全绿、`GOOS=linux/windows CGO_ENABLED=0 go build ./...` 通过。
- 已打包：`dist/darwin-arm64/ArcMD.app`、`dist/darwin-arm64/arcmd-1.9.10-arm64.dmg`，`codesign --verify --deep --strict` 通过，Info.plist 版本 1.9.10，`dist/darwin-arm64/SHA256SUMS` 记录 `9c7acab203835c0e776fd24d56509ff1bc4ebe6edc66bbfc12f26a75add383fa`；已替换 `/Applications/ArcMD.app`（旧包移到 `/tmp/ArcMD-prev-*.app`）并重启。
- 目检：Tester 快照 `/tmp/snap110/header-crumbs.png` 确认——侧栏顶部 ▯| 收起按钮回来了、空间名前的图标是绿色图标（没有 ∨）、路径行是 `Personal / Journal / 2026 / 2026-12 / Day.md` 逐段 crumb、Day 行选中。

## 1.9.7 验证（历史）

- 已测试（`dbe7155` 之后重跑）：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test ./... -count=1` 全绿、`GOOS=linux/windows CGO_ENABLED=0 go build ./...` 通过。
- 已打包：`dist/darwin-arm64/ArcMD.app`、`dist/darwin-arm64/arcmd-1.9.7-arm64.dmg`，`codesign --verify --deep --strict` 通过，Info.plist 版本 1.9.7，`dist/darwin-arm64/SHA256SUMS` 记录 `87a47062678b8dd3cc43394fbb986da7ae34435b1407379ad37cbe13c8befba1`；已替换 `/Applications/ArcMD.app`（旧包移到 `/tmp/ArcMD-prev-*.app`）并重启。
- 目检：`/tmp/crumbshots/crumbs.png`（Tester 快照）确认路径为 `Personal / Journal / 2026 / 2026-12 / Day.md`、侧栏无折叠按钮、Day 行被选中；实机 `/tmp/arcmd-live-197.png`、`/tmp/arcmd-path.png` 确认路径行与侧栏头部形态。
- 未在实机逐点点击验证 crumb：该屏幕区域被另一个常驻浮层应用（HealthTick 的悬浮窗口，也就是截图里那只企鹅）遮挡，System Events 的点击会落到它上面；行为由 `internal/app/revealpath_test.go` 覆盖。
- 未测试：真实 macOS 窗口内逐项点击（标签拖拽手感、Space Home 标签、引用折叠、搜索规则设置页、今日笔记设置、查找/替换历史）；未做真机多屏/全屏切换目检。
- 签名说明：本机只有 `Apple Development` 身份，没有 `Developer ID Application`，因此 DMG 用开发证书签名、`-skip-notarize` 跳过公证；正式分发前需用 Developer ID 重签并公证。
- 本机可用的签名身份现在是 `Apple Development: m@zhangguoli.cn (7R7W6ZS8SW)`；文档里早先记录的 `guoli.vip@gmail.com` 已不存在，用旧串会报 `no identity found`。
| 移除 App 在线更新与插件自动更新 | 本分支移植 | 已完成 `a5064f7` | `gofmt -l .`、`go build ./...`；`go test ./internal/app ./internal/update ./internal/plugin ./internal/prefs -count=1` 通过 |

## 放弃清单（上游已实现/已被取代）

- 侧边栏拖拽调宽：上游 `#221` / `#249` 已实现，本地重复实现放弃。
- HTML 代码块 `<` 卡死修复：上游 `#236`（`41507d2`）已修。
- 搜索索引磁盘缓存 + `FreeOSMemory`：上游 `RefreshToCache` + `FreeOSMemory` 已有。
- 45 秒定时归还堆内存：上游 `internal/app/memory.go` 的 heapTrim 已覆盖且更完整。
- 64 KB 代码块 / 4 万 span 高亮上限：上游明确移除 64 KB 限制并重写增量词法，本地限制放弃。

## 永久排除项（移植与后续同步时都要保持）

- 桌宠：`internal/app/pet*.go`、`internal/app/assets/beaver-pet.png`，以及相关设置、命令、i18n、编辑器输入钩子——已在 1.9.6（`dd5b57f`）移除。**注意：1.9.5 及更早的 `personal/next` 构建其实还带着上游桌宠**，是 1.9.6 才清掉的。
- `internal/app/assets/beaver.png` 仍保留：它只用于空间主页、评论空状态与手机端首页的手绘小海狸插画（品牌图），不是桌宠；`codex/personal` 当年也只删了 `beaver-pet.png`。
- App 在线更新：`internal/update/install.go`、`internal/update/install_test.go`、`mygo.Updater`、更新清单与签名密钥、「检查更新 / 自动更新」设置项与命令入口。
- 插件自动更新：后台自动检查/更新逻辑与设置项删除（用户已确认不保留），只留手动检查/CLI 更新入口。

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
