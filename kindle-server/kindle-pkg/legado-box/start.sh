#!/bin/sh
PATH="/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin:$PATH"

ROOT_DIR="/mnt/us/legado-box"
SRC_BIN="$ROOT_DIR/bin/legado-box"
TMP_BIN="/tmp/legado-box"
QR_PNG="/tmp/legado-box-qr.png"
PID_FILE="/tmp/legado-box.pid"
LOG_FILE="/tmp/legado-box.log"
CHAIN="LEGADO_BOX"
HTTP_PORT=9527
UDP_PORT=18950

show_qr() {
    ip_addr="$1"
    url="http://$ip_addr:$HTTP_PORT"
    if [ "${LEGADO_BOX_DOC_LAUNCH:-0}" = "1" ]; then
        sleep 1
    fi
    if [ ! -x "$TMP_BIN" ] && [ -f "$SRC_BIN" ]; then
        cp -f "$SRC_BIN" "$TMP_BIN"
        chmod 0755 "$TMP_BIN"
    fi
    if [ -x "$TMP_BIN" ]; then
        "$TMP_BIN" --render-qr "$QR_PNG" --show-qr --root /mnt/us --qr-url "$url" --port "$HTTP_PORT" 2>/dev/null || :
        cur_pid=$(cat "$PID_FILE" 2>/dev/null)
        (
            for delay in 1 2; do
                sleep "$delay"
                [ -f "$QR_PNG" ] || exit 0
                [ -n "$cur_pid" ] && [ "$(cat "$PID_FILE" 2>/dev/null)" = "$cur_pid" ] || exit 0
                kill -0 "$cur_pid" 2>/dev/null || exit 0
                "$TMP_BIN" --render-qr "$QR_PNG" --show-qr --root /mnt/us --qr-url "$url" --port "$HTTP_PORT" 2>/dev/null || :
            done
        ) </dev/null >/dev/null 2>&1 &
    fi
}

get_wlan_ip() {
    ip_addr=""
    run_ip=""
    for f in /var/run/wlan0 /tmp/wlan0; do
        if [ -f "$f" ]; then
            run_ip=$(sed -n 's/^ip=\([0-9.]*\).*/\1/p' "$f" | head -n 1)
            [ -n "$run_ip" ] && break
        fi
    done

    if command -v ip >/dev/null 2>&1; then
        addr_out=$(ip -4 addr show dev wlan0 2>/dev/null)
        if [ -n "$run_ip" ] && printf '%s\n' "$addr_out" | awk '/inet /{print $2}' | cut -d/ -f1 | grep -Fx "$run_ip" >/dev/null 2>&1; then
            ip_addr="$run_ip"
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / && /dynamic/ {split($2,a,"/"); print a[1]; exit}')
        fi
        if [ -z "$ip_addr" ]; then
            route_src=$(ip -4 route show dev wlan0 2>/dev/null | awk '{for(i=1;i<NF;i++) if($i=="src"){print $(i+1); exit}}')
            if [ -n "$route_src" ]; then
                ip_addr=$(printf '%s\n' "$addr_out" | awk -v src="$route_src" '/inet / && $NF=="wlan0" {split($2,a,"/"); if(a[1]==src){print a[1]; exit}}')
            fi
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / && $NF=="wlan0" {split($2,a,"/"); print a[1]; exit}')
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / {split($2,a,"/"); print a[1]; exit}')
        fi
    elif command -v ifconfig >/dev/null 2>&1; then
        if [ -n "$run_ip" ] && ifconfig -a 2>/dev/null | grep -F "addr:$run_ip " >/dev/null 2>&1; then
            ip_addr="$run_ip"
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(ifconfig wlan0 2>/dev/null | sed -n 's/.*inet addr:\([0-9.]*\).*/\1/p' | head -n 1)
        fi
    fi

    if [ -z "$ip_addr" ]; then
        ip_addr="0.0.0.0"
    fi
    echo "$ip_addr"
}

