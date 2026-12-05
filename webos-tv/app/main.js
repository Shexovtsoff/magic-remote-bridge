(function () {
	"use strict";

	var MSG = {
		POSITION_RELATIVE: 0x00,
		POSITION_ABSOLUTE: 0x01,
		WHEEL: 0x02,
		VISIBLE: 0x03,
		KEY: 0x04,
		UNICODE: 0x05
	};

	var ACTION = {
		KEYBOARD: 0x02
	};

	var APP_ID = "com.magicremote.bridge";
	var SERVICE_URI = "luna://" + APP_ID + ".service";
	var STORAGE_KEY = "magicremote_bridge_cfg_v1";
	var APP_ROOT = webOS.fetchAppRootPath();

	var cfg = {
		androidIp: "192.168.1.4",
		androidPort: 41230,
		voicePort: 41230,
		inputAppId: "com.webos.app.hdmi3",
		longClickMs: 1200,
		gyroSensitivity: 25,
		gyroDeadzone: 0.04,
		autoRegrab: true,
		bootAutostart: false,
		voiceEnabled: true,
		lang: "auto",
		debug: false
	};

	var I18N = {
		en: {
			title: "Magic Remote Bridge",
			lblIp: "Android TV IP",
			lblPort: "Service Port",
			lblHdmi: "HDMI Input",
			lblSens: "Cursor Speed",
			lblLang: "Language",
			optLangAuto: "Auto (System)",
			optSens15: "Smooth (15)",
			optSens25: "Standard (25)",
			optSens30: "Fast (30)",
			lblAutoRegrab: "Re-grab on HDMI return",
			lblBootAutostart: "Start on TV boot",
			lblVoice: "Remote Mic -> Android",
			regrabOn: "Enabled (returns on HDMI switch)",
			regrabOff: "Disabled (one-time start)",
			bootOn: "Enabled (active after TV boot)",
			bootOff: "Disabled (manual start only)",
			voiceOn: "Enabled (mic -> Android TV)",
			voiceOff: "Disabled (LG TV mic)",
			voiceNeedRoot: "Need root (press to elevate)",
			hint: "Pressing Home or switching apps closes the overlay and returns remote control to TV. \"Re-grab\" reopens it on HDMI return; \"Start on boot\" enables tracking on TV power-on.",
			btnCheck: "Test Connection",
			btnStopAll: "Disable & Exit",
			btnStart: "Start",
			badgeChecking: "Checking...",
			badgeOk: "Connected",
			badgeErrHttp: "HTTP error",
			badgeOffline: "Offline",
			badgeTimeout: "Timeout",
			toastStopped: "Auto-regrab disabled",
			toastHdmiErr: "HDMI launch error: "
		},
		ru: {
			title: "Magic Remote Bridge",
			lblIp: "IP приставки Android",
			lblPort: "Порт сервиса",
			lblHdmi: "Вход HDMI",
			lblSens: "Скорость курсора",
			lblLang: "Язык интерфейса",
			optLangAuto: "Авто (язык ТВ)",
			optSens15: "Плавно (15)",
			optSens25: "Стандарт (25)",
			optSens30: "Быстро (30)",
			lblAutoRegrab: "Автозахват при возврате на HDMI",
			lblBootAutostart: "Автозапуск с телевизором",
			lblVoice: "Микрофон пульта -> Android",
			regrabOn: "Включён (вернётся при переходе на HDMI)",
			regrabOff: "Выключен (одноразовый запуск)",
			bootOn: "Включён (запустится после старта ТВ)",
			bootOff: "Выключен (только вручную)",
			voiceOn: "Включён (голос идёт на Android TV)",
			voiceOff: "Выключен (штатный пульт LG)",
			voiceNeedRoot: "Нужны root-права (нажмите для выдачи)",
			hint: "При открытии Home или смене входа оверлей закрывается и возвращает пульт телевизору. «Автозахват» включает оверлей заново при возврате на HDMI, а «Автозапуск» поднимает отслеживание сразу после старта ТВ.",
			btnCheck: "Проверить связь",
			btnStopAll: "Откл. автозахват и выйти",
			btnStart: "Запустить",
			badgeChecking: "Проверка...",
			badgeOk: "Доступна",
			badgeErrHttp: "Ошибка HTTP",
			badgeOffline: "Нет связи",
			badgeTimeout: "Таймаут",
			toastStopped: "Автозахват отключён",
			toastHdmiErr: "Ошибка запуска HDMI: "
		},
		uk: {
			title: "Magic Remote Bridge",
			lblIp: "IP приставки Android",
			lblPort: "Порт сервісу",
			lblHdmi: "Вхід HDMI",
			lblSens: "Швидкість курсора",
			lblLang: "Мова інтерфейсу",
			optLangAuto: "Авто (мова ТБ)",
			optSens15: "Плавно (15)",
			optSens25: "Стандарт (25)",
			optSens30: "Швидко (30)",
			lblAutoRegrab: "Автозахоплення при поверненні на HDMI",
			lblBootAutostart: "Автозапуск із телевізором",
			lblVoice: "Мікрофон пульта -> Android",
			regrabOn: "Увімкнено (повернеться на HDMI)",
			regrabOff: "Вимкнено (разовий запуск)",
			bootOn: "Увімкнено (запуститься після старту ТБ)",
			bootOff: "Вимкнено (лише вручну)",
			voiceOn: "Увімкнено (голос іде на Android TV)",
			voiceOff: "Вимкнено (штатний пульт LG)",
			voiceNeedRoot: "Потрібен root (натисніть для видачі)",
			hint: "При відкритті Home або зміні входу оверлей закривається і повертає пульт телевізору. «Автозахоплення» знову вмикає оверлей на HDMI, а «Автозапуск» активує стеження після старту ТБ.",
			btnCheck: "Перевірити зв'язок",
			btnStopAll: "Вимк. автозахоплення та вийти",
			btnStart: "Запустити",
			badgeChecking: "Перевірка...",
			badgeOk: "Доступна",
			badgeErrHttp: "Помилка HTTP",
			badgeOffline: "Немає зв'язку",
			badgeTimeout: "Таймаут",
			toastStopped: "Автозахоплення вимкнено",
			toastHdmiErr: "Помилка запуску HDMI: "
		}
	};

	function normalizeLangTag(tag) {
		var s = String(tag || "").toLowerCase();
		if (s.indexOf("uk") === 0) {
			return "uk";
		}
		if (s.indexOf("ru") === 0) {
			return "ru";
		}
		return "en";
	}

	var detectedLang = normalizeLangTag(
		typeof navigator !== "undefined" ? (navigator.language || navigator.userLanguage) : "en"
	);

	function t() {
		var code = (cfg.lang === "en" || cfg.lang === "ru" || cfg.lang === "uk") ? cfg.lang : detectedLang;
		return I18N[code] || I18N.en;
	}

	var deSettingsOverlay = document.getElementById("settingsOverlay");
	var deTitleText = document.getElementById("titleText");
	var deIpInput = document.getElementById("ipInput");
	var dePortInput = document.getElementById("portInput");
	var deHdmiSelect = document.getElementById("hdmiSelect");
	var deSensSelect = document.getElementById("sensSelect");
	var deLangSelect = document.getElementById("langSelect");
	var deLblIp = document.getElementById("lblIp");
	var deLblPort = document.getElementById("lblPort");
	var deLblHdmi = document.getElementById("lblHdmi");
	var deLblSens = document.getElementById("lblSens");
	var deLblLang = document.getElementById("lblLang");
	var deOptLangAuto = document.getElementById("optLangAuto");
	var deOptSens15 = document.getElementById("optSens15");
	var deOptSens25 = document.getElementById("optSens25");
	var deOptSens30 = document.getElementById("optSens30");
	var deLblAutoRegrab = document.getElementById("lblAutoRegrab");
	var deLblBootAutostart = document.getElementById("lblBootAutostart");
	var deLblVoice = document.getElementById("lblVoice");
	var deHintText = document.getElementById("hintText");
	var deBtnAutoRegrab = document.getElementById("btnAutoRegrab");
	var deBtnBootAutostart = document.getElementById("btnBootAutostart");
	var deBtnVoice = document.getElementById("btnVoice");
	var deStatusBadge = document.getElementById("statusBadge");
	var deBtnCheck = document.getElementById("btnCheck");
	var deBtnStopAll = document.getElementById("btnStopAll");
	var deBtnStart = document.getElementById("btnStart");
	var deKeyboard = document.getElementById("keyboard");
	var deToast = document.getElementById("toast");

	var sdkMajor = 5;
	var overlayMode = false;
	var watchExit = false;
	var exitGraceUntil = 0;
	var blurPaused = false;
	var switchingInput = false;

	var lastCursorShown = null;
	var socket = null;
	var retryTimer = null;
	var toastTimer = null;
	var longClickTimer = null;
	var longClickOrigin = { x: 0, y: 0 };
	var leftDownSent = false;
	var pointerActive = true;
	var lastMouseClickAt = 0;
	var enterMappedToClick = false;
	var remoteSuppressUntil = 0;
	var remoteSuppressAccel = 0;
	var sensorSubscribed = false;

	var pointer = {
		accelTotal: 0,
		nextQuatReset: 0,
		x: 960,
		y: 540,
		roundX: 960,
		roundY: 540,
		lastRoundX: 960,
		lastRoundY: 540
	};

	var bufRel = new ArrayBuffer(5);
	var viewRel = new DataView(bufRel);
	viewRel.setUint8(0, MSG.POSITION_RELATIVE);

	var bufAbs = new ArrayBuffer(5);
	var viewAbs = new DataView(bufAbs);
	viewAbs.setUint8(0, MSG.POSITION_ABSOLUTE);

	var bufWheel = new ArrayBuffer(3);
	var viewWheel = new DataView(bufWheel);
	viewWheel.setUint8(0, MSG.WHEEL);

	var bufVisible = new ArrayBuffer(2);
	var viewVisible = new DataView(bufVisible);
	viewVisible.setUint8(0, MSG.VISIBLE);

	var bufKey = new ArrayBuffer(4);
	var viewKey = new DataView(bufKey);
	viewKey.setUint8(0, MSG.KEY);

	var bufUni = new ArrayBuffer(3);
	var viewUni = new DataView(bufUni);
	viewUni.setUint8(0, MSG.UNICODE);

	function showToast(msg) {
		deToast.textContent = msg;
		deToast.style.display = "block";
		if (toastTimer) {
			clearTimeout(toastTimer);
		}
		toastTimer = setTimeout(function () {
			deToast.style.display = "none";
		}, 3000);
	}

	function isAppVisible() {
		return document.hidden === false;
	}

	function isCursorVisible() {
		if (typeof webOSSystem !== "undefined" && webOSSystem.cursor) {
			return webOSSystem.cursor.visibility === true;
		}
		if (typeof PalmSystem !== "undefined" && PalmSystem.cursor) {
			return PalmSystem.cursor.visibility === true;
		}
		return false;
	}

	function setNativeCursorHidden(hidden) {
		var arg = hidden ? (APP_ROOT + "cursor.png") : "default";
		if (typeof webOSSystem !== "undefined" && webOSSystem.setCursor) {
			if (hidden) {
				webOSSystem.setCursor(arg, 0, 0);
			} else {
				webOSSystem.setCursor("default");
			}
		} else if (typeof PalmSystem !== "undefined" && PalmSystem.setCursor) {
			if (hidden) {
				PalmSystem.setCursor(arg, 0, 0);
			} else {
				PalmSystem.setCursor("default");
			}
		}
	}

	function syncNativeCursor() {
		var show = !overlayMode ||
			blurPaused ||
			!socket ||
			socket.readyState !== WebSocket.OPEN ||
			document.activeElement === deKeyboard;
		if (lastCursorShown !== show) {
			lastCursorShown = show;
			setNativeCursorHidden(!show);
		}
	}

	function isCaptureActive() {
		return overlayMode && !blurPaused && isAppVisible() && document.hasFocus();
	}

	function sendBytes(buf) {
		if (overlayMode && socket && socket.readyState === WebSocket.OPEN) {
			socket.send(buf);
		}
	}

	function sendRel(dx, dy) {
		viewRel.setInt16(1, dx, true);
		viewRel.setInt16(3, dy, true);
		sendBytes(bufRel);
	}

	function sendAbs(x, y) {
		viewAbs.setUint16(1, x, true);
		viewAbs.setUint16(3, y, true);
		sendBytes(bufAbs);
	}

	function sendWheel(dy) {
		viewWheel.setInt16(1, dy, true);
		sendBytes(bufWheel);
	}

	function sendVisible(visible) {
		viewVisible.setUint8(1, visible ? 1 : 0);
		sendBytes(bufVisible);
	}

	function sendKey(code, pressed) {
		viewKey.setUint16(1, code, true);
		viewKey.setUint8(3, pressed ? 1 : 0);
		sendBytes(bufKey);
	}

	function sendUnicode(charCode) {
		viewUni.setUint16(1, charCode, true);
		sendBytes(bufUni);
	}

	function smoothAccel(rho, factor) {
		return (factor * rho * rho) / (rho + 0.5);
	}

	function resetQuaternion() {
		webOS.service.request("luna://com.webos.service.mrcu", {
			method: "sensor/resetQuaternion",
			onFailure: function () {}
		});
	}

	function markRemoteEvent() {
		remoteSuppressUntil = Date.now() + 200;
		remoteSuppressAccel = pointer.accelTotal + 50;
	}

	function isRemoteSuppressed() {
		if (Date.now() >= remoteSuppressUntil) {
			return false;
		}
		if (pointer.accelTotal > remoteSuppressAccel) {
			remoteSuppressUntil = 0;
			return false;
		}
		return true;
	}

	function cancelLongClickTimer() {
		if (longClickTimer) {
			clearTimeout(longClickTimer);
			longClickTimer = null;
		}
	}

	function startLongClick() {
		cancelLongClickTimer();
		longClickOrigin.x = pointer.x;
		longClickOrigin.y = pointer.y;
		longClickTimer = setTimeout(function () {
			longClickTimer = null;
			sendKey(0x0002, true);
			sendKey(0x0002, false);
		}, cfg.longClickMs);
	}

	function checkLongClickDrift() {
		if (!longClickTimer) {
			return;
		}
		var dx = pointer.x - longClickOrigin.x;
		var dy = pointer.y - longClickOrigin.y;
		if (Math.sqrt(dx * dx + dy * dy) > 3) {
			cancelLongClickTimer();
			sendKey(0x0001, true);
			leftDownSent = true;
		}
	}

	function subscribeSensor() {
		if (sensorSubscribed) {
			return;
		}
		sensorSubscribed = true;
		var params = sdkMajor > 1
			? { callbackInterval: 1, subscribe: true }
			: { callbackInterval: 1, subscribe: true, sleep: true, autoAlign: false };

		webOS.service.request("luna://com.webos.service.mrcu", {
			method: "sensor/getSensorData",
			parameters: params,
			onSuccess: function (res) {
				if (res.subscribed === true) {
					return;
				}
				if (!isCaptureActive()) {
					return;
				}
				if (document.activeElement !== deKeyboard && res.gyroscope && res.quaternion) {
					var gx = res.gyroscope.x;
					var gz = res.gyroscope.z;
					var rho = Math.sqrt(gz * gz + gx * gx);
					if (rho > cfg.gyroDeadzone) {
						var q = res.quaternion;
						var roll = Math.atan2(2 * (q.q3 * q.q1 - q.q0 * q.q2), 1 - 2 * (q.q1 * q.q1 - q.q0 * q.q0));
						var theta = Math.atan2(gz, gx) - roll;
						var step = smoothAccel(rho, cfg.gyroSensitivity);
						pointer.accelTotal += step;
						if (!isRemoteSuppressed()) {
							pointer.x += step * -Math.sin(theta);
							pointer.y += step * -Math.cos(theta);
							checkLongClickDrift();
							pointer.roundX = Math.round(pointer.x);
							pointer.roundY = Math.round(pointer.y);
							if (pointer.roundX !== pointer.lastRoundX || pointer.roundY !== pointer.lastRoundY) {
								pointerActive = true;
								sendRel(pointer.roundX - pointer.lastRoundX, pointer.roundY - pointer.lastRoundY);
								pointer.lastRoundX = pointer.roundX;
								pointer.lastRoundY = pointer.roundY;
							}
						}
					} else if (pointer.accelTotal > pointer.nextQuatReset) {
						resetQuaternion();
						pointer.nextQuatReset += 1000;
					}
				} else if (res.coordinate) {
					pointer.x = res.coordinate.x;
					pointer.y = res.coordinate.y;
					checkLongClickDrift();
					pointer.roundX = Math.round(pointer.x);
					pointer.roundY = Math.round(pointer.y);
					if (pointer.roundX !== pointer.lastRoundX || pointer.roundY !== pointer.lastRoundY) {
						pointerActive = true;
						sendAbs(pointer.roundX, pointer.roundY);
						pointer.lastRoundX = pointer.roundX;
						pointer.lastRoundY = pointer.roundY;
					}
				}
			},
			onFailure: function (err) {
				sensorSubscribed = false;
				if (String(err.errorCode) === "1301") {
					var onState = function (ev) {
						if (ev.detail && ev.detail.visibility) {
							document.removeEventListener("cursorStateChange", onState);
							subscribeSensor();
						}
					};
					document.addEventListener("cursorStateChange", onState);
				}
			}
		});
	}

	function openSocket() {
		if (socket || !overlayMode) {
			return;
		}
		var url = "ws://" + cfg.androidIp + ":" + cfg.androidPort;
		socket = new WebSocket(url);
		socket.binaryType = "arraybuffer";

		socket.onopen = function () {
			if (retryTimer) {
				clearTimeout(retryTimer);
				retryTimer = null;
			}
			syncNativeCursor();
			if (!blurPaused && isCursorVisible() && isAppVisible() && document.hasFocus()) {
				sendVisible(true);
			}
		};

		socket.onclose = function () {
			if (socket === null) {
				return;
			}
			socket = null;
			syncNativeCursor();
			if (overlayMode && !retryTimer) {
				retryTimer = setTimeout(function () {
					retryTimer = null;
					openSocket();
				}, 1000);
			}
		};

		socket.onmessage = function (ev) {
			if (ev.data instanceof ArrayBuffer) {
				var dv = new DataView(ev.data);
				if (dv.byteLength > 0 && dv.getUint8(0) === ACTION.KEYBOARD) {
					if (document.activeElement === deKeyboard) {
						deKeyboard.blur();
					} else {
						deKeyboard.focus();
					}
				}
			}
		};
	}

	function releaseHeldPointerKeys() {
		cancelLongClickTimer();
		if (leftDownSent) {
			leftDownSent = false;
			sendKey(0x0001, false);
		}
		if (enterMappedToClick) {
			enterMappedToClick = false;
			sendKey(0x0001, false);
		}
	}

	function pauseOverlay() {
		if (!overlayMode || blurPaused) {
			return;
		}
		// Keep WebSocket alive across transient system overlays (QuickSettings, Home bar)
		// so closing them restores capture instantly and SAM never drops our window.
		releaseHeldPointerKeys();
		if (isCursorVisible()) {
			sendVisible(false);
		}
		blurPaused = true;
		pointerActive = false;
		syncNativeCursor();
	}

	function resumeOverlay() {
		if (!overlayMode) {
			return;
		}
		blurPaused = false;
		pointer.lastRoundX = pointer.roundX;
		pointer.lastRoundY = pointer.roundY;
		if (!socket || socket.readyState > WebSocket.OPEN) {
			if (socket && socket.readyState > WebSocket.OPEN) {
				socket = null;
			}
			openSocket();
		}
		subscribeSensor();
		syncNativeCursor();
		if (isCursorVisible() && isAppVisible() && document.hasFocus()) {
			sendVisible(true);
		}
	}

	function closeSocket() {
		if (retryTimer) {
			clearTimeout(retryTimer);
			retryTimer = null;
		}
		if (socket) {
			if (!blurPaused && isAppVisible() && document.hasFocus() && isCursorVisible()) {
				sendVisible(false);
			}
			var s = socket;
			socket = null;
			s.close();
		}
		syncNativeCursor();
	}

	var serviceHasRoot = true;
	var voiceDaemonRunning = false;

	function setServiceWatch(enabled, cb) {
		webOS.service.request(SERVICE_URI, {
			method: "setWatch",
			parameters: {
				enabled: Boolean(enabled),
				bootAutostart: Boolean(cfg.bootAutostart),
				inputAppId: cfg.inputAppId,
				androidIp: cfg.androidIp,
				voicePort: cfg.voicePort,
				voiceEnabled: Boolean(cfg.voiceEnabled)
			},
			onSuccess: function (res) {
				if (res) {
					if (typeof res.isRoot === "boolean") serviceHasRoot = res.isRoot;
					if (typeof res.voiceRunning === "boolean") voiceDaemonRunning = res.voiceRunning;
					renderAutoRegrabUi();
				}
				if (cb) cb(true);
			},
			onFailure: function () { if (cb) cb(false); }
		});
	}

	function elevateServiceRoot(cb) {
		webOS.service.request("luna://org.webosbrew.hbchannel.service", {
			method: "elevateService",
			parameters: { id: APP_ID + ".service" },
			onSuccess: function (r) {
				if (r && r.returnValue) {
					setTimeout(function () {
						setServiceWatch(cfg.autoRegrab, cb);
					}, 1200);
				} else if (cb) {
					cb(false);
				}
			},
			onFailure: function () { if (cb) cb(false); }
		});
	}

	function exitOverlay() {
		if (!overlayMode) {
			return;
		}
		releaseHeldPointerKeys();
		blurPaused = false;
		closeSocket();
		overlayMode = false;
		watchExit = false;
		switchingInput = false;
		lastCursorShown = true;
		setNativeCursorHidden(false);
		window.close();
	}

	function renderAutoRegrabUi() {
		var s = t();
		if (cfg.autoRegrab) {
			deBtnAutoRegrab.className = "toggleBtn on";
			deBtnAutoRegrab.textContent = s.regrabOn;
		} else {
			deBtnAutoRegrab.className = "toggleBtn";
			deBtnAutoRegrab.textContent = s.regrabOff;
		}
		if (cfg.bootAutostart) {
			deBtnBootAutostart.className = "toggleBtn on";
			deBtnBootAutostart.textContent = s.bootOn;
		} else {
			deBtnBootAutostart.className = "toggleBtn";
			deBtnBootAutostart.textContent = s.bootOff;
		}
		if (deBtnVoice) {
			if (!serviceHasRoot) {
				deBtnVoice.className = "toggleBtn";
				deBtnVoice.textContent = s.voiceNeedRoot;
			} else if (cfg.voiceEnabled) {
				deBtnVoice.className = "toggleBtn on";
				deBtnVoice.textContent = s.voiceOn + (voiceDaemonRunning ? " ✓" : "");
			} else {
				deBtnVoice.className = "toggleBtn";
				deBtnVoice.textContent = s.voiceOff;
			}
		}
	}

	function applyTranslations() {
		var s = t();
		deTitleText.textContent = s.title;
		deLblIp.textContent = s.lblIp;
		deLblPort.textContent = s.lblPort;
		deLblHdmi.textContent = s.lblHdmi;
		deLblSens.textContent = s.lblSens;
		deLblLang.textContent = s.lblLang;
		deOptLangAuto.textContent = s.optLangAuto;
		deOptSens15.textContent = s.optSens15;
		deOptSens25.textContent = s.optSens25;
		deOptSens30.textContent = s.optSens30;
		deLblAutoRegrab.textContent = s.lblAutoRegrab;
		deLblBootAutostart.textContent = s.lblBootAutostart;
		if (deLblVoice) deLblVoice.textContent = s.lblVoice;
		deHintText.textContent = s.hint;
		deBtnCheck.textContent = s.btnCheck;
		deBtnStopAll.textContent = s.btnStopAll;
		deBtnStart.textContent = s.btnStart;
		renderAutoRegrabUi();
	}

	function syncSettingsToConfig() {
		var ip = deIpInput.value.trim();
		var port = parseInt(dePortInput.value, 10);
		var sens = parseInt(deSensSelect.value, 10);
		if (ip) {
			cfg.androidIp = ip;
		}
		if (port > 0 && port <= 65535) {
			cfg.androidPort = port;
			cfg.voicePort = port;
		}
		cfg.inputAppId = deHdmiSelect.value || "com.webos.app.hdmi3";
		if (sens > 0) {
			cfg.gyroSensitivity = sens;
		}
		if (deLangSelect && deLangSelect.value) {
			cfg.lang = deLangSelect.value;
		}
		try {
			localStorage.setItem(STORAGE_KEY, JSON.stringify({
				androidIp: cfg.androidIp,
				androidPort: cfg.androidPort,
				voicePort: cfg.voicePort,
				inputAppId: cfg.inputAppId,
				gyroSensitivity: cfg.gyroSensitivity,
				autoRegrab: cfg.autoRegrab,
				bootAutostart: cfg.bootAutostart,
				voiceEnabled: cfg.voiceEnabled,
				lang: cfg.lang
			}));
		} catch (e) {}
	}

	function applyConfigToUi() {
		deIpInput.value = cfg.androidIp;
		dePortInput.value = String(cfg.androidPort);
		deHdmiSelect.value = cfg.inputAppId;
		deSensSelect.value = String(cfg.gyroSensitivity);
		if (deLangSelect) {
			deLangSelect.value = cfg.lang || "auto";
		}
		applyTranslations();
	}

	function checkAndroidHealth() {
		syncSettingsToConfig();
		var s = t();
		deStatusBadge.className = "badge";
		deStatusBadge.textContent = s.badgeChecking;
		var xhr = new XMLHttpRequest();
		xhr.timeout = 2500;
		xhr.onload = function () {
			var cur = t();
			if (xhr.status >= 200 && xhr.status < 300) {
				deStatusBadge.className = "badge ok";
				deStatusBadge.textContent = cur.badgeOk + " (" + cfg.androidIp + ":" + cfg.androidPort + ")";
			} else {
				deStatusBadge.className = "badge err";
				deStatusBadge.textContent = cur.badgeErrHttp + " " + xhr.status;
			}
		};
		xhr.onerror = function () {
			deStatusBadge.className = "badge err";
			deStatusBadge.textContent = t().badgeOffline + " (" + cfg.androidIp + ")";
		};
		xhr.ontimeout = function () {
			deStatusBadge.className = "badge err";
			deStatusBadge.textContent = t().badgeTimeout + " (" + cfg.androidIp + ")";
		};
		xhr.open("GET", "http://" + cfg.androidIp + ":" + cfg.androidPort + "/health", true);
		xhr.send(null);
	}

	function signalStageReady() {
		try {
			if (typeof webOSSystem !== "undefined" && webOSSystem.stageReady) {
				webOSSystem.stageReady();
			} else if (typeof PalmSystem !== "undefined" && PalmSystem.stageReady) {
				PalmSystem.stageReady();
			}
		} catch (e) {}
	}

	function startOverlay(switchInput) {
		deSettingsOverlay.style.display = "none";
		overlayMode = true;
		blurPaused = false;
		switchingInput = Boolean(switchInput);
		watchExit = false;
		exitGraceUntil = Date.now() + (switchInput ? 1800 : 800);

		subscribeSensor();
		openSocket();
		syncNativeCursor();
		signalStageReady();

		if (!switchInput) {
			if (socket && socket.readyState === WebSocket.OPEN && isCursorVisible() && isAppVisible() && document.hasFocus()) {
				sendVisible(true);
			}
			setTimeout(function () {
				if (overlayMode) {
					watchExit = true;
				}
			}, 500);
			return;
		}

		webOS.service.request("luna://com.webos.applicationManager", {
			method: "launch",
			parameters: { id: cfg.inputAppId },
			onSuccess: function () {
				setTimeout(function () {
					if (!overlayMode) {
						switchingInput = false;
						return;
					}
					webOS.service.request("luna://com.webos.applicationManager", {
						method: "launch",
						parameters: { id: APP_ID, params: { autoOverlay: true } }
					});
					switchingInput = false;
					setTimeout(function () {
						if (overlayMode) {
							watchExit = true;
						}
					}, 500);
				}, 450);
			},
			onFailure: function (err) {
				switchingInput = false;
				showToast(t().toastHdmiErr + (err && err.errorText ? err.errorText : ""));
				watchExit = true;
			}
		});
	}

	function enterOverlayFromButton() {
		syncSettingsToConfig();
		setServiceWatch(cfg.autoRegrab);
		startOverlay(true);
	}

	function stopAllAndExit() {
		cfg.bootAutostart = false;
		renderAutoRegrabUi();
		syncSettingsToConfig();
		setServiceWatch(false, function () {
			window.close();
		});
	}

	function handleSettingsKey(ev) {
		var focusables = [deIpInput, dePortInput, deHdmiSelect, deSensSelect, deLangSelect, deBtnAutoRegrab, deBtnBootAutostart, deBtnVoice, deBtnCheck, deBtnStopAll, deBtnStart];
		var idx = focusables.indexOf(document.activeElement);
		if (ev.keyCode === 461) {
			window.close();
			return;
		}
		if (ev.keyCode === 40) {
			ev.preventDefault();
			var next = idx >= 0 && idx + 1 < focusables.length ? idx + 1 : 0;
			focusables[next].focus();
		} else if (ev.keyCode === 38) {
			ev.preventDefault();
			var prev = idx > 0 ? idx - 1 : focusables.length - 1;
			focusables[prev].focus();
		} else if (ev.keyCode === 13 && document.activeElement && document.activeElement.tagName === "BUTTON") {
			ev.preventDefault();
			document.activeElement.click();
		}
	}

	function bindEvents() {
		deLangSelect.addEventListener("change", function () {
			syncSettingsToConfig();
			applyTranslations();
			checkAndroidHealth();
		});
		deBtnAutoRegrab.addEventListener("click", function () {
			cfg.autoRegrab = !cfg.autoRegrab;
			renderAutoRegrabUi();
			syncSettingsToConfig();
			setServiceWatch(cfg.autoRegrab);
		});
		deBtnBootAutostart.addEventListener("click", function () {
			cfg.bootAutostart = !cfg.bootAutostart;
			if (cfg.bootAutostart && !cfg.autoRegrab) {
				cfg.autoRegrab = true;
			}
			renderAutoRegrabUi();
			syncSettingsToConfig();
			setServiceWatch(cfg.autoRegrab);
		});
		if (deBtnVoice) {
			deBtnVoice.addEventListener("click", function () {
				if (!serviceHasRoot) {
					cfg.voiceEnabled = true;
					syncSettingsToConfig();
					elevateServiceRoot();
					return;
				}
				cfg.voiceEnabled = !cfg.voiceEnabled;
				renderAutoRegrabUi();
				syncSettingsToConfig();
				setServiceWatch(cfg.autoRegrab);
			});
		}
		deBtnCheck.addEventListener("click", checkAndroidHealth);
		deBtnStopAll.addEventListener("click", stopAllAndExit);
		deBtnStart.addEventListener("click", enterOverlayFromButton);

		document.addEventListener("mousemove", function () {
			if (isCaptureActive()) {
				pointerActive = true;
			}
		});

		document.addEventListener("mousedown", function () {
			if (!isCaptureActive()) {
				return;
			}
			pointerActive = true;
			lastMouseClickAt = Date.now();
			startLongClick();
			markRemoteEvent();
		});

		document.addEventListener("mouseup", function () {
			if (!isCaptureActive()) {
				return;
			}
			lastMouseClickAt = Date.now();
			if (longClickTimer) {
				cancelLongClickTimer();
				sendKey(0x0001, true);
				leftDownSent = true;
			}
			if (leftDownSent) {
				sendKey(0x0001, false);
				leftDownSent = false;
			}
			markRemoteEvent();
		});

		document.addEventListener("wheel", function (ev) {
			if (!isCaptureActive()) {
				return;
			}
			sendWheel(Math.round(ev.deltaY));
			markRemoteEvent();
		});

		document.addEventListener("keydown", function (ev) {
			if (!overlayMode) {
				handleSettingsKey(ev);
				return;
			}
			if (!isCaptureActive()) {
				return;
			}
			if (ev.keyCode >= 37 && ev.keyCode <= 40) {
				pointerActive = false;
			}
			if (ev.keyCode === 13 && pointerActive && document.activeElement !== deKeyboard) {
				if (Date.now() - lastMouseClickAt < 250 || leftDownSent || longClickTimer) {
					return;
				}
				enterMappedToClick = true;
				sendKey(0x0001, true);
				markRemoteEvent();
				return;
			}
			sendKey(ev.keyCode, true);
			markRemoteEvent();
		});

		document.addEventListener("keyup", function (ev) {
			if (!isCaptureActive()) {
				return;
			}
			if (ev.keyCode === 13 && enterMappedToClick) {
				enterMappedToClick = false;
				sendKey(0x0001, false);
				markRemoteEvent();
				return;
			}
			sendKey(ev.keyCode, false);
			markRemoteEvent();
		});

		deKeyboard.addEventListener("input", function () {
			for (var i = 0; i < deKeyboard.value.length; i++) {
				sendUnicode(deKeyboard.value.charCodeAt(i));
			}
			deKeyboard.value = "";
		});

		deKeyboard.addEventListener("focus", function () {
			if (overlayMode) {
				syncNativeCursor();
			}
		});
		deKeyboard.addEventListener("blur", function () {
			if (overlayMode) {
				syncNativeCursor();
			}
		});

		document.addEventListener("visibilitychange", function () {
			if (!overlayMode) {
				return;
			}
			if (!isAppVisible()) {
				pauseOverlay();
				if (!watchExit || Date.now() < exitGraceUntil) {
					return;
				}
				if (!cfg.autoRegrab) {
					exitOverlay();
					return;
				}
				webOS.service.request(SERVICE_URI, {
					method: "getStatus",
					parameters: {},
					onSuccess: function (st) {
						if (!overlayMode || isAppVisible()) {
							return;
						}
						if (!st || !st.watchEnabled || !st.ssapPaired || st.lastFgApp !== cfg.inputAppId) {
							exitOverlay();
						}
					},
					onFailure: function () {
						if (overlayMode && !isAppVisible()) {
							exitOverlay();
						}
					}
				});
			} else if (document.hasFocus()) {
				resumeOverlay();
			}
		});

		window.addEventListener("focus", function () {
			if (overlayMode) {
				resumeOverlay();
			}
		});

		window.addEventListener("blur", function () {
			if (!overlayMode || document.activeElement === deKeyboard) {
				return;
			}
			pauseOverlay();
		});

		document.addEventListener("cursorStateChange", function () {
			if (isCaptureActive()) {
				sendVisible(isCursorVisible());
			}
		});

		document.addEventListener("webOSRelaunch", function (ev) {
			var params = (ev && ev.detail) || {};
			if (params.autoOverlay) {
				startOverlay(false);
			} else {
				releaseHeldPointerKeys();
				blurPaused = false;
				closeSocket();
				overlayMode = false;
				watchExit = false;
				switchingInput = false;
				lastCursorShown = true;
				setNativeCursorHidden(false);
				deSettingsOverlay.style.display = "flex";
				checkAndroidHealth();
				deBtnStart.focus();
			}
		});
	}

	function subscribeServiceClose() {
		webOS.service.request(SERVICE_URI, {
			method: "close",
			parameters: { subscribe: true },
			onSuccess: function (res) {
				if (res.subscribed === undefined && overlayMode && !switchingInput) {
					exitOverlay();
				}
			}
		});
	}

	function getLaunchParams() {
		try {
			if (typeof webOSSystem !== "undefined" && webOSSystem.launchParams) {
				return JSON.parse(webOSSystem.launchParams);
			}
			if (typeof PalmSystem !== "undefined" && PalmSystem.launchParams) {
				return JSON.parse(PalmSystem.launchParams);
			}
		} catch (e) {}
		return {};
	}

	function normalizeSensitivity(val) {
		var n = parseInt(val, 10);
		if (n === 15 || n === 25 || n === 30) {
			return n;
		}
		if (n === 50) {
			return 15;
		}
		if (n === 105) {
			return 30;
		}
		if (n > 0 && n <= 35) {
			return n;
		}
		return 25;
	}

	function loadSavedConfigSync() {
		var hasSaved = false;
		try {
			var saved = localStorage.getItem(STORAGE_KEY);
			if (saved) {
				var sp = JSON.parse(saved);
				for (var sk in sp) {
					if (Object.prototype.hasOwnProperty.call(sp, sk)) {
						cfg[sk] = sp[sk];
					}
				}
				hasSaved = true;
			}
		} catch (e) {}
		cfg.gyroSensitivity = normalizeSensitivity(cfg.gyroSensitivity);
		cfg.voicePort = cfg.androidPort || 41230;
		return hasSaved;
	}

	function loadConfig(cb) {
		var xhr = new XMLHttpRequest();
		xhr.onload = function () {
			try {
				var parsed = JSON.parse(xhr.responseText);
				for (var k in parsed) {
					if (Object.prototype.hasOwnProperty.call(parsed, k)) {
						cfg[k] = parsed[k];
					}
				}
			} catch (e) {}
			loadSavedConfigSync();
			cb();
		};
		xhr.onerror = function () {
			loadSavedConfigSync();
			cb();
		};
		xhr.open("GET", APP_ROOT + "config.json", true);
		xhr.send(null);
	}

	function init() {
		var lp = getLaunchParams();
		var hasSaved = loadSavedConfigSync();
		bindEvents();
		subscribeServiceClose();

		webOS.service.request("luna://com.webos.service.tv.systemproperty", {
			method: "getSystemInfo",
			parameters: { keys: ["sdkVersion"] },
			onSuccess: function (res) {
				if (res && res.sdkVersion) {
					sdkMajor = parseInt(res.sdkVersion.split(".")[0], 10) || 5;
				}
			}
		});

		if (lp.autoOverlay) {
			deSettingsOverlay.style.display = "none";
			startOverlay(false);
			if (!hasSaved) {
				loadConfig(function () {});
			}
			return;
		}

		deSettingsOverlay.style.display = "flex";
		applyConfigToUi();
		deBtnStart.focus();
		signalStageReady();

		loadConfig(function () {
			applyConfigToUi();
			checkAndroidHealth();
			deBtnStart.focus();

			webOS.service.request("luna://com.webos.settingsservice", {
				method: "getSystemSettings",
				parameters: { keys: ["localeInfo"] },
				onSuccess: function (res) {
					var loc = res && res.settings && res.settings.localeInfo && res.settings.localeInfo.locales;
					var uiLoc = loc && (loc.UI || loc.tv || loc.FMT);
					if (uiLoc) {
						detectedLang = normalizeLangTag(uiLoc);
						if (cfg.lang === "auto" && !overlayMode) {
							applyTranslations();
							checkAndroidHealth();
						}
					}
				}
			});

			webOS.service.request(SERVICE_URI, {
				method: "getStatus",
				parameters: {},
				onSuccess: function (st) {
					if (st) {
						if (typeof st.bootAutostart === "boolean") {
							cfg.bootAutostart = st.bootAutostart;
						}
						if (typeof st.voiceEnabled === "boolean") {
							cfg.voiceEnabled = st.voiceEnabled;
						}
						if (typeof st.isRoot === "boolean") {
							serviceHasRoot = st.isRoot;
						}
						if (typeof st.voiceRunning === "boolean") {
							voiceDaemonRunning = st.voiceRunning;
						}
						renderAutoRegrabUi();
					}
				}
			});
		});
	}

	init();
})();
