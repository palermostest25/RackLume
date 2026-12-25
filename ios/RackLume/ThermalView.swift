// SPDX-License-Identifier: MIT
import Charts
import SwiftUI

private let chartPalette: [Color] = [
    Color(red: 0.247, green: 0.722, blue: 0.659), // teal
    Color(red: 0.941, green: 0.706, blue: 0.161), // amber
    Color(red: 0.373, green: 0.659, blue: 1.000), // blue
    Color(red: 0.949, green: 0.329, blue: 0.357), // red
    Color(red: 0.702, green: 0.533, blue: 1.000), // purple
    Color(red: 0.486, green: 0.769, blue: 0.416), // green
    Color(red: 1.000, green: 0.541, blue: 0.396), // orange
    Color(red: 0.302, green: 0.816, blue: 0.882), // cyan
    Color(red: 0.957, green: 0.561, blue: 0.694), // pink
    Color(red: 0.863, green: 0.906, blue: 0.459), // lime
]

struct TempMultiLineChartView: View {
    let title: String
    let subtitle: String?
    let series: [TempSeriesOut]
    let fromUnix: Int64
    let toUnix: Int64
    let tempUnit: String
    let showThresholds: Bool
    let showDeviceInLegend: Bool
    let height: CGFloat
    var onOpenDevice: ((String) -> Void)? = nil

    @State private var hiddenKeys: Set<String> = []
    @State private var selectedDate: Date? = nil

    private struct ChartSegmentPoint: Identifiable {
        let id: String
        let segmentKey: String
        let seriesIdx: Int
        let date: Date
        let value: Double
    }

    private func convert(_ c: Double) -> Double {
        tempUnit.uppercased() == "F" ? (c * 9.0 / 5.0 + 32.0) : c
    }

    private func legendLabel(_ s: TempSeriesOut) -> String {
        if !showDeviceInLegend || s.label.lowercased() == s.deviceName.lowercased() {
            return s.label
        }
        return "\(s.deviceName) · \(s.label)"
    }

    private var visibleIndexed: [(idx: Int, series: TempSeriesOut)] {
        series.enumerated().compactMap { idx, s in
            hiddenKeys.contains(s.key) || s.points.isEmpty ? nil : (idx, s)
        }
    }

    private var chartPoints: [ChartSegmentPoint] {
        let gapSec = max(Int64(900), (toUnix - fromUnix) / 16)
        var out: [ChartSegmentPoint] = []
        for item in visibleIndexed {
            var seg = 0
            var prevT: Int64 = 0
            for (pi, p) in item.series.points.enumerated() {
                if pi > 0 && (p.t - prevT) > gapSec { seg += 1 }
                prevT = p.t
                let sk = "\(item.series.key)#\(seg)"
                out.append(ChartSegmentPoint(
                    id: "\(sk)#\(pi)",
                    segmentKey: sk,
                    seriesIdx: item.idx,
                    date: Date(timeIntervalSince1970: TimeInterval(p.t)),
                    value: convert(p.v)
                ))
            }
        }
        return out
    }

    private var bounds: (lo: Double, hi: Double, warn: Double?, crit: Double?) {
        var minV = Double.infinity
        var maxV = -Double.infinity
        var minWarn = Double.infinity
        var minCrit = Double.infinity
        for item in visibleIndexed {
            for p in item.series.points {
                let v = convert(p.v)
                if v < minV { minV = v }
                if v > maxV { maxV = v }
            }
            if let w = item.series.warn { minWarn = min(minWarn, convert(w)) }
            if let c = item.series.crit { minCrit = min(minCrit, convert(c)) }
        }
        if !minV.isFinite {
            minV = convert(20)
            maxV = convert(60)
        }
        let minSpan = tempUnit.uppercased() == "F" ? 14.0 : 8.0
        let span = maxV - minV
        if span < minSpan {
            let mid = (minV + maxV) / 2.0
            minV = mid - minSpan / 2.0
            maxV = mid + minSpan / 2.0
        } else {
            minV -= span * 0.1
            maxV += span * 0.12
        }
        let margin = tempUnit.uppercased() == "F" ? 20.0 : 12.0
        let wl = (showThresholds && minWarn.isFinite && minWarn <= maxV + margin && minWarn >= minV - 6) ? minWarn : nil
        let cl = (showThresholds && minCrit.isFinite && minCrit <= maxV + margin && minCrit >= minV - 6) ? minCrit : nil
        if let wl { maxV = max(maxV, wl + 2) }
        if let cl { maxV = max(maxV, cl + 2) }
        return (floor(minV), ceil(maxV), wl, cl)
    }

