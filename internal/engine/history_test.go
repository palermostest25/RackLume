// SPDX-License-Identifier: MIT

package engine

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func TestHistorySaveLoadDropsOldSamples(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	h := NewHistory(10, 30*time.Second)
	cpu := 42.0
	for i := 0; i < 5; i++ {
		h.Add(model.Device{ID: "a", Status: model.StatusOK, CPU: &cpu}, now.Add(time.Duration(i)*30*time.Second))
	}
	path := filepath.Join(t.TempDir(), "history.json")
	if err := h.Save(path); err != nil {
		t.Fatal(err)
	}

	// Restored shortly after: everything survives.
	r := NewHistory(10, 30*time.Second)
	r.Load(path, now.Add(3*time.Minute))
	if got := len(r.Get("a")); got != 5 {
		t.Fatalf("restored %d points, want 5", got)
	}
	// A sample inside the step after the last saved one is not recorded twice.
	r.Add(model.Device{ID: "a", Status: model.StatusOK, CPU: &cpu}, now.Add(2*time.Minute+10*time.Second))
	if got := len(r.Get("a")); got != 5 {
		t.Fatalf("after early add: %d points, want 5", got)
	}

	// Restored after the window (10 × 30 s) has passed: only recent samples.
	old := NewHistory(10, 30*time.Second)
	old.Load(path, now.Add(6*time.Minute))
	if got := len(old.Get("a")); got != 3 {
		t.Fatalf("restored %d points after window, want 3", got)
	}

	// Missing file is fine.
	NewHistory(10, time.Second).Load(filepath.Join(t.TempDir(), "nope.json"), now)
}
