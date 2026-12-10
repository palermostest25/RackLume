// SPDX-License-Identifier: MIT

// Package thermal classifies raw sensor readings into physical roles and
// validates them. It implements the handoff's temperature rules: prefer
// package/socket sensors over per-core lists, keep GPU, disk, inlet and
// chassis locations distinct, and reject sentinel or out-of-range values.
//
// Sensor selection semantics are inspired by Beszel's PRIMARY_SENSOR /
// SENSORS options (github.com/henrygd/beszel, MIT); no code is copied.
package thermal

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/palermostest25/RackLume/internal/model"
)

// Class is the result of classifying one lm-sensors style reading.
type Class struct {
	Role   model.SensorRole
	Group  string // e.g. "CPU 0", "GPU 0300"
	Label  string // friendly label
	Hidden bool   // detail-only by default (per-core, sub-sensors)
	Rank   int    // lower = better primary candidate within the role
}

var (
	rePackage = regexp.MustCompile(`(?i)^package id (\d+)$`)
	reCore    = regexp.MustCompile(`(?i)^core (\d+)$`)
	reChipBus = regexp.MustCompile(`-(?:isa|pci|virtual|acpi|i2c|platform|hid|sdio|mdio|scsi|spi|virtual)-([0-9a-f]+)$`)
)

// chipBase returns the driver prefix, e.g. "coretemp" from "coretemp-isa-0001".
func chipBase(chip string) string {
	if i := strings.Index(chip, "-"); i > 0 {
		return strings.ToLower(chip[:i])
	}
	return strings.ToLower(chip)
}

func chipAddr(chip string) string {
	if m := reChipBus.FindStringSubmatch(strings.ToLower(chip)); m != nil {
		return m[1]
	}
	return ""
}

// ClassifyNative classifies an lm-sensors temperature input by chip + label.
func ClassifyNative(chip, label string) Class {
	base := chipBase(chip)
	addr := chipAddr(chip)
	l := strings.TrimSpace(label)
	ll := strings.ToLower(l)
	socket := func() string {
		// coretemp-isa-0000 -> socket 0, coretemp-isa-0001 -> socket 1
		n := strings.TrimLeft(addr, "0")
		if n == "" {
			n = "0"
		}
		return n
	}
	switch {
	case base == "coretemp":
		if m := rePackage.FindStringSubmatch(l); m != nil {
			return Class{Role: model.RoleCPU, Group: "CPU " + m[1], Label: "CPU " + m[1] + " package", Rank: 0}
		}
		if m := reCore.FindStringSubmatch(l); m != nil {
			return Class{Role: model.RoleCPU, Group: "CPU " + socket(), Label: fmt.Sprintf("CPU %s core %s", socket(), m[1]), Hidden: true, Rank: 5}
		}
		return Class{Role: model.RoleCPU, Group: "CPU " + socket(), Label: "CPU " + socket() + " " + l, Hidden: true, Rank: 6}
	case base == "k10temp" || base == "zenpower":
		g := "CPU " + socketFromAddr(addr)
		switch {
		case ll == "tctl" || ll == "tdie":
			return Class{Role: model.RoleCPU, Group: g, Label: g + " (" + l + ")", Rank: 0}
		default:
			return Class{Role: model.RoleCPU, Group: g, Label: g + " " + l, Hidden: true, Rank: 4}
		}
	case base == "cpu_thermal" || base == "soc_thermal" || base == "cpu" || strings.HasPrefix(base, "cpu-thermal") || base == "aml_thermal":
		return Class{Role: model.RoleCPU, Group: "CPU", Label: "CPU", Rank: 1}
	case base == "amdgpu" || base == "radeon" || base == "nouveau" || base == "i915" || base == "xe":
		g := "GPU " + addr
		switch ll {
		case "edge", "temp1", "gpu", "":
			return Class{Role: model.RoleGPU, Group: g, Label: "GPU", Rank: 0}
		case "junction", "hotspot":
			return Class{Role: model.RoleGPU, Group: g, Label: "GPU hotspot", Hidden: true, Rank: 2}
		case "mem", "vram":
			return Class{Role: model.RoleGPU, Group: g, Label: "GPU memory", Hidden: true, Rank: 3}
		}
		return Class{Role: model.RoleGPU, Group: g, Label: "GPU " + l, Hidden: true, Rank: 4}
	case base == "nvme":
		g := "NVMe " + addr
		if ll == "composite" || ll == "temp1" {
			return Class{Role: model.RoleDisk, Group: g, Label: g, Rank: 0}
		}
		return Class{Role: model.RoleDisk, Group: g, Label: g + " " + l, Hidden: true, Rank: 2}
	case base == "drivetemp":
		return Class{Role: model.RoleDisk, Group: "Drive " + addr, Label: "Drive " + addr, Rank: 0}
	case base == "acpitz" || strings.HasPrefix(base, "pch_") || base == "nct6775" || strings.HasPrefix(base, "it87") || strings.HasPrefix(base, "nct67") || strings.HasPrefix(base, "w83"):
		return Class{Role: model.RoleBoard, Group: "Board", Label: boardLabel(base, l), Hidden: true, Rank: 3}
	case isNIC(base):
		return Class{Role: model.RoleNetwork, Group: "NIC " + addr, Label: "Network adapter " + addr, Hidden: true, Rank: 4}
	}
	return Class{Role: model.RoleOther, Group: base, Label: strings.TrimSpace(base + " " + l), Hidden: true, Rank: 9}
}

