// SPDX-License-Identifier: MIT
package app.racklume.mobile;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Map;

/** Typed models parsed from RackLume's /api/view, /api/devices/{id}, and /api/session JSON. */
final class Models {
    private Models() {}

    static Double optDouble(JSONObject o, String k) {
        if (o == null || !o.has(k) || o.isNull(k)) return null;
        double v = o.optDouble(k, Double.NaN);
        return Double.isNaN(v) ? null : v;
    }

    static Integer optInt(JSONObject o, String k) {
        if (o == null || !o.has(k) || o.isNull(k)) return null;
        return o.optInt(k);
    }

    static Long optLong(JSONObject o, String k) {
        if (o == null || !o.has(k) || o.isNull(k)) return null;
        return o.optLong(k);
    }

    static String optStr(JSONObject o, String k) {
        if (o == null || !o.has(k) || o.isNull(k)) return null;
        String s = o.optString(k, null);
        return (s == null || s.isEmpty()) ? null : s;
    }

    static final class SessionInfo {
        boolean setupRequired;
        String siteName;
        String theme;
        String version;
        String role;
        String displayId;

        static SessionInfo parse(JSONObject o) {
            SessionInfo s = new SessionInfo();
            s.setupRequired = o.optBoolean("setupRequired", false);
            s.siteName = o.optString("siteName", "RackLume");
            s.theme = o.optString("theme", "dark");
            s.version = o.optString("version", "");
            s.role = optStr(o, "role");
            s.displayId = optStr(o, "displayId");
            return s;
        }
    }

    static final class Reason {
        String code, severity, text;
        static Reason parse(JSONObject o) {
            Reason r = new Reason();
            r.code = o.optString("code", "");
            r.severity = o.optString("severity", "info");
            r.text = o.optString("text", "");
            return r;
        }
    }

    static final class Sensor {
        String id, label, role, unit, source, status, group;
        Double value, warn, crit;
        boolean valid, hidden;
        static Sensor parse(JSONObject o) {
            Sensor s = new Sensor();
            s.id = o.optString("id", "");
            s.label = o.optString("label", "");
            s.role = o.optString("role", "");
            s.unit = o.optString("unit", "");
            s.source = o.optString("source", "");
            s.status = optStr(o, "status");
            s.group = optStr(o, "group");
            s.value = optDouble(o, "value");
            s.warn = optDouble(o, "warn");
            s.crit = optDouble(o, "crit");
            s.valid = o.optBoolean("valid", false);
            s.hidden = o.optBoolean("hidden", false);
            return s;
        }
    }

    static final class Usage {
        double used, total;
        Double percent;
        double pct() {
            if (percent != null) return percent;
            return total > 0 ? (used / total) * 100.0 : 0.0;
        }
        static Usage parse(JSONObject o) {
            if (o == null) return null;
            Usage u = new Usage();
            u.used = o.optDouble("used", 0);
            u.total = o.optDouble("total", 0);
            u.percent = optDouble(o, "percent");
            return u;
        }
    }

    static final class Volume {
        String id, name, kind, health, status;
        Usage usage;
        boolean shared;
        static Volume parse(JSONObject o) {
            Volume v = new Volume();
            v.id = o.optString("id", "");
            v.name = o.optString("name", "");
            v.kind = o.optString("kind", "");
            v.health = optStr(o, "health");
            v.status = o.optString("status", "ok");
            v.usage = Usage.parse(o.optJSONObject("usage"));
            v.shared = o.optBoolean("shared", false);
            return v;
        }
    }

    static final class Disk {
        String id, device, model, serial, type, health, status, pool;
        Double sizeBytes, temperature;
        static Disk parse(JSONObject o) {
            Disk d = new Disk();
            d.id = o.optString("id", "");
            d.device = o.optString("device", "");
            d.model = optStr(o, "model");
            d.serial = optStr(o, "serial");
            d.type = optStr(o, "type");
            d.health = optStr(o, "health");
            d.status = o.optString("status", "ok");
            d.pool = optStr(o, "pool");
            d.sizeBytes = optDouble(o, "sizeBytes");
            d.temperature = optDouble(o, "temperature");
            return d;
        }
    }

