# ArcMD 内存与搜索优化交接

更新：2026-12-07 12:16 CST

## 当前状态

- 已拉取并合并上游 `upstream/main`（`09db29c`，v0.6.1），本地分支 `codex/personal` 上保留标签页与内存优化改动。
- 本地版本已统一为 `1.6.1`，对应上游 `0.6.1`。
- 已移除在线更新、自动更新设置与后台检查代码；新版本改为从 GitHub Releases 手动安装。
- 已清理 `AGENTS.md` 中旧的自动更新说明与设置入口描述；`internal/i18n/en.go` 里少量更新界面死文案未动（无运行时开销）。
- 新 DMG（含“索引”设置、移动封面修复与左上角对齐修复）：`dist/darwin-arm64/arcmd-1.6.1-arm64.dmg`，SHA-256 `799035a0893a3b07f82748aa21e9dde486f414896832ced311af738f6dd40a0f`；`codesign --verify --deep --strict` 通过，DMG 内含 `ArcMD.app` 与 `Applications` 快捷方式。
- 2026-12-07 12:16 修复折叠侧边栏时左上角红绿灯/展开按钮低于标签条：主窗口 `TrafficLightPosition.Y` 由 20 调为 16，标题栏高度回到 46，与标签条同一中线；未替换正在运行的 `/Applications/ArcMD.app`。全量测试、`go vet`、格式检查与 Linux/Windows 交叉编译均通过。
- 2026-12-06 22:39 已安装包含“移动封面修复”的构建到 `/Applications/ArcMD.app` 并重启（PID 92206）；旧构建备份在 `/tmp/ArcMD-1.6.1-coverfix-previous-20261206-223941.app`。
- 工作区仍有未提交改动，已恢复并解决 stash 冲突；不要 reset/checkout。
- 全量测试、静态检查、格式检查和 Linux/Windows 交叉编译均已通过。

## 版本号规则

个人分支使用 `1.x.y`，与上游 `0.x.y` 对齐：上游 `0.6.1` 对应本地 `1.6.1`。
合并上游后同步到新的 `1.x.y`；本地改动不单独递增版本号，始终保持 `x.y` 与上游一致。
需同步修改 `internal/app.Version`、`mygo.json`、`internal/agentmcp/mcp.go`、
README 徽章与 `docs/building.md`；`CHANGELOG.md` 最上方记录本地版本。

## 目标

降低 macOS 常驻内存，同时不牺牲万级文档的索引速度与搜索响应；只维护 macOS（M 系列）体验。

## 已确认

### 旧诊断版实测（15,791 篇文档）

- 操作并搜索后 GC 存活堆：`100.6 MB`，空闲 25 分钟后仍为 `100.6 MB`，没有持续泄漏。
- `HeapSys`：`225 MB`；其中 `VM_ALLOCATE` 约 `199 MB`，是 Go 堆已映射未归还的空间。
- `footprint` 在 `271–339 MB` 间波动；`IOSurface` 19–58 MB、IOAccelerator graphics 最多约 54 MB，属于窗口合成缓冲，不是索引正文。
- 旧堆里 `search.RefreshToCache` 约 45.6 MB，同时存在旧索引未及时释放的问题。
- 索引正文全部在磁盘 `search-cache.bin`：`inlineTextBytes=0`，正文 `73.1 MB`，缓存文件约 `77.9 MB`。
- 一次会话累计分配：搜索摘要约 `0.94 GB`、`image.NewRGBA` 约 `0.54 GB`、缓存读取约 `0.53 GB`、`pageStyle` 约 `0.13 GB`。

### 当前代码的真实索引实测

用真实 `spaces.json` 和全部 15,791 篇文档，冷建索引到临时缓存：

- 索引存活堆：`14.0 MB`（`HeapSys 99.2 MB`，已 `FreeOSMemory`）。
- 冷建索引：`25.8 s`；`DiskCacheBytes 77.9 MB`，`InlineTextBytes 0`。
- 真实查询（每题 5 次取平均，命中上限 5）：
  - `项目`：35.8 ms，1,505 allocs
  - `会议`：32.3 ms，453 allocs
  - `2026`：20.2 ms，10,485 allocs
  - `ArcMD`：70.8 ms，68 allocs
  - `项目 进度`：66.3 ms，120,490 allocs（最慢路径，后续可优化逐行找摘要锚点）

