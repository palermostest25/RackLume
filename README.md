# RackLume

Your whole rack at a glance: a self-hosted wallboard for homelabs. Built for a TV across the room, and works on desktop and mobile too.

RackLume runs next to an unmodified [Pulse](https://github.com/rcourtman/Pulse) (MIT). Pulse and its agents collect host, Proxmox, PBS, TrueNAS, Docker, disk and pool data. RackLume reads that data through Pulse's documented API with a **read-only** token and adds:

- **Instrument-panel wallboard** with one packed tile per physical device, an always-visible thermal/WAN/UPS strip along the top, drive-bay heat maps, switch port strips, Docker container health & crash-loop callouts, and persistent sparkline history that survives container restarts. Built for 720p/1080p/4K TVs with full D-pad remote control, plus a desktop/mobile list layout and per-device detail view.
- **24–48h+ all-temperatures logger & interactive line graphs** (*Temperatures* board + major **Temps** button in WebUI, iOS, and Android): logs every valid temperature sensor across all devices (rack air, CPUs, GPUs, BMCs, fan controllers, switches, and every physical drive) to gzip-compressed `temp-history.json.gz`. Configurable retention (`1–168h`, default `24h`), sample interval (`10–600s`), Simple vs Detail mode, Combined / By Device / By Role layouts, threshold lines, per-sensor Pin/Hide, CSV/JSON export, and automatic TV board scrolling across **Rack → Overview → Temperatures** (pausable anytime with Play/Pause).
- **Rack elevation view** (*Administration → Rack*) to lay out your physical rack units alongside the live tile boards, plus custom quick links (*Administration → Links*).
- **Truthful health.** Stale, offline and unknown are distinct states and never shown as healthy. Missing values are shown as missing, never 0.
- **Adapters for what Pulse doesn't cover:**
  - **UPS** via NUT
  - **UniFi** gateways, switches and APs (WAN status, latency, throughput, clients, temperatures, ports)
  - **Switches, routers and PDUs** via SNMP v3/v2c
  - **Server BMCs** via Redfish (HPE iLO, Dell iDRAC, Supermicro, Lenovo XCC)
  - **TrueNAS temperatures** (CPU and per-drive temperatures over TrueNAS SCALE's WebSocket API)
  - **Checkmk** host/service alert rollup
  - **Service checks (HTTP/HTTPS/TCP)** with latency and TLS certificate expiry checks
  - **HTTP / JSON sensors** for rack air temperature & humidity (Home Assistant, ESPHome, or the bundled read-only **Elitech USB logger** helper for both newer `246c:9001` HID and legacy serial models)
- **Rack cooler, via [RackPilot](https://github.com/palermostest25/RackPilot):** on/off state, power draw, why it is running and how long it will stay on, in the top strip, on its own tile and in the iOS and Android apps, with On / Off / Automatic, "turn on for 1–24 hours" and the automatic rule's temperatures and minimum run time for administrators.
- **Boards:** automatic or hand-picked device lists, auto-rotation, live preview at 720p/1080p, and export/import.
- **Google TV / Android TV app** (`android/`): auto-discovers your server, lets the TV dim and sleep normally and returns to the wall when woken with the remote, updates directly from your RackLume server, and pairs by 6-character code (nothing to type on the TV, no tokens in URLs). Also supports remote reload/paging/pause and optional Fully Kiosk control.
- **Native mobile apps** (`ios/` SwiftUI for iPhone/iPad + `android-mobile/` native APK for Android): live SSE telemetry, LAN auto-discovery, Admin login or 6-character display pairing, Wall / Thermal / Rack / Alerts / Settings tabs, native 2-hour history charts, quick links, and in-app Web Admin. Hosted directly by your server at `/mobile`.
- **[Home Assistant integration](docs/home-assistant.md)** (HACS): rack status, problems, hottest processor, air temperature, failing sources and one health sensor per device. Read-only, set up with a pairing code.
- **One-line host enrollment** (*Administration → Add a server*) to enroll new Linux hosts into Pulse, plus **device tuning** (rename, hide, operator-confirmed merges, primary temperature, per-sensor thresholds).
- **Notifications** via ntfy or webhook for RackLume's own adapters. Pulse already alerts on its hosts, so you don't get duplicates.
- **Demo mode**, shown only while nothing real is connected and always labelled **DEMO**.

RackLume only reads your devices, with one exception: if you connect RackPilot, a signed-in administrator can switch the **rack cooler** on, off or back to automatic. RackPilot does the switching; paired TVs and phones only see the state.

---

## Setup guide

### What you need

- A Linux host with Docker and Docker Compose v2. Any small VM or LXC works; the stack uses about 150 MB of RAM.
- Network access from that host to your Proxmox/TrueNAS hosts, plus any UPS (NUT), UniFi controller, switches (SNMP), BMCs (Redfish) or sensors you want to show.

### 1. Start Pulse and RackLume

```sh
git clone https://github.com/palermostest25/RackLume.git
cd RackLume/deploy
cp .env.example .env              # optional: change ports / timezone
mkdir -p secrets && touch secrets/pulse-token
docker compose up -d              # pulls the images, or builds RackLume from source
```

This is `deploy/compose.yaml`:

```yaml
name: racklume
services:
  pulse:
    image: rcourtman/pulse:${PULSE_VERSION:-6.10.0}
    container_name: racklume-pulse
    restart: unless-stopped
    ports: ["${PULSE_PORT:-7655}:7655"]
    volumes: [pulse-data:/data]
    environment:
      TZ: ${TZ:-UTC}
      PULSE_DEPLOYMENT_METHOD: docker_compose

  racklume:
    image: ${RACKLUME_IMAGE:-ghcr.io/palermostest25/racklume:latest}
    build: { context: .. }
    container_name: racklume
    restart: unless-stopped
    depends_on: [pulse]
    ports: ["${RACKLUME_PORT:-8080}:8080"]
    volumes:
      - racklume-data:/data
      - ./secrets/pulse-token:/run/secrets/pulse-token:ro
    environment:
      TZ: ${TZ:-UTC}
      RACKLUME_PULSE_URL: http://pulse:7655
      RACKLUME_PULSE_TOKEN_FILE: /run/secrets/pulse-token
      RACKLUME_PULSE_PUBLIC_URL: ${RACKLUME_PULSE_PUBLIC_URL:-}
      RACKLUME_TRUST_PROXY: ${RACKLUME_TRUST_PROXY:-false}
      LOG_LEVEL: ${LOG_LEVEL:-info}
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]

volumes:
  pulse-data:
  racklume-data:
```

If the image isn't published to GHCR yet, run `docker compose build racklume` first. That builds RackLume from this repo.

### 2. Set up Pulse and give RackLume a read-only token

1. Open `http://<host>:7655` and complete Pulse's first-run setup (admin account).
2. In Pulse, go to **Settings → Security → API tokens** and create a token with **only** the `monitoring:read` scope.
3. Save it for RackLume, then restart RackLume:

   ```sh
   install -m 0444 /dev/stdin secrets/pulse-token    # paste the token, press Enter, then Ctrl-D
   docker compose restart racklume
   ```

### 3. Install the Pulse agent on each host

In Pulse, open **Settings → Agents** (or configure a Pulse enrollment token under RackLume's **Administration → Add a server** for one-line host enrollment). Copy the install command for each Proxmox node, NAS or Linux box and run it there. Each agent reports CPU, memory, temperatures (per CPU socket), fans, SMART, volumes, Docker containers and NVIDIA GPUs.

For Proxmox, also add the node under **Settings → Proxmox** so Pulse sees VMs, containers, storage and Ceph. Use a read-only PVE user, not root:

```sh
# on the Proxmox host
pveum role add RackLumeGuestAudit -privs VM.GuestAgent.Audit
pveum user add racklume-monitor@pve --comment "Read-only monitoring (Pulse/RackLume)"
pveum aclmod / -user racklume-monitor@pve -role PVEAuditor
pveum aclmod / -user racklume-monitor@pve -role RackLumeGuestAudit
pveum user token add racklume-monitor@pve pulse --privsep 0   # paste the token ID and secret into Pulse
```

PBS and TrueNAS are added in Pulse the same way, each with its own read-only API key.

**AMD GPU utilisation and VRAM (optional).** NVIDIA GPUs and all GPU temperatures work out of the box. For AMD utilisation, VRAM and power, run this on the host:

```sh
sudo sh deploy/agent/racklume-gpu-sensors.sh --dry-run   # preview what it will add
sudo sh deploy/agent/racklume-gpu-sensors.sh             # then follow the printed agent step
```

### 4. Create the RackLume admin

Open `http://<host>:8080`. On first run it asks for a **setup code**. Get it from:

```sh
docker compose logs racklume | grep -i "setup code"
```

Then choose an admin password (10+ characters).

To skip the setup code entirely, mount a password file and set `RACKLUME_ADMIN_PASSWORD_FILE`. It's only used while no admin exists.

### 5. Add the rest of the rack

Go to **Administration → Integrations → Add**. Each form has a **Test connection** button that previews what RackLume will show before you save.

| Integration | What you need |
|---|---|
| **UPS (NUT)** | Host of an existing NUT server (port 3493). Issues read commands only. |
| **UniFi** | UniFi controller/gateway URL, site (`default`), read-only API key, and pinned TLS SHA-256 fingerprint. |
| **SNMP device** | Switch, router or PDU address. Prefer v3 with authPriv credentials; v2c is only for a trusted management VLAN. Custom OIDs use one line each: `label\|OID\|unit\|scale\|role`. |
| **Server BMC (Redfish)** | BMC URL (iLO, iDRAC, Supermicro, XCC) and a read-only BMC user. Pin the self-signed certificate's SHA-256 rather than skipping TLS. |
| **Rack Fan Control** | [Rack Fan Control](https://github.com/palermostest25/rack-fan-control) URL, its *thermal* token (read-only), and its CA from `/ca.crt`. Shows CPU packages, inlet, fan speeds, profile and faults per server, and links to the controller. Merge each onto its server under **Devices**. |
| **RackPilot cooler** | RackPilot URL (`https://…:8787`), a cooler token created in RackPilot, and its certificate's SHA-256 fingerprint. The plug, the temperature rule and the minimum run time live in RackPilot, so cooling keeps working when RackLume is down. |
| **TrueNAS temperatures** | TrueNAS SCALE URL, read-only API key, and pinned certificate fingerprint (for CPU & per-drive temps). |
| **Checkmk** | Checkmk site URL, automation username and secret to roll up Checkmk host/service problems onto the wall. |
| **Service checks (Probe)** | One `Group / Name = https://...` or `tcp://host:port` per line for HTTP/HTTPS/TCP uptime, latency and cert expiry. |
| **HTTP / JSON sensor** | Rack air temperature & humidity from Home Assistant (`http://ha:8123/api/states/sensor.rack_temp`, header `Authorization: Bearer <token>`), ESPHome, or `deploy/agent/racklume-elitech.py` (supports `observedAtPath`, `intervalPath` for slow loggers, and extra `facts`). |

**Elitech USB temperature logger (optional):** if you have an Elitech RC-4 / RC-4HC / RC-5 / RC-5+ plugged into a Linux host (including the newer `246c:9001` FMSH MSC+HID generation), see the [Elitech section in docs/operations.md](docs/operations.md#elitech-usb-temperature-logger) to run the read-only `racklume-elitech` systemd service and point an **HTTP / JSON sensor** integration at `http://<host>:7659/`.

Then go to **Devices** to rename tiles, hide noise, choose the primary temperature and tune thresholds. RackLume suggests possible duplicates (such as an iLO BMC and a Pulse agent on the same server, or TrueNAS temperatures and the TrueNAS Pulse agent) and merges them only when you confirm.

### 6. Put it on the TV

#### Google TV / Android TV (recommended)

1. **Publish the APK** (if you built RackLume from source): run `./android/build.sh` and copy `android/out/racklume-tv.apk` and `android/out/release.json` into `<RackLume data dir>/tv/`. RackLume then serves the installer at `http://<host>:8080/tv` and pushes updates via `/api/tv/latest`.
2. **Install Downloader on the TV:** install **Downloader** (by AFTVnews) from the Play Store on your TV, then allow it to install unknown apps (**Settings → Apps → Security & restrictions → Unknown sources**).
3. **Install RackLume:** open Downloader, go to `http://<host>:8080/tv`, download the APK and install it.
4. **Open & pair:** open **RackLume** from your TV's Apps row. It finds your RackLume server automatically (or lets you type the address) and displays a 6-character pairing code. On your phone or laptop, open **Administration → Displays**, approve the code, and pick a name and board.
5. **Allow wake-on-return:** when prompted, allow **Display over other apps**. That lets RackLume come back automatically whenever the TV wakes from sleep or restarts. *(If your TV hides that settings screen, grant it once over ADB: `adb connect <tv-ip> && adb shell appops set app.racklume.tv SYSTEM_ALERT_WINDOW allow`.)*

By default the TV dims and sleeps on its own energy schedule (**Settings → System → Energy**); wake it with the remote and RackLume returns automatically. To keep the screen on permanently instead, press **Back** on the wall and toggle **Keep the screen on**.

#### Any other TV browser

Open `http://<host>:8080` in the TV's browser and approve the 6-character pairing code under **Administration → Displays**. Paired displays stay signed in for 400 days with no token in the URL.

#### Remote control

| Key | Action |
|---|---|
| Arrows | Move between tiles. Left/right at the edge goes to the next page or board. |
| OK | Open device details. |
| Back | Close details (or drop tile highlight). |
| Play/Pause (`p` on keyboard) | Pause or resume page rotation (stay on the current page). |
| Channel ±, Page Up/Down | Previous / next page. |
| 1–9 | Jump to board 1–9. |
| Back (on the bare wall, TV app) | App menu: reload, change server, come back on wake, keep the screen on, check for updates, exit. |

See [docs/tv.md](docs/tv.md) for full details on the Google TV app (including signing key backups and self-updates), Fully Kiosk, Samsung/LG TVs, Chromecast and Raspberry Pi kiosk mode.

### 7. Install the mobile apps (iOS & Android)

RackLume includes native mobile apps for both Android and iPhone/iPad, and your server hosts their install page at `http://<host>:8080/mobile` (also linked under **Administration → Mobile apps**).

#### Android (signed APK)

1. Download `racklume-mobile.apk` from your server's `/mobile` page (or from [GitHub Releases](https://github.com/palermostest25/RackLume/releases)) and install it.
2. Open **RackLume** — it scans Wi-Fi for your server automatically, or lets you type the server address.
3. Sign in with your administrator password, or tap **Pair as display** and approve the 6-character code under **Administration → Displays**.
4. New Android releases copied to `<RackLume data dir>/mobile/` are offered right inside **Settings → Check for updates**.

#### iPhone & iPad (native SwiftUI app)

1. **Sideload the unsigned IPA:** download `racklume-ios.ipa` from [GitHub Releases](https://github.com/palermostest25/RackLume/releases) (or your server's `/mobile` page) and install via **AltStore**, **SideStore**, **Feather**, or **Sideloadly**.
2. **Or build directly in Xcode:** open `ios/RackLume.xcodeproj` in Xcode on macOS, choose your Apple ID signing team under **Signing & Capabilities**, select your iPhone/iPad, and press **Run**.
3. Allow **Local Network** access on first launch so RackLume discovers your server on Wi-Fi and streams live updates.

---

## Day 2

- **Upgrade:** pin versions in `.env`, then run `docker compose pull && docker compose up -d`. RackLume migrates its state file forward and keeps a backup. It refuses to start on state from a newer version. Bump Pulse only to a version listed as tested in `UPSTREAM.lock` or the release notes.
- **Backup:**
  - Back up the `racklume-data` volume. It holds `state.json`, encrypted `secrets.json`, `secret.key`, `history.json`, and published TV/mobile APKs (`tv/`, `mobile/`).
  - Back up `pulse-data` too.
  - Back up `~/.config/racklume/tv-release.jks` and `~/.config/racklume/mobile-release.jks` (plus their `.pass` files) if you build the Android apps yourself (Android requires the same signing key for in-place updates).
  - *Settings → Export* saves the config **without** secrets.
- **Forgotten password or rename the admin:** `docker exec -it racklume racklume reset-admin` (add `--username NAME` to rename).
- **Health:** `docker inspect --format '{{.State.Health.Status}}' racklume`, or `GET /api/health`.

See [docs/operations.md](docs/operations.md) for details, Elitech setup and troubleshooting, and [docs/security.md](docs/security.md) for the threat model.

**Checkmk (optional):** RackLume doesn't need it, but Checkmk Community runs well alongside it for deep host/hardware/Docker/Proxmox/Redfish checks and alerting (and feeds a rollup tile into RackLume). See [docs/checkmk.md](docs/checkmk.md) and `deploy/checkmk/compose.yaml`.

## Configuration reference

| Variable | Default | Purpose |
|---|---|---|
| `RACKLUME_PULSE_URL` | — | Pulse API URL as seen from the RackLume container. |
| `RACKLUME_PULSE_TOKEN_FILE` / `RACKLUME_PULSE_TOKEN` | — | Read-only Pulse token. Prefer the file. |
| `RACKLUME_PULSE_PUBLIC_URL` | — | Browser-reachable Pulse URL for "Open in Pulse" links. |
| `RACKLUME_ADMIN_PASSWORD_FILE` | — | Creates the admin on first start; no setup code needed. |
| `RACKLUME_ADMIN_USER` | `admin` | Username for the above. |
| `RACKLUME_SETUP_CODE` | random | Fixed first-run setup code (for automation). |
| `RACKLUME_TRUST_PROXY` | `false` | Trust `X-Forwarded-For`/`-Proto` from your reverse proxy. |
| `RACKLUME_DATA_DIR` | `/data` | State, secrets, key, history and published TV APK. |
| `RACKLUME_LISTEN` | `:8080` | Listen address. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |

## Development

```sh
cd web && npm ci && npm run dev                   # UI on :5173, proxies /api to :8080
RACKLUME_DATA_DIR=./data go run ./cmd/racklume    # API on :8080
(cd web && npm test) && go test ./...             # web + Go unit & contract tests
python3 -m unittest deploy/agent/test_racklume_elitech.py deploy/checkmk/test_ntfy.py
uv run --python 3.14 --with-requirements tests/homeassistant/requirements.txt pytest tests/homeassistant  # Home Assistant integration (needs Go)
./android/build.sh                                # build & sign the Google TV APK (JDK + Android SDK only)
./android-mobile/build.sh                         # build & sign the Android phone APK (JDK + Android SDK only)
./ios/build-ipa.sh                                # run iOS unit tests and build unsigned IPA (macOS + Xcode)
```

`npm run build` embeds the UI into the Go binary (`internal/web/dist`). A plain `go build` without it still produces a working API with a "UI not built" page.

Architecture:

- [docs/architecture.md](docs/architecture.md) explains how the pieces fit together.
- [docs/upstream-audit.md](docs/upstream-audit.md) covers why RackLume builds on Pulse rather than forking it.

## License

MIT. See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Pulse is © rcourtman, MIT. RackLume is not affiliated with Pulse.