    static final class UPS {
        boolean onBattery, lowBattery;
        String statusText;
        Double charge, runtimeSec, loadPercent, inputV, outputV;
        static UPS parse(JSONObject o) {
            if (o == null) return null;
            UPS u = new UPS();
            u.onBattery = o.optBoolean("onBattery", false);
            u.lowBattery = o.optBoolean("lowBattery", false);
            u.statusText = o.optString("statusText", "");
            u.charge = optDouble(o, "charge");
            u.runtimeSec = optDouble(o, "runtimeSec");
            u.loadPercent = optDouble(o, "loadPercent");
            u.inputV = optDouble(o, "inputV");
            u.outputV = optDouble(o, "outputV");
            return u;
        }
    }

    /** A rack cooler switched by RackPilot. {@code on} is null when its state isn't known right now. */
    static final class Cooler {
        Boolean on;
        String mode, reason, temperatureAt, onSince, minOnUntil, runUntil, autoPausedUntil;
        boolean canControl, canTimer, canConfigure, autoBlocked, temperatureOld;
        Boolean autoEnabled;
        int minOnSec;
        Double powerW, todayWh, monthWh, temperatureC, onAboveC, offAtOrBelowC;

        static Cooler parse(JSONObject o) {
            if (o == null) return null;
            Cooler c = new Cooler();
            c.on = !o.has("on") || o.isNull("on") ? null : (Boolean) o.optBoolean("on");
            c.mode = o.optString("mode", "");
            c.canControl = o.optBoolean("canControl", false);
            c.canTimer = o.optBoolean("canTimer", false);
            c.canConfigure = o.optBoolean("canConfigure", false);
            c.autoBlocked = o.optBoolean("autoBlocked", false);
            c.autoEnabled = !o.has("autoEnabled") || o.isNull("autoEnabled") ? null : (Boolean) o.optBoolean("autoEnabled");
            c.minOnSec = o.optInt("minOnSec", 0);
            c.runUntil = optStr(o, "runUntil");
            c.reason = optStr(o, "reason");
            c.powerW = optDouble(o, "powerW");
            c.todayWh = optDouble(o, "todayWh");
            c.monthWh = optDouble(o, "monthWh");
            c.temperatureC = optDouble(o, "temperatureC");
            c.temperatureAt = optStr(o, "temperatureAt");
            c.temperatureOld = o.optBoolean("temperatureOld", false);
            c.onAboveC = optDouble(o, "onAboveC");
            c.offAtOrBelowC = optDouble(o, "offAtOrBelowC");
            c.onSince = optStr(o, "onSince");
            c.minOnUntil = optStr(o, "minOnUntil");
            c.autoPausedUntil = optStr(o, "autoPausedUntil");
            return c;
        }

        String stateText() { return on == null ? "Unknown" : on ? "On" : "Off"; }
        int color() { return on == null ? Theme.MUTED : on ? Theme.TEAL : Theme.TEXT; }

        /** One line on what the temperature rule will do. */
        String autoLine() {
            if (autoEnabled == null) return null;
            if (!autoEnabled) return "Automatic is off: it only runs when you turn it on";
            if (autoBlocked) return "Automatic can't act: RackPilot's master switch is off";
            if (autoPausedUntil != null && Theme.parseIsoMillis(autoPausedUntil) > System.currentTimeMillis()) return "Automatic is paused after you turned it off";
            StringBuilder b = new StringBuilder("Automatic is on");
            if (onAboveC != null) b.append(": starts above ").append(num(onAboveC)).append(" °C");
            if (minOnSec > 0) b.append(", runs at least ").append(Theme.formatDuration(minOnSec));
            return b.toString();
        }

        static String num(double v) { return v == Math.rint(v) ? String.valueOf((long) v) : String.valueOf(v); }

        /** "On · automatic · 212 W" */
        String line() {
            StringBuilder b = new StringBuilder(stateText());
            if ("auto".equals(mode)) b.append(" · automatic");
            else if (!mode.isEmpty()) b.append(" · manual");
            if (powerW != null) b.append(" · ").append(Math.round(powerW)).append(" W");
            return b.toString();
        }
    }

    static final class CoolerSummary {
        String deviceId, name, status;
        Cooler cooler;
        static CoolerSummary parse(JSONObject o) {
            if (o == null) return null;
            CoolerSummary s = new CoolerSummary();
            s.deviceId = o.optString("deviceId", "");
            s.name = o.optString("name", "Cooler");
            s.status = o.optString("status", "ok");
            s.cooler = Cooler.parse(o);
            return s;
        }
    }

