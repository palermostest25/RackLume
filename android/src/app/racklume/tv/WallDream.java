// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.annotation.SuppressLint;
import android.service.dreams.DreamService;
import android.view.Gravity;
import android.webkit.WebView;
import android.widget.TextView;

/** Optional screensaver: the wall, non-interactive, when the TV is idle. */
public class WallDream extends DreamService {
    private WebView web;

    @SuppressLint("SetJavaScriptEnabled")
    @Override public void onAttachedToWindow() {
        super.onAttachedToWindow();
        setFullscreen(true);
        setInteractive(false);
        setScreenBright(true);
        String server = Prefs.server(this);
        if (server == null) {
            TextView t = Ui.text(this, "Open RackLume once to choose a server.", 20, Ui.TEXT2, false);
            t.setGravity(Gravity.CENTER);
            t.setBackgroundColor(Ui.BG);
            setContentView(t);
            return;
        }
        web = new WebView(this);
        web.setBackgroundColor(Ui.BG);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setUseWideViewPort(true);
        web.getSettings().setTextZoom(100);
        web.loadUrl(server + "/?mode=tv");
        setContentView(web);
    }

    @Override public void onDetachedFromWindow() {
        if (web != null) { web.destroy(); web = null; }
        super.onDetachedFromWindow();
    }
}
