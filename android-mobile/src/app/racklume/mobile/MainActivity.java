// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.CheckBox;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

/**
 * Native Android mobile dashboard for RackLume.
 * Five tabs: Wall, Thermal, Rack, Problems, Settings.
 * Streams real-time updates over SSE (/api/stream).
 */
public final class MainActivity extends Activity {
    private static final int TAB_WALL     = 0;
    private static final int TAB_THERMAL  = 1;
    private static final int TAB_RACK     = 2;
    private static final int TAB_PROBLEMS = 3;
    private static final int TAB_SETTINGS = 4;

    private final Handler main = new Handler(Looper.getMainLooper());
    private FrameLayout root;
    private SetupView setupView;
    private LinearLayout mainShell;
    private TextView siteTitle, liveDot, boardChip;
    private ScrollView contentScroll;
    private LinearLayout contentHost;
    private final TextView[] navButtons = new TextView[5];

    private int activeTab = TAB_WALL;
    private boolean sseConnected = false;
    private String sseNote = "Connecting…";
    private Models.ViewPayload latestView;
    private Models.ViewPayload rackView;
    private ApiClient.StreamClient stream;

    // Temperature graph state (defaults sync from server's ThermalConfig)
    private boolean tempDefaultsApplied = false;
    private int tempHours = 24;
    private String tempMode = "simple"; // simple | detail
    private String tempGroup = "device"; // device | overlay | role
    private String tempRoleFilter = "";
    private boolean tempIncludeHidden = false;
    private boolean tempShowThresholds = true;
    private Models.TempHistoryResponse tempHistory;
    private String tempError;
    private boolean tempLoading = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        root = new FrameLayout(this);
        root.setBackgroundColor(Theme.BG);
        setContentView(root);

        String server = Prefs.server(this);
        if (server == null || server.isEmpty()) {
            showSetup(null, null);
        } else {
            showDashboard();
            Updater.check(this, server, true);
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (mainShell != null && mainShell.getParent() != null) {
            startStream();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        stopStream();
    }

    @Override
    protected void onDestroy() {
        super.onDestroy();
        stopStream();
        if (setupView != null) setupView.cleanup();
    }

    private void showSetup(String server, String err) {
        stopStream();
        root.removeAllViews();
        mainShell = null;
        setupView = new SetupView(this, new SetupView.Callback() {
            @Override public void onReady(String serverUrl, String sessionCookie, String role) {
                Prefs.setServer(MainActivity.this, serverUrl);
                Prefs.setSession(MainActivity.this, sessionCookie, role);
                showDashboard();
                Updater.check(MainActivity.this, serverUrl, true);
            }
        }, server, err);
        root.addView(setupView, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
    }

    private void showDashboard() {
        if (setupView != null) { setupView.cleanup(); setupView = null; }
        root.removeAllViews();

        mainShell = new LinearLayout(this);
        mainShell.setOrientation(LinearLayout.VERTICAL);
        mainShell.setBackgroundColor(Theme.BG);

        // Top app bar
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setBackgroundColor(Theme.SURFACE);
        topBar.setPadding(Theme.dp(this, 14), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));

        liveDot = Theme.text(this, "●", 13f, Theme.WARN, true);
        liveDot.setPadding(0, 0, Theme.dp(this, 8), 0);

        siteTitle = Theme.text(this, "RackLume", 17f, Theme.TEXT, true);
        siteTitle.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        boardChip = Theme.text(this, "Board ▾", 12f, Theme.TEAL, true);
        boardChip.setBackground(Theme.clickableCard(this, Theme.SURFACE_ALT, 0xFF242B37, Theme.BORDER, 8));
        boardChip.setPadding(Theme.dp(this, 10), Theme.dp(this, 6), Theme.dp(this, 10), Theme.dp(this, 6));
        boardChip.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { showBoardPicker(); } });

