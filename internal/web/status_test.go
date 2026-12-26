// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
)

func TestBuildStatus(t *testing.T) {
	st := &store.State{}
	build := func(srcErr string, statuses ...model.Status) StatusPayload {
		v := &engine.View{Integrations: []engine.IntegrationStatus{{ID: "a", Name: "Pulse", Enabled: true, LastError: srcErr}, {ID: "b", Name: "Off", LastError: "x"}}}
		for _, x := range statuses {
			v.Devices = append(v.Devices, model.Device{ID: string(x), Name: string(x), Status: x, Reasons: []model.Reason{{Text: "why"}}})
		}
		return buildStatus("v1.2.3", st, v)
	}
	for _, c := range []struct {
		err  string
		in   []model.Status
		want model.Status
	}{
		{"", nil, model.StatusUnknown},
		{"", []model.Status{model.StatusUnknown}, model.StatusUnknown},
		{"", []model.Status{model.StatusUnknown, model.StatusOK}, model.StatusOK},
		{"", []model.Status{model.StatusOK, model.StatusStale}, model.StatusStale},
		{"", []model.Status{model.StatusCritical, model.StatusWarning, model.StatusOK}, model.StatusCritical},
		{"dial tcp 10.0.0.9: refused", []model.Status{model.StatusOK}, model.StatusWarning},
		{"boom", nil, model.StatusUnknown},
	} {
		if got := build(c.err, c.in...); got.Status != c.want {
			t.Errorf("%v (source error %q): got %s, want %s", c.in, c.err, got.Status, c.want)
		}
	}
	p := build("dial tcp 10.0.0.9: refused", model.StatusWarning)
	b, _ := json.Marshal(p)
	if len(p.Sources) != 1 || !p.Sources[0].Failing || p.Version != "1.2.3" || len(p.Problems) != 1 || p.Devices[0].Reasons[0] != "why" {
		t.Errorf("unexpected payload: %s", b)
	}
	if strings.Contains(string(b), "10.0.0.9") {
		t.Error("source error text must stay in Administration")
	}
	if b, _ := json.Marshal(build("")); strings.Contains(string(b), `"devices":null`) || strings.Contains(string(b), `"problems":null`) {
		t.Errorf("lists must be empty, not null: %s", b)
	}
}

func TestPruneSessions(t *testing.T) {
	now := time.Now()
	in := []store.Session{{TokenHash: "tv", Role: "display", ExpiresAt: now.Add(time.Hour)}, {TokenHash: "old", Role: "admin", ExpiresAt: now.Add(-time.Hour)}}
	for i := 0; i < maxAdminSessions+5; i++ {
		in = append(in, store.Session{TokenHash: string(rune('a' + i)), Role: "admin", ExpiresAt: now.Add(time.Hour)})
	}
	out := pruneSessions(in, now)
	if len(out) != maxAdminSessions+1 || out[0].TokenHash != "tv" || out[len(out)-1].TokenHash != in[len(in)-1].TokenHash {
		t.Fatalf("kept %d, first %q", len(out), out[0].TokenHash)
	}
}

// Pair like Home Assistant does, read the status, and lose access on unpair.
func TestStatusPairing(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(s *store.State) error {
		s.Sessions = []store.Session{{TokenHash: hashTok("admin"), Role: "admin", ExpiresAt: time.Now().Add(time.Hour)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(Config{Version: "test"}, st, engine.New(st, lg), nil, lg).Handler()
	call := func(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-RackLume", "1")
		r.Header.Set("User-Agent", "HomeAssistant RackLume/0")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/api/status", "", nil); w.Code != 401 {
		t.Fatalf("unpaired: %d", w.Code)
	}
	w := call("POST", "/api/pair/start", "", nil)
	var start struct{ Code string }
	json.Unmarshal(w.Body.Bytes(), &start)
	pair := w.Result().Cookies()[0]
	if w := call("POST", "/api/admin/displays/pair", `{"code":"`+start.Code+`"}`, &http.Cookie{Name: sessionCookie, Value: "admin"}); w.Code != 200 {
		t.Fatalf("approve: %d %s", w.Code, w.Body)
	}
	var sess *http.Cookie
	for _, c := range call("GET", "/api/pair/poll", "", pair).Result().Cookies() {
		if c.Name == sessionCookie {
			sess = c
		}
	}
	if sess == nil {
		t.Fatal("no session after approval")
	}
	d := st.Get().Displays[0]
	if d.Name != "Home Assistant" {
		t.Errorf("name %q", d.Name)
	}
	// Nearly expired: using it renews it.
	st.Update(func(s *store.State) error {
		s.Sessions[len(s.Sessions)-1].ExpiresAt = time.Now().Add(time.Hour)
		return nil
	})
	if w := call("GET", "/api/status", "", sess); w.Code != 200 || !strings.Contains(w.Body.String(), StatusSchema) {
		t.Fatalf("paired: %d %s", w.Code, w.Body)
	}
	ss := st.Get().Sessions
	if left := time.Until(ss[len(ss)-1].ExpiresAt); left < displayTTL-time.Hour {
		t.Errorf("session not renewed: %s left", left)
	}
	if w := call("DELETE", "/api/admin/displays/"+d.ID, "", sess); w.Code != 403 {
		t.Errorf("a paired reader must not administer: %d", w.Code)
	}
	call("DELETE", "/api/admin/displays/"+d.ID, "", &http.Cookie{Name: sessionCookie, Value: "admin"})
	if w := call("GET", "/api/status", "", sess); w.Code != 401 {
		t.Errorf("unpaired reader still has access: %d", w.Code)
	}
}
