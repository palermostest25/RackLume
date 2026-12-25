// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

/**
 * Native onboarding: auto-discovers RackLume servers on Wi-Fi, supports manual
 * URL entry, then authenticates via Admin password or 6-character Display Pairing.
 */
final class SetupView extends ScrollView {
    interface Callback {
        void onReady(String serverUrl, String sessionCookie, String role);
    }

    private final Activity activity;
    private final Callback callback;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final LinearLayout content;
    private Discovery discovery;
    private volatile boolean pairPolling;
    private String pairCookie;

    SetupView(Activity a, Callback cb, String initialServer, String initialErr) {
        super(a);
        this.activity = a;
        this.callback = cb;
        setBackgroundColor(Theme.BG);
        setFillViewport(true);

        content = new LinearLayout(a);
        content.setOrientation(LinearLayout.VERTICAL);
        int p = Theme.dp(a, 20);
        content.setPadding(p, Theme.dp(a, 28), p, Theme.dp(a, 32));
        addView(content, new LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        if (initialServer != null && !initialServer.isEmpty()) {
            showAuthStep(initialServer, initialErr);
        } else {
            showServerStep(initialErr);
        }
    }

    void cleanup() {
        pairPolling = false;
        if (discovery != null) {
            discovery.cancel();
            discovery = null;
        }
    }

    private void addHeader(String subtitle) {
        LinearLayout row = new LinearLayout(activity);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        TextView brand = Theme.text(activity, "RackLume", 26f, Theme.TEXT, true);
        TextView dot = Theme.text(activity, " ●", 16f, Theme.TEAL, true);
        row.addView(brand);
        row.addView(dot);
        content.addView(row);

        TextView sub = Theme.text(activity, subtitle, 14f, Theme.MUTED, false);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = Theme.dp(activity, 4);
        lp.bottomMargin = Theme.dp(activity, 20);
        content.addView(sub, lp);
    }

    private EditText makeInput(String hint, String initial, int inputType) {
        EditText et = new EditText(activity);
        et.setHint(hint);
        et.setHintTextColor(Theme.DIM);
        et.setTextColor(Theme.TEXT);
        et.setTextSize(15f);
        et.setSingleLine(true);
        et.setInputType(inputType);
        if (initial != null) et.setText(initial);
        et.setBackground(Theme.card(activity, Theme.SURFACE_ALT, Theme.BORDER, 10));
        int h = Theme.dp(activity, 14), v = Theme.dp(activity, 12);
        et.setPadding(h, v, h, v);
        return et;
    }

    private void showServerStep(String notice) {
        cleanup();
        content.removeAllViews();
        addHeader("Connect to your RackLume server on Wi-Fi or enter its address.");

        if (notice != null && !notice.isEmpty()) {
            TextView err = Theme.text(activity, notice, 13f, Theme.WARN, false);
            err.setBackground(Theme.card(activity, 0x22F0B429, 0x66F0B429, 8));
            err.setPadding(Theme.dp(activity, 12), Theme.dp(activity, 10), Theme.dp(activity, 12), Theme.dp(activity, 10));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = Theme.dp(activity, 14);
            content.addView(err, lp);
        }

        // Discovered servers card
        LinearLayout discBox = new LinearLayout(activity);
        discBox.setOrientation(LinearLayout.VERTICAL);
        discBox.setBackground(Theme.card(activity, Theme.SURFACE, Theme.BORDER, 12));
        discBox.setPadding(Theme.dp(activity, 14), Theme.dp(activity, 14), Theme.dp(activity, 14), Theme.dp(activity, 14));

        final TextView scanStatus = Theme.text(activity, "Scanning local network…", 13f, Theme.TEAL, true);
        discBox.addView(scanStatus);

        final LinearLayout list = new LinearLayout(activity);
        list.setOrientation(LinearLayout.VERTICAL);
        LinearLayout.LayoutParams llp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        llp.topMargin = Theme.dp(activity, 10);
        discBox.addView(list, llp);

        content.addView(discBox, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Manual entry card
        LinearLayout manBox = new LinearLayout(activity);
        manBox.setOrientation(LinearLayout.VERTICAL);
        manBox.setBackground(Theme.card(activity, Theme.SURFACE, Theme.BORDER, 12));
        manBox.setPadding(Theme.dp(activity, 14), Theme.dp(activity, 14), Theme.dp(activity, 14), Theme.dp(activity, 14));
        LinearLayout.LayoutParams mlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        mlp.topMargin = Theme.dp(activity, 14);

        manBox.addView(Theme.text(activity, "Server address", 14f, Theme.TEXT, true));
        final EditText input = makeInput("http://192.168.1.50:7656", Prefs.server(activity), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        LinearLayout.LayoutParams ilp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        ilp.topMargin = Theme.dp(activity, 8);
        manBox.addView(input, ilp);

        final TextView manualErr = Theme.text(activity, "", 13f, Theme.CRIT, false);
        manualErr.setVisibility(View.GONE);
        LinearLayout.LayoutParams elp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        elp.topMargin = Theme.dp(activity, 8);
        manBox.addView(manualErr, elp);

        final TextView connectBtn = Theme.button(activity, "Connect", true);
        LinearLayout.LayoutParams blp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        blp.topMargin = Theme.dp(activity, 12);
        manBox.addView(connectBtn, blp);

        connectBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                final String url = Prefs.normalizeUrl(input.getText().toString());
                if (url.isEmpty()) {
                    manualErr.setText("Enter a server URL (e.g. 192.168.1.50:7656)");
                    manualErr.setVisibility(View.VISIBLE);
                    return;
                }
                manualErr.setVisibility(View.GONE);
                connectBtn.setText("Checking…");
                connectBtn.setEnabled(false);
                new Thread(new Runnable() {
                    @Override public void run() {
                        final String probe = Discovery.probe(url, 3000);
                        main.post(new Runnable() {
                            @Override public void run() {
                                connectBtn.setText("Connect");
                                connectBtn.setEnabled(true);
                                if (probe == null) {
                                    manualErr.setText("Could not reach RackLume at " + url);
                                    manualErr.setVisibility(View.VISIBLE);
                                } else {
                                    probeAndProceed(url);
                                }
                            }
                        });
                    }
                }).start();
            }
        });
        content.addView(manBox, mlp);

        // Start LAN discovery
        discovery = new Discovery();
        discovery.start(activity, new Discovery.Listener() {
            @Override public void found(final String baseUrl, final String detail) {
                main.post(new Runnable() {
                    @Override public void run() {
                        LinearLayout row = new LinearLayout(activity);
                        row.setOrientation(LinearLayout.VERTICAL);
                        row.setBackground(Theme.clickableCard(activity, Theme.SURFACE_ALT, 0xFF252D3A, Theme.TEAL, 10));
                        row.setPadding(Theme.dp(activity, 12), Theme.dp(activity, 10), Theme.dp(activity, 12), Theme.dp(activity, 10));
                        row.addView(Theme.mono(activity, baseUrl.replaceFirst("^https?://", ""), 14f, Theme.TEXT, true));
                        row.addView(Theme.text(activity, detail, 12f, Theme.TEAL, false));
                        row.setOnClickListener(new View.OnClickListener() {
                            @Override public void onClick(View v) { probeAndProceed(baseUrl); }
                        });
                        LinearLayout.LayoutParams rlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                        rlp.bottomMargin = Theme.dp(activity, 8);
                        list.addView(row, rlp);
                    }
                });
            }

            @Override public void done(final int count) {
                main.post(new Runnable() {
                    @Override public void run() {
                        scanStatus.setText(count == 0 ? "No servers found automatically — enter address below." : ("Found " + count + " server" + (count == 1 ? "" : "s") + " on Wi-Fi"));
                        scanStatus.setTextColor(count == 0 ? Theme.MUTED : Theme.OK);
                    }
                });
            }
        });
    }

