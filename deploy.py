#!/usr/bin/env python3
"""Builds and deploys Magic Remote Bridge to Android TV (ADB) and LG webOS TV (SSH)."""

import argparse
import os
import subprocess
import sys
import shutil

ROOT = os.path.dirname(os.path.abspath(__file__))


def run(cmd: list[str], env: dict[str, str] | None = None, check: bool = True) -> int:
    print("+", " ".join(cmd))
    res = subprocess.run(cmd, env=env)
    if check and res.returncode != 0:
        sys.exit(res.returncode)
    return res.returncode


def build_android_daemon() -> None:
    run(["go", "test", "./..."], env=os.environ.copy())

    targets = [
        ("armeabi-v7a", {"GOOS": "linux", "GOARCH": "arm", "GOARM": "7", "CGO_ENABLED": "0"}),
        ("arm64-v8a", {"GOOS": "linux", "GOARCH": "arm64", "CGO_ENABLED": "0"}),
    ]
    for abi, go_env in targets:
        env = os.environ.copy()
        env.update(go_env)
        jni_bin = os.path.join(
            ROOT, "android-app", "app", "src", "main", "jniLibs", abi, "libmagicremotebridge.so"
        )
        os.makedirs(os.path.dirname(jni_bin), exist_ok=True)
        run(["go", "build", "-ldflags=-s -w", "-o", jni_bin, "."], env=env)


def build_android_apk() -> str:
    sys.path.insert(0, os.path.join(ROOT, "android-app"))
    from build_apk import build_apk
    return build_apk()


def deploy_android(adb_bin: str, android_ip: str, apk_path: str) -> None:
    target = f"{android_ip}:5555"
    run([adb_bin, "connect", target])
    run([
        adb_bin, "-s", target, "shell",
        "killall atv-voice-bridge magicremoted libmagicremoted.so magicremotebridge libmagicremotebridge.so 2>/dev/null; "
        "rm -f /data/media/0/init.d/90_magic_remote /data/local/magicremoted /data/local/tmp/magicremoted.pid /data/local/tmp/magicremote-bridge.pid /data/local/tmp/atv-voice-bridge; true"
    ])
    run([adb_bin, "-s", target, "uninstall", "com.magicremote.receiver"], check=False)
    run([adb_bin, "-s", target, "install", "-r", "-d", apk_path])
    run([
        adb_bin, "-s", target, "shell",
        "am start -n com.magicremote.bridge/.MainActivity"
    ])


def build_webos_ipk() -> str:
    pack_script = os.path.join(ROOT, "webos-tv", "pack_ipk.py")
    run([sys.executable, pack_script])
    import json
    with open(os.path.join(ROOT, "webos-tv", "app", "appinfo.json"), "r", encoding="utf-8") as f:
        info = json.load(f)
    return os.path.join(ROOT, "webos-tv", f"{info['id']}_{info['version']}_all.ipk")


