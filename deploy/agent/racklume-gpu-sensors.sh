#!/bin/sh
# SPDX-License-Identifier: MIT
#
# racklume-gpu-sensors.sh — optional GPU utilisation/VRAM/power for RackLume.
#
# Pulse's agent already reports NVIDIA GPUs (nvidia-smi) and GPU temperatures
# from lm-sensors (amdgpu, radeon, nouveau, i915, xe). This helper adds the
# missing AMD (amdgpu) busy %, VRAM and power by generating Pulse *custom
# sensors* that read sysfs. Read-only: probes only cat files under /sys.
#
# It writes:
#   /usr/local/libexec/racklume-gpu/<id>     one tiny probe per metric
#   /etc/pulse/custom-sensors.yaml           (or merges into --out FILE)
# and prints how to point the agent at it. RackLume recognises the metric IDs
# gpu_<pciaddr>_(busy|temp|hotspot|vram_used|vram_total|power) and folds them
# into the GPU tile of the same host, matched to lm-sensors by PCI address.
#
# Usage:  sudo sh racklume-gpu-sensors.sh [--dry-run] [--out /etc/pulse/custom-sensors.yaml]
#         sudo sh racklume-gpu-sensors.sh --uninstall
set -eu

OUT=/etc/pulse/custom-sensors.yaml
LIBEXEC=/usr/local/libexec/racklume-gpu
DRY=0
UNINSTALL=0
while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) DRY=1 ;;
    --out) OUT="$2"; shift ;;
    --uninstall) UNINSTALL=1 ;;
    -h|--help) sed -n '3,20p' "$0"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

if [ "$UNINSTALL" = 1 ]; then
  rm -rf "$LIBEXEC"
  echo "Removed $LIBEXEC. Remove the gpu_* entries from $OUT (or delete it if RackLume created it) and restart pulse-agent."
  exit 0
fi

[ "$(id -u)" = 0 ] || [ "$DRY" = 1 ] || { echo "run as root (or use --dry-run)" >&2; exit 1; }

# lm-sensors names PCI chips "<driver>-pci-XXXX" with XXXX = (bus<<8 | dev<<3 | fn) in hex.
lmaddr() { # 0000:03:00.0 -> 0300
  bdf=${1#*:}; bus=${bdf%%:*}; rest=${bdf#*:}; dev=${rest%%.*}; fn=${rest#*.}
  printf '%04x' $(( (0x$bus << 8) | (0x$dev << 3) | 0x$fn ))
}

ENTRIES=""
PROBES=""
add() { # id name subgroup unit command-body
  ENTRIES="$ENTRIES
  - id: $1
    name: \"$2\"
    group: GPU
    subgroup: \"$3\"
    unit: \"$4\"
    interval: 30s
    timeout: 2s
    staleAfter: 3m
    alertOnError: false"
  PROBES="$PROBES
$1	$5"
}

found=0
for card in /sys/class/drm/card[0-9]*; do
  [ -e "$card/device/driver" ] || continue
  case "$card" in *-*) continue ;; esac  # skip connectors (card0-DP-1)
  drv=$(basename "$(readlink -f "$card/device/driver")")
  [ "$drv" = amdgpu ] || continue
  pci=$(basename "$(readlink -f "$card/device")")
  a=$(lmaddr "$pci")
  name=$(cat "$card/device/product_name" 2>/dev/null || true)
  [ -n "$name" ] || name="AMD GPU $pci"
  dev=$(readlink -f "$card/device")
  found=$((found + 1))
  [ -r "$dev/gpu_busy_percent" ] && add "gpu_${a}_busy" "GPU busy" "$name" "%" "cat $dev/gpu_busy_percent"
  [ -r "$dev/mem_info_vram_used" ] && add "gpu_${a}_vram_used" "VRAM used" "$name" "B" "cat $dev/mem_info_vram_used"
  [ -r "$dev/mem_info_vram_total" ] && add "gpu_${a}_vram_total" "VRAM total" "$name" "B" "cat $dev/mem_info_vram_total"
  for hw in "$dev"/hwmon/hwmon*; do
    [ -d "$hw" ] || continue
    for p in power1_average power1_input; do
      if [ -r "$hw/$p" ]; then
        add "gpu_${a}_power" "GPU power" "$name" "W" "awk '{printf \"%.1f\\\\n\", \$1/1000000}' $hw/$p"
        break
      fi
    done
  done
done

if [ "$found" = 0 ]; then
  echo "No amdgpu devices found. NVIDIA GPUs are reported by the Pulse agent itself (nvidia-smi);"
  echo "Intel/other GPU temperatures come from lm-sensors. Nothing to do."
  exit 0
fi

YAML="version: 1
sensors:$ENTRIES"

if [ "$DRY" = 1 ]; then
  echo "# Would write $OUT:"; echo "$YAML"; echo; echo "# Probes:"; echo "$PROBES"
  exit 0
fi

if [ -e "$OUT" ] && ! grep -q '^# managed-by: racklume-gpu-sensors' "$OUT"; then
  echo "$OUT already exists and was not created by this script." >&2
  echo "Run with --dry-run and merge the gpu_* entries into it by hand." >&2
  exit 1
fi

# Pulse requires root-owned, non-group/other-writable probes and parent dirs.
umask 077
mkdir -p "$LIBEXEC"
chmod 0700 "$LIBEXEC"
echo "$PROBES" | while IFS='	' read -r id body; do
  [ -n "$id" ] || continue
  printf '#!/bin/sh\nexec %s\n' "$body" > "$LIBEXEC/$id"
  chmod 0700 "$LIBEXEC/$id"
done
YAML=$(echo "$YAML" | awk -v d="$LIBEXEC" '/^  - id: /{print; id=$3; print "    command: " d "/" id; next} {print}')
mkdir -p "$(dirname "$OUT")"
{ echo "# managed-by: racklume-gpu-sensors (re-run the script to regenerate)"; echo "$YAML"; } > "$OUT"
chmod 0600 "$OUT"
chown root:root "$OUT" "$LIBEXEC" "$LIBEXEC"/*

echo "Wrote $OUT with $(grep -c '^  - id:' "$OUT") metrics for $found GPU(s)."
echo
echo "Point the Pulse agent at it, then restart:"
echo "  systemctl edit pulse-agent   # add:  [Service]"
echo "                               #       Environment=PULSE_CUSTOM_SENSORS_FILE=$OUT"
echo "  systemctl restart pulse-agent"
