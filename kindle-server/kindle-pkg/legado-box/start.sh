#!/bin/sh
PATH="/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin:$PATH"

ROOT_DIR="/mnt/us/legado-box"
SRC_BIN="$ROOT_DIR/bin/legado-box"
TMP_BIN="/tmp/legado-box"
BIN_SIG_FILE="/tmp/legado-box.bin.sig"
QR_PNG="/tmp/legado-box-qr.png"
PID_FILE="/tmp/legado-box.pid"
START_LOCK_DIR="/tmp/legado-box.start.lock"
QR_GUARD_PID_FILE="/tmp/legado-box-qr-guard.pid"
LOG_FILE="/tmp/legado-box.log"
RESTART_LOG="/tmp/legado-box-restart.log"
CHAIN="LEGADO_BOX"
HTTP_PORT=9527
UDP_PORT=18950
MDNS_PORT=5353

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
        stage_tmp_bin || :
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
    chain_rules=$(iptables -L "$CHAIN" -n 2>/dev/null || :)
    case "$chain_rules" in
        *"dpt:$HTTP_PORT"*|*"dpt:${HTTP_PORT} "*) ;;
        *) chain_rules="" ;;
    esac
    if [ -n "$chain_rules" ]; then
        case "$chain_rules" in
            *"dpt:$UDP_PORT"*)
                case "$chain_rules" in
                    *"spt:$UDP_PORT"*)
                        case "$chain_rules" in
                            *"dpt:$MDNS_PORT"*)
                                first_input_rule=$(iptables -L INPUT -n 2>/dev/null | sed -n '3p' || :)
                                case "$first_input_rule" in
                                    "$CHAIN "*|"$CHAIN	"*) return 0 ;;
                                esac
                                ;;
                        esac
                        ;;
                esac
                ;;
        esac
    fi
    close_fw
    iptables -N "$CHAIN" 2>/dev/null || :
    iptables -F "$CHAIN" 2>/dev/null || :
    iptables -A "$CHAIN" -p tcp --dport "$HTTP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --dport "$UDP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --sport "$UDP_PORT" -j ACCEPT
    iptables -A "$CHAIN" -p udp --dport "$MDNS_PORT" -j ACCEPT
    iptables -I INPUT 1 -i wlan0 -j "$CHAIN" 2>/dev/null || :
}

close_fw() {
    if iptables -L "$CHAIN" -n >/dev/null 2>&1; then
        while iptables -D INPUT -i wlan0 -j "$CHAIN" 2>/dev/null; do :; done
        iptables -F "$CHAIN" 2>/dev/null || :
        iptables -X "$CHAIN" 2>/dev/null || :
    fi
}

write_pid_file() {
    wp_pid="$1"
    case "$wp_pid" in
        *[!0-9]*|"") return 1 ;;
    esac
    tmp_pid="${PID_FILE}.${wp_pid}.tmp"
    if printf '%s\n' "$wp_pid" >"$tmp_pid" 2>/dev/null && mv -f "$tmp_pid" "$PID_FILE" 2>/dev/null; then
        return 0
    fi
    rm -f "$tmp_pid" 2>/dev/null || :
    return 1
}

acquire_start_lock() {
    lock_ticks=0
    if usleep 1000 2>/dev/null; then
        lock_max=50
        lock_usleep=1
    else
        lock_max=5
        lock_usleep=0
    fi
    while ! mkdir "$START_LOCK_DIR" 2>/dev/null; do
        if [ -f "$START_LOCK_DIR/pid" ]; then
            holder=$(cat "$START_LOCK_DIR/pid" 2>/dev/null)
            case "$holder" in
                *[!0-9]*|"") ;;
                *)
                    if ! kill -0 "$holder" 2>/dev/null; then
                        rm -rf "$START_LOCK_DIR" 2>/dev/null || :
                        continue
                    fi
                    ;;
            esac
        fi
        lock_ticks=$((lock_ticks + 1))
        if [ "$lock_ticks" -ge "$lock_max" ]; then
            rm -rf "$START_LOCK_DIR" 2>/dev/null || :
            mkdir "$START_LOCK_DIR" 2>/dev/null || :
            break
        fi
        if [ "$lock_usleep" = "1" ]; then
            usleep 100000 2>/dev/null || sleep 1
        else
            sleep 1
        fi
    done
    printf '%s\n' "$$" >"$START_LOCK_DIR/pid" 2>/dev/null || :
}

