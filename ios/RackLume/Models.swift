// SPDX-License-Identifier: MIT
import Foundation

struct SessionInfo: Codable, Sendable {
    let setupRequired: Bool
    let siteName: String
    let theme: String
    let version: String
    let role: String?
    let displayId: String?
}

struct HealthInfo: Codable, Sendable {
    let status: String?
    let version: String?
    let integrations: Int?
    let failingIntegrations: Int?
    let devices: Int?
    let viewAt: String?
}

struct Reason: Codable, Identifiable, Sendable {
    let code: String
    let severity: String
    let text: String
    var id: String { "\(code):\(text)" }
}

struct Sensor: Codable, Identifiable, Sendable {
    let id: String
    let label: String
    let role: String
    let value: Double?
    let unit: String
    let source: String
    let valid: Bool
    let warn: Double?
    let crit: Double?
    let status: String?
    let hidden: Bool?
    let group: String?
}

struct Usage: Codable, Sendable {
    let used: Double
    let total: Double
    let percent: Double?

    var effectivePercent: Double {
        if let p = percent { return p }
        guard total > 0 else { return 0 }
        return (used / total) * 100.0
    }
}

struct Volume: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let kind: String
    let usage: Usage?
    let health: String?
    let status: String
    let notes: [String]?
    let shared: Bool?
}

struct Disk: Codable, Identifiable, Sendable {
    let id: String
    let device: String
    let model: String?
    let serial: String?
    let type: String?
    let sizeBytes: Double?
    let temperature: Double?
    let health: String?
    let status: String
    let notes: [String]?
    let pool: String?
}

struct GPU: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let temperature: Double?
    let hotspot: Double?
    let utilization: Double?
    let memory: Usage?
    let powerW: Double?
}

struct UPSInfo: Codable, Sendable {
    let onBattery: Bool
    let lowBattery: Bool
    let statusText: String
    let charge: Double?
    let runtimeSec: Double?
    let loadPercent: Double?
    let inputV: Double?
    let outputV: Double?
}

/// A rack cooler switched by RackPilot. `on` is nil when its state isn't known right now.
struct Cooler: Codable, Sendable {
    let on: Bool?
    let mode: String
    let canControl: Bool
    let powerW: Double?
    let todayWh: Double?
    let monthWh: Double?
    let temperatureC: Double?
    let temperatureOld: Bool?
    let onAboveC: Double?
    let offAtOrBelowC: Double?
    let minOnUntil: String?
    let runUntil: String?
    let minOnSec: Int?
    let canTimer: Bool?
    let canConfigure: Bool?
    let autoEnabled: Bool?
    let autoBlocked: Bool?
    let autoPausedUntil: String?
    let reason: String?

    /// "On · automatic · 212 W"
    var line: String {
        [
            Self.stateText(on),
            mode == "auto" ? "automatic" : (mode.isEmpty ? nil : "manual"),
            powerW.map { String(format: "%.0f W", $0) },
        ].compactMap { $0 }.joined(separator: " · ")
    }

    /// One line on what the temperature rule will do.
    var autoLine: String? {
        guard let autoEnabled else { return nil }
        if !autoEnabled { return "Automatic is off: it only runs when you turn it on" }
        if autoBlocked == true { return "Automatic can't act: RackPilot's master switch is off" }
        if let iso = autoPausedUntil, let until = RLTheme.parseISO(iso), until > Date() { return "Automatic is paused after you turned it off" }
        var s = "Automatic is on"
        if let t = onAboveC { s += ": starts above \(Self.degrees(t))" }
        if let m = minOnSec, m > 0 { s += ", runs at least \(RLTheme.formatDuration(m))" }
        return s
    }

    static func degrees(_ v: Double) -> String { v.formatted(.number.precision(.fractionLength(0...1))) + " °C" }

    static func stateText(_ on: Bool?) -> String {
        guard let on else { return "Unknown" }
        return on ? "On" : "Off"
    }
}

struct CoolerRule: Codable, Identifiable, Sendable {
    var id: String { "rule" }
    var onAboveC: Double
    var offAtOrBelowC: Double
    var minOnSec: Int
    var autoEnabled: Bool
}

struct CoolerSummary: Codable, Sendable {
    let deviceId: String
    let name: String
    let on: Bool?
}

struct PortInfo: Codable, Identifiable, Sendable {
    let n: Int
    let name: String?
    let up: Bool
    let speedMbps: Double?
    let poe: Bool?
    let uplink: Bool?
    let sfp: Bool?
    let disabled: Bool?
    let rateBps: Double?
    var id: Int { n }
}