    static final class Port {
        int n;
        String name;
        boolean up, poe, uplink, sfp, disabled;
        Double speedMbps, rateBps;
        static Port parse(JSONObject o) {
            Port p = new Port();
            p.n = o.optInt("n", 0);
            p.name = optStr(o, "name");
            p.up = o.optBoolean("up", false);
            p.poe = o.optBoolean("poe", false);
            p.uplink = o.optBoolean("uplink", false);
            p.sfp = o.optBoolean("sfp", false);
            p.disabled = o.optBoolean("disabled", false);
            p.speedMbps = optDouble(o, "speedMbps");
            p.rateBps = optDouble(o, "rateBps");
            return p;
        }
    }

    static final class NetworkInfo {
        int portsUp, portsTotal;
        Double inBps, outBps, errors, latencyMs, poeW;
        Integer clients;
        String uplink, wan, wanIp, isp;
        List<Port> ports = new ArrayList<>();
        static NetworkInfo parse(JSONObject o) {
            if (o == null) return null;
            NetworkInfo n = new NetworkInfo();
            n.portsUp = o.optInt("portsUp", 0);
            n.portsTotal = o.optInt("portsTotal", 0);
            n.inBps = optDouble(o, "inBps");
            n.outBps = optDouble(o, "outBps");
            n.errors = optDouble(o, "errors");
            n.latencyMs = optDouble(o, "latencyMs");
            n.poeW = optDouble(o, "poeW");
            n.clients = optInt(o, "clients");
            n.uplink = optStr(o, "uplink");
            n.wan = optStr(o, "wan");
            n.wanIp = optStr(o, "wanIp");
            n.isp = optStr(o, "isp");
            JSONArray pa = o.optJSONArray("ports");
            if (pa != null) for (int i = 0; i < pa.length(); i++) {
                JSONObject po = pa.optJSONObject(i);
                if (po != null) n.ports.add(Port.parse(po));
            }
            return n;
        }
    }

    static final class Guest {
        String id, name, type, status, detail;
        Double cpu, mem, memUsed;
        static Guest parse(JSONObject o) {
            Guest g = new Guest();
            g.id = o.optString("id", "");
            g.name = o.optString("name", "");
            g.type = o.optString("type", "vm");
            g.status = o.optString("status", "");
            g.detail = optStr(o, "detail");
            g.cpu = optDouble(o, "cpu");
            g.mem = optDouble(o, "mem");
            g.memUsed = optDouble(o, "memUsed");
            return g;
        }
    }

    static final class Check {
        String id, name, group, status, text, url, since;
        Double latencyMs, certDays;
        static Check parse(JSONObject o) {
            Check c = new Check();
            c.id = o.optString("id", "");
            c.name = o.optString("name", "");
            c.group = optStr(o, "group");
            c.status = o.optString("status", "ok");
            c.text = optStr(o, "text");
            c.url = optStr(o, "url");
            c.since = optStr(o, "since");
            c.latencyMs = optDouble(o, "latencyMs");
            c.certDays = optDouble(o, "certDays");
            return c;
        }
    }

    static final class Link {
        String label, url;
        static Link parse(JSONObject o) {
            Link l = new Link();
            l.label = o.optString("label", "");
            l.url = o.optString("url", "");
            return l;
        }
    }

    static final class Fact {
        String label, value;
        static Fact parse(JSONObject o) {
            Fact f = new Fact();
            f.label = o.optString("label", "");
            f.value = o.optString("value", "");
            return f;
        }
    }

    static final class SourceRef {
        String integration, type, detail, lastSeen;
        static SourceRef parse(JSONObject o) {
            SourceRef s = new SourceRef();
            s.integration = o.optString("integration", "");
            s.type = o.optString("type", "");
            s.detail = optStr(o, "detail");
            s.lastSeen = o.optString("lastSeen", "");
            return s;
        }
    }

    static final class Count {
        int running, total;
        static Count parse(JSONObject o) {
            if (o == null) return null;
            Count c = new Count();
            c.running = o.optInt("running", 0);
            c.total = o.optInt("total", 0);
            return c;
        }
    }

    static final class DiskSummary {
        int count, problems;
        Double hottest;
        static DiskSummary parse(JSONObject o) {
            if (o == null) return null;
            DiskSummary d = new DiskSummary();
            d.count = o.optInt("count", 0);
            d.problems = o.optInt("problems", 0);
            d.hottest = optDouble(o, "hottest");
            return d;
        }
    }

