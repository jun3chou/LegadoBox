#!/bin/sh
# Name: 开源阅读工具箱
# Icon: /mnt/us/legado-box/assets/launch-cover.png
# DontUseFBInk
export LEGADO_BOX_DOC_LAUNCH=1
nohup /bin/sh /mnt/us/legado-box/start.sh qr </dev/null >/dev/null 2>&1 &
exit 0