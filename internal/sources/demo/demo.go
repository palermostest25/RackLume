// SPDX-License-Identifier: MIT

// Package demo produces a clearly labelled simulated rack so the wallboard
// looks complete on first run. Demo devices carry Demo=true and IDs prefixed
// "demo:"; the engine never shows them alongside real devices.
package demo

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
)

// Source is the demo generator.
type Source struct {
	start time.Time

	mu      sync.Mutex
	on      bool
	mode    string
	changed time.Time
	until   time.Time // end of a timed run
	rule    sources.CoolerRule
}

// New returns a demo source.
func New() *Source {
	now := time.Now()
	return &Source{start: now, on: true, mode: "auto", changed: now.Add(-95 * time.Minute),
		rule: sources.CoolerRule{OnAboveC: f(32), OffAtOrBelowC: f(30), MinOnSec: ptr(4 * 3600), AutoEnabled: ptr(true)}}
}

// Command implements sources.Controller for the simulated cooler.
func (s *Source) Command(_ context.Context, _, command string, runSec int) (model.Device, error) {
	now := time.Now()
	s.mu.Lock()
	if on := command != "off"; command != "auto" && on != s.on {
		s.on, s.changed = on, now
	}
	s.mode, s.until = command, time.Time{}
	if runSec > 0 {
		s.until = now.Add(time.Duration(runSec) * time.Second)
	}
	s.mu.Unlock()
	return s.cooler(now), nil
}

// SetRule implements sources.Controller for the simulated cooler.
func (s *Source) SetRule(_ context.Context, _ string, r sources.CoolerRule) (model.Device, error) {
	s.mu.Lock()
	n := s.rule
	if r.OnAboveC != nil {
		n.OnAboveC = r.OnAboveC
	}
	if r.OffAtOrBelowC != nil {
		n.OffAtOrBelowC = r.OffAtOrBelowC
	}
	if r.MinOnSec != nil {
		n.MinOnSec = r.MinOnSec
	}
	if r.AutoEnabled != nil {
		n.AutoEnabled = r.AutoEnabled
	}
	ok := *n.OnAboveC > *n.OffAtOrBelowC
	if ok {
		s.rule = n
	}
	s.mu.Unlock()
	if !ok {
		return model.Device{}, errors.New("the off temperature must be below the on temperature")
	}
	return s.cooler(time.Now()), nil
}

func ptr[T any](v T) *T { return &v }

const coolerPause = 4 * time.Hour

func (s *Source) cooler(now time.Time) model.Device {
	s.mu.Lock()
	if !s.until.IsZero() && now.After(s.until) {
		s.on, s.mode, s.changed, s.until = false, "auto", s.until, time.Time{}
	}
	on, mode, changed, runUntil, rule := s.on, s.mode, s.changed, s.until, s.rule
	s.mu.Unlock()
	watts, reason := 0.6, fmt.Sprintf("Off: rack air is below %g °C", *rule.OnAboveC)
	c := &model.Cooler{RemoteID: "cooler", On: &on, Mode: mode, Reachable: true, CanControl: true, TodayWh: f(1840), MonthWh: f(31200),
		TemperatureC: f(31.2), TemperatureAt: &now, OnAboveC: rule.OnAboveC, OffAtOrBelowC: rule.OffAtOrBelowC, MinOnSec: *rule.MinOnSec,
		CanTimer: true, CanConfigure: true, AutoEnabled: rule.AutoEnabled}
	if on {
		until := changed.Add(time.Duration(*rule.MinOnSec) * time.Second)
		watts, reason = 212, "On: rack air was too warm"
		if mode == "on" {
			reason = "Switched on by hand"
		}
		c.OnSince = &changed
		if !runUntil.IsZero() {
			c.RunUntil = &runUntil
		} else if until.After(now) {
			c.MinOnUntil = &until
		}
	} else if mode == "off" {
		until := changed.Add(coolerPause)
		reason, c.AutoPausedUntil = "Switched off by hand", &until
	}
	c.PowerW, c.Reason = f(watts), reason
	return model.Device{ID: "demo:cooler", Name: "rack-cooler", Kind: model.KindEnvironment, Subtitle: "Smart plug", Icon: "cooler", Demo: true,
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 10, Cooler: c,
		Power:   []model.Sensor{{ID: "pw", Label: "Cooler power", Unit: "W", Value: f(watts), Valid: true, Source: "demo"}},
		Sources: []model.SourceRef{{Integration: "demo", Type: "demo", Detail: "simulated", LastSeen: now}}}
}

