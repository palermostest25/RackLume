// SPDX-License-Identifier: MIT

package web

// enrollScript is served at /enroll.sh. It is deliberately small and
// readable: it trades a one-time code for the Pulse agent settings, then runs
// Pulse's own installer with the token in a private file (never in argv).
const enrollScript = `#!/bin/sh
# RackLume: add this server to the rack dashboard.
# Usage:  curl -fsSL @@RACKLUME@@/enroll.sh | sudo sh -s -- CODE
# What it does:
#   1. Exchanges CODE (one-time, expires after 2 hours) with RackLume for the
#      Pulse URL, a report-only agent token and the name you chose.
#   2. Downloads Pulse's agent installer from your Pulse server and runs it
#      (token passed in a private temp file, never on the command line).
# Nothing else on this machine is changed.
set -eu
RACKLUME="@@RACKLUME@@"
CODE="${1:-}"
say() { printf '\033[1;33m>\033[0m %s\n' "$*"; }
die() { printf '\033[1;31mx %s\033[0m\n' "$*" >&2; exit 1; }
[ -n "$CODE" ] || die "usage: curl -fsSL $RACKLUME/enroll.sh | sudo sh -s -- CODE"
[ "$(id -u)" = 0 ] || die "please run as root (pipe into: sudo sh -s -- CODE)"
command -v curl >/dev/null 2>&1 || die "curl is required"
command -v bash >/dev/null 2>&1 || die "bash is required by the Pulse agent installer"

HOST=$(hostname -s 2>/dev/null || hostname)
DOCKER=false
if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then DOCKER=true; fi
PVE=false
if command -v pveversion >/dev/null 2>&1; then PVE=true; fi
OS=$( (. /etc/os-release 2>/dev/null; echo "${PRETTY_NAME:-unknown}") | tr -cd 'A-Za-z0-9 ._()-')
SAFE_CODE=$(printf %s "$CODE" | tr -cd 'A-Za-z0-9-')
SAFE_HOST=$(printf %s "$HOST" | tr -cd 'A-Za-z0-9._-')

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM
chmod 700 "$TMP"

say "Registering $SAFE_HOST with RackLume ($RACKLUME)"
STATUS=$(curl -sS -o "$TMP/reply" -w '%{http_code}' -X POST \
  -H 'Content-Type: application/json' -H 'X-RackLume: 1' -H 'Accept: text/plain' \
  --data "{\"code\":\"$SAFE_CODE\",\"hostname\":\"$SAFE_HOST\",\"docker\":$DOCKER,\"proxmox\":$PVE,\"os\":\"$OS\"}" \
  "$RACKLUME/api/enroll") || die "cannot reach RackLume at $RACKLUME"
if [ "$STATUS" != 200 ]; then
  die "RackLume said: $(sed -n 's/.*"error":"\([^"]*\)".*/\1/p' "$TMP/reply")"
fi

PULSE_URL=; AGENT_TOKEN=; AGENT_HOSTNAME=; ENABLE_DOCKER=0; DISPLAY_NAME=
while IFS='=' read -r k v; do
  case "$k" in
    PULSE_URL) PULSE_URL=$v ;;
    AGENT_TOKEN) AGENT_TOKEN=$v ;;
    AGENT_HOSTNAME) AGENT_HOSTNAME=$v ;;
    ENABLE_DOCKER) ENABLE_DOCKER=$v ;;
    DISPLAY_NAME) DISPLAY_NAME=$v ;;
  esac
done < "$TMP/reply"
rm -f "$TMP/reply"
[ -n "$PULSE_URL" ] && [ -n "$AGENT_TOKEN" ] || die "RackLume returned an incomplete reply"

umask 077
printf %s "$AGENT_TOKEN" > "$TMP/token"
AGENT_TOKEN=

say "Downloading the Pulse agent installer from $PULSE_URL"
curl -fsSL "$PULSE_URL/install.sh" -o "$TMP/install.sh" || die "cannot download $PULSE_URL/install.sh"

set -- --url "$PULSE_URL" --token-file "$TMP/token" --hostname "$AGENT_HOSTNAME" --interval 15s --non-interactive
if [ "$ENABLE_DOCKER" = 1 ]; then set -- "$@" --enable-docker; fi
say "Installing the Pulse agent (reports as $AGENT_HOSTNAME$( [ "$ENABLE_DOCKER" = 1 ] && echo ', with Docker'))"
bash "$TMP/install.sh" "$@"

printf '\n\033[1;32m✓ Done.\033[0m "%s" will appear in RackLume within a minute.\n' "$DISPLAY_NAME"
`