### v3 运行实测（缓存已升级到 v3 后重启）

- 空闲态 `footprint`：`187 MB`（旧版 264–339 MB）。
- Go GC 后存活堆：`32.1 MB`（旧版 100.6–123 MB）。
- `HeapSys`：`78.8 MB`（旧版 225–355 MB）。
- RSS：`177–179 MB`（旧版 479–515 MB）。
- 索引统计仍为 15,791 篇、正文 0 常驻、磁盘缓存 77.9 MB。
- 之前操作后曾有 6 份索引同时被页脚/搜索派生缓存持有；改为索引换代时清理所有派生引用后，只剩 1 份。

### 21:07 操作后实测（旧测试版二进制）

- `footprint`：`398 MB`；RSS 约 `590 MB`；`HeapSys`：`422.5 MB`。
- GC 后存活堆：`184.8 MB`；搜索索引仍只占约 `3.3 MB`。
- 结论：这次增长来自编辑器排版 / 语法高亮 / 预览缩略图，不是索引。
- 主要占用：`ui.context.alloc` 33.77 MB、`text.System.paragraph` 28.44 MB、`engine.lookState` 21.08 MB、`lexLine.func1` 20.14 MB、`slices.Clone[[]ui.Span]` 17.41 MB、`docPreview` 6.59 MB。

### 21:50 操作后实测（64 KB 高亮上限 + 缩略图纯文本）

- `footprint`：`302–310 MB`（上一版 398–408 MB），峰值 `337 MB`（上一版 509 MB）。
- GC 后存活堆：`64.0 MB`（上一版 145.7 MB，更早 184.8 MB）。
- `HeapSys`：`139.0 MB`；`Sys`：`151.8 MB`；RSS 约 `279–288 MB`。
- 搜索索引仍约 `3.3 MB`；`htmlViews=3`（3 个 WKWebView 的原生内存不在 Go 堆里）。
- 剩余 Go 占用：`engine.lookState` 13.5 MB、`context.alloc` 5.9 MB、`RefreshToCache` 5.6 MB、`text.paragraph` 5.0 MB、`LoadCache` 4.5 MB、`fileWatchScan.set` 3.1 MB、`image.NewRGBA` 2.35 MB。
- 90 秒空闲后 `footprint` 自动降到约 `272.7 MB`，说明 Go 会缓慢归还，但不够快。

### 22:14–22:16 操作后实测（加入 45 秒闲置堆归还）

- 操作后立即：`footprint` `284.9 MB`，峰值 `344.6 MB`，GC 后存活堆 `60.0 MB`。
- `HeapReleased` 从 7 MB 升到 `36.1 MB`，说明闲置归还已生效；`HeapIdle` `64.8 MB`。
- 空闲 1 分钟后：`footprint` 降到 `237.3 MB`；再采样在 `196–274 MB` 间波动，RSS 稳定约 `268–270 MB`。
- 波动来自 `IOAccelerator (graphics)` 与 `IOSurface`（窗口合成缓冲，50–90 MB，可回收），不是索引或文档正文。
- 对比优化前：操作后 RSS 约 `590 MB`、`footprint` `398 MB`、GC 存活堆 `184.8 MB`；现在分别约 `270 MB`、`196–275 MB`、`60 MB`。

## 本轮改动

