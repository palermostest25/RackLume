// SPDX-License-Identifier: MIT
import XCTest
@testable import RackLume

final class RackLumeTests: XCTestCase {
    func testNormalizeURL() {
        XCTAssertEqual(RackLumeClient.normalizeURL("192.168.1.50:7656/"), "http://192.168.1.50:7656")
        XCTAssertEqual(RackLumeClient.normalizeURL("  https://rack.example.com/// "), "https://rack.example.com")
        XCTAssertEqual(RackLumeClient.normalizeURL(""), "")
    }

    func testSSEParser() {
        var parser = SSEParser()
        XCTAssertNil(parser.feed(line: "retry: 3000"))
        XCTAssertNil(parser.feed(line: ""))

        XCTAssertNil(parser.feed(line: "event: ping"))
        XCTAssertNil(parser.feed(line: "data: {\"at\":1700000000}"))
        if case .ping = parser.feed(line: "") {
            // ok
        } else {
            XCTFail("Expected ping event")
        }

        XCTAssertNil(parser.feed(line: "event: view"))
        XCTAssertNil(parser.feed(line: "data: {\"site\":\"Lab\"}"))
        if case .view(let data) = parser.feed(line: "") {
            XCTAssertEqual(String(data: data, encoding: .utf8), "{\"site\":\"Lab\"}")
        } else {
            XCTFail("Expected view event")
        }

        XCTAssertNil(parser.feed(line: "event: unauthorized"))
        XCTAssertNil(parser.feed(line: "data: {}"))
        if case .unauthorized = parser.feed(line: "") {
            // ok
        } else {
            XCTFail("Expected unauthorized event")
        }
    }

    func testDecodeViewPayload() throws {
        let json = """
        {
          "version": 1,
          "at": "2026-12-25T10:15:00Z",
          "site": "Home Rack",
          "demo": false,
          "settings": { "tempUnit": "C", "clock24h": true, "theme": "dark" },
          "board": { "id": "overview", "name": "Overview", "layout": "grid" },
          "boards": [
            { "id": "overview", "name": "Overview" },
            { "id": "rack", "name": "Rack" }
          ],
          "devices": [
            {
              "id": "pulse:proxmox",
              "name": "Proxmox",
              "kind": "server",
              "subtitle": "DL360 Gen9",
              "status": "warning",
              "lastSeen": "2026-12-25T10:14:55Z",
              "cpu": 18.5,
              "cpuCount": 32,
              "memory": { "used": 68719476736, "total": 137438953472, "percent": 50.0 },
              "primarySensor": "cpu-pkg",
              "temps": [
                { "id": "cpu-pkg", "label": "CPU Package", "role": "cpu", "value": 54.0, "unit": "C", "source": "pulse", "valid": true, "warn": 80, "crit": 90, "status": "ok" }
              ],
              "reasons": [
                { "code": "psu", "severity": "warning", "text": "PSU 2 redundant fault" }
              ],
              "spark": { "temp": [52.0, 53.0, 54.0] },
              "sources": [
                { "integration": "Pulse", "type": "pulse", "lastSeen": "2026-12-25T10:14:55Z" }
              ]
            }
          ],
          "summary": {
            "total": 11,
            "online": 10,
            "warning": 1,
            "critical": 0,
            "stale": 0,
            "offline": 0,
            "ambient": { "label": "Rack air", "value": 31.8, "unit": "C", "status": "ok", "deviceId": "http:elitech" },
            "ups": { "name": "Rack UPS", "text": "Online", "charge": 100, "runtimeSec": 1800, "status": "ok", "deviceId": "nut:ups" },
            "wan": { "deviceId": "unifi:gw", "name": "UDM", "state": "up", "latencyMs": 11.2, "clients": 42, "status": "ok" },
            "problems": [
              { "deviceId": "pulse:proxmox", "name": "Proxmox", "status": "warning", "text": "PSU 2 redundant fault" }
            ],
            "thermal": [
              {
                "deviceId": "pulse:proxmox",
                "name": "Proxmox",
                "kind": "server",
                "status": "warning",
                "cpu": { "label": "CPU", "value": 54.0, "status": "ok" }
              }
            ]
          },
          "role": "admin",
          "sources": { "total": 8 },
          "links": [
            { "label": "Pulse", "url": "http://192.168.1.50:7655" }
          ]
        }
        """
        let data = try XCTUnwrap(json.data(using: .utf8))
        let payload = try JSONDecoder().decode(ViewPayload.self, from: data)
        XCTAssertEqual(payload.site, "Home Rack")
        XCTAssertEqual(payload.devices.count, 1)
        XCTAssertEqual(payload.devices[0].primaryTempSensor?.value, 54.0)
        XCTAssertEqual(payload.devices[0].preferredSpark?.key, "temp")
        XCTAssertEqual(payload.summary.ambient?.value, 31.8)
        XCTAssertEqual(payload.summary.problems?.count, 1)
        XCTAssertEqual(payload.links?.first?.label, "Pulse")
    }

