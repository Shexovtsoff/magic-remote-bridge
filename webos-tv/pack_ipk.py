#!/usr/bin/env python3
"""Packages webos-tv/app and webos-tv/service into a webOS .ipk (no boot autostart)."""

import io
import json
import os
import struct
import tarfile
import time
import zlib

ROOT = os.path.dirname(os.path.abspath(__file__))
APP_DIR = os.path.join(ROOT, "app")
SVC_DIR = os.path.join(ROOT, "service")


def make_png_pixels(width: int, height: int, rows: list[bytearray]) -> bytes:
    def chunk(tag: bytes, data: bytes) -> bytes:
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", crc)

    raw = b"".join(bytes([0]) + bytes(r) for r in rows)
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )


def point_in_poly(x: float, y: float, poly: list[tuple[float, float]]) -> bool:
    inside = False
    n = len(poly)
    j = n - 1
    for i in range(n):
        xi, yi = poly[i]
        xj, yj = poly[j]
        if ((yi > y) != (yj > y)) and (x < (xj - xi) * (y - yi) / (yj - yi + 1e-12) + xi):
            inside = not inside
        j = i
    return inside


def draw_cursor_icon(size: int) -> bytes:
    bg = (30, 34, 41, 255)
    accent = (59, 130, 246, 255)
    white = (248, 250, 252, 255)

    arrow = [
        (0.28, 0.18),
        (0.28, 0.78),
        (0.43, 0.63),
        (0.54, 0.84),
        (0.64, 0.79),
        (0.53, 0.58),
        (0.74, 0.58),
    ]

    cx = cy = size / 2.0
    r_outer = size * 0.44
    rows: list[bytearray] = []
    for y in range(size):
        row = bytearray(size * 4)
        for x in range(size):
            px, py = (x + 0.5) / size, (y + 0.5) / size
            dist = ((x + 0.5 - cx) ** 2 + (y + 0.5 - cy) ** 2) ** 0.5
            color = bg
            if dist <= r_outer:
                color = accent
            if point_in_poly(px, py, arrow):
                color = white
            off = x * 4
            row[off : off + 4] = bytes(color)
        rows.append(row)
    return make_png_pixels(size, size, rows)


def ensure_assets() -> None:
    cursor_path = os.path.join(APP_DIR, "cursor.png")
    if not os.path.exists(cursor_path):
        with open(cursor_path, "wb") as f:
            f.write(make_png_pixels(1, 1, [bytearray([0, 0, 0, 0])]))

    for name, size in [("icon.png", 80), ("miniIcon.png", 80), ("largeIcon.png", 130)]:
        with open(os.path.join(APP_DIR, name), "wb") as f:
            f.write(draw_cursor_icon(size))


def build_tar_gz(entries: list[tuple[str, bytes, int]]) -> bytes:
    buf = io.BytesIO()
    # Subtract 24h so minor clock skew on the TV never triggers tar future-timestamp errors.
    now = int(time.time()) - 86400
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for arcname, data, mode in entries:
            ti = tarfile.TarInfo(name=arcname)
            ti.size = len(data)
            ti.mode = mode
            ti.mtime = now
            tf.addfile(ti, io.BytesIO(data))
    return buf.getvalue()


def collect_dir(src_dir: str, prefix: str) -> list[tuple[str, bytes, int]]:
    out = []
    for base, _, files in sorted(os.walk(src_dir)):
        for fn in sorted(files):
            full = os.path.join(base, fn)
            rel = os.path.relpath(full, src_dir).replace("\\", "/")
            with open(full, "rb") as f:
                data = f.read()
            is_exec = fn.endswith(".sh") or fn == "voiceconductor-stub"
            if is_exec or fn.endswith((".js", ".json", ".html")):
                data = data.replace(b"\r\n", b"\n")
            mode = 0o755 if is_exec else 0o644
            out.append((f"{prefix}/{rel}", data, mode))
    return out


def ar_member(name: str, data: bytes, mtime: int) -> bytes:
    hdr = (
        f"{name:<16}"
        f"{mtime:<12}"
        f"{0:<6}"
        f"{0:<6}"
        f"{'100644':<8}"
        f"{len(data):<10}"
        "`\n"
    ).encode("ascii")
    assert len(hdr) == 60
    pad = b"\n" if len(data) % 2 == 1 else b""
    return hdr + data + pad


def main() -> None:
    ensure_assets()
    with open(os.path.join(APP_DIR, "appinfo.json"), "r", encoding="utf-8") as f:
        appinfo = json.load(f)
    with open(os.path.join(SVC_DIR, "services.json"), "r", encoding="utf-8") as f:
        svcinfo = json.load(f)

    app_id = appinfo["id"]
    version = appinfo["version"]
    svc_id = svcinfo["id"]

    packageinfo = json.dumps(
        {
            "id": app_id,
            "version": version,
            "app": app_id,
            "services": [svc_id],
        },
        indent=2,
    ).encode("utf-8") + b"\n"

    data_entries = []
    data_entries.extend(collect_dir(APP_DIR, f"./usr/palm/applications/{app_id}"))
    data_entries.extend(collect_dir(SVC_DIR, f"./usr/palm/services/{svc_id}"))
    data_entries.append((f"./usr/palm/packages/{app_id}/packageinfo.json", packageinfo, 0o644))
    data_tgz = build_tar_gz(data_entries)

    installed_kb = max(1, sum(len(d) for _, d, _ in data_entries) // 1024)
    control_txt = (
        f"Package: {app_id}\n"
        f"Version: {version}\n"
        "Section: misc\n"
        "Priority: optional\n"
        "Architecture: all\n"
        f"Installed-Size: {installed_kb}\n"
        "Maintainer: MagicRemoteBridge\n"
        f"Description: {appinfo.get('title', app_id)}\n"
        "webOS-Package-Format-Version: 2\n"
    ).encode("utf-8")
    control_tgz = build_tar_gz([("./control", control_txt, 0o644)])

    now = int(time.time()) - 86400
    ipk_bytes = (
        b"!<arch>\n"
        + ar_member("debian-binary", b"2.0\n", now)
        + ar_member("control.tar.gz", control_tgz, now)
        + ar_member("data.tar.gz", data_tgz, now)
    )

    out_path = os.path.join(ROOT, f"{app_id}_{version}_all.ipk")
    with open(out_path, "wb") as f:
        f.write(ipk_bytes)
    print(f"Built {out_path} ({len(ipk_bytes)} bytes)")


if __name__ == "__main__":
    main()
