// SPDX-License-Identifier: MIT

package pulse

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Normalize converts Pulse resources into canonical RackLume devices. It is a
// pure function so it can be tested against captured fixtures.
//
// Pulse has already merged agent + Proxmox + TrueNAS identities into one
// "agent" resource per physical host, so each host becomes exactly one
// device; VMs and containers are only counted for drill-down.
func Normalize(integration string, hosts []resource, details map[string]*resource, storages, disks, guests []resource) []model.Device {
	var out []model.Device
	hostByID := map[string]int{}
	hostByName := map[string]int{}

	for _, h := range hosts {
		var d model.Device
		switch h.Type {
		case "agent":
			d = hostDevice(integration, h, details[h.ID])
		case "pbs":
			d = pbsDevice(integration, h)
		default:
			continue
		}
		d.Reasons = withIncidents(d.Reasons, h)
		hostByID[h.ID] = len(out)
		for _, n := range append([]string{h.Name, h.Canonical.Hostname}, h.Identity.Hostnames...) {
			if n != "" {
				hostByName[strings.ToLower(n)] = len(out)
			}
		}
		if h.Proxmox != nil && h.Proxmox.NodeName != "" {
			hostByName[strings.ToLower(h.Proxmox.NodeName)] = len(out)
		}
		out = append(out, d)
	}

	// Guests: counted on the host and listed for drill-down (the guest is
	// never a tile of its own: one tile per physical device).
	for _, g := range guests {
		i, ok := hostByID[g.ParentID]
		if !ok {
			continue
		}
		gu := guestOf(g)
		if g.Type == "app-container" {
			if out[i].Apps == nil {
				out[i].Apps = &model.GuestCount{}
			}
			out[i].Apps.Total++
			if gu.Status == "running" {
				out[i].Apps.Running++
			}
		} else {
			if out[i].Guests == nil {
				out[i].Guests = &model.GuestCount{}
			}
			out[i].Guests.Total++
			if gu.Status == "running" {
				out[i].Guests.Running++
			}
		}
		out[i].GuestList = append(out[i].GuestList, gu)
	}
	for i := range out {
		sortGuests(out[i].GuestList)
		containerReasons(&out[i])
	}
	out = foldVirtualPBS(out, guests, hostByID)
	hostByID = map[string]int{}
	for i, d := range out {
		hostByID[hostIDOf(d)] = i
	}

	// Physical disks with Pulse's risk assessment.
	for _, pd := range disks {
		i, ok := hostByID[pd.ParentID]
		if !ok || pd.PhysicalDisk == nil {
			continue
		}
		mergeDiskRisk(&out[i], pd)
	}

	markVirtualHosts(out, guests, hostByID)

	// Storage: host-local volumes attach to their host; shared storage goes
	// on one "Shared storage" device so capacity is shown exactly once.
	anyPBS := false
	for _, h := range hosts {
		if h.Type == "pbs" {
			anyPBS = true
		}
	}
	var shared []model.Volume
	var sharedReasons []model.Reason
	sharedSeen := time.Time{}
	local := map[int][]resource{}
	for _, s := range storages {
		if s.Storage != nil && s.Storage.Type == "zfs-dataset" {
			continue // datasets live inside pools; never sum or list them as volumes
		}
		if s.Type == "ceph" {
			v, rs := cephVolume(s)
			shared = append(shared, v)
			sharedReasons = append(sharedReasons, rs...)
			if s.LastSeen.After(sharedSeen) {
				sharedSeen = s.LastSeen
			}
			continue
		}
		if s.Storage == nil || !s.Storage.Enabled {
			continue
		}
		if s.Storage.IsCeph {
			continue // represented by the ceph cluster resource
		}
		if i, ok := hostByID[s.ParentID]; ok && !s.Storage.Shared {
			local[i] = append(local[i], s)
			continue
		}
		if (s.Storage.Type == "pbs" || contains(s.Sources, "pbs")) && anyPBS {
			continue // the PBS server (or its host's tile) shows its datastores
		}
		v := storageVolume(s)
		v.Shared = true
		shared = append(shared, v)
		if v.Status != model.StatusOK {
			sharedReasons = append(sharedReasons, model.Reason{Code: "storage", Severity: sevOf(v.Status), Text: v.Name + ": " + strings.Join(v.Notes, "; ")})
		}
		if s.LastSeen.After(sharedSeen) {
			sharedSeen = s.LastSeen
		}
	}
	for i := range out {
		out[i].Volumes = append(out[i].Volumes, hostVolumes(local[i], details[hostIDOf(out[i])])...)
		sortVolumes(out[i].Volumes)
	}
	if len(shared) > 0 {
		sortVolumes(shared)
		st := model.StatusOK
		for _, v := range shared {
			st = model.Worst(st, v.Status)
		}
		if sharedSeen.IsZero() {
			sharedSeen = time.Now()
		}
		out = append(out, model.Device{
			ID:               "pulse:" + integration + ":shared-storage",
			Name:             "Shared storage",
			Kind:             model.KindStorage,
			Subtitle:         fmt.Sprintf("%d shared volumes", len(shared)),
			Icon:             "storage",
			SourceStatus:     model.StatusOK,
			SourceSeverity:   st,
			Reasons:          sharedReasons,
			LastSeen:         sharedSeen,
			ExpectedInterval: 30,
			Volumes:          shared,
			Sources:          []model.SourceRef{{Integration: integration, Type: "pulse", Detail: "proxmox storage", LastSeen: sharedSeen}},
		})
	}
	return out
}

func hostIDOf(d model.Device) string {
	return strings.TrimPrefix(d.ID, "pulse:")
}

func hasPBSDevice(ds []model.Device) bool {
	for _, d := range ds {
		if d.Subtitle != "" && strings.HasPrefix(d.Subtitle, "Proxmox Backup") {
			return true
		}
	}
	return false
}