    static final class Device {
        String id, name, kind, subtitle, icon, location, status, lastSeen, primarySensor, link;
        String guestDots, appDots;
        Double cpu, powerW, humidity;
        Integer cpuCount;
        Long uptimeSec;
        Usage memory, swap;
        UPS ups;
        Cooler cooler;
        NetworkInfo network;
        Count guests, apps;
        DiskSummary diskSummary;
        List<Reason> reasons = new ArrayList<>();
        List<Sensor> temps = new ArrayList<>();
        List<Sensor> fans = new ArrayList<>();
        List<Sensor> power = new ArrayList<>();
        List<Sensor> other = new ArrayList<>();
        List<Volume> volumes = new ArrayList<>();
        List<Disk> disks = new ArrayList<>();
        List<Guest> guestList = new ArrayList<>();
        List<Check> checks = new ArrayList<>();
        List<Fact> facts = new ArrayList<>();
        List<SourceRef> sources = new ArrayList<>();
        Map<String, double[]> spark = new HashMap<>();

        Sensor primaryTempSensor() {
            if (primarySensor != null) {
                for (Sensor s : temps) if (primarySensor.equals(s.id) && s.valid && s.value != null) return s;
            }
            Sensor best = null;
            for (Sensor s : temps) {
                if (!s.valid || s.value == null) continue;
                if (best == null || s.value > best.value) best = s;
            }
            return best;
        }

        static Device parse(JSONObject o) {
            Device d = new Device();
            d.id = o.optString("id", "");
            d.name = o.optString("name", "");
            d.kind = o.optString("kind", "other");
            d.subtitle = optStr(o, "subtitle");
            d.icon = optStr(o, "icon");
            d.location = optStr(o, "location");
            d.status = o.optString("status", "unknown");
            d.lastSeen = o.optString("lastSeen", "");
            d.primarySensor = optStr(o, "primarySensor");
            d.link = optStr(o, "link");
            d.guestDots = optStr(o, "guestDots");
            d.appDots = optStr(o, "appDots");
            d.cpu = optDouble(o, "cpu");
            d.cpuCount = optInt(o, "cpuCount");
            d.powerW = optDouble(o, "powerW");
            d.humidity = optDouble(o, "humidity");
            d.uptimeSec = optLong(o, "uptimeSec");
            d.memory = Usage.parse(o.optJSONObject("memory"));
            d.swap = Usage.parse(o.optJSONObject("swap"));
            d.ups = UPS.parse(o.optJSONObject("ups"));
            d.cooler = Cooler.parse(o.optJSONObject("cooler"));
            d.network = NetworkInfo.parse(o.optJSONObject("network"));
            d.guests = Count.parse(o.optJSONObject("guests"));
            d.apps = Count.parse(o.optJSONObject("apps"));
            d.diskSummary = DiskSummary.parse(o.optJSONObject("diskSummary"));

            parseReasons(o.optJSONArray("reasons"), d.reasons);
            parseSensors(o.optJSONArray("temps"), d.temps);
            parseSensors(o.optJSONArray("fans"), d.fans);
            parseSensors(o.optJSONArray("power"), d.power);
            parseSensors(o.optJSONArray("other"), d.other);

            JSONArray va = o.optJSONArray("volumes");
            if (va != null) for (int i = 0; i < va.length(); i++) {
                JSONObject x = va.optJSONObject(i); if (x != null) d.volumes.add(Volume.parse(x));
            }
            JSONArray da = o.optJSONArray("disks");
            if (da != null) for (int i = 0; i < da.length(); i++) {
                JSONObject x = da.optJSONObject(i); if (x != null) d.disks.add(Disk.parse(x));
            }
            JSONArray ga = o.optJSONArray("guestList");
            if (ga != null) for (int i = 0; i < ga.length(); i++) {
                JSONObject x = ga.optJSONObject(i); if (x != null) d.guestList.add(Guest.parse(x));
            }
            JSONArray ca = o.optJSONArray("checks");
            if (ca != null) for (int i = 0; i < ca.length(); i++) {
                JSONObject x = ca.optJSONObject(i); if (x != null) d.checks.add(Check.parse(x));
            }
            JSONArray fa = o.optJSONArray("facts");
            if (fa != null) for (int i = 0; i < fa.length(); i++) {
                JSONObject x = fa.optJSONObject(i); if (x != null) d.facts.add(Fact.parse(x));
            }
            JSONArray sa = o.optJSONArray("sources");
            if (sa != null) for (int i = 0; i < sa.length(); i++) {
                JSONObject x = sa.optJSONObject(i); if (x != null) d.sources.add(SourceRef.parse(x));
            }
            JSONObject sp = o.optJSONObject("spark");
            if (sp != null) {
                Iterator<String> keys = sp.keys();
                while (keys.hasNext()) {
                    String k = keys.next();
                    JSONArray arr = sp.optJSONArray(k);
                    if (arr != null && arr.length() > 0) {
                        double[] vals = new double[arr.length()];
                        for (int i = 0; i < arr.length(); i++) vals[i] = arr.optDouble(i, 0);
                        d.spark.put(k, vals);
                    }
                }
            }
            return d;
        }

