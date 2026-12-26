// SPDX-License-Identifier: MIT
import Charts
import SwiftUI

struct DeviceDetailView: View {
    @EnvironmentObject private var store: RackLumeStore
    let deviceId: String
    let initialName: String

    @State private var detail: DeviceDetailResponse?
    @State private var errorMsg: String?
    @State private var hours: Int = 24
    @State private var showAllSensors: Bool = false
    @State private var coolerBusy: String?
    @State private var coolerError: String?
    @State private var editingRule: CoolerRule?

    var body: some View {
        ScrollView {
            if let detail {
                let d = detail.device
                let tu = store.effectiveTempUnit
                VStack(alignment: .leading, spacing: 14) {
                    heroCard(d, link: detail.link)

                    if let reasons = d.reasons, !reasons.isEmpty {
                        sectionCard("Status reasons") {
                            ForEach(reasons) { r in
                                Text("• \(r.text)")
                                    .font(.subheadline)
                                    .foregroundStyle(r.severity == "critical" ? RLTheme.crit : (r.severity == "warning" ? RLTheme.warn : RLTheme.muted))
                            }
                        }
                    }

                    if let cooler = d.cooler {
                        coolerSection(cooler, canControl: detail.canControl ?? false, unit: tu)
                    }

                    if let ups = d.ups {
                        sectionCard("UPS") {
                            kvRow("State", ups.statusText.isEmpty ? (ups.onBattery ? "On Battery" : "Online") : ups.statusText,
                                  color: ups.onBattery ? RLTheme.warn : RLTheme.ok)
                            if let ch = ups.charge { kvRow("Battery charge", String(format: "%.0f%%", ch), color: ch < 40 ? RLTheme.crit : RLTheme.ok) }
                            if let ld = ups.loadPercent { kvRow("Load", String(format: "%.0f%%", ld)) }
                            if let rt = ups.runtimeSec { kvRow("Runtime", RLTheme.formatDuration(Int(rt.rounded())), color: RLTheme.teal) }
                            if let iv = ups.inputV { kvRow("Input voltage", String(format: "%.1f V", iv)) }
                            if let ov = ups.outputV { kvRow("Output voltage", String(format: "%.1f V", ov)) }
                        }
                    }

                    if let tempSeries = detail.tempSeries, !tempSeries.isEmpty {
                        deviceTempGraphSection(tempSeries, detail: detail, unit: tu)
                    }

                    if let hist = detail.history, hist.count >= 2 {
                        historySection(hist, tempUnit: tu, hours: detail.hours ?? hours)
                    }

                    if let temps = d.temps, !temps.isEmpty {
                        sectionCard("Temperatures") {
                            ForEach(temps) { s in
                                let val = (s.valid && s.value != nil) ? RLTheme.formatTemp(s.value!, unit: tu) : "—"
                                let col = (s.valid && s.value != nil) ? RLTheme.tempColor(s.value!, warn: s.warn, crit: s.crit, status: s.status) : RLTheme.muted
                                kvRow(s.label + ((s.hidden ?? false) ? " (hidden)" : ""), val, color: col)
                            }
                        }
                    }

                    let otherSensors = (d.fans ?? []) + (d.power ?? []) + (d.other ?? [])
                    if !otherSensors.isEmpty {
                        sectionCard("Hardware sensors") {
                            ForEach(otherSensors) { s in
                                let val = (s.valid && s.value != nil) ? String(format: "%.1f %@", s.value!, s.unit).trimmingCharacters(in: .whitespaces) : "—"
                                kvRow(s.label, val, color: s.status.map(RLTheme.statusColor) ?? RLTheme.text)
                            }
                        }
                    }

                    if let vols = d.volumes, !vols.isEmpty {
                        sectionCard("Storage volumes") {
                            ForEach(vols) { v in
                                if let u = v.usage, u.total > 0 {
                                    let pct = u.effectivePercent
                                    MetricProgressBar(
                                        label: v.name + (v.health.map { " (\($0))" } ?? ""),
                                        valueText: "\(RLTheme.formatBytes(u.used)) / \(RLTheme.formatBytes(u.total)) · \(Int(pct.rounded()))%",
                                        percent: pct,
                                        color: RLTheme.usageColor(pct)
                                    )
                                } else {
                                    kvRow(v.name, v.health ?? RLTheme.statusLabel(v.status), color: RLTheme.statusColor(v.status))
                                }
                            }
                        }
                    }

                    if let disks = d.disks, !disks.isEmpty {
                        sectionCard("Physical disks (\(disks.count))") {
                            ForEach(disks) { dk in
                                let left = dk.device + (dk.model.map { " · \($0)" } ?? "")
                                let right = [
                                    dk.temperature.map { RLTheme.formatTemp($0, unit: tu) },
                                    dk.health,
                                ].compactMap { $0 }.joined(separator: " · ")
                                let c = dk.temperature.map { RLTheme.tempColor($0, warn: 45, crit: 55, status: dk.status) } ?? RLTheme.statusColor(dk.status)
                                kvRow(left, right.isEmpty ? RLTheme.statusLabel(dk.status) : right, color: c)
                            }
                        }
                    }

                    if let nw = d.network {
                        sectionCard("Network") {
                            if let wan = nw.wan { kvRow("WAN", wan + (nw.wanIp.map { " (\($0))" } ?? ""), color: RLTheme.ok) }
                            if let isp = nw.isp { kvRow("ISP", isp) }
                            if let lat = nw.latencyMs { kvRow("Latency", String(format: "%.1f ms", lat), color: RLTheme.teal) }
                            if let inB = nw.inBps { kvRow("Download", RLTheme.formatBitsPerSec(inB), color: RLTheme.teal) }
                            if let outB = nw.outBps { kvRow("Upload", RLTheme.formatBitsPerSec(outB), color: RLTheme.blue) }
                            if let cli = nw.clients { kvRow("Clients", "\(cli)") }
                            if nw.portsTotal > 0 { kvRow("Ports up", "\(nw.portsUp) / \(nw.portsTotal)") }
                            if let poe = nw.poeW { kvRow("PoE power", String(format: "%.1f W", poe), color: RLTheme.warn) }
                        }
                    }

                    if let guests = d.guestList, !guests.isEmpty {
                        sectionCard("Containers & VMs (\(guests.count))") {
                            ForEach(guests) { g in
                                let sc: Color = g.status == "running" ? RLTheme.ok : ((g.status == "unhealthy" || g.status == "attention") ? RLTheme.crit : RLTheme.muted)
                                VStack(alignment: .leading, spacing: 3) {
                                    HStack {
                                        Text(g.name).font(.subheadline.weight(.semibold)).foregroundStyle(RLTheme.text)
                                        Spacer()
                                        Text(g.status)
                                            .font(.caption2.bold())
                                            .foregroundStyle(sc)
                                            .padding(.horizontal, 7).padding(.vertical, 2)
                                            .background(sc.opacity(0.16), in: Capsule())
                                    }
                                    if let det = g.detail, !det.isEmpty {
                                        Text(det).font(.caption).foregroundStyle(sc == RLTheme.crit ? RLTheme.warn : RLTheme.muted)
                                    }
                                }
                                .padding(.vertical, 2)
                            }
                        }
                    }

                    if let checks = d.checks, !checks.isEmpty {
                        sectionCard("Service checks (\(checks.count))") {
                            ForEach(checks) { ck in
                                let left = (ck.group.map { "\($0) / " } ?? "") + ck.name
                                let right = (ck.status != "ok" && ck.text != nil)
                                    ? (ck.text ?? "")
                                    : (ck.latencyMs.map { String(format: "%.0f ms", $0) } ?? RLTheme.statusLabel(ck.status))
                                kvRow(left, right, color: RLTheme.statusColor(ck.status))
                            }
                        }
                    }

                    if let facts = d.facts, !facts.isEmpty {
                        sectionCard("Facts") {
                            ForEach(facts) { f in kvRow(f.label, f.value) }
                        }
                    }

                    if let srcs = detail.sources, !srcs.isEmpty {
                        sectionCard("Data sources") {
                            ForEach(srcs) { sr in
                                kvRow(sr.integration.isEmpty ? sr.type : sr.integration, RLTheme.formatAgo(sr.lastSeen), color: RLTheme.muted)
                            }
                        }
                    }
                }
                .padding(14)
            } else if let errorMsg {
                Text("Failed to load: \(errorMsg)")
                    .foregroundStyle(RLTheme.crit)
                    .padding(20)
            } else {
                ProgressView("Loading telemetry…")
                    .tint(RLTheme.teal)
                    .padding(.top, 80)
            }
        }
        .background(RLTheme.bg.ignoresSafeArea())
        .navigationTitle(detail?.device.name ?? initialName)
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .onChange(of: hours) { _, _ in Task { await load() } }
        .refreshable { await load() }
        .sheet(item: $editingRule) { rule in
            CoolerRuleSheet(rule: rule) { new in
                try await store.client.coolerRule(base: store.serverURL, cookie: store.sessionCookie, deviceId: deviceId, rule: new)
                await load()
            }
        }
    }

