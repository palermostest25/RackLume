// SPDX-License-Identifier: MIT
import Charts
import SwiftUI

struct OverviewView: View {
    @EnvironmentObject private var store: RackLumeStore
    @Binding var selectedTab: Int

    var body: some View {
        NavigationStack {
            ScrollView {
                if let view = store.view {
                    LazyVStack(alignment: .leading, spacing: 12) {
                        summaryStrip(view.summary)
                        tempGraphsCTA(view)

                        if let probs = view.summary.problems, !probs.isEmpty {
                            problemBanner(probs, criticalCount: view.summary.critical)
                        }

                        ForEach(view.devices) { device in
                            NavigationLink(value: device.id) {
                                DeviceCardView(device: device, tempUnit: store.effectiveTempUnit)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(14)
                } else {
                    VStack(spacing: 12) {
                        ProgressView().tint(RLTheme.teal)
                        Text("Connecting to \(store.serverURL)…")
                            .font(.subheadline)
                            .foregroundStyle(RLTheme.muted)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.top, 80)
                }
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .refreshable { await store.refresh() }
            .navigationTitle(store.view?.site ?? "RackLume")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    HStack(spacing: 6) {
                        Circle()
                            .fill(store.streamConnected ? RLTheme.ok : RLTheme.warn)
                            .frame(width: 8, height: 8)
                        Text(store.streamNote)
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(RLTheme.muted)
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if let boards = store.view?.boards, !boards.isEmpty {
                        Menu {
                            ForEach(boards) { b in
                                Button {
                                    store.selectBoard(b.id)
                                } label: {
                                    HStack {
                                        Text(b.name)
                                        if b.id == store.view?.board.id {
                                            Image(systemName: "checkmark")
                                        }
                                    }
                                }
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Text(store.view?.board.name ?? "Board")
                                    .font(.caption.weight(.semibold))
                                Image(systemName: "chevron.down")
                                    .font(.caption2)
                            }
                            .foregroundStyle(RLTheme.teal)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 5)
                            .background(RLTheme.surfaceAlt, in: Capsule())
                        }
                    }
                }
            }
            .navigationDestination(for: String.self) { devId in
                DeviceDetailView(deviceId: devId, initialName: store.view?.device(id: devId)?.name ?? "Device")
            }
        }
    }

    private func summaryStrip(_ s: Summary) -> some View {
        let tu = store.effectiveTempUnit
        return HStack(spacing: 8) {
            if let amb = s.ambient {
                summaryTile("RACK AIR", RLTheme.formatTemp(amb.value, unit: tu), RLTheme.statusColor(amb.status))
            }
            if let ups = s.ups {
                let txt = ups.charge.map { String(format: "%.0f%%", $0) } ?? ups.text
                summaryTile("UPS", txt, RLTheme.statusColor(ups.status))
            }
            if let cooler = s.cooler {
                NavigationLink(value: cooler.deviceId) {
                    summaryTile("COOLER", Cooler.stateText(cooler.on), cooler.on == true ? RLTheme.teal : (cooler.on == nil ? RLTheme.muted : RLTheme.text))
                }
                .buttonStyle(.plain)
            }
            if let wan = s.wan {
                let txt = wan.latencyMs.map { String(format: "%.0fms", $0) } ?? wan.state
                summaryTile("WAN", txt, RLTheme.statusColor(wan.status))
            }
            let hCol = s.critical > 0 ? RLTheme.crit : (s.warning > 0 || s.stale > 0 ? RLTheme.warn : RLTheme.ok)
            summaryTile("ONLINE", "\(s.online)/\(s.total)", hCol)
        }
    }

    private func summaryTile(_ title: String, _ value: String, _ color: Color) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(RLTheme.muted)
            Text(value)
                .font(.system(size: 15, weight: .bold, design: .monospaced))
                .foregroundStyle(color)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 11))
        .overlay(RoundedRectangle(cornerRadius: 11).stroke(RLTheme.border, lineWidth: 1))
    }

    private func tempGraphsCTA(_ view: ViewPayload) -> some View {
        let tu = store.effectiveTempUnit
        let hrs = view.settings.thermal?.defaultWindowHours ?? 24
        let parts: [String] = [
            "Live line graphs · Simple & Detail",
            view.summary.ambient.map { "Air \(RLTheme.formatTemp($0.value, unit: tu))" },
            view.summary.hottest.map { "Peak \(RLTheme.formatTemp($0.value, unit: tu))" },
        ].compactMap { $0 }
        return Button {
            selectedTab = 1
        } label: {
            HStack(spacing: 12) {
                Image(systemName: "thermometer.medium")
                    .font(.title2.weight(.semibold))
                    .foregroundStyle(RLTheme.teal)
                    .frame(width: 34, height: 34)
                    .background(RLTheme.teal.opacity(0.16), in: RoundedRectangle(cornerRadius: 9))
                VStack(alignment: .leading, spacing: 2) {
                    Text("Temperature Graphs (\(hrs)h)")
                        .font(.subheadline.bold())
                        .foregroundStyle(RLTheme.text)
                    Text(parts.joined(separator: " · "))
                        .font(.caption)
                        .foregroundStyle(RLTheme.teal)
                        .lineLimit(1)
                }
                Spacer()
                Image(systemName: "chevron.right")
                    .font(.caption.bold())
                    .foregroundStyle(RLTheme.teal)
            }
            .padding(13)
            .background(RLTheme.teal.opacity(0.11), in: RoundedRectangle(cornerRadius: 13))
            .overlay(RoundedRectangle(cornerRadius: 13).stroke(RLTheme.teal.opacity(0.65), lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func problemBanner(_ probs: [ProblemItem], criticalCount: Int) -> some View {
        let col = criticalCount > 0 ? RLTheme.crit : RLTheme.warn
        return Button {
            selectedTab = 3
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(col)
                    Text("\(probs.count) active alert\(probs.count == 1 ? "" : "s")")
                        .font(.footnote.bold())
                        .foregroundStyle(col)
                    Spacer()
                    Image(systemName: "chevron.right").font(.caption).foregroundStyle(col)
                }
                ForEach(probs.prefix(3)) { p in
                    Text("• \(p.name): \(p.text)")
                        .font(.caption)
                        .foregroundStyle(RLTheme.text)
                        .lineLimit(1)
                }
            }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(col.opacity(0.14), in: RoundedRectangle(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(col.opacity(0.6), lineWidth: 1))
        }
        .buttonStyle(.plain)
    }
}

struct DeviceCardView: View {
    let device: CardDevice
    let tempUnit: String

    var body: some View {
        let stCol = RLTheme.statusColor(device.status)
        VStack(alignment: .leading, spacing: 9) {
            HStack(alignment: .center, spacing: 8) {
                Image(systemName: RLTheme.kindSymbol(device.kind, icon: device.icon))
                    .font(.subheadline)
                    .foregroundStyle(stCol)
                    .frame(width: 24)

                VStack(alignment: .leading, spacing: 2) {
                    Text(device.name)
                        .font(.headline)
                        .foregroundStyle(RLTheme.text)
                    Text(device.subtitle ?? RLTheme.kindLabel(device.kind))
                        .font(.caption)
                        .foregroundStyle(RLTheme.muted)
                        .lineLimit(1)
                }

                Spacer()

                if let pt = device.primaryTempSensor, let val = pt.value {
                    Text(RLTheme.formatTemp(val, unit: tempUnit))
                        .font(.callout.monospacedDigit().bold())
                        .foregroundStyle(RLTheme.tempColor(val, warn: pt.warn, crit: pt.crit, status: pt.status))
                }
                StatusPill(status: device.status)
            }

            if device.cpu != nil || (device.memory?.total ?? 0) > 0 {
                HStack(spacing: 12) {
                    if let cpu = device.cpu {
                        MetricProgressBar(
                            label: "CPU",
                            valueText: String(format: "%.0f%%", cpu),
                            percent: cpu,
                            color: RLTheme.usageColor(cpu)
                        )
                    }
                    if let mem = device.memory, mem.total > 0 {
                        let p = mem.effectivePercent
                        MetricProgressBar(
                            label: "RAM",
                            valueText: String(format: "%.0f%%", p),
                            percent: p,
                            color: RLTheme.usageColor(p)
                        )
                    }
                }
            }

            if let ups = device.ups {
                Text(upsLine(ups))
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(ups.onBattery ? RLTheme.warn : RLTheme.teal)
            }

            if let cooler = device.cooler {
                Text(cooler.line)
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(cooler.on == true ? RLTheme.teal : RLTheme.muted)
            }

            if let line = networkLine {
                Text(line)
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(RLTheme.teal)
                    .lineLimit(1)
            }

            if let info = diskLine {
                Text(info.text)
                    .font(.caption)
                    .foregroundStyle(info.hasProblem ? RLTheme.warn : RLTheme.muted)
            }

            if let info = guestLine {
                Text(info.text)
                    .font(.caption)
                    .foregroundStyle(info.hasUnhealthy ? RLTheme.warn : RLTheme.muted)
            }

            if let info = checkLine {
                Text(info.text)
                    .font(.caption)
                    .foregroundStyle(info.hasFailing ? RLTheme.warn : RLTheme.ok)
            }

            if let sp = device.preferredSpark {
                MiniSparkChart(values: sp.values, key: sp.key, color: device.status == "ok" ? RLTheme.teal : stCol)
                    .frame(height: 28)
            }

            if let r0 = device.reasons?.first {
                Text(r0.text)
                    .font(.caption)
                    .foregroundStyle(r0.severity == "critical" ? RLTheme.crit : RLTheme.warn)
                    .lineLimit(2)
            }
        }
        .padding(14)
        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
        .overlay(
            RoundedRectangle(cornerRadius: 14)
                .stroke(device.status == "ok" ? RLTheme.border : stCol.opacity(0.7), lineWidth: 1)
        )
    }

    private func upsLine(_ ups: UPSInfo) -> String {
        let parts: [String] = [
            ups.statusText.isEmpty ? (ups.onBattery ? "On Battery" : "Online") : ups.statusText,
            ups.charge.map { String(format: "%.0f%% bat", $0) },
            ups.loadPercent.map { String(format: "%.0f%% load", $0) },
            ups.runtimeSec.map { RLTheme.formatDuration(Int($0.rounded())) },
        ].compactMap { $0 }
        return parts.joined(separator: " · ")
    }

    private var networkLine: String? {
        guard let nw = device.network else { return nil }
        let parts: [String] = [
            nw.wan.map { "WAN \($0)" },
            nw.latencyMs.map { String(format: "%.0fms", $0) },
            nw.clients.map { "\($0) clients" },
            nw.portsTotal > 0 ? "\(nw.portsUp)/\(nw.portsTotal) ports" : nil,
            (nw.inBps != nil || nw.outBps != nil)
                ? "↓\(RLTheme.formatBitsPerSec(nw.inBps ?? 0)) ↑\(RLTheme.formatBitsPerSec(nw.outBps ?? 0))"
                : nil,
        ].compactMap { $0 }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private var diskLine: (text: String, hasProblem: Bool)? {
        guard let ds = device.diskSummary, ds.count > 0 else { return nil }
        var parts = ["\(ds.count) drives"]
        if let hot = ds.hottest { parts.append("max \(RLTheme.formatTemp(hot, unit: tempUnit))") }
        if ds.problems > 0 { parts.append("\(ds.problems) problem") }
        if let v0 = device.volumes?.first, let u = v0.usage, u.total > 0 {
            parts.append(String(format: "%@ %.0f%%", v0.name, u.effectivePercent))
        }
        return (parts.joined(separator: " · "), ds.problems > 0)
    }

    private var guestLine: (text: String, hasUnhealthy: Bool)? {
        guard device.apps != nil || device.guests != nil else { return nil }
        let unhealthy = (device.guestList ?? []).filter { $0.status == "unhealthy" || $0.status == "attention" }.count
        var parts: [String] = []
        if let g = device.guests, g.total > 0 { parts.append("\(g.running)/\(g.total) guests") }
        if let a = device.apps, a.total > 0 { parts.append("\(a.running)/\(a.total) containers") }
        if unhealthy > 0 { parts.append("\(unhealthy) unhealthy") }
        return parts.isEmpty ? nil : (parts.joined(separator: " · "), unhealthy > 0)
    }

    private var checkLine: (text: String, hasFailing: Bool)? {
        guard let checks = device.checks, !checks.isEmpty else { return nil }
        let ok = checks.filter { $0.status == "ok" }.count
        let bad = checks.count - ok
        return ("\(ok)/\(checks.count) checks passing" + (bad > 0 ? " · \(bad) failing" : ""), bad > 0)
    }
}

struct MiniSparkChart: View {
    let values: [Double]
    let key: String
    let color: Color

    private var domain: ClosedRange<Double> {
        let minV = values.min() ?? 0
        let maxV = values.max() ?? 1
        if key == "cpu" || key == "mem" || key == "load" {
            return 0...100
        }
        if key == "temp" || key == "ambient" || key == "disk" {
            let span = maxV - minV
            if span < 10 {
                let mid = (minV + maxV) / 2
                return (mid - 5)...(mid + 5)
            }
            return (minV - span * 0.1)...(maxV + span * 0.1)
        }
        return 0...max(1, maxV * 1.1)
    }

    var body: some View {
        Chart {
            ForEach(Array(values.enumerated()), id: \.offset) { idx, v in
                AreaMark(x: .value("i", idx), y: .value("v", v))
                    .foregroundStyle(
                        LinearGradient(colors: [color.opacity(0.32), color.opacity(0.02)], startPoint: .top, endPoint: .bottom)
                    )
                LineMark(x: .value("i", idx), y: .value("v", v))
                    .foregroundStyle(color)
                    .lineStyle(StrokeStyle(lineWidth: 1.75))
            }
        }
        .chartXAxis(.hidden)
        .chartYAxis(.hidden)
        .chartYScale(domain: domain)
    }
}