        private static void parseReasons(JSONArray a, List<Reason> out) {
            if (a == null) return;
            for (int i = 0; i < a.length(); i++) {
                JSONObject x = a.optJSONObject(i); if (x != null) out.add(Reason.parse(x));
            }
        }

        private static void parseSensors(JSONArray a, List<Sensor> out) {
            if (a == null) return;
            for (int i = 0; i < a.length(); i++) {
                JSONObject x = a.optJSONObject(i); if (x != null) out.add(Sensor.parse(x));
            }
        }
    }

    static final class Reading {
        String label, unit, status, deviceId;
        double value;
        boolean stale;
        static Reading parse(JSONObject o) {
            if (o == null) return null;
            Reading r = new Reading();
            r.label = o.optString("label", "");
            r.unit = o.optString("unit", "");
            r.status = o.optString("status", "ok");
            r.deviceId = optStr(o, "deviceId");
            r.value = o.optDouble("value", 0);
            r.stale = o.optBoolean("stale", false);
            return r;
        }
    }

    static final class TempPoint {
        String label, status;
        double value;
        Double warn, crit;
        static TempPoint parse(JSONObject o) {
            if (o == null) return null;
            TempPoint t = new TempPoint();
            t.label = o.optString("label", "");
            t.status = o.optString("status", "ok");
            t.value = o.optDouble("value", 0);
            t.warn = optDouble(o, "warn");
            t.crit = optDouble(o, "crit");
            return t;
        }
    }

    static final class ThermalRow {
        String deviceId, name, kind, status;
        boolean stale;
        TempPoint cpu, disk, air;
        int disks;
        static ThermalRow parse(JSONObject o) {
            ThermalRow r = new ThermalRow();
            r.deviceId = o.optString("deviceId", "");
            r.name = o.optString("name", "");
            r.kind = o.optString("kind", "");
            r.status = o.optString("status", "ok");
            r.stale = o.optBoolean("stale", false);
            r.cpu = TempPoint.parse(o.optJSONObject("cpu"));
            r.disk = TempPoint.parse(o.optJSONObject("disk"));
            r.air = TempPoint.parse(o.optJSONObject("air"));
            r.disks = o.optInt("disks", 0);
            return r;
        }
    }

    static final class UpsSummary {
        String name, text, status, deviceId;
        Double charge, runtimeSec;
        static UpsSummary parse(JSONObject o) {
            if (o == null) return null;
            UpsSummary u = new UpsSummary();
            u.name = o.optString("name", "UPS");
            u.text = o.optString("text", "");
            u.status = o.optString("status", "ok");
            u.deviceId = o.optString("deviceId", "");
            u.charge = optDouble(o, "charge");
            u.runtimeSec = optDouble(o, "runtimeSec");
            return u;
        }
    }

    static final class WanSummary {
        String deviceId, name, state, ip, isp, status;
        Double latencyMs, inBps, outBps;
        Integer clients;
        static WanSummary parse(JSONObject o) {
            if (o == null) return null;
            WanSummary w = new WanSummary();
            w.deviceId = o.optString("deviceId", "");
            w.name = o.optString("name", "WAN");
            w.state = o.optString("state", "");
            w.ip = optStr(o, "ip");
            w.isp = optStr(o, "isp");
            w.status = o.optString("status", "ok");
            w.latencyMs = optDouble(o, "latencyMs");
            w.inBps = optDouble(o, "inBps");
            w.outBps = optDouble(o, "outBps");
            w.clients = optInt(o, "clients");
            return w;
        }
    }

    static final class ProblemItem {
        String deviceId, name, status, text;
        static ProblemItem parse(JSONObject o) {
            ProblemItem p = new ProblemItem();
            p.deviceId = o.optString("deviceId", "");
            p.name = o.optString("name", "");
            p.status = o.optString("status", "warning");
            p.text = o.optString("text", "");
            return p;
        }
    }

    static final class Summary {
        int total, online, warning, critical, stale, offline;
        Reading ambient, humidity, hottest;
        UpsSummary ups;
        WanSummary wan;
        CoolerSummary cooler;
        List<ProblemItem> problems = new ArrayList<>();
        List<ThermalRow> thermal = new ArrayList<>();