struct NetworkInfo: Codable, Sendable {
    let portsUp: Int
    let portsTotal: Int
    let inBps: Double?
    let outBps: Double?
    let errors: Double?
    let uplink: String?
    let wan: String?
    let wanIp: String?
    let isp: String?
    let latencyMs: Double?
    let clients: Int?
    let poeW: Double?
    let ports: [PortInfo]?
}

struct Guest: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let type: String
    let status: String
    let cpu: Double?
    let mem: Double?
    let memUsed: Double?
    let detail: String?
}

struct CheckItem: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let group: String?
    let status: String
    let text: String?
    let latencyMs: Double?
    let certDays: Double?
    let url: String?
    let since: String?
}

struct LinkItem: Codable, Identifiable, Sendable {
    let label: String
    let url: String
    var id: String { "\(label)|\(url)" }
}

struct Fact: Codable, Identifiable, Sendable {
    let label: String
    let value: String
    var id: String { "\(label)|\(value)" }
}

struct SourceRef: Codable, Identifiable, Sendable {
    let integration: String
    let type: String
    let detail: String?
    let lastSeen: String
    var id: String { "\(integration)|\(type)|\(detail ?? "")" }
}

struct CountPair: Codable, Sendable {
    let running: Int
    let total: Int
}

struct DiskSummary: Codable, Sendable {
    let count: Int
    let hottest: Double?
    let problems: Int
}

struct FanSummary: Codable, Sendable {
    let count: Int
    let min: Double?
    let unit: String
    let bad: Int
}

struct CardDevice: Codable, Identifiable, Sendable {
    let id: String
    let aliases: [String]?
    let name: String
    let kind: String
    let subtitle: String?
    let icon: String?
    let location: String?
    let demo: Bool?
    let status: String
    let reasons: [Reason]?
    let lastSeen: String
    let expectedIntervalSec: Int?
    let cpu: Double?
    let cpuCount: Int?
    let memory: Usage?
    let swap: Usage?
    let uptimeSec: Int?
    let temps: [Sensor]?
    let fans: [Sensor]?
    let power: [Sensor]?
    let other: [Sensor]?
    let primarySensor: String?
    let gpus: [GPU]?
    let volumes: [Volume]?
    let disks: [Disk]?
    let ups: UPSInfo?
    let cooler: Cooler?
    let network: NetworkInfo?
    let guests: CountPair?
    let guestList: [Guest]?
    let apps: CountPair?
    let checks: [CheckItem]?
    let links: [LinkItem]?
    let facts: [Fact]?
    let sources: [SourceRef]?
    let link: String?

    let moreVolumes: Int?
    let moreGuests: Int?
    let diskSummary: DiskSummary?
    let fanSummary: FanSummary?
    let powerW: Double?
    let humidity: Double?
    let wide: Bool?
    let metrics: [String]?
    let spark: [String: [Double]]?
    let guestDots: String?
    let appDots: String?

    var primaryTempSensor: Sensor? {
        guard let temps, !temps.isEmpty else { return nil }
        if let primary = primarySensor,
           let match = temps.first(where: { $0.id == primary && $0.valid && $0.value != nil }) {
            return match
        }
        return temps
            .filter { $0.valid && $0.value != nil }
            .max(by: { ($0.value ?? -999) < ($1.value ?? -999) })
    }

    var preferredSpark: (key: String, values: [Double])? {
        guard let spark else { return nil }
        for k in ["temp", "ambient", "cpu", "net", "load", "latency", "power"] {
            if let arr = spark[k], arr.count >= 2 { return (k, arr) }
        }
        return nil
    }
}

struct Reading: Codable, Sendable {
    let label: String
    let value: Double
    let unit: String
    let status: String
    let deviceId: String?
    let stale: Bool?
}

struct TempPoint: Codable, Sendable {
    let label: String
    let value: Double
    let warn: Double?
    let crit: Double?
    let status: String
}

struct ThermalRow: Codable, Identifiable, Sendable {
    let deviceId: String
    let name: String
    let kind: String
    let status: String
    let stale: Bool?
    let cpu: TempPoint?
    let disk: TempPoint?
    let disks: Int?
    let air: TempPoint?
    var id: String { deviceId }
}

struct WANReading: Codable, Sendable {
    let deviceId: String
    let name: String
    let state: String
    let ip: String?
    let isp: String?
    let latencyMs: Double?
    let inBps: Double?
    let outBps: Double?
    let clients: Int?
    let status: String
}

struct UpsSummary: Codable, Sendable {
    let name: String
    let text: String
    let charge: Double?
    let runtimeSec: Double?
    let status: String
    let deviceId: String
}

struct ProblemItem: Codable, Identifiable, Sendable {
    let deviceId: String
    let name: String
    let status: String
    let text: String
    var id: String { "\(deviceId)|\(status)|\(text)" }
}