        TextView refresh = Theme.text(this, "↻", 18f, Theme.MUTED, true);
        refresh.setPadding(Theme.dp(this, 12), Theme.dp(this, 4), Theme.dp(this, 4), Theme.dp(this, 4));
        refresh.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { manualRefresh(); } });

        topBar.addView(liveDot);
        topBar.addView(siteTitle);
        topBar.addView(boardChip);
        topBar.addView(refresh);
        mainShell.addView(topBar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Divider
        View divTop = new View(this);
        divTop.setBackgroundColor(Theme.BORDER);
        mainShell.addView(divTop, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 1));

        // Scrollable content area
        contentScroll = new ScrollView(this);
        contentScroll.setFillViewport(true);
        contentHost = new LinearLayout(this);
        contentHost.setOrientation(LinearLayout.VERTICAL);
        int pad = Theme.dp(this, 12);
        contentHost.setPadding(pad, pad, pad, Theme.dp(this, 24));
        contentScroll.addView(contentHost, new ScrollView.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        mainShell.addView(contentScroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        // Bottom navigation bar
        View divBot = new View(this);
        divBot.setBackgroundColor(Theme.BORDER);
        mainShell.addView(divBot, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 1));

        LinearLayout nav = new LinearLayout(this);
        nav.setOrientation(LinearLayout.HORIZONTAL);
        nav.setBackgroundColor(Theme.SURFACE);
        String[] labels = {"Wall", "Temps", "Rack", "Alerts", "Settings"};
        for (int i = 0; i < 5; i++) {
            final int idx = i;
            TextView b = Theme.text(this, labels[i], 12f, Theme.MUTED, true);
            b.setGravity(Gravity.CENTER);
            b.setPadding(Theme.dp(this, 4), Theme.dp(this, 12), Theme.dp(this, 4), Theme.dp(this, 12));
            b.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    activeTab = idx;
                    contentScroll.scrollTo(0, 0);
                    if (activeTab == TAB_THERMAL) fetchTempHistory();
                    if (activeTab == TAB_RACK && (latestView == null || latestView.rack == null)) {
                        fetchRackBoard();
                    }
                    renderActiveTab();
                }
            });
            navButtons[i] = b;
            nav.addView(b, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        }
        mainShell.addView(nav, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        root.addView(mainShell, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        updateNavBar();
        renderActiveTab();
        startStream();
    }

    private void startStream() {
        stopStream();
        String base = Prefs.server(this);
        if (base == null || base.isEmpty()) return;
        String cookie = Prefs.sessionCookie(this);
        String board = Prefs.board(this);
        stream = new ApiClient.StreamClient(base, cookie, board, new ApiClient.StreamClient.Listener() {
            @Override public void onView(final Models.ViewPayload view) {
                main.post(new Runnable() {
                    @Override public void run() {
                        latestView = view;
                        if (view.rack != null) rackView = view;
                        if (!tempDefaultsApplied && view.thermal != null) {
                            tempDefaultsApplied = true;
                            tempHours = view.thermal.defaultWindowHours > 0 ? view.thermal.defaultWindowHours : 24;
                            tempMode = "detail".equals(view.thermal.defaultMode) ? "detail" : "simple";
                            tempGroup = view.thermal.groupBy != null ? view.thermal.groupBy : "device";
                            tempIncludeHidden = view.thermal.includeHidden;
                            tempShowThresholds = view.thermal.showThresholds;
                        }
                        sseConnected = true;
                        sseNote = "Live";
                        updateHeader();
                        updateNavBar();
                        renderActiveTab();
                    }
                });
            }

            @Override public void onState(final boolean connected, final String note) {
                main.post(new Runnable() {
                    @Override public void run() {
                        sseConnected = connected;
                        sseNote = note;
                        updateHeader();
                    }
                });
            }

            @Override public void onUnauthorized() {
                main.post(new Runnable() {
                    @Override public void run() {
                        Prefs.clearSession(MainActivity.this);
                        showSetup(Prefs.server(MainActivity.this), "Session expired — please sign in or pair again.");
                    }
                });
            }
        });
        stream.start();
    }

    private void stopStream() {
        if (stream != null) {
            stream.stop();
            stream = null;
        }
    }

    private void manualRefresh() {
        final String base = Prefs.server(this);
        if (base == null) return;
        final String cookie = Prefs.sessionCookie(this);
        final String board = Prefs.board(this);
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    final Models.ViewPayload vp = ApiClient.fetchView(base, cookie, board);
                    main.post(new Runnable() {
                        @Override public void run() {
                            latestView = vp;
                            if (vp.rack != null) rackView = vp;
                            updateHeader();
                            updateNavBar();
                            renderActiveTab();
                        }
                    });
                } catch (ApiClient.ApiException ae) {
                    if (ae.code == 401 || ae.code == 403) {
                        main.post(new Runnable() {
                            @Override public void run() {
                                Prefs.clearSession(MainActivity.this);
                                showSetup(base, "Please sign in again.");
                            }
                        });
                    }
                } catch (Exception ignored) {}
            }
        }).start();
    }

    private void fetchRackBoard() {
        final String base = Prefs.server(this);
        if (base == null) return;
        final String cookie = Prefs.sessionCookie(this);
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    final Models.ViewPayload rv = ApiClient.fetchView(base, cookie, "rack");
                    main.post(new Runnable() {
                        @Override public void run() {
                            rackView = rv;
                            if (activeTab == TAB_RACK) renderActiveTab();
                        }
                    });
                } catch (Exception ignored) {}
            }
        }).start();
    }

    private String effectiveTempUnit() {
        String ov = Prefs.tempUnitOverride(this);
        if (!ov.isEmpty()) return ov;
        return (latestView != null && latestView.tempUnit != null) ? latestView.tempUnit : "C";
    }

    private void updateHeader() {
        if (siteTitle == null) return;
        liveDot.setTextColor(sseConnected ? Theme.OK : Theme.WARN);
        if (latestView != null) {
            siteTitle.setText(latestView.site.isEmpty() ? "RackLume" : latestView.site);
            String bn = latestView.boardName.isEmpty() ? "Overview" : latestView.boardName;
            boardChip.setText(bn + " ▾");
        }
    }

    private void updateNavBar() {
        int probCount = latestView != null ? latestView.summary.problems.size() : 0;
        String[] labels = {"Wall", "Temps", "Rack", probCount > 0 ? ("Alerts (" + probCount + ")") : "Alerts", "Settings"};
        for (int i = 0; i < 5; i++) {
            TextView b = navButtons[i];
            if (b == null) continue;
            b.setText(labels[i]);
            boolean active = (i == activeTab);
            if (active) {
                b.setTextColor(Theme.TEAL);
                b.setBackgroundColor(0xFF1A222B);
            } else if (i == TAB_PROBLEMS && probCount > 0) {
                b.setTextColor(Theme.CRIT);
                b.setBackgroundColor(Theme.SURFACE);
            } else {
                b.setTextColor(Theme.MUTED);
                b.setBackgroundColor(Theme.SURFACE);
            }
        }
    }

    private void showBoardPicker() {
        if (latestView == null || latestView.boards.isEmpty()) return;
        final String[] names = new String[latestView.boards.size()];
        for (int i = 0; i < latestView.boards.size(); i++) names[i] = latestView.boards.get(i).name;
        new AlertDialog.Builder(this, android.R.style.Theme_Material_Dialog_Alert)
                .setTitle("Select board")
                .setItems(names, new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int which) {
                        Prefs.setBoard(MainActivity.this, latestView.boards.get(which).id);
                        startStream();
                    }
                }).show();
    }

    private void openDevice(String id, String name) {
        if (id == null || id.isEmpty()) return;
        Intent i = new Intent(this, DeviceDetailActivity.class);
        i.putExtra("deviceId", id);
        i.putExtra("deviceName", name == null ? "Device" : name);
        i.putExtra("tempUnit", effectiveTempUnit());
        startActivity(i);
    }

    private void renderActiveTab() {
        updateNavBar();
        if (contentHost == null) return;
        contentHost.removeAllViews();

        if (activeTab == TAB_SETTINGS) {
            renderSettingsTab();
            return;
        }
        if (latestView == null) {
            TextView loading = Theme.text(this, "Connecting to " + Prefs.server(this) + "…", 14f, Theme.MUTED, false);
            loading.setPadding(Theme.dp(this, 6), Theme.dp(this, 24), Theme.dp(this, 6), Theme.dp(this, 12));
            contentHost.addView(loading);
            return;
        }

        switch (activeTab) {
            case TAB_WALL:     renderWallTab(latestView); break;
            case TAB_THERMAL:  renderThermalTab(latestView); break;
            case TAB_RACK:     renderRackTab(rackView != null && rackView.rack != null ? rackView : latestView); break;
            case TAB_PROBLEMS: renderProblemsTab(latestView); break;
        }
    }

    // ---- Tab 1: Wall --------------------------------------------------------

    private void renderWallTab(Models.ViewPayload v) {
        String tu = effectiveTempUnit();
        Models.Summary s = v.summary;

        // Top summary telemetry strip (Rack Air / UPS / WAN / Health)
        LinearLayout strip = new LinearLayout(this);
        strip.setOrientation(LinearLayout.HORIZONTAL);
        if (s.ambient != null) {
            addPillTile(strip, "RACK AIR", Theme.formatTemp(s.ambient.value, tu),
                    Theme.statusColor(s.ambient.status), s.ambient.deviceId, s.ambient.label);
        }
        if (s.ups != null) {
            String val = s.ups.charge != null ? String.format(Locale.US, "%.0f%%", s.ups.charge) : s.ups.text;
            addPillTile(strip, "UPS", val, Theme.statusColor(s.ups.status), s.ups.deviceId, s.ups.name);
        }
        if (s.cooler != null) {
            addPillTile(strip, "COOLER", s.cooler.cooler.stateText(), s.cooler.cooler.color(), s.cooler.deviceId, s.cooler.name);
        }
        if (s.wan != null) {
            String val = s.wan.latencyMs != null ? String.format(Locale.US, "%.0fms", s.wan.latencyMs) : s.wan.state;
            addPillTile(strip, "WAN", val, Theme.statusColor(s.wan.status), s.wan.deviceId, s.wan.name);
        }
        String healthVal = s.online + "/" + s.total;
        int healthCol = s.critical > 0 ? Theme.CRIT : (s.warning > 0 || s.stale > 0 ? Theme.WARN : Theme.OK);
        addPillTile(strip, "ONLINE", healthVal, healthCol, null, null);
        LinearLayout.LayoutParams slp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        slp.bottomMargin = Theme.dp(this, 10);
        contentHost.addView(strip, slp);

        // Major prominent Temperature Graphs button on Wall
        LinearLayout tempCta = new LinearLayout(this);
        tempCta.setOrientation(LinearLayout.HORIZONTAL);
        tempCta.setGravity(Gravity.CENTER_VERTICAL);
        tempCta.setBackground(Theme.clickableCard(this, 0xFF132527, 0xFF1A3336, Theme.TEAL, 12));
        tempCta.setPadding(Theme.dp(this, 14), Theme.dp(this, 12), Theme.dp(this, 14), Theme.dp(this, 12));
        LinearLayout ctaLeft = new LinearLayout(this);
        ctaLeft.setOrientation(LinearLayout.VERTICAL);
        ctaLeft.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        ctaLeft.addView(Theme.text(this, "Temperature Graphs (" + tempHours + "h)", 15f, Theme.TEXT, true));
        StringBuilder ctaSub = new StringBuilder("Live line graphs · Simple & Detail");
        if (s.ambient != null) ctaSub.append(" · Air ").append(Theme.formatTemp(s.ambient.value, tu));
        if (s.hottest != null) ctaSub.append(" · Peak ").append(Theme.formatTemp(s.hottest.value, tu));
        ctaLeft.addView(Theme.text(this, ctaSub.toString(), 12f, Theme.TEAL, false));
        tempCta.addView(ctaLeft);
        tempCta.addView(Theme.text(this, "Open →", 13f, Theme.TEAL, true));
        tempCta.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View vw) {
                activeTab = TAB_THERMAL;
                contentScroll.scrollTo(0, 0);
                fetchTempHistory();
                renderActiveTab();
            }
        });
        LinearLayout.LayoutParams clp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        clp.bottomMargin = Theme.dp(this, 10);
        contentHost.addView(tempCta, clp);

        // Problem banner if any
        if (!s.problems.isEmpty()) {
            LinearLayout banner = new LinearLayout(this);
            banner.setOrientation(LinearLayout.VERTICAL);
            int bc = s.critical > 0 ? Theme.CRIT : Theme.WARN;
            banner.setBackground(Theme.clickableCard(this, (0x1A << 24) | (bc & 0xFFFFFF), (0x30 << 24) | (bc & 0xFFFFFF), bc, 10));
            banner.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
            banner.addView(Theme.text(this, s.problems.size() + " active alert" + (s.problems.size() == 1 ? "" : "s"), 13f, bc, true));
            int show = Math.min(3, s.problems.size());
            for (int i = 0; i < show; i++) {
                Models.ProblemItem p = s.problems.get(i);
                banner.addView(Theme.text(this, "• " + p.name + ": " + p.text, 12f, Theme.TEXT, false));
            }
            banner.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View vw) { activeTab = TAB_PROBLEMS; renderActiveTab(); }
            });
            LinearLayout.LayoutParams blp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            blp.bottomMargin = Theme.dp(this, 10);
            contentHost.addView(banner, blp);
        }

        // Device cards
        for (Models.Device d : v.devices) {
            contentHost.addView(buildDeviceCard(d, tu));
        }
    }

    private void addPillTile(LinearLayout row, String label, String val, int color, final String devId, final String devName) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 10));
        box.setPadding(Theme.dp(this, 10), Theme.dp(this, 8), Theme.dp(this, 10), Theme.dp(this, 8));
        box.addView(Theme.text(this, label, 10f, Theme.MUTED, true));
        box.addView(Theme.mono(this, val, 15f, color, true));
        if (devId != null && !devId.isEmpty()) {
            box.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { openDevice(devId, devName); } });
        }
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        if (row.getChildCount() > 0) lp.leftMargin = Theme.dp(this, 6);
        row.addView(box, lp);
    }

    private View buildDeviceCard(final Models.Device d, String tu) {
        int stCol = Theme.statusColor(d.status);
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        int border = "ok".equals(d.status) ? Theme.BORDER : stCol;
        card.setBackground(Theme.clickableCard(this, Theme.SURFACE, Theme.SURFACE_ALT, border, 12));
        card.setPadding(Theme.dp(this, 13), Theme.dp(this, 11), Theme.dp(this, 13), Theme.dp(this, 11));
        card.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { openDevice(d.id, d.name); } });

        // Header row: Name + primary temp + status pill
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout titles = new LinearLayout(this);
        titles.setOrientation(LinearLayout.VERTICAL);
        titles.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        titles.addView(Theme.text(this, d.name, 15f, Theme.TEXT, true));
        String sub = d.subtitle != null ? d.subtitle : Theme.kindLabel(d.kind);
        titles.addView(Theme.text(this, sub, 11f, Theme.MUTED, false));
        head.addView(titles);

        Models.Sensor pt = d.primaryTempSensor();
        if (pt != null && pt.value != null) {
            TextView tt = Theme.mono(this, Theme.formatTemp(pt.value, tu), 15f, Theme.tempColor(pt.value, pt.warn, pt.crit, pt.status), true);
            tt.setPadding(0, 0, Theme.dp(this, 8), 0);
            head.addView(tt);
        }
        head.addView(Theme.badge(this, Theme.statusLabel(d.status), stCol));
        card.addView(head);

        // CPU & RAM bars
        if (d.cpu != null || (d.memory != null && d.memory.total > 0)) {
            LinearLayout bars = new LinearLayout(this);
            bars.setOrientation(LinearLayout.HORIZONTAL);
            bars.setPadding(0, Theme.dp(this, 8), 0, 0);
            if (d.cpu != null) addMiniBar(bars, "CPU", String.format(Locale.US, "%.0f%%", d.cpu), d.cpu, Theme.usageColor(d.cpu));
            if (d.memory != null && d.memory.total > 0) {
                double mp = d.memory.pct();
                addMiniBar(bars, "RAM", String.format(Locale.US, "%.0f%%", mp), mp, Theme.usageColor(mp));
            }
            card.addView(bars);
        }

        // UPS card metrics
        if (d.ups != null) {
            StringBuilder u = new StringBuilder();
            u.append(d.ups.statusText.isEmpty() ? (d.ups.onBattery ? "On Battery" : "Online") : d.ups.statusText);
            if (d.ups.charge != null) u.append(String.format(Locale.US, " · %.0f%% bat", d.ups.charge));
            if (d.ups.loadPercent != null) u.append(String.format(Locale.US, " · %.0f%% load", d.ups.loadPercent));
            if (d.ups.runtimeSec != null) u.append(" · ").append(Theme.formatDuration(Math.round(d.ups.runtimeSec)));
            TextView tv = Theme.mono(this, u.toString(), 12f, d.ups.onBattery ? Theme.WARN : Theme.TEAL, false);
            tv.setPadding(0, Theme.dp(this, 7), 0, 0);
            card.addView(tv);
        }

        if (d.cooler != null) {
            TextView tv = Theme.mono(this, d.cooler.line(), 12f, d.cooler.color(), false);
            tv.setPadding(0, Theme.dp(this, 7), 0, 0);
            card.addView(tv);
        }

        // Network card metrics
        if (d.network != null) {
            StringBuilder nw = new StringBuilder();
            if (d.network.wan != null) nw.append("WAN ").append(d.network.wan);
            if (d.network.latencyMs != null) nw.append(String.format(Locale.US, " · %.0fms", d.network.latencyMs));
            if (d.network.clients != null) nw.append(" · ").append(d.network.clients).append(" clients");
            if (d.network.portsTotal > 0) nw.append(" · ").append(d.network.portsUp).append("/").append(d.network.portsTotal).append(" ports");
            if (d.network.inBps != null || d.network.outBps != null) {
                if (nw.length() > 0) nw.append(" · ");
                nw.append("↓").append(Theme.formatBitsPerSec(d.network.inBps == null ? 0 : d.network.inBps))
                  .append(" ↑").append(Theme.formatBitsPerSec(d.network.outBps == null ? 0 : d.network.outBps));
            }
            if (nw.length() > 0) {
                TextView tv = Theme.mono(this, nw.toString(), 12f, Theme.TEAL, false);
                tv.setPadding(0, Theme.dp(this, 7), 0, 0);
                card.addView(tv);
            }
        }

        // Volumes / Disks summary
        if (d.diskSummary != null && d.diskSummary.count > 0) {
            StringBuilder ds = new StringBuilder(d.diskSummary.count + " drives");
            if (d.diskSummary.hottest != null) ds.append(" · max ").append(Theme.formatTemp(d.diskSummary.hottest, tu));
            if (d.diskSummary.problems > 0) ds.append(" · ").append(d.diskSummary.problems).append(" problem");
            if (!d.volumes.isEmpty() && d.volumes.get(0).usage != null && d.volumes.get(0).usage.total > 0) {
                Models.Volume v0 = d.volumes.get(0);
                ds.append(" · ").append(v0.name).append(String.format(Locale.US, " %.0f%%", v0.usage.pct()));
            }
            TextView tv = Theme.text(this, ds.toString(), 12f, d.diskSummary.problems > 0 ? Theme.WARN : Theme.MUTED, false);
            tv.setPadding(0, Theme.dp(this, 6), 0, 0);
            card.addView(tv);
        }

        // Guests / Docker summary + dot strip
        if (d.apps != null || d.guests != null) {
            StringBuilder gs = new StringBuilder();
            if (d.guests != null && d.guests.total > 0) gs.append(d.guests.running).append("/").append(d.guests.total).append(" guests");
            if (d.apps != null && d.apps.total > 0) {
                if (gs.length() > 0) gs.append(" · ");
                gs.append(d.apps.running).append("/").append(d.apps.total).append(" containers");
            }
            int unhealthy = 0;
            for (Models.Guest g : d.guestList) if ("unhealthy".equals(g.status) || "attention".equals(g.status)) unhealthy++;
            if (unhealthy > 0) gs.append(" · ").append(unhealthy).append(" unhealthy");
            if (gs.length() > 0) {
                TextView tv = Theme.text(this, gs.toString(), 12f, unhealthy > 0 ? Theme.WARN : Theme.MUTED, false);
                tv.setPadding(0, Theme.dp(this, 6), 0, 0);
                card.addView(tv);
            }
        }

        // Service checks summary
        if (!d.checks.isEmpty()) {
            int ok = 0, bad = 0;
            for (Models.Check ck : d.checks) { if ("ok".equals(ck.status)) ok++; else bad++; }
            TextView tv = Theme.text(this, ok + "/" + d.checks.size() + " checks passing" + (bad > 0 ? " · " + bad + " failing" : ""),
                    12f, bad > 0 ? Theme.WARN : Theme.OK, false);
            tv.setPadding(0, Theme.dp(this, 6), 0, 0);
            card.addView(tv);
        }

        // Compact sparkline if available
        double[] sparkVals = pickSpark(d);
        if (sparkVals != null && sparkVals.length >= 2) {
            SparklineView sv = new SparklineView(this);
            SparklineView.Domain dom = d.spark.containsKey("temp") || d.spark.containsKey("ambient")
                    ? SparklineView.Domain.TEMP
                    : (d.spark.containsKey("cpu") ? SparklineView.Domain.PERCENT : SparklineView.Domain.ZERO_PINNED);
            sv.setSeries(sparkVals, "ok".equals(d.status) ? Theme.TEAL : stCol, dom);
            LinearLayout.LayoutParams splp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, 30));
            splp.topMargin = Theme.dp(this, 8);
            card.addView(sv, splp);
        }

        // First active warning/critical reason
        if (!d.reasons.isEmpty()) {
            Models.Reason r0 = d.reasons.get(0);
            int rc = "critical".equals(r0.severity) ? Theme.CRIT : Theme.WARN;
            TextView rtv = Theme.text(this, r0.text, 12f, rc, false);
            rtv.setPadding(0, Theme.dp(this, 6), 0, 0);
            card.addView(rtv);
        }

        LinearLayout.LayoutParams clp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        clp.bottomMargin = Theme.dp(this, 10);
        card.setLayoutParams(clp);
        return card;
    }

    private double[] pickSpark(Models.Device d) {
        String[] order = {"temp", "ambient", "cpu", "net", "load", "latency", "power"};
        for (String k : order) {
            double[] arr = d.spark.get(k);
            if (arr != null && arr.length >= 2) return arr;
        }
        return null;
    }

    private void addMiniBar(LinearLayout row, String label, String val, double pct, int color) {
        LinearLayout col = new LinearLayout(this);
        col.setOrientation(LinearLayout.VERTICAL);
        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        TextView l = Theme.text(this, label, 11f, Theme.MUTED, false);
        l.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        top.addView(l);
        top.addView(Theme.mono(this, val, 11f, Theme.TEXT, true));
        col.addView(top);
        View bar = Theme.progressBar(this, pct, color);
        ((LinearLayout.LayoutParams) bar.getLayoutParams()).topMargin = Theme.dp(this, 3);
        col.addView(bar);

        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        if (row.getChildCount() > 0) lp.leftMargin = Theme.dp(this, 10);
        row.addView(col, lp);
    }

    // ---- Tab 2: Temperatures (24-48h Line Graphs) ---------------------------

    private void fetchTempHistory() {
        final String base = Prefs.server(this);
        if (base == null || base.isEmpty()) return;
        final String cookie = Prefs.sessionCookie(this);
        tempLoading = true;
        final int h = tempHours;
        final String m = tempMode;
        final String rf = "detail".equals(m) ? tempRoleFilter : "";
        final boolean ih = "detail".equals(m) && tempIncludeHidden;
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    final Models.TempHistoryResponse res = ApiClient.fetchTemps(base, cookie, h, m, null, rf, ih, 240);
                    main.post(new Runnable() {
                        @Override public void run() {
                            tempHistory = res;
                            tempError = null;
                            tempLoading = false;
                            if (activeTab == TAB_THERMAL) renderActiveTab();
                        }
                    });
                } catch (final Exception e) {
                    main.post(new Runnable() {
                        @Override public void run() {
                            tempError = e.getMessage();
                            tempLoading = false;
                            if (activeTab == TAB_THERMAL) renderActiveTab();
                        }
                    });
                }
            }
        }).start();
    }

    private TextView chipBtn(String label, boolean active, View.OnClickListener onClick) {
        TextView tv = Theme.text(this, label, 12f, active ? 0xFF081012 : Theme.MUTED, true);
        tv.setBackground(Theme.card(this, active ? Theme.TEAL : Theme.SURFACE_ALT, active ? 0 : Theme.BORDER, 8));
        tv.setPadding(Theme.dp(this, 11), Theme.dp(this, 6), Theme.dp(this, 11), Theme.dp(this, 6));
        tv.setOnClickListener(onClick);
        return tv;
    }

    private void addChipRow(LinearLayout parent, List<TextView> chips) {
        HorizontalScrollView hsv = new HorizontalScrollView(this);
        hsv.setHorizontalScrollBarEnabled(false);
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        for (int i = 0; i < chips.size(); i++) {
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i > 0) lp.leftMargin = Theme.dp(this, 6);
            row.addView(chips.get(i), lp);
        }
        hsv.addView(row);
        LinearLayout.LayoutParams hlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        hlp.bottomMargin = Theme.dp(this, 8);
        parent.addView(hsv, hlp);
    }

    private void renderThermalTab(Models.ViewPayload v) {
        if (tempHistory == null && !tempLoading) fetchTempHistory();
        String tu = effectiveTempUnit();
        Models.Summary s = v.summary;
        int retH = tempHistory != null ? tempHistory.retentionHours : (v.thermal != null ? v.thermal.retentionHours : 24);

        // Hero KPI pills
        LinearLayout hero = new LinearLayout(this);
        hero.setOrientation(LinearLayout.HORIZONTAL);
        if (s.ambient != null) addPillTile(hero, "RACK AIR", Theme.formatTemp(s.ambient.value, tu), Theme.statusColor(s.ambient.status), s.ambient.deviceId, s.ambient.label);
        if (s.hottest != null) addPillTile(hero, "HOTTEST", Theme.formatTemp(s.hottest.value, tu), Theme.statusColor(s.hottest.status), s.hottest.deviceId, s.hottest.label);
        if (s.humidity != null) addPillTile(hero, "HUMIDITY", String.format(Locale.US, "%.0f%%", s.humidity.value), Theme.BLUE, s.humidity.deviceId, s.humidity.label);
        if (hero.getChildCount() > 0) {
            LinearLayout.LayoutParams hlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            hlp.bottomMargin = Theme.dp(this, 10);
            contentHost.addView(hero, hlp);
        }

        // Row 1: Simple / Detail + Layout + Configure (admin)
        List<TextView> row1 = new ArrayList<>();
        row1.add(chipBtn("Simple", "simple".equals(tempMode), new View.OnClickListener() {
            @Override public void onClick(View vw) { tempMode = "simple"; fetchTempHistory(); renderActiveTab(); }
        }));
        row1.add(chipBtn("Detail", "detail".equals(tempMode), new View.OnClickListener() {
            @Override public void onClick(View vw) { tempMode = "detail"; fetchTempHistory(); renderActiveTab(); }
        }));
        row1.add(chipBtn("By device", "device".equals(tempGroup), new View.OnClickListener() {
            @Override public void onClick(View vw) { tempGroup = "device"; renderActiveTab(); }
        }));
        row1.add(chipBtn("Combined", "overlay".equals(tempGroup), new View.OnClickListener() {
            @Override public void onClick(View vw) { tempGroup = "overlay"; renderActiveTab(); }
        }));
        row1.add(chipBtn("By role", "role".equals(tempGroup), new View.OnClickListener() {
            @Override public void onClick(View vw) { tempGroup = "role"; renderActiveTab(); }
        }));
        if ("admin".equals(v.role)) {
            row1.add(chipBtn("⚙ Configure", false, new View.OnClickListener() {
                @Override public void onClick(View vw) { showThermalConfigDialog(); }
            }));
        }
        addChipRow(contentHost, row1);

        // Row 2: Time window chips (1h .. 48h/168h) + Thresholds
        List<TextView> row2 = new ArrayList<>();
        int[] windows = {1, 6, 12, 24, 36, 48, 72, 168};
        for (final int h : windows) {
            if (h > Math.max(24, retH)) continue;
            row2.add(chipBtn(h + "h", tempHours == h, new View.OnClickListener() {
                @Override public void onClick(View vw) { tempHours = h; fetchTempHistory(); renderActiveTab(); }
            }));
        }
        row2.add(chipBtn(tempShowThresholds ? "Limits: ON" : "Limits: OFF", tempShowThresholds, new View.OnClickListener() {
            @Override public void onClick(View vw) { tempShowThresholds = !tempShowThresholds; renderActiveTab(); }
        }));
        addChipRow(contentHost, row2);

        // Row 3 (Detail mode): Role filters + hidden sensors toggle
        if ("detail".equals(tempMode)) {
            List<TextView> row3 = new ArrayList<>();
            final String[][] roles = {{"", "All"}, {"ambient,inlet,exhaust", "Air"}, {"cpu", "CPU"}, {"disk", "Drives"}, {"gpu", "GPU"}, {"board,other", "Board"}};
            for (final String[] r : roles) {
                row3.add(chipBtn(r[1], r[0].equals(tempRoleFilter), new View.OnClickListener() {
                    @Override public void onClick(View vw) { tempRoleFilter = r[0]; fetchTempHistory(); renderActiveTab(); }
                }));
            }
            row3.add(chipBtn(tempIncludeHidden ? "Hidden: ON" : "Hidden: OFF", tempIncludeHidden, new View.OnClickListener() {
                @Override public void onClick(View vw) { tempIncludeHidden = !tempIncludeHidden; fetchTempHistory(); renderActiveTab(); }
            }));
            addChipRow(contentHost, row3);
        }

        // Line graphs section
        if (tempError != null) {
            contentHost.addView(Theme.text(this, "Temp history error: " + tempError, 13f, Theme.CRIT, false));
        } else if (tempHistory == null) {
            contentHost.addView(Theme.text(this, "Loading " + tempHours + "h temperature logs…", 13f, Theme.MUTED, false));
        } else if (tempHistory.series.isEmpty()) {
            contentHost.addView(Theme.text(this, "Collecting temperature samples (" + tempHistory.sampleIntervalSec + "s interval, " + tempHistory.retentionHours + "h retention)…", 13f, Theme.MUTED, false));
        } else {
            TextView meta = Theme.mono(this, tempHistory.series.size() + " of " + tempHistory.totalSensors + " sensors · " + tempHistory.hours + "h shown (" + tempHistory.retentionHours + "h logged @ " + tempHistory.sampleIntervalSec + "s)", 11f, Theme.MUTED, false);
            meta.setPadding(Theme.dp(this, 2), 0, 0, Theme.dp(this, 8));
            contentHost.addView(meta);

            if ("overlay".equals(tempGroup)) {
                addTempChartCard("All " + tempMode + " temperatures (" + tempHistory.hours + "h)", tempHistory.series, tempHistory.from, tempHistory.to, tu, 230, true, null);
            } else if ("role".equals(tempGroup)) {
                Map<String, List<Models.TempSeries>> groups = new LinkedHashMap<>();
                groups.put("Rack air & inlet", new ArrayList<Models.TempSeries>());
                groups.put("CPUs & GPUs", new ArrayList<Models.TempSeries>());
                groups.put("Drives", new ArrayList<Models.TempSeries>());
                groups.put("Board, network & other", new ArrayList<Models.TempSeries>());
                for (Models.TempSeries ser : tempHistory.series) {
                    if ("ambient".equals(ser.role) || "inlet".equals(ser.role) || "exhaust".equals(ser.role)) groups.get("Rack air & inlet").add(ser);
                    else if ("cpu".equals(ser.role) || "gpu".equals(ser.role)) groups.get("CPUs & GPUs").add(ser);
                    else if ("disk".equals(ser.role)) groups.get("Drives").add(ser);
                    else groups.get("Board, network & other").add(ser);
                }
                for (Map.Entry<String, List<Models.TempSeries>> e : groups.entrySet()) {
                    if (!e.getValue().isEmpty()) {
                        addTempChartCard(e.getKey() + " (" + tempHistory.hours + "h)", e.getValue(), tempHistory.from, tempHistory.to, tu, 195, true, null);
                    }
                }
            } else {
                // Overview combined chart + per-device charts
                List<Models.TempSeries> top = tempHistory.series.size() > 10 ? tempHistory.series.subList(0, 10) : tempHistory.series;
                addTempChartCard("Rack overview (" + tempHistory.hours + "h)", top, tempHistory.from, tempHistory.to, tu, 205, true, null);

                Map<String, List<Models.TempSeries>> byDev = new LinkedHashMap<>();
                for (Models.TempSeries ser : tempHistory.series) {
                    List<Models.TempSeries> list = byDev.get(ser.deviceId);
                    if (list == null) { list = new ArrayList<>(); byDev.put(ser.deviceId, list); }
                    list.add(ser);
                }
                for (Map.Entry<String, List<Models.TempSeries>> e : byDev.entrySet()) {
                    List<Models.TempSeries> list = e.getValue();
                    if (!list.isEmpty()) {
                        addTempChartCard(list.get(0).deviceName, list, tempHistory.from, tempHistory.to, tu, 180, false, e.getKey());
                    }
                }
            }
        }

        // Quick live temperature strip below graphs
        LinearLayout tbl = new LinearLayout(this);
        tbl.setOrientation(LinearLayout.VERTICAL);
        tbl.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 12));
        tbl.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
        tbl.addView(Theme.text(this, "LIVE READINGS", 11f, Theme.MUTED, true));
        for (final Models.ThermalRow tr : s.thermal) {
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(0, Theme.dp(this, 8), 0, Theme.dp(this, 8));
            row.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View vw) { openDevice(tr.deviceId, tr.name); } });
            TextView nm = Theme.text(this, tr.name, 14f, Theme.TEXT, true);
            nm.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            row.addView(nm);
            if (tr.cpu != null) addTempChip(row, "CPU", tr.cpu, tu);
            if (tr.disk != null) addTempChip(row, tr.disks > 0 ? tr.disks + "d" : "Disk", tr.disk, tu);
            if (tr.air != null) addTempChip(row, "Air", tr.air, tu);
            tbl.addView(row);
        }
        LinearLayout.LayoutParams tlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        tlp.topMargin = Theme.dp(this, 4);
        contentHost.addView(tbl, tlp);
    }

    private void addTempChartCard(final String title, final List<Models.TempSeries> list, long from, long to,
                                  final String tu, int heightDp, final boolean showDevice, final String deviceId) {
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 12));
        card.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));

        LinearLayout hdr = new LinearLayout(this);
        hdr.setOrientation(LinearLayout.HORIZONTAL);
        hdr.setGravity(Gravity.CENTER_VERTICAL);
        TextView ttl = Theme.text(this, title, 14f, Theme.TEXT, true);
        ttl.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        hdr.addView(ttl);
        if (deviceId != null) {
            TextView inspect = Theme.text(this, "Inspect →", 12f, Theme.TEAL, true);
            inspect.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { openDevice(deviceId, title); } });
            hdr.addView(inspect);
        }
        card.addView(hdr);

        final TextView scrubTv = Theme.mono(this, "Touch & drag chart to scrub · tap legend to toggle", 10f, Theme.MUTED, false);
        scrubTv.setPadding(0, Theme.dp(this, 3), 0, Theme.dp(this, 4));
        card.addView(scrubTv);

        final Set<String> hiddenKeys = new HashSet<>();
        final MultiLineChartView chart = new MultiLineChartView(this);
        chart.setData(list, from, to, tu, tempShowThresholds, hiddenKeys);
        chart.setScrubListener(new MultiLineChartView.ScrubListener() {
            @Override public void onScrub(Long unixSec) {
                if (unixSec == null) {
                    scrubTv.setText("Touch & drag chart to scrub · tap legend to toggle");
                    scrubTv.setTextColor(Theme.MUTED);
                    return;
                }
                SimpleDateFormat fmt = new SimpleDateFormat("EEE HH:mm", Locale.US);
                StringBuilder sb = new StringBuilder(fmt.format(new Date(unixSec * 1000L)));
                int shown = 0;
                for (Models.TempSeries ser : list) {
                    if (hiddenKeys.contains(ser.key) || shown >= 4) continue;
                    double val = MultiLineChartView.nearestValue(ser.points, unixSec);
                    if (!Double.isNaN(val)) {
                        String n = showDevice && !ser.label.equalsIgnoreCase(ser.deviceName) ? (ser.deviceName + " " + ser.label) : ser.label;
                        sb.append(" · ").append(n).append(" ").append(Theme.formatTemp(val, tu));
                        shown++;
                    }
                }
                scrubTv.setText(sb.toString());
                scrubTv.setTextColor(Theme.TEAL);
            }
        });
        card.addView(chart, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, heightDp)));

        // Tappable legend rows
        for (int i = 0; i < list.size(); i++) {
            final Models.TempSeries ser = list.get(i);
            final int col = MultiLineChartView.PALETTE[i % MultiLineChartView.PALETTE.length];
            final LinearLayout lrow = new LinearLayout(this);
            lrow.setOrientation(LinearLayout.HORIZONTAL);
            lrow.setGravity(Gravity.CENTER_VERTICAL);
            lrow.setPadding(0, Theme.dp(this, 4), 0, Theme.dp(this, 4));
            String nm = showDevice && !ser.label.equalsIgnoreCase(ser.deviceName) ? (ser.deviceName + " · " + ser.label) : ser.label;
            TextView left = Theme.text(this, "■ " + nm, 12f, col, false);
            left.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            String right = (ser.current != null ? Theme.formatTemp(ser.current, tu) : "—")
                    + (ser.min != null && ser.max != null ? "  " + Theme.formatTemp(ser.min, tu) + "–" + Theme.formatTemp(ser.max, tu) : "");
            TextView rt = Theme.mono(this, right, 11f, Theme.TEXT, true);
            lrow.addView(left);
            lrow.addView(rt);
            lrow.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View vw) {
                    if (hiddenKeys.contains(ser.key)) {
                        hiddenKeys.remove(ser.key);
                        lrow.setAlpha(1f);
                    } else if (list.size() - hiddenKeys.size() > 1) {
                        hiddenKeys.add(ser.key);
                        lrow.setAlpha(0.35f);
                    }
                    chart.invalidate();
                }
            });
            card.addView(lrow);
        }

        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = Theme.dp(this, 10);
        contentHost.addView(card, lp);
    }

    private void showThermalConfigDialog() {
        final Models.ThermalConfig cfg = tempHistory != null ? tempHistory.config
                : (latestView != null && latestView.thermal != null ? latestView.thermal : new Models.ThermalConfig());
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        int p = Theme.dp(this, 18);
        form.setPadding(p, Theme.dp(this, 10), p, Theme.dp(this, 6));

        final int[] retChoice = {cfg.retentionHours > 0 ? cfg.retentionHours : 24};
        final int[] stepChoice = {cfg.sampleIntervalSec > 0 ? cfg.sampleIntervalSec : 60};
        final int[] defWinChoice = {cfg.defaultWindowHours > 0 ? cfg.defaultWindowHours : 24};
        final String[] defModeChoice = {"detail".equals(cfg.defaultMode) ? "detail" : "simple"};

        final TextView retBtn = Theme.button(this, "Retention: " + retChoice[0] + " hours", false);
        retBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                int[] opts = {12, 24, 36, 48, 72, 168};
                int next = opts[0];
                for (int i = 0; i < opts.length; i++) if (opts[i] == retChoice[0]) { next = opts[(i + 1) % opts.length]; break; }
                retChoice[0] = next;
                if (defWinChoice[0] > next) defWinChoice[0] = next;
                retBtn.setText("Retention: " + retChoice[0] + " hours");
            }
        });
        addActionButton(form, retBtn);

        final TextView stepBtn = Theme.button(this, "Sample interval: " + stepChoice[0] + "s", false);
        stepBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                int[] opts = {15, 30, 60, 120, 300};
                int next = opts[2];
                for (int i = 0; i < opts.length; i++) if (opts[i] == stepChoice[0]) { next = opts[(i + 1) % opts.length]; break; }
                stepChoice[0] = next;
                stepBtn.setText("Sample interval: " + stepChoice[0] + "s");
            }
        });
        addActionButton(form, stepBtn);

        final TextView winBtn = Theme.button(this, "Default window: " + defWinChoice[0] + "h", false);
        winBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                int[] opts = {6, 12, 24, 36, 48};
                int next = 24;
                for (int i = 0; i < opts.length; i++) {
                    if (opts[i] == defWinChoice[0]) {
                        next = opts[(i + 1) % opts.length];
                        if (next > retChoice[0]) next = opts[0];
                        break;
                    }
                }
                defWinChoice[0] = Math.min(next, retChoice[0]);
                winBtn.setText("Default window: " + defWinChoice[0] + "h");
            }
        });
        addActionButton(form, winBtn);

        final TextView modeBtn = Theme.button(this, "Default mode: " + defModeChoice[0], false);
        modeBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                defModeChoice[0] = "simple".equals(defModeChoice[0]) ? "detail" : "simple";
                modeBtn.setText("Default mode: " + defModeChoice[0]);
            }
        });
        addActionButton(form, modeBtn);

        final CheckBox cbDrives = new CheckBox(this);
        cbDrives.setText("Log every physical drive temperature");
        cbDrives.setTextColor(Theme.TEXT);
        cbDrives.setChecked(cfg.includeDrives);
        form.addView(cbDrives);

        final CheckBox cbThresh = new CheckBox(this);
        cbThresh.setText("Show warn / crit threshold lines");
        cbThresh.setTextColor(Theme.TEXT);
        cbThresh.setChecked(cfg.showThresholds);
        form.addView(cbThresh);

        final CheckBox cbTvCycle = new CheckBox(this);
        cbTvCycle.setText("Auto-scroll TV across Rack, Overview & Temps");
        cbTvCycle.setTextColor(Theme.TEXT);
        cbTvCycle.setChecked(cfg.tvCycleBoards);
        form.addView(cbTvCycle);

        new AlertDialog.Builder(this, android.R.style.Theme_Material_Dialog_Alert)
                .setTitle("Temperature Logging")
                .setView(form)
                .setPositiveButton("Save", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int w) {
                        cfg.retentionHours = retChoice[0];
                        cfg.sampleIntervalSec = stepChoice[0];
                        cfg.defaultWindowHours = Math.min(defWinChoice[0], retChoice[0]);
                        cfg.defaultMode = defModeChoice[0];
                        cfg.includeDrives = cbDrives.isChecked();
                        cfg.showThresholds = cbThresh.isChecked();
                        cfg.tvCycleBoards = cbTvCycle.isChecked();
                        final String base = Prefs.server(MainActivity.this);
                        final String cookie = Prefs.sessionCookie(MainActivity.this);
                        new Thread(new Runnable() {
                            @Override public void run() {
                                try {
                                    ApiClient.saveThermalConfig(base, cookie, cfg);
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            tempHours = cfg.defaultWindowHours;
                                            tempMode = cfg.defaultMode;
                                            tempShowThresholds = cfg.showThresholds;
                                            Toast.makeText(MainActivity.this, "Temperature settings saved", Toast.LENGTH_SHORT).show();
                                            fetchTempHistory();
                                        }
                                    });
                                } catch (final Exception e) {
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            Toast.makeText(MainActivity.this, "Save failed: " + e.getMessage(), Toast.LENGTH_LONG).show();
                                        }
                                    });
                                }
                            }
                        }).start();
                    }
                })
                .setNeutralButton("Full Web Config", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int w) {
                        Intent i = new Intent(MainActivity.this, WebAdminActivity.class);
                        i.putExtra("path", "/admin/thermal");
                        startActivity(i);
                    }
                })
                .setNegativeButton("Cancel", null)
                .show();
    }

    private void addTempChip(LinearLayout row, String tag, Models.TempPoint tp, String tu) {
        int col = Theme.tempColor(tp.value, tp.warn, tp.crit, tp.status);
        TextView tv = Theme.mono(this, tag + " " + Theme.formatTemp(tp.value, tu), 11f, col, true);
        tv.setBackground(Theme.card(this, (0x20 << 24) | (col & 0xFFFFFF), (0x50 << 24) | (col & 0xFFFFFF), 6));
        tv.setPadding(Theme.dp(this, 6), Theme.dp(this, 3), Theme.dp(this, 6), Theme.dp(this, 3));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.leftMargin = Theme.dp(this, 5);
        row.addView(tv, lp);
    }

    // ---- Tab 3: Rack Elevation ----------------------------------------------

    private void renderRackTab(Models.ViewPayload v) {
        if (v.rack == null) {
            contentHost.addView(Theme.text(this, "Loading rack elevation…", 14f, Theme.MUTED, false));
            fetchRackBoard();
            return;
        }
        String tu = effectiveTempUnit();
        Models.Rack rk = v.rack;
        TextView hdr = Theme.text(this, rk.name + " · " + rk.units + "U", 15f, Theme.TEXT, true);
        hdr.setPadding(0, 0, 0, Theme.dp(this, 10));
        contentHost.addView(hdr);

        // Map top U of each slot and occupied U flags
        boolean[] covered = new boolean[rk.units + 2];
        Models.RackSlot[] atTop = new Models.RackSlot[rk.units + 2];
        for (Models.RackSlot sl : rk.slots) {
            int topU = Math.min(rk.units, sl.u + sl.height - 1);
            atTop[topU] = sl;
            for (int u = sl.u; u <= topU; u++) covered[u] = true;
        }

        LinearLayout frame = new LinearLayout(this);
        frame.setOrientation(LinearLayout.VERTICAL);
        frame.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 12));
        frame.setPadding(Theme.dp(this, 8), Theme.dp(this, 8), Theme.dp(this, 8), Theme.dp(this, 8));

        for (int u = rk.units; u >= 1; u--) {
            final Models.RackSlot sl = atTop[u];
            if (sl != null) {
                final Models.Device dev = sl.deviceId != null ? (v.findDevice(sl.deviceId) != null ? v.findDevice(sl.deviceId) : (latestView != null ? latestView.findDevice(sl.deviceId) : null)) : null;
                int stCol = dev != null ? Theme.statusColor(dev.status) : Theme.DIM;

                LinearLayout row = new LinearLayout(this);
                row.setOrientation(LinearLayout.HORIZONTAL);
                row.setGravity(Gravity.CENTER_VERTICAL);
                int hDp = Math.max(44, sl.height * 38);
                LinearLayout.LayoutParams rlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, hDp));
                rlp.bottomMargin = Theme.dp(this, 4);

                TextView uLbl = Theme.mono(this, String.format(Locale.US, "%2dU", u), 11f, Theme.DIM, false);
                uLbl.setWidth(Theme.dp(this, 32));
                row.addView(uLbl);

                LinearLayout chassis = new LinearLayout(this);
                chassis.setOrientation(LinearLayout.HORIZONTAL);
                chassis.setGravity(Gravity.CENTER_VERTICAL);
                chassis.setBackground(Theme.clickableCard(this, Theme.SURFACE_ALT, 0xFF252D3A, dev != null && !"ok".equals(dev.status) ? stCol : Theme.BORDER, 8));
                chassis.setPadding(Theme.dp(this, 10), Theme.dp(this, 6), Theme.dp(this, 10), Theme.dp(this, 6));

                View led = new View(this);
                led.setBackground(Theme.card(this, stCol, 0, 3));
                LinearLayout.LayoutParams llp = new LinearLayout.LayoutParams(Theme.dp(this, 4), ViewGroup.LayoutParams.MATCH_PARENT);
                llp.rightMargin = Theme.dp(this, 10);
                chassis.addView(led, llp);

                String title = dev != null ? dev.name : (sl.label != null ? sl.label : "Occupied");
                TextView nm = Theme.text(this, title, 13f, Theme.TEXT, true);
                nm.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
                chassis.addView(nm);

                if (dev != null) {
                    String stat = "";
                    Models.Sensor pt = dev.primaryTempSensor();
                    if (pt != null && pt.value != null) stat = Theme.formatTemp(pt.value, tu);
                    else if (dev.ups != null && dev.ups.charge != null) stat = String.format(Locale.US, "%.0f%%", dev.ups.charge);
                    else if (dev.cooler != null) stat = dev.cooler.stateText();
                    else if (dev.cpu != null) stat = String.format(Locale.US, "CPU %.0f%%", dev.cpu);
                    if (!stat.isEmpty()) chassis.addView(Theme.mono(this, stat, 12f, stCol, true));
                    chassis.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View vw) { openDevice(dev.id, dev.name); } });
                }
                row.addView(chassis, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));
                frame.addView(row, rlp);
            } else if (!covered[u]) {
                LinearLayout empty = new LinearLayout(this);
                empty.setOrientation(LinearLayout.HORIZONTAL);
                empty.setGravity(Gravity.CENTER_VERTICAL);
                LinearLayout.LayoutParams elp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, 24));
                elp.bottomMargin = Theme.dp(this, 3);
                TextView uLbl = Theme.mono(this, String.format(Locale.US, "%2dU", u), 10f, 0xFF424A56, false);
                uLbl.setWidth(Theme.dp(this, 32));
                empty.addView(uLbl);
                View rail = new View(this);
                rail.setBackgroundColor(0xFF151921);
                empty.addView(rail, new LinearLayout.LayoutParams(0, Theme.dp(this, 14), 1f));
                frame.addView(empty, elp);
            }
        }
        contentHost.addView(frame);
    }

    // ---- Tab 4: Problems ----------------------------------------------------

    private void renderProblemsTab(Models.ViewPayload v) {
        Models.Summary s = v.summary;
        List<Models.ProblemItem> probs = s.problems;
        if (probs.isEmpty() && v.failedSources.isEmpty()) {
            LinearLayout okBox = new LinearLayout(this);
            okBox.setOrientation(LinearLayout.VERTICAL);
            okBox.setGravity(Gravity.CENTER);
            okBox.setBackground(Theme.card(this, 0x1A4CC38A, 0x554CC38A, 12));
            okBox.setPadding(Theme.dp(this, 20), Theme.dp(this, 28), Theme.dp(this, 20), Theme.dp(this, 28));
            okBox.addView(Theme.text(this, "All systems healthy", 17f, Theme.OK, true));
            okBox.addView(Theme.text(this, s.online + " of " + s.total + " devices reporting normally.", 13f, Theme.MUTED, false));
            contentHost.addView(okBox);
            return;
        }

        if (!v.failedSources.isEmpty()) {
            LinearLayout fbox = new LinearLayout(this);
            fbox.setOrientation(LinearLayout.VERTICAL);
            fbox.setBackground(Theme.card(this, 0x20F2545B, Theme.CRIT, 12));
            fbox.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
            fbox.addView(Theme.text(this, "Failing integrations", 13f, Theme.CRIT, true));
            for (String fs : v.failedSources) fbox.addView(Theme.text(this, "• " + fs, 12f, Theme.TEXT, false));
            LinearLayout.LayoutParams flp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            flp.bottomMargin = Theme.dp(this, 10);
            contentHost.addView(fbox, flp);
        }

        for (final Models.ProblemItem p : probs) {
            int col = Theme.statusColor(p.status);
            LinearLayout card = new LinearLayout(this);
            card.setOrientation(LinearLayout.VERTICAL);
            card.setBackground(Theme.clickableCard(this, Theme.SURFACE, Theme.SURFACE_ALT, col, 12));
            card.setPadding(Theme.dp(this, 13), Theme.dp(this, 11), Theme.dp(this, 13), Theme.dp(this, 11));
            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);
            TextView nm = Theme.text(this, p.name, 15f, Theme.TEXT, true);
            nm.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            top.addView(nm);
            top.addView(Theme.badge(this, Theme.statusLabel(p.status), col));
            card.addView(top);
            TextView txt = Theme.text(this, p.text, 13f, Theme.MUTED, false);
            txt.setPadding(0, Theme.dp(this, 5), 0, 0);
            card.addView(txt);
            card.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View vw) { openDevice(p.deviceId, p.name); } });
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = Theme.dp(this, 8);
            contentHost.addView(card, lp);
        }
    }

    // ---- Tab 5: Settings & Links --------------------------------------------

    private void renderSettingsTab() {
        // Connection card
        LinearLayout conn = settingsCard("Connection");
        addSettingRow(conn, "Server", Prefs.server(this));
        addSettingRow(conn, "Stream", sseNote);
        addSettingRow(conn, "Role", latestView != null ? latestView.role : Prefs.role(this));
        if (latestView != null && !latestView.at.isEmpty()) addSettingRow(conn, "Last update", Theme.formatAgo(latestView.at));
        addSettingRow(conn, "App version", "v" + Updater.versionName(this) + " (" + Updater.versionCode(this) + ")");

        // Temperature unit toggle
        LinearLayout unitCard = settingsCard("Display");
        final String curU = Prefs.tempUnitOverride(this);
        String label = curU.isEmpty() ? "Server default" : ("°" + curU);
        TextView unitBtn = Theme.button(this, "Temperature unit: " + label, false);
        unitBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                String next = curU.isEmpty() ? "C" : ("C".equals(curU) ? "F" : "");
                Prefs.setTempUnitOverride(MainActivity.this, next);
                renderActiveTab();
            }
        });
        unitCard.addView(unitBtn, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Quick Links from RackLume server
        if (latestView != null && !latestView.links.isEmpty()) {
            LinearLayout lkCard = settingsCard("Quick links");
            for (final Models.Link l : latestView.links) {
                TextView row = Theme.text(this, l.label + "  ↗", 14f, Theme.TEAL, true);
                row.setBackground(Theme.clickableCard(this, Theme.SURFACE_ALT, 0xFF252D3A, Theme.BORDER, 8));
                row.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
                row.setOnClickListener(new View.OnClickListener() {
                    @Override public void onClick(View v) {
                        try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(l.url))); } catch (Exception ignored) {}
                    }
                });
                LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                lp.bottomMargin = Theme.dp(this, 6);
                lkCard.addView(row, lp);
            }
        }

        // Actions
        LinearLayout act = settingsCard("Actions");
        TextView webAdmin = Theme.button(this, "Open RackLume Admin", true);
        webAdmin.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                startActivity(new Intent(MainActivity.this, WebAdminActivity.class));
            }
        });
        addActionButton(act, webAdmin);

        TextView upd = Theme.button(this, "Check for updates", false);
        upd.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { Updater.check(MainActivity.this, Prefs.server(MainActivity.this), false); }
        });
        addActionButton(act, upd);

        TextView chg = Theme.button(this, "Change server", false);
        chg.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { showSetup(null, null); }
        });
        addActionButton(act, chg);

        TextView signOut = Theme.button(this, "Sign out", false);
        signOut.setTextColor(Theme.CRIT);
        signOut.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                final String base = Prefs.server(MainActivity.this);
                final String cookie = Prefs.sessionCookie(MainActivity.this);
                Prefs.clearSession(MainActivity.this);
                new Thread(new Runnable() { @Override public void run() { ApiClient.logout(base, cookie); } }).start();
                showSetup(base, null);
            }
        });
        addActionButton(act, signOut);
    }

    private LinearLayout settingsCard(String title) {
        TextView hdr = Theme.text(this, title.toUpperCase(Locale.US), 11f, Theme.MUTED, true);
        hdr.setLetterSpacing(0.08f);
        LinearLayout.LayoutParams hlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        hlp.topMargin = Theme.dp(this, 10);
        hlp.bottomMargin = Theme.dp(this, 6);
        contentHost.addView(hdr, hlp);

        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 12));
        box.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
        contentHost.addView(box, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        return box;
    }

    private void addSettingRow(LinearLayout parent, String k, String v) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setPadding(0, Theme.dp(this, 4), 0, Theme.dp(this, 4));
        TextView kl = Theme.text(this, k, 13f, Theme.MUTED, false);
        kl.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView vl = Theme.mono(this, v == null ? "—" : v, 13f, Theme.TEXT, false);
        row.addView(kl);
        row.addView(vl);
        parent.addView(row);
    }

    private void addActionButton(LinearLayout parent, TextView btn) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = Theme.dp(this, 8);
        parent.addView(btn, lp);
    }
}
