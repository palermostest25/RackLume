// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.DashPathEffect;
import android.graphics.Paint;
import android.graphics.Path;
import android.view.MotionEvent;
import android.view.View;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/**
 * Native multi-series temperature line chart with Y/X axes, optional warn/crit
 * threshold lines, gap breaks, and touch-drag crosshair scrubbing.
 */
final class MultiLineChartView extends View {
    static final int[] PALETTE = {
        0xFF3FB8A8, 0xFFF0B429, 0xFF5FA8FF, 0xFFF2545B, 0xFFB388FF,
        0xFF7CC46A, 0xFFFF8A65, 0xFF4DD0E1, 0xFFF48FB1, 0xFFDCE775,
        0xFF80CBC4, 0xFFFFD54F, 0xFF90CAF9, 0xFFEF9A9A, 0xFFCE93D8,
    };

    interface ScrubListener {
        void onScrub(Long unixSec);
    }

    private List<Models.TempSeries> series;
    private Set<String> hiddenKeys = new HashSet<>();
    private long fromSec, toSec;
    private String tempUnit = "C";
    private boolean showThresholds = true;
    private Long scrubSec = null;
    private ScrubListener scrubListener;

    private final Paint gridPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint axisPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint linePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint dotPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint threshPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint crossPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path path = new Path();

    MultiLineChartView(Context c) {
        super(c);
        gridPaint.setStyle(Paint.Style.STROKE);
        gridPaint.setStrokeWidth(1f);
        gridPaint.setColor(0x33949BA8);

        axisPaint.setColor(Theme.MUTED);
        axisPaint.setTextSize(Theme.dp(c, 10));

        linePaint.setStyle(Paint.Style.STROKE);
        linePaint.setStrokeWidth(Theme.dp(c, 2));
        linePaint.setStrokeCap(Paint.Cap.ROUND);
        linePaint.setStrokeJoin(Paint.Join.ROUND);

        dotPaint.setStyle(Paint.Style.FILL);

        threshPaint.setStyle(Paint.Style.STROKE);
        threshPaint.setStrokeWidth(Theme.dp(c, 1));
        threshPaint.setPathEffect(new DashPathEffect(new float[]{Theme.dp(c, 5), Theme.dp(c, 4)}, 0));

        crossPaint.setStyle(Paint.Style.STROKE);
        crossPaint.setStrokeWidth(Theme.dp(c, 1));
        crossPaint.setColor(0xAAFFFFFF);
        crossPaint.setPathEffect(new DashPathEffect(new float[]{Theme.dp(c, 3), Theme.dp(c, 3)}, 0));
    }

    void setData(List<Models.TempSeries> series, long fromSec, long toSec, String tempUnit, boolean showThresholds, Set<String> hiddenKeys) {
        this.series = series;
        this.fromSec = fromSec;
        this.toSec = Math.max(fromSec + 60, toSec);
        this.tempUnit = tempUnit == null ? "C" : tempUnit;
        this.showThresholds = showThresholds;
        this.hiddenKeys = hiddenKeys == null ? new HashSet<String>() : hiddenKeys;
        invalidate();
    }

    void setScrubListener(ScrubListener l) { this.scrubListener = l; }

    static double nearestValue(List<Models.TempSample> pts, long target) {
        if (pts == null || pts.isEmpty()) return Double.NaN;
        int lo = 0, hi = pts.size() - 1;
        while (lo < hi) {
            int mid = (lo + hi) >>> 1;
            if (pts.get(mid).t < target) lo = mid + 1;
            else hi = mid;
        }
        Models.TempSample cur = pts.get(lo);
        Models.TempSample prev = lo > 0 ? pts.get(lo - 1) : cur;
        return Math.abs(prev.t - target) < Math.abs(cur.t - target) ? prev.v : cur.v;
    }

