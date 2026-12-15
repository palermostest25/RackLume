// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;

/**
 * Keeps a screen-on listener alive so the wall comes back when the TV wakes
 * from sleep (power or OK on the remote, as the TV allows), and opens it
 * after boot. Android only lets it bring the
 * activity forward when "Display over other apps" is allowed.
 */
public class WakeService extends Service {
    private static final String CHANNEL = "wake";
    private static final String EXTRA_LAUNCH = "launch";
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final Runnable launchTask = new Runnable() {
        @Override public void run() { launch(); }
    };
    private BroadcastReceiver screenOn;

    static void start(Context c, boolean launch) {
        Intent i = new Intent(c, WakeService.class).putExtra(EXTRA_LAUNCH, launch);
        try {
            if (Build.VERSION.SDK_INT >= 26) c.startForegroundService(i);
            else c.startService(i);
        } catch (Exception ignored) {
            // Background start refused: the next app launch starts it.
        }
    }

    static void stop(Context c) { c.stopService(new Intent(c, WakeService.class)); }

    @Override public void onCreate() {
        super.onCreate();
        Notification.Builder nb;
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationManager nm = getSystemService(NotificationManager.class);
            nm.createNotificationChannel(new NotificationChannel(CHANNEL, "Open on wake", NotificationManager.IMPORTANCE_MIN));
            nb = new Notification.Builder(this, CHANNEL);
        } else {
            nb = legacyBuilder();
        }
        Notification n = nb.setSmallIcon(R.drawable.icon).setContentTitle("RackLume").setContentText("Shows the wall when the TV wakes").build();
        if (Build.VERSION.SDK_INT >= 34) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        else startForeground(1, n);

        screenOn = new BroadcastReceiver() {
            @Override public void onReceive(Context c, Intent i) {
                ui.removeCallbacks(launchTask);
                ui.postDelayed(launchTask, 1500);
            }
        };
        IntentFilter f = new IntentFilter(Intent.ACTION_SCREEN_ON);
        f.addAction(Intent.ACTION_DREAMING_STOPPED);
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(screenOn, f, Context.RECEIVER_NOT_EXPORTED);
        else registerReceiver(screenOn, f);
    }

    @SuppressWarnings("deprecation")
    private Notification.Builder legacyBuilder() {
        return new Notification.Builder(this).setPriority(Notification.PRIORITY_MIN);
    }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        if (!Prefs.autostart(this)) { stopSelf(); return START_NOT_STICKY; }
        if (i != null && i.getBooleanExtra(EXTRA_LAUNCH, false)) {
            ui.postDelayed(new Runnable() { @Override public void run() { launch(); } }, 4000);
        }
        return START_STICKY;
    }

    private void launch() {
        if (!Prefs.autostart(this) || Prefs.server(this) == null) return;
        try {
            startActivity(new Intent(this, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT));
        } catch (Exception ignored) {
            // Not allowed without the overlay permission; the user opens it from the launcher.
        }
    }

    @Override public void onDestroy() {
        if (screenOn != null) unregisterReceiver(screenOn);
        ui.removeCallbacksAndMessages(null);
        super.onDestroy();
    }

    @Override public IBinder onBind(Intent i) { return null; }
}