release_start_lock() {
    if [ -f "$START_LOCK_DIR/pid" ] && [ "$(cat "$START_LOCK_DIR/pid" 2>/dev/null)" = "$$" ]; then
        rm -rf "$START_LOCK_DIR" 2>/dev/null || :
    fi
}

find_server_pids() {
    if command -v pidof >/dev/null 2>&1; then
        cand_pids=$(pidof legado-box 2>/dev/null || :)
        if [ -n "$cand_pids" ]; then
            for p in $cand_pids; do
                case "$p" in
                    *[!0-9]*|"") continue ;;
                esac
                [ "$p" = "$$" ] && continue
                f="/proc/$p/cmdline"
                [ -r "$f" ] || continue
                cmd=$(tr '\000' ' ' <"$f" 2>/dev/null) || continue
                case " $cmd " in
                    *" /tmp/legado-box "*) ;;
                    *) continue ;;
                esac
                case " $cmd " in
                    *" --port"*) ;;
                    *) continue ;;
                esac
                case " $cmd " in
                    *"--render-qr"*) continue ;;
                esac
                echo "$p"
            done
            return 0
        fi
    fi
    for f in /proc/[0-9]*/cmdline; do
        [ -r "$f" ] || continue
        p="${f#/proc/}"
        p="${p%/cmdline}"
        case "$p" in
            *[!0-9]*|"") continue ;;
        esac
        [ "$p" = "$$" ] && continue
        cmd=$(tr '\000' ' ' <"$f" 2>/dev/null) || continue
        case " $cmd " in
            *" /tmp/legado-box "*) ;;
            *) continue ;;
        esac
        case " $cmd " in
            *" --port"*) ;;
            *) continue ;;
        esac
        case " $cmd " in
            *"--render-qr"*) continue ;;
        esac
        echo "$p"
    done
}

is_running() {
    if [ -f "$PID_FILE" ]; then
        pid=$(cat "$PID_FILE" 2>/dev/null)
        case "$pid" in
            "")
                # Do not delete an empty PID file that may be mid-write.
                ;;
            *[!0-9]*)
                rm -f "$PID_FILE"
                ;;
            *)
                if kill -0 "$pid" 2>/dev/null; then
                    return 0
                fi
                rm -f "$PID_FILE"
                ;;
        esac
    fi
    for found_pid in $(find_server_pids); do
        case "$found_pid" in
            *[!0-9]*|"") continue ;;
        esac
        if kill -0 "$found_pid" 2>/dev/null; then
            write_pid_file "$found_pid" || :
            return 0
        fi
    done
    return 1
}

is_reader_active() {
    [ -d /var/local/kindle-legado/runs/active ] && return 0
    [ -e /var/local/kindle-legado/runs/active/session ] && return 0
    [ -e /var/run/kindle-legado-session/pending ] && return 0
    [ -e /var/run/weread-session/pending ] && return 0
    if command -v pidof >/dev/null 2>&1; then
        pidof kindle-legado >/dev/null 2>&1 && return 0
        pidof weread_ui >/dev/null 2>&1 && return 0
        pidof reader.lua >/dev/null 2>&1 && return 0
    fi
    return 1
}

bin_meta_sig() {
    stat -c '%s:%Y' "$1" 2>/dev/null || ls -l "$1" 2>/dev/null || :
}

