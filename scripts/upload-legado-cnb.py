#!/usr/bin/env python3
"""One-click upload kindle-legado-*.zip to CNB Releases (auto-creates tag)."""

from __future__ import annotations

import argparse
import getpass
import hashlib
import io
import json
import os
import re
import sys
import urllib.error
import urllib.request
import zipfile
from pathlib import Path

DEFAULT_REPO = "legadobox-jun3chou/legado-kindle"
DEFAULT_BRANCH = "main"
DEFAULT_DOWNLOADS_DIR = Path.home() / "Downloads"
USER_AGENT = "LegadoBox-Legado-Uploader/1.0"
SEMVER_RE = re.compile(r"v?(\d+\.\d+(?:\.\d+){0,2})")


def clean_version(raw: str) -> str:
    s = raw.strip().lstrip("vV")
    m = re.fullmatch(r"\d+\.\d+(?:\.\d+){0,2}", s)
    return s if m else ""


def version_tuple(ver: str) -> tuple[int, ...]:
    """Convert dotted version string into a 4-part integer tuple for comparison."""
    parts = [int(p) for p in ver.split(".") if p.isdigit()]
    while len(parts) < 4:
        parts.append(0)
    return tuple(parts[:4])


def extract_version_from_zip_obj(zf: zipfile.ZipFile, depth: int = 0) -> str:
    for info in zf.infolist():
        if info.is_dir():
            continue
        name = info.filename.replace("\\", "/").lstrip("./")
        if name == "kindle-legado/VERSION" or name.endswith("/kindle-legado/VERSION"):
            try:
                raw = zf.read(info).decode("utf-8", errors="ignore").strip()
            except Exception:
                continue
            ver = clean_version(raw)
            if ver:
                return ver
    if depth < 3:
        for info in zf.infolist():
            if info.is_dir():
                continue
            if info.filename.lower().endswith(".zip"):
                try:
                    nested_bytes = zf.read(info)
                    with zipfile.ZipFile(io.BytesIO(nested_bytes)) as nzf:
                        ver = extract_version_from_zip_obj(nzf, depth + 1)
                        if ver:
                            return ver
                except Exception:
                    continue
    return ""


def decode_zip_name(info: zipfile.ZipInfo) -> str:
    if info.flag_bits & 0x800:
        return info.filename.replace("\\", "/")
    try:
        raw = info.filename.encode("cp437")
        for enc in ("utf-8", "gb18030"):
            try:
                return raw.decode(enc).replace("\\", "/")
            except UnicodeDecodeError:
                pass
    except UnicodeEncodeError:
        pass
    return info.filename.replace("\\", "/")


def is_apple_meta(name: str) -> bool:
    norm = name.replace("\\", "/").lstrip("./")
    if norm.startswith("__MACOSX/"):
        return True
    return any(part.startswith("._") for part in norm.split("/") if part)


def decode_text_bytes(raw: bytes) -> str:
    for enc in ("utf-8-sig", "gb18030"):
        try:
            return raw.decode(enc).strip()
        except UnicodeDecodeError:
            pass
    return raw.decode("utf-8", errors="replace").strip()


def extract_release_notes_from_zip_obj(zf: zipfile.ZipFile, depth: int = 0) -> tuple[str, str]:
    candidates: list[tuple[tuple[int, int, int], str, zipfile.ZipInfo]] = []
    for info in zf.infolist():
        if info.is_dir():
            continue
        name = decode_zip_name(info).lstrip("./")
        if not name or is_apple_meta(name):
            continue
        low_name = name.lower()
        if not (low_name.endswith(".md") or low_name.endswith(".txt")):
            continue
        base = name.rsplit("/", 1)[-1]
        low_base = base.lower()
        if "license" in low_base or "notice" in low_base or "安装说明" in base:
            continue
        if "更新说明" in base or "更新日志" in base:
            prio = 0
        elif any(k in low_base for k in ("changelog", "release-notes", "release_notes", "whatsnew")):
            prio = 1
        else:
            continue
        score = (prio, name.count("/"), len(name))
        candidates.append((score, name, info))

    candidates.sort(key=lambda item: item[0])
    for _, name, info in candidates:
        try:
            text = decode_text_bytes(zf.read(info))
        except Exception:
            continue
        if text:
            return name, text

    if depth < 3:
        for info in zf.infolist():
            if info.is_dir():
                continue
            name = decode_zip_name(info).lstrip("./")
            if is_apple_meta(name):
                continue
            if name.lower().endswith(".zip"):
                try:
                    nested_bytes = zf.read(info)
                    with zipfile.ZipFile(io.BytesIO(nested_bytes)) as nzf:
                        found_name, found_text = extract_release_notes_from_zip_obj(nzf, depth + 1)
                        if found_text:
                            return found_name, found_text
                except Exception:
                    continue
    return "", ""


