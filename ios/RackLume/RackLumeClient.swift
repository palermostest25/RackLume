// SPDX-License-Identifier: MIT
import Darwin
import Foundation
import Security

enum APIError: LocalizedError {
    case invalidURL
    case unauthorized
    case http(Int, String)
    case missingCookie

    var errorDescription: String? {
        switch self {
        case .invalidURL: return "Invalid server URL."
        case .unauthorized: return "Sign in or pair this device."
        case .http(_, let msg): return msg
        case .missingCookie: return "Server did not return a session cookie."
        }
    }
}

enum KeychainStore {
    private static let service = "app.racklume.mobile"
    private static let account = "session_cookie"

    static func save(_ value: String) {
        guard let data = value.data(using: .utf8) else { return }
        delete()
        let q: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        SecItemAdd(q as CFDictionary, nil)
    }

    static func load() -> String? {
        let q: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var ref: AnyObject?
        guard SecItemCopyMatching(q as CFDictionary, &ref) == errSecSuccess,
              let data = ref as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    static func delete() {
        let q: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(q as CFDictionary)
    }
}

enum SSEEvent: Sendable {
    case view(Data)
    case ping
    case unauthorized
}

/// Incremental parser for text/event-stream lines.
struct SSEParser: Sendable {
    private var eventName = "message"
    private var dataLines: [String] = []

    mutating func feed(line: String) -> SSEEvent? {
        let trimmed = line.hasSuffix("\r") ? String(line.dropLast()) : line
        if trimmed.isEmpty {
            defer {
                eventName = "message"
                dataLines.removeAll(keepingCapacity: true)
            }
            guard !dataLines.isEmpty else { return nil }
            let payload = dataLines.joined(separator: "\n")
            switch eventName {
            case "unauthorized":
                return .unauthorized
            case "ping":
                return .ping
            case "view":
                if let d = payload.data(using: .utf8) { return .view(d) }
                return nil
            default:
                return nil
            }
        }
        if trimmed.hasPrefix("event:") {
            eventName = trimmed.dropFirst(6).trimmingCharacters(in: .whitespaces)
        } else if trimmed.hasPrefix("data:") {
            let rest = trimmed.dropFirst(5)
            let val = rest.hasPrefix(" ") ? String(rest.dropFirst()) : String(rest)
            dataLines.append(val)
        }
        return nil
    }
}

struct PairStartResponse: Sendable {
    let code: String
    let expiresIn: Int
    let pairCookie: String
}

struct PairPollResponse: Sendable {
    let paired: Bool
    let expired: Bool
    let sessionCookie: String?
}

struct RackLumeClient: Sendable {
    private let session: URLSession

    init() {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 10
        cfg.timeoutIntervalForResource = 15
        cfg.httpShouldSetCookies = false
        cfg.httpCookieAcceptPolicy = .never
        self.session = URLSession(configuration: cfg)
    }

    static func normalizeURL(_ raw: String) -> String {
        var u = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        while u.hasSuffix("/") { u.removeLast() }
        if !u.isEmpty && !u.hasPrefix("http://") && !u.hasPrefix("https://") {
            u = "http://" + u
        }
        return u
    }

    private func makeRequest(_ urlString: String, method: String = "GET", cookie: String? = nil, csrf: Bool = false) throws -> URLRequest {
        guard let url = URL(string: urlString) else { throw APIError.invalidURL }
        var req = URLRequest(url: url)
        req.httpMethod = method
        if let cookie, !cookie.isEmpty {
            req.setValue(cookie, forHTTPHeaderField: "Cookie")
        }
        if csrf {
            req.setValue("1", forHTTPHeaderField: "X-RackLume")
        }
        return req
    }

    private func extractCookie(_ response: HTTPURLResponse, name: String) -> String? {
        guard let url = response.url else { return nil }
        var headers: [String: String] = [:]
        for (k, v) in response.allHeaderFields {
            if let ks = k as? String, let vs = v as? String {
                headers[ks] = vs
            }
        }
        let cookies = HTTPCookie.cookies(withResponseHeaderFields: headers, for: url)
        if let c = cookies.first(where: { $0.name == name && !$0.value.isEmpty }) {
            return "\(c.name)=\(c.value)"
        }
        return nil
    }

    private func parseError(_ data: Data, status: Int) -> APIError {
        if status == 401 || status == 403 { return .unauthorized }
        if let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let msg = obj["error"] as? String, !msg.isEmpty {
            return .http(status, msg)
        }
        return .http(status, "HTTP \(status)")
    }

