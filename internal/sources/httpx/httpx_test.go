// SPDX-License-Identifier: MIT

package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRedirectsStayOnOrigin(t *testing.T) {
	var gotAuth string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(200)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Systems":
			http.Redirect(w, r, "/Systems/", http.StatusPermanentRedirect)
		case "/Systems/":
			w.WriteHeader(200)
		case "/away":
			http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		}
	}))
	defer srv.Close()

	c, err := Client(TLSOptions{}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.SetBasicAuth("u", "secret")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := get("/Systems"); code != 200 {
		t.Errorf("same-origin redirect not followed: %d", code)
	}
	if code := get("/away"); code != http.StatusFound || gotAuth != "" {
		t.Errorf("cross-origin redirect followed (code %d, auth %q)", code, gotAuth)
	}
	if code := get("/loop"); code != http.StatusFound {
		t.Errorf("redirect loop not cut: %d", code)
	}
}
