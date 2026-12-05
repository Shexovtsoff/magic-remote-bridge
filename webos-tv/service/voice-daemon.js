// Magic Remote Voice Bridge daemon for rooted LG webOS TV (Node 8, zero npm deps).
// Claims com.webos.service.voiceconductor, captures 16 kHz s16le mono PCM via
// luna://com.webos.service.voiceinput, and streams frames to atv-voice-bridge over WebSocket.
"use strict";

var palmbus = require("palmbus");
var net = require("net");
var fs = require("fs");
var path = require("path");
var crypto = require("crypto");

var APP_ID = "com.magicremote.bridge";
var VC = "com.webos.service.voiceconductor";
var VI = "luna://com.webos.service.voiceinput/";
var VI_PARAMS = { keyType: "thinQtv", deviceType: "remote" };
var VC_API = "/usr/share/luna-service2/api-permissions.d/" + VC + ".api.json";

var TMP_CFG = "/tmp/mr-voice-config.json";
var LOCAL_CFG = path.join(__dirname, "config.json");
var PID_FILE = "/tmp/mr-voice.pid";
var STATUS_FILE = "/tmp/mr-voice.status.json";

var NOSPY_ANSWER_PID = "/tmp/lifesgoodwithoutspying.answer." + VC + ".pid";
var NOSPY_CLAIM = "/tmp/lifesgoodwithoutspying.claim." + VC;

var MSG_VOICE_START = 0x10;
var MSG_VOICE_PCM = 0x11;
var MSG_VOICE_STOP = 0x12;

var handles = null;
var session = null;

var state = {
	pid: process.pid,
	vcHeld: false,
	vcError: "",
	target: "",
	lastKeyAt: "",
	lastKeyEvent: "",
	lastMicOpenMs: 0,
	lastBytes: 0,
	lastError: "",
	updatedAt: ""
};

function log() {
	var msg = new Date().toISOString().slice(11, 23) + " " + Array.prototype.join.call(arguments, " ");
	try {
		process.stdout.write(msg + "\n");
	} catch (e) {}
}

function saveStatus() {
	state.updatedAt = new Date().toISOString();
	try {
		fs.writeFileSync(STATUS_FILE, JSON.stringify(state));
	} catch (e) {}
}

function readJson(p) {
	try {
		return JSON.parse(fs.readFileSync(p, "utf8"));
	} catch (e) {
		return null;
	}
}

function loadConfig() {
	var base = readJson(LOCAL_CFG) || {};
	var ov = readJson(TMP_CFG) || {};
	var vp = parseInt(ov.voicePort || base.voicePort || base.androidPort || 41230, 10) || 41230;
	if (vp === 41235 && !ov.voicePort && !base.voicePort) {
		vp = 41230;
	}
	var cfg = {
		androidIp: String(ov.androidIp || base.androidIp || "192.168.1.4").trim(),
		voicePort: vp,
		inputAppId: String(ov.inputAppId || base.inputAppId || "com.webos.app.hdmi3").trim() || "com.webos.app.hdmi3",
		maxSeconds: parseInt(ov.maxSeconds || base.maxSeconds || 15, 10) || 15
	};
	state.target = cfg.androidIp + ":" + cfg.voicePort;
	return cfg;
}

try {
	fs.writeFileSync(PID_FILE, String(process.pid) + "\n");
} catch (e) {}
loadConfig();
saveStatus();

// ------------------------------------------------------------------ Luna: claim voiceconductor
var VC_ANSWERS = {
	setInputEvent: {},
	getSupportedLanguages: { voiceEngines: {}, voiceLanguages: {} },
	register: { subscribed: true }
};