    private func load() async {
        do {
            detail = try await store.client.fetchDevice(base: store.serverURL, cookie: store.sessionCookie, id: deviceId, hours: hours)
            errorMsg = nil
        } catch {
            errorMsg = error.localizedDescription
        }
    }

    private func deviceTempGraphSection(_ allSeries: [TempSeriesOut], detail: DeviceDetailResponse, unit: String) -> some View {
        let retH = detail.retentionHours ?? 24
        let opts = [2, 6, 12, 24, 36, 48].filter { $0 <= max(24, retH) }
        let hiddenCount = allSeries.filter { $0.hidden == true }.count
        let visible = allSeries.filter { showAllSensors || ($0.hidden != true) }
        let nowSec = Int64(Date().timeIntervalSince1970)
        let shownHours = detail.hours ?? hours
        return VStack(alignment: .leading, spacing: 8) {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(opts, id: \.self) { h in
                        Button {
                            hours = h
                        } label: {
                            Text("\(h)h")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(hours == h ? Color.black : RLTheme.muted)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(hours == h ? RLTheme.teal : RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                    }
                    if hiddenCount > 0 {
                        Button {
                            showAllSensors.toggle()
                        } label: {
                            Text(showAllSensors ? "Key sensors" : "All (+\(hiddenCount))")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(RLTheme.teal)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
            TempMultiLineChartView(
                title: "Temperatures (last \(shownHours)h)",
                subtitle: "\(visible.count) sensor\(visible.count == 1 ? "" : "s")",
                series: visible,
                fromUnix: nowSec - Int64(shownHours) * 3600,
                toUnix: nowSec,
                tempUnit: unit,
                showThresholds: true,
                showDeviceInLegend: false,
                height: 195
            )
        }
    }

    private func coolerSection(_ c: Cooler, canControl: Bool, unit: String) -> some View {
        sectionCard("Cooler") {
            Text(c.line)
                .font(.title3.bold())
                .foregroundStyle(c.on == true ? RLTheme.teal : (c.on == nil ? RLTheme.muted : RLTheme.text))
            if let reason = c.reason {
                Text(reason).font(.subheadline).foregroundStyle(RLTheme.muted)
            }
            if canControl {
                HStack(spacing: 8) {
                    coolerButton("on", "On", current: c.mode)
                    coolerButton("off", "Off", current: c.mode)
                    coolerButton("auto", "Automatic", current: c.mode)
                }
                .disabled(coolerBusy != nil)
                if c.canTimer == true {
                    Menu {
                        ForEach([1, 2, 4, 8, 12, 24], id: \.self) { h in
                            Button("\(h) hour\(h == 1 ? "" : "s"), until \(Date().addingTimeInterval(Double(h) * 3600).formatted(date: .omitted, time: .shortened))") {
                                Task { await sendCooler("on", runSec: h * 3600) }
                            }
                        }
                    } label: {
                        coolerRowLabel("Turn on for…", symbol: "timer", busy: coolerBusy == "timer")
                    }
                    .disabled(coolerBusy != nil)
                }
                if c.canConfigure == true {
                    Button {
                        editingRule = CoolerRule(onAboveC: c.onAboveC ?? 32, offAtOrBelowC: c.offAtOrBelowC ?? 30, minOnSec: c.minOnSec ?? 14400, autoEnabled: c.autoEnabled ?? false)
                    } label: {
                        coolerRowLabel("Automatic settings", symbol: "slider.horizontal.3", busy: false)
                    }
                    .buttonStyle(.plain)
                    .disabled(coolerBusy != nil)
                }
            } else {
                Text(c.canControl ? "Sign in as administrator to switch it." : "RackPilot is not accepting commands for it.")
                    .font(.caption)
                    .foregroundStyle(RLTheme.muted)
            }
            if let coolerError {
                Text(coolerError).font(.subheadline).foregroundStyle(RLTheme.crit)
            }
            if let auto = c.autoLine {
                Text(auto).font(.subheadline)
                    .foregroundStyle(c.autoEnabled == true && c.autoBlocked != true ? RLTheme.teal : RLTheme.warn)
            }
            if let left = timeLeft(c.runUntil) { kvRow("Turns off in", left, color: RLTheme.teal) }
            if let left = timeLeft(c.minOnUntil) { kvRow("Stays on at least", "\(left) more", color: RLTheme.teal) }
            if let left = timeLeft(c.autoPausedUntil) { kvRow("Automatic resumes in", left, color: RLTheme.teal) }
            if let t = c.temperatureC {
                let old = c.temperatureOld ?? false
                kvRow("Rack air", RLTheme.formatTemp(t, unit: unit) + (old ? " (old)" : ""), color: old ? RLTheme.muted : RLTheme.text)
            }
            if let t = c.onAboveC { kvRow("Turns on above", Cooler.degrees(t)) }
            if let t = c.offAtOrBelowC { kvRow("Turns off at or below", Cooler.degrees(t)) }
            if let v = c.todayWh { kvRow("Used today", String(format: "%.2f kWh", v / 1000)) }
            if let v = c.monthWh { kvRow("Used this month", String(format: "%.1f kWh", v / 1000)) }
        }
    }

    private func coolerButton(_ command: String, _ label: String, current: String) -> some View {
        let selected = current == command
        return Button {
            Task { await sendCooler(command) }
        } label: {
            Group {
                if coolerBusy == command { ProgressView() } else { Text(label) }
            }
            .font(.subheadline.bold())
            .frame(maxWidth: .infinity, minHeight: 44)
            .foregroundStyle(selected ? RLTheme.bg : RLTheme.text)
            .background(selected ? RLTheme.teal : RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }

    private func coolerRowLabel(_ text: String, symbol: String, busy: Bool) -> some View {
        HStack {
            if busy { ProgressView() } else { Image(systemName: symbol) }
            Text(text)
        }
        .font(.subheadline.bold())
        .foregroundStyle(RLTheme.text)
        .frame(maxWidth: .infinity, minHeight: 44)
        .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
    }

    private func sendCooler(_ command: String, runSec: Int? = nil) async {
        coolerBusy = runSec == nil ? command : "timer"
        coolerError = nil
        do {
            try await store.client.coolerCommand(base: store.serverURL, cookie: store.sessionCookie, deviceId: deviceId, command: command, runSec: runSec)
        } catch {
            coolerError = error.localizedDescription
        }
        await load()
        coolerBusy = nil
    }

    private func timeLeft(_ iso: String?) -> String? {
        guard let iso, let until = RLTheme.parseISO(iso) else { return nil }
        let s = until.timeIntervalSinceNow
        return s > 0 ? RLTheme.formatDuration(max(60, Int(s))) : nil
    }

    private func heroCard(_ d: CardDevice, link: String?) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text(d.name).font(.title3.bold()).foregroundStyle(RLTheme.text)
                    let parts = [
                        RLTheme.kindLabel(d.kind),
                        d.subtitle,
                        d.uptimeSec.flatMap { $0 > 0 ? "up \(RLTheme.formatDuration($0))" : nil },
                        RLTheme.formatAgo(d.lastSeen).isEmpty ? nil : RLTheme.formatAgo(d.lastSeen),
                    ].compactMap { $0 }
                    Text(parts.joined(separator: " · "))
                        .font(.caption)
                        .foregroundStyle(RLTheme.muted)
                }
                Spacer()
                StatusPill(status: d.status)
            }

            if let cpu = d.cpu {
                MetricProgressBar(
                    label: "CPU" + (d.cpuCount.map { " (\($0) cores)" } ?? ""),
                    valueText: String(format: "%.1f%%", cpu),
                    percent: cpu,
                    color: RLTheme.usageColor(cpu)
                )
            }
            if let mem = d.memory, mem.total > 0 {
                let p = mem.effectivePercent
                MetricProgressBar(
                    label: "Memory",
                    valueText: "\(RLTheme.formatBytes(mem.used)) / \(RLTheme.formatBytes(mem.total)) (\(Int(p.rounded()))%)",
                    percent: p,
                    color: RLTheme.usageColor(p)
                )
            }
            if let link, let url = URL(string: link) {
                Link(destination: url) {
                    Label("Open management UI", systemImage: "arrow.up.right.square")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(RLTheme.teal)
                }
            }
        }
        .padding(14)
        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.statusColor(d.status).opacity(0.7), lineWidth: 1))
    }

