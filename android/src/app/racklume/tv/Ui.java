// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.content.Context;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.StateListDrawable;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.TextView;

/** Small view factory so the native screens match the web wall. */
final class Ui {
    private Ui() {}

    static final int BG = 0xFF0B0D10;
    static final int CARD = 0xFF14171C;
    static final int CARD2 = 0xFF1A1E24;
    static final int LINE = 0xFF2A3038;
    static final int TEXT = 0xFFE8EAED;
    static final int TEXT2 = 0xFFB4BAC3;
    static final int MUTED = 0xFF7D8693;
    static final int ACCENT = 0xFF3FB8A8;
    static final int WARN = 0xFFF0B429;
    static final int CRIT = 0xFFF2545B;

    static int dp(Context c, float v) {
        return Math.round(TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, c.getResources().getDisplayMetrics()));
    }

    static TextView text(Context c, String s, float sp, int color, boolean bold) {
        TextView t = new TextView(c);
        t.setText(s);
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp);
        t.setTextColor(color);
        if (bold) t.setTypeface(Typeface.create("sans-serif-condensed", Typeface.BOLD));
        return t;
    }

    static GradientDrawable box(Context c, int fill, int stroke, float strokeDp) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(fill);
        g.setCornerRadius(dp(c, 6));
        if (strokeDp > 0) g.setStroke(dp(c, strokeDp), stroke);
        return g;
    }

    /** A remote-friendly button: obvious focus ring, no ripple guesswork. */
    static Button button(Context c, String label, String sub) {
        Button b = new Button(c);
        b.setAllCaps(false);
        b.setGravity(Gravity.START | Gravity.CENTER_VERTICAL);
        b.setText(sub == null ? label : label + "\n" + sub);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
        b.setTextColor(TEXT);
        b.setPadding(dp(c, 18), dp(c, 10), dp(c, 18), dp(c, 10));
        StateListDrawable s = new StateListDrawable();
        s.addState(new int[]{android.R.attr.state_focused}, box(c, CARD2, ACCENT, 3));
        s.addState(new int[]{android.R.attr.state_pressed}, box(c, CARD2, ACCENT, 3));
        s.addState(new int[]{}, box(c, CARD, LINE, 1));
        b.setBackground(s);
        b.setStateListAnimator(null);
        b.setFocusable(true);
        b.setOnFocusChangeListener(new View.OnFocusChangeListener() {
            @Override public void onFocusChange(View v, boolean f) {
                v.animate().scaleX(f ? 1.03f : 1f).scaleY(f ? 1.03f : 1f).setDuration(120).start();
            }
        });
        return b;
    }

    static int alpha(int color, float a) {
        return Color.argb(Math.round(a * 255), Color.red(color), Color.green(color), Color.blue(color));
    }
}