    private func nearestTemp(_ pts: [TempSample], target: Int64) -> Double? {
        guard !pts.isEmpty else { return nil }
        var lo = 0
        var hi = pts.count - 1
        while lo < hi {
            let mid = (lo + hi) >> 1
            if pts[mid].t < target { lo = mid + 1 } else { hi = mid }
        }
        let cur = pts[lo]
        let prev = lo > 0 ? pts[lo - 1] : cur
        return abs(prev.t - target) < abs(cur.t - target) ? prev.v : cur.v
    }

    private var scrubSummary: String {
        guard let dt = selectedDate else {
            return "Touch & drag chart to inspect · tap legend to toggle"
        }
        let target = Int64(dt.timeIntervalSince1970)
        let df = DateFormatter()
        df.dateFormat = (toUnix - fromUnix) > 86400 ? "EEE HH:mm" : "HH:mm"
        let vals = visibleIndexed.prefix(4).compactMap { item -> String? in
            guard let v = nearestTemp(item.series.points, target: target) else { return nil }
            return "\(item.series.label) \(RLTheme.formatTemp(v, unit: tempUnit))"
        }
        return ([df.string(from: dt)] + vals).joined(separator: " · ")
    }

    var body: some View {
        let b = bounds
        let pts = chartPoints
        let xRange = Date(timeIntervalSince1970: TimeInterval(fromUnix))...Date(timeIntervalSince1970: TimeInterval(max(fromUnix + 60, toUnix)))

        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.subheadline.bold()).foregroundStyle(RLTheme.text)
                    if let subtitle {
                        Text(subtitle).font(.caption2).foregroundStyle(RLTheme.muted)
                    }
                }
                Spacer()
                if let open = onOpenDevice, let firstDev = series.first?.deviceId {
                    Button {
                        open(firstDev)
                    } label: {
                        Text("Inspect →")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(RLTheme.teal)
                    }
                }
            }

            Text(scrubSummary)
                .font(.caption2.monospacedDigit())
                .foregroundStyle(selectedDate == nil ? RLTheme.muted : RLTheme.teal)
                .lineLimit(1)

            Chart {
                ForEach(pts) { pt in
                    LineMark(
                        x: .value("Time", pt.date),
                        y: .value("Temp", pt.value),
                        series: .value("Series", pt.segmentKey)
                    )
                    .foregroundStyle(chartPalette[pt.seriesIdx % chartPalette.count])
                    .lineStyle(StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round))
                }
                if let wl = b.warn {
                    RuleMark(y: .value("Warn", wl))
                        .foregroundStyle(RLTheme.warn.opacity(0.75))
                        .lineStyle(StrokeStyle(lineWidth: 1, dash: [5, 4]))
                }
                if let cl = b.crit {
                    RuleMark(y: .value("Crit", cl))
                        .foregroundStyle(RLTheme.crit.opacity(0.75))
                        .lineStyle(StrokeStyle(lineWidth: 1, dash: [5, 4]))
                }
                if let selectedDate {
                    RuleMark(x: .value("Selected", selectedDate))
                        .foregroundStyle(Color.white.opacity(0.55))
                        .lineStyle(StrokeStyle(lineWidth: 1, dash: [3, 3]))
                }
            }
            .chartXScale(domain: xRange)
            .chartYScale(domain: b.lo...b.hi)
            .chartXSelection(value: $selectedDate)
            .chartYAxis {
                AxisMarks(position: .leading, values: .automatic(desiredCount: 4)) { value in
                    AxisGridLine(stroke: StrokeStyle(lineWidth: 0.5)).foregroundStyle(RLTheme.border)
                    AxisValueLabel {
                        if let v = value.as(Double.self) {
                            Text(String(format: "%.0f°", v))
                                .font(.caption2.monospacedDigit())
                                .foregroundStyle(RLTheme.muted)
                        }
                    }
                }
            }
            .chartXAxis {
                AxisMarks(values: .automatic(desiredCount: 4)) { value in
                    AxisGridLine(stroke: StrokeStyle(lineWidth: 0.5, dash: [2, 4])).foregroundStyle(RLTheme.border.opacity(0.6))
                    AxisValueLabel(format: (toUnix - fromUnix) > 86400 ? .dateTime.weekday(.abbreviated).hour() : .dateTime.hour().minute())
                        .foregroundStyle(RLTheme.muted)
                }
            }
            .frame(height: height)

            // Interactive color-coded legend with current + min-max
            VStack(alignment: .leading, spacing: 5) {
                ForEach(Array(series.enumerated()), id: \.element.id) { idx, ser in
                    let col = chartPalette[idx % chartPalette.count]
                    let isOff = hiddenKeys.contains(ser.key)
                    Button {
                        if isOff {
                            hiddenKeys.remove(ser.key)
                        } else if series.count - hiddenKeys.count > 1 {
                            hiddenKeys.insert(ser.key)
                        }
                    } label: {
                        HStack(spacing: 6) {
                            RoundedRectangle(cornerRadius: 2).fill(col).frame(width: 9, height: 9)
                            Text(legendLabel(ser))
                                .font(.caption)
                                .foregroundStyle(RLTheme.text)
                                .lineLimit(1)
                            Spacer()
                            if let cur = ser.current {
                                Text(RLTheme.formatTemp(cur, unit: tempUnit))
                                    .font(.caption.monospacedDigit().bold())
                                    .foregroundStyle(col)
                            }
                            if let lo = ser.min, let hi = ser.max {
                                Text("\(RLTheme.formatTemp(lo, unit: tempUnit))–\(RLTheme.formatTemp(hi, unit: tempUnit))")
                                    .font(.caption2.monospacedDigit())
                                    .foregroundStyle(RLTheme.muted)
                            }
                        }
                        .opacity(isOff ? 0.35 : 1.0)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(13)
        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
    }
}

struct ThermalView: View {
    @EnvironmentObject private var store: RackLumeStore

    enum GraphLayout: String, CaseIterable {
        case device = "By device"
        case overlay = "Combined"
        case role = "By role"
    }

    @State private var defaultsSynced = false
    @State private var hours: Int = 24
    @State private var mode: String = "simple"
    @State private var layout: GraphLayout = .device
    @State private var roleFilter: String = ""
    @State private var includeHidden: Bool = false
    @State private var showThresholds: Bool = true
    @State private var history: TempHistoryResponse?
    @State private var errorMsg: String?
    @State private var showConfigSheet = false
    @State private var navPath = NavigationPath()

    private var retentionHours: Int {
        history?.retentionHours ?? store.view?.settings.thermal?.retentionHours ?? 24
    }

    private var windowOptions: [Int] {
        [1, 6, 12, 24, 36, 48, 72, 168].filter { $0 <= max(24, retentionHours) }
    }

    private var deviceGroups: [(id: String, name: String, series: [TempSeriesOut])] {
        let list = history?.series ?? []
        var order: [String] = []
        var map: [String: [TempSeriesOut]] = [:]
        for s in list {
            if map[s.deviceId] == nil { order.append(s.deviceId) }
            map[s.deviceId, default: []].append(s)
        }
        return order.compactMap { id in
            guard let items = map[id], let first = items.first else { return nil }
            return (id, first.deviceName, items)
        }
    }

    private var roleGroups: [(id: String, title: String, series: [TempSeriesOut])] {
        let list = history?.series ?? []
        let specs: [(String, String, Set<String>)] = [
            ("air", "Rack air & inlet", ["ambient", "inlet", "exhaust"]),
            ("cpu", "CPUs & GPUs", ["cpu", "gpu"]),
            ("disk", "Drives", ["disk"]),
            ("other", "Board, network & other", ["board", "vrm", "dimm", "other"]),
        ]
        return specs.compactMap { id, title, roles in
            let items = list.filter { roles.contains($0.role) || (id == "other" && !["ambient", "inlet", "exhaust", "cpu", "gpu", "disk"].contains($0.role)) }
            return items.isEmpty ? nil : (id, title, items)
        }
    }

    var body: some View {
        NavigationStack(path: $navPath) {
            ScrollView {
                let tu = store.effectiveTempUnit
                VStack(alignment: .leading, spacing: 12) {
                    if let s = store.view?.summary {
                        heroRow(s, unit: tu)
                    }

                    // Simple / Detail segmented picker
                    Picker("Detail level", selection: $mode) {
                        Text("Simple").tag("simple")
                        Text("Detail").tag("detail")
                    }
                    .pickerStyle(.segmented)

                    // Time window pills (1h..48h+)
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(windowOptions, id: \.self) { h in
                                chipButton("\(h)h", active: hours == h) { hours = h }
                            }
                            chipButton(showThresholds ? "Limits: ON" : "Limits: OFF", active: showThresholds) {
                                showThresholds.toggle()
                            }
                        }
                    }

                    // Layout pills
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(GraphLayout.allCases, id: \.self) { g in
                                chipButton(g.rawValue, active: layout == g) { layout = g }
                            }
                        }
                    }

                    // Detail role filters + hidden toggle
                    if mode == "detail" {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(roleFilterOptions, id: \.0) { id, lbl in
                                    chipButton(lbl, active: roleFilter == id) { roleFilter = id }
                                }
                                chipButton(includeHidden ? "Hidden: ON" : "Hidden: OFF", active: includeHidden) {
                                    includeHidden.toggle()
                                }
                            }
                        }
                    }

                    if let errorMsg {
                        Text("Could not load temperatures: \(errorMsg)")
                            .font(.footnote)
                            .foregroundStyle(RLTheme.crit)
                    } else if let hist = history {
                        Text("\(hist.series.count) of \(hist.allSensors?.count ?? hist.series.count) sensors · \(hist.hours)h shown (\(hist.retentionHours)h logged @ \(hist.sampleIntervalSec)s)")
                            .font(.caption2.monospacedDigit())
                            .foregroundStyle(RLTheme.muted)

                        if hist.series.isEmpty {
                            Text("Collecting temperature samples… graphs appear within a minute.")
                                .font(.subheadline)
                                .foregroundStyle(RLTheme.muted)
                                .padding(.vertical, 20)
                        } else if layout == .overlay {
                            TempMultiLineChartView(
                                title: "All \(mode) temperatures (\(hist.hours)h)",
                                subtitle: nil,
                                series: hist.series,
                                fromUnix: hist.from,
                                toUnix: hist.to,
                                tempUnit: tu,
                                showThresholds: showThresholds,
                                showDeviceInLegend: true,
                                height: 240
                            )
                        } else if layout == .role {
                            ForEach(roleGroups, id: \.id) { g in
                                TempMultiLineChartView(
                                    title: "\(g.title) (\(hist.hours)h)",
                                    subtitle: "\(g.series.count) sensor\(g.series.count == 1 ? "" : "s")",
                                    series: g.series,
                                    fromUnix: hist.from,
                                    toUnix: hist.to,
                                    tempUnit: tu,
                                    showThresholds: showThresholds,
                                    showDeviceInLegend: true,
                                    height: 195
                                )
                            }
                        } else {
                            TempMultiLineChartView(
                                title: "Rack overview (\(hist.hours)h)",
                                subtitle: "Combined temperature trends",
                                series: Array(hist.series.prefix(10)),
                                fromUnix: hist.from,
                                toUnix: hist.to,
                                tempUnit: tu,
                                showThresholds: showThresholds,
                                showDeviceInLegend: true,
                                height: 215
                            )
                            ForEach(deviceGroups, id: \.id) { g in
                                TempMultiLineChartView(
                                    title: g.name,
                                    subtitle: "\(g.series.count) sensor\(g.series.count == 1 ? "" : "s") · \(hist.hours)h",
                                    series: g.series,
                                    fromUnix: hist.from,
                                    toUnix: hist.to,
                                    tempUnit: tu,
                                    showThresholds: showThresholds,
                                    showDeviceInLegend: false,
                                    height: 185,
                                    onOpenDevice: { id in navPath.append(id) }
                                )
                            }
                        }
                    } else {
                        ProgressView("Loading temperature graphs…")
                            .tint(RLTheme.teal)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 32)
                    }

                    // Live temperature strip underneath
                    if let thermal = store.view?.summary.thermal, !thermal.isEmpty {
                        VStack(alignment: .leading, spacing: 10) {
                            Text("LIVE READINGS")
                                .font(.caption2.bold())
                                .foregroundStyle(RLTheme.muted)
                            ForEach(thermal) { row in
                                NavigationLink(value: row.deviceId) {
                                    HStack(spacing: 6) {
                                        Text(row.name)
                                            .font(.subheadline.weight(.semibold))
                                            .foregroundStyle(RLTheme.text)
                                            .lineLimit(1)
                                        Spacer()
                                        if let cpu = row.cpu { tempBadge("CPU", cpu, unit: tu) }
                                        if let dk = row.disk { tempBadge((row.disks ?? 0) > 0 ? "\(row.disks!)d" : "Disk", dk, unit: tu) }
                                        if let air = row.air { tempBadge("Air", air, unit: tu) }
                                    }
                                    .padding(.vertical, 5)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(14)
                        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
                        .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
                    }
                }
                .padding(14)
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .refreshable {
                await store.refresh()
                await loadTemps()
            }
            .navigationTitle("Temperatures")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if store.view?.role == "admin" {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button {
                            showConfigSheet = true
                        } label: {
                            Image(systemName: "slider.horizontal.3")
                                .foregroundStyle(RLTheme.teal)
                        }
                    }
                }
            }
            .navigationDestination(for: String.self) { devId in
                DeviceDetailView(deviceId: devId, initialName: store.view?.device(id: devId)?.name ?? "Device")
            }
            .sheet(isPresented: $showConfigSheet) {
                ThermalConfigSheet(
                    initial: history?.config ?? store.view?.settings.thermal ?? .defaultValue,
                    onSaved: { saved in
                        hours = saved.defaultWindowHours
                        mode = saved.defaultMode
                        showThresholds = saved.showThresholds ?? true
                        Task { await loadTemps() }
                    }
                )
            }
            .task {
                syncDefaultsIfNeeded()
                await loadTemps()
            }
            .onChange(of: hours) { _, _ in Task { await loadTemps() } }
            .onChange(of: mode) { _, _ in Task { await loadTemps() } }
            .onChange(of: roleFilter) { _, _ in Task { await loadTemps() } }
            .onChange(of: includeHidden) { _, _ in Task { await loadTemps() } }
        }
    }

    private var roleFilterOptions: [(String, String)] {
        [
            ("", "All"),
            ("ambient,inlet,exhaust", "Air"),
            ("cpu", "CPU"),
            ("disk", "Drives"),
            ("gpu", "GPU"),
            ("board,other", "Board"),
        ]
    }

    private func syncDefaultsIfNeeded() {
        guard !defaultsSynced, let cfg = store.view?.settings.thermal else { return }
        defaultsSynced = true
        hours = cfg.defaultWindowHours > 0 ? cfg.defaultWindowHours : 24
        mode = cfg.defaultMode == "detail" ? "detail" : "simple"
        layout = cfg.groupBy == "overlay" ? .overlay : (cfg.groupBy == "role" ? .role : .device)
        includeHidden = cfg.includeHidden ?? false
        showThresholds = cfg.showThresholds ?? true
    }

    private func loadTemps() async {
        guard !store.serverURL.isEmpty else { return }
        do {
            let res = try await store.client.fetchTemps(
                base: store.serverURL,
                cookie: store.sessionCookie,
                hours: hours,
                mode: mode,
                roles: mode == "detail" ? roleFilter : nil,
                includeHidden: mode == "detail" && includeHidden,
                maxPoints: 240
            )
            history = res
            errorMsg = nil
        } catch {
            errorMsg = error.localizedDescription
        }
    }

    private func chipButton(_ title: String, active: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(active ? Color.black : RLTheme.muted)
                .padding(.horizontal, 11)
                .padding(.vertical, 6)
                .background(active ? RLTheme.teal : RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).stroke(active ? Color.clear : RLTheme.border, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func heroRow(_ s: Summary, unit: String) -> some View {
        HStack(spacing: 8) {
            if let amb = s.ambient {
                metricTile("RACK AIR", RLTheme.formatTemp(amb.value, unit: unit), RLTheme.statusColor(amb.status))
            }
            if let hot = s.hottest {
                metricTile("HOTTEST", RLTheme.formatTemp(hot.value, unit: unit), RLTheme.statusColor(hot.status))
            }
            if let hum = s.humidity {
                metricTile("HUMIDITY", String(format: "%.0f%%", hum.value), RLTheme.blue)
            }
        }
    }

    private func metricTile(_ title: String, _ value: String, _ color: Color) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title).font(.caption2.bold()).foregroundStyle(RLTheme.muted)
            Text(value).font(.title3.monospacedDigit().bold()).foregroundStyle(color)
        }
        .padding(11)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).stroke(RLTheme.border, lineWidth: 1))
    }

    private func tempBadge(_ tag: String, _ tp: TempPoint, unit: String) -> some View {
        let c = RLTheme.tempColor(tp.value, warn: tp.warn, crit: tp.crit, status: tp.status)
        return Text("\(tag) \(RLTheme.formatTemp(tp.value, unit: unit))")
            .font(.caption2.monospacedDigit().bold())
            .foregroundStyle(c)
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(c.opacity(0.16), in: RoundedRectangle(cornerRadius: 6))
            .overlay(RoundedRectangle(cornerRadius: 6).stroke(c.opacity(0.4), lineWidth: 1))
    }
}