// incidentText replaces Pulse's generic alert reasons with its incident
// summary when one is available.
func incidentText(rs []model.Reason, summary string) []model.Reason {
	if summary == "" {
		return rs
	}
	for i := range rs {
		if rs[i].Code == "pulse_warning_alert" || rs[i].Code == "pulse_critical_alert" {
			rs[i].Text = summary
		}
	}
	return rs
}

func verdictStatus(h *health, status string) (model.Status, []model.Reason) {
	st := model.StatusOK
	var rs []model.Reason
	if h != nil {
		switch h.Verdict {
		case "attention", "warning":
			st = model.StatusWarning
		case "critical":
			st = model.StatusCritical
		case "stale":
			st = model.StatusStale
		case "offline":
			st = model.StatusOffline
		case "unknown", "":
			if status == "unknown" {
				st = model.StatusUnknown
			}
		}
		for _, r := range h.Reasons {
			rs = append(rs, model.Reason{Code: "pulse_" + r.Code, Severity: reasonSeverity(r.Code, st), Text: reasonText(r.Code, r.Detail)})
		}
	}
	return st, rs
}

func reasonSeverity(code string, st model.Status) model.Severity {
	switch code {
	case "offline", "critical_alert":
		return model.SevCritical
	case "telemetry_stale":
		return model.SevWarning
	}
	if st == model.StatusCritical {
		return model.SevCritical
	}
	return model.SevWarning
}

func reasonText(code, detail string) string {
	t := map[string]string{
		"offline":         "Offline",
		"telemetry_stale": "Telemetry is stale",
		"degraded":        "Degraded",
		"warning_alert":   "Active warning alert in Pulse",
		"critical_alert":  "Active critical alert in Pulse",
		"truenas_smart":   "TrueNAS reports a SMART problem",
	}[code]
	if t == "" {
		t = strings.ReplaceAll(code, "_", " ")
		if t != "" {
			t = strings.ToUpper(t[:1]) + t[1:]
		}
	}
	if detail != "" {
		t += ": " + detail
	}
	return t
}

func srcStatus(s string) model.Status {
	switch s {
	case "online", "running":
		return model.StatusOK
	case "offline", "stopped":
		return model.StatusOffline
	case "warning":
		return model.StatusOK // severity carried by health verdict
	}
	return model.StatusUnknown
}

func hostDevice(integration string, h resource, det *resource) model.Device {
	d := model.Device{
		ID:           "pulse:" + h.ID,
		Aliases:      h.Canonical.Aliases,
		Name:         firstNonEmpty(h.Name, h.Canonical.DisplayName, h.Canonical.Hostname, h.ID),
		Kind:         model.KindServer,
		Icon:         "server",
		SourceStatus: srcStatus(h.Status),
		LastSeen:     h.LastSeen,
		Hostnames:    h.Identity.Hostnames,
		IPs:          h.Identity.IPAddresses,
		MachineID:    h.Identity.MachineID,
	}
	d.SourceSeverity, d.Reasons = verdictStatus(h.Health, h.Status)
	d.Reasons = incidentText(d.Reasons, h.IncidentSummary)
	// Staleness follows the slowest source Pulse expects updates from: a
	// TrueNAS or PBS poll every 60 s is not late at 61 s.
	d.ExpectedInterval = 0
	for name, ss := range h.SourceStatus {
		d.Sources = append(d.Sources, model.SourceRef{Integration: integration, Type: "pulse", Detail: name, LastSeen: ss.LastSeen})
		if iv := sourceInterval(name, ss.ExpectedUpdateIntervalSeconds); iv > d.ExpectedInterval {
			d.ExpectedInterval = iv
		}
	}
	if d.ExpectedInterval <= 0 {
		d.ExpectedInterval = 30
	}
	sort.Slice(d.Sources, func(i, j int) bool { return d.Sources[i].Detail < d.Sources[j].Detail })
	if len(d.Sources) == 0 {
		d.Sources = []model.SourceRef{{Integration: integration, Type: "pulse", LastSeen: h.LastSeen}}
	}
	if contains(h.Sources, "truenas") {
		d.Kind = model.KindStorage
		d.Icon = "storage"
		d.Subtitle = "TrueNAS"
	}
	if h.Metrics != nil {
		if m := h.Metrics.CPU; m != nil {
			d.CPU = firstPtr(m.Percent, m.Value)
		}
		if m := h.Metrics.Memory; m != nil && m.Total != nil && *m.Total > 0 && m.Used != nil {
			d.Memory = model.NewUsage(*m.Used, *m.Total)
		}
	}
	if h.Uptime != nil {
		d.UptimeS = *h.Uptime
	}

	src := h
	if det != nil {
		src = *det
		if src.Proxmox == nil {
			src.Proxmox = h.Proxmox
		}
	}
	if p := src.Proxmox; p != nil {
		if p.PVEVersion != "" {
			d.Subtitle = "Proxmox VE " + pveVersion(p.PVEVersion)
		}
		if p.CPUInfo != nil {
			d.Facts = append(d.Facts, model.Fact{Label: "CPU", Value: strings.TrimSpace(p.CPUInfo.Model)})
			if p.CPUInfo.Sockets > 0 {
				d.Facts = append(d.Facts, model.Fact{Label: "Sockets", Value: fmt.Sprint(p.CPUInfo.Sockets)})
			}
		}
		if p.ClusterName != "" {
			d.Facts = append(d.Facts, model.Fact{Label: "Cluster", Value: p.ClusterName})
		}
	}
	if ag := src.Agent; ag != nil {
		if ag.IntervalSecond > 0 {
			d.ExpectedInterval = ag.IntervalSecond
		}
		d.CPUCount = ag.CPUCount
		if d.Subtitle == "" && ag.OSName != "" {
			d.Subtitle = strings.TrimSpace(ag.OSName + " " + ag.OSVersion)
		}
		if ag.Memory != nil && ag.Memory.Total > 0 {
			// Pulse's "used" excludes reclaimable page cache already.
			d.Memory = model.NewUsage(ag.Memory.Used, ag.Memory.Total)
			if ag.Memory.SwapTotal > 0 {
				d.Swap = model.NewUsage(ag.Memory.SwapUsed, ag.Memory.SwapTotal)
			}
		}
		if ag.UptimeSeconds != nil {
			d.UptimeS = *ag.UptimeSeconds
		}
		d.Facts = append(d.Facts,
			model.Fact{Label: "OS", Value: strings.TrimSpace(ag.OSName + " " + ag.OSVersion)},
			model.Fact{Label: "Kernel", Value: ag.KernelVersion},
			model.Fact{Label: "Architecture", Value: ag.Architecture},
			model.Fact{Label: "Pulse agent", Value: ag.AgentVersion},
		)
		if pu := ag.PackageUpdates; pu != nil && pu.Supported {
			v := "up to date"
			if pu.PendingCount > 0 {
				v = fmt.Sprintf("%d pending", pu.PendingCount)
			}
			if pu.RebootRequired {
				v += " · reboot required"
			}
			d.Facts = append(d.Facts, model.Fact{Label: "Updates", Value: v})
		}
		if ag.Sensors != nil {
			applySensors(&d, ag.Sensors)
		}
	} else if h.Temperature != nil {
		v := *h.Temperature
		d.Temps = append(d.Temps, model.Sensor{ID: "pulse/temperature", Label: "CPU", Role: model.RoleCPU, Value: &v, Unit: "C", Source: "pulse", Valid: thermal.Valid(model.RoleCPU, &v), Group: "CPU"})
	}
	if ips := hostIPs(h.Identity.IPAddresses); len(ips) > 0 {
		d.Facts = append(d.Facts, model.Fact{Label: "Addresses", Value: strings.Join(ips, ", ")})
	}
	if h.Identity.MachineID != "" {
		d.Facts = append(d.Facts, model.Fact{Label: "Machine ID", Value: h.Identity.MachineID})
	}
	d.Facts = compactFacts(d.Facts)
	if d.Subtitle == "" {
		d.Subtitle = "Linux host"
	}
	return d
}

