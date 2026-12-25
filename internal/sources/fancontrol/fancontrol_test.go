// SPDX-License-Identifier: MIT

package fancontrol

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

const doc = `{"schema":"fan-control.thermal/v1","servers":[
 {"id":"rack-1u","name":"Rack 1U","model":"1U server","control":"minimum_floor","last_sample_at":"2026-01-02T03:04:05Z","hottest_cpu_celsius":71,"inlet_celsius":26,
  "hottest_drive_celsius":null,"power_watts":210,"state":"active","state_detail":"minimums confirmed","reason":"CPU package 1 at 71°C","health":"ok","health_reason":"normal","faults":[],
  "path":"/#/server/rack-1u","requested_minimum_percent":62,"confirmed_minimum_percent":62.4,"profile":{"name":"Balanced"},"target":{"celsius":65,"unmet":true},
  "cpu_packages":[{"name":"CPU package 0","celsius":69,"quality":"ok"},{"name":"CPU package 1","celsius":71,"quality":"stale"}],
  "fans":[{"name":"Fan 1","duty_percent":62.4,"rpm":null,"healthy":true,"quality":"ok"}],"events":[],"new_field":1},
 {"id":"old","name":"Old","last_sample_at":null,"health":"stale","fans":[{"name":"Fan 1","duty_percent":null,"rpm":1200,"healthy":false,"quality":"stale"}]},
 {"id":"bad","name":"Bad","last_sample_at":"2026-01-02T03:04:05Z","health":"critical","faults":["Fan 2 failed"],"state":"emergency"}]}`

func TestPoll(t *testing.T) {
	code, body := 200, doc
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/thermal" || r.Header.Get("Authorization") != "Bearer t" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	a, err := New("x", Config{URL: srv.URL + "/"}, "t")
	if err != nil {
		t.Fatal(err)
	}
	ds, err := a.Poll(context.Background())
	if err != nil || len(ds) != 3 {
		t.Fatalf("%v %v", ds, err)
	}
	d := ds[0]
	if d.ID != "fancontrol:x:rack-1u" || !d.LastSeen.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) || d.SourceSeverity != model.StatusWarning {
		t.Errorf("device: %+v", d)
	}
	if len(d.Temps) != 3 || !d.Temps[0].Valid || d.Temps[1].Valid || d.Temps[2].Role != model.RoleInlet {
		t.Errorf("temps: %+v", d.Temps)
	}
	if d.Links[0].URL != srv.URL+"/#/server/rack-1u" || *d.Fans[0].Value != 62.4 || d.Fans[0].Unit != "%" {
		t.Errorf("links/fans: %+v %+v", d.Links, d.Fans)
	}
	if old := ds[1]; !old.LastSeen.IsZero() || old.SourceSeverity != model.StatusStale || old.Fans[0].Valid || old.Fans[0].Unit != "RPM" {
		t.Errorf("stale: %+v", old)
	}
	if bad := ds[2]; bad.SourceSeverity != model.StatusCritical || bad.Reasons[0].Text != "Fan 2 failed" {
		t.Errorf("critical: %+v", bad)
	}

	code = 401
	if _, err := a.Poll(context.Background()); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("denied: %v", err)
	}
	code, body = 200, `{"schema":"fan-control.thermal/v2"}`
	if _, err := a.Poll(context.Background()); err == nil {
		t.Error("another schema was accepted")
	}
	if _, err := New("x", Config{URL: "https://user:pass@host"}, "t"); err == nil {
		t.Error("credentials in the URL were accepted")
	}
}
