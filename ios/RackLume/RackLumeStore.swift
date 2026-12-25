// SPDX-License-Identifier: MIT
import Foundation
import SwiftUI

@MainActor
final class RackLumeStore: ObservableObject {
    @Published var serverURL: String
    @Published var sessionCookie: String?
    @Published var isAuthenticated: Bool
    @Published var selectedBoard: String
    @Published var tempUnitOverride: String // "", "C", "F"
    @Published var view: ViewPayload?
    @Published var rackView: ViewPayload?
    @Published var streamConnected: Bool = false
    @Published var streamNote: String = "Connecting…"
    @Published var authNotice: String?

    let client = RackLumeClient()
    private var streamTask: Task<Void, Never>?

    private enum Keys {
        static let server = "racklume.server"
        static let board = "racklume.board"
        static let tempUnit = "racklume.tempUnit"
    }

    init() {
        let savedServer = UserDefaults.standard.string(forKey: Keys.server) ?? ""
        let savedCookie = KeychainStore.load()
        self.serverURL = savedServer
        self.sessionCookie = savedCookie
        self.selectedBoard = UserDefaults.standard.string(forKey: Keys.board) ?? ""
        self.tempUnitOverride = UserDefaults.standard.string(forKey: Keys.tempUnit) ?? ""
        self.isAuthenticated = !savedServer.isEmpty && (savedCookie != nil)
        if self.isAuthenticated {
            startStreaming()
        }
    }

    var effectiveTempUnit: String {
        if !tempUnitOverride.isEmpty { return tempUnitOverride }
        return view?.settings.tempUnit ?? "C"
    }

    var problemCount: Int {
        view?.summary.problems?.count ?? 0
    }

    func setServerAndSession(url: String, cookie: String?, role: String) {
        let clean = RackLumeClient.normalizeURL(url)
        serverURL = clean
        sessionCookie = cookie
        authNotice = nil
        UserDefaults.standard.set(clean, forKey: Keys.server)
        if let cookie, !cookie.isEmpty {
            KeychainStore.save(cookie)
        } else {
            KeychainStore.delete()
        }
        isAuthenticated = true
        startStreaming()
    }

    func selectBoard(_ boardId: String) {
        selectedBoard = boardId
        UserDefaults.standard.set(boardId, forKey: Keys.board)
        startStreaming()
    }

    func setTempUnitOverride(_ unit: String) {
        tempUnitOverride = unit
        UserDefaults.standard.set(unit, forKey: Keys.tempUnit)
    }

    func startStreaming() {
        stopStreaming()
        guard isAuthenticated, !serverURL.isEmpty else { return }
        let base = serverURL
        let cookie = sessionCookie
        let board = selectedBoard

        streamTask = Task {
            var backoffNs: UInt64 = 1_500_000_000
            while !Task.isCancelled {
                streamNote = "Connecting…"
                do {
                    for try await event in client.streamEvents(base: base, cookie: cookie, board: board) {
                        if Task.isCancelled { return }
                        switch event {
                        case .unauthorized:
                            handleUnauthorized("Session expired — please sign in or pair again.")
                            return
                        case .ping:
                            streamConnected = true
                            streamNote = "Live"
                        case .view(let data):
                            if let decoded = try? JSONDecoder().decode(ViewPayload.self, from: data) {
                                view = decoded
                                if decoded.rack != nil { rackView = decoded }
                                streamConnected = true
                                streamNote = "Live"
                                backoffNs = 1_500_000_000
                            }
                        }
                    }
                } catch {
                    if Task.isCancelled { return }
                    streamConnected = false
                    streamNote = "Reconnecting…"
                }
                try? await Task.sleep(nanoseconds: backoffNs)
                backoffNs = min(backoffNs * 2, 12_000_000_000)
            }
        }
    }

    func stopStreaming() {
        streamTask?.cancel()
        streamTask = nil
        streamConnected = false
    }

    func refresh() async {
        guard !serverURL.isEmpty else { return }
        do {
            let vp = try await client.fetchView(base: serverURL, cookie: sessionCookie, board: selectedBoard)
            view = vp
            if vp.rack != nil { rackView = vp }
        } catch APIError.unauthorized {
            handleUnauthorized("Please sign in again.")
        } catch {
            // Keep last view on transient refresh errors.
        }
    }

    func ensureRackLoaded() async {
        guard !serverURL.isEmpty else { return }
        if rackView?.rack != nil { return }
        if let rv = try? await client.fetchView(base: serverURL, cookie: sessionCookie, board: "rack") {
            rackView = rv
        }
    }

    func changeServer() {
        stopStreaming()
        view = nil
        rackView = nil
        isAuthenticated = false
        serverURL = ""
        sessionCookie = nil
        authNotice = nil
        KeychainStore.delete()
        UserDefaults.standard.removeObject(forKey: Keys.server)
    }

    func signOut() async {
        let base = serverURL
        let cookie = sessionCookie
        stopStreaming()
        view = nil
        rackView = nil
        sessionCookie = nil
        isAuthenticated = false
        authNotice = nil
        KeychainStore.delete()
        if !base.isEmpty {
            await client.logout(base: base, cookie: cookie)
        }
    }

    private func handleUnauthorized(_ notice: String) {
        stopStreaming()
        sessionCookie = nil
        KeychainStore.delete()
        authNotice = notice
        isAuthenticated = false
    }
}
