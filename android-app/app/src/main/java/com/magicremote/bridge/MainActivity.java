package com.magicremote.bridge;

import android.app.Activity;
import android.content.Context;
import android.graphics.Color;
import android.graphics.Typeface;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.NetworkInterface;
import java.util.Collections;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class MainActivity extends Activity {
    private static final class PollRunnable implements Runnable {
        private final MainActivity owner;

        PollRunnable(MainActivity owner) {
            this.owner = owner;
        }

        @Override
        public void run() {
            if (!owner.polling) {
                return;
            }
            owner.refreshStateAsync();
            owner.uiHandler.postDelayed(this, 2000);
        }
    }

    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final Runnable pollTask = new PollRunnable(this);
    private ExecutorService bgExecutor;
    private boolean polling = false;
    private boolean pairPinVisible = false;
    private DaemonController.StatusSnapshot lastSnapshot;

    private TextView titleView;
    private TextView subtitleView;
    private TextView statusView;
    private TextView endpointView;
    private TextView statsView;
    private TextView portLabelView;
    private EditText portInput;
    private Button applyPortBtn;
    private Button startBtn;
    private Button stopBtn;
    private Button autostartBtn;
    private Button langBtn;
    private Button pairStartBtn;
    private EditText pairPinInput;
    private Button pairSubmitBtn;
    private EditText testInput;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        bgExecutor = Executors.newSingleThreadExecutor();

        ScrollView scroll = new ScrollView(this);
        scroll.setBackgroundColor(Color.parseColor("#0F172A"));
        scroll.setFillViewport(true);

        LinearLayout outer = new LinearLayout(this);
        outer.setOrientation(LinearLayout.VERTICAL);
        outer.setGravity(Gravity.CENTER);
        outer.setPadding(dp(24), dp(20), dp(24), dp(20));

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackgroundColor(Color.parseColor("#1E293B"));
        card.setPadding(dp(28), dp(24), dp(28), dp(24));
        card.setLayoutParams(new LinearLayout.LayoutParams(dp(780), LinearLayout.LayoutParams.WRAP_CONTENT));

        titleView = new TextView(this);
        titleView.setTextColor(Color.WHITE);
        titleView.setTextSize(26f);
        titleView.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(titleView);

        subtitleView = new TextView(this);
        subtitleView.setTextColor(Color.parseColor("#94A3B8"));
        subtitleView.setTextSize(14f);
        subtitleView.setPadding(0, dp(4), 0, dp(16));
        card.addView(subtitleView);

        statusView = new TextView(this);
        statusView.setTextColor(Color.parseColor("#E2E8F0"));
        statusView.setTextSize(19f);
        statusView.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(statusView);

        endpointView = new TextView(this);
        endpointView.setTextColor(Color.parseColor("#38BDF8"));
        endpointView.setTextSize(15f);
        endpointView.setPadding(0, dp(6), 0, dp(2));
        card.addView(endpointView);

        statsView = new TextView(this);
        statsView.setTextColor(Color.parseColor("#CBD5E1"));
        statsView.setTextSize(14f);
        statsView.setPadding(0, 0, 0, dp(18));
        card.addView(statsView);

        portLabelView = new TextView(this);
        portLabelView.setTextColor(Color.parseColor("#E2E8F0"));
        portLabelView.setTextSize(16f);
        portLabelView.setPadding(0, 0, 0, dp(8));
        card.addView(portLabelView);

        LinearLayout portRow = new LinearLayout(this);
        portRow.setOrientation(LinearLayout.HORIZONTAL);
        portRow.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams portRowLp = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        );
        portRowLp.bottomMargin = dp(14);
        portRow.setLayoutParams(portRowLp);

        portInput = new EditText(this);
        portInput.setInputType(InputType.TYPE_CLASS_NUMBER);
        portInput.setSingleLine(true);
        portInput.setImeOptions(EditorInfo.IME_ACTION_DONE);
        portInput.setText(String.valueOf(DaemonController.getPort(this)));
        portInput.setTextColor(Color.WHITE);
        portInput.setTextSize(18f);
        portInput.setBackgroundResource(R.drawable.input_bg);
        portInput.setPadding(dp(16), dp(10), dp(16), dp(10));
        LinearLayout.LayoutParams portInputLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.0f);
        portInputLp.rightMargin = dp(12);
        portInput.setLayoutParams(portInputLp);
        portRow.addView(portInput);

        applyPortBtn = makeButton("", R.drawable.btn_primary_bg);
        applyPortBtn.setOnClickListener(v -> applyPortChange());
        portRow.addView(applyPortBtn);
        card.addView(portRow);

        LinearLayout btnRow = new LinearLayout(this);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams btnRowLp = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        );
        btnRowLp.bottomMargin = dp(12);
        btnRow.setLayoutParams(btnRowLp);

        startBtn = makeButton("", R.drawable.btn_primary_bg);
        LinearLayout.LayoutParams startLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.0f);
        startLp.rightMargin = dp(10);
        startBtn.setLayoutParams(startLp);
        startBtn.setOnClickListener(v -> {
            ReceiverService.sendAction(this, ReceiverService.ACTION_START);
            uiHandler.postDelayed(this::refreshStateAsync, 450);
        });
        btnRow.addView(startBtn);

        stopBtn = makeButton("", R.drawable.btn_danger_bg);
        LinearLayout.LayoutParams stopLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.0f);
        stopLp.rightMargin = dp(10);
        stopBtn.setLayoutParams(stopLp);
        stopBtn.setOnClickListener(v -> {
            ReceiverService.sendAction(this, ReceiverService.ACTION_STOP);
            uiHandler.postDelayed(this::refreshStateAsync, 350);
        });
        btnRow.addView(stopBtn);

        autostartBtn = makeButton("", R.drawable.btn_bg);
        LinearLayout.LayoutParams autoLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.3f);
        autoLp.rightMargin = dp(10);
        autostartBtn.setLayoutParams(autoLp);
        autostartBtn.setOnClickListener(v -> {
            boolean next = !DaemonController.isAutostartEnabled(this);
            DaemonController.setAutostartEnabled(this, next);
            renderAutostartButton();
        });
        btnRow.addView(autostartBtn);

        langBtn = makeButton("", R.drawable.btn_bg);
        langBtn.setLayoutParams(new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.4f));
        langBtn.setOnClickListener(v -> cycleLanguage());
        btnRow.addView(langBtn);
        card.addView(btnRow);

        LinearLayout pairRow = new LinearLayout(this);
        pairRow.setOrientation(LinearLayout.HORIZONTAL);
        pairRow.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams pairRowLp = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        );
        pairRowLp.bottomMargin = dp(10);
        pairRow.setLayoutParams(pairRowLp);

        pairStartBtn = makeButton("", R.drawable.btn_bg);
        LinearLayout.LayoutParams psLp = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        );
        psLp.rightMargin = dp(10);
        pairStartBtn.setLayoutParams(psLp);
        pairStartBtn.setOnClickListener(v -> startVoicePairing());
        pairRow.addView(pairStartBtn);

        pairPinInput = new EditText(this);
        pairPinInput.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS);
        pairPinInput.setSingleLine(true);
        pairPinInput.setImeOptions(EditorInfo.IME_ACTION_DONE);
        pairPinInput.setHintTextColor(Color.parseColor("#64748B"));
        pairPinInput.setTextColor(Color.WHITE);
        pairPinInput.setTextSize(15f);
        pairPinInput.setBackgroundResource(R.drawable.input_bg);
        pairPinInput.setPadding(dp(14), dp(10), dp(14), dp(10));
        LinearLayout.LayoutParams pinLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1.0f);
        pinLp.rightMargin = dp(10);
        pairPinInput.setLayoutParams(pinLp);
        pairPinInput.setVisibility(View.GONE);
        pairRow.addView(pairPinInput);

        pairSubmitBtn = makeButton("", R.drawable.btn_primary_bg);
        pairSubmitBtn.setVisibility(View.GONE);
        pairSubmitBtn.setOnClickListener(v -> submitVoicePin());
        pairRow.addView(pairSubmitBtn);
        card.addView(pairRow);

        testInput = new EditText(this);
        testInput.setHintTextColor(Color.parseColor("#64748B"));
        testInput.setTextColor(Color.WHITE);
        testInput.setTextSize(15f);
        testInput.setSingleLine(true);
        testInput.setBackgroundResource(R.drawable.input_bg);
        testInput.setPadding(dp(16), dp(10), dp(16), dp(10));
        LinearLayout.LayoutParams testLp = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        );
        testLp.topMargin = dp(4);
        testInput.setLayoutParams(testLp);
        card.addView(testInput);

        outer.addView(card);
        scroll.addView(outer);
        setContentView(scroll);

        applyLocalizedTexts();
        applyPortBtn.requestFocus();

        if (DaemonController.isAutostartEnabled(this)) {
            ReceiverService.sendAction(this, ReceiverService.ACTION_START);
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        applyLocalizedTexts();
        polling = true;
        uiHandler.post(pollTask);
    }

    @Override
    protected void onPause() {
        polling = false;
        uiHandler.removeCallbacks(pollTask);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        if (bgExecutor != null) {
            bgExecutor.shutdownNow();
        }
        super.onDestroy();
    }

    private Button makeButton(String text, int bgRes) {
        Button btn = new Button(this);
        btn.setText(text);
        btn.setAllCaps(false);
        btn.setTextColor(Color.WHITE);
        btn.setTextSize(14f);
        btn.setBackgroundResource(bgRes);
        btn.setPadding(dp(14), dp(10), dp(14), dp(10));
        btn.setFocusable(true);
        return btn;
    }

    private void cycleLanguage() {
        String next = DaemonController.nextLanguage(DaemonController.getLanguage(this));
        DaemonController.setLanguage(this, next);
        applyLocalizedTexts();
        if (DaemonController.isRunning()) {
            ReceiverService.sendAction(this, ReceiverService.ACTION_REFRESH_LOCALE);
        }
    }

    private void applyLocalizedTexts() {
        Context lctx = DaemonController.localizedContext(this);
        titleView.setText(lctx.getString(R.string.app_name));
        subtitleView.setText(lctx.getString(R.string.subtitle));
        portLabelView.setText(lctx.getString(R.string.port_label));
        applyPortBtn.setText(lctx.getString(R.string.btn_apply_port));
        startBtn.setText(lctx.getString(R.string.btn_start));
        stopBtn.setText(lctx.getString(R.string.btn_stop));
        pairStartBtn.setText(lctx.getString(R.string.btn_pair_start));
        pairPinInput.setHint(lctx.getString(R.string.pair_pin_hint));
        pairSubmitBtn.setText(lctx.getString(R.string.btn_pair_submit));
        testInput.setHint(lctx.getString(R.string.test_input_hint));
        renderAutostartButton();
        renderLanguageButton(lctx);
        if (lastSnapshot != null) {
            renderStatusSnapshot(lctx, lastSnapshot, getLocalIp());
        } else {
            statusView.setText(lctx.getString(R.string.status_checking));
        }
    }

    private void renderAutostartButton() {
        Context lctx = DaemonController.localizedContext(this);
        boolean auto = DaemonController.isAutostartEnabled(this);
        autostartBtn.setText(lctx.getString(auto ? R.string.btn_autostart_on : R.string.btn_autostart_off));
    }

    private void renderLanguageButton(Context lctx) {
        String lang = DaemonController.getLanguage(this);
        int resId = R.string.btn_lang_auto;
        if (DaemonController.LANG_EN.equals(lang)) {
            resId = R.string.btn_lang_en;
        } else if (DaemonController.LANG_RU.equals(lang)) {
            resId = R.string.btn_lang_ru;
        } else if (DaemonController.LANG_UK.equals(lang)) {
            resId = R.string.btn_lang_uk;
        }
        langBtn.setText(lctx.getString(resId));
    }

    private void applyPortChange() {
        Context lctx = DaemonController.localizedContext(this);
        String raw = portInput.getText().toString().trim();
        int port;
        try {
            port = Integer.parseInt(raw);
        } catch (NumberFormatException e) {
            port = -1;
        }
        if (!DaemonController.isValidPort(port)) {
            Toast.makeText(this, lctx.getString(R.string.toast_invalid_port), Toast.LENGTH_SHORT).show();
            return;
        }
        DaemonController.setPort(this, port);
        ReceiverService.sendAction(this, ReceiverService.ACTION_RESTART);
        Toast.makeText(this, lctx.getString(R.string.toast_port_applied, port), Toast.LENGTH_SHORT).show();
        uiHandler.postDelayed(this::refreshStateAsync, 450);
    }

    private void refreshStateAsync() {
        if (bgExecutor == null || bgExecutor.isShutdown()) {
            return;
        }
        bgExecutor.execute(() -> {
            final DaemonController.StatusSnapshot st = DaemonController.fetchStatus(MainActivity.this);
            final String ip = getLocalIp();
            uiHandler.post(() -> {
                lastSnapshot = st;
                renderStatusSnapshot(DaemonController.localizedContext(MainActivity.this), st, ip);
            });
        });
    }

    private void renderStatusSnapshot(Context lctx, DaemonController.StatusSnapshot st, String ip) {
        statusView.setText(lctx.getString(st.running ? R.string.status_running : R.string.status_stopped, st.port));
        statusView.setTextColor(Color.parseColor(st.running ? "#4ADE80" : "#F87171"));
        endpointView.setText(lctx.getString(R.string.endpoints_fmt, ip, st.port));
        String tvLabel = st.tvAddr.isEmpty() ? lctx.getString(R.string.tv_disconnected) : st.tvAddr;
        String stats = lctx.getString(R.string.stats_fmt, tvLabel, st.packets);
        if (st.unicodePaste) {
            stats += lctx.getString(R.string.stats_unicode_suffix);
        }
        if (st.running && st.voiceSupported) {
            stats += lctx.getString(st.voicePaired ? R.string.stats_voice_paired : R.string.stats_voice_unpaired);
            int pinVis = (!st.voicePaired || pairPinVisible) ? View.VISIBLE : View.GONE;
            pairPinInput.setVisibility(pinVis);
            pairSubmitBtn.setVisibility(pinVis);
        }
        statsView.setText(stats);
    }

    private void startVoicePairing() {
        if (bgExecutor == null || bgExecutor.isShutdown()) {
            return;
        }
        pairStartBtn.setEnabled(false);
        bgExecutor.execute(() -> {
            DaemonController.PairResult res = DaemonController.startVoicePair(MainActivity.this);
            uiHandler.post(() -> {
                pairStartBtn.setEnabled(true);
                Context lctx = DaemonController.localizedContext(MainActivity.this);
                if (res.ok) {
                    pairPinVisible = true;
                    pairPinInput.setText("");
                    pairPinInput.setVisibility(View.VISIBLE);
                    pairSubmitBtn.setVisibility(View.VISIBLE);
                    pairPinInput.requestFocus();
                    Toast.makeText(MainActivity.this, lctx.getString(R.string.toast_pair_pin_shown), Toast.LENGTH_SHORT).show();
                } else {
                    Toast.makeText(MainActivity.this, lctx.getString(R.string.toast_pair_err, res.error), Toast.LENGTH_LONG).show();
                }
            });
        });
    }

    private void submitVoicePin() {
        if (bgExecutor == null || bgExecutor.isShutdown()) {
            return;
        }
        Context lctx = DaemonController.localizedContext(MainActivity.this);
        String pin = pairPinInput.getText().toString().trim();
        if (pin.isEmpty()) {
            Toast.makeText(this, lctx.getString(R.string.toast_pin_empty), Toast.LENGTH_SHORT).show();
            return;
        }
        pairSubmitBtn.setEnabled(false);
        bgExecutor.execute(() -> {
            DaemonController.PairResult res = DaemonController.submitVoicePin(MainActivity.this, pin);
            uiHandler.post(() -> {
                pairSubmitBtn.setEnabled(true);
                Context ctx2 = DaemonController.localizedContext(MainActivity.this);
                if (res.ok) {
                    pairPinVisible = false;
                    pairPinInput.setText("");
                    Toast.makeText(MainActivity.this, ctx2.getString(R.string.toast_pair_ok), Toast.LENGTH_SHORT).show();
                    refreshStateAsync();
                } else {
                    Toast.makeText(MainActivity.this, ctx2.getString(R.string.toast_pair_err, res.error), Toast.LENGTH_LONG).show();
                }
            });
        });
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private static String getLocalIp() {
        try {
            for (NetworkInterface nif : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                for (InetAddress addr : Collections.list(nif.getInetAddresses())) {
                    if (!addr.isLoopbackAddress() && addr instanceof Inet4Address) {
                        return addr.getHostAddress();
                    }
                }
            }
        } catch (Exception ignored) {}
        return "0.0.0.0";
    }
}
