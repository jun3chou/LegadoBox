# LegadoBox v2.0 — Kindle 开源阅读管家

无需安装手机 APK、免 PIN 码、免记 IP，浏览器打开即用的局域网 Kindle 开源阅读控制台，兼容手机（Android / iPhone）与电脑浏览器。

## 核心功能

- **零安装自适应网页端**：纯白极简风格，支持**纯白 / 暗黑 / 跟随系统**自动切换，所有页面切换、胶囊指示器、弹窗、折叠面板均带平滑动画，支持 PWA 添加到手机桌面。
- **屏幕二维码 + `legado.local` 自动解析**：开启服务后 Kindle 屏幕直接绘制高清扫码卡片，并内置轻量 mDNS 响应器（`http://legado.local:18951`，仅被动响应，常驻几乎不耗电）。
- **Kindle 本机状态仪表盘**：实时读取并展示机型、固件版本、内核、屏幕分辨率、运行时间、电池电量/温度/充电状态、存储空间、内存与负载、Wi-Fi SSID/IP/信号强度，以及 `kindle-legado` 版本与运行状态。
- **开源阅读书架**：按真实书籍封面逐本展示开源阅读书架（`kindle-shelf.json`）、阅读章节与进度、阅读摘录与本地原书下载；支持拖拽/批量传书到待导入书箱。
- **书源管理**：上传合并去重或覆盖 `sources.json`，支持关键词搜索、单条删除和导出。
- **阅读版本维护与个性化**：一键上传新版 `kindle-legado-*.zip` 更新与历史备份回退、一键打包下载 `data/` 数据备份、休眠壁纸预览上传和自定义字体管理。

## 安装文件

- [legado-box-kindle-v2.0.0.zip](file:///d:/Agent/kindle/dist/legado-box-kindle-v2.0.0.zip)：Kindle 端安装包（含 ARM32 静态编译服务 `legado-box`、KUAL 入口、书库文档入口）
- [install-to-kindle.ps1](file:///d:/Agent/kindle/dist/install-to-kindle.ps1)：电脑端一键部署脚本（支持 `-Mode mtp` 或 `-Mode ssh`）
