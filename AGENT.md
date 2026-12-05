# Agent Notes (`AGENT.md`) — Magic Remote Bridge

Operational notes, LG webOS 5.5 behavior, and debugging lessons verified directly in code and live device logs.

---

## 1. Local Test Devices & Deployment

- **LG webOS TV (webOS 5.5, rooted/Homebrew):** `192.168.1.5` (`root@192.168.1.5`, Homebrew SSH port `22`, SSAP WebSocket port `3000`).
  - Homebrew SSH (`port 22`) can be stopped while SSAP (`port 3000`) stays reachable — check `Test-NetConnection 192.168.1.5 -Port 22` before deploying via SSH and ask the user to enable SSH in Homebrew Channel if closed.
- **Android TV:** `192.168.1.4` (`adb connect 192.168.1.4:5555`, Go WebSocket daemon port `41230`).
- **Build & deploy commands:**
  - `python deploy.py --skip-android` — runs Go tests, builds `armeabi-v7a` + `arm64-v8a` daemon binaries, builds `MagicRemoteBridge.apk`, packs `webos-tv/com.magicremote.bridge_<ver>_all.ipk`, and installs to TV over SSH.
  - `python webos-tv/pack_ipk.py && python webos-tv/build_repo.py` — packages `.ipk` and regenerates Homebrew feed files in `webos-tv/dist/`.

---

## 2. Critical LG webOS 5.5 Lifecycle & Compositor Quirks

### System Overlays (`QuickSettings`, Volume OSD, `Home` bar) vs Full App Switches
- Pressing **Settings (⚙️)** (`com.webos.app.quicksettings`, `_WEBOS_SYSTEM_UI_TYPE_OVERLAY`) or opening the bottom **Home** bar (`com.webos.app.home`) shifts compositor focus in **Luna Surface Manager (LSM)** (`WAM WINDOW_FOCUSOUT` -> `window.blur`), while **`SAM FOREGROUND_INFO` stays on `com.webos.app.hdmi3`**.
- **Pitfall:** Calling `window.close()` inside `window.blur` permanently kills `com.magicremote.bridge` (`WAM WINDOW_CLOSED_JS`) and drops the WebSocket (causing Android TV to show disconnected). Because `ssap://com.webos.applicationManager/getForegroundAppInfo` never leaves `com.webos.app.hdmi3`, closing Quick Settings never triggers a relaunch.
- **Rule:** On `window.blur`, call `pauseOverlay()` (release held keys/clicks, send `sendVisible(false)`, restore native LG cursor via `syncNativeCursor()`, keep the WebSocket open). On `window.focus`, `resumeOverlay()` restores capture in ~0 ms.
- When switching to a fullscreen `card` app (e.g., YouTube, Luma, Full Settings `com.palm.app.settings`), `service.js` receives `fgApp !== inputAppId && fgApp !== APP_ID` and calls `notifyCloseOverlays()` (`close` subscription), which triggers `exitOverlay()` -> `window.close()`.
- When `visibilitychange` fires (`!isAppVisible()`) with `autoRegrab` enabled, pause immediately and verify `SERVICE_URI/getStatus` (`lastFgApp !== cfg.inputAppId || !watchEnabled || !ssapPaired`) before calling `window.close()`.

### 10-Second `WebAppMgr` Delay on Completely Empty Transparent Pages
- With `"noSplashOnLaunch": true` and `"spinnerOnLaunch": false` in `webos-tv/app/appinfo.json`, `WebAppMgr` defers `showWindow()` until Chromium reports `firstFrameVisuallyCommitted` (`didFirstVisuallyNonEmptyPaint`) or a hardcoded **10.0-second** fallback timer expires (`WebPageBase::handleLoadFinished -> +10.002s -> firstFrameVisuallyCommitted -> call showWindow`).
- A 100% transparent DOM (`#settingsOverlay { display: none; }` and empty `#capture` with `background: transparent`) produces zero painted pixels on `autoOverlay: true`, hitting the full 10-second delay (whereas interactive launch via Settings UI or older builds with a brief startup silhouette painted immediately).
- **Rule:** Keep an imperceptible non-zero paint on `#capture` (`background: rgba(0, 0, 0, 0.01);`) in `webos-tv/app/index.html` and call `webOSSystem.stageReady()` (`signalStageReady()`) in `webos-tv/app/main.js`. Verified on live TV logs: `handleLoadFinished -> firstFrameVisuallyCommitted` drops from `10.002s` to `0.063s` (`~1.1–1.2s` total from `APPLAUNCH_START` to `WINDOW_FOCUSIN`).

