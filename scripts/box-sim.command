#!/bin/bash
# Double-click in Finder or run from any directory. Go test builds a disposable
# host executable; nothing is built for, installed on or sent to a Kindle.
set -euo pipefail
cd "$(dirname "$0")/../kindle-server"
export PATH="$PATH:$HOME/bin:/opt/homebrew/bin:/usr/local/go/bin"
# A linked worktree may have its own preview port. Explicit overrides win.
if [[ -z "${BOX_SIM_PORT:-}" && -f ../.git ]] &&
   port_file=$(git rev-parse --git-path box-sim-port 2>/dev/null) &&
   [[ -f "$port_file" ]] && read -r port < "$port_file" &&
   [[ "$port" =~ ^[1-9][0-9]{0,4}$ ]] && (( port <= 65535 )); then
  BOX_SIM_PORT=$port
fi
export BOX_SIM_PORT="${BOX_SIM_PORT:-9527}"
url="http://localhost:$BOX_SIM_PORT"
if [[ $(uname -s) != Darwin ]]; then
  echo "此模拟器仅在 macOS 上运行。" >&2
  exit 1
fi
if [[ "$0" = /* && -z "${BOX_SIM_NO_OPEN:-}" ]]; then
  if curl -fsS --max-time 1 "$url/__sim/ping" 2>/dev/null | grep -q '^LegadoBox Mac Simulator$'; then
    open "$url"
    exit
  fi
  (for ((i=0; i<60; i++)); do
    if curl -fsS --max-time 1 "$url/__sim/ping" 2>/dev/null | grep -q '^LegadoBox Mac Simulator$'; then
      open "$url"; break
    fi
    sleep 1
  done) &
fi
echo "正在启动 Mac 模拟器，按 Control+C 停止。"
set -- -tags=boxsim -run '^TestMacSimulator$' -timeout=0 -count=1 -v
if [[ $(go env GOVERSION) = go1.22.* ]]; then set -- "$@" -ldflags=-linkmode=external; fi
exec go test "$@" .