    func testDecodeCooler() throws {
        func decode(_ on: String) throws -> DeviceDetailResponse {
            let json = """
            {"device":{"id":"rackpilot:rp:coolzy","name":"Coolzy","kind":"environment","status":"ok","lastSeen":"2026-12-26T01:00:00Z",
              "cooler":{"on":\(on),"mode":"auto","reachable":true,"canControl":true,"powerW":212.4,"canTimer":true,"canConfigure":true,"autoEnabled":true,"onAboveC":32,"minOnSec":14400,"minOnUntil":"2026-12-26T04:30:00Z"}},
             "history":[],"sources":[],"canControl":true}
            """
            return try JSONDecoder().decode(DeviceDetailResponse.self, from: Data(json.utf8))
        }
        let known = try decode("true")
        XCTAssertEqual(known.canControl, true)
        XCTAssertEqual(known.device.cooler?.line, "On · automatic · 212 W")
        XCTAssertEqual(known.device.cooler?.autoLine, "Automatic is on: starts above 32 °C, runs at least \(RLTheme.formatDuration(14400))")
        let unknown = try decode("null")
        XCTAssertNil(unknown.device.cooler?.on)
        XCTAssertEqual(Cooler.stateText(unknown.device.cooler?.on), "Unknown")
    }

    func testDecodeDeviceDetailAndHistory() throws {
        let json = """
        {
          "device": {
            "id": "pulse:arcane",
            "name": "Arcane",
            "kind": "server",
            "status": "warning",
            "lastSeen": "2026-12-25T10:15:00Z",
            "guestList": [
              { "id": "c1", "name": "databasus", "type": "docker", "status": "unhealthy", "detail": "crash-looping" }
            ]
          },
          "history": [
            { "t": 1700000000, "cpu": 12.0, "mem": 40.0, "temp": 38.5 },
            { "t": 1700000060, "cpu": 15.5, "mem": 41.0, "temp": 39.0 }
          ],
          "sources": [
            { "integration": "Pulse", "type": "pulse", "lastSeen": "2026-12-25T10:15:00Z" }
          ],
          "link": "http://192.168.1.50:7655",
          "demo": false
        }
        """
        let data = try XCTUnwrap(json.data(using: .utf8))
        let detail = try JSONDecoder().decode(DeviceDetailResponse.self, from: data)
        XCTAssertEqual(detail.device.guestList?.first?.name, "databasus")
        XCTAssertEqual(detail.history?.count, 2)
        XCTAssertEqual(detail.history?.last?.temp, 39.0)
    }

    func testFormattingHelpers() {
        XCTAssertEqual(RLTheme.formatTemp(25.0, unit: "C"), "25.0°C")
        XCTAssertEqual(RLTheme.formatTemp(25.0, unit: "F"), "77.0°F")
        XCTAssertEqual(RLTheme.formatBytes(1024 * 1024 * 1024), "1.0 GB")
        XCTAssertEqual(RLTheme.formatBitsPerSec(125_000_000), "1.00 Gbps")
        XCTAssertEqual(RLTheme.formatDuration(90061), "1d 1h")
    }

    func testDecodeTempHistoryResponse() throws {
        let json = """
        {
          "from": 1700000000,
          "to": 1700086400,
          "hours": 24,
          "retentionHours": 48,
          "sampleIntervalSec": 60,
          "mode": "simple",
          "series": [
            {
              "key": "env:rack/amb",
              "deviceId": "env:rack",
              "deviceName": "Rack air",
              "deviceKind": "environment",
              "sensorId": "amb",
              "label": "Rack air",
              "role": "ambient",
              "primary": true,
              "warn": 35,
              "crit": 42,
              "status": "ok",
              "current": 31.8,
              "min": 28.4,
              "max": 33.1,
              "avg": 30.6,
              "delta": 1.2,
              "points": [
                { "t": 1700000000, "v": 30.6 },
                { "t": 1700086400, "v": 31.8 }
              ]
            }
          ],
          "allSensors": [
            {
              "key": "env:rack/amb",
              "deviceId": "env:rack",
              "deviceName": "Rack air",
              "deviceKind": "environment",
              "sensorId": "amb",
              "label": "Rack air",
              "role": "ambient",
              "primary": true,
              "status": "ok"
            }
          ],
          "config": {
            "retentionHours": 48,
            "sampleIntervalSec": 60,
            "defaultWindowHours": 24,
            "defaultMode": "simple",
            "groupBy": "device",
            "includeDrives": true,
            "includeHidden": false,
            "showThresholds": true,
            "tvCycleBoards": true,
            "tvCycleList": ["rack", "overview", "temps"],
            "tvRotateSec": 25
          }
        }
        """
        let data = try XCTUnwrap(json.data(using: .utf8))
        let res = try JSONDecoder().decode(TempHistoryResponse.self, from: data)
        XCTAssertEqual(res.hours, 24)
        XCTAssertEqual(res.retentionHours, 48)
        XCTAssertEqual(res.series.count, 1)
        XCTAssertEqual(res.series[0].current, 31.8)
        XCTAssertEqual(res.config?.tvCycleList, ["rack", "overview", "temps"])
    }
}
