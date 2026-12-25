// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.content.Context;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.StateListDrawable;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.TextView;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.TimeZone;

/** Instrument-panel palette, drawables, and formatting helpers matching RackLume. */
final class Theme {
    private Theme() {}

    static final int BG          = 0xFF0B0D10;
    static final int SURFACE     = 0xFF14181F;
    static final int SURFACE_ALT = 0xFF1B202A;
    static final int BORDER      = 0xFF28303D;
    static final int TEXT        = 0xFFE8EAED;
    static final int MUTED       = 0xFF949BA8;
    static final int DIM         = 0xFF666E7C;
    static final int TEAL        = 0xFF3FB8A8;
    static final int OK          = 0xFF4CC38A;
    static final int WARN        = 0xFFF0B429;
    static final int CRIT        = 0xFFF2545B;
    static final int STALE       = 0xFF7D8696;
    static final int BLUE        = 0xFF5FA8FF;

    static int dp(Context c, int v) {
        return Math.round(v * c.getResources().getDisplayMetrics().density);
    }

    static GradientDrawable card(Context c, int fill, int stroke, int radiusDp) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(fill);
        d.setCornerRadius(dp(c, radiusDp));
        if (stroke != 0) d.setStroke(dp(c, 1), stroke);
        return d;
    }

    static StateListDrawable clickableCard(Context c, int fill, int pressed, int stroke, int radiusDp) {
        StateListDrawable s = new StateListDrawable();
        s.addState(new int[]{android.R.attr.state_pressed}, card(c, pressed, stroke, radiusDp));
        s.addState(new int[]{}, card(c, fill, stroke, radiusDp));
        return s;
    }

    static TextView text(Context c, String s, float sp, int color, boolean bold) {
        TextView tv = new TextView(c);
        tv.setText(s);
        tv.setTextSize(sp);
        tv.setTextColor(color);
        if (bold) tv.setTypeface(Typeface.DEFAULT_BOLD);
        return tv;
    }

    static TextView mono(Context c, String s, float sp, int color, boolean bold) {
        TextView tv = text(c, s, sp, color, bold);
        tv.setTypeface(Typeface.MONOSPACE, bold ? Typeface.BOLD : Typeface.NORMAL);
        return tv;
    }

    static TextView badge(Context c, String label, int color) {
        TextView tv = text(c, label, 11f, color, true);
        int bg = (0x24 << 24) | (color & 0x00FFFFFF);
        int st = (0x55 << 24) | (color & 0x00FFFFFF);
        tv.setBackground(card(c, bg, st, 6));
        tv.setPadding(dp(c, 7), dp(c, 2), dp(c, 7), dp(c, 2));
        return tv;
    }

    static View progressBar(Context c, double pct, int color) {
        LinearLayout track = new LinearLayout(c);
        track.setOrientation(LinearLayout.HORIZONTAL);
        track.setBackground(card(c, 0xFF222834, 0, 3));
        track.setLayoutParams(new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(c, 5)));
        double clamped = Math.max(0.0, Math.min(100.0, pct));
        View fill = new View(c);
        fill.setBackground(card(c, color, 0, 3));
        fill.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, (float) clamped));
        View rest = new View(c);
        rest.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, (float) (100.0 - clamped)));
        track.addView(fill);
        track.addView(rest);
        return track;
    }

    static TextView button(Context c, String label, boolean primary) {
        TextView b = text(c, label, 14f, primary ? 0xFF081012 : TEXT, true);
        b.setGravity(Gravity.CENTER);
        b.setPadding(dp(c, 16), dp(c, 11), dp(c, 16), dp(c, 11));
        b.setBackground(clickableCard(c,
                primary ? TEAL : SURFACE_ALT,
                primary ? 0xFF339A8C : 0xFF272E3B,
                primary ? 0 : BORDER,
                10));
        b.setClickable(true);
        b.setFocusable(true);
        return b;
    }

    static int statusColor(String status) {
        if (status == null) return MUTED;
        switch (status) {
            case "ok":       return OK;
            case "warning":  return WARN;
            case "critical": return CRIT;
            case "offline":  return CRIT;
            case "stale":    return STALE;
            default:         return MUTED;
        }
    }

    static String statusLabel(String status) {
        if (status == null) return "Unknown";
        switch (status) {
            case "ok":       return "OK";
            case "warning":  return "Warn";
            case "critical": return "Crit";
            case "offline":  return "Offline";
            case "stale":    return "Stale";
            default:         return status;
        }
    }

    static int tempColor(double valueC, Double warn, Double crit, String status) {
        if ("critical".equals(status)) return CRIT;
        if ("warning".equals(status)) return WARN;
        if (crit != null && valueC >= crit) return CRIT;
        if (warn != null && valueC >= warn) return WARN;
        if (valueC >= 70.0) return WARN;
        if (valueC >= 45.0) return 0xFF7CC46A;
        return TEAL;
    }

    static int usageColor(double pct) {
        if (pct >= 90.0) return CRIT;
        if (pct >= 78.0) return WARN;
        return TEAL;
    }

    static String formatTemp(double cVal, String unit) {
        if ("F".equalsIgnoreCase(unit)) {
            double f = cVal * 9.0 / 5.0 + 32.0;
            return String.format(Locale.US, "%.1f°F", f);
        }
        return String.format(Locale.US, "%.1f°C", cVal);
    }

    static String formatBytes(double bytes) {
        if (bytes < 0) return "0 B";
        String[] units = {"B", "KB", "MB", "GB", "TB", "PB"};
        int idx = 0;
        double v = bytes;
        while (v >= 1024.0 && idx < units.length - 1) {
            v /= 1024.0;
            idx++;
        }
        if (v >= 100 || idx == 0) return String.format(Locale.US, "%.0f %s", v, units[idx]);
        return String.format(Locale.US, "%.1f %s", v, units[idx]);
    }

    static String formatBitsPerSec(double bytesPerSec) {
        double bps = bytesPerSec * 8.0;
        if (bps >= 1e9) return String.format(Locale.US, "%.2f Gbps", bps / 1e9);
        if (bps >= 1e6) return String.format(Locale.US, "%.1f Mbps", bps / 1e6);
        if (bps >= 1e3) return String.format(Locale.US, "%.0f Kbps", bps / 1e3);
        return String.format(Locale.US, "%.0f bps", bps);
    }

    static String formatDuration(long sec) {
        if (sec < 60) return sec + "s";
        long m = sec / 60;
        if (m < 60) return m + "m";
        long h = m / 60;
        long rm = m % 60;
        if (h < 24) return rm == 0 ? h + "h" : h + "h " + rm + "m";
        long d = h / 24;
        long rh = h % 24;
        return rh == 0 ? d + "d" : d + "d " + rh + "h";
    }

    static String formatAgo(String iso) {
        if (iso == null || iso.isEmpty()) return "";
        long ms = parseIsoMillis(iso);
        if (ms <= 0) return "";
        long sec = Math.max(0, (System.currentTimeMillis() - ms) / 1000L);
        if (sec < 5) return "just now";
        if (sec < 60) return sec + "s ago";
        if (sec < 3600) return (sec / 60) + "m ago";
        if (sec < 86400) return (sec / 3600) + "h ago";
        return (sec / 86400) + "d ago";
    }

    static long parseIsoMillis(String iso) {
        try {
            // Strip fractional seconds if longer than 3 digits and handle Z / +HH:MM.
            String s = iso.trim();
            int dot = s.indexOf('.');
            if (dot > 0) {
                int end = dot + 1;
                while (end < s.length() && Character.isDigit(s.charAt(end))) end++;
                String frac = s.substring(dot + 1, end);
                if (frac.length() > 3) frac = frac.substring(0, 3);
                while (frac.length() < 3) frac = frac + "0";
                s = s.substring(0, dot) + "." + frac + s.substring(end);
            }
            if (s.endsWith("Z")) {
                s = s.substring(0, s.length() - 1) + "+0000";
            } else if (s.length() > 6 && (s.charAt(s.length() - 3) == ':')) {
                s = s.substring(0, s.length() - 3) + s.substring(s.length() - 2);
            }
            String pattern = s.contains(".") ? "yyyy-MM-dd'T'HH:mm:ss.SSSZ" : "yyyy-MM-dd'T'HH:mm:ssZ";
            SimpleDateFormat fmt = new SimpleDateFormat(pattern, Locale.US);
            fmt.setTimeZone(TimeZone.getTimeZone("UTC"));
            Date d = fmt.parse(s);
            return d == null ? 0 : d.getTime();
        } catch (Exception e) {
            return 0;
        }
    }

    static String kindLabel(String kind) {
        if (kind == null) return "Device";
        switch (kind) {
            case "server":      return "Server";
            case "storage":     return "Storage";
            case "network":     return "Network";
            case "ups":         return "UPS";
            case "environment": return "Environment";
            case "bmc":         return "BMC";
            case "service":     return "Services";
            default:            return "Other";
        }
    }
}
