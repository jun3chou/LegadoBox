# LegadoBox

在同一个局域网里，用手机或电脑管理 Kindle 上的开源阅读（`kindle-legado`）。浏览器可以直接扫码使用。LegadoBox 手机版还支持离线阅读、设备发现、安装向导、多设备管理和音量键翻页。

[下载中心](https://github.com/legadobox/releases/releases) · [Kindle 安装与更新记录](kindle-server/kindle-pkg/INSTALL.md) · [开发与测试](#开发与测试)

## 选哪个版本

下表列出 2026-12-25 的正式版。后续版本以下载中心为准。

| 组件 | 安装文件 | 使用条件 |
| --- | --- | --- |
| [LegadoBox Kindle 版 v5.2.4](https://github.com/legadobox/releases/releases/tag/v5.2.4) | `legado-box-kindle-v5.2.4.zip` | 已越狱的 Kindle，支持 KUAL 或书库脚本入口，兼容 `kindlehf` 和 `kindlepw2` |
| [LegadoBox 安卓版 v2.1.4](https://github.com/legadobox/releases/releases/tag/android-v2.1.4) | `legado-box-android-v2.1.4.apk` | 可选，Android 8.0 及以上 |
| 开源阅读 | `kindle-legado`，已适配到 `0.7.1` | 阅读器和工具箱独立更新，书架、搜书和阅读统计依赖阅读器数据 |

## 第一次连接

1. 下载 LegadoBox Kindle 版 ZIP，完整解压。按原目录结构将 `legado-box/`、`extensions/legado-box/` 和 `documents/LegadoBox.sh` 放到 Kindle 用户存储根目录。升级已有安装时先退出正在运行的程序，备份设备数据。源码目录不含编译好的服务端。
2. 断开 USB 传输，连接 Wi-Fi。打开书库里的「开源阅读工具箱」，或在 KUAL → LegadoBox 启用服务。若使用另带安装脚本的部署包，可参考[跨平台安装说明](setup-kit/README.md)。
3. 让手机或电脑与 Kindle 接入同一局域网。扫描屏幕二维码，或在浏览器输入屏幕上的地址，默认端口为 `9527`。需要验证时输入屏幕显示的 4 位验证码。
4. 尚未安装阅读器时，进入「管理 → 设置 → 开源阅读」安装。已有书籍可在「书架」查看。默认模式下，15 分钟无操作后服务自动关闭。

## 常用入口

| 想做什么 | 从哪里进入 |
| --- | --- |
| 查看设备电量、今日阅读时长、月历和阅读报告 | 状态 |
| 传书、搜索书架、换源、改封面或汇总笔记 | 书架 → 书籍 / 笔记 |
| 搜书、粘贴书籍链接、查找漫画 | 发现 → 我的书源或已配置的服务 |
| 导入、筛选、启停或导出书源 | 发现 → 我的书源 → 管理书源 |
| 接入可选外部服务（Z-Library / Kmoe 等） | 发现 → 切换到对应服务 → 点击右上角「未配置」自行填写服务地址与凭据 |
| 设置阅读小票、日历或自定义休眠图片 | 管理 → 壁纸 |
| 浏览目录、上传和下载文件 | 管理 → 文件 |
| 设置字体、离线字典、局域网同步、WebDAV 同步或导入阅读数据 | 管理 → 设置 |
| 更新工具箱、更新阅读器或更改访问验证 | 管理 → 设置 → LegadoBox / 开源阅读 / 访问安全 |

**连不上时**，先检查 Kindle 是否已唤醒、工具箱是否还在运行，再核对屏幕上的地址。LegadoBox 手机版未自动发现设备时，可以直接扫码。升级后仍看到旧界面，可返回设备列表重新进入。使用浏览器时，刷新整页即可。

## 开发与测试

[Go 服务端](kindle-server/main.go) 将 [Web 页面](kindle-server/web/index.html) 嵌入同一个程序。[LegadoBox 手机版](android-app/app/src/main/java/cn/legadobox/companion/MainActivity.java) 在 WebView 中打开设备页面，原生层处理设备发现、安装和遥控。两端通过 [HTTP 接口](kindle-server/handlers.go) 协作。

Mac 上可双击 [box-sim.command](scripts/box-sim.command) 启动[本机模拟器](tests/simulator/README.md)。打开 [localhost:9527](http://localhost:9527/)，点顶栏「模拟」切换书架、设备和更新场景。修改网页后刷新即可，手机连接按需开启。

开发时按需验证本次改动，提交时检查范围、差异和语法，合入时核对提交、范围和冲突。正式发布预检在候选提交上统一执行下列完整检查，包括只发布一个平台的情况。普通 Go 单测不需要安装 Node 或浏览器。

| 相关工作流 | 环境 | 覆盖范围 |
| --- | --- | --- |
| [Kindle CI](.github/workflows/ci.yml) | Go 1.22.x | Go 单测和 ARM32 静态构建检查 |
| [LegadoBox 安卓版 CI](.github/workflows/ci-android.yml) | JDK 17、Gradle 8.13、Android SDK 35 | Debug 单测与 Android Lint |
| [Web CI](.github/workflows/ci-web.yml) | Go 1.22.x、Node.js 22、Chromium | 脚本语法和触屏交互，使用临时书架和本机 HTTP 服务 |

```sh
# Kindle
(cd kindle-server && go test -count=1 ./...)
# Mac 模拟器 HTTP 测试
(cd kindle-server && go test -tags=boxsim -count=1 -run '^TestMacSimHTTP$' .)
# ARM32 静态构建按 ci.yml 的 Verify ARM32 static build 步骤在 kindle-server/ 下执行

# LegadoBox 安卓版
gradle --no-daemon -p android-app testDebugUnitTest lintDebug

# Web，首次运行先安装锁定的依赖和测试浏览器
for script in kindle-server/web/*.js tests/web/*.mjs android-app/app/src/main/assets/reader/*.js android-app/app/src/main/assets/shelf/*.js; do node --check "$script" || exit 1; done
npm --prefix tests/web ci --ignore-scripts
npm --prefix tests/web run install-browser
npm --prefix tests/web test
(cd tests/web && node --test shelf-home.test.mjs shelf-batch-visibility.test.mjs medal-rules.test.mjs)
```

[Web 交互测试](tests/web/interactions.test.mjs) 使用独立的浏览器上下文，覆盖导航、书架搜索、升级刷新、地址换机、断线重连和失败反馈。测试使用临时数据，外部书源与在线更新请求由测试替代。LegadoBox 手机版的 WebView、USB 授权、实际墨水屏和休眠唤醒仍需真机验证。

```sh
# Kindle ARM32 静态构建（锁定 Go 1.22.x 以兼容老 Kindle 内核 Linux 2.6.31，配合 overlay 使用）
(cd kindle-server && \
  GOROOT_DIR="$(go env GOROOT)" && \
  OVERLAY_JSON="$(mktemp)" && \
  trap 'rm -f "$OVERLAY_JSON"' EXIT && \
  printf '{"Replace":{"%s/src/runtime/internal/syscall/defs_linux_arm.go":"%s/build-patches/defs_linux_arm.go"}}\n' "$GOROOT_DIR" "$PWD" > "$OVERLAY_JSON" && \
  CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -overlay "$OVERLAY_JSON" -trimpath -ldflags="-s -w" -o legado-box .)

# LegadoBox 安卓版构建（未配置 android-app/.signing/ 时自动回退为 debug 签名）
gradle --no-daemon -p android-app assembleRelease
```

三套日常 CI 仅在拉取请求命中对应路径时自动运行，也可在 GitHub Actions 中手动运行。推送 `main` 不会触发这三套检查。

推送 `v<版本>` 或 `android-v<版本>` 标签后，[发布工作流](.github/workflows/release.yml)会先运行对应端的单元测试，通过后再构建并发布。

## 开源协议与免责声明

- 本项目以 [GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE) 协议开源。仓库包含及依赖的第三方组件版权信息见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **免责声明**：LegadoBox 仅为局域网设备管理与阅读辅助工具，**不内置、不托管、不提供任何受版权保护的电子书、漫画、书源或第三方站点默认域名**。自定义书源、WebDAV、Z-Library、Kmoe 等可选外部集成均需用户自行填写合规服务地址与账号凭据，因使用第三方服务产生的版权与合规责任由用户自行承担。
- **安全边界**：Kindle 端服务面向受信任的家庭局域网（默认端口 `9527`，默认开启 4 位数字验证码），**请勿将端口暴露至公网**。详见 [SECURITY.md](SECURITY.md)。

欢迎阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 参与贡献。
