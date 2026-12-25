// SPDX-License-Identifier: MIT
import SwiftUI
import WebKit

struct SettingsView: View {
    @EnvironmentObject private var store: RackLumeStore
    @State private var showWebAdmin = false

    var body: some View {
        NavigationStack {
            List {
                Section("Connection") {
                    LabeledContent("Server", value: store.serverURL)
                    LabeledContent("Stream", value: store.streamNote)
                    LabeledContent("Role", value: store.view?.role ?? "—")
                    if let at = store.view?.at, !at.isEmpty {
                        LabeledContent("Last update", value: RLTheme.formatAgo(at))
                    }
                }

                Section("Display") {
                    Picker("Temperature unit", selection: Binding(
                        get: { store.tempUnitOverride },
                        set: { store.setTempUnitOverride($0) }
                    )) {
                        Text("Server default").tag("")
                        Text("Celsius (°C)").tag("C")
                        Text("Fahrenheit (°F)").tag("F")
                    }
                }

                if let links = store.view?.links, !links.isEmpty {
                    Section("Quick links") {
                        ForEach(links) { lk in
                            if let url = URL(string: lk.url) {
                                Link(destination: url) {
                                    HStack {
                                        Text(lk.label).foregroundStyle(RLTheme.text)
                                        Spacer()
                                        Image(systemName: "arrow.up.right.square").foregroundStyle(RLTheme.teal)
                                    }
                                }
                            }
                        }
                    }
                }

                Section("Actions") {
                    Button {
                        showWebAdmin = true
                    } label: {
                        Label("Open RackLume Admin", systemImage: "wrench.and.screwdriver.fill")
                            .foregroundStyle(RLTheme.teal)
                    }

                    Button {
                        store.changeServer()
                    } label: {
                        Label("Change server", systemImage: "network")
                            .foregroundStyle(RLTheme.text)
                    }

                    Button(role: .destructive) {
                        Task { await store.signOut() }
                    } label: {
                        Label("Sign out", systemImage: "rectangle.portrait.and.arrow.right")
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(RLTheme.bg.ignoresSafeArea())
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .sheet(isPresented: $showWebAdmin) {
                NavigationStack {
                    WebAdminRepresentable(baseURL: store.serverURL, sessionCookie: store.sessionCookie)
                        .ignoresSafeArea(edges: .bottom)
                        .navigationTitle("RackLume Admin")
                        .navigationBarTitleDisplayMode(.inline)
                        .toolbar {
                            ToolbarItem(placement: .topBarTrailing) {
                                Button("Done") { showWebAdmin = false }
                            }
                        }
                }
            }
        }
    }
}

private struct WebAdminRepresentable: UIViewRepresentable {
    let baseURL: String
    let sessionCookie: String?

    func makeUIView(context: Context) -> WKWebView {
        let cfg = WKWebViewConfiguration()
        cfg.websiteDataStore = .nonPersistent()
        let web = WKWebView(frame: .zero, configuration: cfg)
        web.isOpaque = false
        web.backgroundColor = UIColor(red: 0.043, green: 0.051, blue: 0.063, alpha: 1)

        guard let url = URL(string: "\(baseURL)/admin") else { return web }
        if let raw = sessionCookie, let eq = raw.firstIndex(of: "="), let host = url.host {
            let name = String(raw[..<eq])
            let val = String(raw[raw.index(after: eq)...])
            if let cookie = HTTPCookie(properties: [
                .domain: host,
                .path: "/",
                .name: name,
                .value: val,
            ]) {
                cfg.websiteDataStore.httpCookieStore.setCookie(cookie) {
                    web.load(URLRequest(url: url))
                }
                return web
            }
        }
        web.load(URLRequest(url: url))
        return web
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}
}
