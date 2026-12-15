// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.DialogInterface;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.CookieManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

/**
 * Full-screen wallboard. The web app does the drawing and the remote
 * navigation; this shell lets the TV sleep normally and returns to the wall
 * when it wakes, survives network and renderer failures, routes Back to the
 * page first, and offers a small menu.
 */
public class MainActivity extends Activity {
    private static final long RETRY_MS = 10_000;
    private static final long DAILY_RELOAD_MS = 24L * 60 * 60 * 1000;
    private static final long UPDATE_CHECK_MS = 6L * 60 * 60 * 1000;

    private final Handler ui = new Handler(Looper.getMainLooper());
    private FrameLayout root;
    private WebView web;
    private SetupView setup;
    private LinearLayout offline;
    private TextView offlineText;
    private String server;
    private boolean pageOk;
    private boolean backBusy;

    private final Runnable retry = new Runnable() {
        @Override public void run() { if (web != null) loadWall(); }
    };
    private final Runnable dailyReload = new Runnable() {
        @Override public void run() {
            if (web != null) loadWall();
            ui.postDelayed(this, DAILY_RELOAD_MS);
        }
    };
    private final Runnable updateCheck = new Runnable() {
        @Override public void run() {
            if (server != null) Updater.check(MainActivity.this, server, true);
            ui.postDelayed(this, UPDATE_CHECK_MS);
        }
    };

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        applyKeepOn();
        root = new FrameLayout(this);
        root.setBackgroundColor(Ui.BG);
        setContentView(root);
        hideSystemBars();
        server = Prefs.server(this);
        if (server == null) showSetup(null);
        else showWall();
        if (Prefs.autostart(this) && server != null) WakeService.start(this, false);
        ui.postDelayed(updateCheck, 20_000);
    }

    @Override protected void onResume() {
        super.onResume();
        hideSystemBars();
        if (web != null) web.onResume();
    }

    @Override protected void onPause() {
        super.onPause();
        CookieManager.getInstance().flush();
        if (web != null) web.onPause();
    }

    @Override protected void onDestroy() {
        ui.removeCallbacksAndMessages(null);
        if (setup != null) setup.dispose();
        destroyWeb();
        super.onDestroy();
    }

    @Override public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) hideSystemBars();
    }

    /** By default the TV is free to dim and sleep; the wake service brings the wall back. */
    private void applyKeepOn() {
        if (Prefs.keepScreenOn(this)) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    }

    @SuppressWarnings("deprecation")
    private void hideSystemBars() {
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController c = getWindow().getInsetsController();
            if (c != null) {
                c.hide(WindowInsets.Type.systemBars());
                c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
            }
        } else {
            getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_FULLSCREEN
                    | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                    | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        }
    }

    /* ---------------- setup ---------------- */

    private void showSetup(String message) {
        destroyWeb();
        root.removeAllViews();
        setup = new SetupView(this, server, message, new SetupView.Callback() {
            @Override public void chosen(String base) {
                Prefs.setServer(MainActivity.this, base);
                server = base;
                setup.dispose();
                setup = null;
                showWall();
                if (Prefs.autostart(MainActivity.this)) WakeService.start(MainActivity.this, false);
                maybeExplainAutostart();
            }
        });
        root.addView(setup, new FrameLayout.LayoutParams(-1, -1));
    }

    /* ---------------- wall ---------------- */

    @SuppressLint("SetJavaScriptEnabled")
    private void showWall() {
        root.removeAllViews();
        destroyWeb();
        web = new WebView(this);
        web.setBackgroundColor(Ui.BG);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);
        s.setTextZoom(100);
        s.setSupportZoom(false);
        s.setUserAgentString(s.getUserAgentString() + " RackLumeTV/" + Updater.versionName(this));
        CookieManager.getInstance().setAcceptCookie(true);
        web.setWebViewClient(new Client());
        web.setFocusable(true);
        web.setFocusableInTouchMode(true);
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
        buildOffline();
        loadWall();
        web.requestFocus();
        ui.removeCallbacks(dailyReload);
        ui.postDelayed(dailyReload, DAILY_RELOAD_MS);
    }

    private void loadWall() {
        ui.removeCallbacks(retry);
        pageOk = true;
        web.loadUrl(server + "/?mode=tv");
    }

    private void destroyWeb() {
        if (web == null) return;
        ui.removeCallbacks(retry);
        ui.removeCallbacks(dailyReload);
        root.removeView(web);
        web.destroy();
        web = null;
    }

    private void buildOffline() {
        offline = new LinearLayout(this);
        offline.setOrientation(LinearLayout.VERTICAL);
        offline.setGravity(Gravity.CENTER);
        offline.setBackgroundColor(Ui.BG);
        offline.setVisibility(View.GONE);
        offline.addView(Ui.text(this, "RackLume", 30, Ui.TEXT, true));
        offlineText = Ui.text(this, "", 16, Ui.TEXT2, false);
        offlineText.setGravity(Gravity.CENTER);
        offlineText.setPadding(0, Ui.dp(this, 12), 0, 0);
        offline.addView(offlineText);
        TextView hint = Ui.text(this, "Retrying every 10 seconds · Back for the menu", 13, Ui.MUTED, false);
        hint.setPadding(0, Ui.dp(this, 18), 0, 0);
        offline.addView(hint);
        root.addView(offline, new FrameLayout.LayoutParams(-1, -1));
    }

    private void showOffline(String why) {
        pageOk = false;
        offlineText.setText("Can't reach the server at " + server.replaceFirst("^https?://", "") + "\n" + why);
        offline.setVisibility(View.VISIBLE);
        ui.removeCallbacks(retry);
        ui.postDelayed(retry, RETRY_MS);
    }

    private boolean onServer(String url) {
        return url != null && server != null && url.startsWith(server);
    }

    private final class Client extends WebViewClient {
        @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
            String scheme = r.getUrl().getScheme();
            return !("http".equals(scheme) || "https".equals(scheme)); // stay in the WebView
        }

        @Override public void onPageFinished(WebView v, String url) {
            if (pageOk) offline.setVisibility(View.GONE);
        }

        @Override public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
            if (r.isForMainFrame()) showOffline(String.valueOf(e.getDescription()));
        }

        @Override public void onReceivedHttpError(WebView v, WebResourceRequest r, WebResourceResponse resp) {
            if (r.isForMainFrame() && resp.getStatusCode() >= 500) showOffline("HTTP " + resp.getStatusCode());
        }

        @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            // The page crashed or was killed for memory: start a fresh WebView.
            if (v == web) {
                web = null;
                root.removeView(v);
                v.destroy();
                ui.postDelayed(new Runnable() { @Override public void run() { showWall(); } }, 1000);
            }
            return true;
        }
    }

    /* ---------------- keys ---------------- */

    @Override public boolean dispatchKeyEvent(KeyEvent e) {
        int k = e.getKeyCode();
        if (web != null && (k == KeyEvent.KEYCODE_BACK || k == KeyEvent.KEYCODE_ESCAPE)) {
            if (e.getAction() == KeyEvent.ACTION_DOWN && e.getRepeatCount() == 0) onBack();
            return true;
        }
        if (k == KeyEvent.KEYCODE_MENU || k == KeyEvent.KEYCODE_SETTINGS) {
            if (e.getAction() == KeyEvent.ACTION_UP) showMenu();
            return true;
        }
        if (k == KeyEvent.KEYCODE_BACK && setup != null && server != null) {
            if (e.getAction() == KeyEvent.ACTION_UP) showWall();
            return true;
        }
        return super.dispatchKeyEvent(e);
    }

    /** Back: the page closes details or drops focus first; then history; then the menu. */
    private void onBack() {
        if (backBusy) return;
        if (offline.getVisibility() == View.VISIBLE) { showMenu(); return; }
        backBusy = true;
        web.evaluateJavascript("(window.racklumeBack && window.racklumeBack()) ? 1 : 0", new ValueCallback<String>() {
            @Override public void onReceiveValue(String v) {
                backBusy = false;
                if ("1".equals(v) || web == null) return;
                if (!onServer(web.getUrl()) && web.canGoBack()) { web.goBack(); return; }
                showMenu();
            }
        });
    }

    /* ---------------- menu ---------------- */

    private void showMenu() {
        final boolean auto = Prefs.autostart(this);
        final boolean overlay = Settings.canDrawOverlays(this);
        final String[] items = {
                "Back to the wall",
                "Reload",
                "Change server  ·  " + (server == null ? "none" : server.replaceFirst("^https?://", "")),
                "Come back when the TV wakes  ·  " + (auto ? (overlay ? "On" : "On, needs permission") : "Off"),
                "Keep the screen on  ·  " + (Prefs.keepScreenOn(this) ? "On" : "Off, the TV sleeps as usual"),
                "Check for updates  ·  v" + Updater.versionName(this),
                "Exit",
        };
        AlertDialog d = new AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
                .setTitle("RackLume")
                .setItems(items, new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface dlg, int which) {
                        switch (which) {
                            case 1: if (web != null) loadWall(); else showWall(); break;
                            case 2: showSetup(null); break;
                            case 3:
                                if (!auto) { Prefs.setAutostart(MainActivity.this, true); WakeService.start(MainActivity.this, false); maybeExplainAutostart(); }
                                else if (!overlay) requestOverlay();
                                else { Prefs.setAutostart(MainActivity.this, false); WakeService.stop(MainActivity.this); toast("RackLume will no longer come back by itself"); }
                                break;
                            case 4:
                                Prefs.setKeepScreenOn(MainActivity.this, !Prefs.keepScreenOn(MainActivity.this));
                                applyKeepOn();
                                break;
                            case 5: Updater.check(MainActivity.this, server, false); break;
                            case 6: finish(); break;
                            default: break;
                        }
                    }
                })
                .create();
        d.show();
    }

    /** Opening by itself after boot/wake needs "Display over other apps" on Android 10+. */
    private void maybeExplainAutostart() {
        if (Build.VERSION.SDK_INT < 29 || Settings.canDrawOverlays(this)) return;
        new AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
                .setTitle("Open by itself")
                .setMessage("To come back on its own when the TV turns on, RackLume needs the \"Display over other apps\" permission. "
                        + "Allow it on the next screen.")
                .setPositiveButton("Allow", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int w) { requestOverlay(); }
                })
                .setNegativeButton("Not now", null)
                .show();
    }

    private void requestOverlay() {
        try {
            startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION, Uri.parse("package:" + getPackageName())));
        } catch (ActivityNotFoundException ex) {
            // Some Google TV builds hide this screen. adb can grant it once.
            new AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
                    .setTitle("One-time permission")
                    .setMessage("This TV has no settings screen for it. From a computer on the same network, with ADB debugging on:\n\n"
                            + "adb connect <TV address>\n"
                            + "adb shell appops set " + getPackageName() + " SYSTEM_ALERT_WINDOW allow\n\n"
                            + "The RackLume admin page (Google TV app) has the same steps.")
                    .setPositiveButton("OK", null)
                    .show();
        }
    }

    void toast(String s) {
        Toast t = Toast.makeText(this, s, Toast.LENGTH_LONG);
        t.show();
    }

}
