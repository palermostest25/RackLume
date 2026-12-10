# Third-party notices

RackLume is MIT-licensed (see `LICENSE`). It depends on, ships alongside, or takes inspiration from the projects below.

## Run alongside (not bundled, not modified)

| Project | Version | License | How RackLume uses it |
|---|---|---|---|
| [Pulse](https://github.com/rcourtman/Pulse) © 2024 rcourtman | v6.10.0 (`UPSTREAM.lock`) | MIT | Separate, unmodified container. RackLume reads Pulse's documented REST API with a read-only `monitoring:read` token. Pulse agents collect host data. |

## Compiled into the RackLume binary / web bundle

| Project | Version | License |
|---|---|---|
| [gosnmp](https://github.com/gosnmp/gosnmp) | v1.40.0 | BSD-2-Clause |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) (bcrypt) | v0.61.0 | BSD-3-Clause |
| [Preact](https://github.com/preactjs/preact) | 10.29.8 | MIT |
| Go standard library | 1.26 | BSD-3-Clause |

Build-only tools (not distributed): TypeScript (Apache-2.0) and Vite (MIT).

The container base image is `gcr.io/distroless/static-debian12` (Apache-2.0 / Debian package licences).

## Design inspiration (no code copied)

- [Beszel](https://github.com/henrygd/beszel) (MIT) inspired the compact, legible card style. RackLume contains no Beszel code.
- Icons are original line drawings made for RackLume.

## Full licence texts

The licence texts for the Go modules ship in the Go module cache (`go mod download -json`) and in each upstream repository linked above. Preact's MIT licence is in `web/node_modules/preact/LICENSE` after `npm ci`.
