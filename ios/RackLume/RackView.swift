// SPDX-License-Identifier: MIT
import SwiftUI

struct RackView: View {
    @EnvironmentObject private var store: RackLumeStore

    private var activeRackPayload: ViewPayload? {
        if let rv = store.rackView, rv.rack != nil { return rv }
        if let v = store.view, v.rack != nil { return v }
        return nil
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                if let payload = activeRackPayload, let rack = payload.rack {
                    let slots = rack.slots ?? []
                    let tu = store.effectiveTempUnit
                    let topMap = Dictionary(
                        slots.map { (min(rack.units, $0.u + max(1, $0.height) - 1), $0) },
                        uniquingKeysWith: { first, _ in first }
                    )
                    let covered: Set<Int> = Set(slots.flatMap { sl in
                        sl.u ... min(rack.units, sl.u + max(1, sl.height) - 1)
                    })

                    VStack(alignment: .leading, spacing: 10) {
                        Text("\(rack.name) · \(rack.units)U")
                            .font(.headline)
                            .foregroundStyle(RLTheme.text)

                        VStack(spacing: 4) {
                            ForEach((1...max(1, rack.units)).reversed(), id: \.self) { u in
                                if let sl = topMap[u] {
                                    let dev = sl.deviceId.flatMap { id in
                                        payload.device(id: id) ?? store.view?.device(id: id)
                                    }
                                    rackSlotRow(u: u, slot: sl, device: dev, tempUnit: tu)
                                } else if !covered.contains(u) {
                                    HStack(spacing: 8) {
                                        Text(String(format: "%2dU", u))
                                            .font(.caption2.monospacedDigit())
                                            .foregroundStyle(RLTheme.dim.opacity(0.6))
                                            .frame(width: 28, alignment: .trailing)
                                        RoundedRectangle(cornerRadius: 4)
                                            .fill(Color.white.opacity(0.03))
                                            .frame(height: 18)
                                    }
                                }
                            }
                        }
                        .padding(10)
                        .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
                        .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
                    }
                    .padding(14)
                } else {
                    VStack(spacing: 10) {
                        ProgressView().tint(RLTheme.teal)
                        Text("Loading rack elevation…")
                            .font(.subheadline)
                            .foregroundStyle(RLTheme.muted)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.top, 80)
                }
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .task { await store.ensureRackLoaded() }
            .refreshable {
                store.rackView = nil
                await store.ensureRackLoaded()
            }
            .navigationTitle("Rack")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: String.self) { devId in
                DeviceDetailView(deviceId: devId, initialName: store.view?.device(id: devId)?.name ?? "Device")
            }
        }
    }

    @ViewBuilder
    private func rackSlotRow(u: Int, slot: RackSlot, device: CardDevice?, tempUnit: String) -> some View {
        let stCol = device.map { RLTheme.statusColor($0.status) } ?? RLTheme.dim
        let title = device?.name ?? slot.label ?? "Occupied"
        let h = CGFloat(max(44, max(1, slot.height) * 36))

        let row = HStack(spacing: 8) {
            Text(String(format: "%2dU", u))
                .font(.caption2.monospacedDigit())
                .foregroundStyle(RLTheme.dim)
                .frame(width: 28, alignment: .trailing)

            HStack(spacing: 10) {
                RoundedRectangle(cornerRadius: 2)
                    .fill(stCol)
                    .frame(width: 4)
                    .padding(.vertical, 4)

                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(RLTheme.text)
                    .lineLimit(1)

                Spacer()

                if let dev = device {
                    if let pt = dev.primaryTempSensor, let val = pt.value {
                        Text(RLTheme.formatTemp(val, unit: tempUnit))
                            .font(.caption.monospacedDigit().bold())
                            .foregroundStyle(RLTheme.tempColor(val, warn: pt.warn, crit: pt.crit, status: pt.status))
                    } else if let ch = dev.ups?.charge {
                        Text(String(format: "%.0f%%", ch))
                            .font(.caption.monospacedDigit().bold())
                            .foregroundStyle(stCol)
                    } else if let cpu = dev.cpu {
                        Text(String(format: "CPU %.0f%%", cpu))
                            .font(.caption.monospacedDigit().bold())
                            .foregroundStyle(stCol)
                    }
                }
            }
            .padding(.horizontal, 10)
            .frame(maxWidth: .infinity, minHeight: h)
            .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 9))
            .overlay(
                RoundedRectangle(cornerRadius: 9)
                    .stroke((device?.status ?? "ok") == "ok" ? RLTheme.border : stCol.opacity(0.75), lineWidth: 1)
            )
        }

        if let dev = device {
            NavigationLink(value: dev.id) { row }.buttonStyle(.plain)
        } else {
            row
        }
    }
}
