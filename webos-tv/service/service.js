"use strict";

var Service = require("webos-service");
var Http = require("http");
var Crypto = require("crypto");
var Fs = require("fs");
var Path = require("path");
var Cp = require("child_process");

var APP_ID = "com.magicremote.bridge";
var SERVICE_ID = APP_ID + ".service";
var CONFIG_PATH = "./config.json";
var TMP_VOICE_CFG = "/tmp/mr-voice-config.json";
var VOICE_PID_FILE = "/tmp/mr-voice.pid";
var VOICE_STATUS_FILE = "/tmp/mr-voice.status.json";
var SSAP_KEY_PATH = "./SsapClientKey";
var BOOT_ACTIVITY_NAME = "MagicRemoteBridgeBoot";

var serService = new Service(SERVICE_ID);

var state = {
	bootAutostart: false,
	watchEnabled: false,
	inputAppId: "com.webos.app.hdmi3",
	androidIp: "192.168.1.4",
	voicePort: 41230,
	voiceEnabled: true
};

var keepAliveActivity = null;
var ssapClientKey = null;
var ssapSeq = 1;
var ssapSocket = null;
var ssapTimer = null;

var lastFgApp = "";
var leftTargetInput = false;
var relaunchLockUntil = 0;
var deferredLaunchTimer = null;

var closeSubscribers = {};

function isRoot() {
	return typeof process.getuid === "function" && process.getuid() === 0;
}

function readJsonSafe(p) {
	try {
		return JSON.parse(Fs.readFileSync(p, { encoding: "utf8" }));
	} catch (e) {
		return null;
	}
}

function isVoiceRunning() {
	try {
		var pid = parseInt(Fs.readFileSync(VOICE_PID_FILE, { encoding: "utf8" }), 10);
		if (!pid) return false;
		process.kill(pid, 0);
		return pid;
	} catch (e) {
		return 0;
	}
}

function writeVoiceConfig() {
	try {
		Fs.writeFileSync(TMP_VOICE_CFG, JSON.stringify({
			androidIp: state.androidIp,
			voicePort: state.voicePort,
			inputAppId: state.inputAppId,
			voiceEnabled: state.voiceEnabled
		}), { encoding: "utf8" });
	} catch (e) {}
}

function syncVoiceDaemon(forceRestart) {
	writeVoiceConfig();
	if (!isRoot()) {
		return;
	}
	var script = state.voiceEnabled ? "voice-start.sh" : "voice-stop.sh";
	var scriptPath = Path.join(__dirname, script);
	if (!Fs.existsSync(scriptPath)) {
		return;
	}
	if (state.voiceEnabled && !forceRestart && isVoiceRunning()) {
		return;
	}
	try {
		var p = Cp.spawn("/bin/sh", [scriptPath], { detached: true, stdio: "ignore" });
		p.unref();
	} catch (e) {}
}

function loadSavedState() {
	var parsed = readJsonSafe(CONFIG_PATH);
	var migrated = false;
	if (parsed && typeof parsed === "object") {
		if (typeof parsed.bootAutostart === "boolean") {
			state.bootAutostart = parsed.bootAutostart;
		}
		if (parsed.inputAppId) {
			state.inputAppId = String(parsed.inputAppId);
		}
		if (parsed.androidIp) {
			state.androidIp = String(parsed.androidIp);
		}
		if (parsed.voicePort) {
			var vp = parseInt(parsed.voicePort, 10);
			// Migrate old standalone voice bridge test port (41235) to unified daemon port (41230).
			if (vp === 41235 && !parsed.androidPort) {
				state.voicePort = 41230;
				migrated = true;
			} else if (vp > 0 && vp <= 65535) {
				state.voicePort = vp;
			}
		}
		if (parsed.androidPort) {
			var ap = parseInt(parsed.androidPort, 10);
			if (ap > 0 && ap <= 65535) state.voicePort = ap;
		}
		if (typeof parsed.voiceEnabled === "boolean") {
			state.voiceEnabled = parsed.voiceEnabled;
		}
	}
	if (migrated) {
		saveState();
	} else {
		writeVoiceConfig();
	}

	try {
		var key = Fs.readFileSync(SSAP_KEY_PATH, { encoding: "utf8" });
		if (key) {
			ssapClientKey = key.trim();
		}
	} catch (e) {}
}

