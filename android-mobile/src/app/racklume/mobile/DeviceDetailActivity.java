// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.HashSet;
import java.util.List;
import org.json.JSONObject;

import java.util.Locale;
import java.util.Set;

/** Full native device inspector: 24–48h multi-sensor temp line graphs, history sparklines, sensors, disks, volumes, containers, checks, facts. */
public final class DeviceDetailActivity extends Activity {
    private final Handler main = new Handler(Looper.getMainLooper());
    private LinearLayout body;
    private TextView titleView;
    private String deviceId;
    private String tempUnit = "C";
    private int selectedHours = 24;
    private boolean showAllSensors = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        deviceId = getIntent().getStringExtra("deviceId");
        String initialName = getIntent().getStringExtra("deviceName");
        String tu = getIntent().getStringExtra("tempUnit");
        if (tu != null && !tu.isEmpty()) tempUnit = tu;

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(Theme.BG);

        LinearLayout bar = new LinearLayout(this);
        bar.setOrientation(LinearLayout.HORIZONTAL);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        bar.setBackgroundColor(Theme.SURFACE);
        bar.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));

        TextView back = Theme.text(this, "← Back", 15f, Theme.TEAL, true);
        back.setPadding(Theme.dp(this, 4), Theme.dp(this, 6), Theme.dp(this, 12), Theme.dp(this, 6));
        back.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { finish(); } });

        titleView = Theme.text(this, initialName == null ? "Device" : initialName, 17f, Theme.TEXT, true);
        titleView.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView refresh = Theme.text(this, "↻", 18f, Theme.TEAL, true);
        refresh.setPadding(Theme.dp(this, 10), Theme.dp(this, 4), Theme.dp(this, 6), Theme.dp(this, 4));
        refresh.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { load(); } });

        bar.addView(back);
        bar.addView(titleView);
        bar.addView(refresh);
        root.addView(bar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        int p = Theme.dp(this, 14);
        body.setPadding(p, p, p, Theme.dp(this, 28));
        scroll.addView(body, new ScrollView.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        root.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        setContentView(root);

        load();
    }

    private void load() {
        body.removeAllViews();
        body.addView(Theme.text(this, "Loading device telemetry…", 14f, Theme.MUTED, false));
        final String base = Prefs.server(this);
        final String cookie = Prefs.sessionCookie(this);
        if (base == null || deviceId == null) { finish(); return; }
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    final Models.DeviceDetail dd = ApiClient.fetchDevice(base, cookie, deviceId, selectedHours);
                    main.post(new Runnable() {
                        @Override public void run() { render(dd); }
                    });
                } catch (final Exception e) {
                    main.post(new Runnable() {
                        @Override public void run() {
                            body.removeAllViews();
                            body.addView(Theme.text(DeviceDetailActivity.this, "Error: " + e.getMessage(), 14f, Theme.CRIT, false));
                        }
                    });
                }
            }
        }).start();
    }

    private LinearLayout section(String title) {
        TextView hdr = Theme.text(this, title.toUpperCase(Locale.US), 11f, Theme.MUTED, true);
        hdr.setLetterSpacing(0.08f);
        LinearLayout.LayoutParams hlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        hlp.topMargin = Theme.dp(this, 14);
        hlp.bottomMargin = Theme.dp(this, 6);
        body.addView(hdr, hlp);

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackground(Theme.card(this, Theme.SURFACE, Theme.BORDER, 12));
        card.setPadding(Theme.dp(this, 12), Theme.dp(this, 10), Theme.dp(this, 12), Theme.dp(this, 10));
        body.addView(card, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        return card;
    }

    private void addRow(LinearLayout parent, String left, String right, int rightColor) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(0, Theme.dp(this, 4), 0, Theme.dp(this, 4));
        TextView l = Theme.text(this, left, 13f, Theme.TEXT, false);
        l.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView r = Theme.mono(this, right, 13f, rightColor, true);
        r.setGravity(Gravity.END);
        row.addView(l);
        row.addView(r);
        parent.addView(row);
    }

    private void renderCooler(final Models.Device d, boolean canControl) {
        final Models.Cooler c = d.cooler;
        LinearLayout sec = section("Cooler");
        sec.addView(Theme.text(this, c.line(), 20f, c.color(), true));
        if (c.reason != null) {
            TextView why = Theme.text(this, c.reason, 13f, Theme.MUTED, false);
            why.setPadding(0, Theme.dp(this, 3), 0, 0);
            sec.addView(why);
        }
        if (canControl) {
            final LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setPadding(0, Theme.dp(this, 12), 0, Theme.dp(this, 8));
            String[][] cmds = {{"on", "On"}, {"off", "Off"}, {"auto", "Automatic"}};
            for (int i = 0; i < cmds.length; i++) {
                final String cmd = cmds[i][0];
                final TextView b = Theme.button(this, cmds[i][1], cmd.equals(c.mode));
                b.setGravity(Gravity.CENTER);
                b.setSelected(cmd.equals(c.mode));
                b.setMinHeight(Theme.dp(this, 48));
                b.setOnClickListener(new View.OnClickListener() {
                    @Override public void onClick(View v) {
                        for (int j = 0; j < row.getChildCount(); j++) row.getChildAt(j).setEnabled(false);
                        row.setAlpha(0.6f);
                        b.setText("Switching…");
                        sendCooler(cmd, 0);
                    }
                });
                LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
                if (i > 0) lp.leftMargin = Theme.dp(this, 8);
                row.addView(b, lp);
            }
            sec.addView(row);
            if (c.canTimer) {
                TextView timer = Theme.button(this, "Turn on for…", false);
                timer.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { pickRunTime(); } });
                sec.addView(timer, spaced());
            }
            if (c.canConfigure) {
                TextView settings = Theme.button(this, "Automatic settings", false);
                settings.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { editCoolerRule(c); } });
                sec.addView(settings, spaced());
            }
        } else {
            TextView note = Theme.text(this, c.canControl ? "Sign in as administrator to switch it." : "RackPilot is not accepting commands for it.", 12f, Theme.MUTED, false);
            note.setPadding(0, Theme.dp(this, 8), 0, Theme.dp(this, 6));
            sec.addView(note);
        }
        String auto = c.autoLine();
        if (auto != null) {
            TextView a = Theme.text(this, auto, 13f, Boolean.TRUE.equals(c.autoEnabled) && !c.autoBlocked ? Theme.TEAL : Theme.WARN, false);
            a.setPadding(0, Theme.dp(this, 4), 0, Theme.dp(this, 4));
            sec.addView(a);
        }
        addLeft(sec, "Turns off in", c.runUntil, "");
        addLeft(sec, "Stays on at least", c.minOnUntil, " more");
        addLeft(sec, "Automatic resumes in", c.autoPausedUntil, "");
        if (c.temperatureC != null) {
            addRow(sec, "Rack air", Theme.formatTemp(c.temperatureC, tempUnit) + (c.temperatureOld ? " (old)" : ""), c.temperatureOld ? Theme.MUTED : Theme.TEXT);
        }
        if (c.onAboveC != null) addRow(sec, "Turns on above", Models.Cooler.num(c.onAboveC) + " °C", Theme.TEXT);
        if (c.offAtOrBelowC != null) addRow(sec, "Turns off at or below", Models.Cooler.num(c.offAtOrBelowC) + " °C", Theme.TEXT);
        if (c.todayWh != null) addRow(sec, "Used today", String.format(Locale.US, "%.2f kWh", c.todayWh / 1000), Theme.TEXT);
        if (c.monthWh != null) addRow(sec, "Used this month", String.format(Locale.US, "%.1f kWh", c.monthWh / 1000), Theme.TEXT);
    }

    private void addLeft(LinearLayout sec, String label, String untilIso, String suffix) {
        if (untilIso == null) return;
        long s = (Theme.parseIsoMillis(untilIso) - System.currentTimeMillis()) / 1000;
        if (s > 0) addRow(sec, label, Theme.formatDuration(Math.max(60, s)) + suffix, Theme.TEAL);
    }

    private LinearLayout.LayoutParams spaced() {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = Theme.dp(this, 8);
        return lp;
    }

    private void pickRunTime() {
        final int[] hours = {1, 2, 4, 8, 12, 24};
        String[] labels = new String[hours.length];
        java.text.DateFormat tf = android.text.format.DateFormat.getTimeFormat(this);
        for (int i = 0; i < hours.length; i++) {
            labels[i] = hours[i] + (hours[i] == 1 ? " hour" : " hours") + "  (until " + tf.format(new java.util.Date(System.currentTimeMillis() + hours[i] * 3600000L)) + ")";
        }
        new android.app.AlertDialog.Builder(this).setTitle("Turn on for")
                .setItems(labels, new android.content.DialogInterface.OnClickListener() {
                    @Override public void onClick(android.content.DialogInterface dlg, int which) { sendCooler("on", hours[which] * 3600); }
                })
                .setNegativeButton(android.R.string.cancel, null).show();
    }

    private android.widget.EditText numberField(LinearLayout form, String label, double value) {
        TextView l = new TextView(this);
        l.setText(label);
        l.setPadding(0, Theme.dp(this, 12), 0, 0);
        final android.widget.EditText e = new android.widget.EditText(this);
        e.setInputType(android.text.InputType.TYPE_CLASS_NUMBER | android.text.InputType.TYPE_NUMBER_FLAG_DECIMAL);
        e.setText(Models.Cooler.num(value));
        e.setContentDescription(label);
        form.addView(l);
        form.addView(e);
        return e;
    }

    private void editCoolerRule(Models.Cooler c) {
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        int p = Theme.dp(this, 22);
        form.setPadding(p, Theme.dp(this, 10), p, 0);
        final android.widget.Switch auto = new android.widget.Switch(this);
        auto.setText("Turn on automatically when the rack is hot");
        auto.setChecked(Boolean.TRUE.equals(c.autoEnabled));
        form.addView(auto);
        final android.widget.EditText on = numberField(form, "Turn on above (°C)", c.onAboveC == null ? 32 : c.onAboveC);
        final android.widget.EditText off = numberField(form, "Turn off at or below (°C)", c.offAtOrBelowC == null ? 30 : c.offAtOrBelowC);
        final android.widget.EditText hrs = numberField(form, "Run for at least (hours)", Math.round(c.minOnSec / 360.0) / 10.0);
        ScrollView scroll = new ScrollView(this);
        scroll.addView(form);
        final android.app.AlertDialog dlg = new android.app.AlertDialog.Builder(this).setTitle("Automatic settings").setView(scroll)
                .setPositiveButton("Save", null).setNegativeButton(android.R.string.cancel, null).create();
        dlg.show();
        // Set here so a wrong value keeps the dialog open.
        dlg.getButton(android.app.AlertDialog.BUTTON_POSITIVE).setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                try {
                    double a = Double.parseDouble(on.getText().toString()), b = Double.parseDouble(off.getText().toString()), h = Double.parseDouble(hrs.getText().toString());
                    if (b >= a) { off.setError("Must be below the turn-on temperature"); return; }
                    if (h > 24) { hrs.setError("24 hours at most"); return; }
                    final JSONObject rule = new JSONObject().put("onAboveC", a).put("offAtOrBelowC", b)
                            .put("minOnSec", Math.round(h * 3600)).put("autoEnabled", auto.isChecked());
                    dlg.dismiss();
                    runCooler("Settings not saved", new CoolerCall() {
                        @Override public void run(String base, String cookie) throws Exception { ApiClient.coolerRule(base, cookie, deviceId, rule); }
                    });
                } catch (NumberFormatException | org.json.JSONException e) {
                    android.widget.Toast.makeText(DeviceDetailActivity.this, "Enter a number in every field", android.widget.Toast.LENGTH_LONG).show();
                }
            }
        });
    }

    private interface CoolerCall { void run(String base, String cookie) throws Exception; }

    private void sendCooler(final String command, final int runSec) {
        runCooler("Cooler not switched", new CoolerCall() {
            @Override public void run(String base, String cookie) throws Exception { ApiClient.coolerCommand(base, cookie, deviceId, command, runSec); }
        });
    }

    private void runCooler(final String failTitle, final CoolerCall call) {
        final String base = Prefs.server(this);
        final String cookie = Prefs.sessionCookie(this);
        new Thread(new Runnable() {
            @Override public void run() {
                String err = null;
                try {
                    call.run(base, cookie);
                } catch (Exception e) {
                    err = e.getMessage() == null ? "No answer from RackLume" : e.getMessage();
                }
                final String msg = err;
                main.post(new Runnable() {
                    @Override public void run() {
                        if (isFinishing() || isDestroyed()) return;
                        if (msg != null) {
                            new android.app.AlertDialog.Builder(DeviceDetailActivity.this)
                                    .setTitle(failTitle).setMessage(msg)
                                    .setPositiveButton(android.R.string.ok, null).show();
                        }
                        load();
                    }
                });
            }
        }).start();
    }

    private void render(Models.DeviceDetail dd) {
        body.removeAllViews();
        if (dd.device == null) return;
        final Models.Device d = dd.device;
        titleView.setText(d.name);

        // Hero card
        LinearLayout hero = new LinearLayout(this);
        hero.setOrientation(LinearLayout.VERTICAL);
        hero.setBackground(Theme.card(this, Theme.SURFACE, Theme.statusColor(d.status), 12));
        hero.setPadding(Theme.dp(this, 14), Theme.dp(this, 12), Theme.dp(this, 14), Theme.dp(this, 12));

        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setGravity(Gravity.CENTER_VERTICAL);
        TextView name = Theme.text(this, d.name, 19f, Theme.TEXT, true);
        name.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        top.addView(name);
        top.addView(Theme.badge(this, Theme.statusLabel(d.status), Theme.statusColor(d.status)));
        hero.addView(top);

        StringBuilder meta = new StringBuilder(Theme.kindLabel(d.kind));
        if (d.subtitle != null) meta.append(" · ").append(d.subtitle);
        if (d.uptimeSec != null && d.uptimeSec > 0) meta.append(" · up ").append(Theme.formatDuration(d.uptimeSec));
        String ago = Theme.formatAgo(d.lastSeen);
        if (!ago.isEmpty()) meta.append(" · ").append(ago);
        TextView metaTv = Theme.text(this, meta.toString(), 12f, Theme.MUTED, false);
        metaTv.setPadding(0, Theme.dp(this, 4), 0, 0);
        hero.addView(metaTv);

        if (d.cpu != null) {
            addMetricBar(hero, "CPU" + (d.cpuCount != null ? " (" + d.cpuCount + " cores)" : ""),
                    String.format(Locale.US, "%.1f%%", d.cpu), d.cpu, Theme.usageColor(d.cpu));
        }
        if (d.memory != null && d.memory.total > 0) {
            double pct = d.memory.pct();
            addMetricBar(hero, "Memory",
                    Theme.formatBytes(d.memory.used) + " / " + Theme.formatBytes(d.memory.total) + String.format(Locale.US, " (%.0f%%)", pct),
                    pct, Theme.usageColor(pct));
        }
        if (dd.link != null && !dd.link.isEmpty()) {
            TextView open = Theme.text(this, "Open management UI ↗", 13f, Theme.TEAL, true);
            open.setPadding(0, Theme.dp(this, 10), 0, 0);
            open.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(dd.link))); } catch (Exception ignored) {}
                }
            });
            hero.addView(open);
        }
        body.addView(hero);

        // Active reasons
        if (!d.reasons.isEmpty()) {
            LinearLayout sec = section("Status reasons");
            for (Models.Reason r : d.reasons) {
                int c = "critical".equals(r.severity) ? Theme.CRIT : ("warning".equals(r.severity) ? Theme.WARN : Theme.MUTED);
                TextView tv = Theme.text(this, "• " + r.text, 13f, c, false);
                tv.setPadding(0, Theme.dp(this, 3), 0, Theme.dp(this, 3));
                sec.addView(tv);
            }
        }

        if (d.cooler != null) renderCooler(d, dd.canControl);

        // UPS details
        if (d.ups != null) {
            LinearLayout sec = section("UPS");
            addRow(sec, "State", d.ups.statusText.isEmpty() ? (d.ups.onBattery ? "On Battery" : "Online") : d.ups.statusText,
                    d.ups.onBattery ? Theme.WARN : Theme.OK);
            if (d.ups.charge != null) addRow(sec, "Battery charge", String.format(Locale.US, "%.0f%%", d.ups.charge),
                    d.ups.charge < 40 ? Theme.CRIT : Theme.OK);
            if (d.ups.loadPercent != null) addRow(sec, "Load", String.format(Locale.US, "%.0f%%", d.ups.loadPercent), Theme.TEXT);
            if (d.ups.runtimeSec != null) addRow(sec, "Runtime", Theme.formatDuration(Math.round(d.ups.runtimeSec)), Theme.TEAL);
            if (d.ups.inputV != null) addRow(sec, "Input voltage", String.format(Locale.US, "%.1f V", d.ups.inputV), Theme.TEXT);
            if (d.ups.outputV != null) addRow(sec, "Output voltage", String.format(Locale.US, "%.1f V", d.ups.outputV), Theme.TEXT);
        }

        // Multi-sensor temperature line graph (24-48h configurable)
        if (!dd.tempSeries.isEmpty()) {
            renderTempLines(dd);
        }

        // History sparklines
        renderHistory(dd.history, dd.hours);

        // Temperatures, Fans, Power, Other sensors
        if (!d.temps.isEmpty()) {
            LinearLayout sec = section("Temperatures");
            for (Models.Sensor s : d.temps) {
                String val = (s.valid && s.value != null) ? Theme.formatTemp(s.value, tempUnit) : "—";
                int col = (s.valid && s.value != null) ? Theme.tempColor(s.value, s.warn, s.crit, s.status) : Theme.MUTED;
                addRow(sec, s.label + (s.hidden ? " (hidden)" : ""), val, col);
            }
        }
        if (!d.fans.isEmpty() || !d.power.isEmpty() || !d.other.isEmpty()) {
            LinearLayout sec = section("Hardware sensors");
            for (Models.Sensor s : d.fans) addSensorRow(sec, s);
            for (Models.Sensor s : d.power) addSensorRow(sec, s);
            for (Models.Sensor s : d.other) addSensorRow(sec, s);
        }

        // Volumes
        if (!d.volumes.isEmpty()) {
            LinearLayout sec = section("Storage volumes");
            for (Models.Volume v : d.volumes) {
                String right = v.health != null ? v.health : Theme.statusLabel(v.status);
                if (v.usage != null && v.usage.total > 0) {
                    double pct = v.usage.pct();
                    addMetricBar(sec, v.name + (v.health != null ? " (" + v.health + ")" : ""),
                            Theme.formatBytes(v.usage.used) + " / " + Theme.formatBytes(v.usage.total) + String.format(Locale.US, " · %.0f%%", pct),
                            pct, Theme.usageColor(pct));
                } else {
                    addRow(sec, v.name, right, Theme.statusColor(v.status));
                }
            }
        }

        // Physical disks
        if (!d.disks.isEmpty()) {
            LinearLayout sec = section("Physical disks (" + d.disks.size() + ")");
            for (Models.Disk dk : d.disks) {
                String lbl = dk.device + (dk.model != null ? " · " + dk.model : "");
                StringBuilder r = new StringBuilder();
                if (dk.temperature != null) r.append(Theme.formatTemp(dk.temperature, tempUnit));
                if (dk.health != null) {
                    if (r.length() > 0) r.append(" · ");
                    r.append(dk.health);
                }
                if (r.length() == 0) r.append(Theme.statusLabel(dk.status));
                int col = dk.temperature != null ? Theme.tempColor(dk.temperature, 45.0, 55.0, dk.status) : Theme.statusColor(dk.status);
                addRow(sec, lbl, r.toString(), col);
            }
        }

        // Network
        if (d.network != null) {
            LinearLayout sec = section("Network");
            if (d.network.wan != null) addRow(sec, "WAN", d.network.wan + (d.network.wanIp != null ? " (" + d.network.wanIp + ")" : ""), Theme.OK);
            if (d.network.isp != null) addRow(sec, "ISP", d.network.isp, Theme.TEXT);
            if (d.network.latencyMs != null) addRow(sec, "Latency", String.format(Locale.US, "%.1f ms", d.network.latencyMs), Theme.TEAL);
            if (d.network.inBps != null) addRow(sec, "Download", Theme.formatBitsPerSec(d.network.inBps), Theme.TEAL);
            if (d.network.outBps != null) addRow(sec, "Upload", Theme.formatBitsPerSec(d.network.outBps), Theme.BLUE);
            if (d.network.clients != null) addRow(sec, "Clients", String.valueOf(d.network.clients), Theme.TEXT);
            if (d.network.portsTotal > 0) addRow(sec, "Ports up", d.network.portsUp + " / " + d.network.portsTotal, Theme.TEXT);
            if (d.network.poeW != null) addRow(sec, "PoE power", String.format(Locale.US, "%.1f W", d.network.poeW), Theme.WARN);
        }

        // Guests & containers (full list)
        if (!d.guestList.isEmpty()) {
            LinearLayout sec = section("Containers & VMs (" + d.guestList.size() + ")");
            for (Models.Guest g : d.guestList) {
                LinearLayout row = new LinearLayout(this);
                row.setOrientation(LinearLayout.VERTICAL);
                row.setPadding(0, Theme.dp(this, 5), 0, Theme.dp(this, 5));

                LinearLayout topRow = new LinearLayout(this);
                topRow.setOrientation(LinearLayout.HORIZONTAL);
                topRow.setGravity(Gravity.CENTER_VERTICAL);
                TextView nm = Theme.text(this, g.name, 13f, Theme.TEXT, true);
                nm.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
                int sc = "running".equals(g.status) ? Theme.OK : ("unhealthy".equals(g.status) || "attention".equals(g.status) ? Theme.CRIT : Theme.MUTED);
                topRow.addView(nm);
                topRow.addView(Theme.badge(this, g.status, sc));
                row.addView(topRow);

                if (g.detail != null && !g.detail.isEmpty()) {
                    TextView det = Theme.text(this, g.detail, 12f, sc == Theme.CRIT ? Theme.WARN : Theme.MUTED, false);
                    det.setPadding(0, Theme.dp(this, 2), 0, 0);
                    row.addView(det);
                }
                sec.addView(row);
            }
        }

        // Checks
        if (!d.checks.isEmpty()) {
            LinearLayout sec = section("Service checks (" + d.checks.size() + ")");
            for (Models.Check ck : d.checks) {
                String lbl = (ck.group != null ? ck.group + " / " : "") + ck.name;
                String right = ck.latencyMs != null ? String.format(Locale.US, "%.0f ms", ck.latencyMs) : Theme.statusLabel(ck.status);
                if (ck.text != null && !"ok".equals(ck.status)) right = ck.text;
                addRow(sec, lbl, right, Theme.statusColor(ck.status));
            }
        }

        // Facts
        if (!d.facts.isEmpty()) {
            LinearLayout sec = section("Facts");
            for (Models.Fact f : d.facts) addRow(sec, f.label, f.value, Theme.TEXT);
        }

        // Sources
        if (!dd.sources.isEmpty()) {
            LinearLayout sec = section("Data sources");
            for (Models.SourceRef sr : dd.sources) {
                String lbl = sr.integration.isEmpty() ? sr.type : sr.integration;
                addRow(sec, lbl, Theme.formatAgo(sr.lastSeen), Theme.MUTED);
            }
        }
    }

    private void addSensorRow(LinearLayout parent, Models.Sensor s) {
        String val = (s.valid && s.value != null)
                ? String.format(Locale.US, "%.1f %s", s.value, s.unit).trim()
                : "—";
        addRow(parent, s.label, val, s.status != null ? Theme.statusColor(s.status) : Theme.TEXT);
    }

    private void addMetricBar(LinearLayout parent, String label, String valueText, double pct, int color) {
        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setPadding(0, Theme.dp(this, 8), 0, Theme.dp(this, 4));
        TextView l = Theme.text(this, label, 12f, Theme.MUTED, false);
        l.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView v = Theme.mono(this, valueText, 12f, Theme.TEXT, true);
        top.addView(l);
        top.addView(v);
        parent.addView(top);
        parent.addView(Theme.progressBar(this, pct, color));
    }

    private void renderTempLines(final Models.DeviceDetail dd) {
        final List<Models.TempSeries> filtered = new ArrayList<>();
        int hiddenCount = 0;
        for (Models.TempSeries s : dd.tempSeries) {
            if (s.hidden) hiddenCount++;
            if (showAllSensors || !s.hidden) filtered.add(s);
        }
        LinearLayout sec = section("Temperature graph (" + dd.hours + "h)");

        // Window chips + All sensors toggle
        LinearLayout ctrl = new LinearLayout(this);
        ctrl.setOrientation(LinearLayout.HORIZONTAL);
        ctrl.setPadding(0, 0, 0, Theme.dp(this, 8));
        int[] opts = {2, 6, 12, 24, 36, 48};
        for (final int h : opts) {
            if (h > Math.max(24, dd.retentionHours)) continue;
            boolean on = (selectedHours == h);
            TextView chip = Theme.text(this, h + "h", 12f, on ? 0xFF081012 : Theme.MUTED, true);
            chip.setBackground(Theme.card(this, on ? Theme.TEAL : Theme.SURFACE_ALT, on ? 0 : Theme.BORDER, 8));
            chip.setPadding(Theme.dp(this, 9), Theme.dp(this, 4), Theme.dp(this, 9), Theme.dp(this, 4));
            chip.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) { selectedHours = h; load(); }
            });
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.rightMargin = Theme.dp(this, 5);
            ctrl.addView(chip, lp);
        }
        if (hiddenCount > 0) {
            TextView allBtn = Theme.text(this, showAllSensors ? "Key only" : "All (+" + hiddenCount + ")", 11f, Theme.TEAL, true);
            allBtn.setPadding(Theme.dp(this, 8), Theme.dp(this, 4), Theme.dp(this, 6), Theme.dp(this, 4));
            allBtn.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) { showAllSensors = !showAllSensors; render(dd); }
            });
            ctrl.addView(allBtn);
        }
        sec.addView(ctrl);

        final TextView scrubTv = Theme.mono(this, "Drag across graph to inspect timestamps", 11f, Theme.MUTED, false);
        scrubTv.setPadding(0, 0, 0, Theme.dp(this, 4));
        sec.addView(scrubTv);

        long nowSec = System.currentTimeMillis() / 1000L;
        long fromSec = nowSec - (long) dd.hours * 3600L;
        final Set<String> hiddenKeys = new HashSet<>();
        final MultiLineChartView chart = new MultiLineChartView(this);
        chart.setData(filtered, fromSec, nowSec, tempUnit, true, hiddenKeys);
        chart.setScrubListener(new MultiLineChartView.ScrubListener() {
            @Override public void onScrub(Long unixSec) {
                if (unixSec == null) {
                    scrubTv.setText("Drag across graph to inspect timestamps");
                    scrubTv.setTextColor(Theme.MUTED);
                    return;
                }
                SimpleDateFormat fmt = new SimpleDateFormat("EEE HH:mm", Locale.US);
                StringBuilder sb = new StringBuilder(fmt.format(new Date(unixSec * 1000L)));
                int shown = 0;
                for (Models.TempSeries s : filtered) {
                    if (hiddenKeys.contains(s.key) || shown >= 4) continue;
                    double v = MultiLineChartView.nearestValue(s.points, unixSec);
                    if (!Double.isNaN(v)) {
                        sb.append(" · ").append(s.label).append(" ").append(Theme.formatTemp(v, tempUnit));
                        shown++;
                    }
                }
                scrubTv.setText(sb.toString());
                scrubTv.setTextColor(Theme.TEAL);
            }
        });
        sec.addView(chart, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, 190)));

        // Sensor legend rows
        for (int i = 0; i < filtered.size(); i++) {
            Models.TempSeries s = filtered.get(i);
            int col = MultiLineChartView.PALETTE[i % MultiLineChartView.PALETTE.length];
            String right = (s.current != null ? Theme.formatTemp(s.current, tempUnit) : "—")
                    + (s.min != null && s.max != null ? "  (" + Theme.formatTemp(s.min, tempUnit) + "–" + Theme.formatTemp(s.max, tempUnit) + ")" : "");
            addRow(sec, "■ " + s.label, right, col);
        }
    }

    private void renderHistory(List<Models.HistoryPoint> pts, int hours) {
        if (pts == null || pts.size() < 2) return;
        List<SparkCardSpec> specs = new ArrayList<>();
        addSeries(specs, pts, "Temperature", Theme.WARN, SparklineView.Domain.TEMP, true, 0);
        addSeries(specs, pts, "CPU", Theme.TEAL, SparklineView.Domain.PERCENT, false, 1);
        addSeries(specs, pts, "Memory", Theme.BLUE, SparklineView.Domain.PERCENT, false, 2);
        addSeries(specs, pts, "Hottest Drive", 0xFFF28B50, SparklineView.Domain.TEMP, true, 3);
        addSeries(specs, pts, "Power", Theme.WARN, SparklineView.Domain.ZERO_PINNED, false, 4);
        addSeries(specs, pts, "Network", Theme.TEAL, SparklineView.Domain.ZERO_PINNED, false, 5);
        addSeries(specs, pts, "Latency", Theme.BLUE, SparklineView.Domain.ZERO_PINNED, false, 6);
        addSeries(specs, pts, "UPS Load", Theme.WARN, SparklineView.Domain.PERCENT, false, 7);
        if (specs.isEmpty()) return;

        LinearLayout sec = section("Metrics history (" + hours + "h)");
        for (SparkCardSpec sp : specs) {
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setPadding(0, Theme.dp(this, 6), 0, Theme.dp(this, 2));
            TextView lbl = Theme.text(this, sp.title, 12f, Theme.MUTED, true);
            lbl.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            TextView cur = Theme.mono(this, sp.currentLabel, 12f, sp.color, true);
            row.addView(lbl);
            row.addView(cur);
            sec.addView(row);

            SparklineView sv = new SparklineView(this);
            sv.setSeries(sp.values, sp.color, sp.domain);
            LinearLayout.LayoutParams slp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Theme.dp(this, 56));
            slp.bottomMargin = Theme.dp(this, 6);
            sec.addView(sv, slp);
        }
    }

    private static final class SparkCardSpec {
        String title, currentLabel;
        double[] values;
        int color;
        SparklineView.Domain domain;
    }

    private void addSeries(List<SparkCardSpec> out, List<Models.HistoryPoint> pts, String title,
                           int color, SparklineView.Domain domain, boolean isTemp, int fieldIdx) {
        List<Double> vals = new ArrayList<>();
        for (Models.HistoryPoint p : pts) {
            Double v = null;
            switch (fieldIdx) {
                case 0: v = p.temp != null ? p.temp : p.ambient; break;
                case 1: v = p.cpu; break;
                case 2: v = p.mem; break;
                case 3: v = p.disk; break;
                case 4: v = p.powerW; break;
                case 5: v = p.netBps; break;
                case 6: v = p.latencyMs; break;
                case 7: v = p.load; break;
            }
            if (v != null) vals.add(v);
        }
        if (vals.size() < 2) return;
        double[] arr = new double[vals.size()];
        for (int i = 0; i < vals.size(); i++) arr[i] = vals.get(i);
        double last = arr[arr.length - 1];
        SparkCardSpec sp = new SparkCardSpec();
        sp.title = title;
        sp.values = arr;
        sp.color = color;
        sp.domain = domain;
        if (isTemp) sp.currentLabel = Theme.formatTemp(last, tempUnit);
        else if (fieldIdx == 4) sp.currentLabel = String.format(Locale.US, "%.0f W", last);
        else if (fieldIdx == 5) sp.currentLabel = Theme.formatBitsPerSec(last);
        else if (fieldIdx == 6) sp.currentLabel = String.format(Locale.US, "%.1f ms", last);
        else sp.currentLabel = String.format(Locale.US, "%.1f%%", last);
        out.add(sp);
    }
}