var reGPUCustom = regexp.MustCompile(`^gpu_([0-9a-z]+)_(busy|temp|hotspot|vram_used|vram_total|power)$`)

func applySensors(d *model.Device, s *sensors) {
	// Temperatures: native lm-sensors inventory (keeps sockets apart) with the
	// legacy map as fallback for agents without it.
	gpuTemps := map[string]*model.GPU{}
	if len(s.Native) > 0 {
		for _, n := range s.Native {
			if n.Kind != "temperature" {
				continue
			}
			c := thermal.ClassifyNative(n.Chip, n.Label)
			valid := n.Status != "invalid" && thermal.Valid(c.Role, n.Value)
			sen := model.Sensor{ID: "lm/" + n.ID, Label: c.Label, Role: c.Role, Value: n.Value, Unit: "C", Source: "lm-sensors", Valid: valid, Hidden: c.Hidden, Group: c.Group}
			if c.Role == model.RoleDisk && len(s.SMART) > 0 {
				sen.Hidden = true // SMART reports the same drive; keep for diagnostics
			}
			d.Temps = append(d.Temps, sen)
			if c.Role == model.RoleGPU && valid {
				g := gpuTemps[c.Group]
				if g == nil {
					g = &model.GPU{ID: "lm/" + n.Chip, Name: gpuName(n.Chip)}
					gpuTemps[c.Group] = g
				}
				switch c.Label {
				case "GPU":
					g.Temperature = n.Value
				case "GPU hotspot":
					g.Hotspot = n.Value
				}
			}
		}
	} else {
		keys := sortedKeys(s.TemperatureCelsius)
		for _, k := range keys {
			v := s.TemperatureCelsius[k]
			c := thermal.ClassifyLegacyKey(k)
			d.Temps = append(d.Temps, model.Sensor{ID: "pulse/" + k, Label: c.Label, Role: c.Role, Value: &v, Unit: "C", Source: "pulse", Valid: thermal.Valid(c.Role, &v), Hidden: c.Hidden, Group: c.Group})
		}
	}
	for _, k := range sortedKeys(s.FanRPM) {
		v := s.FanRPM[k]
		d.Fans = append(d.Fans, model.Sensor{ID: "fan/" + k, Label: k, Role: model.RoleChassis, Value: &v, Unit: "RPM", Source: "lm-sensors", Valid: v >= 0})
	}
	for _, n := range s.Native {
		if n.Kind == "fan" {
			d.Fans = append(d.Fans, model.Sensor{ID: "lm/" + n.ID, Label: n.Label, Role: model.RoleChassis, Value: n.Value, Unit: "RPM", Source: "lm-sensors", Valid: n.Value != nil && n.Status != "invalid"})
		}
	}
	if len(d.Fans) > 0 {
		d.Fans = dedupeFans(d.Fans)
	}
	for _, k := range sortedKeys(s.PowerWatts) {
		v := s.PowerWatts[k]
		label := map[string]string{"cpu_package": "CPU package", "dram": "Memory"}[k]
		if label == "" {
			label = k
		}
		d.Power = append(d.Power, model.Sensor{ID: "power/" + k, Label: label, Role: model.RoleOther, Value: &v, Unit: "W", Source: "rapl", Valid: v >= 0})
	}

	// GPUs: direct telemetry (nvidia-smi) first, then lm-sensors GPUs,
	// enriched by RackLume's optional sysfs custom metrics (deploy/agent).
	for _, g := range s.GPU {
		gg := model.GPU{ID: "gpu/" + firstNonEmpty(g.ID, g.Name), Name: firstNonEmpty(g.Name, "GPU"), Temperature: g.TemperatureCelsius, Utilization: g.UtilizationPercent}
		if g.MemoryTotalBytes != nil && *g.MemoryTotalBytes > 0 && g.MemoryUsedBytes != nil {
			gg.Memory = model.NewUsage(*g.MemoryUsedBytes, *g.MemoryTotalBytes)
		}
		d.GPUs = append(d.GPUs, gg)
		if g.TemperatureCelsius != nil {
			d.Temps = append(d.Temps, model.Sensor{ID: "gpu/" + firstNonEmpty(g.ID, g.Name), Label: gg.Name, Role: model.RoleGPU, Value: g.TemperatureCelsius, Unit: "C", Source: "nvidia-smi", Valid: thermal.Valid(model.RoleGPU, g.TemperatureCelsius), Group: "GPU " + gg.ID})
		}
	}
	custom := map[string]*model.GPU{}
	for _, m := range s.Custom {
		if mm := reGPUCustom.FindStringSubmatch(m.ID); mm != nil && !m.Stale && m.Value != nil {
			g := custom[mm[1]]
			if g == nil {
				g = &model.GPU{ID: "gpu/" + mm[1], Name: firstNonEmpty(m.Subgroup, "GPU "+mm[1])}
				custom[mm[1]] = g
			}
			v := *m.Value
			switch mm[2] {
			case "busy":
				g.Utilization = &v
			case "temp":
				g.Temperature = &v
			case "hotspot":
				g.Hotspot = &v
			case "power":
				g.PowerW = &v
			case "vram_used":
				if g.Memory == nil {
					g.Memory = &model.Usage{}
				}
				g.Memory.Used = v
			case "vram_total":
				if g.Memory == nil {
					g.Memory = &model.Usage{}
				}
				g.Memory.Total = v
			}
			continue
		}
		// Other custom metrics are shown in detail as-is.
		if m.Value != nil {
			v := *m.Value
			d.Other = append(d.Other, model.Sensor{ID: "custom/" + m.ID, Label: firstNonEmpty(m.Name, m.ID), Role: model.RoleOther, Value: &v, Unit: m.Unit, Source: "custom", Valid: !m.Stale && m.Status != "error", Group: m.Group})
		}
	}
	for addr, g := range custom {
		if g.Memory != nil {
			g.Memory = model.NewUsage(g.Memory.Used, g.Memory.Total)
		}
		if lm := gpuTemps["GPU "+addr]; lm != nil {
			if g.Temperature == nil {
				g.Temperature = lm.Temperature
			}
			if g.Hotspot == nil {
				g.Hotspot = lm.Hotspot
			}
			delete(gpuTemps, "GPU "+addr)
		}
		if g.Temperature != nil && !hasGPUTemp(d, addr) {
			d.Temps = append(d.Temps, model.Sensor{ID: "gpu/" + addr, Label: g.Name, Role: model.RoleGPU, Value: g.Temperature, Unit: "C", Source: "sysfs", Valid: thermal.Valid(model.RoleGPU, g.Temperature), Group: "GPU " + addr})
		}
		d.GPUs = append(d.GPUs, *g)
	}
	for _, g := range gpuTemps {
		d.GPUs = append(d.GPUs, *g)
	}
	sort.SliceStable(d.GPUs, func(i, j int) bool { return d.GPUs[i].ID < d.GPUs[j].ID })

	// SMART: one disk per physical drive; optical drives and unreadable
	// temperatures are shown as unavailable, never 0 °C.
	for _, sd := range s.SMART {
		if strings.HasPrefix(sd.Device, "sr") || strings.Contains(strings.ToUpper(sd.Model), "DVD") {
			continue
		}
		dk := model.Disk{ID: "disk/" + firstNonEmpty(sd.Serial, sd.Device), Device: sd.Device, Model: sd.Model, Serial: sd.Serial, Type: sd.Type, SizeBytes: float64(sd.SizeBytes), Health: sd.Health, Pool: sd.Pool, Status: model.StatusOK}
		if sd.Temperature > 0 && !sd.Standby {
			t := float64(sd.Temperature)
			dk.Temperature = &t
			d.Temps = append(d.Temps, model.Sensor{ID: "smart/" + firstNonEmpty(sd.Serial, sd.Device), Label: diskLabel(sd), Role: model.RoleDisk, Value: &t, Unit: "C", Source: "smartctl", Valid: thermal.Valid(model.RoleDisk, &t), Group: "Disk " + sd.Device})
		}
		switch strings.ToUpper(sd.Health) {
		case "FAILED":
			dk.Status = model.StatusCritical
			dk.Notes = append(dk.Notes, "SMART overall health FAILED")
		case "UNKNOWN", "":
			dk.Status = model.StatusUnknown
			dk.Notes = append(dk.Notes, "SMART health unavailable (not proof of health)")
		}
		if sd.Standby {
			dk.Notes = append(dk.Notes, "In standby; not woken for readings")
		}
		d.Disks = append(d.Disks, dk)
	}
}

