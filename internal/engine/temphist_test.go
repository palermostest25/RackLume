// SPDX-License-Identifier: MIT

package engine

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func fptr(v float64) *float64 { return &v }

func TestTempHistoryLogQuerySaveLoad(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	th := NewTempHistory(48, 60, true)

	// Log 48 hours of readings (every minute = 2880 samples) for ambient, CPU, hidden VRM, and 2 drives.
	start := now.Add(-48 * time.Hour)
	for m := 0; m <= 48*60; m += 10 {
		ts := start.Add(time.Duration(m) * time.Minute)
		amb := 24.0 + float64(m%60)/10.0
		cpu := 50.0 + float64(m%120)/6.0
		if m == 24*60 {
			cpu = 89.5 // inject a spike to verify downsampling preserves it
		}
		d1 := 36.0 + float64(m%30)/10.0
		d2 := 41.0 + float64(m%30)/10.0
		vrm := 45.0

		th.Add(model.Device{
			ID: "env:rack", Name: "Rack air", Kind: model.KindEnvironment, Status: model.StatusOK,
			Primary: "amb",
			Temps:   []model.Sensor{{ID: "amb", Label: "Rack air", Role: model.RoleAmbient, Value: fptr(amb), Unit: "C", Valid: true}},
		}, ts)
		th.Add(model.Device{
			ID: "pulse:pve", Name: "Proxmox", Kind: model.KindServer, Status: model.StatusOK,
			Primary: "cpu0",
			Temps: []model.Sensor{
				{ID: "cpu0", Label: "CPU 1", Role: model.RoleCPU, Value: fptr(cpu), Unit: "C", Valid: true},
				{ID: "vrm", Label: "VRM", Role: model.RoleBoard, Value: fptr(vrm), Unit: "C", Valid: true, Hidden: true},
			},
			Disks: []model.Disk{
				{ID: "sda", Device: "/dev/sda", Temperature: fptr(d1), Status: model.StatusOK},
				{ID: "sdb", Device: "/dev/sdb", Temperature: fptr(d2), Status: model.StatusOK},
			},
		}, ts)
	}

	// Simple mode over 24h should pick ambient, primary CPU, and hottest disk (sdb) — not hidden VRM or cooler disk.
	res24 := th.Query(TempQuery{Hours: 24, Mode: "simple", IncludeDrives: true, MaxPoints: 60}, now)
	if res24.Hours != 24 || res24.RetentionHours != 48 {
		t.Fatalf("unexpected window metadata: %+v", res24)
	}
	if len(res24.Series) != 3 {
		t.Fatalf("simple mode got %d series, want 3 (ambient, cpu0, sdb)", len(res24.Series))
	}
	if len(res24.AllSensors) != 5 {
		t.Fatalf("allSensors got %d, want 5", len(res24.AllSensors))
	}

	// Detail mode over 48h with includeHidden=true should include all 5 sensors and preserve the 89.5C spike.
	res48 := th.Query(TempQuery{Hours: 48, Mode: "detail", IncludeDrives: true, IncludeHidden: true, MaxPoints: 80}, now)
	if len(res48.Series) != 5 {
		t.Fatalf("detail mode got %d series, want 5", len(res48.Series))
	}
	var foundSpike bool
	for _, s := range res48.Series {
		if s.Key == "pulse:pve/cpu0" {
			if s.Max == nil || *s.Max != 89.5 {
				t.Fatalf("cpu0 max = %v, want 89.5", s.Max)
			}
			for _, pt := range s.Points {
				if pt.V == 89.5 {
					foundSpike = true
				}
			}
		}
	}
	if !foundSpike {
		t.Fatal("downsampling dropped the 89.5C temperature spike")
	}

	// Gzip Save + Load round-trip.
	p := filepath.Join(t.TempDir(), "temp-history.json.gz")
	if err := th.Save(p); err != nil {
		t.Fatal(err)
	}
	th2 := NewTempHistory(24, 60, true)
	th2.Load(p, now)
	resLoaded := th2.Query(TempQuery{Hours: 24, Mode: "detail", IncludeDrives: true, IncludeHidden: true}, now)
	if len(resLoaded.Series) != 5 {
		t.Fatalf("loaded 24h series = %d, want 5", len(resLoaded.Series))
	}
	for _, s := range resLoaded.Series {
		if len(s.Points) == 0 || s.Points[0].T < now.Add(-24*time.Hour).Unix() {
			t.Fatalf("sensor %s kept samples older than 24h retention", s.Key)
		}
	}
}
