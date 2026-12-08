#!/bin/sh
PATH="/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin:$PATH"

ROOT_DIR="/mnt/us/legado-box"
SRC_BIN="$ROOT_DIR/bin/legado-box"
TMP_BIN="/tmp/legado-box"
QR_PNG="/tmp/legado-box-qr.png"
PID_FILE="/tmp/legado-box.pid"
QR_GUARD_PID_FILE="/tmp/legado-box-qr-guard.pid"
LOG_FILE="/tmp/legado-box.log"
CHAIN="LEGADO_BOX"
HTTP_PORT=9527
UDP_PORT=18950

stop_qr_guard() {
    if [ -f "$QR_GUARD_PID_FILE" ]; then
        qpid=$(cat "$QR_GUARD_PID_FILE" 2>/dev/null)
        if [ -n "$qpid" ]; then
            kill "$qpid" 2>/dev/null || :
        fi
        rm -f "$QR_GUARD_PID_FILE"
    fi
}

show_qr() {
    ip_addr="$1"
    url="http://0.0.0.0:$HTTP_PORT"
    has_ip=0
    if [ -n "$ip_addr" ] && [ "$ip_addr" != "0.0.0.0" ] && [ "$ip_addr" != "127.0.0.1" ]; then
        url="http://$ip_addr:$HTTP_PORT"
        has_ip=1
    fi
    stop_qr_guard
    if [ ! -x "$TMP_BIN" ] && [ -f "$SRC_BIN" ]; then
        rm -f "$TMP_BIN.new"
        cp -f "$SRC_BIN" "$TMP_BIN.new"
        chmod 0755 "$TMP_BIN.new"
        mv -f "$TMP_BIN.new" "$TMP_BIN"
    fi
    if [ -x "$TMP_BIN" ]; then
        wait_arg="0s"
        if [ "${LEGADO_BOX_DOC_LAUNCH:-0}" = "1" ]; then
            wait_arg="2500ms"
        fi
        (
            if [ "$has_ip" = "1" ]; then
                "$TMP_BIN" --render-qr "$QR_PNG" --show-qr --qr-guard 18s --qr-wait-stable "$wait_arg" --root /mnt/us --qr-url "$url" --port "$HTTP_PORT" >>"$LOG_FILE" 2>&1 &
            else
                "$TMP_BIN" --render-qr "$QR_PNG" --show-qr --qr-guard 18s --qr-wait-stable "$wait_arg" --root /mnt/us --port "$HTTP_PORT" >>"$LOG_FILE" 2>&1 &
            fi
            qpid=$!
            echo "$qpid" >"$QR_GUARD_PID_FILE"
            wait "$qpid"
            rc=$?
            if [ "$(cat "$QR_GUARD_PID_FILE" 2>/dev/null)" = "$qpid" ]; then
                rm -f "$QR_GUARD_PID_FILE"
            fi
            if [ "$rc" -ne 0 ] && [ "$rc" -lt 128 ]; then
                cp -f "$LOG_FILE" "$ROOT_DIR/last-error.log" 2>/dev/null || :
                if command -v eips >/dev/null 2>&1; then
                    eips 2 2 " LegadoBox ON " 2>/dev/null || :
                    eips 2 4 " $url " 2>/dev/null || :
                fi
            fi
        ) </dev/null >/dev/null 2>&1 &
    fi
}

get_wlan_ip() {
    ip_addr=""
    run_ip=""
    for f in /var/run/wlan0 /tmp/wlan0; do
        if [ -f "$f" ]; then
            run_ip=$(sed -n 's/^ip=\([0-9.]*\).*/\1/p' "$f" | head -n 1)
            case "$run_ip" in
                ""|127.*|0.0.0.0) run_ip="" ;;
            esac
            [ -n "$run_ip" ] && break
        fi
    done

    if command -v ip >/dev/null 2>&1; then
        addr_out=$(ip -4 addr show dev wlan0 2>/dev/null)
        [ -n "$addr_out" ] || addr_out=$(ip addr show dev wlan0 2>/dev/null)
        [ -n "$addr_out" ] || addr_out=$(ip addr show 2>/dev/null)
        if [ -n "$run_ip" ] && printf '%s\n' "$addr_out" | awk '/inet /{print $2}' | cut -d/ -f1 | grep -Fx "$run_ip" >/dev/null 2>&1; then
            ip_addr="$run_ip"
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / && /dynamic/ {split($2,a,"/"); if(a[1] !~ /^127\./ && a[1] != "0.0.0.0"){print a[1]; exit}}')
        fi
        if [ -z "$ip_addr" ]; then
            route_src=$(ip -4 route show dev wlan0 2>/dev/null || ip route show dev wlan0 2>/dev/null)
            route_src=$(printf '%s\n' "$route_src" | awk '{for(i=1;i<NF;i++) if($i=="src"){print $(i+1); exit}}')
            if [ -n "$route_src" ]; then
                ip_addr=$(printf '%s\n' "$addr_out" | awk -v src="$route_src" '/inet / && $NF=="wlan0" {split($2,a,"/"); if(a[1]==src && a[1] !~ /^127\./ && a[1] != "0.0.0.0"){print a[1]; exit}}')
            fi
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / && $NF=="wlan0" {split($2,a,"/"); if(a[1] !~ /^127\./ && a[1] != "0.0.0.0"){print a[1]; exit}}')
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(printf '%s\n' "$addr_out" | awk '/inet / {split($2,a,"/"); if(a[1] !~ /^127\./ && a[1] != "0.0.0.0"){print a[1]; exit}}')
        fi
    fi
    if [ -z "$ip_addr" ] && command -v ifconfig >/dev/null 2>&1; then
        if [ -n "$run_ip" ] && ifconfig -a 2>/dev/null | grep -F "addr:$run_ip " >/dev/null 2>&1; then
            ip_addr="$run_ip"
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(ifconfig wlan0 2>/dev/null | awk '/[Ii]net/{for(i=1;i<=NF;i++){if($i=="inet" && i+1<=NF){v=$(i+1); sub(/^addr:/,"",v); sub(/\/.*/,"",v); if(v ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/ && v !~ /^127\./ && v != "0.0.0.0"){print v; exit}}}}')
        fi
        if [ -z "$ip_addr" ]; then
            ip_addr=$(ifconfig 2>/dev/null | awk '/[Ii]net/{for(i=1;i<=NF;i++){if($i=="inet" && i+1<=NF){v=$(i+1); sub(/^addr:/,"",v); sub(/\/.*/,"",v); if(v ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/ && v !~ /^127\./ && v != "0.0.0.0"){print v; exit}}}}')
        fi
    fi
    if [ -z "$ip_addr" ] && command -v wpa_cli >/dev/null 2>&1; then
        ip_addr=$(wpa_cli status 2>/dev/null | sed -n 's/^ip_address=\([0-9.]*\).*/\1/p' | head -n 1)
        case "$ip_addr" in
            ""|127.*|0.0.0.0) ip_addr="" ;;
        esac
    fi
    if [ -z "$ip_addr" ] && [ -n "$run_ip" ]; then
        ip_addr="$run_ip"
    fi

    echo "$ip_addr"
}

