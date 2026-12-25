// SPDX-License-Identifier: MIT
package app.racklume.tv;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.URL;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * Finds RackLume servers on the TV's own /24 by asking each address for
 * /api/health on the usual ports. Read-only, a few seconds, no setup needed
 * on the server.
 */
final class Discovery {
    interface Listener {
        void found(String baseUrl, String detail);
        void done(int count);
    }

    static final int[] PORTS = {7656, 8080, 80};
    private final AtomicBoolean cancelled = new AtomicBoolean();
    private ExecutorService pool;

    void cancel() {
        cancelled.set(true);
        if (pool != null) pool.shutdownNow();
    }

    /** Own IPv4 address, or null when the TV has no network. */
    static Inet4Address localAddress(Context c) {
        ConnectivityManager cm = (ConnectivityManager) c.getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return null;
        Network n = cm.getActiveNetwork();
        LinkProperties lp = n == null ? null : cm.getLinkProperties(n);
        if (lp == null) return null;
        for (LinkAddress la : lp.getLinkAddresses()) {
            InetAddress a = la.getAddress();
            if (a instanceof Inet4Address && !a.isLoopbackAddress()) return (Inet4Address) a;
        }
        return null;
    }

    void start(Context c, final Listener l) {
        Inet4Address me = localAddress(c);
        if (me == null) { l.done(0); return; }
        final byte[] b = me.getAddress();
        final int own = b[3] & 0xff;
        final String prefix = (b[0] & 0xff) + "." + (b[1] & 0xff) + "." + (b[2] & 0xff) + ".";
        pool = Executors.newFixedThreadPool(64);
        final List<String> hits = Collections.synchronizedList(new ArrayList<String>());
        // Common server addresses first so the usual case answers quickly.
        List<Integer> order = new ArrayList<>();
        int[] likely = {62, 10, 2, 3, 4, 5, 20, 50, 100, 1};
        for (int x : likely) order.add(x);
        for (int i = 1; i < 255; i++) if (!order.contains(i)) order.add(i);
        for (final int host : order) {
            if (host == own) continue;
            for (final int port : PORTS) {
                pool.execute(new Runnable() {
                    @Override public void run() {
                        if (cancelled.get()) return;
                        String base = "http://" + prefix + host + (port == 80 ? "" : ":" + port);
                        String v = probe(base, 600);
                        if (v != null && !cancelled.get()) {
                            hits.add(base);
                            l.found(base, v);
                        }
                    }
                });
            }
        }
        pool.shutdown();
        new Thread(new Runnable() {
            @Override public void run() {
                try { pool.awaitTermination(30, TimeUnit.SECONDS); } catch (InterruptedException ignored) { }
                if (!cancelled.get()) l.done(hits.size());
            }
        }, "discovery-wait").start();
    }

    /**
     * Returns a short description if base answers like a RackLume server, else
     * null. Used for discovery and to check a typed address.
     */
    static String probe(String base, int timeoutMs) {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/health").openConnection();
            h.setConnectTimeout(timeoutMs);
            h.setReadTimeout(timeoutMs * 2);
            h.setInstanceFollowRedirects(false);
            if (h.getResponseCode() != 200) return null;
            String body = read(h.getInputStream(), 4096);
            if (!body.contains("\"viewAt\"") || !body.contains("\"integrations\"")) return null;
            String devices = field(body, "devices");
            String version = field(body, "version");
            return (devices != null ? devices + " devices" : "RackLume") + (version != null ? " · " + version : "");
        } catch (Exception e) {
            return null;
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static String read(InputStream in, int max) throws java.io.IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[1024];
        int n;
        while ((n = in.read(buf)) > 0 && out.size() < max) out.write(buf, 0, n);
        in.close();
        return out.toString("UTF-8");
    }

    /** Tiny JSON field reader for flat numbers and strings; enough for /api/health. */
    static String field(String json, String key) {
        int i = json.indexOf("\"" + key + "\"");
        if (i < 0) return null;
        i = json.indexOf(':', i);
        if (i < 0) return null;
        i++;
        while (i < json.length() && json.charAt(i) == ' ') i++;
        if (i >= json.length()) return null;
        if (json.charAt(i) == '"') {
            int e = json.indexOf('"', i + 1);
            return e < 0 ? null : json.substring(i + 1, e);
        }
        int e = i;
        while (e < json.length() && "-0123456789.".indexOf(json.charAt(e)) >= 0) e++;
        return e == i ? null : json.substring(i, e);
    }
}
