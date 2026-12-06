#!/bin/sh
set -eu

MOUNT_DIR=""
HOST_IP=""
SSH_USER="root"

usage() {
    cat <<'EOF'
LegadoBox 安全卸载脚本（保留 kindle-legado 书架、书籍与阅读数据）

用法:
  sh ./scripts/uninstall.sh --mount <Kindle挂载路径>
  sh ./scripts/uninstall.sh --host <Kindle_IP> [--user root]
EOF
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --mount) MOUNT_DIR="${2:-}"; shift 2 ;;
        --host) HOST_IP="${2:-}"; shift 2 ;;
        --user) SSH_USER="${2:-}"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "未知参数: $1" >&2; usage; exit 2 ;;
    esac
done

if [ -n "$MOUNT_DIR" ]; then
    [ -d "$MOUNT_DIR" ] || { echo "[错误] 挂载目录不存在: $MOUNT_DIR" >&2; exit 1; }
    rm -rf "$MOUNT_DIR/legado-box" "$MOUNT_DIR/extensions/legado-box" "$MOUNT_DIR/documents/LegadoBox.sh"
    sync 2>/dev/null || :
    echo "[成功] 已从 $MOUNT_DIR 移除 LegadoBox（已保留所有 kindle-legado 书籍与阅读数据）。"
    exit 0
fi

if [ -n "$HOST_IP" ]; then
    ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$SSH_USER@$HOST_IP" \
        "if [ -x /mnt/us/legado-box/start.sh ]; then /bin/sh /mnt/us/legado-box/start.sh stop || :; fi; rm -rf /mnt/us/legado-box /mnt/us/extensions/legado-box /mnt/us/documents/LegadoBox.sh"
    echo "[成功] 已从 $HOST_IP 停止并移除 LegadoBox（已保留所有 kindle-legado 书籍与阅读数据）。"
    exit 0
fi

usage
exit 2
