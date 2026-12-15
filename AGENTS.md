# LegadoBox 开发规范

## Git 分支与合并规则（必须遵守）

1. **禁止直接在 `main` 开发**：任何代码、样式、脚本、配置或文档变动，都必须先基于 `main` 拉取新分支再进行开发，不得直接在 `main` 分支上改动。
2. **按变动类型与端别命名分支**：创建分支时根据实际变动类型选择对应前缀，并尽量标明端别（如 `android-*` / `kindle-*`）：
   - `feat/<scope>-<topic>` / `feat/<topic>`：功能新增（如 `feat/android-offline-watch`、`feat/kindle-legado-050`）
   - `fix/<scope>-<topic>` / `fix/<topic>`：Bug 修复（如 `fix/android-status-refresh`、`fix/kindle-offline-banner`）
   - `perf/<scope>-<topic>` 或 `refactor/<scope>-<topic>`：性能优化、交互优化或重构
   - `docs/<topic>` / `chore/<topic>`：文档、构建流程或杂项维护
3. **按端拆分分支与提交（Monorepo 边界）**：
   - `android-app/` 与 `kindle-server/` 保持在同一仓库便于对齐协议与打包，但日常开发须按端拆分支：单端需求只在对应分支修改对应目录，不把互不相关的 box安卓端与 Kindle 端改动混在同一分支或工作区。
   - 确需跨端联动的需求（如新增接口、认证或 JS Bridge 改动），可在同一功能分支开发，但范围须聚焦于该单一需求，并尽量按端或按模块拆分提交。
4. **等待用户指令再合并**：开发、测试与验证完成后，保持工作在当前开发分支；**未经用户明确指令“合并”，严禁擅自将开发分支合并回 `main` 或推送到远端**。单个分支经真机验证通过并获用户指令后应及时合并回 `main` 并清理已合并分支（避免多分支长期累积冲突）；正式发版由后续在 `main` 上推送 `v*` 标签触发。

## 沟通与执行节奏规范（必须遵守）

文档、界面、更新日志和沟通中统一使用「box安卓端」。

1. **选定方案且附带问题时先答后改**：当用户在选择某一方案的同时还提出了额外问题时，**必须先完整回答问题并等待用户确认后再执行代码修改**，禁止边回答边直接改代码。
2. **改完代码不主动打包**：完成代码修改与本地验证后，**禁止主动编译打包或交付**，除非用户明确指令“打包”或“打包交付”。

## 测试包构建与版本号规范（必须遵守）

1. **测试包版本号必须随包名一致**：本地打测试包 `dist/legado-box-kindle-v<VER>.zip`（如 `legado-box-kindle-v2.0.0-pulse-finished-r3-20261209.zip`）时，编译必须通过 `-ldflags="-s -w -X main.AppVersion=<VER>"` 将完整测试版本号（去掉前缀 `v`，如 `2.0.0-pulse-finished-r3-20261209`）注入二进制，确保手动安装后网页端（`#selfCurVer`）与 `/api/status` 直接显示当前运行的测试包标识。
2. **不改源码常驻版本号与正式安装文档**：测试包只通过 `-ldflags -X main.AppVersion=...` 注入，不要为了测试包临时改动 `main.go`、`web/index.html`、`config.xml` 或 `kindle-server/kindle-pkg/INSTALL.md` 里的正式版本号与更新日志；`self_update.go` 的 `compareSemver` 会自动忽略 `-` 后缀，不影响线上正式版升级判断。
3. **保持旧内核构建工具链一致**：Kindle ARM32 测试包统一使用 Go `1.22.x` + `build-patches/defs_linux_arm.go` overlay 编译（与 `.github/workflows/release.yml` 一致）。
4. **打包前必须先核对 `dist/` 最新版本号**：每次打 Kindle 测试包（`legado-box-kindle-v*.zip`）或 box安卓端 APK（`legado-box-android-v*.apk`）前，**必须先实时扫描 `dist/` 目录**（如 `ls -lt dist/ | head -n 20`），确认当前最高版本号及 `r<N>` 递增序号（以及 `android-app/app/build.gradle.kts` 中的最新 `versionCode`/`versionName`），在此基础上顺延递增，严禁仅凭对话记忆推断版本号。
5. **仅在用户明确要求时打包**：代码修改与单测通过后保持待命，严禁未经用户明确指令擅自打包或交付。

