// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.content.Context;
import android.content.SharedPreferences;

/** The few settings the TV app keeps. */
final class Prefs {
    private Prefs() {}

    private static SharedPreferences p(Context c) {
        return c.getSharedPreferences("racklume", Context.MODE_PRIVATE);
    }

    /** Base URL of the RackLume server, e.g. http://192.168.1.50:8080, or null. */
    static String server(Context c) { return p(c).getString("server", null); }

    static void setServer(Context c, String url) { p(c).edit().putString("server", url).apply(); }

    /** Bring the wall up when the TV boots or wakes. On by default. */
    static boolean autostart(Context c) { return p(c).getBoolean("autostart", true); }

    static void setAutostart(Context c, boolean on) { p(c).edit().putBoolean("autostart", on).apply(); }

    /** Hold the screen on while the wall is showing. Off: the TV sleeps on its own schedule. */
    static boolean keepScreenOn(Context c) { return p(c).getBoolean("keepOn", false); }

    static void setKeepScreenOn(Context c, boolean on) { p(c).edit().putBoolean("keepOn", on).apply(); }

    /** Version code the user chose to skip in the update prompt. */
    static int skippedVersion(Context c) { return p(c).getInt("skip", 0); }

    static void skipVersion(Context c, int v) { p(c).edit().putInt("skip", v).apply(); }

    /** Normalises what someone typed with a remote into a base URL. */
    static String normalise(String in) {
        if (in == null) return null;
        String s = in.trim();
        if (s.isEmpty()) return null;
        if (!s.startsWith("http://") && !s.startsWith("https://")) s = "http://" + s;
        while (s.endsWith("/")) s = s.substring(0, s.length() - 1);
        return s;
    }
}
