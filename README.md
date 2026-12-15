# RackLume

Your whole rack at a glance: a self-hosted wallboard for homelabs. It's built for a TV across the room and also works on desktop and mobile.

RackLume runs next to an unmodified [Pulse](https://github.com/rcourtman/Pulse) (MIT). Pulse and its agents collect host, Proxmox, PBS, TrueNAS, disk and pool data. RackLume reads that data through Pulse's documented API with a **read-only** token. It adds:

- **Wallboard** with one tile per physical device. It's built for 720p/1080p/4K TVs and is fully usable with a TV remote's D-pad. It also has a mobile/desktop list layout and a detail view per device.
- **Truthful health.** Stale, offline and unknown are distinct states and never shown as healthy. Missing values are shown as missing, never 0.
- **Adapters for what Pulse doesn't cover:**
  - UPS via NUT
  - switches, routers and PDUs via SNMP v3/v2c
  - server BMCs via Redfish (iLO, iDRAC, Supermicro, XCC)
  - rack temperature and humidity from Home Assistant or any JSON endpoint
- **Boards:** automatic or hand-picked device lists, auto-rotation, live preview at 720p/1080p, and export/import.
- **Google TV / Android TV app** that finds the server, lets the TV sleep and comes back when it wakes, and updates from it, plus **TV management:** pairing by code (nothing to type on the TV, no tokens in URLs), remote reload and paging, and optional Fully Kiosk control (screen on/off, screenshots).
- **Device tuning:** rename, hide, operator-confirmed merges, a primary temperature per card, and per-sensor thresholds.
- **Notifications** via ntfy or webhook for RackLume's own adapters. Pulse already alerts on its hosts, so you don't get duplicates.
- **Demo mode**, shown only while nothing real is connected and always labelled **DEMO**.

RackLume never changes anything on your devices. Every adapter is read-only.

---

## Setup guide

### What you need

- A Linux host with Docker and Docker Compose v2. Any small VM or LXC works; the stack uses about 150 MB of RAM.
- Network access from that host to your Proxmox/TrueNAS hosts, plus any UPS (NUT), switches (SNMP) or BMCs (Redfish) you want to show.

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

In Pulse, open **Settings → Agents**. Copy the install command for each Proxmox node, NAS or Linux box and run it there. Each agent reports CPU, memory, temperatures (per CPU socket), fans, SMART, volumes and NVIDIA GPUs.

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
| **UPS (NUT)** | Host of an existing NUT server (port 3493). It only issues read commands. |
| **SNMP device** | Switch, router or PDU address. Prefer v3 with authPriv credentials; v2c is only for a trusted management VLAN. Custom OIDs use one line each: `label\|OID\|unit\|scale\|role`. |
| **Server BMC (Redfish)** | BMC URL and a read-only BMC user. Pin the self-signed certificate's SHA-256 rather than skipping TLS. |
| **HTTP / JSON sensor** | For rack temperature and humidity. Home Assistant: `http://ha:8123/api/states/sensor.rack_temp`, with header `Authorization: Bearer <long-lived token>`. Readings use one line each: `Rack temperature\|state\|C\|ambient`. |

Then go to **Devices** to rename tiles, hide noise, choose the primary temperature and tune thresholds. RackLume suggests possible duplicates, such as a BMC and a Pulse agent on the same server. It merges them only when you confirm.

### 6. Put it on the TV

1. On a Google TV / Android TV, install the RackLume app from `http://<host>:8080/tv` (see [docs/tv.md](docs/tv.md)). On any other TV, open `http://<host>:8080` in its browser.
2. The TV shows a 6-character pairing code.
3. On your phone, go to **Administration → Displays**, enter the code, then pick a name and a board.

The TV switches to the board within seconds and stays paired for 400 days. Remote control:

| Key | Action |
|---|---|
| Arrows | Move between tiles. Left/right at the edge goes to the next page or board. |
| OK | Open device details. |
| Back | Close details. |
| Play/Pause | Pause auto-rotation. |
| Channel ±, Page Up/Down | Change page. |
| 1–9 | Jump to a board. |
| Back (on the wall, TV app) | App menu: reload, change server, come back on wake, keep the screen on, updates. |

[docs/tv.md](docs/tv.md) covers the Google TV app, Fully Kiosk, Samsung/LG, Chromecast and kiosk mode.

---

## Day 2

- **Upgrade:** pin versions in `.env`, then run `docker compose pull && docker compose up -d`. RackLume migrates its state file forward and keeps a backup. It refuses to start on state from a newer version. Bump Pulse only to a version listed as tested in `UPSTREAM.lock` or the release notes.
- **Backup:**
  - Back up the `racklume-data` volume. It holds the config, encrypted secrets and their key.
  - Back up `pulse-data` too.
  - *Settings → Export* saves the config **without** secrets.
- **Forgotten password or rename the admin:** `docker exec -it racklume racklume reset-admin` (add `--username NAME` to rename).
- **Health:** `docker inspect --format '{{.State.Health.Status}}' racklume`, or `GET /api/health`.

See [docs/operations.md](docs/operations.md) for details and troubleshooting, and [docs/security.md](docs/security.md) for the threat model.

**Checkmk (optional):** RackLume doesn't need it, but Checkmk Community runs well alongside it for deep host checks and alerting. See [docs/checkmk.md](docs/checkmk.md) and `deploy/checkmk/compose.yaml`.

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
| `RACKLUME_DATA_DIR` | `/data` | State, secrets and key. |
| `RACKLUME_LISTEN` | `:8080` | Listen address. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |

## Development

```sh
cd web && npm ci && npm run dev     # UI on :5173, proxies /api to :8080
RACKLUME_DATA_DIR=./data go run ./cmd/racklume   # API on :8080
npm test && go test ./...           # unit + contract tests (Pulse fixtures from a real PVE host)
```

`npm run build` embeds the UI into the Go binary (`internal/web/dist`). A plain `go build` without it still produces a working API with a "UI not built" page.

Architecture:

- [docs/architecture.md](docs/architecture.md) explains how the pieces fit together.
- [docs/upstream-audit.md](docs/upstream-audit.md) covers why RackLume builds on Pulse rather than forking it.

## License

MIT. See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Pulse is © rcourtman, MIT. RackLume is not affiliated with Pulse.
