#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SRC_BIN="$SCRIPT_DIR/legado-box/bin/legado-box"
SRC_START="$SCRIPT_DIR/legado-box/start.sh"
SRC_ASSETS="$SCRIPT_DIR/legado-box/assets"
SRC_EXT="$SCRIPT_DIR/extensions/legado-box"
SRC_DOC="$SCRIPT_DIR/documents/LegadoBox.sh"

MODE="auto"
MOUNT_DIR=""
HOST_IP=""
SSH_USER="root"
SSH_PASS=""
DO_RESTART="0"
ASSUME_YES="0"

usage() {
    cat <<'EOF'
LegadoBox v1.2.0 - macOS / Linux 一键安装脚本

用法:
  sh ./install-mac-linux.sh [选项]

选项:
  --mode auto|usb|ssh   安装方式（默认 auto）
  --mount <路径>        手动指定 Kindle USB 挂载目录（如 /Volumes/Kindle）
  --host <IP>           Kindle 局域网 IP（SSH 模式使用）
  --user <用户名>       SSH 用户名（默认 root）
  --password <密码>     SSH 密码（需本机已安装 sshpass，否则会交互提示输入）
  --restart             SSH 安装后自动重启 LegadoBox
  --yes                 非交互模式（不询问确认）
  -h, --help            显示帮助
EOF
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --mode) MODE="${2:-}"; shift 2 ;;
        --mount) MOUNT_DIR="${2:-}"; shift 2 ;;
        --host) HOST_IP="${2:-}"; shift 2 ;;
        --user) SSH_USER="${2:-}"; shift 2 ;;
        --password) SSH_PASS="${2:-}"; shift 2 ;;
        --restart) DO_RESTART="1"; shift ;;
        --yes|-y) ASSUME_YES="1"; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "未知参数: $1" >&2; usage; exit 2 ;;
    esac
done

for f in "$SRC_BIN" "$SRC_START" "$SRC_EXT/menu.json" "$SRC_DOC"; do
    if [ ! -f "$f" ]; then
        echo "[错误] 安装包不完整，缺少: $f" >&2
        exit 1
    fi
done

echo "=========================================="
echo "  LegadoBox v1.2.0 - macOS / Linux 安装工具"
echo "  默认端口: 9527 | 默认开启 4 位验证码保护"
echo "=========================================="

is_kindle_mount() {
    dir="$1"
    [ -d "$dir" ] || return 1
    [ -d "$dir/documents" ] || return 1
    [ -d "$dir/extensions" ] || [ -d "$dir/system" ] || [ -d "$dir/kindle-legado" ] || return 1
    return 0
}