        static Summary parse(JSONObject o) {
            Summary s = new Summary();
            if (o == null) return s;
            s.total = o.optInt("total", 0);
            s.online = o.optInt("online", 0);
            s.warning = o.optInt("warning", 0);
            s.critical = o.optInt("critical", 0);
            s.stale = o.optInt("stale", 0);
            s.offline = o.optInt("offline", 0);
            s.ambient = Reading.parse(o.optJSONObject("ambient"));
            s.humidity = Reading.parse(o.optJSONObject("humidity"));
            s.hottest = Reading.parse(o.optJSONObject("hottest"));
            s.ups = UpsSummary.parse(o.optJSONObject("ups"));
            s.wan = WanSummary.parse(o.optJSONObject("wan"));
            s.cooler = CoolerSummary.parse(o.optJSONObject("cooler"));
            JSONArray pa = o.optJSONArray("problems");
            if (pa != null) for (int i = 0; i < pa.length(); i++) {
                JSONObject x = pa.optJSONObject(i); if (x != null) s.problems.add(ProblemItem.parse(x));
            }
            JSONArray ta = o.optJSONArray("thermal");
            if (ta != null) for (int i = 0; i < ta.length(); i++) {
                JSONObject x = ta.optJSONObject(i); if (x != null) s.thermal.add(ThermalRow.parse(x));
            }
            return s;
        }
    }

    static final class BoardRef {
        String id, name;
        static BoardRef parse(JSONObject o) {
            BoardRef b = new BoardRef();
            b.id = o.optString("id", "");
            b.name = o.optString("name", "");
            return b;
        }
    }

    static final class RackSlot {
        String id, deviceId, label, style;
        int u, height;
        static RackSlot parse(JSONObject o) {
            RackSlot s = new RackSlot();
            s.id = o.optString("id", "");
            s.deviceId = optStr(o, "deviceId");
            s.label = optStr(o, "label");
            s.style = optStr(o, "style");
            s.u = o.optInt("u", 1);
            s.height = Math.max(1, o.optInt("height", 1));
            return s;
        }
    }

    static final class Rack {
        String id, name;
        int units;
        List<RackSlot> slots = new ArrayList<>();
        static Rack parse(JSONObject o) {
            if (o == null) return null;
            Rack r = new Rack();
            r.id = o.optString("id", "");
            r.name = o.optString("name", "Rack");
            r.units = o.optInt("units", 12);
            JSONArray sa = o.optJSONArray("slots");
            if (sa != null) for (int i = 0; i < sa.length(); i++) {
                JSONObject x = sa.optJSONObject(i); if (x != null) r.slots.add(RackSlot.parse(x));
            }
            return r;
        }
    }

    static final class ThermalConfig {
        int retentionHours = 24;
        int sampleIntervalSec = 60;
        int defaultWindowHours = 24;
        String defaultMode = "simple";
        String groupBy = "device";
        boolean includeDrives = true;
        boolean includeHidden = false;
        boolean showThresholds = true;
        boolean tvCycleBoards = true;
        int tvRotateSec = 25;
        List<String> pinnedSensors = new ArrayList<>();
        List<String> hiddenSensors = new ArrayList<>();
        List<String> tvCycleList = new ArrayList<>();

        static ThermalConfig parse(JSONObject o) {
            ThermalConfig c = new ThermalConfig();
            if (o == null) return c;
            c.retentionHours = o.optInt("retentionHours", 24);
            c.sampleIntervalSec = o.optInt("sampleIntervalSec", 60);
            c.defaultWindowHours = o.optInt("defaultWindowHours", 24);
            c.defaultMode = o.optString("defaultMode", "simple");
            c.groupBy = o.optString("groupBy", "device");
            c.includeDrives = o.optBoolean("includeDrives", true);
            c.includeHidden = o.optBoolean("includeHidden", false);
            c.showThresholds = o.optBoolean("showThresholds", true);
            c.tvCycleBoards = o.optBoolean("tvCycleBoards", true);
            c.tvRotateSec = o.optInt("tvRotateSec", 25);
            parseStrList(o.optJSONArray("pinnedSensors"), c.pinnedSensors);
            parseStrList(o.optJSONArray("hiddenSensors"), c.hiddenSensors);
            parseStrList(o.optJSONArray("tvCycleList"), c.tvCycleList);
            return c;
        }

