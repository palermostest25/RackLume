// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Shader;
import android.view.View;

/** Native Canvas area sparkline with clean domain rules (zero-pinned rates/%, min-span temps). */
final class SparklineView extends View {
    enum Domain { AUTO, PERCENT, ZERO_PINNED, TEMP }

    private double[] data;
    private int strokeColor = Theme.TEAL;
    private Domain domain = Domain.AUTO;

    private final Paint linePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint fillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint gridPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path linePath = new Path();
    private final Path fillPath = new Path();

    SparklineView(Context c) {
        super(c);
        linePaint.setStyle(Paint.Style.STROKE);
        linePaint.setStrokeWidth(Theme.dp(c, 2));
        linePaint.setStrokeCap(Paint.Cap.ROUND);
        linePaint.setStrokeJoin(Paint.Join.ROUND);

        fillPaint.setStyle(Paint.Style.FILL);
        gridPaint.setStyle(Paint.Style.STROKE);
        gridPaint.setStrokeWidth(1f);
        gridPaint.setColor(0x28949BA8);
    }

    void setSeries(double[] values, int color, Domain dom) {
        this.data = values;
        this.strokeColor = color;
        this.domain = dom == null ? Domain.AUTO : dom;
        linePaint.setColor(color);
        invalidate();
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        int w = getWidth();
        int h = getHeight();
        if (w <= 4 || h <= 4 || data == null || data.length < 2) return;

        float padTop = Theme.dp(getContext(), 4);
        float padBot = Theme.dp(getContext(), 3);
        float drawH = h - padTop - padBot;

        // Subtle mid grid line.
        canvas.drawLine(0, padTop + drawH * 0.5f, w, padTop + drawH * 0.5f, gridPaint);

        double min = Double.POSITIVE_INFINITY;
        double max = Double.NEGATIVE_INFINITY;
        for (double v : data) {
            if (v < min) min = v;
            if (v > max) max = v;
        }
        switch (domain) {
            case PERCENT:
                min = 0.0;
                max = 100.0;
                break;
            case ZERO_PINNED:
                min = 0.0;
                if (max < 1.0) max = 1.0;
                else max *= 1.1;
                break;
            case TEMP:
                double span = max - min;
                if (span < 10.0) {
                    double mid = (min + max) * 0.5;
                    min = mid - 5.0;
                    max = mid + 5.0;
                } else {
                    min -= span * 0.1;
                    max += span * 0.1;
                }
                break;
            default:
                if (max - min < 1e-6) {
                    min -= 1.0;
                    max += 1.0;
                }
                break;
        }
        double range = Math.max(1e-6, max - min);

        linePath.reset();
        fillPath.reset();
        int n = data.length;
        for (int i = 0; i < n; i++) {
            float x = (float) i / (n - 1) * w;
            float norm = (float) ((data[i] - min) / range);
            norm = Math.max(0f, Math.min(1f, norm));
            float y = padTop + drawH * (1f - norm);
            if (i == 0) {
                linePath.moveTo(x, y);
                fillPath.moveTo(x, h);
                fillPath.lineTo(x, y);
            } else {
                linePath.lineTo(x, y);
                fillPath.lineTo(x, y);
            }
        }
        fillPath.lineTo(w, h);
        fillPath.close();

        int topAlpha = (0x44 << 24) | (strokeColor & 0x00FFFFFF);
        int botAlpha = (0x04 << 24) | (strokeColor & 0x00FFFFFF);
        fillPaint.setShader(new LinearGradient(0, padTop, 0, h, topAlpha, botAlpha, Shader.TileMode.CLAMP));
        canvas.drawPath(fillPath, fillPaint);
        canvas.drawPath(linePath, linePaint);
    }
}
