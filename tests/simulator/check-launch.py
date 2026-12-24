"""Check cold and repeat Finder launches on isolated ports without opening a browser."""
import json
import os
import signal
import socket
import subprocess
import sys
import tempfile
import time
from http.cookiejar import CookieJar
from pathlib import Path
from urllib.request import HTTPCookieProcessor, ProxyHandler, build_opener


def check(root):
    root = root.resolve()
    script = root / "scripts/box-sim.command"
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://localhost:{port}"
    client = build_opener(ProxyHandler({}), HTTPCookieProcessor(CookieJar()))

    def read(path):
        with client.open(url + path, timeout=4) as response:
            return response.read()

    def data(path):
        return json.loads(read(path))

    # Use an absolute path and unrelated working directory as Finder does.
    # Only the final dispatch to the browser is replaced.
    with tempfile.TemporaryDirectory() as tmp:
        log = Path(tmp) / "opened"
        stub = Path(tmp) / "open"
        stub.write_text('#!/bin/sh\necho "$1" >> "$OPEN_LOG"\n')
        stub.chmod(0o700)
        env = dict(os.environ, BOX_SIM_PORT=str(port), OPEN_LOG=str(log),
                   PATH=tmp + os.pathsep + os.environ["PATH"])
        env.pop("BOX_SIM_NO_OPEN", None)
        proc = subprocess.Popen([script], cwd=tmp, env=env, start_new_session=True)
        try:
            deadline = time.monotonic() + 65
            while not log.exists():
                if proc.poll() is not None or time.monotonic() > deadline:
                    raise RuntimeError("模拟器冷启动失败")
                time.sleep(0.1)
            assert proc.poll() is None and read("/__sim/ping").strip() == b"LegadoBox Mac Simulator"
            read("/")
            assert data("/__sim/config")["config"]["books"] == 24
            assert read("/assets/app.js") == (root / "kindle-server/web/app.js").read_bytes()
            assert len(data("/api/shelf")["items"]) == 24
            assert len(data("/api/annotations")["items"]) == 32
            assert len(data("/api/vocabulary")["items"]) == 16
            assert len(data("/api/sync/cloud-library")["library"]["books"]) == 32
            boot = data("/api/health")["bootId"]
            subprocess.run([script], cwd=tmp, env=env, check=True, timeout=8)
            assert log.read_text().splitlines() == [url, url]
            assert data("/api/health")["bootId"] == boot
            print(f"{root} · 两次启动均打开 {url}，通用样例与页面一致")
        finally:
            # Signal only the process group we launched, never an existing listener.
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGINT)
                try:
                    proc.wait(timeout=6)
                except subprocess.TimeoutExpired:
                    os.killpg(proc.pid, signal.SIGTERM)
                    proc.wait(timeout=6)


if __name__ == "__main__":
    for checkout in sys.argv[1:] or [Path(__file__).resolve().parents[2]]:
        check(Path(checkout))
