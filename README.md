# LegadoBox v1.0 — Kindle 开源阅读管家

无需安装手机 APK、免 PIN 码、浏览器打开即用的局域网 Kindle 开源阅读伴侣工具，适配手机（Android / iPhone）与桌面浏览器。单二进制 ARM32 静态编译，兼容 `kindlehf` 与 `kindlepw2` 固件架构。

## 核心功能

- **零安装自适应网页端**：纯白极简设计，支持**浅色模式 / 深色模式 / 自动**三态主题，四分页支持 URL Hash 与刷新记忆、平滑动画与单实例底部 Toast，支持 PWA 添加到手机桌面。
- **屏幕二维码 + 4 位验证码安全访问**：开启服务后 Kindle 屏幕中央自动绘制高清扫码卡片与 4 位数字验证码（默认开启，可在「管理 → 访问安全」中切换免密或刷新验证码），默认端口 `9527`；网页右上角状态胶囊支持一键复制局域网 `IP:Port`、切换「15 分钟无操作自动退出 / 低功耗常驻后台」及远程关闭服务。
- **「设备 + 阅读」双卡状态仪表盘**：
  - **设备卡**：精准识别 Kindle 中文型号与代号（含 2024 款 `KT6` Kindle 青春版等）、固件、内核、运行时间、开源阅读版本，以及 2×2 内嵌硬件小格（电池/温度、Wi-Fi 信号、内存负载、存储与开源阅读占用）。
  - **阅读卡**：同步 `kindle-legado` 真实阅读统计（今日阅读 / 累计阅读时长）与最近在读卡片，点击直接跳转书架。
- **开源阅读书架**：按真实书籍封面展示书架，支持按全部/本地/在线过滤、关键词搜索、排序切换（最近阅读 / 书名 / 进度），点击展开行内夹层修改书名与作者、上传自定义封面（自动按 3:4 居中裁切压缩）、下载本地原书与移除书籍（开源阅读运行时自动加锁保护）。
- **书源管理**：支持上传 JSON 文件（合并去重 / 覆盖）、粘贴 JSON 文本或填写 `http/https` 订阅链接直接导入、按分组筛选、单条启用/禁用开关、批量启用/禁用/删除当前筛选结果以及导出 `sources.json`。
- **管理与维护**：
  - **LegadoBox 版本**：通过 GitHub Releases（自动附带国内公共加速镜像与 SHA-256 校验）检查并一键在线自更新。
  - **开源阅读版本与备份**：一键上传 `kindle-legado-*.zip` 更新与历史备份回退，支持一键打包下载 `data/` 阅读数据备份（书架、进度、阅读时长、书源）。
  - **自定义壁纸**：上传前自动按 Kindle 屏幕比例居中裁切压缩，点击大图支持「墨水屏灰度预览」与当前使用中标识。
  - **自定义字体**：自动解析 OpenType/TrueType `name` 表优先展示中文名称，并支持网页端按需加载样字与 Emoji 预览。

## 安装文件与部署

- [legado-box-kindle-v1.0.0.zip](file:///d:/Agent/kindle/dist/legado-box-kindle-v1.0.0.zip)：Kindle 端安装包（含 ARM32 静态服务 `legado-box`、KUAL 扩展入口 `extensions/legado-box/`、书库文档入口 `documents/LegadoBox.sh`）
- [install-to-kindle.ps1](file:///d:/Agent/kindle/dist/install-to-kindle.ps1)：电脑端一键部署脚本（支持 `-Mode mtp` USB 传输或 `-Mode ssh` 无线部署）
- [.github/workflows/release.yml](file:///d:/Agent/kindle/.github/workflows/release.yml)：推送 `v*` 标签后自动测试、交叉编译 ARM32 并发布 GitHub Release（附 SHA-256）
