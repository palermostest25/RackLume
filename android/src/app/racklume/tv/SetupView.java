// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.app.Activity;
import android.text.InputType;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.net.Inet4Address;

/**
 * First-run screen: finds RackLume on the network and lists what it found;
 * an address can also be typed. Everything is reachable with the D-pad.
 */
final class SetupView extends FrameLayout {
    interface Callback { void chosen(String baseUrl); }

    private final Activity act;
    private final Callback cb;
    private final LinearLayout found;
    private final TextView status;
    private final EditText input;
    private final Button scanAgain;
    private Discovery scan;
    private int hits;

    SetupView(Activity a, String current, String message, Callback callback) {
        super(a);
        act = a;
        cb = callback;
        setBackgroundColor(Ui.BG);

        LinearLayout row = new LinearLayout(a);
        row.setOrientation(LinearLayout.HORIZONTAL);
        int pad = Ui.dp(a, 48);
        row.setPadding(pad, Ui.dp(a, 36), pad, Ui.dp(a, 28));
        addView(row, new LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT));

        // Left: brand and help.
        LinearLayout left = new LinearLayout(a);
        left.setOrientation(LinearLayout.VERTICAL);
        left.addView(Ui.text(a, "RackLume", 34, Ui.TEXT, true));
        TextView lead = Ui.text(a, "Your rack on the TV: temperatures, servers, containers and the network, live.", 16, Ui.TEXT2, false);
        lead.setPadding(0, Ui.dp(a, 8), 0, Ui.dp(a, 20));
        left.addView(lead);
        if (message != null) {
            TextView m = Ui.text(a, message, 15, Ui.WARN, false);
            m.setPadding(0, 0, 0, Ui.dp(a, 16));
            left.addView(m);
        }
        Inet4Address me = Discovery.localAddress(a);
        String help = "This TV: " + (me == null ? "no network" : me.getHostAddress()) + "\n\n"
                + "RackLume is found automatically when it runs on the same network.\n\n"
                + "After connecting, a six-character code appears. Approve it in RackLume → Displays from your computer or phone. "
                + "From then on the wall opens by itself.\n\n"
                + "Back opens the menu at any time.";
        left.addView(Ui.text(a, help, 14, Ui.MUTED, false));
        row.addView(left, new LinearLayout.LayoutParams(0, LayoutParams.MATCH_PARENT, 1f));

        // Right: servers and manual entry.
        ScrollView sv = new ScrollView(a);
        sv.setFillViewport(true);
        LinearLayout right = new LinearLayout(a);
        right.setOrientation(LinearLayout.VERTICAL);
        right.setPadding(Ui.dp(a, 40), 0, 0, 0);
        sv.addView(right);
        row.addView(sv, new LinearLayout.LayoutParams(0, LayoutParams.MATCH_PARENT, 1.2f));

        right.addView(Ui.text(a, "SERVERS ON THIS NETWORK", 12, Ui.MUTED, true));
        status = Ui.text(a, "Searching…", 15, Ui.TEXT2, false);
        status.setPadding(0, Ui.dp(a, 8), 0, Ui.dp(a, 8));
        right.addView(status);
        found = new LinearLayout(a);
        found.setOrientation(LinearLayout.VERTICAL);
        right.addView(found);

        scanAgain = Ui.button(a, "Search again", null);
        scanAgain.setOnClickListener(new OnClickListener() {
            @Override public void onClick(View v) { startScan(); }
        });
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT);
        lp.topMargin = Ui.dp(a, 6);
        right.addView(scanAgain, lp);

        TextView manual = Ui.text(a, "OR TYPE THE ADDRESS", 12, Ui.MUTED, true);
        manual.setPadding(0, Ui.dp(a, 26), 0, Ui.dp(a, 8));
        right.addView(manual);
        input = new EditText(a);
        input.setSingleLine(true);
        input.setHint("192.168.1.50:8080");
        input.setHintTextColor(Ui.MUTED);
        input.setTextColor(Ui.TEXT);
        input.setTextSize(18);
        input.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        input.setImeOptions(EditorInfo.IME_ACTION_GO);
        input.setBackground(Ui.box(a, Ui.CARD, Ui.LINE, 1));
        input.setPadding(Ui.dp(a, 16), Ui.dp(a, 12), Ui.dp(a, 16), Ui.dp(a, 12));
        if (current != null) input.setText(current.replaceFirst("^https?://", ""));
        input.setOnEditorActionListener(new TextView.OnEditorActionListener() {
            @Override public boolean onEditorAction(TextView v, int id, KeyEvent e) { connectTyped(); return true; }
        });
        right.addView(input, new LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT));
        Button go = Ui.button(a, "Connect", null);
        go.setGravity(Gravity.CENTER);
        go.setOnClickListener(new OnClickListener() {
            @Override public void onClick(View v) { connectTyped(); }
        });
        LinearLayout.LayoutParams glp = new LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT);
        glp.topMargin = Ui.dp(a, 8);
        right.addView(go, glp);

        startScan();
    }

    private void startScan() {
        if (scan != null) scan.cancel();
        found.removeAllViews();
        hits = 0;
        status.setText("Searching this network…");
        scanAgain.setEnabled(false);
        scan = new Discovery();
        scan.start(act, new Discovery.Listener() {
            @Override public void found(final String base, final String detail) {
                act.runOnUiThread(new Runnable() {
                    @Override public void run() { addServer(base, detail); }
                });
            }

            @Override public void done(final int count) {
                act.runOnUiThread(new Runnable() {
                    @Override public void run() {
                        scanAgain.setEnabled(true);
                        status.setText(count == 0
                                ? "No RackLume server answered on this network. Type its address below."
                                : count == 1 ? "Found one server. Press OK to use it." : "Found " + count + " servers.");
                    }
                });
            }
        });
    }

    private void addServer(final String base, String detail) {
        hits++;
        Button b = Ui.button(act, base.replaceFirst("^http://", ""), detail);
        b.setOnClickListener(new OnClickListener() {
            @Override public void onClick(View v) { choose(base); }
        });
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = Ui.dp(act, 8);
        found.addView(b, lp);
        if (hits == 1) b.requestFocus();
    }

    private void connectTyped() {
        final String base = Prefs.normalise(input.getText().toString());
        if (base == null) return;
        status.setText("Checking " + base + "…");
        new Thread(new Runnable() {
            @Override public void run() {
                final String ok = Discovery.probe(base, 3000);
                act.runOnUiThread(new Runnable() {
                    @Override public void run() {
                        if (ok != null) choose(base);
                        else status.setText(base + " did not answer like a RackLume server. Check the address and port.");
                    }
                });
            }
        }, "probe").start();
    }

    private void choose(String base) {
        if (scan != null) scan.cancel();
        cb.chosen(base);
    }

    void dispose() {
        if (scan != null) scan.cancel();
    }

    @Override protected void onAttachedToWindow() {
        super.onAttachedToWindow();
        if (found.getChildCount() == 0) scanAgain.requestFocus();
    }
}