func socketFromAddr(addr string) string {
	// k10temp-pci-00c3 is socket 0; 00cb is socket 1 on dual EPYC.
	switch addr {
	case "", "00c3":
		return "0"
	case "00cb":
		return "1"
	}
	return addr
}

func boardLabel(base, l string) string {
	switch {
	case base == "acpitz":
		return "Motherboard (ACPI)"
	case strings.HasPrefix(base, "pch_"):
		return "Chipset"
	}
	return "Board " + l
}

func isNIC(base string) bool {
	switch base {
	case "tg3", "igb", "ixgbe", "i40e", "ice", "bnxt_en", "mlx5", "mlx4", "r8169", "iwlwifi_1", "iwlwifi", "atlantic", "e1000e", "qede":
		return true
	}
	return strings.HasPrefix(base, "mlx") || strings.HasPrefix(base, "iwlwifi")
}

// ClassifyLegacyKey classifies Pulse's legacy temperatureCelsius map keys
// (cpu_package, cpu_core_N, gpu_*, nvme*), used when the native inventory is
// unavailable (older agents, Windows).
func ClassifyLegacyKey(key string) Class {
	k := strings.ToLower(key)
	switch {
	case k == "cpu_package":
		return Class{Role: model.RoleCPU, Group: "CPU", Label: "CPU package", Rank: 0}
	case strings.HasPrefix(k, "cpu_core_"):
		return Class{Role: model.RoleCPU, Group: "CPU", Label: "CPU core " + strings.TrimPrefix(k, "cpu_core_"), Hidden: true, Rank: 5}
	case strings.HasPrefix(k, "cpu"):
		return Class{Role: model.RoleCPU, Group: "CPU", Label: "CPU", Rank: 1}
	case strings.HasPrefix(k, "gpu"):
		return Class{Role: model.RoleGPU, Group: "GPU", Label: "GPU", Rank: 0}
	case strings.HasPrefix(k, "nvme"):
		return Class{Role: model.RoleDisk, Group: key, Label: strings.ToUpper(key[:4]) + key[4:], Rank: 0}
	}
	return Class{Role: model.RoleOther, Group: key, Label: key, Hidden: true, Rank: 9}
}

// Valid rejects sentinel and implausible readings for a role. An invalid
// reading is shown as "unavailable", never as 0.
func Valid(role model.SensorRole, v *float64) bool {
	if v == nil {
		return false
	}
	x := *v
	if x != x { // NaN
		return false
	}
	switch role {
	case model.RoleDisk:
		return x > 0 && x < 100
	case model.RoleAmbient, model.RoleInlet, model.RoleExhaust:
		return x > -40 && x < 85
	}
	return x > 0 && x < 150 && x != 127 && x != 128
}

// Defaults returns default warning/critical thresholds per role. They are
// conservative starting points shown as "default" in the admin UI and are
// overridable per sensor; they are not universal limits.
func Defaults(role model.SensorRole, diskType string) (warn, crit *float64) {
	f := model.F
	switch role {
	case model.RoleCPU:
		return f(85), f(95)
	case model.RoleGPU:
		return f(85), f(95)
	case model.RoleDisk:
		if strings.EqualFold(diskType, "nvme") {
			return f(70), f(80)
		}
		return f(55), f(65)
	case model.RoleAmbient:
		return f(30), f(35)
	case model.RoleInlet:
		return f(32), f(38)
	case model.RoleExhaust:
		return f(45), f(55)
	case model.RoleUPS:
		return f(40), f(50)
	case model.RoleChassis, model.RoleBoard:
		return f(70), f(85)
	case model.RoleNetwork:
		return f(90), f(105)
	}
	return nil, nil
}