    private struct HistorySeries: Identifiable {
        let title: String
        let key: String
        let color: Color
        let points: [(Date, Double)]
        let label: String
        var id: String { title }
    }

    @ViewBuilder
    private func historySection(_ pts: [HistoryPoint], tempUnit: String, hours: Int) -> some View {
        let specs: [HistorySeries] = [
            makeSeries("Temperature", key: "temp", color: RLTheme.warn, pts: pts, pick: { $0.temp ?? $0.ambient }, fmt: { RLTheme.formatTemp($0, unit: tempUnit) }),
            makeSeries("CPU", key: "cpu", color: RLTheme.teal, pts: pts, pick: { $0.cpu }, fmt: { String(format: "%.1f%%", $0) }),
            makeSeries("Memory", key: "mem", color: RLTheme.blue, pts: pts, pick: { $0.mem }, fmt: { String(format: "%.1f%%", $0) }),
            makeSeries("Hottest Drive", key: "disk", color: .orange, pts: pts, pick: { $0.disk }, fmt: { RLTheme.formatTemp($0, unit: tempUnit) }),
            makeSeries("Power", key: "power", color: RLTheme.warn, pts: pts, pick: { $0.powerW }, fmt: { String(format: "%.0f W", $0) }),
            makeSeries("Network", key: "net", color: RLTheme.teal, pts: pts, pick: { $0.netBps }, fmt: { RLTheme.formatBitsPerSec($0) }),
            makeSeries("Latency", key: "latency", color: RLTheme.blue, pts: pts, pick: { $0.latencyMs }, fmt: { String(format: "%.1f ms", $0) }),
            makeSeries("UPS Load", key: "load", color: RLTheme.warn, pts: pts, pick: { $0.load }, fmt: { String(format: "%.0f%%", $0) }),
        ].compactMap { $0 }

        if !specs.isEmpty {
            sectionCard("History (\(hours)h)") {
                ForEach(specs) { sp in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Text(sp.title).font(.caption.bold()).foregroundStyle(RLTheme.muted)
                            Spacer()
                            Text(sp.label).font(.caption.monospacedDigit().bold()).foregroundStyle(sp.color)
                        }
                        Chart {
                            ForEach(Array(sp.points.enumerated()), id: \.offset) { _, pt in
                                AreaMark(x: .value("Time", pt.0), y: .value("Val", pt.1))
                                    .foregroundStyle(LinearGradient(colors: [sp.color.opacity(0.3), sp.color.opacity(0.02)], startPoint: .top, endPoint: .bottom))
                                LineMark(x: .value("Time", pt.0), y: .value("Val", pt.1))
                                    .foregroundStyle(sp.color)
                                    .lineStyle(StrokeStyle(lineWidth: 2))
                            }
                        }
                        .chartXAxis(.hidden)
                        .chartYAxis(.hidden)
                        .chartYScale(domain: yDomain(for: sp.points.map(\.1), key: sp.key))
                        .frame(height: 62)
                    }
                    .padding(.vertical, 4)
                }
            }
        }
    }

    private func makeSeries(
        _ title: String,
        key: String,
        color: Color,
        pts: [HistoryPoint],
        pick: (HistoryPoint) -> Double?,
        fmt: (Double) -> String
    ) -> HistorySeries? {
        let extracted = pts.compactMap { p -> (Date, Double)? in
            guard let v = pick(p) else { return nil }
            return (Date(timeIntervalSince1970: TimeInterval(p.t)), v)
        }
        guard extracted.count >= 2, let last = extracted.last?.1 else { return nil }
        return HistorySeries(title: title, key: key, color: color, points: extracted, label: fmt(last))
    }

    private func yDomain(for vals: [Double], key: String) -> ClosedRange<Double> {
        let minV = vals.min() ?? 0
        let maxV = vals.max() ?? 1
        if key == "cpu" || key == "mem" || key == "load" { return 0...100 }
        if key == "temp" || key == "disk" {
            let span = maxV - minV
            if span < 10 {
                let mid = (minV + maxV) / 2
                return (mid - 5)...(mid + 5)
            }
            return (minV - span * 0.1)...(maxV + span * 0.1)
        }
        return 0...max(1, maxV * 1.1)
    }

    private func sectionCard<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title.uppercased())
                .font(.caption2.bold())
                .foregroundStyle(RLTheme.muted)
            VStack(alignment: .leading, spacing: 8) {
                content()
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
        }
    }

    private func kvRow(_ key: String, _ value: String, color: Color = RLTheme.text) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text(key)
                .font(.subheadline)
                .foregroundStyle(RLTheme.text)
            Spacer(minLength: 10)
            Text(value)
                .font(.subheadline.monospacedDigit().weight(.semibold))
                .foregroundStyle(color)
                .multilineTextAlignment(.trailing)
        }
    }
}

