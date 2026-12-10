// SPDX-License-Identifier: MIT

package httpsensor

import (
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func TestHomeAssistantState(t *testing.T) {
	ms, err := ParseMetrics("Rack temperature|state|C|ambient\nHumidity|attributes.humidity|%|humidity")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	body := []byte(`{"entity_id":"sensor.rack","state":"25.4","attributes":{"humidity":46},"last_updated":"2026-12-10T11:40:00Z"}`)
	d := Build("h1", Config{Name: "Rack", ObservedAtPath: "last_updated"}, ms, body, now)
	if len(d.Temps) != 1 || *d.Temps[0].Value != 25.4 || d.Temps[0].Role != model.RoleAmbient {
		t.Fatalf("temps %+v", d.Temps)
	}
	if len(d.Other) != 1 || *d.Other[0].Value != 46 || d.Other[0].Role != "humidity" {
		t.Fatalf("humidity %+v", d.Other)
	}
	if !d.LastSeen.Equal(now.Add(-20 * time.Minute)) {
		t.Errorf("source observation time must drive freshness: %v", d.LastSeen)
	}
}

func TestUnavailableIsNotZero(t *testing.T) {
	ms, _ := ParseMetrics("Rack|state|C|ambient")
	d := Build("h", Config{Name: "x"}, ms, []byte(`{"state":"unavailable"}`), time.Now())
	if d.Temps[0].Value != nil || d.Temps[0].Valid {
		t.Fatalf("unavailable must not be a reading: %+v", d.Temps[0])
	}
	if d.SourceStatus != model.StatusUnknown {
		t.Errorf("status %s", d.SourceStatus)
	}
}

func TestPlainNumberBody(t *testing.T) {
	ms, _ := ParseMetrics("Inlet||C|inlet")
	d := Build("h", Config{Name: "x"}, ms, []byte("23.5\n"), time.Now())
	if d.Temps[0].Value == nil || *d.Temps[0].Value != 23.5 {
		t.Fatalf("%+v", d.Temps)
	}
}
