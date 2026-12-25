// SPDX-License-Identifier: MIT
import SwiftUI

struct ThermalView: View {
    @EnvironmentObject private var store: RackLumeStore

    var body: some View {
        NavigationStack {
            ScrollView {
                if let view = store.view {
                    let tu = store.effectiveTempUnit
                    VStack(alignment: .leading, spacing: 14) {
                        heroRow(view.summary, unit: tu)

                        if let thermal = view.summary.thermal, !thermal.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                Text("TEMPERATURE STRIP")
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
                                            if let cpu = row.cpu {
                                                tempBadge("CPU", cpu, unit: tu)
                                            }
                                            if let dk = row.disk {
                                                tempBadge((row.disks ?? 0) > 0 ? "\(row.disks!)d" : "Disk", dk, unit: tu)
                                            }
                                            if let air = row.air {
                                                tempBadge("Air", air, unit: tu)
                                            }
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

                        ForEach(view.devices.filter { !($0.disks ?? []).isEmpty }) { dev in
                            let disks = dev.disks ?? []
                            NavigationLink(value: dev.id) {
                                VStack(alignment: .leading, spacing: 8) {
                                    Text("\(dev.name.uppercased()) DRIVES (\(disks.count))")
                                        .font(.caption2.bold())
                                        .foregroundStyle(RLTheme.muted)

                                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 104), spacing: 8)], spacing: 8) {
                                        ForEach(disks) { dk in
                                            let c = dk.temperature.map { RLTheme.tempColor($0, warn: 45, crit: 55, status: dk.status) } ?? RLTheme.muted
                                            VStack(alignment: .leading, spacing: 2) {
                                                Text(dk.device)
                                                    .font(.caption2.monospaced())
                                                    .foregroundStyle(RLTheme.muted)
                                                    .lineLimit(1)
                                                Text(dk.temperature.map { RLTheme.formatTemp($0, unit: tu) } ?? "—")
                                                    .font(.subheadline.monospacedDigit().bold())
                                                    .foregroundStyle(c)
                                            }
                                            .padding(9)
                                            .frame(maxWidth: .infinity, alignment: .leading)
                                            .background(c.opacity(0.12), in: RoundedRectangle(cornerRadius: 9))
                                            .overlay(RoundedRectangle(cornerRadius: 9).stroke(c.opacity(0.35), lineWidth: 1))
                                        }
                                    }
                                }
                                .padding(14)
                                .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
                                .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(14)
                }
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .refreshable { await store.refresh() }
            .navigationTitle("Thermal")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: String.self) { devId in
                DeviceDetailView(deviceId: devId, initialName: store.view?.device(id: devId)?.name ?? "Device")
            }
        }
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
        .padding(12)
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
