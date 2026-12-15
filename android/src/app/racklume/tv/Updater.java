// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageInfo;
import android.content.pm.PackageInstaller;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;
import android.widget.Toast;

import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.security.MessageDigest;

/**
 * Self-update from the RackLume server the TV already talks to: the server
 * publishes the APK at /tv/racklume-tv.apk and its metadata at
 * /api/tv/latest. Android always asks the user to confirm the install.
 */
final class Updater {
    private Updater() {}

    static int versionCode(Context c) {
        try {
            PackageInfo p = c.getPackageManager().getPackageInfo(c.getPackageName(), 0);
            return Build.VERSION.SDK_INT >= 28 ? (int) p.getLongVersionCode() : versionCodeOld(p);
        } catch (Exception e) {
            return 0;
        }
    }

    @SuppressWarnings("deprecation")
    private static int versionCodeOld(PackageInfo p) { return p.versionCode; }

    static String versionName(Context c) {
        try {
            String v = c.getPackageManager().getPackageInfo(c.getPackageName(), 0).versionName;
            return v == null ? "?" : v;
        } catch (Exception e) {
            return "?";
        }
    }

    /** Asks the server for a newer build; quiet checks say nothing when up to date. */
    static void check(final Activity a, final String base, final boolean quiet) {
        if (base == null) return;
        new Thread(new Runnable() {
            @Override public void run() {
                String body = null;
                HttpURLConnection h = null;
                try {
                    h = (HttpURLConnection) new URL(base + "/api/tv/latest").openConnection();
                    h.setConnectTimeout(5000);
                    h.setReadTimeout(5000);
                    if (h.getResponseCode() == 200) body = Discovery.read(h.getInputStream(), 8192);
                } catch (Exception ignored) {
                } finally {
                    if (h != null) h.disconnect();
                }
                final String json = body;
                a.runOnUiThread(new Runnable() {
                    @Override public void run() { offer(a, base, json, quiet); }
                });
            }
        }, "update-check").start();
    }

    private static void offer(final Activity a, final String base, String json, boolean quiet) {
        if (a.isFinishing()) return;
        if (json == null) {
            if (!quiet) Toast.makeText(a, "The server has no TV app published.", Toast.LENGTH_LONG).show();
            return;
        }
        String code = Discovery.field(json, "versionCode");
        final int latest = code == null ? 0 : (int) Double.parseDouble(code);
        String name = Discovery.field(json, "versionName");
        final String sha = Discovery.field(json, "sha256");
        if (latest <= versionCode(a) || (quiet && latest == Prefs.skippedVersion(a))) {
            if (!quiet) Toast.makeText(a, "RackLume is up to date (v" + versionName(a) + ").", Toast.LENGTH_LONG).show();
            return;
        }
        new AlertDialog.Builder(a, android.R.style.Theme_DeviceDefault_Dialog_Alert)
                .setTitle("Update available")
                .setMessage("RackLume " + (name == null ? "" : "v" + name + " ") + "is available from your server (you have v" + versionName(a) + ").")
                .setPositiveButton("Install", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int w) { install(a, base, sha); }
                })
                .setNeutralButton("Skip this version", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int w) { Prefs.skipVersion(a, latest); }
                })
                .setNegativeButton("Later", null)
                .show();
    }

    static void install(final Activity a, final String base, final String sha) {
        if (Build.VERSION.SDK_INT >= 26 && !a.getPackageManager().canRequestPackageInstalls()) {
            Toast.makeText(a, "Allow RackLume to install apps, then choose Install again.", Toast.LENGTH_LONG).show();
            try {
                a.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + a.getPackageName())));
            } catch (Exception ignored) { }
            return;
        }
        Toast.makeText(a, "Downloading the update…", Toast.LENGTH_SHORT).show();
        new Thread(new Runnable() {
            @Override public void run() {
                String err = null;
                PackageInstaller pi = a.getPackageManager().getPackageInstaller();
                PackageInstaller.Session s = null;
                HttpURLConnection h = null;
                try {
                    PackageInstaller.SessionParams p = new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
                    p.setAppPackageName(a.getPackageName());
                    int id = pi.createSession(p);
                    s = pi.openSession(id);
                    h = (HttpURLConnection) new URL(base + "/tv/racklume-tv.apk").openConnection();
                    h.setConnectTimeout(10000);
                    h.setReadTimeout(30000);
                    if (h.getResponseCode() != 200) throw new Exception("HTTP " + h.getResponseCode());
                    MessageDigest md = MessageDigest.getInstance("SHA-256");
                    InputStream in = h.getInputStream();
                    OutputStream out = s.openWrite("racklume-tv.apk", 0, h.getContentLength());
                    byte[] buf = new byte[65536];
                    int n;
                    while ((n = in.read(buf)) > 0) { out.write(buf, 0, n); md.update(buf, 0, n); }
                    s.fsync(out);
                    out.close();
                    in.close();
                    if (sha != null && !sha.isEmpty() && !sha.equalsIgnoreCase(hex(md.digest()))) throw new Exception("checksum mismatch");
                    Intent i = new Intent(a, Result.class);
                    int flags = PendingIntent.FLAG_UPDATE_CURRENT | (Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0);
                    s.commit(PendingIntent.getBroadcast(a, id, i, flags).getIntentSender());
                    s.close();
                    s = null;
                } catch (Exception e) {
                    err = e.getMessage();
                } finally {
                    if (h != null) h.disconnect();
                    if (s != null) s.abandon();
                }
                if (err != null) {
                    final String msg = "Update failed: " + err;
                    a.runOnUiThread(new Runnable() {
                        @Override public void run() { Toast.makeText(a, msg, Toast.LENGTH_LONG).show(); }
                    });
                }
            }
        }, "update").start();
    }

    private static String hex(byte[] b) {
        StringBuilder sb = new StringBuilder();
        for (byte x : b) sb.append(String.format("%02x", x));
        return sb.toString();
    }

    /** Receives the installer's answer; shows the system confirmation screen. */
    public static final class Result extends BroadcastReceiver {
        @Override public void onReceive(Context c, Intent i) {
            int st = i.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE);
            if (st == PackageInstaller.STATUS_PENDING_USER_ACTION) {
                Intent confirm = i.getParcelableExtra(Intent.EXTRA_INTENT);
                if (confirm != null) {
                    confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                    c.startActivity(confirm);
                }
            } else if (st != PackageInstaller.STATUS_SUCCESS) {
                String m = i.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE);
                Toast.makeText(c, "Update not installed" + (m == null ? "" : ": " + m), Toast.LENGTH_LONG).show();
            }
        }
    }
}