function saveState() {
	try {
		Fs.writeFileSync(CONFIG_PATH, JSON.stringify({
			bootAutostart: state.bootAutostart,
			inputAppId: state.inputAppId,
			androidIp: state.androidIp,
			voicePort: state.voicePort,
			voiceEnabled: state.voiceEnabled
		}, null, 2), { encoding: "utf8" });
	} catch (e) {}
	writeVoiceConfig();
}

function ensureKeepAlive(enable) {
	if (enable && !keepAliveActivity) {
		serService.activityManager.create("MagicRemoteBridgeWatch", function (act) {
			keepAliveActivity = act;
		});
	} else if (!enable && keepAliveActivity) {
		try {
			keepAliveActivity.complete();
		} catch (e) {}
		keepAliveActivity = null;
	}
}

function syncBootActivity(enable) {
	if (enable) {
		serService.call("luna://com.palm.activitymanager/create", {
			activity: {
				name: BOOT_ACTIVITY_NAME,
				description: "Magic Remote Bridge boot watcher",
				type: {
					foreground: true,
					persist: true,
					explicit: true
				},
				schedule: {
					precise: true,
					interval: "00d00h00m05s"
				},
				callback: {
					method: "luna://" + SERVICE_ID + "/bootInit"
				}
			},
			start: true,
			replace: true
		}, function () {});
	} else {
		serService.call("luna://com.palm.activitymanager/cancel", {
			activityName: BOOT_ACTIVITY_NAME
		}, function () {});
	}
}

function notifyCloseOverlays() {
	for (var token in closeSubscribers) {
		if (Object.prototype.hasOwnProperty.call(closeSubscribers, token)) {
			try {
				closeSubscribers[token].respond({ returnValue: true });
			} catch (e) {}
		}
	}
}

function applyWatchMode(enabled, relaunchIfAlreadyOnTarget) {
	state.watchEnabled = Boolean(enabled);
	leftTargetInput = Boolean(relaunchIfAlreadyOnTarget);
	ensureKeepAlive(state.watchEnabled);
	if (state.watchEnabled) {
		startSsapIfNeeded();
	} else {
		stopSsap();
	}
}

var metClose = serService.register("close");
metClose.on("request", function (msg) {
	if (msg.isSubscription) {
		closeSubscribers[msg.uniqueToken] = msg;
		msg.respond({ subscribed: true, returnValue: true });
	} else {
		msg.respond({ returnValue: true });
	}
});
metClose.on("cancel", function (msg) {
	delete closeSubscribers[msg.uniqueToken];
});

var metBootInit = serService.register("bootInit");
metBootInit.on("request", function (msg) {
	loadSavedState();
	if (state.bootAutostart) {
		applyWatchMode(true, true);
	} else {
		applyWatchMode(false, false);
		syncBootActivity(false);
	}
	syncVoiceDaemon(false);
	msg.respond({
		returnValue: true,
		bootAutostart: state.bootAutostart,
		watchEnabled: state.watchEnabled,
		inputAppId: state.inputAppId,
		androidIp: state.androidIp,
		voicePort: state.voicePort,
		voiceEnabled: state.voiceEnabled,
		isRoot: isRoot(),
		voiceRunning: Boolean(isVoiceRunning())
	});
});

