# Security model

RackLume is a monitoring display for a home or small-lab LAN. It is designed so that a stolen TV or a leaked screenshot gives an attacker nothing useful, and so that RackLume itself cannot change your infrastructure, apart from switching a rack cooler if you connect one.

## Read-only by construction

| Integration | How it stays read-only |
|---|---|
| **Pulse** | Accessed only through documented REST endpoints with a `monitoring:read` token. RackLume never uses Pulse's admin APIs or its undocumented WebSocket. The token goes in the `X-API-Token` header, never in a URL. |
| **NUT** | Only `LIST`/`GET` protocol commands. It never runs `INSTCMD`, `SET` or `FSD`. Use a NUT user without `actions`. |
| **SNMP** | GET/WALK only. Use a v3 user with a read-only view. |
| **Redfish** | HTTP GET only. Use a BMC account with the ReadOnly role. |
| **HTTP sensor** | GET only, with no redirects followed. |
| **RackPilot cooler** | **Not read-only.** Reads the cooler and can send `on` (optionally for 30 min–24 h), `off` or `auto`, and change four rule settings (on and off temperature, minimum run time, automatic on/off), only on an administrator's request. The token should be a RackPilot cooler token, which can do nothing else. Paired displays and the public view cannot send commands. |
| **Fully Kiosk** | Allow-listed display commands only (screen on/off, bring to front, start URL, screenshot). |

The Proxmox user suggested in the README has the `PVEAuditor` role plus `VM.GuestAgent.Audit` only.

## Authentication

- **One local administrator.** The password is hashed with bcrypt (cost 12). Logins are rate-limited to 8 failures per 5 minutes per client.
- **First-run setup** needs a one-time code that is only visible in the server log or data volume. Someone else on the LAN can't claim a fresh install.
- **Sessions** use an `HttpOnly`, `SameSite=Lax` cookie, which is `Secure` behind HTTPS. Only a SHA-256 hash of the session token is stored. Admin sessions last 30 days; display sessions are view-only and end after 400 days without use.
- **CSRF protection:** every state-changing request needs a custom `X-RackLume` header and a same-origin `Origin`.
- **Displays** pair by a short code that an admin approves. A display session can read boards and nothing else; it cannot reach any `/api/admin` route. Home Assistant pairs the same way and has the same read-only access.
- **Recovery:** `racklume reset-admin` must be run on the host.

## Secrets

- Integration secrets are encrypted at rest with AES-256-GCM. The key is `secret.key` in the data volume, and the integration ID and field name are bound in as associated data.
- Secrets are write-only from the browser: the UI shows only "set / not set".
- Secrets are never included in exports, logs or API responses.
- Compose passes the Pulse token as a mounted file, not an environment variable.

## Browser hardening

- A strict Content-Security-Policy (`default-src 'self'`), plus `frame-ancestors 'self'` so that the board preview can be embedded only by RackLume itself.
- `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, and request-body size limits.

## Container

The image is distroless and has no shell. It runs as UID 65532 with a read-only root filesystem, all capabilities dropped, and `no-new-privileges`.

## Not in scope

- RackLume has no multi-user roles and no SSO. Put it behind your reverse proxy's auth if you need that.
- Don't expose RackLume or Pulse directly to the internet. Use a VPN (WireGuard, Tailscale) to view it remotely.

To report a vulnerability, open a private security advisory on the GitHub repository.