function vcMethods() {
	var methods = {};
	var api = false;
	function add(cat, m) {
		if (!methods[cat]) methods[cat] = {};
		methods[cat][m] = 1;
	}
	try {
		var raw = fs.readFileSync(VC_API, "utf8");
		var matches = raw.match(/com\.webos\.service\.voiceconductor\/[A-Za-z0-9_\/]+/g) || [];
		matches.forEach(function (p) {
			var rest = p.slice(VC.length);
			var at = rest.lastIndexOf("/");
			var m = rest.slice(at + 1);
			if (m && m !== "*") {
				add(rest.slice(0, at) || "/", m);
				api = true;
			}
		});
	} catch (e) {}
	["/", "/system"].forEach(function (cat) {
		add(cat, "setInputEvent");
		add(cat, "getSupportedLanguages");
	});
	add("/interactor", "register");
	return { methods: methods, api: api };
}

function procStartTime(pid) {
	var st = fs.readFileSync("/proc/" + pid + "/stat", "utf8");
	return st.slice(st.lastIndexOf(")") + 2).split(" ")[19];
}

function nospyClaim() {
	try {
		var pid = parseInt(fs.readFileSync(NOSPY_ANSWER_PID, "utf8"), 10);
		if (!pid) return false;
		var cmd = fs.readFileSync("/proc/" + pid + "/cmdline", "utf8");
		if (cmd.indexOf("nospy-luna-stub.js") < 0) return false;
		fs.writeFileSync(NOSPY_CLAIM, process.pid + " " + procStartTime(process.pid) + " " + APP_ID + "\n");
		try { process.kill(pid, "SIGTERM"); } catch (e) {}
		log("nospy: claimed", VC, "from stub", pid);
		return true;
	} catch (e) {
		return false;
	}
}

function sender(msg) {
	var s = "";
	["senderServiceName", "applicationID", "sender"].some(function (f) {
		try {
			s = typeof msg[f] === "function" ? String(msg[f]() || "") : "";
		} catch (e) {
			s = "";
		}
		return s;
	});
	return s || "?";
}

function onVcRequest(msg) {
	var raw = String(msg.payload() || "{}");
	var body = {};
	try { body = JSON.parse(raw); } catch (e) {}
	var cat = msg.category();
	var m = msg.method();
	var from = sender(msg);
	var known = Object.prototype.hasOwnProperty.call(VC_ANSWERS, m);
	var resp = known ? JSON.parse(JSON.stringify(VC_ANSWERS[m])) : { errorCode: -1, errorText: "not supported" };
	resp.returnValue = known;
	try { msg.respond(JSON.stringify(resp)); } catch (e) {}

	if (m === "setInputEvent") {
		state.lastKeyAt = new Date().toISOString();
		state.lastKeyEvent = String(body.event || "?");
		log("key:", body.event, body.inputType || "", "from", from);
		saveStatus();
		if (body.event === "down") {
			startSession(from);
		} else if (body.event === "up") {
			stopSession("key up");
		}
	} else {
		log("vc:", (cat === "/" ? "" : cat) + "/" + m, "from", from);
	}
}

function registerVc(attempt) {
	attempt = attempt || 0;
	var reg = vcMethods();
	var count = 0;
	try {
		var hs = [false, true].map(function (pub) {
			var h = new palmbus.Handle(VC, pub);
			count = 0;
			Object.keys(reg.methods).forEach(function (cat) {
				Object.keys(reg.methods[cat]).forEach(function (m) {
					h.registerMethod(cat, m);
					count++;
				});
			});
			h.addListener("request", onVcRequest);
			return h;
		});
		handles = hs;
		state.vcHeld = true;
		state.vcError = "";
		saveStatus();
		log("registered", VC, "(" + count + " methods, api=" + reg.api + ")");
	} catch (e) {
		state.vcHeld = false;
		state.vcError = e.message || String(e);
		saveStatus();
		if (attempt % 10 === 0) {
			log("register", VC, "failed (attempt " + (attempt + 1) + "):", state.vcError);
		}
		nospyClaim();
		setTimeout(function () { registerVc(attempt + 1); }, attempt < 10 ? 1000 : 5000);
	}
}

