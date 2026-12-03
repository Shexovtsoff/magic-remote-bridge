package com.magicremote.bridge;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

/**
 * Foreground service hosting the loopback UTF-8 clipboard bridge and managing libmagicremotebridge.so.
 */
public class ReceiverService extends Service {
    public static final String ACTION_START = "com.magicremote.bridge.START";
    public static final String ACTION_STOP = "com.magicremote.bridge.STOP";
    public static final String ACTION_RESTART = "com.magicremote.bridge.RESTART";
    public static final String ACTION_REFRESH_LOCALE = "com.magicremote.bridge.REFRESH_LOCALE";

    private static final String CHANNEL_ID = "magicremote_bridge_service";
    private static final int NOTIF_ID = 1042;
    private static final int MAX_CLIP_BYTES = 4096;

    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private ExecutorService worker;
    private volatile ServerSocket clipServer;
    private volatile boolean stopping = false;

    public static void sendAction(Context ctx, String action) {
        Intent intent = new Intent(ctx, ReceiverService.class);
        intent.setAction(action);
        if (Build.VERSION.SDK_INT >= 26) {
            ctx.startForegroundService(intent);
        } else {
            ctx.startService(intent);
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        Context lctx = DaemonController.localizedContext(this);
        ensureChannel(lctx);
        startForeground(NOTIF_ID, buildNotification(lctx, lctx.getString(R.string.notif_initializing)));
        worker = Executors.newSingleThreadExecutor();
        startClipboardServer();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : ACTION_START;
        if (ACTION_STOP.equals(action)) {
            stopping = true;
            closeClipboardServer();
            worker.execute(() -> {
                DaemonController.stopDaemon();
                mainHandler.post(() -> {
                    stopForeground(true);
                    stopSelf();
                });
            });
            return START_NOT_STICKY;
        }

        final Context lctx = DaemonController.localizedContext(this);
        final int port = DaemonController.getPort(this);
        ensureChannel(lctx);
        updateNotification(lctx, lctx.getString(R.string.notif_active_port, port));

        if (ACTION_REFRESH_LOCALE.equals(action)) {
            return START_STICKY;
        }

        stopping = false;
        if (clipServer == null || clipServer.isClosed()) {
            startClipboardServer();
        }
        final boolean forceRestart = ACTION_RESTART.equals(action);
        worker.execute(() -> {
            if (forceRestart || !DaemonController.isRunning()) {
                DaemonController.startDaemon(ReceiverService.this);
            }
        });
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        stopping = true;
        closeClipboardServer();
        if (worker != null) {
            worker.shutdownNow();
        }
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    private void ensureChannel(Context lctx) {
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) {
                NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID,
                    lctx.getString(R.string.channel_name),
                    NotificationManager.IMPORTANCE_LOW
                );
                ch.setDescription(lctx.getString(R.string.channel_desc));
                nm.createNotificationChannel(ch);
            }
        }
    }

    private Notification buildNotification(Context lctx, String text) {
        Intent launch = new Intent(this, MainActivity.class);
        int piFlags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= 23) {
            piFlags |= PendingIntent.FLAG_IMMUTABLE;
        }
        PendingIntent contentIntent = PendingIntent.getActivity(this, 0, launch, piFlags);

        Notification.Builder builder = Build.VERSION.SDK_INT >= 26
            ? new Notification.Builder(this, CHANNEL_ID)
            : new Notification.Builder(this);

        return builder
            .setContentTitle(lctx.getString(R.string.app_name))
            .setContentText(text)
            .setSmallIcon(R.mipmap.ic_launcher)
            .setContentIntent(contentIntent)
            .setOngoing(true)
            .build();
    }

    private void updateNotification(Context lctx, String text) {
        NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm != null) {
            nm.notify(NOTIF_ID, buildNotification(lctx, text));
        }
    }

    private void startClipboardServer() {
        Thread acceptThread = new Thread(() -> {
            try {
                ServerSocket srv = new ServerSocket(
                    DaemonController.CLIP_PORT,
                    16,
                    InetAddress.getByName("127.0.0.1")
                );
                srv.setReuseAddress(true);
                clipServer = srv;
                while (!stopping && !srv.isClosed()) {
                    Socket client = srv.accept();
                    handleClipClient(client);
                }
            } catch (IOException ignored) {
            }
        }, "magicbridge-clip");
        acceptThread.setDaemon(true);
        acceptThread.start();
    }

    private void closeClipboardServer() {
        ServerSocket srv = clipServer;
        clipServer = null;
        if (srv != null) {
            try {
                srv.close();
            } catch (IOException ignored) {}
        }
    }

    private void handleClipClient(Socket client) {
        try (Socket s = client) {
            s.setSoTimeout(800);
            InputStream in = s.getInputStream();
            ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
            int prev3 = 0, prev2 = 0, prev1 = 0;
            int headerEnd = -1;
            int contentLength = 0;
            byte[] chunk = new byte[1024];

            while (hdrBuf.size() < 8192) {
                int b = in.read();
                if (b == -1) {
                    break;
                }
                hdrBuf.write(b);
                if (prev3 == '\r' && prev2 == '\n' && prev1 == '\r' && b == '\n') {
                    headerEnd = hdrBuf.size();
                    break;
                }
                prev3 = prev2;
                prev2 = prev1;
                prev1 = b;
            }
            if (headerEnd < 0) {
                return;
            }

            String headers = new String(hdrBuf.toByteArray(), "ISO-8859-1");
            for (String line : headers.split("\r\n")) {
                int idx = line.indexOf(':');
                if (idx > 0 && line.substring(0, idx).trim().equalsIgnoreCase("Content-Length")) {
                    try {
                        contentLength = Integer.parseInt(line.substring(idx + 1).trim());
                    } catch (NumberFormatException ignored) {}
                }
            }

            if (contentLength > 0 && contentLength <= MAX_CLIP_BYTES) {
                ByteArrayOutputStream body = new ByteArrayOutputStream(contentLength);
                int remaining = contentLength;
                while (remaining > 0) {
                    int n = in.read(chunk, 0, Math.min(chunk.length, remaining));
                    if (n <= 0) {
                        break;
                    }
                    body.write(chunk, 0, n);
                    remaining -= n;
                }
                String text = new String(body.toByteArray(), "UTF-8");
                if (!text.isEmpty()) {
                    setClipboardSync(text);
                }
            }

            OutputStream out = s.getOutputStream();
            out.write(("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\n"
                + "Content-Length: 2\r\nConnection: close\r\n\r\nok").getBytes("ASCII"));
            out.flush();
        } catch (Exception ignored) {
        }
    }

    private void setClipboardSync(final String text) {
        final CountDownLatch latch = new CountDownLatch(1);
        mainHandler.post(() -> {
            try {
                ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                if (cm != null) {
                    cm.setPrimaryClip(ClipData.newPlainText("magicremote_bridge", text));
                }
            } finally {
                latch.countDown();
            }
        });
        try {
            latch.await(300, TimeUnit.MILLISECONDS);
        } catch (InterruptedException ignored) {
            Thread.currentThread().interrupt();
        }
    }
}