func hasGPUTemp(d *model.Device, addr string) bool {
	for _, t := range d.Temps {
		if t.Role == model.RoleGPU && strings.HasSuffix(t.Group, addr) && !t.Hidden {
			return true
		}
	}
	return false
}

func gpuName(chip string) string {
	base := chip
	if i := strings.Index(chip, "-"); i > 0 {
		base = chip[:i]
	}
	switch base {
	case "amdgpu", "radeon":
		return "AMD GPU"
	case "nouveau":
		return "NVIDIA GPU"
	case "i915", "xe":
		return "Intel GPU"
	}
	return "GPU"
}

func diskLabel(sd smartDisk) string {
	m := strings.TrimSpace(sd.Model)
	if m == "" {
		return sd.Device
	}
	return sd.Device + " · " + m
}

func dedupeFans(in []model.Sensor) []model.Sensor {
	// Prefer native entries; drop legacy entries with identical values+labels.
	seen := map[string]bool{}
	var out []model.Sensor
	for i := len(in) - 1; i >= 0; i-- {
		f := in[i]
		k := strings.ToLower(f.Label)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append([]model.Sensor{f}, out...)
	}
	return out
}

func mergeDiskRisk(d *model.Device, pd resource) {
	p := pd.PhysicalDisk
	id := "disk/" + firstNonEmpty(p.Serial, p.DevPath)
	idx := -1
	for i, dk := range d.Disks {
		if dk.ID == id || (dk.Device != "" && strings.TrimPrefix(dk.Device, "/dev/") == strings.TrimPrefix(p.DevPath, "/dev/")) {
			idx = i
			break
		}
	}
	if idx < 0 {
		dk := model.Disk{ID: id, Device: p.DevPath, Model: p.Model, Serial: p.Serial, Type: p.DiskType, SizeBytes: p.SizeBytes, Health: p.Health, Status: model.StatusOK}
		if thermal.Valid(model.RoleDisk, p.Temperature) {
			dk.Temperature = p.Temperature
		}
		d.Disks = append(d.Disks, dk)
		idx = len(d.Disks) - 1
	}
	dk := &d.Disks[idx]
	if dk.SizeBytes == 0 {
		dk.SizeBytes = p.SizeBytes
	}
	st, _ := verdictStatus(pd.Health, pd.Status)
	if p.Risk != nil {
		for _, r := range p.Risk.Reasons {
			if r.Severity == "monitor" || r.Severity == "info" {
				dk.Notes = append(dk.Notes, r.Summary)
				continue
			}
			dk.Notes = append(dk.Notes, r.Summary)
			sev := model.SevWarning
			if r.Severity == "critical" {
				sev = model.SevCritical
				st = model.Worst(st, model.StatusCritical)
			} else {
				st = model.Worst(st, model.StatusWarning)
			}
			d.Reasons = append(d.Reasons, model.Reason{Code: "disk_" + r.Code, Severity: sev, Text: fmt.Sprintf("%s (%s): %s", strings.TrimPrefix(p.DevPath, "/dev/"), p.Model, r.Summary)})
		}
	}
	if st != model.StatusStale && st != model.StatusOffline {
		dk.Status = model.Worst(dk.Status, st)
	}
	if dk.Status == model.StatusWarning || dk.Status == model.StatusCritical {
		d.SourceSeverity = model.Worst(d.SourceSeverity, dk.Status)
	}
}

