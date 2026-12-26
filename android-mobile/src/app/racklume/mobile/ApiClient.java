// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;

/** HTTP and Server-Sent Events client for the RackLume API. */
final class ApiClient {
    private ApiClient() {}

    static final class ApiException extends Exception {
        final int code;
        ApiException(int code, String msg) { super(msg); this.code = code; }
    }

    static final class LoginResult {
        String sessionCookie;
    }

    static final class PairStartResult {
        String code;
        int expiresIn;
        String pairCookie;
    }

    static final class PairPollResult {
        boolean paired;
        boolean expired;
        String sessionCookie;
    }

    private static String extractCookie(HttpURLConnection h, String name) {
        Map<String, List<String>> headers = h.getHeaderFields();
        if (headers == null) return null;
        for (Map.Entry<String, List<String>> e : headers.entrySet()) {
            if (e.getKey() == null || !e.getKey().equalsIgnoreCase("Set-Cookie")) continue;
            if (e.getValue() == null) continue;
            for (String v : e.getValue()) {
                int semi = v.indexOf(';');
                String pair = semi > 0 ? v.substring(0, semi).trim() : v.trim();
                if (pair.startsWith(name + "=")) {
                    String val = pair.substring(name.length() + 1);
                    if (!val.isEmpty()) return pair;
                }
            }
        }
        return null;
    }

    private static String readBody(HttpURLConnection h) throws IOException {
        InputStream in = h.getResponseCode() >= 400 ? h.getErrorStream() : h.getInputStream();
        if (in == null) return "";
        return Discovery.read(in, 4 * 1024 * 1024);
    }

    private static String parseErr(String body, int code) {
        try {
            JSONObject o = new JSONObject(body);
            String e = o.optString("error", "");
            if (!e.isEmpty()) return e;
        } catch (Exception ignored) {}
        return "HTTP " + code;
    }

