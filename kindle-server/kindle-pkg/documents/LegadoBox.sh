#!/bin/sh
# Name: LegadoBox
# DontUseFBInk
export LEGADO_BOX_DOC_LAUNCH=1
nohup /bin/sh /mnt/us/legado-box/start.sh toggle </dev/null >/dev/null 2>&1 &
exit 0