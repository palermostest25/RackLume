// SPDX-License-Identifier: MIT

package rackpilot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
)

const unit = `{"id":"coolzy","name":"Coolzy","model":"P110M","on":true,"mode":"auto","reachable":true,"can_control":true,
"power_w":212.4,"today_wh":850,"month_wh":12000,"temperature_c":32.4,"temperature_at":"2026-12-26T01:00:00Z",
"on_above_c":32,"off_at_or_below_c":30,"min_on_sec":14400,"on_since":"2026-12-26T00:30:00Z","min_on_until":"2026-12-26T04:30:00Z",
"auto_paused_until":null,"reason":"On: rack air is above 32 °C","health":"ok","health_reason":"","sampled_at":"2026-12-26T01:00:05Z","extra":1}`

var now = time.Date(2026, 12, 26, 1, 0, 10, 0, time.UTC)

func parse(t *testing.T, s string) Climate {
	t.Helper()
	var c Climate
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPollAndCommand(t *testing.T) {
	sources.Now = func() time.Time { return now }
	defer func() { sources.Now = time.Now }()
	var got []string
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		switch {
		case fail:
			w.WriteHeader(502)
			io.WriteString(w, `{"error":"the plug did not answer"}`)
		case r.Method == "GET":
			io.WriteString(w, `{"schema":"rackpilot.climate/v1","devices":[`+unit+`]}`)
		default:
			io.WriteString(w, strings.Replace(unit, `"on":true,"mode":"auto"`, `"on":false,"mode":"off"`, 1))
		}
	}))
	defer srv.Close()
	a, err := New("rp", Config{URL: srv.URL + "/ignored"}, "tok")
	if err != nil {
		t.Fatal(err)
	}
	devs, err := a.Poll(context.Background())
	if err != nil || len(devs) != 1 {
		t.Fatalf("%v %v", devs, err)
	}
	d := devs[0]
	if c := d.Cooler; d.ID != "rackpilot:rp:coolzy" || c == nil || c.On == nil || !*c.On || *c.PowerW != 212.4 || c.TemperatureOld || c.MinOnUntil == nil {
		t.Fatalf("unexpected device %+v %+v", d, d.Cooler)
	}
	if len(d.Temps) != 0 {
		t.Error("the rack temperature belongs to its own sensor and must not be logged twice")
	}
	d, err = a.Command(context.Background(), "coolzy", "off", 0)
	if err != nil || *d.Cooler.On || d.Cooler.Mode != "off" {
		t.Fatalf("%+v %v", d.Cooler, err)
	}
	if want := `POST /api/v1/climate/coolzy/command {"command":"off"}`; got[len(got)-1] != want {
		t.Errorf("sent %q, want %q", got[len(got)-1], want)
	}
	if _, err = a.Command(context.Background(), "other", "off", 0); err == nil {
		t.Error("an answer about another cooler must be refused")
	}
	if _, err = a.Command(context.Background(), "coolzy", "on", 7200); err != nil {
		t.Error(err)
	}
	if want := `POST /api/v1/climate/coolzy/command {"command":"on","run_sec":7200}`; got[len(got)-1] != want {
		t.Errorf("sent %q, want %q", got[len(got)-1], want)
	}
	min, off := 3600, false
	if _, err = a.SetRule(context.Background(), "coolzy", sources.CoolerRule{MinOnSec: &min, AutoEnabled: &off}); err != nil {
		t.Error(err)
	}
	if want := `PUT /api/v1/climate/coolzy/rule {"auto_armed":false,"min_on_sec":3600}`; got[len(got)-1] != want {
		t.Errorf("sent %q, want %q", got[len(got)-1], want)
	}
	fail = true
	if _, err = a.Command(context.Background(), "coolzy", "on", 0); err == nil || !strings.Contains(err.Error(), "the plug did not answer") {
		t.Errorf("RackPilot's own error should reach the user, got %v", err)
	}
	bad, _ := New("rp", Config{URL: srv.URL}, "wrong")
	if _, err = bad.Poll(context.Background()); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("got %v", err)
	}
}

func TestUnreachableNeverShowsAState(t *testing.T) {
	c := parse(t, strings.Replace(unit, `"reachable":true`, `"reachable":false`, 1))
	d := Device("rp", "https://x", c, now)
	if d.Cooler.On != nil || d.Cooler.PowerW != nil || len(d.Power) != 0 {
		t.Errorf("state shown for an unreachable plug: %+v", d.Cooler)
	}
	if d.SourceSeverity != model.StatusWarning || len(d.Reasons) != 1 {
		t.Errorf("want one warning, got %s %+v", d.SourceSeverity, d.Reasons)
	}
	if d := Device("rp", "https://x", parse(t, unit), now.Add(time.Hour)); !d.Cooler.TemperatureOld {
		t.Error("an hour-old temperature must be marked old")
	}
	if d := Device("rp", "https://x", parse(t, unit), now.Add(20*time.Minute)); d.Cooler.TemperatureOld {
		t.Error("a 15-minute logger must not look old between records")
	}
	if d := Device("rp", "https://x", Climate{ID: "a", Reachable: true}, now); !d.LastSeen.IsZero() || d.Name == "" {
		t.Errorf("%+v", d)
	}
}
