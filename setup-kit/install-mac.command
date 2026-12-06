#!/bin/sh
cd "$(dirname "$0")" || exit 1
sh ./install-mac-linux.sh "$@"
code=$?
echo ""
printf "按回车键关闭窗口..."
read -r _ || true
exit $code
