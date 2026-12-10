# RackLume upstream audit (M0)

Status: **M0 audit complete; decisions in §7 were made and implemented in 0.1.0** (two-container Compose; AMD GPU busy/VRAM via a Pulse custom-sensor helper, `deploy/agent/`; tested against a real PVE host). Kept as the design record.
Audit date: 2026-12-10. Re-verify licenses and revisions at implementation time; this is a snapshot.

## 1. Pinned revisions

| Upstream | Tag | Commit | License (repo) | Role in RackLume |
|---|---|---|---|---|
| Pulse Community — github.com/rcourtman/Pulse | `v6.10.0` (latest stable, 2026-12-02) | `88b08b86d56febbcd25aace4e0c697d569eed37b` | MIT (`LICENSE`, © 2024 rcourtman). `TERMS.md` applies only to the separate commercial Pulse Pro distribution and states the public repo is MIT. | Core collection, identity, history, alerts, auth |
| Beszel — github.com/henrygd/beszel | `v0.21.2` (latest stable, 2026-11-12) | `c97759f0ca4badc824ab0ff43f1571cc3c8f3a72` | MIT (`LICENSE`, © 2024 henrygd) | Candidate source for GPU collectors only (§3) |
| Checkmk Community | not pinned | — | GPLv2 | No code reuse. Optional external instance only (§4) |
| Labwatch — github.com/labwatch-dev/labwatch | `v0.3.2` | — | Repo reports AGPL-3.0 (agent claimed MIT in brief — unverified) | UX reference only; low activity (last push 2026-05-16) |
| Michka | — | — | PolyForm Noncommercial 1.0.0 | Conceptual UX reference only; no code/assets |

Pulse pre-releases (`v6.11.0-rc.1`, `-beta.5`) exist; do not pin to them.

## 2. Pulse Community — what already exists

Go 1.26 backend (`module github.com/rcourtman/pulse-go-rewrite`), SolidJS + Tailwind v4 frontend embedded into one binary, SQLite persistence. ~1,600 non-test Go files, ~3,350 Go test files.

Coverage relevant to the brief (verified in source at the pinned commit):

| Brief requirement | Pulse at v6.10.0 | Where |
|---|---|---|
| One canonical tile per physical device | **Yes.** Unified Resource registry merges sources by machine ID, DMI UUID, hostname, IP, MAC; `sources[]` + per-source `sourceStatus` | `internal/unifiedresources/` (`identity.go`, `canonical_identity.go`, `hostname_equivalence.go`), `docs/UNIFIED_RESOURCES.md` |
| Truthful health / stale state | **Yes.** Backend-owned `health.verdict` incl. `stale`, `critical`, with stable reason codes (`telemetry_stale`). Docs explicitly say absent metrics must not become zero | `docs/API.md` §Unified Resources |
| Proxmox VE / PBS | Native read-only API pollers (10 s PVE, 60 s PBS) | `pkg/proxmox`, `pkg/pbs`, `internal/monitoring` |
| TrueNAS SCALE/CORE | JSON-RPC WebSocket (SCALE), version-gated REST (legacy/CORE); pools, datasets, disks, replication | `internal/truenas`, `docs/TRUENAS.md` |
| Host agent: CPU/RAM/disk | Yes; memory reports `cacheBytes` separately (reclaimable cache not counted as used); ZFS ARC collected | `pkg/agents/host/report.go`, `internal/hostmetrics/arc_*.go` |
| Temperatures / fans / power | `Sensors{TemperatureCelsius, FanRPM, PowerWatts, Native[], ThermalState}`; lm-sensors parser; Windows via LibreHardwareMonitor | `internal/sensors`, `internal/hostagent/windows_librehardwaremonitor.go`, `docs/TEMPERATURE_MONITORING.md` |
| GPU | **Partial.** NVIDIA via `nvidia-smi` only (temp, util, VRAM). AMD/nouveau temperatures only via lm-sensors chip names; no AMD/Intel utilisation | `internal/hostagent/nvidia_smi.go`, `internal/sensors/parser.go` |
| SMART | Yes, per disk via smartctl (privileged helper, standby guard) | `internal/hostagent/smartctl.go` |
| ZFS / mdadm / Ceph / Unraid | Yes | `internal/hostagent/{zfs,mdadm,ceph,unraid}.go` |
| Custom local/HTTP sensors | Yes, attached **to a host** (max 32, bounded, agent-evaluated thresholds) | `internal/hostagent/custom_sensors.go` |
| Alerts + notifications (ntfy, webhooks) | Yes | `internal/alerts`, `internal/notifications`, `docs/ALERTING.md`, `docs/WEBHOOKS.md` |
| History | SQLite metrics store with retention | `pkg/metrics`, `docs/METRICS_HISTORY.md` |
| Read-only display credential | **Yes.** Scoped API tokens; `monitoring:read` is sufficient for `GET /api/resources` and `GET /ws` | `pkg/auth/scopes.go`, `docs/API.md` §Authentication, §WebSocket |
| OIDC / local auth recovery | Yes (OIDC, SAML, proxy auth, loopback recovery sessions) | `docs/OIDC.md`, `docs/PROXY_AUTH.md` |
| Demo data | Mock mode (`/api/system/mock-mode`), admin-only, refuses writes | `internal/mock*` |
| **SNMP** | **No** (zero references) | — |
| **IPMI / Redfish (BMC)** | **No** (`internal/sensors/power.go`: `// TODO: Add IPMI support`) | — |
| **NUT / UPS** | **No** | — |
| Environmental sensors (Elitech) | No; only possible as a host-attached custom sensor | — |
| Wallboard / TV / D-pad / board layouts | **No** | — |

