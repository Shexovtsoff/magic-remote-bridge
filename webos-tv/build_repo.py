#!/usr/bin/env python3
"""Generates Homebrew Channel repo.json, package manifest, description.html, and sha256sums."""

import hashlib
import json
import os
import re
import shutil

ROOT = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.dirname(ROOT)
DIST_DIR = os.path.join(ROOT, "dist")


def sha256_file(path: str) -> tuple[str, int]:
    h = hashlib.sha256()
    size = 0
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
            size += len(chunk)
    return h.hexdigest(), size


def main() -> None:
    with open(os.path.join(ROOT, "app", "appinfo.json"), "r", encoding="utf-8") as f:
        appinfo = json.load(f)
    with open(os.path.join(ROOT, "service", "package.json"), "r", encoding="utf-8") as f:
        svc_pkg = json.load(f)

    app_id = appinfo["id"]
    version = appinfo["version"]
    if svc_pkg.get("version") != version:
        raise ValueError(f"Version mismatch: appinfo.json={version}, service/package.json={svc_pkg.get('version')}")

    github_repo = os.environ.get("GITHUB_REPOSITORY", "Shexovtsoff/magic-remote-bridge").strip()
    if not re.match(r"^[\w.-]+/[\w.-]+$", github_repo):
        raise ValueError(f"Invalid GITHUB_REPOSITORY: {github_repo}")

    ipk_name = f"{app_id}_{version}_all.ipk"
    ipk_path = os.path.join(ROOT, ipk_name)
    if not os.path.isfile(ipk_path):
        raise FileNotFoundError(f"Missing IPK package: {ipk_path}")

    os.makedirs(DIST_DIR, exist_ok=True)
    ipk_sha256, ipk_size = sha256_file(ipk_path)

    source_url = f"https://github.com/{github_repo}"
    release_dl = f"{source_url}/releases/latest/download"
    icon_uri = f"https://raw.githubusercontent.com/{github_repo}/main/webos-tv/app/largeIcon.png"
    short_desc = appinfo.get("appDescription", "Control Android TV with LG Magic Remote over LAN").strip()

    pkg_manifest = {
        "id": app_id,
        "version": version,
        "type": appinfo.get("type", "web"),
        "title": appinfo.get("title", "Magic Remote Bridge"),
        "appDescription": short_desc,
        "iconUri": icon_uri,
        "sourceUrl": source_url,
        "rootRequired": True,
        "ipkUrl": f"{release_dl}/{ipk_name}",
        "ipkHash": {"sha256": ipk_sha256},
        "ipkSize": ipk_size,
    }

    feed = {
        "paging": {
            "page": 1,
            "count": 1,
            "maxPage": 1,
            "itemsTotal": 1,
        },
        "packages": [
            {
                "id": app_id,
                "title": appinfo.get("title", "Magic Remote Bridge"),
                "shortDescription": short_desc,
                "fullDescriptionUrl": f"{release_dl}/description.html",
                "iconUri": icon_uri,
                "manifest": pkg_manifest,
            }
        ],
    }

    with open(os.path.join(DIST_DIR, "repo.json"), "w", encoding="utf-8", newline="\n") as f:
        json.dump(feed, f, indent=2, ensure_ascii=False)
        f.write("\n")

    with open(os.path.join(DIST_DIR, f"{app_id}.manifest.json"), "w", encoding="utf-8", newline="\n") as f:
        json.dump(pkg_manifest, f, indent=2, ensure_ascii=False)
        f.write("\n")

    shutil.copy2(os.path.join(ROOT, "description.html"), os.path.join(DIST_DIR, "description.html"))

    checksums = [f"{ipk_sha256}  {ipk_name}"]
    apk_path = os.path.join(REPO_ROOT, "android-app", "MagicRemoteBridge.apk")
    if os.path.isfile(apk_path):
        apk_sha256, _ = sha256_file(apk_path)
        checksums.append(f"{apk_sha256}  MagicRemoteBridge.apk")

    with open(os.path.join(DIST_DIR, "sha256sums"), "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(checksums) + "\n")

    print(f"Generated Homebrew feed in {DIST_DIR} ({ipk_name}, {ipk_size} bytes)")


if __name__ == "__main__":
    main()