### Grace Period & Cursor State Discipline
- **Grace period boolean trap (`v0.0.3` regression):** Never initialize `watchExit = !switchInput` alongside `if (watchExit || Date.now() >= exitGraceUntil)`. That bypassed `exitGraceUntil` at `0ms` during `autoOverlay` and allowed early HDMI transition jitter to close the app. Initialize `watchExit = false`, require `watchExit && Date.now() >= exitGraceUntil`, and arm `watchExit = true` after `500ms`.
- **Idempotent cursor visibility (`syncNativeCursor()`):** Compute whether LG's native cursor should be shown directly from current state (`!overlayMode || blurPaused || !socket || socket.readyState !== WebSocket.OPEN || document.activeElement === deKeyboard`) instead of manual `cursorLockCount++ / --` counters.

---

## 3. Background Service (`service.js`) & Shell / Device Notes

- **SSAP WebSocket (`127.0.0.1:3000`):**
  - Do NOT clear `ssapClientKey = null` on normal `0x8` WebSocket close frames so cached pairing survives gateway reconnects.
  - Keep `relaunchLockUntil` short (`700ms`) with a `deferredLaunchTimer` fallback instead of dropping an `HDMI` return that lands during cooldown.
  - Note: `service.js` already receives `HDMI 3` transitions in `~0.18s` via SSAP.
- **`luna-send` over SSH:** Non-interactive `luna-send -n 1 ...` calls need `</dev/null` (or open stdin briefly) to avoid premature `LS_SOCK Broken pipe (32)` before receiving replies. Use BusyBox-compatible `ps` without BSD flags (`ps w` fails on BusyBox). Pre-existing `org.webosbrew.inputhook.service` crash-loops on TV logs are unrelated to Magic Remote Bridge.
- **Android Daemon (`android-daemon/main.go`):** WebSocket server on `:41230` sends WS `Ping` every `15s` with a `45s` `ReadMessage` idle timeout; keeping the overlay WebSocket open while paused across TV system overlays avoids spurious Android TV disconnected UI states.

---

## 4. Unified Voice Bridge (`voice-daemon.js` + `voice_atv.go`)

- **Single Port `:41230` & Connection Isolation:**
  - `voice-daemon.js` connects over WebSocket to `ws://<androidIp>:41230/?role=voice` only for the duration of a mic hold (`0x10` VOICE_START, `0x11` VOICE_PCM `16 kHz s16le mono`, `0x12` VOICE_STOP).
  - `serveWS` in `android-daemon/main.go` isolates `?role=voice` (and voice-only sockets) so closing the temporary voice socket never overwrites `activeTV` or releases pointer buttons of the active HDMI overlay WS.
- **LG TV Voice Capture & Default Input Switch:**
  - Root-elevated `com.magicremote.bridge.service` runs `voice-start.sh` -> `voice-loop.sh` -> `voice-daemon.js`, bind-mounting `voiceconductor-stub` over `/usr/sbin/voiceconductor` and claiming `com.webos.service.voiceconductor` on PalmBus.
  - On `setInputEvent` `down`, `ensureAndroidInputActive()` queries `luna://com.webos.applicationManager/getForegroundAppInfo` and immediately calls `applicationManager/launch { id: inputAppId }` if the foreground app is neither `inputAppId` nor `com.magicremote.bridge`.
  - Audio capture uses `luna://com.webos.service.voiceinput/startStreaming` (`{ keyType: "thinQtv", subscribe: true, deviceType: "remote" }`), reading decoded PCM from `/tmp/voiceinput_remote1.soc`. In `/usr/sbin/voiceinput`, remote voice data arrives over Bluetooth HID (`/dev/hidraw*`, decoded via `CSbcInterpreter::decode`); calling `startStreaming` while the remote is idle without pressing the physical Mic button fails with `errorCode: "2000" ("fail to find voice device")`.
- **Android TV `AtvRemoteService` & Mic Arbitration:**
  - `android-daemon/voice_atv.go` configures loopback SNAT (`10.254.254.2` via `iptables`) to talk to `AtvRemoteService` on TLS `:6466`, supports one-time Polo 4-hex PIN pairing (`:6467`) via APK UI / `/pair/start` + `/pair/pin`, and stores the client cert in `/data/local/tmp/atv_voice_cert.pem`.
  - After `VOICE_STOP`, `scheduleIdleRelease(2500ms)` disconnects from `AtvRemoteService` and restarts `com.google.android.tv.remote.service` if `dumpsys media.audio_policy` shows a stale `Audio Policy Mix 1` / submix capture latch, keeping USB/built-in mics free.