open_fw() {
    close_fw
    iptables -N "$CHAIN" 2>/dev/null || :
    iptables -F "$CHAIN" 2>/dev/null || :
    iptables -A "$CHAIN" -p tcp --dport "$HTTP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --dport "$UDP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --sport "$UDP_PORT" -j ACCEPT
    iptables -I INPUT 1 -i wlan0 -j "$CHAIN" 2>/dev/null || :
}

close_fw() {
    if iptables -L "$CHAIN" -n >/dev/null 2>&1; then
        while iptables -D INPUT -i wlan0 -j "$CHAIN" 2>/dev/null; do :; done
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

is_reader_active() {
    [ -e /var/local/kindle-legado/runs/active/session ] && return 0
    [ -e /var/run/weread-session/pending ] && return 0
    if command -v pidof >/dev/null 2>&1; then
        pidof kindle-legado >/dev/null 2>&1 && return 0
        pidof weread_ui >/dev/null 2>&1 && return 0
        pidof reader.lua >/dev/null 2>&1 && return 0
    fi
    return 1
}

is_xorg_stopped() {
    command -v pidof >/dev/null 2>&1 || return 1
    for xpid in $(pidof Xorg 2>/dev/null); do
        if [ -r "/proc/$xpid/stat" ]; then
            xstate=$(awk -F')' '{print $2}' "/proc/$xpid/stat" 2>/dev/null | awk '{print $1}')
            case "$xstate" in
                T|t) return 0 ;;
            esac
        fi
    done
    return 1
}

safe_xrefresh() {
    command -v xrefresh >/dev/null 2>&1 || return 0
    is_reader_active && return 0
    is_xorg_stopped && return 0
    (
        xrefresh 2>/dev/null &
        xp=$!
        sleep 2
        kill "$xp" 2>/dev/null || :
    ) </dev/null >/dev/null 2>&1 &
}

stop_svc() {
    quiet="${1:-0}"
    stop_qr_guard
    if [ -f "$PID_FILE" ]; then
        pid=$(cat "$PID_FILE" 2>/dev/null)
        rm -f "$PID_FILE"
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            kill "$pid" 2>/dev/null || :
            i=0
            while [ "$i" -lt 20 ] && kill -0 "$pid" 2>/dev/null; do
                sleep 1
                i=$((i + 1))
            done
            kill -9 "$pid" 2>/dev/null || :
        fi
    fi
    rm -f "$QR_PNG"
    close_fw
    if [ "$quiet" != "1" ]; then
        safe_xrefresh
    fi
}

start_svc() {
    mode="$1"
    idle="$2"
    quiet="${3:-0}"
    if is_running; then
        if [ "$quiet" != "1" ] && ! is_reader_active; then
            ip_addr=$(get_wlan_ip)
            show_qr "$ip_addr"
        fi
        return 0
    fi
    if [ ! -f "$SRC_BIN" ]; then
        return 1
    fi
    rm -f "$TMP_BIN.new"
    cp -f "$SRC_BIN" "$TMP_BIN.new"
    chmod 0755 "$TMP_BIN.new"
    mv -f "$TMP_BIN.new" "$TMP_BIN"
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
    if ! is_running; then
        cp -f "$LOG_FILE" "$ROOT_DIR/last-error.log" 2>/dev/null || :
        if [ "$quiet" != "1" ] && ! is_reader_active && command -v eips >/dev/null 2>&1; then
            eips 2 2 " LegadoBox start failed " 2>/dev/null || :
            eips 2 4 " Log: legado-box/last-error.log " 2>/dev/null || :
        fi
        return 1
    fi
    if [ "$quiet" != "1" ] && ! is_reader_active; then
        ip_addr=$(get_wlan_ip)
        show_qr "$ip_addr"
    fi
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
            stop_svc 1
            if [ "$rmode" = "daemon" ]; then
                start_svc "daemon" "0s" 1
            else
                start_svc "manual" "15m" 1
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