func storageVolume(s resource) model.Volume {
	v := model.Volume{ID: "storage/" + s.ID, Name: s.Name, Kind: s.Storage.Type, Status: model.StatusOK}
	if s.Metrics != nil && s.Metrics.Disk != nil && s.Metrics.Disk.Total != nil && *s.Metrics.Disk.Total > 0 && s.Metrics.Disk.Used != nil {
		v.Usage = model.NewUsage(*s.Metrics.Disk.Used, *s.Metrics.Disk.Total)
	}
	if !s.Storage.Active {
		v.Status = model.StatusWarning
		v.Notes = append(v.Notes, "Storage is not active")
	}
	if z := s.Storage.ZFSPool; z != nil {
		v.Kind = "zfs"
		v.Health = z.State
		if z.Scan != "" && z.Scan != "none" {
			v.Notes = append(v.Notes, "Last scan: "+z.Scan)
		}
		if n := z.ReadErrors + z.WriteErrors + z.ChecksumErrors; n > 0 {
			v.Notes = append(v.Notes, fmt.Sprintf("%d read/write/checksum errors", n))
		}
	}
	if s.Storage.Risk != nil {
		switch s.Storage.Risk.Level {
		case "critical":
			v.Status = model.StatusCritical
		case "warning":
			v.Status = model.Worst(v.Status, model.StatusWarning)
		}
		for _, r := range s.Storage.Risk.Reasons {
			if r.Severity == "critical" || r.Severity == "warning" {
				v.Notes = append(v.Notes, r.Summary)
			}
		}
	}
	return v
}

func cephVolume(s resource) (model.Volume, []model.Reason) {
	v := model.Volume{ID: "ceph/" + s.ID, Name: s.Name, Kind: "ceph", Status: model.StatusOK, Shared: true}
	st, rs := verdictStatus(s.Health, s.Status)
	rs = incidentText(rs, s.IncidentSummary)
	if st == model.StatusWarning || st == model.StatusCritical {
		v.Status = st
	}
	if s.Metrics != nil && s.Metrics.Disk != nil && s.Metrics.Disk.Total != nil && *s.Metrics.Disk.Total > 0 && s.Metrics.Disk.Used != nil {
		v.Usage = model.NewUsage(*s.Metrics.Disk.Used, *s.Metrics.Disk.Total)
	}
	var ceph struct {
		Health       string `json:"health"`
		HealthStatus string `json:"healthStatus"`
		NumOsds      int    `json:"numOsds"`
		NumOsdsUp    int    `json:"numOsdsUp"`
	}
	if len(s.Ceph) > 0 {
		_ = jsonUnmarshal(s.Ceph, &ceph)
		v.Health = firstNonEmpty(ceph.HealthStatus, ceph.Health)
		if ceph.NumOsds > 0 {
			v.Notes = append(v.Notes, fmt.Sprintf("OSDs up %d/%d", ceph.NumOsdsUp, ceph.NumOsds))
		}
	}
	for i := range rs {
		rs[i].Text = "Ceph: " + rs[i].Text
	}
	return v, rs
}

