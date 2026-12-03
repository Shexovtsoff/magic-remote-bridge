#!/usr/bin/env python3
"""Builds and signs MagicRemoteBridge.apk using local JDK and Android SDK Build-Tools."""

import glob
import os
import shutil
import subprocess
import sys
import zipfile

ROOT = os.path.dirname(os.path.abspath(__file__))
IS_WIN = os.name == "nt"


def exe_name(base: str) -> str:
    return f"{base}.exe" if IS_WIN else base


def bat_name(base: str) -> str:
    return f"{base}.bat" if IS_WIN else base


def find_jdk_tool(base_name: str) -> str:
    name = exe_name(base_name)
    candidates = []
    java_home = os.environ.get("JAVA_HOME")
    if java_home:
        candidates.append(os.path.join(java_home, "bin", name))
    on_path = shutil.which(name)
    if on_path:
        candidates.append(on_path)
    if IS_WIN:
        candidates.extend(glob.glob(rf"C:\ST\**\jre\bin\{name}", recursive=True))
        candidates.extend(glob.glob(rf"C:\Program Files\**\bin\{name}", recursive=True))
    for c in candidates:
        if os.path.isfile(c):
            return c
    raise FileNotFoundError(f"Could not find {name} (set JAVA_HOME)")


def find_sdk_root() -> str:
    for env in ("ANDROID_HOME", "ANDROID_SDK_ROOT"):
        val = os.environ.get(env)
        if val and os.path.isdir(val):
            return val
    candidates = [
        os.path.join(os.environ.get("LOCALAPPDATA", ""), "Android", "Sdk"),
        os.path.expanduser("~/Android/Sdk"),
        "/usr/local/lib/android/sdk",
    ]
    for path in candidates:
        if path and os.path.isdir(path):
            return path
    raise FileNotFoundError("Android SDK not found (set ANDROID_HOME)")


def latest_subdir(parent: str) -> str:
    dirs = sorted(
        d for d in glob.glob(os.path.join(parent, "*")) if os.path.isdir(d)
    )
    if not dirs:
        raise FileNotFoundError(f"No versions installed under {parent}")
    return dirs[-1]


def run(cmd: list[str]) -> None:
    print("+", " ".join(cmd))
    res = subprocess.run(cmd)
    if res.returncode != 0:
        sys.exit(res.returncode)


def build_apk() -> str:
    javac = find_jdk_tool("javac")
    keytool = find_jdk_tool("keytool")
    java_bin = os.path.dirname(javac)

    sdk = find_sdk_root()
    bt = latest_subdir(os.path.join(sdk, "build-tools"))
    plat = latest_subdir(os.path.join(sdk, "platforms"))
    android_jar = os.path.join(plat, "android.jar")
    aapt2 = os.path.join(bt, exe_name("aapt2"))
    d8 = os.path.join(bt, bat_name("d8"))
    zipalign = os.path.join(bt, exe_name("zipalign"))
    apksigner = os.path.join(bt, bat_name("apksigner"))

    os.environ["PATH"] = java_bin + os.pathsep + os.environ.get("PATH", "")
    os.environ["JAVA_HOME"] = os.path.dirname(java_bin)

    jni_libs = sorted(
        glob.glob(os.path.join(ROOT, "app", "src", "main", "jniLibs", "*", "libmagicremotebridge.so"))
    )
    if not jni_libs:
        raise FileNotFoundError(
            f"Missing native daemon binary under {os.path.join(ROOT, 'app', 'src', 'main', 'jniLibs')}"
        )

    build_dir = os.path.join(ROOT, "build_out")
    if os.path.exists(build_dir):
        shutil.rmtree(build_dir)
    gen_dir = os.path.join(build_dir, "gen")
    cls_dir = os.path.join(build_dir, "classes")
    dex_dir = os.path.join(build_dir, "dex")
    os.makedirs(gen_dir, exist_ok=True)
    os.makedirs(cls_dir, exist_ok=True)
    os.makedirs(dex_dir, exist_ok=True)

    res_zip = os.path.join(build_dir, "res.zip")
    base_apk = os.path.join(build_dir, "base.apk")
    aligned_apk = os.path.join(build_dir, "aligned.apk")
    out_apk = os.path.join(ROOT, "MagicRemoteBridge.apk")

    run([aapt2, "compile", "--dir", os.path.join(ROOT, "app", "src", "main", "res"), "-o", res_zip])
    run([
        aapt2, "link",
        "--manifest", os.path.join(ROOT, "app", "src", "main", "AndroidManifest.xml"),
        "-I", android_jar,
        "--java", gen_dir,
        "--min-sdk-version", "24",
        "--target-sdk-version", "34",
        "--version-code", "3",
        "--version-name", "0.0.3",
        "-o", base_apk,
        res_zip,
    ])

    java_files = []
    for root_dir in (os.path.join(ROOT, "app", "src", "main", "java"), gen_dir):
        java_files.extend(glob.glob(os.path.join(root_dir, "**", "*.java"), recursive=True))

    run([
        javac,
        "-source", "1.8",
        "-target", "1.8",
        "-Xlint:-options",
        "-encoding", "UTF-8",
        "-classpath", android_jar,
        "-d", cls_dir,
        *java_files,
    ])

    class_files = glob.glob(os.path.join(cls_dir, "**", "*.class"), recursive=True)
    run([d8, "--min-api", "24", "--lib", android_jar, "--output", dex_dir, *class_files])

    with zipfile.ZipFile(base_apk, "a", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.write(os.path.join(dex_dir, "classes.dex"), "classes.dex")
        for so_path in jni_libs:
            abi = os.path.basename(os.path.dirname(so_path))
            zi = zipfile.ZipInfo(f"lib/{abi}/libmagicremotebridge.so")
            zi.compress_type = zipfile.ZIP_DEFLATED
            zi.external_attr = 0o100755 << 16
            with open(so_path, "rb") as f:
                zf.writestr(zi, f.read())

    run([zipalign, "-f", "-p", "4", base_apk, aligned_apk])

    keystore = os.path.join(ROOT, "debug.keystore")
    if not os.path.isfile(keystore):
        run([
            keytool, "-genkeypair", "-v",
            "-keystore", keystore,
            "-storepass", "android",
            "-keypass", "android",
            "-alias", "androiddebugkey",
            "-keyalg", "RSA",
            "-keysize", "2048",
            "-validity", "10000",
            "-dname", "CN=Android Debug,O=Android,C=US",
        ])

    run([
        apksigner, "sign",
        "--ks", keystore,
        "--ks-pass", "pass:android",
        "--key-pass", "pass:android",
        "--ks-key-alias", "androiddebugkey",
        "--out", out_apk,
        aligned_apk,
    ])
    run([apksigner, "verify", out_apk])
    print(f"Built {out_apk} ({os.path.getsize(out_apk)} bytes)")
    return out_apk


if __name__ == "__main__":
    build_apk()
