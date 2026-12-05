package com.magicremote.bridge;

import android.content.Context;
import android.content.SharedPreferences;
import android.content.res.Configuration;
import java.io.BufferedReader;
import java.io.DataOutputStream;
import java.io.File;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Locale;
import org.json.JSONObject;

/**
 * Manages configuration, locale selection, and root lifecycle of libmagicremotebridge.so.
 */
public final class DaemonController {
    public static final int DEFAULT_PORT = 41230;
    public static final int CLIP_PORT = 41231;
    public static final int MIN_PORT = 1024;
    public static final int MAX_PORT = 65535;

    public static final String LANG_AUTO = "auto";
    public static final String LANG_EN = "en";
    public static final String LANG_RU = "ru";
    public static final String LANG_UK = "uk";

    private static final String PREFS = "magicremote_bridge_prefs";
    private static final String KEY_AUTOSTART = "boot_autostart";
    private static final String KEY_PORT = "listen_port";
    private static final String KEY_LANG = "ui_language";
    private static final String LIB_NAME = "libmagicremotebridge.so";
    private static final String PID_FILE = "/data/local/tmp/magicremote-bridge.pid";
    private static final String LOG_FILE = "/data/local/tmp/magicremote-bridge.log";

    public static final class StatusSnapshot {
        public final boolean running;
        public final int port;
        public final String tvAddr;
        public final long packets;
        public final boolean unicodePaste;
        public final boolean voiceSupported;
        public final boolean voicePaired;
        public final String voiceError;

        StatusSnapshot(
            boolean running,
            int port,
            String tvAddr,
            long packets,
            boolean unicodePaste,
            boolean voiceSupported,
            boolean voicePaired,
            String voiceError
        ) {
            this.running = running;
            this.port = port;
            this.tvAddr = tvAddr;
            this.packets = packets;
            this.unicodePaste = unicodePaste;
            this.voiceSupported = voiceSupported;
            this.voicePaired = voicePaired;
            this.voiceError = voiceError;
        }
    }

    public static final class PairResult {
        public final boolean ok;
        public final String error;

        PairResult(boolean ok, String error) {
            this.ok = ok;
            this.error = error;
        }
    }

    private DaemonController() {}

    public static boolean isAutostartEnabled(Context ctx) {
        return prefs(ctx).getBoolean(KEY_AUTOSTART, true);
    }

    public static void setAutostartEnabled(Context ctx, boolean enabled) {
        prefs(ctx).edit().putBoolean(KEY_AUTOSTART, enabled).apply();
    }

    public static int getPort(Context ctx) {
        int port = prefs(ctx).getInt(KEY_PORT, DEFAULT_PORT);
        return isValidPort(port) ? port : DEFAULT_PORT;
    }

    public static void setPort(Context ctx, int port) {
        if (isValidPort(port)) {
            prefs(ctx).edit().putInt(KEY_PORT, port).apply();
        }
    }

    public static boolean isValidPort(int port) {
        return port >= MIN_PORT && port <= MAX_PORT;
    }

    public static String getLanguage(Context ctx) {
        String lang = prefs(ctx).getString(KEY_LANG, LANG_AUTO);
        if (LANG_EN.equals(lang) || LANG_RU.equals(lang) || LANG_UK.equals(lang)) {
            return lang;
        }
        return LANG_AUTO;
    }

    public static void setLanguage(Context ctx, String lang) {
        if (LANG_EN.equals(lang) || LANG_RU.equals(lang) || LANG_UK.equals(lang) || LANG_AUTO.equals(lang)) {
            prefs(ctx).edit().putString(KEY_LANG, lang).apply();
        }
    }

    public static String nextLanguage(String current) {
        if (LANG_AUTO.equals(current)) {
            return LANG_EN;
        }
        if (LANG_EN.equals(current)) {
            return LANG_RU;
        }
        if (LANG_RU.equals(current)) {
            return LANG_UK;
        }
        return LANG_AUTO;
    }

    public static Context localizedContext(Context ctx) {
        String lang = getLanguage(ctx);
        if (LANG_AUTO.equals(lang)) {
            return ctx;
        }
        Configuration cfg = new Configuration(ctx.getResources().getConfiguration());
        cfg.setLocale(new Locale(lang));
        return ctx.createConfigurationContext(cfg);
    }

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static boolean startDaemon(Context ctx) {
        int port = getPort(ctx);
        String binPath = new File(ctx.getApplicationInfo().nativeLibraryDir, LIB_NAME).getAbsolutePath();
        String clipUrl = "http://127.0.0.1:" + CLIP_PORT + "/clip";
        String cmd = "killall magicremotebridge 2>/dev/null; killall libmagicremotebridge.so 2>/dev/null; "
            + "killall magicremoted 2>/dev/null; killall libmagicremoted.so 2>/dev/null; "
            + "rm -f '" + PID_FILE + "'; "
            + "nohup '" + binPath + "' -addr :" + port + " -clip-url '" + clipUrl + "' -cert-dir /data/local/tmp -watch-exe "
            + ">'" + LOG_FILE + "' 2>&1 </dev/null & "
            + "echo $! > '" + PID_FILE + "'";
        return runAsRoot(cmd);
    }

