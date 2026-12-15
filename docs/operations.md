# Operating RackLume

## Data and backups

Everything RackLume keeps lives in its data volume (`/data` in the container):

| File | Contents |
|---|---|
| `state.json` | Settings, integrations (without secrets), boards, device overrides, displays and sessions. Session tokens are stored only as SHA-256 hashes. |
| `secrets.json` | Integration passwords and tokens, encrypted with AES-256-GCM. |
| `secret.key` | The key for `secrets.json`. Back it up together with `secrets.json`; keep both private. |
| `history.json` | Sparkline metric history saved across restarts. |
| `tv/` | Published Google TV app (`racklume-tv.apk` and `release.json`) served at `/tv` and `/api/tv/latest`. |
| `state.json.v<N>.<time>.bak` | Automatic backup made before a schema migration. |
| `setup-code.txt` | First-run setup code. It is deleted once the admin exists. |

**Full backup:**

```sh
docker run --rm -v racklume_racklume-data:/d -v "$PWD":/b alpine tar czf /b/racklume-data.tgz -C /d .
```

Back up Pulse's `pulse-data` volume as well; it holds Pulse's history, nodes and agent tokens.

**Portable config:** *Settings → Export* downloads JSON with no secrets, safe to keep in git. *Import* restores the sections the file contains. Re-enter passwords afterwards.

## Upgrades

1. Read the release notes.
2. Set `RACKLUME_IMAGE` (and `PULSE_VERSION`, if the release says it's tested) in `.env`.
3. Run `docker compose pull && docker compose up -d`.

RackLume migrates `state.json` forward and backs it up first. If the state file is newer than the binary, it refuses to start. To roll back, restore the backup taken before the upgrade.

Pulse is pinned on purpose (`UPSTREAM.lock`). RackLume's Pulse contract tests run against the pinned version. Don't move Pulse to a release candidate.

## Troubleshooting

| Symptom | Check |
|---|---|
| Tile is **Stale** or **Offline** | *Administration → Integrations* shows each source's last error and the time of its last success. For Pulse hosts, check the agent with `systemctl status pulse-agent`. |
| "pulse token lacks monitoring:read scope (403)" | Create a new token in Pulse with the `monitoring:read` scope and replace `secrets/pulse-token`. Then run `docker compose restart racklume`. |
| Duplicate tiles for one server | Use *Devices → Possible duplicates*, or *Configure → Merge*. |
| A temperature reads 0 °C or nonsense | RackLume already discards impossible values. Hide the sensor or pick another primary under *Devices → Configure*. |
| TV shows the pairing code again | The display was unpaired or its cookie was cleared. Pair it again. |
| Forgot admin password | `docker exec -it racklume racklume reset-admin` prompts for a new password and signs out all admin sessions. Add `--username NAME` to rename the admin account. Displays and data are kept. |

Logs: `docker compose logs -f racklume`. Set `LOG_LEVEL=debug` for per-poll detail. Secrets are never logged.

## Elitech USB temperature logger

`deploy/agent/racklume-elitech.py` is a read-only, standard-library Python helper that exposes the newest reading from an Elitech USB logger (both the newer `246c:9001` FMSH MSC+HID RC-5/RC-5+ generation and legacy serial RC-4/RC-5 loggers) as JSON on port 7659.

```sh
install -m 755 deploy/agent/racklume-elitech.py /usr/local/bin/racklume-elitech
install -m 644 deploy/agent/99-racklume-elitech.rules /etc/udev/rules.d/
udevadm control --reload-rules && udevadm trigger -s hidraw
install -m 644 deploy/agent/racklume-elitech.service /etc/systemd/system/
systemctl enable --now racklume-elitech
```

In RackLume, add an **HTTP / JSON sensor** integration pointing at `http://<host>:7659/` with:

- **Readings:** `Rack temperature|temperature|C|ambient` (and `Humidity|humidity|%|humidity` for T/H models)
- **Observation time path:** `observedAt`
- **Update interval path:** `intervalSec`
- **Details:** `Model|model`, `Serial|serial`, `Status|status`, `Records|recordCount`

## Reverse proxy

RackLume speaks plain HTTP on port 8080. Behind Caddy, Traefik or nginx, terminate TLS there and set `RACKLUME_TRUST_PROXY=true` so that secure cookies and client IPs are correct. Server-sent events must not be buffered; for nginx: `proxy_buffering off; proxy_read_timeout 1h;`.
