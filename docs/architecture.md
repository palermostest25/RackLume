# Architecture

```
 hosts ──pulse-agent──▶ Pulse (unmodified, pinned) ──REST, monitoring:read──┐
 Proxmox/PBS/TrueNAS APIs ──▶ Pulse                                          │
                                                                              ▼
 UPS ──NUT──────────────────────────────────────────────▶  RackLume engine ──SSE (~4 KB/board)──▶ TVs
 switches/PDUs ──SNMP───────────────────────────────────▶   adapters → compose →        └──────▶ desktop / mobile
 BMCs ──Redfish─────────────────────────────────────────▶   freshness, merges,          └──JSON──▶ admin UI
 Home Assistant / JSON ──HTTP───────────────────────────▶   overrides, thresholds
```

## Go service (`cmd/racklume`, `internal/`)

| Package | Role |
|---|---|
| `sources/*` | One adapter per integration type: `pulse`, `nut`, `snmp`, `redfish`, `fancontrol`, `rackpilot`, `httpsensor`, `demo`. Each one implements `Poll(ctx) ([]model.Device, error)` and registers a `Spec`. The admin UI renders the integration form from that spec, so adding an adapter needs no UI work. An adapter may also implement `Controller`; only `rackpilot` does, to forward on/off/auto for the rack cooler and its rule settings (`POST /api/devices/{id}/cooler`, `PUT …/cooler/rule`, administrators only). |
| `sources/pulse` | Pages through `/api/resources` (agents, PBS, storage, Ceph, physical disks, guests). It normalizes Pulse's model into RackLume's model: one device per host, socket-aware CPU temperatures from lm-sensors, SMART per drive, volumes de-duplicated, and one shared-storage device. Contract tests (`normalize_test.go`) run against scrubbed fixtures captured from a real dual-socket PVE host. |
| `engine` | Runs each integration on its own interval. It restarts a runner only when its config or secrets change. If a poll fails, it keeps the last good data and lets it age into Stale/Offline. On each change it composes a view: freshness → operator merges → overrides → thresholds → status → primary sensor. It also keeps a 2-hour in-memory history for sparklines. |
| `model` | The normalized device model. Missing values are `nil` (unknown), never 0. |
| `thermal` | Classifies sensor chips and labels (coretemp, k10temp, amdgpu, nvme, drivetemp, …). It holds plausibility limits and default thresholds. |
| `store` | `state.json` with atomic writes, schema versioning, migration with a backup, and refusal to downgrade. Also the encrypted secrets store. |
| `web` | HTTP API, auth, pairing, SSE stream and the embedded UI. The view endpoint sends a compact card model. Full device detail is fetched on demand. |
| `alerts` | ntfy/webhook notifier, with debounce, cooldown and recovery messages. |
| `fully` | Fully Kiosk REST client (allow-listed commands). |

## Web UI (`web/`)

Preact + TypeScript, built by Vite and embedded with `go:embed`. It has no runtime dependencies beyond Preact (~31 KB gzipped).

- **Wall mode:** fixed grid. The root font size scales with the viewport (`min(100vw/120, 100vh/67.5)`), so 720p and 4K render the same layout.
- **D-pad focus:** spatial navigation is pure logic in `layout.ts`, with unit tests.
- **List mode:** scrolling, for phones and narrow windows.
- **Admin:** a single-page app under `/admin`.

## Why not fork Pulse?

See [upstream-audit.md](upstream-audit.md). In short:

- Pulse already does collection, identity, history and alerting well, and moves fast.
- Consuming its documented API keeps RackLume upgradeable without merge debt. The pinned version and contract tests catch API drift.