    @Override
    public boolean onTouchEvent(MotionEvent e) {
        if (series == null || series.isEmpty()) return false;
        int act = e.getActionMasked();
        if (act == MotionEvent.ACTION_DOWN || act == MotionEvent.ACTION_MOVE) {
            if (getParent() != null) getParent().requestDisallowInterceptTouchEvent(true);
            float padL = Theme.dp(getContext(), 38);
            float padR = Theme.dp(getContext(), 10);
            float plotW = Math.max(1f, getWidth() - padL - padR);
            float frac = Math.max(0f, Math.min(1f, (e.getX() - padL) / plotW));
            scrubSec = fromSec + Math.round(frac * (toSec - fromSec));
            if (scrubListener != null) scrubListener.onScrub(scrubSec);
            invalidate();
            return true;
        } else if (act == MotionEvent.ACTION_UP || act == MotionEvent.ACTION_CANCEL) {
            if (getParent() != null) getParent().requestDisallowInterceptTouchEvent(false);
            scrubSec = null;
            if (scrubListener != null) scrubListener.onScrub(null);
            invalidate();
            return true;
        }
        return super.onTouchEvent(e);
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        int w = getWidth(), h = getHeight();
        if (w <= 20 || h <= 20 || series == null || series.isEmpty()) return;

        float padL = Theme.dp(getContext(), 38);
        float padR = Theme.dp(getContext(), 10);
        float padT = Theme.dp(getContext(), 10);
        float padB = Theme.dp(getContext(), 22);
        float plotW = w - padL - padR;
        float plotH = h - padT - padB;
        if (plotW <= 4 || plotH <= 4) return;

        double minV = Double.POSITIVE_INFINITY, maxV = Double.NEGATIVE_INFINITY;
        double minWarn = Double.POSITIVE_INFINITY, minCrit = Double.POSITIVE_INFINITY;
        for (Models.TempSeries s : series) {
            if (hiddenKeys.contains(s.key) || s.points.isEmpty()) continue;
            for (Models.TempSample p : s.points) {
                if (p.v < minV) minV = p.v;
                if (p.v > maxV) maxV = p.v;
            }
            if (s.warn != null && s.warn < minWarn) minWarn = s.warn;
            if (s.crit != null && s.crit < minCrit) minCrit = s.crit;
        }
        if (!Double.isFinite(minV)) { minV = 20; maxV = 60; }
        double span = maxV - minV;
        if (span < 8.0) {
            double mid = (minV + maxV) * 0.5;
            minV = mid - 4.0;
            maxV = mid + 4.0;
        } else {
            minV -= span * 0.1;
            maxV += span * 0.12;
        }
        Double warnLine = (showThresholds && Double.isFinite(minWarn) && minWarn <= maxV + 12 && minWarn >= minV - 6) ? minWarn : null;
        Double critLine = (showThresholds && Double.isFinite(minCrit) && minCrit <= maxV + 10 && minCrit >= minV - 6) ? minCrit : null;
        if (warnLine != null) maxV = Math.max(maxV, warnLine + 2);
        if (critLine != null) maxV = Math.max(maxV, critLine + 2);
        double lo = Math.floor(minV);
        double hi = Math.ceil(maxV);
        double ySpan = Math.max(1.0, hi - lo);
        long tSpan = Math.max(60L, toSec - fromSec);

        // Y grid + axis labels
        axisPaint.setTextAlign(Paint.Align.RIGHT);
        for (int i = 0; i <= 4; i++) {
            double v = lo + (i / 4.0) * ySpan;
            float y = padT + (float) (1.0 - (v - lo) / ySpan) * plotH;
            canvas.drawLine(padL, y, w - padR, y, gridPaint);
            double disp = "F".equalsIgnoreCase(tempUnit) ? (v * 9.0 / 5.0 + 32.0) : v;
            canvas.drawText(String.format(Locale.US, "%.0f°", disp), padL - Theme.dp(getContext(), 5), y + Theme.dp(getContext(), 3), axisPaint);
        }

        // X axis labels
        SimpleDateFormat tf = new SimpleDateFormat(tSpan > 86400 ? "EEE HH:mm" : "HH:mm", Locale.US);
        for (int i = 0; i <= 4; i++) {
            long t = fromSec + Math.round((i / 4.0) * tSpan);
            float x = padL + (i / 4f) * plotW;
            canvas.drawLine(x, padT, x, h - padB, gridPaint);
            axisPaint.setTextAlign(i == 0 ? Paint.Align.LEFT : (i == 4 ? Paint.Align.RIGHT : Paint.Align.CENTER));
            String lbl = i == 4 ? "Now" : tf.format(new Date(t * 1000L));
            canvas.drawText(lbl, x, h - Theme.dp(getContext(), 5), axisPaint);
        }

        // Warn / crit dashed lines
        if (warnLine != null) {
            float y = padT + (float) (1.0 - (warnLine - lo) / ySpan) * plotH;
            threshPaint.setColor(0xBBF0B429);
            canvas.drawLine(padL, y, w - padR, y, threshPaint);
        }
        if (critLine != null) {
            float y = padT + (float) (1.0 - (critLine - lo) / ySpan) * plotH;
            threshPaint.setColor(0xBBF2545B);
            canvas.drawLine(padL, y, w - padR, y, threshPaint);
        }

        // Series polylines
        long gapSec = Math.max(900L, tSpan / 16L);
        for (int idx = 0; idx < series.size(); idx++) {
            Models.TempSeries s = series.get(idx);
            if (hiddenKeys.contains(s.key) || s.points.isEmpty()) continue;
            int col = PALETTE[idx % PALETTE.length];
            linePaint.setColor(col);
            dotPaint.setColor(col);

            path.reset();
            boolean started = false;
            long prevT = 0;
            float lastX = padL, lastY = padT;
            for (Models.TempSample p : s.points) {
                float x = padL + (float) ((double) (p.t - fromSec) / tSpan) * plotW;
                float y = padT + (float) (1.0 - (p.v - lo) / ySpan) * plotH;
                if (!started || (p.t - prevT) > gapSec) {
                    path.moveTo(x, y);
                    started = true;
                } else {
                    path.lineTo(x, y);
                }
                prevT = p.t;
                lastX = x;
                lastY = y;
            }
            canvas.drawPath(path, linePaint);
            canvas.drawCircle(lastX, lastY, Theme.dp(getContext(), 3), dotPaint);
        }

        // Crosshair when scrubbing
        if (scrubSec != null) {
            float cx = padL + (float) ((double) (scrubSec - fromSec) / tSpan) * plotW;
            canvas.drawLine(cx, padT, cx, h - padB, crossPaint);
            for (int idx = 0; idx < series.size(); idx++) {
                Models.TempSeries s = series.get(idx);
                if (hiddenKeys.contains(s.key) || s.points.isEmpty()) continue;
                double v = nearestValue(s.points, scrubSec);
                if (!Double.isNaN(v)) {
                    float cy = padT + (float) (1.0 - (v - lo) / ySpan) * plotH;
                    dotPaint.setColor(PALETTE[idx % PALETTE.length]);
                    canvas.drawCircle(cx, cy, Theme.dp(getContext(), 4), dotPaint);
                }
            }
        }
    }
}