        private static void parseStrList(JSONArray a, List<String> out) {
            if (a == null) return;
            for (int i = 0; i < a.length(); i++) {
                String s = a.optString(i, "");
                if (!s.isEmpty()) out.add(s);
            }
        }

        JSONObject toJSON() throws Exception {
            JSONObject o = new JSONObject();
            o.put("retentionHours", retentionHours);
            o.put("sampleIntervalSec", sampleIntervalSec);
            o.put("defaultWindowHours", defaultWindowHours);
            o.put("defaultMode", defaultMode);
            o.put("groupBy", groupBy);
            o.put("includeDrives", includeDrives);
            o.put("includeHidden", includeHidden);
            o.put("showThresholds", showThresholds);
            o.put("tvCycleBoards", tvCycleBoards);
            o.put("tvRotateSec", tvRotateSec);
            if (!pinnedSensors.isEmpty()) o.put("pinnedSensors", new JSONArray(pinnedSensors));
            if (!hiddenSensors.isEmpty()) o.put("hiddenSensors", new JSONArray(hiddenSensors));
            if (!tvCycleList.isEmpty()) o.put("tvCycleList", new JSONArray(tvCycleList));
            return o;
        }
    }

    static final class TempSample {
        long t;
        double v;
        static TempSample parse(JSONObject o) {
            TempSample s = new TempSample();
            s.t = o.optLong("t", 0);
            s.v = o.optDouble("v", 0);
            return s;
        }
    }

    static final class TempSeries {
        String key, deviceId, deviceName, deviceKind, sensorId, label, role, status;
        boolean primary, hidden, pinned;
        Double warn, crit, current, min, max, avg, delta;
        List<TempSample> points = new ArrayList<>();

        static TempSeries parse(JSONObject o) {
            TempSeries s = new TempSeries();
            s.key = o.optString("key", "");
            s.deviceId = o.optString("deviceId", "");
            s.deviceName = o.optString("deviceName", "");
            s.deviceKind = o.optString("deviceKind", "");
            s.sensorId = o.optString("sensorId", "");
            s.label = o.optString("label", "");
            s.role = o.optString("role", "");
            s.status = o.optString("status", "ok");
            s.primary = o.optBoolean("primary", false);
            s.hidden = o.optBoolean("hidden", false);
            s.pinned = o.optBoolean("pinned", false);
            s.warn = optDouble(o, "warn");
            s.crit = optDouble(o, "crit");
            s.current = optDouble(o, "current");
            s.min = optDouble(o, "min");
            s.max = optDouble(o, "max");
            s.avg = optDouble(o, "avg");
            s.delta = optDouble(o, "delta");
            JSONArray pa = o.optJSONArray("points");
            if (pa != null) for (int i = 0; i < pa.length(); i++) {
                JSONObject x = pa.optJSONObject(i); if (x != null) s.points.add(TempSample.parse(x));
            }
            return s;
        }
    }

    static final class TempHistoryResponse {
        long from, to;
        int hours, retentionHours, sampleIntervalSec;
        String mode;
        List<TempSeries> series = new ArrayList<>();
        int totalSensors;
        ThermalConfig config = new ThermalConfig();

        static TempHistoryResponse parse(JSONObject o) {
            TempHistoryResponse r = new TempHistoryResponse();
            r.from = o.optLong("from", 0);
            r.to = o.optLong("to", 0);
            r.hours = o.optInt("hours", 24);
            r.retentionHours = o.optInt("retentionHours", 24);
            r.sampleIntervalSec = o.optInt("sampleIntervalSec", 60);
            r.mode = o.optString("mode", "simple");
            JSONArray sa = o.optJSONArray("series");
            if (sa != null) for (int i = 0; i < sa.length(); i++) {
                JSONObject x = sa.optJSONObject(i); if (x != null) r.series.add(TempSeries.parse(x));
            }
            JSONArray all = o.optJSONArray("allSensors");
            r.totalSensors = all != null ? all.length() : r.series.size();
            r.config = ThermalConfig.parse(o.optJSONObject("config"));
            return r;
        }
    }

    static final class ViewPayload {
        String at, site, role, tempUnit, boardId, boardName, boardLayout;
        boolean demo;
        ThermalConfig thermal = new ThermalConfig();
        List<BoardRef> boards = new ArrayList<>();
        List<Device> devices = new ArrayList<>();
        Summary summary = new Summary();
        Rack rack;
        List<Link> links = new ArrayList<>();
        int sourcesTotal;
        List<String> failedSources = new ArrayList<>();

