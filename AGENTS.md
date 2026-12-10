# LegadoBox 开发规范

## Git 分支与合并规则（必须遵守）

1. **禁止直接在 `main` 开发**：任何代码、样式、脚本、配置或文档变动，都必须先基于 `main` 拉取新分支再进行开发，不得直接在 `main` 分支上改动。
2. **按变动类型命名分支**：创建分支时根据实际变动类型选择对应前缀（简短英文/连字符描述主题）：
   - `feat/<topic>`：功能新增（如 `feat/legado-remote-control`）
   - `fix/<topic>`：Bug 修复（如 `fix/offline-banner-wrap`）
   - `perf/<topic>` 或 `refactor/<topic>`：性能优化、交互优化或重构
   - `docs/<topic>` / `chore/<topic>`：文档、构建流程或杂项维护
3. **等待用户指令再合并**：开发、测试与验证完成后，保持工作在当前开发分支；**未经用户明确指令“合并”，严禁擅自将开发分支合并回 `main` 或推送到远端**。单个分支经真机验证通过并获用户指令后应及时合并回 `main` 并清理已合并分支（避免多分支长期累积冲突）；正式发版由后续在 `main` 上推送 `v*` 标签触发。

## 测试包构建与版本号规范（必须遵守）

1. **测试包版本号必须随包名一致**：本地打测试包 `dist/legado-box-kindle-v<VER>.zip`（如 `legado-box-kindle-v2.0.0-pulse-finished-r3-20261209.zip`）时，编译必须通过 `-ldflags="-s -w -X main.AppVersion=<VER>"` 将完整测试版本号（去掉前缀 `v`，如 `2.0.0-pulse-finished-r3-20261209`）注入二进制，确保手动安装后网页端（`#selfCurVer`）与 `/api/status` 直接显示当前运行的测试包标识。
2. **不改源码常驻版本号与正式安装文档**：测试包只通过 `-ldflags -X main.AppVersion=...` 注入，不要为了测试包临时改动 `main.go`、`web/index.html`、`config.xml` 或 `kindle-server/kindle-pkg/INSTALL.md` 里的正式版本号与更新日志；`self_update.go` 的 `compareSemver` 会自动忽略 `-` 后缀，不影响线上正式版升级判断。
3. **保持旧内核构建工具链一致**：Kindle ARM32 测试包统一使用 Go `1.22.x` + `build-patches/defs_linux_arm.go` overlay 编译（与 `.github/workflows/release.yml` 一致）。

## 正式发版与更新日志规范（必须遵守）

1. **同步更新版本号文件**：正式发版统一更新 8 处版本号（`kindle-server/main.go`、`kindle-server/kindle-pkg/extensions/legado-box/config.xml`、`kindle-server/kindle-pkg/INSTALL.md`、`kindle-server/web/index.html`、`setup-kit/README.md`、`setup-kit/install-mac-linux.sh`、`setup-kit/install-windows.bat`、`setup-kit/scripts/install-windows.ps1`），并单独提交 `chore(v<VER>): 升级版本号至 <VER>`。
2. **更新日志面向普通用户、精简易懂**：
   - 更新日志需**同步写入**两处：`v<VER>` annotated tag 说明（`.github/workflows/release.yml` 会自动读取生成 Release Notes）以及 `kindle-server/kindle-pkg/INSTALL.md` 的 `## 更新日志` 顶部（测试包无需修改）；
   - 保持精简（小版本一般 3–5 条，每条一句话），只写用户能直接感知的新功能、体验改进和问题修复。
   - **少用或避免技术性用语**：不要出现接口名、字段名、JSON/schema、函数/结构体名、CRDT、mtime、缓存键、构建参数等内部实现细节，改用普通读者一眼能懂的日常表述。
3. **发版后核验**：推送 `main` 和 `v<VER>` 标签后，确认 GitHub Actions 构建与 Release 发布成功。

## UI 设计规范：做减法原则（必须遵守）

1. **导航层级封顶**：主导航保持现有 4 个一级分页（`状态` / `书架` / `书源` / `管理`），新增功能优先融入已有语义入口，禁止为单一新能力新增第 5 个主分页或第 3 层嵌套菜单。
2. **首屏只留高频主路径**：页面主区域只保留日常高频核心操作；低频配置、网络代理、诊断工具、高级开关一律收入弹窗或默认折叠区（`▸ 高级选项`），禁止把全部参数平铺堆砌到主页面。
3. **控件与卡片信息密度从严**：
   - 搜索栏下方不堆叠多行筛选条，最多保留 1 个高频筛选控件；非高频过滤条件默认裁剪。
   - 列表卡片单条信息不超过 2 行（主标题 + 1 行合并副信息）和 1 个主操作按钮，不塞入评分、简介摘录、出版社、ISBN 或多按钮组。
4. **状态内联化，减少打断**：下载、导入、测活等短时任务状态直接在触发按钮或状态胶囊内联演进（如 `下载` → `42%` → `导入中…` → `已入书架`），不弹出阻塞式全屏进度弹窗。
5. **未启用即隐形**：可选外部能力（如 Z-Library、WebDAV 等）在未配置时，不在「状态」「书架」等核心主页面刷存在感，仅在自身入口呈现极简空态引导。
6. **文案克制**：减少大段说明与小字堆砌；能用简短标签（如 `余 9/10`、`EPUB`）表达的状态不写整句提示。
