#!/bin/sh
# LegadoBox bridge for kindle-button-mapper-rs.
# Routes page turns to LegadoBox's loopback API when Kindle-Legado is active,
# ignores presses safely while sleeping (HTTP 423), and falls back otherwise.

PATH="/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin:$PATH"
export PATH

DIR="${1:-}"
case "$DIR" in
    next) DEF_ACTION="next_page" ;;
    prev) DEF_ACTION="prev_page" ;;
    *)
        echo "usage: $0 next|prev" >&2
        exit 1
        ;;
esac

BOX_DIR="${LEGADOBOX_DIR:-/mnt/us/legado-box}"
PORT="${LEGADOBOX_PORT:-9527}"
TOKEN_FILE="${LEGADOBOX_LOCAL_TOKEN:-/tmp/legado-box.local-token}"
FALLBACK_CONF="$BOX_DIR/bm-fallback.conf"
ROOT_DIR="${LEGADOBOX_ROOT:-/mnt/us}"

run_fallback() {
    NEXT_FALLBACK=""
    PREV_FALLBACK=""
    if [ -r "$FALLBACK_CONF" ]; then
        . "$FALLBACK_CONF" 2>/dev/null || :
    fi
    case "$DIR" in
        next) CMD="$NEXT_FALLBACK" ;;
        prev) CMD="$PREV_FALLBACK" ;;
    esac
    case "$CMD" in
        *bm.sh*) CMD="" ;;
    esac
    if [ -n "$CMD" ]; then
        case "$CMD" in
            *\;*|*\|*|*\&*|*\<*|*\>*|*\(*|*\)*|*\$*|*\`*|*\"*|*\'*)
                exec /bin/sh -c "$CMD"
                ;;
            /*)
                set -- $CMD
                case "$1" in
                    *.sh)
                        if [ -f "$1" ]; then
                            exec /bin/sh "$@"
                        fi
                        ;;
                esac
                exec /bin/sh -c "$CMD"
                ;;
            *)
                exec /bin/sh -c "$CMD"
                ;;
        esac
    fi
    for cand in \
        "$ROOT_DIR/kindle-button-mapper/scripts/auto.sh" \
        "$ROOT_DIR/extensions/kindle-button-mapper/scripts/auto.sh"
    do
        if [ -f "$cand" ]; then
            exec /bin/sh "$cand" "$DEF_ACTION"
        fi
    done
    exit 0
}

if [ -r "$TOKEN_FILE" ]; then
    if command -v curl >/dev/null 2>&1; then
        TOKEN=$(tr -d '\r\n' <"$TOKEN_FILE" 2>/dev/null)
        if [ -n "$TOKEN" ]; then
            CODE=$(http_proxy= HTTP_PROXY= https_proxy= HTTPS_PROXY= all_proxy= ALL_PROXY= \
                curl -s -o /dev/null -w '%{http_code}' \
                --connect-timeout 1 --max-time 2 \
                -X POST \
                -H "X-Local-Token: $TOKEN" \
                -H "Content-Type: application/json" \
                -d "{\"direction\":\"$DIR\"}" \
                "http://127.0.0.1:$PORT/api/local/legado-turn-page" 2>/dev/null) || CODE="000"
            case "$CODE" in
                200|423) exit 0 ;;
                409) ;;
                *) echo "bm.sh: local turn-page $DIR failed (http=$CODE port=$PORT)" >&2 ;;
            esac
        fi
    else
        echo "bm.sh: curl not found in PATH=$PATH" >&2
    fi
fi

run_fallback
