# LegadoBox v1.0（Kindle 开源阅读管家）

单二进制 ARM32 静态编译，需已越狱 Kindle；同时兼容 `kindlehf` 与 `kindlepw2` 架构固件（含 KPW1 / KPW2 / KPW3 / Voyage / KPW5 / KPW6 / KT6 等）。

## 安装到 Kindle

1. 将 `legado-box/` 复制到 Kindle USB 根目录（`/mnt/us/legado-box/`）。
2. 如使用 KUAL：将 `extensions/legado-box/` 复制到 `/mnt/us/extensions/legado-box/`。
3. 如使用书库文档入口：将 `documents/LegadoBox.sh` 复制到 `/mnt/us/documents/LegadoBox.sh`。

## 使用方式

- 在 Kindle 书库点击 **「LegadoBox」**（或在 KUAL → `LegadoBox 开源阅读管家` 里开启）：
  - 点击书库中的 **「LegadoBox」** 会启动服务并展示访问二维码；若服务已在运行，再次点击仅重新展示二维码（关闭服务可在网页右上角菜单或 KUAL 中操作）。
  - KPW1 等老设备若未安装 Scriptlets，请直接从 KUAL → `LegadoBox 开源阅读管家` 启动。
  - 服务启动后，Kindle 屏幕中央会自动弹出访问**二维码**、`http://<Kindle_IP>:9527` 访问地址及默认 **4 位数字验证码**（可在管理页「访问安全」开关）。
  - 手机扫码或电脑浏览器打开即可：
    - 查看**设备状态与今日/累计阅读时长**、快速直达最近在读；
    - 管理**书架**（传书、搜索排序、修改书名作者、更换封面、下载本地原书、移除书籍）；
    - 管理**书源**（文件 / 粘贴 JSON / 链接导入、分组筛选、开关与批量操作、导出）；
    - 在**管理**页检查 **LegadoBox 在线更新**、升级/回退 `kindle-legado`、一键备份 `data/` 阅读数据、管理自定义壁纸（自动适配屏幕裁切）与自定义字体。
  - 默认 15 分钟无操作自动关闭服务并清理防火墙端口；可在网页右上角状态菜单或 KUAL 中切换为常驻后台模式。
