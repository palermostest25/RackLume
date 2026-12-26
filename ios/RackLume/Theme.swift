// SPDX-License-Identifier: MIT
import SwiftUI

enum RLTheme {
    static let bg         = Color(red: 0.043, green: 0.051, blue: 0.063) // #0B0D10
    static let surface    = Color(red: 0.078, green: 0.094, blue: 0.122) // #14181F
    static let surfaceAlt = Color(red: 0.106, green: 0.125, blue: 0.165) // #1B202A
    static let border     = Color(red: 0.157, green: 0.188, blue: 0.239) // #28303D
    static let text       = Color(red: 0.910, green: 0.918, blue: 0.929) // #E8EAED
    static let muted      = Color(red: 0.580, green: 0.608, blue: 0.659) // #949BA8
    static let dim        = Color(red: 0.400, green: 0.431, blue: 0.486) // #666E7C
    static let teal       = Color(red: 0.247, green: 0.722, blue: 0.659) // #3FB8A8
    static let ok         = Color(red: 0.298, green: 0.765, blue: 0.541) // #4CC38A
    static let warn       = Color(red: 0.941, green: 0.706, blue: 0.161) // #F0B429
    static let crit       = Color(red: 0.949, green: 0.329, blue: 0.357) // #F2545B
    static let stale      = Color(red: 0.490, green: 0.525, blue: 0.588) // #7D8696
    static let blue       = Color(red: 0.373, green: 0.659, blue: 1.000) // #5FA8FF
    static let warmGreen  = Color(red: 0.486, green: 0.769, blue: 0.416) // #7CC46A

    static func statusColor(_ status: String) -> Color {
        switch status {
        case "ok": return ok
        case "warning": return warn
        case "critical", "offline": return crit
        case "stale": return stale
        default: return muted
        }
    }

    static func statusLabel(_ status: String) -> String {
        switch status {
        case "ok": return "OK"
        case "warning": return "Warn"
        case "critical": return "Crit"
        case "offline": return "Offline"
        case "stale": return "Stale"
        default: return status.capitalized
        }
    }

    static func tempColor(_ valueC: Double, warn: Double? = nil, crit: Double? = nil, status: String? = nil) -> Color {
        if status == "critical" { return self.crit }
        if status == "warning" { return self.warn }
        if let c = crit, valueC >= c { return self.crit }
        if let w = warn, valueC >= w { return self.warn }
        if valueC >= 70 { return self.warn }
        if valueC >= 45 { return warmGreen }
        return teal
    }

    static func usageColor(_ pct: Double) -> Color {
        if pct >= 90 { return crit }
        if pct >= 78 { return warn }
        return teal
    }

    static func kindSymbol(_ kind: String, icon: String? = nil) -> String {
        switch icon ?? kind {
        case "server": return "server.rack"
        case "storage", "backup": return "externaldrive.fill"
        case "network", "router", "wifi": return "network"
        case "ups": return "bolt.batteryblock.fill"
        case "environment", "thermometer": return "thermometer.medium"
        case "bmc": return "cpu"
        case "cooler": return "snowflake"
        case "service": return "checklist"
        default: return "cube.fill"
        }
    }

    static func kindLabel(_ kind: String) -> String {
        switch kind {
        case "server": return "Server"
        case "storage": return "Storage"
        case "network": return "Network"
        case "ups": return "UPS"
        case "environment": return "Environment"
        case "bmc": return "BMC"
        case "service": return "Services"
        default: return "Device"
        }
    }

    static func formatTemp(_ valueC: Double, unit: String) -> String {
        if unit.uppercased() == "F" {
            let f = valueC * 9.0 / 5.0 + 32.0
            return String(format: "%.1f°F", f)
        }
        return String(format: "%.1f°C", valueC)
    }

    static func formatBytes(_ bytes: Double) -> String {
        guard bytes >= 0 else { return "0 B" }
        let units = ["B", "KB", "MB", "GB", "TB", "PB"]
        var v = bytes
        var idx = 0
        while v >= 1024 && idx < units.count - 1 {
            v /= 1024
            idx += 1
        }
        if v >= 100 || idx == 0 {
            return String(format: "%.0f %@", v, units[idx])
        }
        return String(format: "%.1f %@", v, units[idx])
    }

    static func formatBitsPerSec(_ bytesPerSec: Double) -> String {
        let bps = bytesPerSec * 8.0
        if bps >= 1e9 { return String(format: "%.2f Gbps", bps / 1e9) }
        if bps >= 1e6 { return String(format: "%.1f Mbps", bps / 1e6) }
        if bps >= 1e3 { return String(format: "%.0f Kbps", bps / 1e3) }
        return String(format: "%.0f bps", bps)
    }

    static func formatDuration(_ sec: Int) -> String {
        if sec < 60 { return "\(sec)s" }
        let m = sec / 60
        if m < 60 { return "\(m)m" }
        let h = m / 60
        let rm = m % 60
        if h < 24 { return rm == 0 ? "\(h)h" : "\(h)h \(rm)m" }
        let d = h / 24
        let rh = h % 24
        return rh == 0 ? "\(d)d" : "\(d)d \(rh)h"
    }

    static func formatAgo(_ iso: String, now: Date = Date()) -> String {
        guard let dt = parseISO(iso) else { return "" }
        let sec = max(0, Int(now.timeIntervalSince(dt)))
        if sec < 5 { return "just now" }
        if sec < 60 { return "\(sec)s ago" }
        if sec < 3600 { return "\(sec / 60)m ago" }
        if sec < 86400 { return "\(sec / 3600)h ago" }
        return "\(sec / 86400)d ago"
    }

    static func parseISO(_ iso: String) -> Date? {
        let f1 = ISO8601DateFormatter()
        f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = f1.date(from: iso) { return d }
        let f2 = ISO8601DateFormatter()
        f2.formatOptions = [.withInternetDateTime]
        return f2.date(from: iso)
    }
}

struct StatusPill: View {
    let status: String
    var body: some View {
        let c = RLTheme.statusColor(status)
        Text(RLTheme.statusLabel(status))
            .font(.caption2.weight(.bold))
            .foregroundStyle(c)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(c.opacity(0.16), in: Capsule())
            .overlay(Capsule().stroke(c.opacity(0.4), lineWidth: 1))
    }
}

struct MetricProgressBar: View {
    let label: String
    let valueText: String
    let percent: Double
    let color: Color

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(label).font(.caption).foregroundStyle(RLTheme.muted)
                Spacer()
                Text(valueText).font(.caption.monospacedDigit().weight(.semibold)).foregroundStyle(RLTheme.text)
            }
            GeometryReader { geo in
                let w = max(0, min(1, percent / 100.0)) * geo.size.width
                ZStack(alignment: .leading) {
                    RoundedRectangle(cornerRadius: 3).fill(Color.white.opacity(0.08))
                    RoundedRectangle(cornerRadius: 3).fill(color).frame(width: w)
                }
            }
            .frame(height: 5)
        }
    }
}