## 日常验证入口

[开发与测试](README.md#开发与测试)列出三套 CI 的依赖和本地命令。box安卓端运行 `testDebugUnitTest lintDebug`。Web 使用 [Go 临时服务](kindle-server/web_interaction_test.go)和 [Chromium 触屏测试](tests/web/interactions.test.mjs)，测试依赖放在 `tests/web/`，避免嵌入设备程序。交互报告应区分桌面浏览器模拟与 box安卓端的 WebView 真机结果。

## 正式发版与更新日志规范（必须遵守）

1. **推标签前全量测试硬门禁**：推送 `v*` 标签前，必须在 `kindle-server/` 执行 `go test -count=1 ./...` 并确认 **0 失败**（不得跳过或忽略看似与本次改动无关的旧用例失败，须先修通再打标签），同时确认 `main` 最近一次 CI 检查已通过。
2. **同步更新版本号文件**：正式发版统一更新 8 处版本号（`kindle-server/main.go`、`kindle-server/kindle-pkg/extensions/legado-box/config.xml`、`kindle-server/kindle-pkg/INSTALL.md`、`kindle-server/web/index.html`、`setup-kit/README.md`、`setup-kit/install-mac-linux.sh`、`setup-kit/install-windows.bat`、`setup-kit/scripts/install-windows.ps1`），并单独提交 `chore(v<VER>): 升级版本号至 <VER>`。
3. **更新日志面向普通用户、精简易懂**：
   - 更新日志需**同步写入**两处：`v<VER>` annotated tag 说明（`.github/workflows/release.yml` 会自动读取生成 Release Notes）以及 `kindle-server/kindle-pkg/INSTALL.md` 的 `## 更新日志` 顶部（测试包无需修改）；
   - 保持精简（小版本一般 3–5 条，每条一句话），只写用户能直接感知的新功能、体验改进和问题修复。
   - **少用或避免技术性用语**：不要出现接口名、字段名、JSON/schema、函数/结构体名、CRDT、mtime、缓存键、构建参数等内部实现细节，改用普通读者一眼能懂的日常表述。
4. **发版后核验**：推送 `main` 和 `v<VER>` 标签后，确认 GitHub Actions 构建与 Release 发布成功。

## UI 设计规范：做减法原则（必须遵守）

1. **导航层级封顶**：主导航保持现有 4 个一级分页（`状态` / `书架` / `发现` / `管理`），新增功能优先融入已有语义入口，禁止为单一新能力新增第 5 个主分页或第 3 层嵌套菜单。
2. **首屏只留高频主路径**：页面主区域只保留日常高频核心操作；低频配置、网络代理、诊断工具、高级开关一律收入弹窗或默认折叠区（`▸ 高级选项`），禁止把全部参数平铺堆砌到主页面。
3. **控件与卡片信息密度从严**：
   - 搜索栏下方不堆叠多行筛选条，最多保留 1 个高频筛选控件；非高频过滤条件默认裁剪。
   - 列表卡片单条信息不超过 2 行（主标题 + 1 行合并副信息）和 1 个主操作按钮，不塞入评分、简介摘录、出版社、ISBN 或多按钮组。
4. **状态内联化，减少打断**：下载、导入、测活等短时任务状态直接在触发按钮或状态胶囊内联演进（如 `下载` → `42%` → `导入中…` → `已入书架`），不弹出阻塞式全屏进度弹窗。
5. **未启用即隐形**：可选外部能力（如 Z-Library、WebDAV 等）在未配置时，不在「状态」「书架」等核心主页面刷存在感，仅在自身入口呈现极简空态引导。
6. **文案克制**：减少大段说明与小字堆砌；能用简短标签（如 `余 9/10`、`EPUB`）表达的状态不写整句提示。

## 性能与耗电优化记录及开发红线（必须遵守）

**不增加 Kindle 功耗的改动直接实施，无需用户确认。** 下列受保护路径用于提示检查范围。即使修改这些文件，只要评估后确定不会增加 Kindle 功耗，也直接修改并验证。例如，网页样式、弹窗动画、版本号格式和按钮布局仅在浏览器或 box安卓端处理，且不增加 Kindle 请求或计算量时，无需确认。

涉及后台常驻协程、定时轮询、图像编解码、`/tmp` 缓存、进程扫描、网络探测或休眠逻辑时，先核对 Kindle 端的执行频率、计算量和唤醒行为。只有可能增加 Kindle 功耗或评估后仍无法排除风险时，才在修改前说明耗电、唤醒、CPU 和内存影响，待用户确认。已确认的同一范围无需重复询问。

以下优化基于 2026-12-11 的 KT6 真机日志和 502.7M 老机型特性，后续改动应保留这些优化。

1. **休眠感知与低功耗静默（`power_watch*.go`、`mdns.go`、`main.go`、`sys_linux.go`、`self_update.go`、`sync_handlers.go`、`importer.go`、`calendar_auto.go`）**
   - 通过 `lipc-wait-event` 监听 `goingToScreenSaver` / `readyToSuspend` / `outOfScreenSaver`（忽略黑屏 RTC 唤醒 `wakeupFromSuspend`），休眠期间挂起 mDNS 组播响应（`mdnsSrv.Suspend()`）并放宽/跳过自动更新、同步生命周期与收件箱清理轮询。
   - `mdns.go` 先过滤无关局域网 mDNS 包再用 `platformStaticModelCode()`；`platformWlanIP()` 仅在 `net.Interfaces()` 失败时才回退 shell 命令；`Wi-Fi` 无 IP 时跳过 `iwgetid`/`wpa_cli`；`calendar_auto.go` 仅在事件监听不可用时才轮询 `powerd`。
   - `manual` + `autoStartWithLegado` 模式下，休眠期允许按 wall-clock `idleTimeout` 自动退服，不再因 `Legado` 锁屏未退出而变相永久常驻。
2. **小票渲染、系统屏保与缓存生命周期（`receipt_auto.go`、`screensaver_sync.go`、`handlers.go`、`main.go`）**
   - 阅读小票默认冷却拉长至 `600s`，切书防抖 `20s`、退出防抖 `8s`；`screensaver_sync.go` 对尺寸匹配的 PNG 直接原子拷贝/复用，跳过二次解码与 PNG 重编码；小票渲染完成后仅调用 `invalidateWallpaperStatusCache()`，避免打废全量状态缓存。
   - 手动启用/刷新小票并在写入 `wallpaper` 配置后同步刷新 `receiptWatchSig`，避免 1 秒后重复 `poll` 双重渲染。
   - 进入休眠（`setDeviceSleeping(true)`）时强制清理字体缓存、`evictReceiptPaperCardCache()`、`receiptPNGData` 并调用 `debug.FreeOSMemory()`；同时调用 `platformCleanupWorkerCache()` 立即回收 `/tmp/legado-box-worker-bin`（~10 MB）。
   - 非 `current_book` 样式、关闭小票、切换至日历或退出服务时清理 `/tmp/legado-box-receipt-*.raw`（~4.5 MB）。
3. **接口轻量化与双端降频（`main.go`、`sync_handlers.go`、`discovery.go`、`web/app.js`、`MainActivity.java`）**
   - `/api/sync/info` 与 UDP 发现响应改走轻量 `snapshotPeerSummary()`，严禁触发 `ListBackups`、`listBooksInDir`、全量批注统计、`cachedLegadoUsageBytes` 等重型目录扫描；`snapshotStatus()` 目录缓存 `dirTTL` 提高至 `60s`。
   - Web 前端 `startPolling()` 间隔 `12s`；box安卓端 `ACTIVE_PROBE_INTERVAL_MS` 设为 `10s`（且 `isDeviceReachable` 优先走极轻量的 `/api/health`）。
4. **电量采样与老机型兼容性（`battery_history.go`、`telemetry.go`、`sys_linux.go`）**
   - `watchBatteryHistory()` 休眠期跳过采样与写盘，唤醒时补采一次。
   - `telemetry.go` 兼容 Linux 3.0.35 无 `MemAvailable:` 时的可用内存估算及老 PMIC 华氏度电池温度换算。
