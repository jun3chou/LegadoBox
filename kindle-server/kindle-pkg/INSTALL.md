# LegadoBox 2.0（Kindle 开源阅读管家）

## 安装到 Kindle

1. 将 `legado-box/` 复制到 Kindle USB 根目录（`/mnt/us/`）。
2. 如使用 KUAL：将 `extensions/legado-box/` 复制到 `/mnt/us/extensions/`。
3. 如使用书库文档入口：将 `documents/LegadoBox.sh` 复制到 `/mnt/us/documents/`。

## 使用方式

- 在 Kindle 书库点击 **「LegadoBox」**（或在 KUAL 里点击开启）：
  - 服务启动后，Kindle 屏幕中央会自动弹出访问**二维码**（下方显示 `http://<Kindle_IP>:18951` 和 `http://legado.local:18951`）。
  - 手机扫码或电脑浏览器打开即可管理开源阅读书架、传书、传书源、查看 Kindle 状态、管理休眠壁纸/字体以及一键更新与回退 `kindle-legado`。
  - 默认 15 分钟无操作自动关闭服务并清理防火墙端口；也支持切换为低功耗常驻模式。
