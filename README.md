# Magic Remote Bridge

**English** | [Русский](README.ru.md)

Control an **Android TV** box over your local network with an **LG Magic Remote** (rooted LG webOS TV): air-mouse gyroscope cursor, scroll wheel, clicks, navigation keys, and LG on-screen keyboard text input (Latin, digits, punctuation, Russian & Ukrainian Cyrillic).

---

## Architecture

```text
[LG Magic Remote]
        │
        ▼
[LG webOS TV: com.magicremote.bridge + .service]
  • Transparent floating overlay over HDMI
  • Captures gyro/pointer (com.webos.service.mrcu) & remote keys
  • Auto-closes on Home / app switch (SSAP 127.0.0.1:3000)
  • Auto-detects TV language (EN / RU / UK)
        │
        │  WebSocket (binary frames 0x00..0x05)
        ▼
[Android TV (root): com.magicremote.bridge (Magic Remote Bridge)]
  • ReceiverService + MainActivity UI (port config, autostart, EN / RU / UK)
  • libmagicremotebridge.so (Go): creates virtual /dev/uinput devices
    (MagicRemoteBridgeMouse + MagicRemoteBridgeKeyboard)
  • Direct EV_KEY ASCII/digit injection + UTF-8 paste (Clipboard + Ctrl+V)
```

---

## Features

### LG webOS (`webos-tv/`)
- **On-TV Settings Card:**
  - **Android TV IP** & **Service Port** (default `41230`)
  - Target **HDMI 1–4** input (default `HDMI 3`)
  - **Cursor Speed** (`50` / `75` / `105`)
  - **Language** (`Auto (System)` / `English` / `Русский` / `Українська`)
  - **Re-grab on HDMI return** toggle (automatically reopens transparent overlay when switching back to the configured HDMI)
  - **Start on TV boot** toggle (`ActivityManager` + `/var/lib/webosbrew/init.d/95-magicremote-bridge`)
  - Live **Test Connection** button (`/health`)
- **Zero-flash HDMI return:** overlay starts hidden until explicitly opened; returning to HDMI never flashes the settings card.

### Android TV (`android-app/` + `android-daemon/`)
- **Standard Android TV App** `Magic Remote Bridge` (`com.magicremote.bridge`) — visible in Android Settings → Apps and Android TV Leanback Launcher, cleanly uninstallable at any time without leftover `init.d` scripts (`-watch-exe` terminates the daemon automatically on uninstall).
- **GUI & Configuration:**
  - Custom **Connection Port** (`1024–65535`)
  - **Start**, **Stop**, **Autostart** (`BootReceiver` on `BOOT_COMPLETED`), and **Language** (`Auto / EN / RU / UK`)
  - Live `/dev/uinput` status, local `ws://` / `http://` status dashboard (`/?lang=en|ru|uk`), packet counter, and input test box
- **Multi-language Keyboard Input:**
  - ASCII letters, digits (`0–9`), and punctuation via direct `/dev/uinput` keycodes
  - Cyrillic (`RU` & `UK`) and non-ASCII UTF-8 characters from LG's virtual keyboard via loopback `ClipboardManager` + `Ctrl+V`
- **Multi-ABI Native Packaging:** bundles both **`armeabi-v7a`** and **`arm64-v8a`** binaries.

---

## Remote Controls

| LG Magic Remote | Android TV Action |
| :--- | :--- |
| Pointer movement | Mouse cursor (`MagicRemoteBridgeMouse`) |
| Wheel press / **OK** | Left click (hold > `1.2 s` or move while pressed = drag / long press) |
| Wheel scroll | Vertical scroll (`REL_WHEEL`) |
| **Yellow button** | Right mouse click (`BTN_RIGHT`) |
| **Blue button** | Toggle LG on-screen keyboard (`EN` / `RU` / `UK` / `123`) |
| **Red button** | Android **Home** |
| **Green button** | Android **Menu** |
| **Back** (`461`) | Android **Back** |
| **D-Pad**, **0–9**, media keys, **CH+/-** | Navigation, numbers, media control |
| **Home** (or switching input) | Immediately closes overlay & restores remote to TV |

---

## Compatibility & Limitations

### LG webOS
- **Tested on:** **webOS 5.5** (rooted via Homebrew Channel).
- **webOS 6 / 22 / 23 / 24 caveats:**
  - **Root required for autostart & SSH deploy:** `/var/lib/webosbrew/init.d/95-magicremote-bridge` and `appInstallService/dev/install` require a rooted TV (`webosbrew`). On non-rooted Developer Mode TVs, `init.d` boot autostart is unavailable and DevMode tokens expire periodically.
  - **Newer webOS policies:** webOS 6–24 tightened permissions on `floating` / `transparent` WebAppMgr windows and started migrating `com.webos.service.mrcu` from `sensor/getSensorData` to `sensor2/getSensorEventData`.
  - **Local SSAP:** HDMI switching detection uses `127.0.0.1:3000`. *LG Connect Apps* must be enabled on the TV (first pairing prompt is saved to `SsapClientKey`); webOS 23/24 may require `3001`/`wss://`.

### Android / Android TV
- **Tested on:** **Android 9** (`armeabi-v7a`, slimBOXtv with root).
- **Supported versions & ABIs:** `minSdk 24` (Android 7.0+), `targetSdk 34` (Android 14), tested for **Android 9+** on **`armeabi-v7a`** and **`arm64-v8a`**.
- **Root (`su`) required:** `/dev/uinput` cannot be opened by unprivileged apps; root (`SuperSU` / `Magisk`) is mandatory (on `Magisk` + `SELinux Enforcing`, grant root once on first launch).
- **Cyrillic / Unicode paste:** non-ASCII characters rely on `ClipboardManager` + `Ctrl+V`; custom input fields that ignore `Ctrl+V` only accept ASCII/digits.

---

## Build, Deploy & Releases

### Install via webOS Homebrew Channel (LG TV)
Add the repository URL in **Homebrew Channel → Settings → Repositories → Add repository**:
```text
https://github.com/Shexovtsoff/magic-remote-bridge/releases/latest/download/repo.json
```
Then install **Magic Remote Bridge** directly on your LG TV (and download `MagicRemoteBridge.apk` from [Releases](https://github.com/Shexovtsoff/magic-remote-bridge/releases/latest) for your Android TV box).

### Quick Deploy to Both Devices (via PC)
```bash
python deploy.py --android-ip 192.168.1.4 --tv-ip 192.168.1.5
```
Options: `--skip-android`, `--skip-tv`, `--tv-user`, `--tv-pass`, `--adb`.

### Manual Component Builds
1. **Go daemon tests:** `cd android-daemon && go test -v ./...`
2. **Android APK (`MagicRemoteBridge.apk`):** `python android-app/build_apk.py` (requires Go-built `.so` in `jniLibs/`, JDK 17+, Android SDK `build-tools;34.0.0` + `platforms;android-34`)
3. **webOS IPK:** `python webos-tv/pack_ipk.py`

### GitHub Releases
Pushing a version tag (e.g. `git tag v0.0.2 && git push origin v0.0.2`) triggers [.github/workflows/release.yml](.github/workflows/release.yml) to build and attach `MagicRemoteBridge.apk`, `com.magicremote.bridge_*.ipk`, `repo.json`, and `sha256sums` to a GitHub Release automatically.

---

## Credits
- [Cathwyler/MagicRemoteService](https://github.com/Cathwyler/MagicRemoteService) for the binary pointer/keyboard WebSocket protocol and `com.webos.service.mrcu` gyro math.
- **webOS Homebrew (`webosbrew.org`)**.