var metSetWatch = serService.register("setWatch");
metSetWatch.on("request", function (msg) {
	var payload = msg.payload || {};
	if (payload.inputAppId) {
		state.inputAppId = String(payload.inputAppId);
	}
	if (payload.androidIp) {
		state.androidIp = String(payload.androidIp).trim();
	}
	if (payload.voicePort) {
		var vp = parseInt(payload.voicePort, 10);
		if (vp > 0 && vp <= 65535) state.voicePort = vp;
	}
	if (payload.androidPort) {
		var ap = parseInt(payload.androidPort, 10);
		if (ap > 0 && ap <= 65535) state.voicePort = ap;
	}
	var voiceToggled = false;
	if (typeof payload.voiceEnabled === "boolean") {
		voiceToggled = (state.voiceEnabled !== payload.voiceEnabled);
		state.voiceEnabled = payload.voiceEnabled;
	}
	if (typeof payload.bootAutostart === "boolean") {
		state.bootAutostart = payload.bootAutostart;
		syncBootActivity(state.bootAutostart);
	}
	saveState();
	syncVoiceDaemon(voiceToggled);

	if (typeof payload.enabled === "boolean") {
		applyWatchMode(payload.enabled, false);
	}

	msg.respond({
		returnValue: true,
		bootAutostart: state.bootAutostart,
		watchEnabled: state.watchEnabled,
		inputAppId: state.inputAppId,
		androidIp: state.androidIp,
		voicePort: state.voicePort,
		voiceEnabled: state.voiceEnabled,
		isRoot: isRoot(),
		voiceRunning: Boolean(isVoiceRunning())
	});
});

var metStatus = serService.register("getStatus");
metStatus.on("request", function (msg) {
	msg.respond({
		returnValue: true,
		bootAutostart: state.bootAutostart,
		watchEnabled: state.watchEnabled,
		inputAppId: state.inputAppId,
		androidIp: state.androidIp,
		voicePort: state.voicePort,
		voiceEnabled: state.voiceEnabled,
		isRoot: isRoot(),
		voiceRunning: Boolean(isVoiceRunning()),
		voiceStatus: readJsonSafe(VOICE_STATUS_FILE),
		lastFgApp: lastFgApp,
		ssapPaired: Boolean(ssapClientKey)
	});
});

function stopSsap() {
	if (ssapTimer) {
		clearTimeout(ssapTimer);
		ssapTimer = null;
	}
	if (deferredLaunchTimer) {
		clearTimeout(deferredLaunchTimer);
		deferredLaunchTimer = null;
	}
	if (ssapSocket) {
		var s = ssapSocket;
		ssapSocket = null;
		try { s.end(); } catch (e) {}
	}
}

function triggerAutoLaunch() {
	var now = Date.now();
	if (now <= relaunchLockUntil) {
		if (!deferredLaunchTimer) {
			deferredLaunchTimer = setTimeout(function () {
				deferredLaunchTimer = null;
				if (state.watchEnabled && leftTargetInput && lastFgApp === state.inputAppId) {
					triggerAutoLaunch();
				}
			}, Math.max(50, relaunchLockUntil - now + 20));
		}
		return;
	}
	leftTargetInput = false;
	relaunchLockUntil = now + 700;
	serService.call("luna://com.webos.applicationManager/launch", {
		id: APP_ID,
		params: { autoOverlay: true }
	});
}

function startSsapIfNeeded() {
	if (!state.watchEnabled || ssapSocket || ssapTimer) {
		return;
	}
	connectSsap();
}

