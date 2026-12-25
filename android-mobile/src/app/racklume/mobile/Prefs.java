// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.content.Context;
import android.content.SharedPreferences;

/** Persistent settings and session cookie storage for RackLume Mobile. */
final class Prefs {
    private static final String FILE = "racklume_mobile";
    private static final String KEY_SERVER = "server";
    private static final String KEY_COOKIE = "session_cookie";
    private static final String KEY_ROLE = "role";
    private static final String KEY_BOARD = "board";
    private static final String KEY_TEMP_UNIT = "temp_unit";
    private static final String KEY_SKIPPED_VER = "skipped_ver";

    private Prefs() {}

    private static SharedPreferences sp(Context c) {
        return c.getSharedPreferences(FILE, Context.MODE_PRIVATE);
    }

    static String server(Context c) { return sp(c).getString(KEY_SERVER, null); }

    static void setServer(Context c, String url) {
        if (url == null) {
            sp(c).edit().remove(KEY_SERVER).remove(KEY_COOKIE).remove(KEY_ROLE).remove(KEY_BOARD).apply();
            return;
        }
        String u = normalizeUrl(url);
        sp(c).edit().putString(KEY_SERVER, u).apply();
    }

    static String normalizeUrl(String raw) {
        String u = raw == null ? "" : raw.trim();
        while (u.endsWith("/")) u = u.substring(0, u.length() - 1);
        if (!u.isEmpty() && !u.startsWith("http://") && !u.startsWith("https://")) {
            u = "http://" + u;
        }
        return u;
    }

    static String sessionCookie(Context c) { return sp(c).getString(KEY_COOKIE, null); }

    static void setSession(Context c, String cookie, String role) {
        SharedPreferences.Editor e = sp(c).edit();
        if (cookie == null || cookie.isEmpty()) e.remove(KEY_COOKIE);
        else e.putString(KEY_COOKIE, cookie);
        if (role == null || role.isEmpty()) e.remove(KEY_ROLE);
        else e.putString(KEY_ROLE, role);
        e.apply();
    }

    static void clearSession(Context c) {
        sp(c).edit().remove(KEY_COOKIE).remove(KEY_ROLE).apply();
    }

    static String role(Context c) { return sp(c).getString(KEY_ROLE, ""); }

    static String board(Context c) { return sp(c).getString(KEY_BOARD, ""); }

    static void setBoard(Context c, String id) {
        sp(c).edit().putString(KEY_BOARD, id == null ? "" : id).apply();
    }

    /** "", "C", or "F" (empty = follow server setting). */
    static String tempUnitOverride(Context c) { return sp(c).getString(KEY_TEMP_UNIT, ""); }

    static void setTempUnitOverride(Context c, String u) {
        sp(c).edit().putString(KEY_TEMP_UNIT, u == null ? "" : u).apply();
    }

    static int skippedVersion(Context c) { return sp(c).getInt(KEY_SKIPPED_VER, 0); }

    static void skipVersion(Context c, int code) { sp(c).edit().putInt(KEY_SKIPPED_VER, code).apply(); }
}