    static Models.SessionInfo session(String base, String cookie) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/session").openConnection();
            h.setConnectTimeout(6000);
            h.setReadTimeout(8000);
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            return Models.SessionInfo.parse(new JSONObject(body));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static LoginResult login(String base, String username, String password) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/login").openConnection();
            h.setRequestMethod("POST");
            h.setConnectTimeout(8000);
            h.setReadTimeout(10000);
            h.setDoOutput(true);
            h.setRequestProperty("Content-Type", "application/json");
            h.setRequestProperty("X-RackLume", "1");
            JSONObject payload = new JSONObject();
            payload.put("username", username);
            payload.put("password", password);
            byte[] bytes = payload.toString().getBytes("UTF-8");
            OutputStream os = h.getOutputStream();
            os.write(bytes);
            os.close();
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            LoginResult res = new LoginResult();
            res.sessionCookie = extractCookie(h, "rl_session");
            if (res.sessionCookie == null) throw new ApiException(500, "Server did not return a session cookie");
            return res;
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static void logout(String base, String cookie) {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/logout").openConnection();
            h.setRequestMethod("POST");
            h.setConnectTimeout(4000);
            h.setReadTimeout(4000);
            h.setRequestProperty("X-RackLume", "1");
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            h.getResponseCode();
        } catch (Exception ignored) {
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static PairStartResult pairStart(String base, String existingPairCookie) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/pair/start").openConnection();
            h.setRequestMethod("POST");
            h.setConnectTimeout(8000);
            h.setReadTimeout(8000);
            h.setRequestProperty("X-RackLume", "1");
            h.setRequestProperty("User-Agent", "RackLume-Android-Mobile");
            if (existingPairCookie != null) h.setRequestProperty("Cookie", existingPairCookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            JSONObject o = new JSONObject(body);
            PairStartResult res = new PairStartResult();
            res.code = o.optString("code", "");
            res.expiresIn = o.optInt("expiresIn", 900);
            String pc = extractCookie(h, "rl_pair");
            res.pairCookie = pc != null ? pc : existingPairCookie;
            return res;
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static PairPollResult pairPoll(String base, String pairCookie) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/pair/poll").openConnection();
            h.setConnectTimeout(6000);
            h.setReadTimeout(8000);
            if (pairCookie != null) h.setRequestProperty("Cookie", pairCookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            JSONObject o = new JSONObject(body);
            PairPollResult res = new PairPollResult();
            res.paired = o.optBoolean("paired", false);
            res.expired = o.optBoolean("expired", false);
            res.sessionCookie = extractCookie(h, "rl_session");
            return res;
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static Models.ViewPayload fetchView(String base, String cookie, String board) throws Exception {
        HttpURLConnection h = null;
        try {
            String u = base + "/api/view";
            if (board != null && !board.isEmpty()) u += "?board=" + URLEncoder.encode(board, "UTF-8");
            h = (HttpURLConnection) new URL(u).openConnection();
            h.setConnectTimeout(8000);
            h.setReadTimeout(12000);
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            return Models.ViewPayload.parse(new JSONObject(body));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static Models.DeviceDetail fetchDevice(String base, String cookie, String id, int hours) throws Exception {
        HttpURLConnection h = null;
        try {
            String u = base + "/api/devices/" + URLEncoder.encode(id, "UTF-8") + "?hours=" + Math.max(1, hours);
            h = (HttpURLConnection) new URL(u).openConnection();
            h.setConnectTimeout(8000);
            h.setReadTimeout(12000);
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            return Models.DeviceDetail.parse(new JSONObject(body));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static Models.TempHistoryResponse fetchTemps(String base, String cookie, int hours, String mode,
                                                 String deviceId, String roles, boolean includeHidden, int maxPoints) throws Exception {
        HttpURLConnection h = null;
        try {
            StringBuilder u = new StringBuilder(base).append("/api/temps?hours=").append(Math.max(1, hours))
                    .append("&mode=").append(URLEncoder.encode(mode == null ? "simple" : mode, "UTF-8"))
                    .append("&maxPoints=").append(maxPoints)
                    .append("&includeHidden=").append(includeHidden ? "1" : "0");
            if (deviceId != null && !deviceId.isEmpty()) u.append("&device=").append(URLEncoder.encode(deviceId, "UTF-8"));
            if (roles != null && !roles.isEmpty()) u.append("&roles=").append(URLEncoder.encode(roles, "UTF-8"));
            h = (HttpURLConnection) new URL(u.toString()).openConnection();
            h.setConnectTimeout(8000);
            h.setReadTimeout(15000);
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
            return Models.TempHistoryResponse.parse(new JSONObject(body));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    static void saveThermalConfig(String base, String cookie, Models.ThermalConfig cfg) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/admin/thermal").openConnection();
            h.setRequestMethod("PUT");
            h.setConnectTimeout(8000);
            h.setReadTimeout(10000);
            h.setDoOutput(true);
            h.setRequestProperty("Content-Type", "application/json");
            h.setRequestProperty("X-RackLume", "1");
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            byte[] bytes = cfg.toJSON().toString().getBytes("UTF-8");
            OutputStream os = h.getOutputStream();
            os.write(bytes);
            os.close();
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    /** Sends on (runSec > 0: for that long), off or auto; answers after RackPilot read the plug back. */
    static void coolerCommand(String base, String cookie, String deviceId, String command, int runSec) throws Exception {
        JSONObject o = new JSONObject().put("command", command);
        if (runSec > 0) o.put("runSec", runSec);
        coolerCall("POST", base, cookie, deviceId, "/cooler", o);
    }

    static void coolerRule(String base, String cookie, String deviceId, JSONObject rule) throws Exception {
        coolerCall("PUT", base, cookie, deviceId, "/cooler/rule", rule);
    }

    private static void coolerCall(String method, String base, String cookie, String deviceId, String path, JSONObject payload) throws Exception {
        HttpURLConnection h = null;
        try {
            h = (HttpURLConnection) new URL(base + "/api/devices/" + URLEncoder.encode(deviceId, "UTF-8") + path).openConnection();
            h.setRequestMethod(method);
            h.setConnectTimeout(8000);
            h.setReadTimeout(30000);
            h.setDoOutput(true);
            h.setRequestProperty("Content-Type", "application/json");
            h.setRequestProperty("X-RackLume", "1");
            if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
            OutputStream os = h.getOutputStream();
            os.write(payload.toString().getBytes("UTF-8"));
            os.close();
            int code = h.getResponseCode();
            String body = readBody(h);
            if (code != 200) throw new ApiException(code, parseErr(body, code));
        } finally {
            if (h != null) h.disconnect();
        }
    }

    /** Long-lived SSE consumer for /api/stream with automatic reconnect. */
    static final class StreamClient {
        interface Listener {
            void onView(Models.ViewPayload view);
            void onState(boolean connected, String note);
            void onUnauthorized();
        }

        private final String base, cookie, board;
        private final Listener listener;
        private final AtomicBoolean stopped = new AtomicBoolean(false);
        private volatile HttpURLConnection activeConn;
        private Thread thread;

        StreamClient(String base, String cookie, String board, Listener listener) {
            this.base = base;
            this.cookie = cookie;
            this.board = board;
            this.listener = listener;
        }

        void start() {
            thread = new Thread(new Runnable() {
                @Override public void run() { loop(); }
            }, "racklume-sse");
            thread.start();
        }

        void stop() {
            stopped.set(true);
            HttpURLConnection c = activeConn;
            if (c != null) c.disconnect();
            if (thread != null) thread.interrupt();
        }

        private void loop() {
            long backoffMs = 1500;
            while (!stopped.get()) {
                HttpURLConnection h = null;
                try {
                    String u = base + "/api/stream";
                    if (board != null && !board.isEmpty()) u += "?board=" + URLEncoder.encode(board, "UTF-8");
                    h = (HttpURLConnection) new URL(u).openConnection();
                    activeConn = h;
                    h.setConnectTimeout(8000);
                    h.setReadTimeout(45000);
                    h.setRequestProperty("Accept", "text/event-stream");
                    if (cookie != null && !cookie.isEmpty()) h.setRequestProperty("Cookie", cookie);
                    int code = h.getResponseCode();
                    if (code == 401 || code == 403) {
                        listener.onUnauthorized();
                        return;
                    }
                    if (code != 200) throw new IOException("HTTP " + code);
                    listener.onState(true, "Live");
                    backoffMs = 1500;

                    BufferedReader br = new BufferedReader(new InputStreamReader(h.getInputStream(), "UTF-8"));
                    String eventName = "message";
                    StringBuilder data = new StringBuilder();
                    String line;
                    while (!stopped.get() && (line = br.readLine()) != null) {
                        if (line.isEmpty()) {
                            if (data.length() > 0) {
                                String payload = data.toString();
                                data.setLength(0);
                                if ("unauthorized".equals(eventName)) {
                                    listener.onUnauthorized();
                                    return;
                                } else if ("view".equals(eventName)) {
                                    try {
                                        Models.ViewPayload vp = Models.ViewPayload.parse(new JSONObject(payload));
                                        listener.onView(vp);
                                    } catch (Exception ignored) {}
                                }
                            }
                            eventName = "message";
                        } else if (line.startsWith("event:")) {
                            eventName = line.substring(6).trim();
                        } else if (line.startsWith("data:")) {
                            if (data.length() > 0) data.append('\n');
                            data.append(line.substring(5).trim());
                        }
                    }
                } catch (Exception e) {
                    if (stopped.get()) return;
                    listener.onState(false, "Reconnecting…");
                } finally {
                    activeConn = null;
                    if (h != null) h.disconnect();
                }
                if (stopped.get()) return;
                try { Thread.sleep(backoffMs); } catch (InterruptedException ie) { return; }
                backoffMs = Math.min(backoffMs * 2, 12000);
            }
        }
    }
}
