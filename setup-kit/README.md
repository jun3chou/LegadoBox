# LegadoBox v1.0.1 — 初次安装与跨平台部署包

> **面向人类用户 & AI Agent 的统一安装说明**  
> 无需在手机安装任何 App，局域网浏览器打开即用的 Kindle 开源阅读（`kindle-legado`）无线管理伴侣。  
> 默认监听端口 **`9527`** · 默认开启 **4 位数字验证码保护** · 单二进制 ARM32 静态编译（兼容 `kindlehf` / `kindlepw2`）。

---

## 一、快速安装（人类用户指南）

### 前置条件
1. Kindle 已越狱，且已安装 **KUAL**（推荐）或支持在书库运行 `.sh` 脚本（Scriptlet）。
2. 解压本压缩包到任意文件夹（**请先完整解压**，不要在压缩包预览窗口里直接双击脚本）。

### 1. Windows 一键安装
1. 用数据线将 Kindle 连接到电脑（或确保 Kindle 已开启 Wi-Fi SSH）。
2. 双击根目录下的 **`install-windows.bat`**。
3. 脚本会自动依次检测：
   - **传统 U 盘模式 Kindle**（识别盘符并自动拷贝校验）
   - **2024 新款 MTP 模式 Kindle**（如 2024 款 Kindle 青春版 `KT6` / 固件 `5.17+` 等无盘符机型）
   - 若未插线，会提示输入 Kindle 局域网 IP 进行 **SSH 无线安装**。

### 2. macOS 一键安装
- **方式 A（推荐，图形界面）**：双击 **`install-mac.command`**（首次若提示「无法验证开发者」，请右键该文件 →「打开」）。
- **方式 B（终端）**：打开「终端」，进入解压目录后执行：
  ```sh
  sh ./install-mac-linux.sh
  ```
> **macOS 提示（2024 新款 MTP Kindle）**：Kindle 固件 `5.17+` 改用 MTP 协议连接，macOS 默认不会将其挂载为 `/Volumes/Kindle` 磁盘。请二选一：
> 1. 使用开源工具 **OpenMTP** 或 **Android File Transfer** 将本包中的 `legado-box/`、`extensions/legado-box/`、`documents/LegadoBox.sh` 拖入 Kindle 根目录；
> 2. 在终端运行 `sh ./install-mac-linux.sh --mode ssh --host <Kindle_IP>` 通过 Wi-Fi SSH 一键安装。

### 3. Linux 一键安装
插上 Kindle 数据线后，进入解压目录执行：
```sh
sh ./install-mac-linux.sh
```
脚本会自动搜索 `/media`、`/run/media`、`/mnt` 下的 Kindle 挂载点并复制文件；也可加 `--mode ssh --host <Kindle_IP>` 进行无线部署。

### 4. 手动安装（所有系统通用）
直接把本压缩包里的以下 **3 项** 拷贝到 Kindle 存储根目录（即 `/mnt/us/`，和 `documents/`、`extensions/` 同级）：

| 本包内路径 | 复制到 Kindle 根目录位置 | 说明 |
|---|---|---|
| `legado-box/` | `/mnt/us/legado-box/` | 主程序 `bin/legado-box` 与启停脚本 `start.sh` |
| `extensions/legado-box/` | `/mnt/us/extensions/legado-box/` | KUAL 菜单入口（合并到已有 `extensions/` 目录） |
| `documents/LegadoBox.sh` | `/mnt/us/documents/LegadoBox.sh` | 书库文档快捷启动入口（合并到已有 `documents/` 目录） |

---

## 二、首次启动与使用

1. 安全弹出 USB 数据线后，在 Kindle 上任选一种方式启动：
   - **KUAL（推荐）**：打开 `KUAL` → `LegadoBox 开源阅读管家` → `开启/关闭 LegadoBox (15分钟自动关)`。
   - **书库入口**：在 Kindle 书库找到并点击 `LegadoBox` 文档。
2. 等待约 1~2 秒，Kindle 屏幕中央会自动弹出 **访问二维码**、访问地址 `http://<Kindle_IP>:9527` 以及 **4 位数字验证码（`PIN: X X X X`）**。
3. 用手机相机扫码或在电脑浏览器访问 `http://<Kindle_IP>:9527`，输入 Kindle 屏幕上的 4 位数字验证码即可进入管理界面：
   - **状态**：查看设备型号、电量/温度、Wi-Fi 信号、内存、存储及今日/累计阅读时长，点击最近在读直达书架。
   - **书架**：无线传书（自动调用 `kindle-worker` 解析入书架）、搜索排序、编辑书名与作者、上传裁切封面、下载原书。
   - **书源**：导入 JSON / 链接订阅、按启用状态与分组筛选、批量启用/禁用/删除、导出 `sources.json`。
   - **管理**：查看/切换 **4 位验证码访问安全**（若在家庭私密 Wi-Fi 可随时关闭恢复免密）、**Kindle 屏幕远程截图**、系统/开源阅读升级与备份、自定义休眠壁纸（裁切与墨水屏预览）与自定义字体预览。
4. 默认 **15 分钟无操作自动退出**并清理防火墙端口（节省电量）；也可在网页右上角状态菜单或 KUAL 中切换为 **常驻后台模式**。