private struct ThermalConfigSheet: View {
    @EnvironmentObject private var store: RackLumeStore
    @Environment(\.dismiss) private var dismiss

    @State private var cfg: ThermalConfig
    @State private var saving = false
    @State private var errText: String?
    let onSaved: (ThermalConfig) -> Void

    init(initial: ThermalConfig, onSaved: @escaping (ThermalConfig) -> Void) {
        self._cfg = State(initialValue: initial)
        self.onSaved = onSaved
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Temperature Logging") {
                    Picker("Retention window", selection: $cfg.retentionHours) {
                        ForEach([12, 24, 36, 48, 72, 168], id: \.self) { h in
                            Text(h == 168 ? "7 days (168h)" : "\(h) hours").tag(h)
                        }
                    }
                    Picker("Sample interval", selection: $cfg.sampleIntervalSec) {
                        Text("Every 15s").tag(15)
                        Text("Every 30s").tag(30)
                        Text("Every 60s (recommended)").tag(60)
                        Text("Every 2 min").tag(120)
                        Text("Every 5 min").tag(300)
                    }
                    Picker("Default graph window", selection: $cfg.defaultWindowHours) {
                        ForEach([1, 6, 12, 24, 36, 48, 72, 168].filter { $0 <= cfg.retentionHours }, id: \.self) { h in
                            Text("Last \(h)h").tag(h)
                        }
                    }
                }