struct Summary: Codable, Sendable {
    let total: Int
    let online: Int
    let warning: Int
    let critical: Int
    let stale: Int
    let offline: Int
    let ambient: Reading?
    let humidity: Reading?
    let hottest: Reading?
    let ups: UpsSummary?
    let problems: [ProblemItem]?
    let thermal: [ThermalRow]?
    let wan: WANReading?
    let cooler: CoolerSummary?
}

struct BoardRef: Codable, Identifiable, Sendable {
    let id: String
    let name: String
}

struct Board: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let mode: String?
    let columns: Int?
    let rows: Int?
    let compact: Bool?
    let rotateSec: Int?
    let layout: String?
    let rackId: String?
}

struct RackSlot: Codable, Identifiable, Sendable {
    let id: String
    let deviceId: String?
    let label: String?
    let style: String?
    let u: Int
    let height: Int
}

struct Rack: Codable, Identifiable, Sendable {
    let id: String
    let name: String
    let units: Int
    let slots: [RackSlot]?
}

struct ThermalConfig: Codable, Sendable {
    var retentionHours: Int
    var sampleIntervalSec: Int
    var defaultWindowHours: Int
    var defaultMode: String
    var groupBy: String
    var includeDrives: Bool?
    var includeHidden: Bool?
    var showThresholds: Bool?
    var pinnedSensors: [String]?
    var hiddenSensors: [String]?
    var tvCycleBoards: Bool?
    var tvCycleList: [String]?
    var tvRotateSec: Int?

    static let defaultValue = ThermalConfig(
        retentionHours: 24,
        sampleIntervalSec: 60,
        defaultWindowHours: 24,
        defaultMode: "simple",
        groupBy: "device",
        includeDrives: true,
        includeHidden: false,
        showThresholds: true,
        pinnedSensors: [],
        hiddenSensors: [],
        tvCycleBoards: true,
        tvCycleList: ["rack", "overview", "temps"],
        tvRotateSec: 25
    )
}

struct TempSample: Codable, Sendable, Identifiable {
    let t: Int64
    let v: Double
    var id: Int64 { t }
}

struct TempSeriesMeta: Codable, Sendable, Identifiable {
    let key: String
    let deviceId: String
    let deviceName: String
    let deviceKind: String
    let sensorId: String
    let label: String
    let role: String
    let primary: Bool?
    let hidden: Bool?
    let diskType: String?
    let warn: Double?
    let crit: Double?
    let status: String
    var id: String { key }
}

struct TempSeriesOut: Codable, Sendable, Identifiable {
    let key: String
    let deviceId: String
    let deviceName: String
    let deviceKind: String
    let sensorId: String
    let label: String
    let role: String
    let primary: Bool?
    let hidden: Bool?
    let diskType: String?
    let warn: Double?
    let crit: Double?
    let status: String
    let pinned: Bool?
    let current: Double?
    let min: Double?
    let max: Double?
    let avg: Double?
    let delta: Double?
    let points: [TempSample]
    var id: String { key }
}

struct TempHistoryResponse: Codable, Sendable {
    let from: Int64
    let to: Int64
    let hours: Int
    let retentionHours: Int
    let sampleIntervalSec: Int
    let mode: String
    let series: [TempSeriesOut]
    let allSensors: [TempSeriesMeta]?
    let config: ThermalConfig?
}

struct ViewSettings: Codable, Sendable {
    let tempUnit: String
    let clock24h: Bool
    let theme: String
    let thermal: ThermalConfig?
}

struct SourcesSummary: Codable, Sendable {
    let total: Int
    let failed: [String]?
}

struct ViewPayload: Codable, Sendable {
    let version: Int?
    let at: String
    let site: String
    let demo: Bool
    let settings: ViewSettings
    let board: Board
    let boards: [BoardRef]
    let devices: [CardDevice]
    let summary: Summary
    let role: String
    let sources: SourcesSummary
    let rack: Rack?
    let links: [LinkItem]?

    func device(id: String) -> CardDevice? {
        devices.first(where: { $0.id == id })
    }
}

struct HistoryPoint: Codable, Identifiable, Sendable {
    let t: Int64
    let temp: Double?
    let cpu: Double?
    let mem: Double?
    let powerW: Double?
    let netBps: Double?
    let latencyMs: Double?
    let load: Double?
    let ambient: Double?
    let disk: Double?
    var id: Int64 { t }
}

struct DeviceDetailResponse: Codable, Sendable {
    let device: CardDevice
    let history: [HistoryPoint]?
    let tempSeries: [TempSeriesOut]?
    let hours: Int?
    let retentionHours: Int?
    let sources: [SourceRef]?
    let link: String?
    let demo: Bool?
    let canControl: Bool?
}

struct DiscoveredServer: Identifiable, Hashable, Sendable {
    let baseURL: String
    let detail: String
    var id: String { baseURL }
}