function connectSsap() {
	if (!state.watchEnabled) {
		return;
	}
	var wsKey = new Buffer("13-" + Date.now()).toString("base64");
	var expectedAccept = Crypto.createHash("sha1")
		.update(wsKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")
		.digest("base64");

	var req = Http.request({
		host: "127.0.0.1",
		port: 3000,
		headers: {
			Connection: "Upgrade",
			Upgrade: "websocket",
			"Sec-WebSocket-Version": 13,
			"Sec-WebSocket-Key": wsKey
		}
	});

	req.on("error", function () {
		if (state.watchEnabled && !ssapTimer) {
			ssapTimer = setTimeout(function () {
				ssapTimer = null;
				connectSsap();
			}, 1000);
		}
	});
	req.end();

	req.on("upgrade", function (res, soc) {
		if (res.headers["sec-websocket-accept"] !== expectedAccept) {
			soc.end();
			return;
		}
		ssapSocket = soc;
		soc.setTimeout(0);
		soc.setNoDelay(true);

		soc.on("error", function () {});

		soc.on("close", function () {
			if (ssapSocket === soc) {
				ssapSocket = null;
			}
			if (state.watchEnabled && !ssapTimer) {
				ssapTimer = setTimeout(function () {
					ssapTimer = null;
					connectSsap();
				}, 1000);
			}
		});

		soc.on("data", function (chunk) {
			unframe(chunk, function (op, mask, data) {
				if (op === 0x9) {
					var pong = new Buffer(data.length + 2);
					pong[0] = 0x8A;
					pong[1] = data.length;
					data.copy(pong, 2);
					soc.write(pong);
					return;
				}
				if (op === 0x8) {
					try { soc.end(); } catch (e) {}
					return;
				}
				if (op !== 0x1) {
					return;
				}
				if (mask) {
					for (var i = 0; i < data.length; i++) {
						data[i] ^= mask[i % 4];
					}
				}
				try {
					var msg = JSON.parse(data.toString("utf8"));
					handleSsapMessage(soc, msg);
				} catch (e) {}
			});
		});

		sendText(soc, {
			type: "hello",
			id: ssapSeq++,
			payload: {
				deviceType: "tv",
				deviceOS: "webOS",
				appId: APP_ID,
				appName: "Magic Remote Bridge"
			}
		});
	});
}

function handleSsapMessage(soc, msg) {
	if (msg.type === "hello") {
		var regPayload = {
			pairingType: "PROMPT",
			manifest: { permissions: ["READ_RUNNING_APPS"] }
		};
		if (ssapClientKey) {
			regPayload["client-key"] = ssapClientKey;
		}
		sendText(soc, {
			type: "register",
			id: ssapSeq++,
			payload: regPayload
		});
		return;
	}

	if (msg.type === "registered") {
		ssapClientKey = msg.payload["client-key"];
		Fs.writeFile(SSAP_KEY_PATH, ssapClientKey, { encoding: "utf8" }, function () {});
		sendText(soc, {
			type: "subscribe",
			uri: "ssap://com.webos.applicationManager/getForegroundAppInfo",
			id: ssapSeq++,
			payload: {}
		});
		return;
	}

	if (msg.type === "response" && msg.payload && msg.payload.appId) {
		var fgApp = msg.payload.appId;
		lastFgApp = fgApp;
		if (!state.watchEnabled) {
			return;
		}

		if (fgApp === state.inputAppId) {
			if (leftTargetInput) {
				triggerAutoLaunch();
			}
		} else if (fgApp !== APP_ID) {
			if (deferredLaunchTimer) {
				clearTimeout(deferredLaunchTimer);
				deferredLaunchTimer = null;
			}
			leftTargetInput = true;
			notifyCloseOverlays();
		}
	}
}

function sendText(soc, obj) {
	var str = JSON.stringify(obj);
	var len = Buffer.byteLength(str);
	var headerLen = len > 0xFFFF ? 10 : (len > 0x7D ? 4 : 2);
	var out = new Buffer(headerLen + len);
	out[0] = 0x81;
	if (len > 0xFFFF) {
		out[1] = 0x7F;
		out.fill(0, 2, 6);
		out.writeUInt32BE(len, 6);
	} else if (len > 0x7D) {
		out[1] = 0x7E;
		out.writeUInt16BE(len, 2);
	} else {
		out[1] = len;
	}
	out.write(str, headerLen, len, "utf8");
	soc.write(out);
}

function unframe(buf, cb) {
	var offset = 0;
	while (offset + 2 <= buf.length) {
		var op = buf[offset] & 0x0F;
		var masked = (buf[offset + 1] & 0x80) !== 0;
		var len = buf[offset + 1] & 0x7F;
		var hdr = offset + 2;
		if (len === 126) {
			if (offset + 4 > buf.length) break;
			len = buf.readUInt16BE(offset + 2);
			hdr = offset + 4;
		} else if (len === 127) {
			if (offset + 10 > buf.length) break;
			len = buf.readUInt32BE(offset + 6);
			hdr = offset + 10;
		}
		var mask;
		var dataStart = hdr;
		if (masked) {
			mask = buf.slice(hdr, hdr + 4);
			dataStart = hdr + 4;
		}
		var dataEnd = dataStart + len;
		if (dataEnd > buf.length) break;
		cb(op, mask, buf.slice(dataStart, dataEnd));
		offset = dataEnd;
	}
}

loadSavedState();
if (state.bootAutostart) {
	applyWatchMode(true, true);
}
if (state.voiceEnabled) {
	syncVoiceDaemon(false);
}
