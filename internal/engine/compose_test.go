// SPDX-License-Identifier: MIT

package engine

import (
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
)

func state() *store.State {
	return &store.State{Settings: store.Settings{OfflineAfterSec: 600}, Overrides: map[string]*store.DeviceOverride{}}
}

func host(id string, seen time.Time, temps ...model.Sensor) model.Device {
	return model.Device{ID: id, Name: id, Kind: model.KindServer, SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: seen, ExpectedInterval: 10, Temps: temps}
}

func temp(id string, role model.SensorRole, v float64) model.Sensor {
	return model.Sensor{ID: id, Label: id, Role: role, Value: &v, Unit: "C", Valid: true}
}

func status(t *testing.T, ds []model.Device, id string) model.Device {
	t.Helper()
	for _, d := range ds {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("%s not found", id)
	return model.Device{}
}

func TestHealthStates(t *testing.T) {
	now := time.Now()
	in := []model.Device{
		host("ok", now, temp("cpu", model.RoleCPU, 50)),
		host("warm", now, temp("cpu", model.RoleCPU, 88)),
		host("hot", now, temp("cpu", model.RoleCPU, 99)),
		host("stale", now.Add(-2*time.Minute), temp("cpu", model.RoleCPU, 50)),
		host("gone", now.Add(-20*time.Minute), temp("cpu", model.RoleCPU, 50)),
		host("never", time.Time{}),
	}
	vis, _, _ := Compose(in, state(), now)
	want := map[string]model.Status{"ok": model.StatusOK, "warm": model.StatusWarning, "hot": model.StatusCritical, "stale": model.StatusStale, "gone": model.StatusOffline, "never": model.StatusUnknown}
	for id, w := range want {
		if got := status(t, vis, id).Status; got != w {
			t.Errorf("%s: got %s want %s", id, got, w)
		}
	}
	// Stale data must never present as healthy even with a fine reading.
	if status(t, vis, "stale").Status == model.StatusOK {
		t.Fatal("stale masquerading as OK")
	}
}

func TestPrimaryPrefersHottestSocketAndOverride(t *testing.T) {
	now := time.Now()
	core := temp("core", model.RoleCPU, 70)
	core.Hidden = true
	d := host("h", now, temp("s0", model.RoleCPU, 60), temp("s1", model.RoleCPU, 64), core, temp("gpu", model.RoleGPU, 80))
	vis, _, _ := Compose([]model.Device{d}, state(), now)
	if vis[0].Primary != "s1" {
		t.Errorf("primary = %s, want hottest visible socket s1 (not hidden core)", vis[0].Primary)
	}
	st := state()
	st.Overrides["h"] = &store.DeviceOverride{PrimarySensor: "gpu"}
	vis, _, _ = Compose([]model.Device{d}, st, now)
	if vis[0].Primary != "gpu" {
		t.Errorf("override ignored: %s", vis[0].Primary)
	}
}

func TestMergeKeepsDistinctSensorsAndOneTile(t *testing.T) {
	now := time.Now()
	a := host("pulse:a", now, temp("cpu", model.RoleCPU, 50))
	b := model.Device{ID: "redfish:x", Name: "ilo", Kind: model.KindBMC, SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 30,
		Temps: []model.Sensor{temp("inlet", model.RoleInlet, 22), temp("cpu1", model.RoleCPU, 50)}}
	st := state()
	st.Overrides["redfish:x"] = &store.DeviceOverride{MergeInto: "pulse:a"}
	vis, _, merged := Compose([]model.Device{a, b}, st, now)
	if len(vis) != 1 || len(merged) != 1 {
		t.Fatalf("want one tile, got %d visible %d merged", len(vis), len(merged))
	}
	if len(vis[0].Temps) != 3 {
		t.Fatalf("redundant probes with equal values must stay distinct: %+v", vis[0].Temps)
	}
}

func TestStaleMergedSourceDoesNotOfflineHost(t *testing.T) {
	now := time.Now()
	a := host("pulse:a", now)
	b := host("redfish:x", now.Add(-30*time.Minute))
	st := state()
	st.Overrides["redfish:x"] = &store.DeviceOverride{MergeInto: "pulse:a"}
	vis, _, _ := Compose([]model.Device{a, b}, st, now)
	if vis[0].Status != model.StatusWarning {
		t.Fatalf("host with offline BMC should be warning, got %s", vis[0].Status)
	}
}

func TestInvalidReadingIsUnknownNotZero(t *testing.T) {
	now := time.Now()
	s := model.Sensor{ID: "x", Label: "x", Role: model.RoleCPU, Unit: "C", Valid: false}
	vis, _, _ := Compose([]model.Device{host("h", now, s)}, state(), now)
	if vis[0].Temps[0].Status != model.StatusUnknown || vis[0].Primary != "" {
		t.Fatalf("invalid sensor: %+v primary=%q", vis[0].Temps[0], vis[0].Primary)
	}
}

func TestHiddenDevice(t *testing.T) {
	now := time.Now()
	st := state()
	st.Overrides["h"] = &store.DeviceOverride{Hidden: true, Name: "Renamed"}
	vis, hid, _ := Compose([]model.Device{host("h", now)}, st, now)
	if len(vis) != 0 || len(hid) != 1 || hid[0].Name != "Renamed" {
		t.Fatal("hidden/rename override")
	}
}

func TestStorageFullReason(t *testing.T) {
	now := time.Now()
	d := host("h", now)
	d.Volumes = []model.Volume{{ID: "v", Name: "tank", Status: model.StatusOK, Usage: model.NewUsage(93, 100)}}
	vis, _, _ := Compose([]model.Device{d}, state(), now)
	if vis[0].Status != model.StatusWarning {
		t.Fatalf("93%% full pool should warn: %s", vis[0].Status)
	}
}

func TestMergedCriticalHardwareMakesHostCritical(t *testing.T) {
	now := time.Now()
	h := host("pulse:px", now, temp("cpu", model.RoleCPU, 60))
	h.SourceSeverity = model.StatusWarning
	bmc := host("redfish:ilo", now, temp("02-CPU 1", model.RoleCPU, 40), temp("01-Inlet", model.RoleInlet, 24))
	bmc.Kind = model.KindBMC
	bmc.SourceSeverity = model.StatusCritical
	bmc.Sources = []model.SourceRef{{Type: "redfish"}}
	bmc.Reasons = []model.Reason{{Code: "bmc_psu", Severity: model.SevCritical, Text: "Power supply 1: critical"}}
	st := state()
	st.Overrides["redfish:ilo"] = &store.DeviceOverride{MergeInto: "pulse:px"}
	vis, _, _ := Compose([]model.Device{h, bmc}, st, now)
	d := status(t, vis, "pulse:px")
	if d.Status != model.StatusCritical {
		t.Fatalf("status %s, want critical; reasons %+v", d.Status, d.Reasons)
	}
	if d.Primary != "cpu" {
		t.Fatalf("primary %s: the BMC's CPU margin must not headline", d.Primary)
	}
	for _, s := range d.Temps {
		if s.ID == "redfish:ilo#02-CPU 1" && !s.Hidden {
			t.Fatal("BMC CPU reading should be hidden when the OS reports CPU packages")
		}
	}
}

func TestStaleCoolerHasNoState(t *testing.T) {
	now := time.Now()
	on := true
	d := model.Device{ID: "c", Name: "Coolzy", SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 30,
		Cooler: &model.Cooler{On: &on, PowerW: model.F(200), Mode: "auto"},
		Power:  []model.Sensor{{ID: "p", Value: model.F(200), Unit: "W", Valid: true}}}
	st := &store.State{}
	if v, _, _ := Compose([]model.Device{d}, st, now); v[0].Cooler.On == nil {
		t.Fatal("fresh state lost")
	}
	v, _, _ := Compose([]model.Device{d}, st, now.Add(2*time.Minute))
	if v[0].Cooler.On != nil || v[0].Cooler.PowerW != nil || v[0].Power[0].Valid {
		t.Errorf("stale cooler still shows a state: %+v", v[0].Cooler)
	}
	if d.Cooler.On == nil || !d.Power[0].Valid {
		t.Error("the poller's own copy was changed")
	}
}