// ------------------------------------------------------------------ Minimal RFC6455 WebSocket client
function wsSendFrame(sock, opcode, payload) {
	if (!sock || sock.destroyed || !sock.writable) return false;
	var data = Buffer.isBuffer(payload) ? payload : Buffer.from(payload || []);
	var len = data.length;
	var hdr;
	if (len < 126) {
		hdr = Buffer.alloc(2);
		hdr[1] = 0x80 | len;
	} else if (len < 65536) {
		hdr = Buffer.alloc(4);
		hdr[1] = 0x80 | 126;
		hdr.writeUInt16BE(len, 2);
	} else {
		hdr = Buffer.alloc(10);
		hdr[1] = 0x80 | 127;
		hdr.writeUInt32BE(0, 2);
		hdr.writeUInt32BE(len, 6);
	}
	hdr[0] = 0x80 | (opcode & 0x0f);
	var mask = crypto.randomBytes(4);
	var masked = Buffer.alloc(len);
	for (var i = 0; i < len; i++) {
		masked[i] = data[i] ^ mask[i & 3];
	}
	try {
		sock.write(Buffer.concat([hdr, mask, masked]));
		return true;
	} catch (e) {
		return false;
	}
}

function parseWsFrame(buf) {
	if (buf.length < 2) return null;
	var op = buf[0] & 0x0f;
	var masked = (buf[1] & 0x80) !== 0;
	var len = buf[1] & 0x7f;
	var off = 2;
	if (len === 126) {
		if (buf.length < 4) return null;
		len = buf.readUInt16BE(2);
		off = 4;
	} else if (len === 127) {
		if (buf.length < 10) return null;
		len = buf.readUInt32BE(6);
		off = 10;
	}
	var maskOff = off;
	if (masked) off += 4;
	if (buf.length < off + len) return null;
	var data = buf.slice(off, off + len);
	if (masked) {
		var m = buf.slice(maskOff, maskOff + 4);
		for (var i = 0; i < data.length; i++) data[i] ^= m[i & 3];
	}
	return { op: op, data: data, totalLen: off + len };
}

