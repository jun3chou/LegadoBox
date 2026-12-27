# 贡献指南

感谢关注和参与 LegadoBox！本项目采用 [AGPL-3.0](LICENSE) 开源协议，提交 PR 即视为同意你的贡献在相同协议下分发。

## 仓库结构（Monorepo）

| 目录 | 说明 |
| --- | --- |
| `kindle-server/` | Go 服务端与嵌入的 Web 前端（`kindle-server/web/`），编译为 Kindle ARM32 静态二进制 |
| `android-app/` | LegadoBox 手机版（Android 8.0+，原生层 + WebView + 本地离线阅读器） |
| `setup-kit/` | 跨平台初次安装脚本与部署说明 |
| `tests/` | Mac 本机模拟器与 Playwright 触屏交互测试 |

**按端拆分 PR**：单端需求请只修改对应目录，不要把互不相关的 Kindle 版与安卓版改动混在同一个 PR 中；确实需要跨端联动（接口、认证、JS Bridge）时，请在 PR 描述中说明影响范围。

## 开发原则

### 1. Kindle 功耗与内存红线

LegadoBox 运行在老款及低内存（如 502.7 MB）Kindle 上，改动涉及以下路径时请格外注意：

- **休眠感知**：通过 `lipc-wait-event` 响应休眠/唤醒事件，休眠期间应挂起 mDNS、跳过或放宽后台轮询与采样，并回收 `/tmp` 临时缓存。
- **避免无谓轮询与唤醒**：不要新增高频后台定时器、重复的目录/书架全量扫描或无谓的图像二次编解码。
- **轻量接口**：`/api/health`、`/api/sync/info` 与 UDP 发现响应应保持轻量，不触发全量书架、备份或批注扫描。
- **老机型兼容**：保持 Go 1.22 + `build-patches/defs_linux_arm.go` overlay 以兼容旧内核（如 Linux 2.6.31 / 3.0.35）。

如果 PR 可能增加 Kindle 功耗、唤醒频率、CPU 或内存占用，请在 PR 描述中说明影响与实测数据。

### 2. UI 设计做减法

- 保持现有 4 个一级分页（`状态` / `书架` / `发现` / `管理`），优先复用已有语义入口。
- 首屏只保留高频核心操作；低频参数、代理、诊断工具收入弹窗或默认折叠区。
- 下载、导入、测活等短时状态优先在按钮或胶囊内联更新，避免全屏阻塞弹窗。
- 可选外部能力（如 Z-Library、Kmoe、WebDAV）在未配置时不在核心主页面刷存在感。

## 本地开发与验证

Mac 上可双击 `scripts/box-sim.command` 启动本机模拟器，访问 `http://localhost:9527/` 调试前端页面。

提交 PR 前请按改动范围运行相应检查：

```sh
# Kindle Go 服务端
(cd kindle-server && go test -count=1 ./...)

# Mac 模拟器 HTTP 测试
(cd kindle-server && go test -tags=boxsim -count=1 -run '^TestMacSimHTTP$' .)

# ARM32 静态构建检查（需 Go 1.22.x）
(cd kindle-server && \
  GOROOT_DIR="$(go env GOROOT)" && \
  OVERLAY_JSON="$(mktemp)" && \
  trap 'rm -f "$OVERLAY_JSON"' EXIT && \
  printf '{"Replace":{"%s/src/runtime/internal/syscall/defs_linux_arm.go":"%s/build-patches/defs_linux_arm.go"}}\n' "$GOROOT_DIR" "$PWD" > "$OVERLAY_JSON" && \
  CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -overlay "$OVERLAY_JSON" -trimpath -o /dev/null .)

# LegadoBox 安卓版
gradle --no-daemon -p android-app testDebugUnitTest lintDebug

# Web 脚本语法与交互测试
for script in kindle-server/web/*.js tests/web/*.mjs android-app/app/src/main/assets/reader/*.js android-app/app/src/main/assets/shelf/*.js; do node --check "$script" || exit 1; done
npm --prefix tests/web ci --ignore-scripts
npm --prefix tests/web run install-browser
npm --prefix tests/web test
(cd tests/web && node --test shelf-home.test.mjs shelf-batch-visibility.test.mjs medal-rules.test.mjs)
```

请在 PR 中明确区分哪些项通过了本地模拟/单测，哪些项已在 Android 或 Kindle 真机验证，哪些尚未测试。

## 合规要求

- 请勿提交个人凭据、签名证书（`*.jks` / `*.keystore`）、Token、私人路径或真实用户数据。
- 请勿在代码或配置中硬编码受版权争议站点的默认域名、受保护内容或抓取规则。
