#!/usr/bin/env bash
# M0 spike: verify a Pulse instance exposes what the RackLume wallboard needs
# through its documented, read-only API, using a monitoring:read token.
#
# Usage: PULSE_URL=http://pulse.lan:7655 ./check.sh /path/to/token-file
# The token is read from a file and sent only in a header, never in a URL.
set -euo pipefail
url="${PULSE_URL:?set PULSE_URL}"
tokfile="${1:?usage: check.sh TOKEN_FILE}"
hdr=$(mktemp); trap 'rm -f "$hdr"' EXIT; chmod 600 "$hdr"
printf 'X-API-Token: %s\n' "$(tr -d '\n' < "$tokfile")" > "$hdr"
fail=0
expect() { # name expected-code path [extra curl args]
  local name=$1 want=$2 path=$3; shift 3
  local got; got=$(curl -s -o /dev/null -w '%{http_code}' "$@" "$url$path")
  if [[ $got == "$want" ]]; then echo "PASS $name ($got)"; else echo "FAIL $name (want $want, got $got)"; fail=1; fi
}
expect "token reads resources"        200 "/api/resources?limit=1" -H @"$hdr"
expect "no token is rejected"         401 "/api/resources?limit=1"
expect "token cannot list tokens"     403 "/api/security/tokens" -H @"$hdr"
expect "token cannot read settings"   403 "/api/config/system" -H @"$hdr"

body=$(curl -sf -H @"$hdr" "$url/api/resources?type=agent&limit=100")
n=$(jq '.data | length' <<<"$body")
echo "INFO host-class resources on first page: $n (total $(jq '.meta.total' <<<"$body"))"
jq -e '.data | all(has("health") and (.health | has("verdict")))' <<<"$body" >/dev/null \
  && echo "PASS every host has health.verdict" || { echo "FAIL missing health.verdict"; fail=1; }
merged=$(jq '[.data[] | select((.sources|length) > 1)] | length' <<<"$body")
echo "INFO hosts merged from >1 source: $merged"
id=$(jq -r '.data[0].id // empty' <<<"$body")
if [[ -n $id ]]; then
  detail=$(curl -sf -H @"$hdr" "$url/api/resources/$id")
  jq '{name, sources, status, verdict: .health.verdict, temperature,
       sensorKeys: ((.agent.sensors.temperatureCelsius // {}) | keys),
       sourceLastSeen: (.sourceStatus // {} | map_values(.lastSeen))}' <<<"$detail"
fi
exit $fail
