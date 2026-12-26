// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	_ "github.com/palermostest25/RackLume/internal/sources/rackpilot"
	"github.com/palermostest25/RackLume/internal/store"
)

// The whole path: RackPilot -> poll -> API -> admin command -> RackPilot.
func TestCoolerEndToEnd(t *testing.T) {
	var mu sync.Mutex
	on, broken, posts := true, false, 0
	unit := func() map[string]any {
		return map[string]any{"id": "coolzy", "name": "Coolzy", "on": on, "mode": "auto", "reachable": true, "can_control": true, "power_w": 200, "health": "ok", "sampled_at": time.Now()}
	}
	rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(map[string]any{"schema": "rackpilot.climate/v1", "devices": []any{unit()}})
			return
		}
		posts++
		if broken {
			w.WriteHeader(401)
			return
		}
		var in struct{ Command string }
		json.NewDecoder(r.Body).Decode(&in)
		on = in.Command == "on"
		json.NewEncoder(w).Encode(unit())
	}))
	defer rp.Close()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Secrets().Set("rp", "token", "tok"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]string{"url": rp.URL})
	err = st.Update(func(s *store.State) error {
		s.Integrations = []store.Integration{{ID: "rp", Type: "rackpilot", Name: "RackPilot", Enabled: true, Config: cfg}}
		s.Displays = []store.Display{{ID: "tv"}}
		s.Sessions = []store.Session{
			{TokenHash: hashTok("admin"), Role: "admin", ExpiresAt: time.Now().Add(time.Hour)},
			{TokenHash: hashTok("tv"), Role: "display", DisplayID: "tv", ExpiresAt: time.Now().Add(time.Hour)},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng := engine.New(st, lg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go eng.Run(ctx)
	h := New(Config{Version: "test"}, st, eng, nil, lg).Handler()
	call := func(who, method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-RackLume", "1")
		if who != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: who})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const dev = "/api/devices/rackpilot:rp:coolzy"
	waitFor := func(want string) {
		t.Helper()
		var body string
		for i := 0; i < 100; i++ {
			if _, body = call("tv", "GET", "/api/view", ""); strings.Contains(body, want) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("view never showed %s: %s", want, body)
	}
	waitFor(`"cooler":{"deviceId":"rackpilot:rp:coolzy","name":"Coolzy","on":true`)

	if _, b := call("tv", "GET", dev, ""); !strings.Contains(b, `"canControl":false,"demo"`) {
		t.Errorf("a paired display must not be offered control: %s", b)
	}
	if _, b := call("admin", "GET", dev, ""); !strings.Contains(b, `"canControl":true,"demo"`) {
		t.Errorf("an administrator should be offered control: %s", b)
	}
	for who, want := range map[string]int{"tv": 403, "": 401} {
		if code, _ := call(who, "POST", dev+"/cooler", `{"command":"off"}`); code != want {
			t.Errorf("%q: got %d, want %d", who, code, want)
		}
	}
	if code, _ := call("admin", "POST", dev+"/cooler", `{"command":"toggle"}`); code != 400 {
		t.Errorf("unknown command: got %d", code)
	}
	if code, _ := call("admin", "POST", "/api/devices/nope/cooler", `{"command":"off"}`); code != 404 {
		t.Errorf("unknown device: got %d", code)
	}
	mu.Lock()
	if posts != 0 {
		t.Errorf("%d refused commands reached RackPilot", posts)
	}
	mu.Unlock()

	if code, b := call("admin", "POST", dev+"/cooler", `{"command":"off"}`); code != 200 || !strings.Contains(b, `"on":false`) {
		t.Fatalf("%d %s", code, b)
	}
	waitFor(`"name":"Coolzy","on":false`)

	// RackPilot refusing its token must not look like the admin being signed out.
	mu.Lock()
	broken = true
	mu.Unlock()
	if code, b := call("admin", "POST", dev+"/cooler", `{"command":"on"}`); code != 502 || !strings.Contains(b, "token") {
		t.Errorf("%d %s", code, b)
	}
}