- `internal/search/search.go`：流式判断索引根是否变化；搜索只保留前 `limit` 个命中；磁盘正文直接生成摘要；UTF-8 精确匹配、ASCII 折叠、CJK 预筛选；`nameOnly` 文档不读正文、不参与正文搜索/双链/标签。
- `internal/search/cache.go`：缓存格式 v3；读取缓冲上限 4 MB；记录 `nameOnly`。
- `internal/app/search.go`：索引替换后清掉 `hitsKey`/`overlay` 对旧索引的引用，再 `debug.FreeOSMemory()`；旧代码在替换前释放，旧索引仍被引用，实际回收不了。
- `internal/app/search.go`：索引换代时无条件清掉 `hitsKey`、`liveBase`/`overlay` 和所有常驻文档的页脚索引；这些缓存可能指向旧索引的派生 overlay，只比较基础指针会漏掉。
- `internal/prefs` + `internal/app/searchsettings.go`：`设置 › 通用 › 搜索索引` 支持仅索引文件名的文件夹与后缀，保存后后台重建。
- `internal/app/theme.go` + `internal/editor/style.go`：页面颜色表缓存，覆盖时按需复制，避免每帧重建 map。
- 诊断：`SIGUSR1` 写 JSON + pprof，默认 `<ConfigDir>/memory-profiles`，可用 `ARCMD_MEM_PROFILE_DIR` 覆盖。
- `internal/editor/highlight.go`：超过 64 KB 的代码块跳过全量语法高亮，只生成一个纯文本 span；单块最多 4 万个着色片段，避免 `lexLine` 与 span 克隆长期驻留。
- `internal/editor/virtualize.go`：代码词法缓存地图最多 16 项、总计约 3.2 万个片段，超出时清空，防止随文档数量无限增长。
- `internal/app/preview.go`：悬停缩略图编辑器缓存从 8 份降为 4 份。
- `internal/editor/view.go` + `internal/app/preview.go`：新增 `Options.PlainCode`，悬停缩略图以纯文本绘制代码块，不再保留语法高亮 span。
- `internal/app/heap_release.go`：每 45 秒检查一次，若 `HeapIdle >= 32 MB` 就 `debug.FreeOSMemory()`，把峰值后闲置的 Go 堆页归还系统。

## 已验证

- `gofmt -l .`、`go vet ./...`、`go test ./...` 全部通过。
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./...` 与 Windows ARM64 交叉编译通过。
- 合并上游 v0.6.1 后重新通过上述检查；`internal/app` 全量测试 269.1s。
- 修复空间书桌切换回来后标签页自动重开文档的问题，`TestSpaceHomeDraftsFollowTheirSpace` 通过。
- 标签页保留编辑器时，图片自动保存测试先关闭标签再重开，验证磁盘 Markdown 仍解析为图片块。
- 新增 `TestSearchIndexSwapDropsStaleCaches`，验证刷新后旧索引缓存引用被清掉。
- 修复 `internal/editor/highlight.go` 中孤立 `<` 导致 `lexHTMLLine` 死循环，新增 `TestLexHTMLLoneLessThanAdvances`。
- 新增大代码块测试：640 KB Go 代码块只产生一个 plain span，且不写入 `codeLexCache`。
- 最新改动后已重新通过 `gofmt -l .`、`go vet ./...`、`go test ./...`（`internal/app` 179.9s）、Linux/Windows ARM64 交叉编译。
- v3 复测版已构建并 ad-hoc 签名验证：
  - `/Users/guoli/Desktop/ArcMD-memory-profile-v3/darwin-arm64/ArcMD.app`
  - 脚本：`run.sh`、`capture.sh`、`monitor.sh`、`README.md`

## 下一步

- 在真实 15,791 篇文档库上复测新版内存与搜索卡顿。
- 不自动退出或替换正在运行的 ArcMD，先征得用户同意。

## 待验证

- 2026-12-05 22:58 的转圈未能复现，也没有崩溃报告；旧构建当时主线程空闲、无对外网络连接。
- 当前安装的 1.6.1（PID 92206）尚未在真实 15,791 篇文档库上复测内存。
- 多关键词搜索的逐行摘要锚点仍是主要分配来源，若实测打字卡顿可继续优化。

## 约束

- 工作区有大量未提交改动，不要 reset/checkout，不要碰无关文件。
- 不 commit；不自动退出或替换正在运行的 ArcMD。
- 保持 `CGO_ENABLED=0`、Linux/Windows 交叉编译和领域包不依赖 UI 的约定。
- 只为 macOS 删除 build tag 排除的 Linux/Windows 实现不会降低 macOS 内存，不要做无效删除。
