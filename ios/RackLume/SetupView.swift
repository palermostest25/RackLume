// SPDX-License-Identifier: MIT
import SwiftUI

struct SetupView: View {
    @EnvironmentObject private var store: RackLumeStore

    enum AuthMode: String, CaseIterable {
        case login = "Admin login"
        case pair = "Pair as display"
    }

    @State private var stepServer: String = ""
    @State private var manualAddress: String = ""
    @State private var discovered: [DiscoveredServer] = []
    @State private var scanning: Bool = false
    @State private var busy: Bool = false
    @State private var errorMessage: String?

    @State private var authMode: AuthMode = .login
    @State private var username: String = "admin"
    @State private var password: String = ""

    @State private var pairCode: String = ""
    @State private var pairStatus: String = ""
    @State private var pairTask: Task<Void, Never>?

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 8) {
                            Text("RackLume")
                                .font(.largeTitle.bold())
                                .foregroundStyle(RLTheme.text)
                            Circle().fill(RLTheme.teal).frame(width: 10, height: 10)
                        }
                        Text(stepServer.isEmpty
                             ? "Connect to your RackLume server on Wi-Fi or enter its address."
                             : "Sign in to \(stepServer.replacingOccurrences(of: "http://", with: "").replacingOccurrences(of: "https://", with: ""))")
                            .font(.subheadline)
                            .foregroundStyle(RLTheme.muted)
                    }

                    if let notice = store.authNotice, !notice.isEmpty {
                        banner(notice, color: RLTheme.warn)
                    }
                    if let err = errorMessage, !err.isEmpty {
                        banner(err, color: RLTheme.crit)
                    }

                    if stepServer.isEmpty {
                        serverSelectionSection
                    } else {
                        authSection
                    }
                }
                .padding(20)
            }
            .background(RLTheme.bg.ignoresSafeArea())
            .onAppear {
                if !store.serverURL.isEmpty {
                    stepServer = store.serverURL
                    manualAddress = store.serverURL
                } else {
                    startDiscovery()
                }
            }
            .onDisappear {
                pairTask?.cancel()
            }
        }
    }

    private var serverSelectionSection: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 10) {
                HStack {
                    Text(scanning ? "Scanning local network…" : (discovered.isEmpty ? "No servers found automatically" : "Found on Wi-Fi"))
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(scanning ? RLTheme.teal : (discovered.isEmpty ? RLTheme.muted : RLTheme.ok))
                    Spacer()
                    if scanning {
                        ProgressView().tint(RLTheme.teal).scaleEffect(0.8)
                    } else {
                        Button("Rescan") { startDiscovery() }
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(RLTheme.teal)
                    }
                }

                ForEach(discovered) { srv in
                    Button {
                        Task { await connectToServer(srv.baseURL) }
                    } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(srv.baseURL.replacingOccurrences(of: "http://", with: "").replacingOccurrences(of: "https://", with: ""))
                                    .font(.callout.monospaced().bold())
                                    .foregroundStyle(RLTheme.text)
                                Text(srv.detail)
                                    .font(.caption)
                                    .foregroundStyle(RLTheme.teal)
                            }
                            Spacer()
                            Image(systemName: "chevron.right")
                                .foregroundStyle(RLTheme.muted)
                        }
                        .padding(12)
                        .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
                        .overlay(RoundedRectangle(cornerRadius: 10).stroke(RLTheme.teal.opacity(0.6), lineWidth: 1))
                    }
                }
            }
            .padding(14)
            .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))

            VStack(alignment: .leading, spacing: 10) {
                Text("Server address")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(RLTheme.text)

                TextField("http://192.168.1.50:7656", text: $manualAddress)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .padding(12)
                    .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
                    .overlay(RoundedRectangle(cornerRadius: 10).stroke(RLTheme.border, lineWidth: 1))

                Button {
                    Task { await connectManual() }
                } label: {
                    HStack {
                        Spacer()
                        Text(busy ? "Checking…" : "Connect")
                            .fontWeight(.semibold)
                        Spacer()
                    }
                    .padding(.vertical, 12)
                    .background(RLTheme.teal, in: RoundedRectangle(cornerRadius: 10))
                    .foregroundStyle(Color.black)
                }
                .disabled(busy)
            }
            .padding(14)
            .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
        }
    }

    private var authSection: some View {
        VStack(alignment: .leading, spacing: 16) {
            Button {
                pairTask?.cancel()
                stepServer = ""
                errorMessage = nil
                startDiscovery()
            } label: {
                Label("Change server", systemImage: "chevron.left")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(RLTheme.teal)
            }

            Picker("Sign in method", selection: $authMode) {
                ForEach(AuthMode.allCases, id: \.self) { mode in
                    Text(mode.rawValue).tag(mode)
                }
            }
            .pickerStyle(.segmented)
            .onChange(of: authMode) { _, mode in
                errorMessage = nil
                if mode == .pair {
                    startPairing()
                } else {
                    pairTask?.cancel()
                }
            }

            VStack(alignment: .leading, spacing: 12) {
                if authMode == .login {
                    Text("Username").font(.caption).foregroundStyle(RLTheme.muted)
                    TextField("admin", text: $username)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .padding(12)
                        .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
                        .overlay(RoundedRectangle(cornerRadius: 10).stroke(RLTheme.border, lineWidth: 1))

                    Text("Password").font(.caption).foregroundStyle(RLTheme.muted)
                    SecureField("Administrator password", text: $password)
                        .padding(12)
                        .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 10))
                        .overlay(RoundedRectangle(cornerRadius: 10).stroke(RLTheme.border, lineWidth: 1))

                    Button {
                        Task { await performLogin() }
                    } label: {
                        HStack {
                            Spacer()
                            Text(busy ? "Signing in…" : "Sign in")
                                .fontWeight(.semibold)
                            Spacer()
                        }
                        .padding(.vertical, 12)
                        .background(RLTheme.teal, in: RoundedRectangle(cornerRadius: 10))
                        .foregroundStyle(Color.black)
                    }
                    .disabled(busy)
                    .padding(.top, 4)
                } else {
                    Text("Approve this pairing code in RackLume under Administration → Displays.")
                        .font(.subheadline)
                        .foregroundStyle(RLTheme.muted)

                    Text(pairCode.isEmpty ? "……" : pairCode)
                        .font(.system(size: 36, weight: .bold, design: .monospaced))
                        .tracking(8)
                        .foregroundStyle(RLTheme.teal)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 20)
                        .background(RLTheme.surfaceAlt, in: RoundedRectangle(cornerRadius: 12))
                        .overlay(RoundedRectangle(cornerRadius: 12).stroke(RLTheme.border, lineWidth: 1))

                    Text(pairStatus)
                        .font(.caption)
                        .foregroundStyle(RLTheme.muted)
                        .frame(maxWidth: .infinity)

                    Button("Generate new code") { startPairing() }
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(RLTheme.teal)
                        .frame(maxWidth: .infinity)
                }
            }
            .padding(16)
            .background(RLTheme.surface, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).stroke(RLTheme.border, lineWidth: 1))
        }
    }

    private func banner(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.footnote)
            .foregroundStyle(color)
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(color.opacity(0.14), in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).stroke(color.opacity(0.45), lineWidth: 1))
    }

    private func startDiscovery() {
        scanning = true
        discovered = []
        Task {
            let hits = await store.client.discoverServers()
            discovered = hits
            scanning = false
        }
    }

    private func connectManual() async {
        let normalized = RackLumeClient.normalizeURL(manualAddress)
        guard !normalized.isEmpty else {
            errorMessage = "Enter a server URL (e.g. 192.168.1.50:7656)."
            return
        }
        errorMessage = nil
        busy = true
        defer { busy = false }
        guard await store.client.probeHealth(base: normalized, timeout: 3.0) != nil else {
            errorMessage = "Could not reach RackLume at \(normalized)."
            return
        }
        await connectToServer(normalized)
    }

    private func connectToServer(_ base: String) async {
        errorMessage = nil
        busy = true
        defer { busy = false }
        do {
            let sess = try await store.client.fetchSession(base: base, cookie: store.sessionCookie)
            if let role = sess.role, !role.isEmpty {
                store.setServerAndSession(url: base, cookie: store.sessionCookie, role: role)
            } else {
                stepServer = base
            }
        } catch {
            stepServer = base
            errorMessage = error.localizedDescription
        }
    }

    private func performLogin() async {
        let u = username.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !u.isEmpty, !password.isEmpty else {
            errorMessage = "Enter username and password."
            return
        }
        errorMessage = nil
        busy = true
        defer { busy = false }
        do {
            let cookie = try await store.client.login(base: stepServer, username: u, password: password)
            password = ""
            store.setServerAndSession(url: stepServer, cookie: cookie, role: "admin")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func startPairing() {
        pairTask?.cancel()
        pairCode = ""
        pairStatus = "Requesting pairing code…"
        let base = stepServer
        pairTask = Task {
            do {
                let started = try await store.client.pairStart(base: base, existingPairCookie: nil)
                pairCode = started.code
                pairStatus = "Waiting for approval…"
                while !Task.isCancelled {
                    try await Task.sleep(nanoseconds: 2_200_000_000)
                    let poll = try await store.client.pairPoll(base: base, pairCookie: started.pairCookie)
                    if poll.paired, let sc = poll.sessionCookie {
                        store.setServerAndSession(url: base, cookie: sc, role: "display")
                        return
                    }
                    if poll.expired {
                        pairStatus = "Code expired. Tap Generate new code."
                        return
                    }
                }
            } catch {
                if !Task.isCancelled {
                    pairStatus = "Pairing error: \(error.localizedDescription)"
                }
            }
        }
    }
}
