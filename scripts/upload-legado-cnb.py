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
USER_AGENT = "LegadoBox-Legado-Uploader/1.0"
SEMVER_RE = re.compile(r"v?(\d+\.\d+(?:\.\d+){0,2})")


def clean_version(raw: str) -> str:
    s = raw.strip().lstrip("vV")
    m = re.fullmatch(r"\d+\.\d+(?:\.\d+){0,2}", s)
    return s if m else ""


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


def cnb_req_json(method: str, url: str, token: str, payload: dict | None = None) -> dict:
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
    args = parser.parse_args()

    raw_path = args.zip_path.strip()
    if not raw_path:
        raw_path = input("请将 kindle-legado-*.zip 拖到此窗口后回车: ").strip()
    cleaned_path = raw_path.strip('"').strip("'").strip()
    if not cleaned_path:
        print("错误: 未选择安装包文件。", file=sys.stderr)
        return 1
    zip_path = Path(cleaned_path).expanduser().resolve()
    if not zip_path.is_file():
        print(f"错误: 找不到文件 {zip_path}", file=sys.stderr)
        return 1

    script_dir = Path(__file__).resolve().parent
    repo_root = script_dir.parent

    ver = clean_version(args.version) if args.version else detect_version(zip_path)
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

    token = resolve_token(repo_root, script_dir)
    zip_bytes = zip_path.read_bytes()
    sha256_hex = hashlib.sha256(zip_bytes).hexdigest()
    sha_bytes = f"{sha256_hex}  {zip_path.name}\n".encode("utf-8")
    print(f"SHA-256: {sha256_hex}")

    api_base = f"https://api.cnb.cool/{args.repo}/-/releases"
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