/// When the cooler turns itself on and off. RackPilot keeps and applies these.
private struct CoolerRuleSheet: View {
    @Environment(\.dismiss) private var dismiss
    @State var rule: CoolerRule
    let save: (CoolerRule) async throws -> Void
    @State private var saving = false
    @State private var error: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Toggle("Turn on automatically when the rack is hot", isOn: $rule.autoEnabled)
                }
                Section {
                    Stepper(value: $rule.onAboveC, in: 10...60, step: 0.5) { row("Turn on above", Cooler.degrees(rule.onAboveC)) }
                    Stepper(value: $rule.offAtOrBelowC, in: 5...55, step: 0.5) { row("Turn off at or below", Cooler.degrees(rule.offAtOrBelowC)) }
                    Stepper(value: $rule.minOnSec, in: 0...86400, step: 1800) { row("Run for at least", rule.minOnSec == 0 ? "No minimum" : RLTheme.formatDuration(rule.minOnSec)) }
                } footer: {
                    if rule.offAtOrBelowC >= rule.onAboveC {
                        Text("The turn-off temperature must be below the turn-on temperature.").foregroundStyle(RLTheme.crit)
                    } else {
                        Text("After the minimum time it keeps running until the rack is cool enough.")
                    }
                }
                if let error {
                    Section { Text(error).foregroundStyle(RLTheme.crit) }
                }
            }
            .navigationTitle("Automatic settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(saving ? "Saving…" : "Save") { Task { await submit() } }
                        .disabled(saving || rule.offAtOrBelowC >= rule.onAboveC)
                }
            }
        }
        .preferredColorScheme(.dark)
    }

    private func submit() async {
        saving = true
        error = nil
        do {
            try await save(rule)
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
        saving = false
    }

    private func row(_ k: String, _ v: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(k)
            Text(v).font(.headline.monospacedDigit()).foregroundStyle(RLTheme.teal)
        }
    }
}
