// SPDX-License-Identifier: MIT
import SwiftUI

struct ProblemsView: View {
    @EnvironmentObject private var store: RackLumeStore

    var body: some View {
        NavigationStack {
            ScrollView {
                if let view = store.view {
                    let probs = view.summary.problems ?? []
                    let failed = view.sources.failed ?? []

                    VStack(alignment: .leading, spacing: 12) {
                        if probs.isEmpty && failed.isEmpty {
                            VStack(spacing: 8) {
                                Image(systemName: "checkmark.circle.fill")
                                    .font(.system(size: 40))
                                    .foregroundStyle(RLTheme.ok)
                                Text("All systems healthy")
                                    .font(.headline)
                                    .foregroundStyle(RLTheme.ok)
                                Text("\(view.summary.online) of \(view.summary.total) devices reporting normally.")
                                    .font(.subheadline)
                                    .foregroundStyle(RLTheme.muted)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 36)
                            .background(RLTheme.ok.opacity(0.10), in: RoundedRectangle(cornerRadius: 14))
                            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.ok.opacity(0.35), lineWidth: 1))
                        }

                        if !failed.isEmpty {
                            VStack(alignment: .leading, spacing: 6) {
                                Text("Failing integrations")
                                    .font(.subheadline.bold())
                                    .foregroundStyle(RLTheme.crit)
                                ForEach(failed, id: \.self) { f in
                                    Text("• \(f)").font(.caption).foregroundStyle(RLTheme.text)
                                }
                            }
                            .padding(14)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(RLTheme.crit.opacity(0.14), in: RoundedRectangle(cornerRadius: 14))
                            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.crit, lineWidth: 1))
                        }

                        ForEach(probs) { prob in
                            let c = RLTheme.statusColor(prob.status)
                            NavigationLink(value: prob.deviceId) {
                                VStack(alignment: .leading, spacing: 6) {
                                    HStack {
                                        Text(prob.name)
                                            .font(.headline)
                                            .foregroundStyle(RLTheme.text)
                                        Spacer()
                                        StatusPill(status: prob.status)
                                    }
                                    Text(prob.text)
                                        .font(.subheadline)
                                        .foregroundStyle(RLTheme.muted)
                                }
                                .padding(14)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
                                .overlay(RoundedRectangle(cornerRadius: 14).stroke(c.opacity(0.7), lineWidth: 1))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(14)
                }
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .refreshable { await store.refresh() }
            .navigationTitle("Alerts")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: String.self) { devId in
                DeviceDetailView(deviceId: devId, initialName: store.view?.device(id: devId)?.name ?? "Device")
            }
        }
    }
}