function connectBridgeWs(s, cfg) {
	var key = crypto.randomBytes(16).toString("base64");
	var expectedAccept = crypto.createHash("sha1")
		.update(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")
		.digest("base64");

	var sock = net.connect({ host: cfg.androidIp, port: cfg.voicePort });
	s.ws = sock;
	s.wsReady = false;
	s.sentStart = false;
	s.sentStop = false;
	var rx = Buffer.alloc(0);

	sock.setNoDelay(true);
	sock.setTimeout(3000);
	sock.on("timeout", function () {
		log("ws connect timeout to", cfg.androidIp + ":" + cfg.voicePort);
		state.lastError = "WS timeout";
		saveStatus();
		sock.destroy();
		if (s === session && !s.ending) stopSession("ws timeout");
	});

	sock.on("connect", function () {
		var req = "GET /?role=voice HTTP/1.1\r\n" +
			"Host: " + cfg.androidIp + ":" + cfg.voicePort + "\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Key: " + key + "\r\n" +
			"Sec-WebSocket-Version: 13\r\n\r\n";
		sock.write(req);
	});

	sock.on("data", function (chunk) {
		rx = Buffer.concat([rx, chunk]);
		if (!s.wsReady) {
			var hdrEnd = rx.indexOf("\r\n\r\n");
			if (hdrEnd < 0) return;
			var hdr = rx.slice(0, hdrEnd).toString("utf8");
			rx = rx.slice(hdrEnd + 4);
			if (!/\s101\s/.test(hdr) || hdr.indexOf(expectedAccept) < 0) {
				log("ws handshake failed:", hdr.split("\r\n")[0]);
				state.lastError = "WS handshake failed";
				saveStatus();
				sock.destroy();
				return;
			}
			sock.setTimeout(0);
			s.wsReady = true;
			var startBuf = Buffer.alloc(5);
			startBuf[0] = MSG_VOICE_START;
			startBuf.writeUInt32LE(16000, 1);
			if (wsSendFrame(sock, 0x02, startBuf)) {
				s.sentStart = true;
				log("ws -> VOICE_START (16000 Hz) to", cfg.androidIp + ":" + cfg.voicePort);
			}
			flushAudioQueue(s);
			if (s.stoppingNow && !s.sentStop) {
				sendWsStop(s);
			}
		}

		var f;
		while ((f = parseWsFrame(rx)) !== null) {
			rx = rx.slice(f.totalLen);
			if (f.op === 0x09) {
				wsSendFrame(sock, 0x0a, f.data);
			} else if (f.op === 0x08) {
				sock.end();
			} else if (f.op === 0x01) {
				var txt = f.data.toString("utf8");
				log("ws <-", txt);
				if (/error/i.test(txt)) {
					state.lastError = txt.slice(0, 160);
					saveStatus();
				}
			}
		}
	});

	sock.on("error", function (e) {
		if (!s.wsClosing) {
			log("ws error:", e.message);
			state.lastError = e.message;
			saveStatus();
		}
	});

	sock.on("close", function () {
		s.wsReady = false;
	});
}

function flushAudioQueue(s) {
	if (!s.wsReady || !s.ws || !s.sentStart) return;
	while (s.queue.length > 0) {
		var pcm = s.queue.shift();
		for (var off = 0; off < pcm.length; off += 4096) {
			var slice = pcm.slice(off, off + 4096);
			var pkt = Buffer.allocUnsafe(1 + slice.length);
			pkt[0] = MSG_VOICE_PCM;
			slice.copy(pkt, 1);
			wsSendFrame(s.ws, 0x02, pkt);
			s.sentBytes += slice.length;
		}
	}
}

function sendWsStop(s) {
	if (!s.wsReady || !s.ws || !s.sentStart || s.sentStop) return;
	flushAudioQueue(s);
	s.sentStop = true;
	wsSendFrame(s.ws, 0x02, Buffer.from([MSG_VOICE_STOP]));
	log("ws -> VOICE_STOP (bytes=" + s.sentBytes + ", captured=" + s.capturedBytes + ")");
	s.wsClosing = true;
	setTimeout(function () {
		if (s.ws && !s.ws.destroyed) {
			wsSendFrame(s.ws, 0x08, Buffer.alloc(0));
			try { s.ws.end(); } catch (e) {}
		}
	}, 400);
}

// ------------------------------------------------------------------ Voice session (voiceinput + WS)
function viCall(method, cb) {
	if (!handles) {
		if (cb) cb('{"returnValue":false}');
		return;
	}
	var c = handles[0].call(VI + method, JSON.stringify(VI_PARAMS));
	c.addListener("response", function (msg) {
		if (cb) cb(msg.payload());
	});
}

function openMic(s, attempt) {
	if (s !== session || s.ending) return;
	if (!handles) {
		log("mic: voiceconductor handle missing");
		return;
	}
	var c = handles[0].subscribe(
		VI + "startStreaming",
		JSON.stringify({ keyType: "thinQtv", subscribe: true, deviceType: "remote" })
	);
	s.viSub = c;
	c.addListener("response", function (msg) {
		if (s !== session || s.ending) return;
		var r = {};
		try { r = JSON.parse(msg.payload()); } catch (e) {}
		if (r.returnValue === false && !s.micSock) {
			try { c.cancel(); } catch (e) {}
			if (attempt < 15) {
				return setTimeout(function () { openMic(s, attempt + 1); }, 200);
			}
			var errMsg = r.errorText || JSON.stringify(r);
			log("mic: voiceinput refused after retries:", errMsg);
			state.lastError = errMsg.slice(0, 160);
			saveStatus();
			stopSession("mic refused");
			return;
		}
		if (r.socketPath && !s.micSock) {
			state.lastMicOpenMs = Date.now() - s.t0;
			log("mic: open after", state.lastMicOpenMs, "ms on", r.socketPath, "(attempt " + attempt + ")");
			var sock = net.connect(r.socketPath);
			s.micSock = sock;
			sock.on("data", function (pcm) {
				if (s !== session || s.stoppedReading) return;
				s.capturedBytes += pcm.length;
				s.queue.push(pcm);
				flushAudioQueue(s);
			});
			sock.on("error", function (e) {
				log("mic socket error:", e.message);
				state.lastError = e.message;
				saveStatus();
			});
			s.keepalive = setInterval(function () {
				viCall("restartTimer");
			}, 2500);
		}
	});
}

function closeMic(s) {
	if (s.keepalive) {
		clearInterval(s.keepalive);
		s.keepalive = null;
	}
	s.stoppedReading = true;
	if (s.micSock) {
		try { s.micSock.destroy(); } catch (e) {}
		s.micSock = null;
	}
	var sub = s.viSub;
	s.viSub = null;
	viCall("stopStreaming", function (out) {
		if (!/"returnValue"\s*:\s*true/.test(String(out))) {
			log("mic stopStreaming:", String(out).slice(0, 160));
		}
		if (sub) {
			try { sub.cancel(); } catch (e) {}
		}
	});
}

function ensureAndroidInputActive(cfg) {
	if (!handles || !cfg || !cfg.inputAppId) return;
	try {
		var fgReq = handles[0].call("luna://com.webos.applicationManager/getForegroundAppInfo", "{}");
		fgReq.addListener("response", function (msg) {
			var res = {};
			try { res = JSON.parse(msg.payload()); } catch (e) {}
			var fg = res && res.appId ? String(res.appId) : "";
			if (fg === cfg.inputAppId || fg === APP_ID) {
				return;
			}
			log("input: switching from", fg || "unknown", "to", cfg.inputAppId);
			try {
				var launchReq = handles[0].call(
					"luna://com.webos.applicationManager/launch",
					JSON.stringify({ id: cfg.inputAppId })
				);
				launchReq.addListener("response", function (lmsg) {
					var lr = {};
					try { lr = JSON.parse(lmsg.payload()); } catch (e) {}
					if (lr.returnValue === false) {
						log("input switch error:", lr.errorText || lmsg.payload());
					}
				});
			} catch (e) {
				log("input launch exception:", e.message || String(e));
			}
		});
	} catch (e) {
		log("fg check exception:", e.message || String(e));
	}
}

function startSession(from) {
	if (session) return;
	var cfg = loadConfig();
	ensureAndroidInputActive(cfg);
	var s = {
		t0: Date.now(),
		ending: false,
		stoppingNow: false,
		stoppedReading: false,
		ws: null,
		wsReady: false,
		wsClosing: false,
		sentStart: false,
		sentStop: false,
		viSub: null,
		micSock: null,
		keepalive: null,
		queue: [],
		capturedBytes: 0,
		sentBytes: 0
	};
	session = s;
	state.lastError = "";
	saveStatus();

	s.maxTimer = setTimeout(function () {
		stopSession("max length");
	}, cfg.maxSeconds * 1000);

	connectBridgeWs(s, cfg);
	openMic(s, 0);
}

function stopSession(why) {
	var s = session;
	if (!s || s.ending) return;
	s.ending = true;
	clearTimeout(s.maxTimer);

	// Allow trailing PCM buffered in voiceinput unix socket to arrive before stopping.
	setTimeout(function () {
		closeMic(s);
		s.stoppingNow = true;
		sendWsStop(s);
		state.lastBytes = s.sentBytes;
		saveStatus();
		if (s.ws && !s.sentStart && !s.ws.destroyed) {
			s.wsClosing = true;
			try { s.ws.destroy(); } catch (e) {}
		}
		if (session === s) {
			session = null;
		}
		log("session closed (" + why + "), sent=" + s.sentBytes + "B in " + (Date.now() - s.t0) + "ms");
	}, 250);
}

registerVc(0);
log("magicremote voice-daemon started, pid=" + process.pid + ", target=" + state.target);

function shutdown() {
	log("voice-daemon shutting down");
	try { fs.unlinkSync(PID_FILE); } catch (e) {}
	if (session) {
		closeMic(session);
		if (session.ws && !session.ws.destroyed) {
			try { session.ws.destroy(); } catch (e) {}
		}
		session = null;
	}
	process.exit(0);
}

process.on("SIGTERM", shutdown);
process.on("SIGINT", shutdown);
process.on("uncaughtException", function (e) {
	log("uncaught:", (e && e.stack) || e);
});
setInterval(function () { return handles; }, 1 << 30);