---

## 三、AI Agent 自动化部署协议（Machine-Readable Protocol）

如果你是协助用户安装或升级 LegadoBox 的 AI Agent，请严格遵循以下规范与安全约束：

### 1. 文件映射与权限要求
- 包根目录包含 Kindle 载荷与跨平台脚本，全部二进制及脚本校验值位于 `SHA256SUMS.txt`。
- 目标映射关系（Kindle 用户分区根目录为 `/mnt/us`）：
  - `legado-box/bin/legado-box` -> `/mnt/us/legado-box/bin/legado-box`（ARMv7 ELF 静态二进制，SSH 部署时需 `chmod 0755`）
  - `legado-box/start.sh` -> `/mnt/us/legado-box/start.sh`（**必须保持 LF 换行**，SSH 部署时需 `chmod 0755`）
  - `extensions/legado-box/config.xml` -> `/mnt/us/extensions/legado-box/config.xml`（`0644`）
  - `extensions/legado-box/menu.json` -> `/mnt/us/extensions/legado-box/menu.json`（`0644`）
  - `documents/LegadoBox.sh` -> `/mnt/us/documents/LegadoBox.sh`（**必须保持 LF 换行**，SSH 部署时需 `chmod 0755`）

### 2. 推荐检测与非交互部署顺序
1. **优先检测 USB 大容量存储（Mass Storage）**，其次检测 **Windows MTP**，再次尝试 **SSH（默认端口 22）**；若旧版 LegadoBox 已在运行（如 `:18951` 或 `:9527` 且未开启 PIN），也可直接 `POST /api/self-update` 上传本 zip 包。
2. **Windows 非交互命令**：
   ```powershell
   # 自动探测 USB 盘符或 MTP（不暂停等待按键）
   powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\install-windows.ps1" -Mode auto -NoPause

   # 指定盘符
   powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\install-windows.ps1" -Mode usb -Drive E: -NoPause

   # 指定 SSH 无线部署并自动重启服务
   powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\install-windows.ps1" -Mode ssh -HostIp 192.168.31.150 -Password kindle -Restart -NoPause
   ```
3. **macOS / Linux 非交互命令**：
   ```sh
   # 自动探测 USB 挂载点
   sh ./install-mac-linux.sh --mode auto --yes

   # 指定挂载目录
   sh ./install-mac-linux.sh --mode usb --mount /Volumes/Kindle --yes

   # SSH 无线部署并自动重启服务
   sh ./install-mac-linux.sh --mode ssh --host 192.168.31.150 --user root --password kindle --restart --yes
   ```

### 3. 部署后校验（Verification）
- 安装前可用 `SHA256SUMS.txt` 校验文件完整性。
- 若通过 SSH 启动或重启了服务：
  1. `GET http://<Kindle_IP>:9527/api/auth/status` 应返回 `HTTP 200` 且包含 `"ok":true, "requirePin":true`。
  2. `GET http://<Kindle_IP>:9527/api/status` 在未验证 PIN 前应返回 `HTTP 401`。
  3. 当前有效 4 位验证码位于 Kindle `/tmp/legado-box.pin`（仅当 `requirePin` 为 `true` 且服务运行中时存在），同时已渲染在屏幕二维码卡片上。

### 4. 安全红线（Hard Constraints）
- **严禁**修改、覆盖或删除 `/mnt/us/kindle-legado/data/`、`/mnt/us/kindle-legado/inbox/` 或 `/mnt/us/documents/` 下的用户电子书与阅读数据。
- **严禁**对 `legado-box/start.sh`、`documents/LegadoBox.sh`、`install-mac-linux.sh`、`install-mac.command` 或 `scripts/uninstall.sh` 做 CRLF 转换（必须保持纯 LF）。
- 本压缩包同时兼容作为 LegadoBox 的离线自更新包（包含 `legado-box/bin/legado-box` 与 `legado-box/start.sh`）。

---

## 四、常见问题与卸载

- **忘记验证码怎么办？**
  - 方法 1：在 Kindle 打开 `KUAL` → `LegadoBox 开源阅读管家` → `显示扫码二维码`（或 `查看运行状态与二维码`），屏幕会重新显示当前 `PIN`。
  - 方法 2：连接电脑删除 `/mnt/us/legado-box/config.json`（或将其中的 `"requirePin"` 改为 `false`），重启 LegadoBox 即可免密进入。
- **书库点击 `LegadoBox` 没反应？**
  - 部分新版固件未开启书库 Scriptlet 支持，请改用 `KUAL` → `LegadoBox 开源阅读管家` 启动。
- **浏览器打不开 `http://<Kindle_IP>:9527`？**
  - 确认手机/电脑与 Kindle 处于同一局域网（非访客 Wi-Fi AP 隔离），且 Kindle 未进入休眠。
- **如何安全卸载？**
  - 删除 `/mnt/us/legado-box/`、`/mnt/us/extensions/legado-box/` 与 `/mnt/us/documents/LegadoBox.sh` 即可（不会影响 `kindle-legado` 书架与书籍数据）；macOS/Linux 也可运行 `sh ./scripts/uninstall.sh --mount <Kindle挂载路径>` 或 `--host <Kindle_IP>`。