// hostVolumes builds the deduplicated volume list for one host: ZFS pools
// once per pool, Proxmox directory storages merged with the agent mount that
// backs them, and remaining agent filesystems.
func hostVolumes(stores []resource, det *resource) []model.Volume {
	var out []model.Volume
	type mount struct {
		mp           string
		used, total  float64
		fs, device   string
		covered      bool
		coveredNames []string
	}
	var mounts []*mount
	if det != nil && det.Agent != nil {
		for _, dk := range det.Agent.Disks {
			if dk.Total <= 0 || skipMount(dk.Mountpoint, dk.Filesystem) {
				continue
			}
			mounts = append(mounts, &mount{mp: dk.Mountpoint, used: dk.Used, total: dk.Total, fs: dk.Filesystem, device: dk.Device})
		}
	}
	backing := func(path string) *mount {
		var best *mount
		for _, m := range mounts {
			if path == m.mp || strings.HasPrefix(path, strings.TrimRight(m.mp, "/")+"/") || m.mp == "/" {
				if best == nil || len(m.mp) > len(best.mp) {
					best = m
				}
			}
		}
		return best
	}
	pools := map[string]bool{}
	sort.Slice(stores, func(i, j int) bool { return stores[i].Name < stores[j].Name })
	for _, s := range stores {
		v := storageVolume(s)
		if s.Storage.ZFSPool != nil {
			if pools[s.Storage.ZFSPool.Name] {
				continue
			}
			pools[s.Storage.ZFSPool.Name] = true
			v.Name = s.Storage.ZFSPool.Name
			out = append(out, v)
			continue
		}
		if s.Storage.Type == "dir" && s.Storage.Path != "" {
			if m := backing(s.Storage.Path); m != nil {
				if m.covered {
					m.coveredNames = append(m.coveredNames, s.Name)
					continue
				}
				m.covered = true
				if m.mp != "/" {
					v.Notes = append(v.Notes, "Mounted at "+m.mp)
				} else {
					v.Notes = append(v.Notes, "On the root filesystem")
				}
			}
		}
		out = append(out, v)
	}
	for _, m := range mounts {
		if m.covered {
			continue
		}
		name := m.mp
		if m.mp == "/" {
			name = "System (/)"
		}
		out = append(out, model.Volume{ID: "fs/" + m.mp, Name: name, Kind: "fs", Usage: model.NewUsage(m.used, m.total), Status: model.StatusOK})
	}
	return out
}

func skipMount(mp, fs string) bool {
	switch fs {
	case "overlay", "tmpfs", "squashfs", "devtmpfs", "nsfs", "fuse.lxcfs":
		return true
	}
	for _, p := range []string{"/boot", "/snap/", "/var/lib/docker/", "/run/", "/dev/", "/proc/", "/sys/"} {
		if mp == p || strings.HasPrefix(mp, p) {
			return true
		}
	}
	return false
}

func sortVolumes(v []model.Volume) {
	rank := func(x model.Volume) int {
		switch x.Kind {
		case "zfs":
			return 0
		case "ceph":
			return 1
		}
		return 2
	}
	sort.SliceStable(v, func(i, j int) bool {
		if v[i].Status.Rank() != v[j].Status.Rank() {
			return v[i].Status.Rank() > v[j].Status.Rank()
		}
		if rank(v[i]) != rank(v[j]) {
			return rank(v[i]) < rank(v[j])
		}
		ti, tj := 0.0, 0.0
		if v[i].Usage != nil {
			ti = v[i].Usage.Total
		}
		if v[j].Usage != nil {
			tj = v[j].Usage.Total
		}
		return ti > tj
	})
}

func pbsDevice(integration string, h resource) model.Device {
	d := model.Device{
		ID:               "pulse:" + h.ID,
		Aliases:          h.Canonical.Aliases,
		Name:             firstNonEmpty(h.Name, h.ID),
		Kind:             model.KindStorage,
		Icon:             "backup",
		Subtitle:         "Proxmox Backup Server",
		SourceStatus:     srcStatus(h.Status),
		LastSeen:         h.LastSeen,
		ExpectedInterval: 60,
		Sources:          []model.SourceRef{{Integration: integration, Type: "pulse", Detail: "pbs", LastSeen: h.LastSeen}},
		Hostnames:        h.Identity.Hostnames,
		IPs:              h.Identity.IPAddresses,
	}
	d.SourceSeverity, d.Reasons = verdictStatus(h.Health, h.Status)
	if h.Metrics != nil {
		if m := h.Metrics.CPU; m != nil {
			d.CPU = firstPtr(m.Percent, m.Value)
		}
		if m := h.Metrics.Memory; m != nil && m.Total != nil && *m.Total > 0 && m.Used != nil {
			d.Memory = model.NewUsage(*m.Used, *m.Total)
		}
	}
	if p := h.PBS; p != nil {
		if p.Version != "" {
			d.Subtitle = "Proxmox Backup Server " + p.Version
		}
		if p.UptimeSeconds != nil {
			d.UptimeS = *p.UptimeSeconds
		}
		for _, ds := range p.Datastores {
			v := model.Volume{ID: "pbs/" + ds.Name, Name: ds.Name, Kind: "pbs", Status: model.StatusOK}
			if ds.Total > 0 {
				v.Usage = model.NewUsage(ds.Used, ds.Total)
			}
			if ds.Error != "" {
				v.Status = model.StatusWarning
				v.Notes = append(v.Notes, ds.Error)
			}
			d.Volumes = append(d.Volumes, v)
		}
		if p.PostureSummary != "" {
			d.Facts = append(d.Facts, model.Fact{Label: "Backup posture", Value: p.PostureSummary})
		}
	}
	return d
}

