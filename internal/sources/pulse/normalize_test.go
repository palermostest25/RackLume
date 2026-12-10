// SPDX-License-Identifier: MIT

package pulse

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/palermostest25/RackLume/internal/model"
)

func load(t *testing.T, dir, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func fixture(t *testing.T, dir string) []model.Device {
	var hosts, storage, disks, guests listResponse
	load(t, dir, "hosts.json", &hosts)
	load(t, dir, "storage.json", &storage)
	load(t, dir, "disks.json", &disks)
	load(t, dir, "guests.json", &guests)
	details := map[string]*resource{}
	files, _ := filepath.Glob(filepath.Join(dir, "detail-*.json"))
	for _, f := range files {
		var r resource
		load(t, dir, filepath.Base(f), &r)
		details[r.ID] = &r
	}
	return Normalize("pulse1", hosts.Data, details, storage.Data, disks.Data, guests.Data)
}

func find(ds []model.Device, pred func(model.Device) bool) *model.Device {
	for i := range ds {
		if pred(ds[i]) {
			return &ds[i]
		}
	}
	return nil
}

// Real Proxmox VE 9.2 dual-socket Xeon host captured from Pulse v6.10.0
// (agent + PVE API merged), serials scrubbed.
func TestRealDualSocketPVE(t *testing.T) {
	ds := fixture(t, "testdata/pve-dual-socket")
	host := find(ds, func(d model.Device) bool { return d.Kind == model.KindServer })
	if host == nil {
		t.Fatal("no server device")
	}
	servers := 0
	for _, d := range ds {
		if d.Kind == model.KindServer {
			servers++
		}
	}
	if servers != 1 {
		t.Fatalf("agent+proxmox must resolve to one physical tile, got %d servers", servers)
	}
	if !strings.HasPrefix(host.Subtitle, "Proxmox VE 9.") {
		t.Errorf("subtitle = %q", host.Subtitle)
	}

	// Sensor de-duplication: two visible CPU package sensors, cores hidden.
	var visibleCPU []string
	hiddenCores := 0
	for _, s := range host.Temps {
		if s.Role != model.RoleCPU {
			continue
		}
		if s.Hidden {
			hiddenCores++
		} else {
			visibleCPU = append(visibleCPU, s.Label)
		}
	}
	if len(visibleCPU) != 2 || visibleCPU[0] != "CPU 0 package" || visibleCPU[1] != "CPU 1 package" {
		t.Errorf("visible CPU sensors = %v, want two sockets", visibleCPU)
	}
	if hiddenCores < 20 {
		t.Errorf("per-core sensors should be retained but hidden, got %d", hiddenCores)
	}

	// Optical drive excluded; SATA SSDs kept with temperatures.
	for _, d := range host.Disks {
		if strings.HasPrefix(d.Device, "sr") {
			t.Errorf("optical drive should not be a disk: %+v", d)
		}
	}
	if len(host.Disks) != 3 {
		t.Errorf("disks = %d, want 3", len(host.Disks))
	}
	// The Samsung SSD has reallocated sectors: surfaced as a warning reason.
	warned := false
	for _, r := range host.Reasons {
		if strings.HasPrefix(r.Code, "disk_") && r.Severity == model.SevWarning {
			warned = true
		}
	}
	if !warned || host.SourceSeverity != model.StatusWarning {
		t.Errorf("disk risk not surfaced: severity=%s reasons=%+v", host.SourceSeverity, host.Reasons)
	}

	// Storage dedupe: each agent mount appears once (merged with the PVE
	// directory storage that lives on it).
	mounts := map[string]int{}
	for _, v := range host.Volumes {
		for _, n := range v.Notes {
			if strings.HasPrefix(n, "Mounted at ") {
				mounts[n]++
			}
		}
		if v.Kind == "fs" && (v.Name == "/mnt/pve/SSD" || v.Name == "/mnt/pve/SSD2") {
			t.Errorf("agent mount %s duplicated alongside PVE storage", v.Name)
		}
	}
	for n, c := range mounts {
		if c > 1 {
			t.Errorf("%s shown %d times", n, c)
		}
	}
	if host.Guests == nil || host.Guests.Total == 0 {
		t.Error("guest count missing")
	}
	if host.Memory == nil || host.Memory.Percent == nil {
		t.Error("memory missing")
	}

	// Shared storage (NAS/PBS/ceph) lives on one separate device.
	shared := find(ds, func(d model.Device) bool { return strings.HasSuffix(d.ID, ":shared-storage") })
	if shared == nil || len(shared.Volumes) == 0 {
		t.Fatal("shared storage device missing")
	}
	for _, v := range host.Volumes {
		if v.Shared {
			t.Errorf("shared volume %s attached to host", v.Name)
		}
	}
}

func TestGPUCustomMetricsMerge(t *testing.T) {
	v := func(x float64) *float64 { return &x }
	d := model.Device{}
	applySensors(&d, &sensors{
		Native: []nativeSensor{
			{ID: "amdgpu-pci-0300/temp1", Chip: "amdgpu-pci-0300", Label: "edge", Kind: "temperature", Value: v(52), Status: "ok"},
			{ID: "amdgpu-pci-0300/temp2", Chip: "amdgpu-pci-0300", Label: "junction", Kind: "temperature", Value: v(61), Status: "ok"},
			{ID: "k10temp-pci-00c3/temp1", Chip: "k10temp-pci-00c3", Label: "Tctl", Kind: "temperature", Value: v(48), Status: "ok"},
		},
		Custom: []customMetric{
			{ID: "gpu_0300_busy", Name: "GPU busy", Group: "GPU", Subgroup: "Radeon RX 6600", Value: v(37), Status: "ok"},
			{ID: "gpu_0300_vram_used", Group: "GPU", Subgroup: "Radeon RX 6600", Value: v(2e9), Status: "ok"},
			{ID: "gpu_0300_vram_total", Group: "GPU", Subgroup: "Radeon RX 6600", Value: v(8e9), Status: "ok"},
		},
	})
	if len(d.GPUs) != 1 {
		t.Fatalf("want one GPU, got %+v", d.GPUs)
	}
	g := d.GPUs[0]
	if g.Name != "Radeon RX 6600" || g.Utilization == nil || *g.Utilization != 37 || g.Temperature == nil || *g.Temperature != 52 || g.Hotspot == nil || *g.Hotspot != 61 {
		t.Errorf("gpu = %+v", g)
	}
	if g.Memory == nil || g.Memory.Percent == nil || *g.Memory.Percent != 25 {
		t.Errorf("vram = %+v", g.Memory)
	}
	visible := 0
	for _, s := range d.Temps {
		if s.Role == model.RoleGPU && !s.Hidden {
			visible++
		}
	}
	if visible != 1 {
		t.Errorf("GPU hotspot must be separate and hidden by default; visible GPU temps = %d", visible)
	}
}

func TestNoGPUWhenAbsent(t *testing.T) {
	d := model.Device{}
	v := 50.0
	applySensors(&d, &sensors{TemperatureCelsius: map[string]float64{"cpu_package": v}})
	if len(d.GPUs) != 0 {
		t.Fatalf("GPU must only appear when detected: %+v", d.GPUs)
	}
}

func TestSmartZeroIsUnavailable(t *testing.T) {
	d := model.Device{}
	applySensors(&d, &sensors{SMART: []smartDisk{{Device: "sda", Model: "HDD", Temperature: 0, Health: "UNKNOWN"}}})
	if len(d.Disks) != 1 || d.Disks[0].Temperature != nil {
		t.Fatalf("0 °C must be treated as unavailable: %+v", d.Disks)
	}
	if d.Disks[0].Status != model.StatusUnknown {
		t.Errorf("missing SMART health must be unknown, not healthy")
	}
}