    public static boolean stopDaemon() {
        return runAsRoot(
            "killall magicremotebridge 2>/dev/null; killall libmagicremotebridge.so 2>/dev/null; "
            + "killall magicremoted 2>/dev/null; killall libmagicremoted.so 2>/dev/null; "
            + "rm -f '" + PID_FILE + "'"
        );
    }

    public static boolean isRunning() {
        return runAsRoot("pidof libmagicremotebridge.so >/dev/null 2>&1 || pidof magicremotebridge >/dev/null 2>&1");
    }

    public static StatusSnapshot fetchStatus(Context ctx) {
        int port = getPort(ctx);
        HttpURLConnection conn = null;
        try {
            URL url = new URL("http://127.0.0.1:" + port + "/api/status");
            conn = (HttpURLConnection) url.openConnection();
            conn.setConnectTimeout(500);
            conn.setReadTimeout(500);
            conn.setRequestMethod("GET");
            if (conn.getResponseCode() == 200) {
                StringBuilder sb = new StringBuilder();
                try (BufferedReader br = new BufferedReader(new InputStreamReader(conn.getInputStream(), "UTF-8"))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        sb.append(line);
                    }
                }
                JSONObject json = new JSONObject(sb.toString());
                return new StatusSnapshot(
                    json.optBoolean("ok", true),
                    port,
                    json.optString("tv", ""),
                    json.optLong("packets", 0),
                    json.optBoolean("unicodePaste", false),
                    json.optBoolean("voiceSupported", false),
                    json.optBoolean("voicePaired", false),
                    json.optString("voiceError", "")
                );
            }
        } catch (Exception ignored) {
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
        return new StatusSnapshot(isRunning(), port, "", 0, false, false, false, "");
    }

    public static PairResult startVoicePair(Context ctx) {
        return postVoiceJson(getPort(ctx), "/pair/start", "{}");
    }

    public static PairResult submitVoicePin(Context ctx, String pin) {
        try {
            JSONObject body = new JSONObject();
            body.put("pin", pin == null ? "" : pin.trim());
            return postVoiceJson(getPort(ctx), "/pair/pin", body.toString());
        } catch (Exception e) {
            return new PairResult(false, e.getMessage());
        }
    }

    private static PairResult postVoiceJson(int port, String path, String jsonBody) {
        HttpURLConnection conn = null;
        try {
            URL url = new URL("http://127.0.0.1:" + port + path);
            conn = (HttpURLConnection) url.openConnection();
            conn.setConnectTimeout(4000);
            conn.setReadTimeout(8000);
            conn.setRequestMethod("POST");
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            conn.setDoOutput(true);
            byte[] bytes = jsonBody.getBytes("UTF-8");
            conn.getOutputStream().write(bytes);
            conn.getOutputStream().flush();

            int code = conn.getResponseCode();
            InputStreamReader reader = new InputStreamReader(
                code >= 200 && code < 400 ? conn.getInputStream() : conn.getErrorStream(),
                "UTF-8"
            );
            StringBuilder sb = new StringBuilder();
            try (BufferedReader br = new BufferedReader(reader)) {
                String line;
                while ((line = br.readLine()) != null) {
                    sb.append(line);
                }
            }
            JSONObject resp = new JSONObject(sb.toString());
            if (resp.optBoolean("ok", false)) {
                return new PairResult(true, "");
            }
            return new PairResult(false, resp.optString("error", "HTTP " + code));
        } catch (Exception e) {
            return new PairResult(false, e.getMessage() != null ? e.getMessage() : "request failed");
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
    }

    private static boolean runAsRoot(String cmd) {
        Process proc = null;
        try {
            proc = Runtime.getRuntime().exec("su");
            DataOutputStream os = new DataOutputStream(proc.getOutputStream());
            os.writeBytes(cmd + "\nexit\n");
            os.flush();
            return proc.waitFor() == 0;
        } catch (Exception e) {
            return false;
        } finally {
            if (proc != null) {
                proc.destroy();
            }
        }
    }
}