func pveVersion(s string) string {
	// "pve-manager/9.2.2/b998..." -> "9.2.2"
	parts := strings.Split(s, "/")
	if len(parts) >= 2 {
		return parts[1]
	}
	return s
}

func compactFacts(in []model.Fact) []model.Fact {
	var out []model.Fact
	seen := map[string]bool{}
	for _, f := range in {
		if strings.TrimSpace(f.Value) == "" || seen[f.Label] {
			continue
		}
		seen[f.Label] = true
		out = append(out, f)
	}
	return out
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func firstPtr(p ...*float64) *float64 {
	for _, x := range p {
		if x != nil {
			v := *x
			return &v
		}
	}
	return nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func sevOf(s model.Status) model.Severity {
	if s == model.StatusCritical {
		return model.SevCritical
	}
	return model.SevWarning
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// withIncidents replaces generic reason text with the platform's own
// explanation (e.g. "1 uncorrectable errors reported for sdi (ZDHASSQH)").
func withIncidents(rs []model.Reason, h resource) []model.Reason {
	if len(h.Incidents) == 0 {
		return rs
	}
	byCode := map[string][]string{}
	for _, in := range h.Incidents {
		if in.Summary != "" && (in.Severity == "critical" || in.Severity == "warning") {
			byCode["pulse_"+in.Code] = append(byCode["pulse_"+in.Code], in.Summary)
		}
	}
	for i := range rs {
		if t := byCode[rs[i].Code]; len(t) > 0 {
			rs[i].Text = strings.Join(t, "; ")
		}
	}
	return rs
}

func guestOf(g resource) model.Guest {
	gu := model.Guest{ID: g.ID, Name: g.Name, Status: "stopped"}
	switch g.Type {
	case "vm":
		gu.Type = "vm"
	case "system-container":
		gu.Type = "ct"
	default:
		gu.Type = "app"
		if contains(g.Sources, "docker") || contains(g.Sources, "agent") {
			gu.Type = "docker"
		}
	}
	switch g.Status {
	case "online", "running":
		gu.Status = "running"
	case "warning":
		gu.Status = "unhealthy"
	case "paused":
		gu.Status = "paused"
	}
	if g.Health != nil && g.Health.Verdict == "attention" && gu.Status == "running" {
		gu.Status = "attention"
	}
	if dk := g.Docker; dk != nil {
		up := 0.0
		if dk.UptimeSeconds != nil {
			up = *dk.UptimeSeconds
		}
		switch {
		case dk.ContainerState == "restarting" || (dk.RestartCount >= 5 && up < 600 && dk.ContainerState == "running"):
			gu.Status = "unhealthy"
			gu.Detail = fmt.Sprintf("restarting (%d×)", dk.RestartCount)
		case dk.Health == "unhealthy":
			gu.Status = "unhealthy"
			gu.Detail = "health check failing"
		case dk.OOMKilled:
			gu.Detail = "killed: out of memory"
		case dk.ContainerState == "exited" && dk.ExitCode != nil && *dk.ExitCode != 0:
			gu.Detail = fmt.Sprintf("exited with code %d", *dk.ExitCode)
		case dk.ContainerState == "paused":
			gu.Status = "paused"
		}
	}
	if m := g.Metrics; m != nil && gu.Status != "stopped" {
		if m.CPU != nil {
			gu.CPU = firstPtr(m.CPU.Percent, m.CPU.Value)
		}
		if m.Memory != nil {
			gu.Mem = m.Memory.Percent
			if m.Memory.Used != nil {
				gu.MemUsed = *m.Memory.Used
			}
		}
	}
	return gu
}

// sortGuests orders running guests by load (CPU, then memory), then the rest
// by name, and caps the list so payloads stay small.
func sortGuests(gs []model.Guest) {
	rank := func(g model.Guest) int {
		switch g.Status {
		case "unhealthy", "attention":
			return 0
		case "running":
			return 1
		case "paused":
			return 2
		}
		return 3
	}
	val := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	sort.SliceStable(gs, func(i, j int) bool {
		ri, rj := rank(gs[i]), rank(gs[j])
		if ri != rj {
			return ri < rj
		}
		if ri <= 1 {
			if a, b := val(gs[i].CPU), val(gs[j].CPU); a != b {
				return a > b
			}
			if a, b := val(gs[i].Mem), val(gs[j].Mem); a != b {
				return a > b
			}
		}
		return strings.ToLower(gs[i].Name) < strings.ToLower(gs[j].Name)
	})
}

// foldVirtualPBS moves a Proxmox Backup Server that runs as a VM/container
// into the tile of the machine hosting it: it is not a physical device. The
// PBS datastores become volumes there and its problems become reasons.
func foldVirtualPBS(out []model.Device, guests []resource, hostByID map[string]int) []model.Device {
	var keep []model.Device
	for _, d := range out {
		if d.Icon != "backup" {
			keep = append(keep, d)
			continue
		}
		names := map[string]bool{strings.ToLower(d.Name): true}
		for _, h := range d.Hostnames {
			names[strings.ToLower(h)] = true
		}
		host := -1
		for _, g := range guests {
			if g.Type != "vm" && g.Type != "system-container" {
				continue
			}
			if names[strings.ToLower(g.Name)] {
				if i, ok := hostByID[g.ParentID]; ok {
					host = i
				}
			}
		}
		if host < 0 {
			keep = append(keep, d) // physical PBS (or host unknown): its own tile
			continue
		}
		t := &out[host]
		for _, v := range d.Volumes {
			v.Kind = "pbs"
			v.Name = "Backups · " + v.Name
			t.Volumes = append(t.Volumes, v)
		}
		for _, r := range d.Reasons {
			r.Text = "Backup server: " + r.Text
			t.Reasons = append(t.Reasons, r)
		}
		t.SourceSeverity = model.Worst(t.SourceSeverity, d.SourceSeverity)
		if d.SourceStatus == model.StatusOffline {
			t.SourceSeverity = model.Worst(t.SourceSeverity, model.StatusWarning)
			t.Reasons = append(t.Reasons, model.Reason{Code: "pbs_offline", Severity: model.SevWarning, Text: "Backup server " + d.Name + " is offline"})
		}
		t.Facts = append(t.Facts, model.Fact{Label: "Backup server", Value: strings.TrimSpace(d.Name + " · " + d.Subtitle + " (VM)")})
		t.Aliases = append(t.Aliases, d.ID)
		t.Sources = append(t.Sources, d.Sources...)
	}
	// Indices shifted: callers rebuild hostByID.
	for k := range hostByID {
		delete(hostByID, k)
	}
	return keep
}

// hostIPs keeps the addresses a person would recognise: IPv4 first, no
// link-local, no container bridge networks, at most four.
func hostIPs(in []string) []string {
	var v4, v6 []string
	for _, ip := range in {
		switch {
		case strings.HasPrefix(ip, "fe80:"), strings.HasPrefix(ip, "127."), ip == "::1":
		case strings.Contains(ip, ":"):
			v6 = append(v6, ip)
		case strings.HasPrefix(ip, "172.") && dockerish(ip), strings.HasPrefix(ip, "10.10."), strings.HasSuffix(ip, ".1") && len(in) > 8:
			// docker/compose bridge gateways on busy container hosts
		default:
			v4 = append(v4, ip)
		}
	}
	out := append(v4, v6...)
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func dockerish(ip string) bool {
	var a, b int
	if _, err := fmt.Sscanf(ip, "%d.%d.", &a, &b); err != nil {
		return false
	}
	return a == 172 && b >= 16 && b <= 31
}

// markVirtualHosts recognises agents that run inside a VM or LXC container
// of another monitored host (matched by hostname or IP). Their hardware
// readings — CPU package temperature, the host's physical disks — belong to
// the host and are already shown there, so they are removed here instead of
// being shown twice as if they were a second machine.
func markVirtualHosts(out []model.Device, guests []resource, hostByID map[string]int) {
	type where struct{ host, kind string }
	byName := map[string]where{}
	byIP := map[string]where{}
	for _, g := range guests {
		if g.Type != "system-container" && g.Type != "vm" {
			continue
		}
		hi, ok := hostByID[g.ParentID]
		if !ok {
			continue
		}
		w := where{host: out[hi].Name, kind: map[bool]string{true: "LXC container", false: "VM"}[g.Type == "system-container"]}
		for _, n := range append([]string{g.Name, g.Canonical.Hostname}, g.Identity.Hostnames...) {
			if n != "" {
				byName[strings.ToLower(n)] = w
			}
		}
		for _, ip := range g.Identity.IPAddresses {
			if !strings.HasPrefix(ip, "fe80:") && !strings.HasPrefix(ip, "127.") {
				byIP[ip] = w
			}
		}
	}
	for i := range out {
		d := &out[i]
		if d.Icon == "backup" || d.Guests != nil && d.Guests.Total > 0 {
			continue // a hypervisor is never its own guest
		}
		w, ok := byName[strings.ToLower(d.Name)]
		if !ok {
			for _, h := range d.Hostnames {
				if w, ok = byName[strings.ToLower(h)]; ok {
					break
				}
			}
		}
		if !ok {
			for _, ip := range d.IPs {
				if w, ok = byIP[ip]; ok {
					break
				}
			}
		}
		if !ok || w.host == d.Name {
			continue
		}
		var keep []model.Sensor
		for _, t := range d.Temps {
			if w.kind == "VM" && t.Role != model.RoleCPU {
				keep = append(keep, t) // a VM can have its own virtual sensors
			}
		}
		d.Temps, d.Primary, d.Disks = keep, "", nil
		d.Icon = map[bool]string{true: "container", false: "vm"}[w.kind == "LXC container"]
		if d.Apps != nil && d.Apps.Total > 0 {
			d.Icon = "container"
		}
		d.Subtitle = strings.TrimSpace(d.Subtitle + " · " + w.kind + " on " + w.host)
		d.Facts = append([]model.Fact{{Label: "Runs on", Value: w.kind + " on " + w.host}}, d.Facts...)
	}
}

// containerReasons turns failing Docker health checks and crash loops into a
// warning on the host. Stopped containers are not a problem by themselves
// (they are often stopped on purpose) and only show in the list.
func containerReasons(d *model.Device) {
	var bad []string
	for _, g := range d.GuestList {
		if (g.Type == "docker" || g.Type == "app") && g.Status == "unhealthy" {
			bad = append(bad, g.Name)
		}
	}
	if len(bad) == 0 {
		return
	}
	text := fmt.Sprintf("%d containers unhealthy: %s", len(bad), strings.Join(bad, ", "))
	if len(bad) == 1 {
		text = "Container unhealthy: " + bad[0]
	}
	if len(bad) > 4 {
		text = fmt.Sprintf("%d containers unhealthy: %s +%d more", len(bad), strings.Join(bad[:4], ", "), len(bad)-4)
	}
	d.Reasons = append(d.Reasons, model.Reason{Code: "containers_unhealthy", Severity: model.SevWarning, Text: text})
	d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
}

// sourceInterval is how often Pulse refreshes one source of a resource. Pulse
// reports it for agents; its API pollers (TrueNAS, PBS, PMG) run once a
// minute and do not say so.
func sourceInterval(name string, reported int) int {
	if reported > 0 {
		return reported
	}
	switch name {
	case "truenas", "pbs", "pmg":
		return 60
	}
	return 30
}