find_kindle_mount() {
    if [ -n "$MOUNT_DIR" ]; then
        if [ -d "$MOUNT_DIR" ]; then
            echo "$MOUNT_DIR"
            return 0
        fi
        return 1
    fi

    user_name=$(id -un 2>/dev/null || echo "")
    for base in "/Volumes" "/media/$user_name" "/run/media/$user_name" "/media" "/mnt"; do
        [ -d "$base" ] || continue
        for d in "$base"/*; do
            [ -d "$d" ] || continue
            name=$(basename "$d")
            case "$name" in
                *Kindle*|*kindle*)
                    if [ -d "$d/documents" ] || [ -d "$d/system" ]; then
                        echo "$d"
                        return 0
                    fi
                    ;;
            esac
            if is_kindle_mount "$d"; then
                echo "$d"
                return 0
            fi
        done
    done
    return 1
}

file_size() {
    wc -c < "$1" | tr -d ' '
}

install_usb_mount() {
    target="$1"
    echo "[USB 模式] 已检测到 Kindle 挂载目录: $target"

    mkdir -p "$target/legado-box/bin" "$target/extensions/legado-box" "$target/documents"
    echo "正在复制 legado-box 主程序与脚本..."
    cp -f "$SRC_BIN" "$target/legado-box/bin/legado-box"
    cp -f "$SRC_START" "$target/legado-box/start.sh"
    chmod 0755 "$target/legado-box/bin/legado-box" "$target/legado-box/start.sh" 2>/dev/null || :
    if [ -d "$SRC_ASSETS" ]; then
        mkdir -p "$target/legado-box/assets"
        cp -f "$SRC_ASSETS"/* "$target/legado-box/assets/"
    fi

    echo "正在复制 KUAL 扩展入口 (extensions/legado-box)..."
    cp -f "$SRC_EXT"/* "$target/extensions/legado-box/"

    echo "正在复制书库快捷入口 (documents/LegadoBox.sh)..."
    cp -f "$SRC_DOC" "$target/documents/LegadoBox.sh"
    chmod 0755 "$target/documents/LegadoBox.sh" 2>/dev/null || :

    sync 2>/dev/null || :

    exp_sz=$(file_size "$SRC_BIN")
    act_sz=$(file_size "$target/legado-box/bin/legado-box")
    if [ "$exp_sz" != "$act_sz" ]; then
        echo "[错误] 文件大小校验失败 ($act_sz != $exp_sz)" >&2
        exit 1
    fi

    echo ""
    echo "[成功] USB 安装与校验完成！"
    echo "下一步：请先在系统里安全推出 Kindle，再拔掉数据线，打开 KUAL ->「LegadoBox 开源阅读管家」或书库「LegadoBox」启动。"
}

run_ssh() {
    if [ -n "$SSH_PASS" ] && command -v sshpass >/dev/null 2>&1; then
        SSHPASS="$SSH_PASS" sshpass -e ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=10 "$SSH_USER@$HOST_IP" "$1"
    else
        ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=10 "$SSH_USER@$HOST_IP" "$1"
    fi
}

run_scp() {
    src="$1"
    dst="$2"
    if [ -n "$SSH_PASS" ] && command -v sshpass >/dev/null 2>&1; then
        SSHPASS="$SSH_PASS" sshpass -e scp -O -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$src" "$SSH_USER@$HOST_IP:$dst" 2>/dev/null \
            || SSHPASS="$SSH_PASS" sshpass -e scp -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$src" "$SSH_USER@$HOST_IP:$dst"
    else
        scp -O -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$src" "$SSH_USER@$HOST_IP:$dst" 2>/dev/null \
            || scp -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$src" "$SSH_USER@$HOST_IP:$dst"
    fi
}

install_ssh() {
    if ! command -v ssh >/dev/null 2>&1 || ! command -v scp >/dev/null 2>&1; then
        echo "[错误] 未找到 ssh / scp 命令，请先安装 OpenSSH 客户端。" >&2
        exit 1
    fi
    if [ -z "$HOST_IP" ]; then
        if [ "$ASSUME_YES" = "1" ]; then
            echo "[错误] SSH 模式需要指定 --host <Kindle_IP>" >&2
            exit 1
        fi
        printf "请输入 Kindle 局域网 IP（例如 192.168.31.150）: "
        read -r HOST_IP
        [ -n "$HOST_IP" ] || { echo "未输入 IP，已取消。" >&2; exit 1; }
    fi

    echo "[SSH 模式] 正在连接 $SSH_USER@$HOST_IP..."
    run_ssh "mkdir -p /mnt/us/legado-box/bin /mnt/us/legado-box/assets /mnt/us/extensions/legado-box /mnt/us/documents"

    echo "正在上传 legado-box..."
    run_scp "$SRC_BIN" "/mnt/us/legado-box/bin/legado-box"
    run_scp "$SRC_START" "/mnt/us/legado-box/start.sh"
    if [ -d "$SRC_ASSETS" ]; then
        for f in "$SRC_ASSETS"/*; do
            [ -f "$f" ] && run_scp "$f" "/mnt/us/legado-box/assets/$(basename "$f")"
        done
    fi

    echo "正在上传 extensions/legado-box..."
    for f in "$SRC_EXT"/*; do
        [ -f "$f" ] && run_scp "$f" "/mnt/us/extensions/legado-box/$(basename "$f")"
    done

    echo "正在上传 documents/LegadoBox.sh..."
    run_scp "$SRC_DOC" "/mnt/us/documents/LegadoBox.sh"

    echo "正在设置可执行权限并校验..."
    run_ssh "chmod 0755 /mnt/us/legado-box/bin/legado-box /mnt/us/legado-box/start.sh /mnt/us/documents/LegadoBox.sh && ls -l /mnt/us/legado-box/bin/legado-box /mnt/us/legado-box/start.sh /mnt/us/extensions/legado-box/menu.json /mnt/us/documents/LegadoBox.sh"

    if [ "$DO_RESTART" = "0" ] && [ "$ASSUME_YES" = "0" ]; then
        printf "是否立即在 Kindle 上启动/重启 LegadoBox？[Y/n]: "
        read -r ans || ans="n"
        case "${ans:-Y}" in
            y|Y|yes|YES) DO_RESTART="1" ;;
        esac
    fi

    if [ "$DO_RESTART" = "1" ]; then
        echo "正在重启 Kindle 上的 LegadoBox..."
        run_ssh "/bin/sh /mnt/us/legado-box/start.sh restart manual"
        echo "[成功] 已启动！请查看 Kindle 屏幕二维码与 4 位验证码，浏览器访问 http://$HOST_IP:9527"
    else
        echo "[成功] SSH 安装完成！请在 Kindle 启动后访问 http://$HOST_IP:9527"
    fi
}

case "$MODE" in
    usb)
        if m=$(find_kindle_mount); then
            install_usb_mount "$m"
        else
            echo "[错误] 未找到 Kindle USB 挂载目录。" >&2
            if [ "$(uname -s)" = "Darwin" ]; then
                echo "提示：macOS 无法直接挂载 2024 新款 MTP Kindle，请改用 OpenMTP 拖放复制，或使用 --mode ssh --host <Kindle_IP>。" >&2
            fi
            exit 1
        fi
        ;;
    ssh)
        install_ssh
        ;;
    auto)
        if m=$(find_kindle_mount); then
            install_usb_mount "$m"
        else
            if [ "$ASSUME_YES" = "1" ]; then
                echo "[错误] 未检测到 Kindle USB 挂载目录（且 --yes 模式下未提供 --host）。" >&2
                exit 1
            fi
            echo "未检测到 Kindle USB 挂载目录。"
            if [ "$(uname -s)" = "Darwin" ]; then
                echo "提示：如果是 2024 新款 MTP Kindle，macOS 需使用 OpenMTP 手动复制，或直接使用下方的 Wi-Fi SSH 安装。"
            fi
            printf "是否改用 Wi-Fi SSH 无线安装？[y/N]: "
            read -r use_ssh || use_ssh="n"
            case "$use_ssh" in
                y|Y|yes|YES) install_ssh ;;
                *) echo "已退出。你也可参考 README.md 手动复制文件到 Kindle 根目录。"; exit 1 ;;
            esac
        fi
        ;;
    *)
        echo "无效的 --mode 参数: $MODE" >&2
        exit 2
        ;;
esac