                Section("Graph Defaults") {
                    Picker("Default view", selection: $cfg.defaultMode) {
                        Text("Simple").tag("simple")
                        Text("Detail (all sensors)").tag("detail")
                    }
                    Picker("Default layout", selection: $cfg.groupBy) {
                        Text("By device").tag("device")
                        Text("Combined overlay").tag("overlay")
                        Text("By role").tag("role")
                    }
                    Toggle("Log every physical drive temp", isOn: Binding(
                        get: { cfg.includeDrives ?? true },
                        set: { cfg.includeDrives = $0 }
                    ))
                    Toggle("Include hidden BMC sensors", isOn: Binding(
                        get: { cfg.includeHidden ?? false },
                        set: { cfg.includeHidden = $0 }
                    ))
                    Toggle("Draw warn / crit threshold lines", isOn: Binding(
                        get: { cfg.showThresholds ?? true },
                        set: { cfg.showThresholds = $0 }
                    ))
                }

                Section("TV Auto-Scroll") {
                    Toggle("Cycle TV across Rack, Overview & Temps", isOn: Binding(
                        get: { cfg.tvCycleBoards ?? true },
                        set: { cfg.tvCycleBoards = $0 }
                    ))
                    Stepper("Seconds per page: \(cfg.tvRotateSec ?? 25)s", value: Binding(
                        get: { cfg.tvRotateSec ?? 25 },
                        set: { cfg.tvRotateSec = $0 }
                    ), in: 10...120, step: 5)
                }

                if let errText {
                    Section {
                        Text(errText).foregroundStyle(RLTheme.crit)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(RLTheme.bg.ignoresSafeArea())
            .navigationTitle("Configure Temps")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(saving ? "Saving…" : "Save") {
                        Task { await save() }
                    }
                    .disabled(saving)
                }
            }
            .onChange(of: cfg.retentionHours) { _, newRet in
                if cfg.defaultWindowHours > newRet { cfg.defaultWindowHours = newRet }
            }
        }
    }

    private func save() async {
        saving = true
        errText = nil
        defer { saving = false }
        var toSave = cfg
        toSave.defaultWindowHours = min(toSave.defaultWindowHours, toSave.retentionHours)
        do {
            try await store.client.saveThermalConfig(base: store.serverURL, cookie: store.sessionCookie, config: toSave)
            onSaved(toSave)
            dismiss()
        } catch {
            errText = error.localizedDescription
        }
    }
}