Out of scope / to be left disabled: AI/Patrol, Relay/mobile, licensing tiers, MSP control plane, agent command execution (`--enable-commands`, off by default — keep it off).

### Supported external surface (documented in `docs/API.md`)

- `GET /api/resources` — paginated (max 100), filter by `type`, `source`, `status`, `parent`; list omits some large fields → `GET /api/resources/{id}` for detail.
- `GET /ws` — primary live state stream, `monitoring:read`, org membership rechecked every 10 s.
- `GET /api/metrics-store/history`, `/api/charts/*` — history for detail views.
- `GET /api/alerts/`, `/api/recovery/*` (backup freshness), `/api/resources/storage-summary`.
- Auth: `X-API-Token` header (preferred) or `Authorization: Bearer`. Query-string tokens are ignored on some endpoints — never put tokens in URLs.

### Upstream velocity

`v6.8.0→v6.9.0`: 1,677 commits; `v6.9.0→v6.10.0`: 1,317 commits (weekly cadence). Upstream does **not accept unsolicited PRs** (issue-first; `CONTRIBUTING.md`).

## 3. Beszel — reusable portions

Pulse already covers system metrics, SMART, ZFS, mdraid and most sensors, so Beszel is **not** a second agent. The genuine gap is GPU coverage:

| File (beszel `agent/`) | LOC | Provides | Build tags | Internal deps to replace |
|---|---|---|---|---|
| `gpu_amd_linux.go` | 487 | AMD via sysfs (no ROCm needed) | `linux` | `agent/utils`, `internal/entities/system` |
| `gpu_intel_sysfs_linux.go` | 280 | Intel via sysfs | `linux` | same |
| `gpu_intel.go` | 296 | Intel via `intel_gpu_top` JSON | — | same |
| `gpu_nvml.go` / `gpu_nvml_linux.go` | 309 + | NVIDIA via NVML (purego, no cgo) | `amd64 && (windows \|\| (linux && glibc))` | `github.com/ebitengine/purego` |

Tests with fixtures exist (`gpu_amd_linux_test.go`, `gpu_intel_sysfs_linux_test.go`, `gpu_fixture_test.go`) and should come along with the code.

Also worth borrowing as **design** (not code): `PRIMARY_SENSOR` / `SENSORS` / `SYS_SENSORS` / `SKIP_GPU` selection semantics in `agent/sensors.go`.

Not reused: PocketBase hub, React frontend, Beszel agent protocol.

## 4. Gaps RackLume must fill

1. **Wallboard UI**: TV mode, boards, pagination/rotation, D-pad focus, stale banners, editor.
2. **Board/layout persistence**: per-board JSON with schema version.
3. **Non-host devices** (each its own canonical tile): SNMP switches/firewalls, NUT UPS, IPMI/Redfish BMC, Elitech environment sensor.
4. **AMD/Intel GPU telemetry** on hosts (Beszel-derived).
5. **TV device registry and control** (Fully Kiosk REST, HA Android TV Remote).

## 5. Architecture decision (supported by the §6 spike)

**Recommendation: RackLume is a separate service built on Pulse's documented API, not a fork of Pulse's source.**

Reasons:
- Upstream churn (~1,300–1,700 commits/week) makes a downstream source fork a full-time merge job, and patches cannot be upstreamed.
- Everything the wallboard needs for hosts/PVE/PBS/TrueNAS is already exposed via documented, scoped, read-only endpoints (`/api/resources`, `/ws`, history).
- The gaps (SNMP, NUT, BMC, environment, boards, TV) are *new device classes and UI*, not modifications to Pulse internals. They don't need Pulse's `internal/` packages.
- Pulse stays an unmodified, pinned, independently upgradeable upstream; RackLume pins a tested Pulse API version range.

Shape:
- `racklume` (Go, single binary/container): Pulse API client → normalized device model; adapters (SNMP, NUT, Redfish/IPMI, Elitech); small SQLite for boards, device merges, adapter config, adapter history; serves the wallboard SPA + SSE/WebSocket to browsers/TVs.
- Pulse runs unmodified from its official image; RackLume talks to it with a `monitoring:read` token.

Open trade-off (needs owner decision): this is **two containers** (Pulse + RackLume) rather than one. Options: (a) Compose with both — simplest, honest; (b) a single "appliance" image that bundles the pinned official Pulse binary plus RackLume under a supervisor — one container, more packaging work.