        Device findDevice(String id) {
            if (id == null) return null;
            for (Device d : devices) if (id.equals(d.id)) return d;
            return null;
        }

        static ViewPayload parse(JSONObject o) {
            ViewPayload v = new ViewPayload();
            v.at = o.optString("at", "");
            v.site = o.optString("site", "RackLume");
            v.role = o.optString("role", "");
            v.demo = o.optBoolean("demo", false);
            JSONObject st = o.optJSONObject("settings");
            v.tempUnit = st != null ? st.optString("tempUnit", "C") : "C";
            if (st != null && st.has("thermal")) v.thermal = ThermalConfig.parse(st.optJSONObject("thermal"));
            JSONObject bd = o.optJSONObject("board");
            if (bd != null) {
                v.boardId = bd.optString("id", "");
                v.boardName = bd.optString("name", "");
                v.boardLayout = bd.optString("layout", "grid");
            }
            JSONArray ba = o.optJSONArray("boards");
            if (ba != null) for (int i = 0; i < ba.length(); i++) {
                JSONObject x = ba.optJSONObject(i); if (x != null) v.boards.add(BoardRef.parse(x));
            }
            JSONArray da = o.optJSONArray("devices");
            if (da != null) for (int i = 0; i < da.length(); i++) {
                JSONObject x = da.optJSONObject(i); if (x != null) v.devices.add(Device.parse(x));
            }
            v.summary = Summary.parse(o.optJSONObject("summary"));
            v.rack = Rack.parse(o.optJSONObject("rack"));
            JSONArray la = o.optJSONArray("links");
            if (la != null) for (int i = 0; i < la.length(); i++) {
                JSONObject x = la.optJSONObject(i); if (x != null) v.links.add(Link.parse(x));
            }
            JSONObject src = o.optJSONObject("sources");
            if (src != null) {
                v.sourcesTotal = src.optInt("total", 0);
                JSONArray fa = src.optJSONArray("failed");
                if (fa != null) for (int i = 0; i < fa.length(); i++) {
                    String fs = fa.optString(i, "");
                    if (!fs.isEmpty()) v.failedSources.add(fs);
                }
            }
            return v;
        }
    }

    static final class HistoryPoint {
        long t;
        Double temp, cpu, mem, powerW, netBps, latencyMs, load, ambient, disk;
        static HistoryPoint parse(JSONObject o) {
            HistoryPoint p = new HistoryPoint();
            p.t = o.optLong("t", 0);
            p.temp = optDouble(o, "temp");
            p.cpu = optDouble(o, "cpu");
            p.mem = optDouble(o, "mem");
            p.powerW = optDouble(o, "powerW");
            p.netBps = optDouble(o, "netBps");
            p.latencyMs = optDouble(o, "latencyMs");
            p.load = optDouble(o, "load");
            p.ambient = optDouble(o, "ambient");
            p.disk = optDouble(o, "disk");
            return p;
        }
    }

    static final class DeviceDetail {
        Device device;
        List<HistoryPoint> history = new ArrayList<>();
        List<TempSeries> tempSeries = new ArrayList<>();
        int hours = 24;
        int retentionHours = 24;
        boolean canControl;
        List<SourceRef> sources = new ArrayList<>();
        String link;

        static DeviceDetail parse(JSONObject o) {
            DeviceDetail dd = new DeviceDetail();
            JSONObject dev = o.optJSONObject("device");
            if (dev != null) dd.device = Device.parse(dev);
            dd.link = optStr(o, "link");
            dd.canControl = o.optBoolean("canControl", false);
            dd.hours = o.optInt("hours", 24);
            dd.retentionHours = o.optInt("retentionHours", 24);
            JSONArray ha = o.optJSONArray("history");
            if (ha != null) for (int i = 0; i < ha.length(); i++) {
                JSONObject x = ha.optJSONObject(i); if (x != null) dd.history.add(HistoryPoint.parse(x));
            }
            JSONArray ta = o.optJSONArray("tempSeries");
            if (ta != null) for (int i = 0; i < ta.length(); i++) {
                JSONObject x = ta.optJSONObject(i); if (x != null) dd.tempSeries.add(TempSeries.parse(x));
            }
            JSONArray sa = o.optJSONArray("sources");
            if (sa != null) for (int i = 0; i < sa.length(); i++) {
                JSONObject x = sa.optJSONObject(i); if (x != null) dd.sources.add(SourceRef.parse(x));
            }
            return dd;
        }
    }
}
