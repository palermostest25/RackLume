// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/store"
)

func TestThermalAPIAndSettings(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Verify default v3 built-in Temperatures board and 24h thermal defaults.
	s0 := st.Get()
	if s0.Settings.Thermal.RetentionHours != 24 || s0.Settings.Thermal.DefaultWindowHours != 24 {
		t.Fatalf("unexpected thermal defaults: %+v", s0.Settings.Thermal)
	}
	hasTempsBoard := false
	for _, b := range s0.Boards {
		if b.ID == "temps" && b.Layout == "temps" {
			hasTempsBoard = true
		}
	}
	if !hasTempsBoard {
		t.Fatal("expected built-in temps board in default boards")
	}

	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng := engine.New(st, lg)
	srv := New(Config{Version: "test"}, st, eng, nil, lg)

	// Update thermal config to 48h retention + detail mode via PUT /api/admin/thermal.
	body := `{"retentionHours":48,"sampleIntervalSec":30,"defaultWindowHours":48,"defaultMode":"detail","groupBy":"overlay","includeDrives":true,"includeHidden":true,"showThresholds":true,"tvCycleBoards":true,"tvRotateSec":30,"tvCycleList":["rack","overview","temps"]}`
	req := httptest.NewRequest("PUT", "/api/admin/thermal", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()
	srv.handleThermalSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT /api/admin/thermal = %d: %s", rr.Code, rr.Body.String())
	}
	if got := st.Get().Settings.Thermal; got.RetentionHours != 48 || got.DefaultMode != "detail" || got.GroupBy != "overlay" {
		t.Fatalf("saved thermal config mismatch: %+v", got)
	}

	// Reject out-of-range retention.
	bad := httptest.NewRequest("PUT", "/api/admin/thermal", bytes.NewBufferString(`{"retentionHours":999,"sampleIntervalSec":60,"defaultWindowHours":24,"defaultMode":"simple","groupBy":"device"}`))
	rr = httptest.NewRecorder()
	srv.handleThermalSettings(rr, bad)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid retentionHours, got %d", rr.Code)
	}

	// Query /api/temps and /api/temps/export.
	rr = httptest.NewRecorder()
	srv.handleTemps(rr, httptest.NewRequest("GET", "/api/temps?hours=24&mode=simple", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/temps = %d", rr.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["mode"] != "simple" {
		t.Fatalf("unexpected /api/temps response: %+v", out)
	}

	rr = httptest.NewRecorder()
	srv.handleTempsExport(rr, httptest.NewRequest("GET", "/api/temps/export?hours=24&format=csv", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "timestamp,unix,device") {
		t.Fatalf("unexpected CSV export: %d %q", rr.Code, rr.Body.String())
	}
}