def deploy_webos(tv_ip: str, tv_user: str, tv_pass: str, ipk_path: str) -> None:
    askpass = os.path.join(ROOT, ".askpass_tmp.cmd")
    with open(askpass, "w", encoding="ascii") as f:
        f.write(f"@echo {tv_pass}\n")
    try:
        env = os.environ.copy()
        env["SSH_ASKPASS"] = askpass
        env["SSH_ASKPASS_REQUIRE"] = "force"
        env["DISPLAY"] = "dummy"
        remote_ipk = "/tmp/magicremote_install.ipk"
        run(["scp", "-o", "StrictHostKeyChecking=accept-new", ipk_path, f"{tv_user}@{tv_ip}:{remote_ipk}"], env=env)
        install_cmd = (
            "OLD_SVC=/media/developer/apps/usr/palm/services/com.magicremote.android.service; "
            "NEW_SVC=/media/developer/apps/usr/palm/services/com.magicremote.bridge.service; "
            "mkdir -p /tmp/mr_mig; "
            "[ -f \"$OLD_SVC/SsapClientKey\" ] && cp \"$OLD_SVC/SsapClientKey\" /tmp/mr_mig/SsapClientKey; "
            "[ -f \"$OLD_SVC/config.json\" ] && cp \"$OLD_SVC/config.json\" /tmp/mr_mig/config.json; "
            "[ -f \"$NEW_SVC/SsapClientKey\" ] && cp \"$NEW_SVC/SsapClientKey\" /tmp/mr_mig/SsapClientKey; "
            "[ -f \"$NEW_SVC/config.json\" ] && cp \"$NEW_SVC/config.json\" /tmp/mr_mig/config.json; "
            "rm -f /var/lib/webosbrew/init.d/95-magicremote; "
            "luna-send -n 1 -f luna://com.webos.appInstallService/dev/remove '{\"id\":\"com.magicremote.android\"}' </dev/null >/dev/null 2>&1 || true; "
            "luna-send -i -f luna://com.webos.appInstallService/dev/install "
            f"'{{\"id\":\"com.magicremote.bridge\",\"ipkUrl\":\"{remote_ipk}\",\"subscribe\":true}}' </dev/null & "
            "P=$!; sleep 6; kill $P 2>/dev/null || true; "
            f"rm -f {remote_ipk}; "
            "[ -f /tmp/mr_mig/SsapClientKey ] && [ ! -f \"$NEW_SVC/SsapClientKey\" ] && cp /tmp/mr_mig/SsapClientKey \"$NEW_SVC/SsapClientKey\"; "
            "[ -f /tmp/mr_mig/config.json ] && [ ! -f \"$NEW_SVC/config.json\" ] && cp /tmp/mr_mig/config.json \"$NEW_SVC/config.json\"; "
            "rm -rf /tmp/mr_mig; "
            "chmod 755 \"$NEW_SVC\"/*.sh \"$NEW_SVC/voiceconductor-stub\" 2>/dev/null || true; "
            "ln -sf \"$NEW_SVC/autostart.sh\" /var/lib/webosbrew/init.d/95-magicremote-bridge; "
            "[ -f /tmp/mr-voice.loop.pid ] && kill $(cat /tmp/mr-voice.loop.pid 2>/dev/null) 2>/dev/null || true; "
            "[ -f /tmp/mr-voice.pid ] && kill $(cat /tmp/mr-voice.pid 2>/dev/null) 2>/dev/null || true; "
            "rm -f /tmp/mr-voice.loop.pid /tmp/mr-voice.pid; "
            "luna-send -n 1 luna://org.webosbrew.hbchannel.service/elevateService '{\"id\":\"com.magicremote.bridge.service\"}' </dev/null || true; "
            "sleep 1; "
            "for p in $(ps | grep 'com\\.magicremote\\.bridge\\.service' | grep -v grep | awk '{print $1}'); do kill $p 2>/dev/null || true; done; "
            "sleep 1; "
            "luna-send -n 1 -f luna://com.magicremote.bridge.service/bootInit '{}' </dev/null"
        )
        run(["ssh", "-n", "-o", "StrictHostKeyChecking=accept-new", f"{tv_user}@{tv_ip}", install_cmd], env=env)
    finally:
        if os.path.exists(askpass):
            os.remove(askpass)


def main() -> None:
    p = argparse.ArgumentParser(description="Build and deploy Magic Remote Bridge")
    p.add_argument("--android-ip", default="192.168.1.4")
    p.add_argument("--tv-ip", default="192.168.1.5")
    p.add_argument("--tv-user", default="root")
    p.add_argument("--tv-pass", default="alpine")
    p.add_argument("--adb", default=shutil.which("adb") or r"C:\platform-tools\adb.exe")
    p.add_argument("--skip-android", action="store_true")
    p.add_argument("--skip-tv", action="store_true")
    args = p.parse_args()

    os.chdir(os.path.join(ROOT, "android-daemon"))
    build_android_daemon()
    os.chdir(ROOT)
    apk_path = build_android_apk()
    if not args.skip_android:
        deploy_android(args.adb, args.android_ip, apk_path)

    ipk_path = build_webos_ipk()
    if not args.skip_tv:
        deploy_webos(args.tv_ip, args.tv_user, args.tv_pass, ipk_path)


if __name__ == "__main__":
    main()