    private void probeAndProceed(final String url) {
        cleanup();
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    final Models.SessionInfo si = ApiClient.session(url, Prefs.sessionCookie(activity));
                    main.post(new Runnable() {
                        @Override public void run() {
                            if (si.role != null && !si.role.isEmpty()) {
                                callback.onReady(url, Prefs.sessionCookie(activity), si.role);
                            } else {
                                showAuthStep(url, null);
                            }
                        }
                    });
                } catch (final Exception e) {
                    main.post(new Runnable() {
                        @Override public void run() { showAuthStep(url, e.getMessage()); }
                    });
                }
            }
        }).start();
    }

    private void showAuthStep(final String serverUrl, String errMsg) {
        cleanup();
        content.removeAllViews();
        addHeader("Sign in to " + serverUrl.replaceFirst("^https?://", ""));

        TextView change = Theme.text(activity, "← Change server", 13f, Theme.TEAL, true);
        change.setPadding(0, 0, 0, Theme.dp(activity, 14));
        change.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { showServerStep(null); }
        });
        content.addView(change);

        // Mode switcher: Admin login vs Pair as display
        LinearLayout tabs = new LinearLayout(activity);
        tabs.setOrientation(LinearLayout.HORIZONTAL);
        final TextView tabLogin = Theme.button(activity, "Admin login", true);
        final TextView tabPair = Theme.button(activity, "Pair as display", false);
        LinearLayout.LayoutParams t1 = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        t1.rightMargin = Theme.dp(activity, 6);
        LinearLayout.LayoutParams t2 = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        t2.leftMargin = Theme.dp(activity, 6);
        tabs.addView(tabLogin, t1);
        tabs.addView(tabPair, t2);
        LinearLayout.LayoutParams tlp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        tlp.bottomMargin = Theme.dp(activity, 14);
        content.addView(tabs, tlp);

        final LinearLayout panel = new LinearLayout(activity);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setBackground(Theme.card(activity, Theme.SURFACE, Theme.BORDER, 12));
        panel.setPadding(Theme.dp(activity, 16), Theme.dp(activity, 16), Theme.dp(activity, 16), Theme.dp(activity, 16));
        content.addView(panel, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        final Runnable renderLogin = new Runnable() {
            @Override public void run() {
                pairPolling = false;
                styleTab(tabLogin, true);
                styleTab(tabPair, false);
                panel.removeAllViews();

                panel.addView(Theme.text(activity, "Username", 13f, Theme.MUTED, false));
                final EditText user = makeInput("admin", "admin", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD);
                LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                lp.topMargin = Theme.dp(activity, 6);
                lp.bottomMargin = Theme.dp(activity, 12);
                panel.addView(user, lp);

                panel.addView(Theme.text(activity, "Password", 13f, Theme.MUTED, false));
                final EditText pass = makeInput("Administrator password", "", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
                LinearLayout.LayoutParams plp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                plp.topMargin = Theme.dp(activity, 6);
                plp.bottomMargin = Theme.dp(activity, 12);
                panel.addView(pass, plp);

                final TextView err = Theme.text(activity, errMsg == null ? "" : errMsg, 13f, Theme.CRIT, false);
                err.setVisibility(errMsg == null || errMsg.isEmpty() ? View.GONE : View.VISIBLE);
                LinearLayout.LayoutParams elp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                elp.bottomMargin = Theme.dp(activity, 10);
                panel.addView(err, elp);

                final TextView btn = Theme.button(activity, "Sign in", true);
                btn.setOnClickListener(new View.OnClickListener() {
                    @Override public void onClick(View v) {
                        final String u = user.getText().toString().trim();
                        final String pw = pass.getText().toString();
                        if (u.isEmpty() || pw.isEmpty()) {
                            err.setText("Enter username and password");
                            err.setVisibility(View.VISIBLE);
                            return;
                        }
                        err.setVisibility(View.GONE);
                        btn.setText("Signing in…");
                        btn.setEnabled(false);
                        new Thread(new Runnable() {
                            @Override public void run() {
                                try {
                                    final ApiClient.LoginResult r = ApiClient.login(serverUrl, u, pw);
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            callback.onReady(serverUrl, r.sessionCookie, "admin");
                                        }
                                    });
                                } catch (final Exception e) {
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            btn.setText("Sign in");
                                            btn.setEnabled(true);
                                            err.setText(e.getMessage() == null ? "Sign in failed" : e.getMessage());
                                            err.setVisibility(View.VISIBLE);
                                        }
                                    });
                                }
                            }
                        }).start();
                    }
                });
                panel.addView(btn, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
            }
        };

        final Runnable renderPair = new Runnable() {
            @Override public void run() {
                styleTab(tabLogin, false);
                styleTab(tabPair, true);
                panel.removeAllViews();

                panel.addView(Theme.text(activity, "Approve this pairing code in RackLume under Administration → Displays.", 13f, Theme.MUTED, false));
                final TextView codeTv = Theme.mono(activity, "……", 34f, Theme.TEAL, true);
                codeTv.setGravity(Gravity.CENTER);
                codeTv.setLetterSpacing(0.22f);
                codeTv.setBackground(Theme.card(activity, Theme.SURFACE_ALT, Theme.BORDER, 12));
                codeTv.setPadding(Theme.dp(activity, 12), Theme.dp(activity, 18), Theme.dp(activity, 12), Theme.dp(activity, 18));
                LinearLayout.LayoutParams clp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                clp.topMargin = Theme.dp(activity, 14);
                clp.bottomMargin = Theme.dp(activity, 10);
                panel.addView(codeTv, clp);

                final TextView statusTv = Theme.text(activity, "Requesting pairing code…", 13f, Theme.MUTED, false);
                statusTv.setGravity(Gravity.CENTER);
                panel.addView(statusTv, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

                pairPolling = true;
                new Thread(new Runnable() {
                    @Override public void run() {
                        try {
                            ApiClient.PairStartResult start = ApiClient.pairStart(serverUrl, pairCookie);
                            pairCookie = start.pairCookie;
                            final String code = start.code;
                            main.post(new Runnable() {
                                @Override public void run() {
                                    codeTv.setText(code);
                                    statusTv.setText("Waiting for approval…");
                                }
                            });
                            while (pairPolling) {
                                Thread.sleep(2200);
                                if (!pairPolling) return;
                                ApiClient.PairPollResult poll = ApiClient.pairPoll(serverUrl, pairCookie);
                                if (poll.paired && poll.sessionCookie != null) {
                                    pairPolling = false;
                                    final String sc = poll.sessionCookie;
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            callback.onReady(serverUrl, sc, "display");
                                        }
                                    });
                                    return;
                                }
                                if (poll.expired) {
                                    pairPolling = false;
                                    main.post(new Runnable() {
                                        @Override public void run() {
                                            statusTv.setText("Code expired. Tap Pair as display again.");
                                            statusTv.setTextColor(Theme.WARN);
                                        }
                                    });
                                    return;
                                }
                            }
                        } catch (final Exception e) {
                            pairPolling = false;
                            main.post(new Runnable() {
                                @Override public void run() {
                                    statusTv.setText("Pairing error: " + e.getMessage());
                                    statusTv.setTextColor(Theme.CRIT);
                                }
                            });
                        }
                    }
                }, "mobile-pair").start();
            }
        };

        tabLogin.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { renderLogin.run(); } });
        tabPair.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { renderPair.run(); } });
        renderLogin.run();
    }

    private void styleTab(TextView tv, boolean active) {
        tv.setTextColor(active ? 0xFF081012 : Theme.TEXT);
        tv.setBackground(Theme.clickableCard(activity,
                active ? Theme.TEAL : Theme.SURFACE_ALT,
                active ? 0xFF339A8C : 0xFF272E3B,
                active ? 0 : Theme.BORDER,
                10));
    }
}