    func probeHealth(base: String, timeout: TimeInterval = 0.8) async -> DiscoveredServer? {
        guard let url = URL(string: "\(base)/api/health") else { return nil }
        var req = URLRequest(url: url)
        req.timeoutInterval = timeout
        do {
            let (data, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else { return nil }
            let info = try JSONDecoder().decode(HealthInfo.self, from: data)
            guard info.viewAt != nil, info.integrations != nil else { return nil }
            let dev = info.devices.map { "\($0) devices" } ?? "RackLume"
            let ver = info.version.map { " · v\($0)" } ?? ""
            return DiscoveredServer(baseURL: base, detail: dev + ver)
        } catch {
            return nil
        }
    }

    func discoverServers() async -> [DiscoveredServer] {
        guard let (prefix, ownHost) = Self.localIPv4Prefix() else { return [] }
        let likely = [62, 10, 2, 3, 4, 5, 20, 50, 100, 1]
        var order = likely
        for h in 1..<255 where !order.contains(h) { order.append(h) }
        let ports = [7656, 8080, 80]

        var targets: [String] = []
        for h in order where h != ownHost {
            for p in ports {
                targets.append("http://\(prefix)\(h)\(p == 80 ? "" : ":\(p)")")
            }
        }

        return await withTaskGroup(of: DiscoveredServer?.self, returning: [DiscoveredServer].self) { group in
            var results: [DiscoveredServer] = []
            var nextIdx = 0
            let maxConcurrent = 48

            while nextIdx < min(maxConcurrent, targets.count) {
                let target = targets[nextIdx]
                nextIdx += 1
                group.addTask { await self.probeHealth(base: target, timeout: 0.65) }
            }

            for await hit in group {
                if let hit { results.append(hit) }
                if nextIdx < targets.count {
                    let target = targets[nextIdx]
                    nextIdx += 1
                    group.addTask { await self.probeHealth(base: target, timeout: 0.65) }
                }
            }
            return results
        }
    }

    static func localIPv4Prefix() -> (String, Int)? {
        var ifaddr: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&ifaddr) == 0, let first = ifaddr else { return nil }
        defer { freeifaddrs(ifaddr) }

        var ptr: UnsafeMutablePointer<ifaddrs>? = first
        while let cur = ptr {
            let flags = Int32(cur.pointee.ifa_flags)
            let isUp = (flags & (IFF_UP | IFF_RUNNING)) == (IFF_UP | IFF_RUNNING)
            let isLoopback = (flags & IFF_LOOPBACK) != 0
            if isUp && !isLoopback, let sa = cur.pointee.ifa_addr, sa.pointee.sa_family == UInt8(AF_INET) {
                let name = String(cString: cur.pointee.ifa_name)
                if name.hasPrefix("en") || name.hasPrefix("pdp") {
                    var hostname = [CChar](repeating: 0, count: Int(NI_MAXHOST))
                    if getnameinfo(sa, socklen_t(sa.pointee.sa_len), &hostname, socklen_t(hostname.count), nil, 0, NI_NUMERICHOST) == 0 {
                        let ip = String(cString: hostname)
                        let parts = ip.split(separator: ".")
                        if parts.count == 4, let last = Int(parts[3]) {
                            return ("\(parts[0]).\(parts[1]).\(parts[2]).", last)
                        }
                    }
                }
            }
            ptr = cur.pointee.ifa_next
        }
        return nil
    }

    func fetchSession(base: String, cookie: String?) async throws -> SessionInfo {
        let req = try makeRequest("\(base)/api/session", cookie: cookie)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        return try JSONDecoder().decode(SessionInfo.self, from: data)
    }

    func login(base: String, username: String, password: String) async throws -> String {
        var req = try makeRequest("\(base)/api/login", method: "POST", csrf: true)
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONSerialization.data(withJSONObject: ["username": username, "password": password])
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        guard let cookie = extractCookie(http, name: "rl_session") else { throw APIError.missingCookie }
        return cookie
    }

    func logout(base: String, cookie: String?) async {
        guard let req = try? makeRequest("\(base)/api/logout", method: "POST", cookie: cookie, csrf: true) else { return }
        _ = try? await session.data(for: req)
    }

    func pairStart(base: String, existingPairCookie: String?) async throws -> PairStartResponse {
        var req = try makeRequest("\(base)/api/pair/start", method: "POST", cookie: existingPairCookie, csrf: true)
        req.setValue("RackLume-iOS", forHTTPHeaderField: "User-Agent")
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        struct Body: Decodable { let code: String; let expiresIn: Int }
        let decoded = try JSONDecoder().decode(Body.self, from: data)
        let pc = extractCookie(http, name: "rl_pair") ?? existingPairCookie ?? ""
        return PairStartResponse(code: decoded.code, expiresIn: decoded.expiresIn, pairCookie: pc)
    }

    func pairPoll(base: String, pairCookie: String) async throws -> PairPollResponse {
        let req = try makeRequest("\(base)/api/pair/poll", cookie: pairCookie)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        struct Body: Decodable { let paired: Bool; let expired: Bool? }
        let decoded = try JSONDecoder().decode(Body.self, from: data)
        return PairPollResponse(
            paired: decoded.paired,
            expired: decoded.expired ?? false,
            sessionCookie: extractCookie(http, name: "rl_session")
        )
    }

    func fetchView(base: String, cookie: String?, board: String?) async throws -> ViewPayload {
        var url = "\(base)/api/view"
        if let board, !board.isEmpty, let enc = board.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) {
            url += "?board=\(enc)"
        }
        let req = try makeRequest(url, cookie: cookie)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        return try JSONDecoder().decode(ViewPayload.self, from: data)
    }

