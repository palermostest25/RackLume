// SPDX-License-Identifier: MIT

package probe

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/palermostest25/RackLume/internal/model"
)

func TestParse(t *testing.T) {
	ts, err := Parse("# comment\nInfra / TrueNAS = https://192.0.2.2\nDNS = tcp://192.0.2.53:53\n\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 2 || ts[0].Group != "Infra" || ts[0].Name != "TrueNAS" || ts[1].URL.Scheme != "tcp" {
		t.Fatalf("unexpected %+v", ts)
	}
	for _, bad := range []string{"no equals sign", "X = ftp://h", "X = tcp://h", ""} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}

func TestPoll(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer bad.Close()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close() // closed port: connection refused
	a, err := New("t", Config{Checks: "Up = " + ok.URL + "\nBroken = " + bad.URL + "\nClosed = tcp://" + addr})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := a.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	d := ds[0]
	want := map[string]model.Status{"Up": model.StatusOK, "Broken": model.StatusCritical, "Closed": model.StatusCritical}
	for _, c := range d.Checks {
		if c.Status != want[c.Name] {
			t.Errorf("%s: got %s want %s (%s)", c.Name, c.Status, want[c.Name], c.Text)
		}
	}
	if d.SourceSeverity != model.StatusCritical || d.Subtitle != "1 of 3 up" {
		t.Fatalf("summary wrong: %s %q", d.SourceSeverity, d.Subtitle)
	}
}