def detect_release_notes(zip_path: Path) -> tuple[str, str]:
    try:
        with zipfile.ZipFile(zip_path, "r") as zf:
            return extract_release_notes_from_zip_obj(zf)
    except zipfile.BadZipFile:
        return "", ""


def detect_version(zip_path: Path) -> str:
    try:
        with zipfile.ZipFile(zip_path, "r") as zf:
            ver = extract_version_from_zip_obj(zf)
            if ver:
                return ver
    except zipfile.BadZipFile:
        raise RuntimeError(f"文件不是有效的 ZIP 压缩包: {zip_path}")

    m = SEMVER_RE.search(zip_path.stem)
    if m:
        ver = clean_version(m.group(1))
        if ver:
            return ver
    return ""


def resolve_token(repo_root: Path, script_dir: Path) -> str:
    env_tok = os.environ.get("CNB_TOKEN", "").strip()
    if env_tok:
        return env_tok
    for candidate in (repo_root / ".cnb-token", script_dir / ".cnb-token"):
        if candidate.is_file():
            tok = candidate.read_text(encoding="utf-8", errors="ignore").strip()
            if tok:
                return tok

    print("未检测到 CNB_TOKEN 环境变量或 .cnb-token 文件。")
    tok = getpass.getpass("请输入 CNB Personal Access Token（输入时不回显）: ").strip()
    if not tok:
        raise RuntimeError("未提供 CNB Token，已取消上传。")
    save = input("是否保存到本地 .cnb-token（已加入 .gitignore，下次免输）？[Y/n]: ").strip().lower()
    if save in ("", "y", "yes"):
        token_file = repo_root / ".cnb-token"
        token_file.write_text(tok + "\n", encoding="utf-8")
        print(f"已保存 Token 到 {token_file}")
    return tok


def cnb_req_json(method: str, url: str, token: str, payload: dict | None = None) -> dict | list:
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    headers = {
        "Authorization": f"Bearer {token}",
        "Accept": "application/json",
        "User-Agent": USER_AGENT,
    }
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=30) as resp:
        raw = resp.read()
        return json.loads(raw.decode("utf-8")) if raw else {}


def fetch_remote_latest_version(api_base: str, token: str) -> str:
    """Query CNB releases and return the highest non-draft version (without leading 'v')."""
    try:
        data = cnb_req_json("GET", f"{api_base}?page=1&page_size=20", token)
    except urllib.error.HTTPError as e:
        if e.code == 404:
            return ""
        raise

    items = data if isinstance(data, list) else data.get("releases", [])
    if not isinstance(items, list):
        return ""

    best_ver = ""
    for item in items:
        if not isinstance(item, dict) or item.get("draft"):
            continue
        ver = clean_version(str(item.get("tag_name") or ""))
        if ver and (not best_ver or version_tuple(ver) > version_tuple(best_ver)):
            best_ver = ver
    return best_ver


def find_newer_download_zip(downloads_dir: Path, remote_ver: str) -> tuple[Path | None, str, str]:
    """Find the highest-version kindle-legado-*.zip in downloads_dir newer than remote_ver."""
    if not downloads_dir.is_dir():
        return None, "", ""

    local_max_ver = ""
    best_path: Path | None = None
    best_ver = ""
    best_key: tuple[tuple[int, ...], float] | None = None

    for entry in sorted(downloads_dir.iterdir()):
        if not entry.is_file():
            continue
        low_name = entry.name.lower()
        if not (low_name.startswith("kindle-legado") and low_name.endswith(".zip")):
            continue
        try:
            ver = detect_version(entry)
        except (RuntimeError, OSError, zipfile.BadZipFile) as exc:
            print(f"警告: 跳过无效压缩包 {entry.name}: {exc}", file=sys.stderr)
            continue
        if not ver:
            continue

        ver_key = version_tuple(ver)
        if not local_max_ver or ver_key > version_tuple(local_max_ver):
            local_max_ver = ver

        if not remote_ver or ver_key > version_tuple(remote_ver):
            try:
                mtime = entry.stat().st_mtime
            except OSError:
                mtime = 0.0
            cand_key = (ver_key, mtime)
            if best_key is None or cand_key > best_key:
                best_key = cand_key
                best_path = entry
                best_ver = ver

    return best_path, best_ver, local_max_ver