    func fetchDevice(base: String, cookie: String?, id: String, hours: Int = 24) async throws -> DeviceDetailResponse {
        guard let enc = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) else {
            throw APIError.invalidURL
        }
        let req = try makeRequest("\(base)/api/devices/\(enc)?hours=\(max(1, hours))", cookie: cookie)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        return try JSONDecoder().decode(DeviceDetailResponse.self, from: data)
    }

    /// Sends on (runSec: for that long), off or auto. The server answers after RackPilot read the plug back.
    func coolerCommand(base: String, cookie: String?, deviceId: String, command: String, runSec: Int? = nil) async throws {
        struct Body: Encodable { let command: String; let runSec: Int? }
        try await coolerCall("POST", base: base, cookie: cookie, deviceId: deviceId, path: "cooler", body: Body(command: command, runSec: runSec))
    }

    func coolerRule(base: String, cookie: String?, deviceId: String, rule: CoolerRule) async throws {
        try await coolerCall("PUT", base: base, cookie: cookie, deviceId: deviceId, path: "cooler/rule", body: rule)
    }

    private func coolerCall(_ method: String, base: String, cookie: String?, deviceId: String, path: String, body: some Encodable) async throws {
        guard let enc = deviceId.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) else { throw APIError.invalidURL }
        var req = try makeRequest("\(base)/api/devices/\(enc)/\(path)", method: method, cookie: cookie, csrf: true)
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONEncoder().encode(body)
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 30
        cfg.timeoutIntervalForResource = 30
        cfg.httpShouldSetCookies = false
        let slow = URLSession(configuration: cfg)
        defer { slow.finishTasksAndInvalidate() }
        let (data, resp) = try await slow.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
    }

    func fetchTemps(
        base: String,
        cookie: String?,
        hours: Int,
        mode: String,
        device: String? = nil,
        roles: String? = nil,
        includeHidden: Bool = false,
        maxPoints: Int = 240
    ) async throws -> TempHistoryResponse {
        var comps = URLComponents(string: "\(base)/api/temps")
        var items: [URLQueryItem] = [
            URLQueryItem(name: "hours", value: "\(max(1, hours))"),
            URLQueryItem(name: "mode", value: mode),
            URLQueryItem(name: "maxPoints", value: "\(maxPoints)"),
            URLQueryItem(name: "includeHidden", value: includeHidden ? "1" : "0"),
        ]
        if let device, !device.isEmpty { items.append(URLQueryItem(name: "device", value: device)) }
        if let roles, !roles.isEmpty { items.append(URLQueryItem(name: "roles", value: roles)) }
        comps?.queryItems = items
        guard let urlStr = comps?.url?.absoluteString else { throw APIError.invalidURL }
        let req = try makeRequest(urlStr, cookie: cookie)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
        return try JSONDecoder().decode(TempHistoryResponse.self, from: data)
    }

    func saveThermalConfig(base: String, cookie: String?, config: ThermalConfig) async throws {
        var req = try makeRequest("\(base)/api/admin/thermal", method: "PUT", cookie: cookie, csrf: true)
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONEncoder().encode(config)
        let (data, resp) = try await session.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
        guard http.statusCode == 200 else { throw parseError(data, status: http.statusCode) }
    }

    func streamEvents(base: String, cookie: String?, board: String?) -> AsyncThrowingStream<SSEEvent, Error> {
        AsyncThrowingStream { continuation in
            let task = Task {
                var url = "\(base)/api/stream"
                if let board, !board.isEmpty, let enc = board.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) {
                    url += "?board=\(enc)"
                }
                let cfg = URLSessionConfiguration.ephemeral
                cfg.timeoutIntervalForRequest = 45
                cfg.timeoutIntervalForResource = 60 * 60 * 24
                cfg.httpShouldSetCookies = false
                let streamSession = URLSession(configuration: cfg)
                defer { streamSession.invalidateAndCancel() }

                do {
                    var req = try makeRequest(url, cookie: cookie)
                    req.setValue("text/event-stream", forHTTPHeaderField: "Accept")
                    let (bytes, resp) = try await streamSession.bytes(for: req)
                    guard let http = resp as? HTTPURLResponse else { throw APIError.invalidURL }
                    if http.statusCode == 401 || http.statusCode == 403 {
                        continuation.yield(.unauthorized)
                        continuation.finish()
                        return
                    }
                    guard http.statusCode == 200 else {
                        throw APIError.http(http.statusCode, "Stream HTTP \(http.statusCode)")
                    }
                    var parser = SSEParser()
                    var lineBuf: [UInt8] = []
                    lineBuf.reserveCapacity(4096)
                    for try await byte in bytes {
                        if Task.isCancelled { break }
                        if byte == 0x0A { // '\n' — preserve empty lines (SSE frame delimiters)
                            let line = String(decoding: lineBuf, as: UTF8.self)
                            lineBuf.removeAll(keepingCapacity: true)
                            if let ev = parser.feed(line: line) {
                                continuation.yield(ev)
                                if case .unauthorized = ev { break }
                            }
                        } else if byte != 0x0D { // strip '\r'
                            lineBuf.append(byte)
                        }
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }
}