func wave(t float64, base, amp, period, phase float64) float64 {
	return base + amp*math.Sin(2*math.Pi*(t/period)+phase)
}

func f(v float64) *float64 { return &v }

func sensor(id, label string, role model.SensorRole, v float64) model.Sensor {
	return model.Sensor{ID: id, Label: label, Role: role, Value: f(math.Round(v*10) / 10), Unit: "C", Source: "demo", Valid: true, Group: label}
}

// Poll implements sources.Source.
func (s *Source) Poll(_ context.Context) ([]model.Device, error) {
	now := time.Now()
	t := now.Sub(s.start).Seconds()
	gib := float64(1 << 30)
	tib := float64(1 << 40)
	src := []model.SourceRef{{Integration: "demo", Type: "demo", Detail: "simulated", LastSeen: now}}
	base := func(id, name string, kind model.Kind, sub string) model.Device {
		return model.Device{ID: "demo:" + id, Name: name, Kind: kind, Subtitle: sub, Icon: string(kind), Demo: true,
			SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 10, Sources: src}
	}

	pve := base("pve", "pve-01", model.KindServer, "Proxmox VE 9.2")
	pve.CPU = f(wave(t, 24, 8, 90, 0))
	pve.CPUCount = 32
	pve.Memory = model.NewUsage(0.62*128*gib, 128*gib)
	pve.Temps = []model.Sensor{sensor("cpu0", "CPU 0 package", model.RoleCPU, wave(t, 48, 3, 120, 0)), sensor("cpu1", "CPU 1 package", model.RoleCPU, wave(t, 46, 3, 120, 1))}
	pve.Temps[0].Group, pve.Temps[1].Group = "CPU 0", "CPU 1"
	pve.Volumes = []model.Volume{{ID: "rpool", Name: "rpool", Kind: "zfs", Health: "ONLINE", Status: model.StatusOK, Usage: model.NewUsage(0.43*1.8*tib, 1.8*tib)}}
	pve.Guests = &model.GuestCount{Running: 18, Total: 22}
	pve.UptimeS = 86400 * 41

	nas := base("nas", "nas-01", model.KindStorage, "TrueNAS SCALE 25.10")
	nas.CPU = f(wave(t, 38, 10, 70, 2))
	nas.CPUCount = 16
	nas.Memory = model.NewUsage(0.74*64*gib, 64*gib)
	nas.Temps = []model.Sensor{sensor("cpu", "CPU", model.RoleCPU, wave(t, 42, 2, 100, 0)), sensor("gpu", "GPU", model.RoleGPU, wave(t, 66, 6, 60, 0))}
	nas.Temps[1].Group = "GPU 0300"
	nas.GPUs = []model.GPU{{ID: "gpu0", Name: "Radeon RX 6600", Temperature: nas.Temps[1].Value, Utilization: f(wave(t, 55, 25, 45, 0)), Memory: model.NewUsage(3.1*gib, 8*gib)}}
	nas.Volumes = []model.Volume{
		{ID: "tank", Name: "tank", Kind: "zfs", Health: "ONLINE", Status: model.StatusOK, Usage: model.NewUsage(0.67*43.6*tib, 43.6*tib)},
		{ID: "fast", Name: "fast", Kind: "zfs", Health: "ONLINE", Status: model.StatusOK, Usage: model.NewUsage(0.31*1.8*tib, 1.8*tib)},
	}
	nas.Disks = []model.Disk{
		{ID: "d1", Device: "sda", Model: "WDC WD140EDGZ", Temperature: f(38), Health: "PASSED", Status: model.StatusOK, Pool: "tank"},
		{ID: "d2", Device: "sdb", Model: "WDC WD140EDGZ", Temperature: f(39), Health: "PASSED", Status: model.StatusOK, Pool: "tank"},
	}

	dl := base("dl360", "compute-01", model.KindServer, "HPE ProLiant DL360 Gen9")
	dl.CPU = f(wave(t, 16, 5, 80, 1))
	dl.CPUCount = 40
	dl.Memory = model.NewUsage(0.38*256*gib, 256*gib)
	dl.Temps = []model.Sensor{sensor("cpu1", "CPU 1", model.RoleCPU, wave(t, 51, 2, 110, 0)), sensor("cpu2", "CPU 2", model.RoleCPU, wave(t, 49, 2, 110, 2)), sensor("inlet", "Inlet ambient", model.RoleInlet, 23.5)}
	dl.Fans = []model.Sensor{{ID: "fan1", Label: "Fan 1", Unit: "%", Value: f(23), Valid: true, Source: "demo"}, {ID: "fan2", Label: "Fan 2", Unit: "%", Value: f(23), Valid: true, Source: "demo"}}
	dl.Power = []model.Sensor{{ID: "pw", Label: "Server power", Unit: "W", Value: f(wave(t, 168, 12, 50, 0)), Valid: true, Source: "demo"}}
	dl.Volumes = []model.Volume{{ID: "data", Name: "Storage", Kind: "lvm", Status: model.StatusOK, Usage: model.NewUsage(0.29*3.6*tib, 3.6*tib)}}

	pbs := base("pbs", "backup-01", model.KindStorage, "Proxmox Backup Server 4.1")
	pbs.CPU = f(wave(t, 8, 4, 60, 0))
	pbs.Memory = model.NewUsage(0.22*16*gib, 16*gib)
	pbs.Temps = []model.Sensor{sensor("cpu", "CPU", model.RoleCPU, wave(t, 39, 2, 90, 0))}
	pbs.Volumes = []model.Volume{{ID: "store", Name: "datastore", Kind: "pbs", Status: model.StatusOK, Usage: model.NewUsage(0.46*7.2*tib, 7.2*tib)}}

	sw := base("switch", "core-switch", model.KindNetwork, "48-port managed switch")
	sw.ExpectedInterval = 60
	sw.Temps = []model.Sensor{sensor("chassis", "Chassis", model.RoleChassis, 37)}
	sw.Network = &model.Network{PortsUp: 18, PortsTotal: 48, InBps: f(wave(t, 310e6, 90e6, 40, 0)), OutBps: f(wave(t, 120e6, 40e6, 40, 1)), Uplink: "49 1 Gb/s"}
	sw.UptimeS = 86400 * 120

	pi := base("pi", "pi-01", model.KindServer, "Raspberry Pi 5 · Debian 13")
	pi.CPU = f(wave(t, 12, 6, 30, 0))
	pi.CPUCount = 4
	pi.Memory = model.NewUsage(0.32*8*gib, 8*gib)
	pi.Temps = []model.Sensor{sensor("cpu", "CPU", model.RoleCPU, wave(t, 50, 3, 50, 0))}
	pi.Volumes = []model.Volume{{ID: "root", Name: "System (/)", Kind: "fs", Status: model.StatusOK, Usage: model.NewUsage(0.41*119*gib, 119*gib)}}

	// One device with a genuine-looking warning so status styling is visible.
	gpuBox := base("ws", "render-01", model.KindServer, "Ubuntu 24.04")
	gpuBox.CPU = f(wave(t, 71, 10, 25, 0))
	gpuBox.CPUCount = 24
	gpuBox.Memory = model.NewUsage(0.81*64*gib, 64*gib)
	gpuBox.Temps = []model.Sensor{sensor("cpu", "CPU (Tctl)", model.RoleCPU, wave(t, 74, 4, 40, 0)), sensor("gpu", "GeForce RTX 4070", model.RoleGPU, wave(t, 87, 2, 30, 0))}
	gpuBox.Temps[1].Group = "GPU 0100"
	gpuBox.GPUs = []model.GPU{{ID: "g", Name: "GeForce RTX 4070", Temperature: gpuBox.Temps[1].Value, Utilization: f(wave(t, 93, 4, 20, 0)), Memory: model.NewUsage(10.4*gib, 12*gib)}}
	gpuBox.Volumes = []model.Volume{{ID: "nvme", Name: "System (/)", Kind: "fs", Status: model.StatusOK, Usage: model.NewUsage(0.58*1.8*tib, 1.8*tib)}}

	ups := base("ups", "rack-ups", model.KindUPS, "UPS · 1500 VA")
	ups.UPS = &model.UPS{StatusText: "Online", Charge: f(100), RuntimeSec: f(2520), LoadPercent: f(wave(t, 42, 3, 60, 0)), InputV: f(239), OutputV: f(239)}
	ups.Temps = []model.Sensor{sensor("t", "UPS", model.RoleUPS, 31)}

	env := base("env", "rack-sensor", model.KindEnvironment, "Rack temperature & humidity")
	env.ExpectedInterval = 60
	env.Temps = []model.Sensor{sensor("t", "Rack temperature", model.RoleAmbient, wave(t, 25.4, 0.4, 300, 0))}
	env.Other = []model.Sensor{{ID: "h", Label: "Humidity", Role: "humidity", Value: f(math.Round(wave(t, 46, 2, 400, 0))), Unit: "%", Valid: true, Source: "demo"}}

	return []model.Device{pve, nas, dl, pbs, sw, pi, gpuBox, ups, env, s.cooler(now)}, nil
}