def upload_asset(api_base: str, rel_id: str, token: str, asset_name: str, data: bytes) -> None:
    size = len(data)
    info = cnb_req_json(
        "POST",
        f"{api_base}/{rel_id}/asset-upload-url",
        token,
        {"asset_name": asset_name, "overwrite": True, "size": size},
    )
    put_req = urllib.request.Request(
        info["upload_url"],
        data=data,
        headers={
            "Content-Type": "application/octet-stream",
            "Content-Length": str(size),
            "User-Agent": USER_AGENT,
        },
        method="PUT",
    )
    with urllib.request.urlopen(put_req, timeout=300) as pr:
        print(f"  [上传] {asset_name} ({size / (1024 * 1024):.2f} MB) -> HTTP {pr.status}")

    ver_req = urllib.request.Request(
        info["verify_url"],
        data=b"",
        headers={
            "Authorization": f"Bearer {token}",
            "Accept": "application/json",
            "User-Agent": USER_AGENT,
        },
        method="POST",
    )
    with urllib.request.urlopen(ver_req, timeout=30) as vr:
        print(f"  [校验] {asset_name} -> HTTP {vr.status}")


def main() -> int:
    parser = argparse.ArgumentParser(description="一键上传 kindle-legado-*.zip 到 CNB Release")
    parser.add_argument("zip_path", nargs="?", default="", help="kindle-legado-*.zip 文件路径")
    parser.add_argument("--version", default="", help="手动指定版本号（如 0.6.1）")
    parser.add_argument("--notes", default=None, help="Release 更新说明")
    parser.add_argument("--repo", default=DEFAULT_REPO, help=f"CNB 仓库（默认 {DEFAULT_REPO}）")
    parser.add_argument("--branch", default=DEFAULT_BRANCH, help=f"Tag 目标分支（默认 {DEFAULT_BRANCH}）")
    parser.add_argument(
        "--downloads-dir",
        default=str(DEFAULT_DOWNLOADS_DIR),
        help=f"自动查找高版本安装包的下载目录（默认 {DEFAULT_DOWNLOADS_DIR}）",
    )
    args = parser.parse_args()

    script_dir = Path(__file__).resolve().parent
    repo_root = script_dir.parent
    api_base = f"https://api.cnb.cool/{args.repo}/-/releases"

    token: str | None = None
    zip_path: Path | None = None
    detected_ver = ""
    raw_path = args.zip_path.strip()

    if not raw_path:
        token = resolve_token(repo_root, script_dir)
        remote_ver = ""
        remote_ok = False
        try:
            remote_ver = fetch_remote_latest_version(api_base, token)
            remote_ok = True
        except (urllib.error.URLError, OSError, ValueError) as exc:
            print(f"警告: 查询远端最新版本失败，改为手动选择文件: {exc}")

        if remote_ok:
            if remote_ver:
                print(f"远端最新版本: v{remote_ver}")
            else:
                print("远端暂无 Release 记录")

            downloads_dir = Path(args.downloads_dir).expanduser()
            best_path, best_ver, local_max_ver = find_newer_download_zip(downloads_dir, remote_ver)
            if best_path is not None:
                if remote_ver:
                    print(f"在下载目录找到高版本: {best_path.name} (v{best_ver} > v{remote_ver})，继续运行…")
                else:
                    print(f"在下载目录找到安装包: {best_path.name} (v{best_ver})，继续运行…")
                zip_path = best_path
                detected_ver = best_ver
            else:
                if remote_ver:
                    local_desc = f"当前最高为 v{local_max_ver}" if local_max_ver else "未找到有效安装包"
                    print(f"下载目录 {downloads_dir} 中未找到高于 v{remote_ver} 的 kindle-legado-*.zip（{local_desc}）。")
                else:
                    print(f"下载目录 {downloads_dir} 中未找到可用的 kindle-legado-*.zip。")
                raw_path = input("请将 kindle-legado-*.zip 拖到此窗口后回车（直接回车退出）: ").strip()
                if not raw_path:
                    print("未选择安装包，已退出。")
                    return 0
        else:
            raw_path = input("请将 kindle-legado-*.zip 拖到此窗口后回车: ").strip()

    if zip_path is None:
        cleaned_path = raw_path.strip('"').strip("'").strip()
        if not cleaned_path:
            print("错误: 未选择安装包文件。", file=sys.stderr)
            return 1
        zip_path = Path(cleaned_path).expanduser().resolve()
        if not zip_path.is_file():
            print(f"错误: 找不到文件 {zip_path}", file=sys.stderr)
            return 1

    ver = clean_version(args.version) if args.version else (detected_ver or detect_version(zip_path))
    if not ver:
        raw_ver = input("未能自动识别包内版本号，请手动输入（如 0.6.1）: ").strip()
        ver = clean_version(raw_ver)
    if not ver:
        print("错误: 无效的版本号格式，请使用如 0.6.1。", file=sys.stderr)
        return 1

    tag = f"v{ver}"
    print(f"安装包: {zip_path.name}")
    print(f"识别版本: {tag}")
    print(f"目标仓库: {args.repo} (branch: {args.branch})")

    if args.notes is not None:
        body = args.notes.strip() or f"开源阅读 {tag}"
    else:
        note_name, auto_notes = detect_release_notes(zip_path)
        if auto_notes:
            print(f"\n--- 自动读取更新说明 ({note_name}) ---")
            print(auto_notes)
            print("--------------------------------------")
            note_in = input("直接回车使用以上更新说明（输入内容则覆盖）: ").strip()
            body = note_in if note_in else auto_notes
        else:
            note_in = input("可选更新说明（直接回车跳过）: ").strip()
            body = note_in if note_in else f"开源阅读 {tag}"

    if token is None:
        token = resolve_token(repo_root, script_dir)
    zip_bytes = zip_path.read_bytes()
    sha256_hex = hashlib.sha256(zip_bytes).hexdigest()
    sha_bytes = f"{sha256_hex}  {zip_path.name}\n".encode("utf-8")
    print(f"SHA-256: {sha256_hex}")

    rel_id = None
    try:
        rel = cnb_req_json("GET", f"{api_base}/tags/{tag}", token)
        rel_id = rel.get("id")
        print(f"已存在 Release {tag} (id={rel_id})，将更新说明并覆盖上传附件…")
        if rel_id:
            try:
                cnb_req_json(
                    "PATCH",
                    f"{api_base}/{rel_id}",
                    token,
                    {"name": f"开源阅读 {tag}", "body": body},
                )
                print(f"已同步更新 Release {tag} 的更新说明")
            except urllib.error.HTTPError as pe:
                detail = pe.read().decode("utf-8", errors="ignore")
                print(f"警告: 更新 Release 说明失败 (HTTP {pe.code})，将继续上传附件: {detail}")
    except urllib.error.HTTPError as e:
        if e.code != 404:
            detail = e.read().decode("utf-8", errors="ignore")
            raise RuntimeError(f"查询 Release 失败 (HTTP {e.code}): {detail}") from e

    if not rel_id:
        try:
            rel = cnb_req_json(
                "POST",
                api_base,
                token,
                {
                    "tag_name": tag,
                    "name": f"开源阅读 {tag}",
                    "body": body,
                    "draft": False,
                    "prerelease": False,
                    "make_latest": "true",
                    "target_commitish": args.branch,
                },
            )
        except urllib.error.HTTPError as e:
            detail = e.read().decode("utf-8", errors="ignore")
            raise RuntimeError(
                f"创建 Release 失败 (HTTP {e.code})，请确认 {args.repo} 至少有一个提交且 Token 有仓库写权限: {detail}"
            ) from e
        rel_id = rel["id"]
        print(f"已自动创建 Tag 与 Release {tag} (id={rel_id})")

    upload_asset(api_base, str(rel_id), token, zip_path.name, zip_bytes)
    upload_asset(api_base, str(rel_id), token, f"{zip_path.name}.sha256", sha_bytes)

    print(f"\n发布成功！Release 页面: https://cnb.cool/{args.repo}/-/releases/tag/{tag}")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(f"\n错误: {exc}", file=sys.stderr)
        raise SystemExit(1)