GPU gap: options are (i) contribute via a Pulse issue and wait, (ii) ship a minimal RackLume host companion using Beszel's GPU code that reports only GPU fields (avoids duplicate CPU/RAM collection), or (iii) defer to M2. Recommendation: (iii) then (ii) if upstream doesn't move.

## 6. Spike results (2026-12-10, Pulse v6.10.0 built from source, mock mode, loopback only)

Built with `npm ci && npm run build` (frontend-modern) then `go build ./cmd/pulse` — both succeeded on Go 1.27 / Node 24 (toolchain auto-selected Go 1.26.11 per `go.mod`). Run with `PULSE_MOCK_MODE=true`, `BIND_ADDRESS=127.0.0.1`, a throwaway admin and data dir (deleted afterwards). Reproducible check: [`spikes/pulse-readonly/check.sh`](../spikes/pulse-readonly/check.sh).

**Note:** this is mock data. No real host, Proxmox, TrueNAS or agent was connected; those remain M1 work.

| Check | Result |
|---|---|
| `monitoring:read` token → `GET /api/resources` | **200** |
| No token | **401** |
| Token in `?token=` query | **401** (good: tokens can't leak via URLs) |
| `monitoring:read` token → `/api/security/tokens`, `/api/config/system`, `/api/system/settings` | **403** on all |
| Host-class resources (`type=agent`) | 77 hosts; 65 merged from two sources (`proxmox`+`agent`, `agent`+`kubernetes`) into one resource each |
| Health | Every list item has `health.verdict` (`ok`, `attention`, `critical`) + reason codes (`offline`, `telemetry_stale`, `truenas_smart`, `degraded`, `warning_alert`) |
| Per-source freshness | `sourceStatus.{agent,proxmox}.lastSeen` + `expectedUpdateIntervalSeconds` |
| Temperature | top-level `temperature` = `cpu_package`; raw `agent.sensors.temperatureCelsius` keyed by sensor ID (`cpu_package`, `cpu_core_N`) → primary-sensor selection is possible downstream without re-collection |
| Memory | `used`/`total`/`percent` + `observation.{state,source,observedAt}` |
| Identity | `identity.{machineId, hostnames, ipAddresses, macAddresses}`, `canonicalIdentity.{primaryId, aliases}` — enough to map RackLume-sourced devices onto Pulse resources by operator-confirmed merge |
| `GET /ws` with `X-API-Token` | Works. `welcome` → `initialState` (**5.5 MB** for 1,804 mock resources) → `rawData` deltas every ~7 s (**0.3–0.6 MB** each) |
| `/api/resources?type=agent&limit=100` latency | ~32 ms median (loopback, mock, 4-core host) |

### Findings that shape the design

1. **`/ws` payload shape is undocumented** (`docs/API.md` lists the endpoint only; says "inspect network traffic"). Treat `GET /api/resources` (documented, filterable, paged) as the contract. Use `/ws` at most as a change hint, behind an adapter with contract tests, so an upstream change degrades to polling instead of breaking the board.
2. **TVs must not subscribe to Pulse's `/ws` directly.** Multi-MB initial state and ~0.5 MB deltas are too heavy for a TV WebView. The RackLume server should consume Pulse and push a compact per-board feed (target: a few KB per update).
3. **`health` appears in the list response but not in `GET /api/resources/{id}`** (detail returned `health: null` for the same host). Take health from the list and sensors/disks from the detail, and add a contract test for this.
4. Pulse already rejects query-string tokens, so a TV should use a header-carrying session, never `?token=` URLs.
5. Unit/semantics caveats from the docs that the normalizer must encode: Proxmox/PBS `percent` is already a percentage (and was 100× too high in ≤ v6.8.0 for ≤1 % values); an absent metric is unknown, never zero; `prev-` disk reasons mean retained, not fresh.

## 7. Decisions needed from the owner before M1

1. **Packaging:** two containers (official Pulse image + RackLume) vs one appliance image bundling a pinned Pulse binary. Recommendation: Compose with two services for M1; revisit the appliance image in M4.
2. **GPU gap (AMD/Intel):** defer to M2, opening a Pulse feature issue first (upstream is issue-first). Use Beszel-derived code only if upstream declines.
3. **Real test targets:** to connect a real agent plus Proxmox/TrueNAS read-only in M1, we need an approved test host and read-only credentials. Nothing has touched the owner's infrastructure yet.

## 8. Upstream sync procedure (proposed)

- Pin Pulse by tag in Compose and in a `UPSTREAM.lock` (tag + commit). RackLume CI runs `spikes/pulse-readonly/check.sh` plus normalizer contract tests against the pinned version **and** the latest stable tag weekly.
- Bump the pin only when contract tests pass. Record any API drift in this file.
- Beszel-derived files (if adopted) live under one directory with a header naming the source commit and path. A scripted diff against new Beszel tags gets reviewed each release.