stage_tmp_bin() {
    if [ ! -f "$SRC_BIN" ]; then
        echo "$(date '+%Y-%m-%d %H:%M:%S') stage_tmp_bin: missing $SRC_BIN" >>"$LOG_FILE" 2>/dev/null || :
        cp -f "$LOG_FILE" "$ROOT_DIR/last-error.log" 2>/dev/null || :
        return 1
    fi
    src_sig=$(bin_meta_sig "$SRC_BIN")
    if [ -x "$TMP_BIN" ] && [ -n "$src_sig" ] && [ -f "$BIN_SIG_FILE" ] && [ "$(cat "$BIN_SIG_FILE" 2>/dev/null)" = "$src_sig" ]; then
        return 0
    fi
    if [ -x "$TMP_BIN" ] && command -v cmp >/dev/null 2>&1 && cmp -s "$SRC_BIN" "$TMP_BIN" 2>/dev/null; then
        [ -n "$src_sig" ] && printf '%s\n' "$src_sig" >"$BIN_SIG_FILE" 2>/dev/null || :
        return 0
    fi
    rm -f "$TMP_BIN" "$TMP_BIN.new" "$BIN_SIG_FILE"
    if ! cp -f "$SRC_BIN" "$TMP_BIN.new" 2>>"$LOG_FILE" || ! chmod 0755 "$TMP_BIN.new" 2>>"$LOG_FILE" || ! mv -f "$TMP_BIN.new" "$TMP_BIN" 2>>"$LOG_FILE"; then
        rm -f "$TMP_BIN.new" "$BIN_SIG_FILE"
        {
            echo "$(date '+%Y-%m-%d %H:%M:%S') stage_tmp_bin failed: src=$SRC_BIN tmp=$TMP_BIN"
            df -h /tmp 2>/dev/null || df /tmp 2>/dev/null || :
        } >>"$LOG_FILE" 2>/dev/null || :
        cp -f "$LOG_FILE" "$ROOT_DIR/last-error.log" 2>/dev/null || :
        return 1
    fi
    [ -n "$src_sig" ] && printf '%s\n' "$src_sig" >"$BIN_SIG_FILE" 2>/dev/null || :
    return 0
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
    keep_fw="${2:-0}"
    stop_qr_guard
    pids=""
    if [ -f "$PID_FILE" ]; then
        pid=$(cat "$PID_FILE" 2>/dev/null)
        rm -f "$PID_FILE"
        case "$pid" in
            *[!0-9]*|"") ;;
            *) pids="$pid" ;;
        esac
    fi
    for spid in $(find_server_pids); do
        case " $pids " in
            *" $spid "*) ;;
            *) pids="${pids:+$pids }$spid" ;;
        esac
    done

    live_pids=""
    for p in $pids; do
        if kill -0 "$p" 2>/dev/null; then
            kill "$p" 2>/dev/null || :
            live_pids="${live_pids:+$live_pids }$p"
        fi
    done

    if [ -n "$live_pids" ]; then
        if usleep 1000 2>/dev/null; then
            max_ticks=60
            use_usleep=1
        else
            max_ticks=8
            use_usleep=0
        fi
        i=0
        while [ "$i" -lt "$max_ticks" ]; do
            still=""
            for p in $live_pids; do
                if kill -0 "$p" 2>/dev/null; then
                    still="${still:+$still }$p"
                fi
            done
            [ -z "$still" ] && break
            if [ "$use_usleep" = "1" ]; then
                usleep 100000 2>/dev/null || sleep 1
            else
                sleep 1
            fi
            i=$((i + 1))
        done
        rem=""
        for p in $live_pids; do
            if kill -0 "$p" 2>/dev/null; then
                kill -9 "$p" 2>/dev/null || :
                rem="${rem:+$rem }$p"
            fi
        done
        if [ -n "$rem" ]; then
            if [ "$use_usleep" = "1" ]; then
                usleep 100000 2>/dev/null || sleep 1
            else
                sleep 1
            fi
        fi
    fi

    rm -f "$QR_PNG"
    if [ "$keep_fw" != "1" ]; then
        close_fw
    fi
    if [ "$quiet" != "1" ]; then
        safe_xrefresh
    fi
}