open_fw() {
    close_fw
    iptables -N "$CHAIN" 2>/dev/null || :
    iptables -F "$CHAIN" 2>/dev/null || :
    iptables -A "$CHAIN" -p tcp --dport "$HTTP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --dport "$UDP_PORT" -j ACCEPT
    iptables -I INPUT 1 -i wlan0 -j "$CHAIN" 2>/dev/null || :
}

close_fw() {
    if iptables -S "$CHAIN" >/dev/null 2>&1; then
        iptables -D INPUT -i wlan0 -j "$CHAIN" 2>/dev/null || :
        iptables -F "$CHAIN" 2>/dev/null || :
        iptables -X "$CHAIN" 2>/dev/null || :
    fi
}

is_running() {
    if [ -f "$PID_FILE" ]; then
        pid=$(cat "$PID_FILE" 2>/dev/null)
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            return 0
        fi
        rm -f "$PID_FILE"
    fi
    return 1
}

stop_svc() {
    if [ -f "$PID_FILE" ]; then
        pid=$(cat "$PID_FILE" 2>/dev/null)
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            kill "$pid" 2>/dev/null || :
            i=0
            while [ "$i" -lt 20 ] && kill -0 "$pid" 2>/dev/null; do
                sleep 1
                i=$((i + 1))
            done
            kill -9 "$pid" 2>/dev/null || :
        fi
        rm -f "$PID_FILE"
    fi
    rm -f "$QR_PNG"
    close_fw
    command -v xrefresh >/dev/null 2>&1 && xrefresh 2>/dev/null || :
}

start_svc() {
    mode="$1"
    idle="$2"
    if is_running; then
        ip_addr=$(get_wlan_ip)
        show_qr "$ip_addr"
        return 0
    fi
    if [ ! -f "$SRC_BIN" ]; then
        return 1
    fi
    cp -f "$SRC_BIN" "$TMP_BIN"
    chmod 0755 "$TMP_BIN"
    open_fw

    (
        "$TMP_BIN" --root /mnt/us --port "$HTTP_PORT" --discover-port "$UDP_PORT" --mode "$mode" --idle-timeout "$idle" >"$LOG_FILE" 2>&1 &
        srv_pid=$!
        echo "$srv_pid" >"$PID_FILE"
        wait "$srv_pid"
        if [ "$(cat "$PID_FILE" 2>/dev/null)" = "$srv_pid" ]; then
            rm -f "$PID_FILE" "$QR_PNG"
            close_fw
        fi
    ) </dev/null >/dev/null 2>&1 &

    sleep 1
    if [ ! -f /tmp/legado-box.pin ]; then
        if [ ! -f "$ROOT_DIR/config.json" ] || ! grep -qE '"requirePin"[[:space:]]*:[[:space:]]*false' "$ROOT_DIR/config.json" 2>/dev/null; then
            sleep 1
        fi
    fi
    ip_addr=$(get_wlan_ip)
    show_qr "$ip_addr"
}

cmd="${1:-toggle}"
case "$cmd" in
    start)
        start_svc "manual" "15m"
        ;;
    daemon)
        if is_running; then
            stop_svc
        fi
        start_svc "daemon" "0s"
        ;;
    stop)
        stop_svc
        ;;
    restart)
        rmode="${2:-manual}"
        (
            sleep 1
            stop_svc
            if [ "$rmode" = "daemon" ]; then
                start_svc "daemon" "0s"
            else
                start_svc "manual" "15m"
            fi
        ) </dev/null >/dev/null 2>&1 &
        ;;
    toggle)
        if is_running; then
            stop_svc
        else
            start_svc "manual" "15m"
        fi
        ;;
    qr)
        if is_running; then
            ip_addr=$(get_wlan_ip)
            show_qr "$ip_addr"
        else
            start_svc "manual" "15m"
        fi
        ;;
    status)
        if is_running; then
            ip_addr=$(get_wlan_ip)
            show_qr "$ip_addr"
        else
            command -v eips >/dev/null 2>&1 && eips 2 2 " LegadoBox OFF " 2>/dev/null || :
        fi
        ;;
    *)
        echo "Usage: $0 {toggle|start|daemon|restart|qr|stop|status}"
        exit 2
        ;;
esac