start_svc() {
    mode="$1"
    idle="$2"
    quiet="${3:-0}"
    extra_flag="${4:-}"
    acquire_start_lock
    if is_running; then
        open_fw
        if [ "$quiet" != "1" ] && ! is_reader_active; then
            ip_addr=$(get_wlan_ip)
            show_qr "$ip_addr"
        fi
        release_start_lock
        return 0
    fi
    if ! stage_tmp_bin; then
        release_start_lock
        return 1
    fi
    open_fw

    (
        trap '' HUP
        if [ -n "$extra_flag" ]; then
            GOMEMLIMIT=40MiB GOGC=50 "$TMP_BIN" --root /mnt/us --port "$HTTP_PORT" --discover-port "$UDP_PORT" --mode "$mode" --idle-timeout "$idle" "$extra_flag" >"$LOG_FILE" 2>&1 &
        else
            GOMEMLIMIT=40MiB GOGC=50 "$TMP_BIN" --root /mnt/us --port "$HTTP_PORT" --discover-port "$UDP_PORT" --mode "$mode" --idle-timeout "$idle" >"$LOG_FILE" 2>&1 &
        fi
        srv_pid=$!
        write_pid_file "$srv_pid" || :
        wait "$srv_pid"
        if [ "$(cat "$PID_FILE" 2>/dev/null)" = "$srv_pid" ]; then
            rm -f "$PID_FILE" "$QR_PNG"
            if [ -z "$(find_server_pids)" ]; then
                close_fw
            fi
        fi
    ) </dev/null >/dev/null 2>&1 &

    if [ "$quiet" = "1" ]; then
        start_ticks=0
        while [ "$start_ticks" -lt 30 ]; do
            if [ -f "$PID_FILE" ]; then
                pid=$(cat "$PID_FILE" 2>/dev/null)
                case "$pid" in
                    *[!0-9]*|"") ;;
                    *)
                        if kill -0 "$pid" 2>/dev/null; then
                            break
                        fi
                        ;;
                esac
            fi
            if usleep 100000 2>/dev/null; then
                start_ticks=$((start_ticks + 1))
            else
                sleep 1
                start_ticks=$((start_ticks + 10))
            fi
        done
    else
        usleep 500000 2>/dev/null || sleep 1
        if [ ! -f /tmp/legado-box.pin ]; then
            if [ ! -f "$ROOT_DIR/config.json" ] || ! grep -qE '"requirePin"[[:space:]]*:[[:space:]]*false' "$ROOT_DIR/config.json" 2>/dev/null; then
                usleep 500000 2>/dev/null || sleep 1
            fi
        fi
        start_ticks=0
        while [ "$start_ticks" -lt 12 ] && ! is_running; do
            if usleep 250000 2>/dev/null; then
                start_ticks=$((start_ticks + 1))
            else
                sleep 1
                start_ticks=$((start_ticks + 4))
            fi
        done
    fi
    if ! is_running; then
        cp -f "$LOG_FILE" "$ROOT_DIR/last-error.log" 2>/dev/null || :
        if [ "$quiet" != "1" ] && ! is_reader_active && command -v eips >/dev/null 2>&1; then
            eips 2 2 " LegadoBox start failed " 2>/dev/null || :
            eips 2 4 " Log: legado-box/last-error.log " 2>/dev/null || :
        fi
        release_start_lock
        return 1
    fi
    if [ "$quiet" != "1" ] && ! is_reader_active; then
        ip_addr=$(get_wlan_ip)
        show_qr "$ip_addr"
    fi
    release_start_lock
}

cmd="${1:-toggle}"
case "$cmd" in
    start)
        start_svc "manual" "15m"
        ;;
    start-quiet)
        if ! is_running; then
            start_svc "manual" "15m" 1
        fi
        ;;
    start-with-legado)
        if ! is_running; then
            start_svc "manual" "15m" 1 "--launched-by-legado"
        fi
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
            trap '' HUP
            echo "$(date '+%Y-%m-%d %H:%M:%S') restart begin mode=$rmode reader_active=$(is_reader_active && echo 1 || echo 0)"
            usleep 100000 2>/dev/null || :
            echo "$(date '+%Y-%m-%d %H:%M:%S') stop_svc begin"
            stop_svc 1 1
            echo "$(date '+%Y-%m-%d %H:%M:%S') stop_svc done; start_svc begin"
            if [ "$rmode" = "daemon" ]; then
                start_svc "daemon" "0s" 1
            else
                start_svc "manual" "15m" 1
            fi
            rc=$?
            echo "$(date '+%Y-%m-%d %H:%M:%S') start_svc rc=$rc"
            if [ "$rc" -ne 0 ]; then
                cat "$RESTART_LOG" >>"$ROOT_DIR/last-error.log" 2>/dev/null || :
            fi
            exit "$rc"
        ) </dev/null >"$RESTART_LOG" 2>&1 &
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
            open_fw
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