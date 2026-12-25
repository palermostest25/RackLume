// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/palermostest25/RackLume/internal/store"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Media Server #2": "media-server-2", "  NAS  ": "nas", "Ünïcode Box": "n-code-box", "***": ""} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnrollCode(t *testing.T) {
	c := newEnrollCode()
	if len(c) != 14 || c[4] != '-' || c[9] != '-' {
		t.Fatalf("bad code shape %q", c)
	}
	if hashCode(c) != hashCode(" "+strings.ToLower(c)+" ") {
		t.Fatal("codes must be case- and space-insensitive")
	}
}

func TestShellSafe(t *testing.T) {
	if got := shellSafe("Media; rm -rf / `x` $(y)"); strings.ContainsAny(got, ";`$()") {
		t.Fatalf("unsafe characters survived: %q", got)
	}
}

func TestValidateRacks(t *testing.T) {
	ok := []store.Rack{{ID: "r", Name: "R", Units: 12, Slots: []store.RackSlot{
		{DeviceID: "a", U: 1, Height: 2}, {Label: "Patch panel", Style: "patch", U: 12, Height: 1}}}}
	if err := validateRacks(ok); err != nil {
		t.Fatal(err)
	}
	if ok[0].Slots[0].ID == "" {
		t.Fatal("slot IDs must be assigned")
	}
	overlap := []store.Rack{{ID: "r", Name: "R", Units: 12, Slots: []store.RackSlot{{DeviceID: "a", U: 1, Height: 2}, {DeviceID: "b", U: 2, Height: 1}}}}
	if err := validateRacks(overlap); err == nil || !strings.Contains(err.Error(), "U2") {
		t.Fatalf("expected overlap error, got %v", err)
	}
	tooTall := []store.Rack{{ID: "r", Name: "R", Units: 4, Slots: []store.RackSlot{{DeviceID: "a", U: 4, Height: 2}}}}
	if validateRacks(tooTall) == nil {
		t.Fatal("expected does-not-fit error")
	}
	if validateRacks([]store.Rack{{ID: "r", Name: "R", Units: 4, Slots: []store.RackSlot{{U: 1}}}}) == nil {
		t.Fatal("an empty slot needs a device or label")
	}
}

func TestEnrollScriptIsSafe(t *testing.T) {
	if strings.Contains(enrollScript, "--token ") {
		t.Fatal("the agent token must never be passed on the command line")
	}
	if !strings.Contains(enrollScript, "--token-file") {
		t.Fatal("expected --token-file")
	}
}

func TestMobileEndpoints(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}

	// No mobile artifacts yet -> 404 on API and downloads, 200 on landing page.
	rr := httptest.NewRecorder()
	s.handleMobileLatest(rr, httptest.NewRequest("GET", "/api/mobile/latest", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("latest without files = %d, want 404", rr.Code)
	}
	rr = httptest.NewRecorder()
	s.handleMobilePage(rr, httptest.NewRequest("GET", "http://rack.local/mobile", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "RackLume Mobile") {
		t.Fatalf("landing page without files = %d", rr.Code)
	}

	// Publish mock APK + IPA + release.json.
	mdir := filepath.Join(dir, "mobile")
	if err := os.MkdirAll(mdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mdir, "racklume-mobile.apk"), []byte("PK-mock-apk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mdir, "racklume-ios.ipa"), []byte("PK-mock-ipa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mdir, "release.json"), []byte(`{"versionCode":12,"versionName":"0.2.0","sha256":"abc123","ios":{"versionName":"0.2.0","sha256":"def456"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	rr = httptest.NewRecorder()
	s.handleMobileLatest(rr, httptest.NewRequest("GET", "/api/mobile/latest", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("latest = %d, want 200", rr.Code)
	}
	var rel mobileRelease
	if err := json.Unmarshal(rr.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	if rel.VersionCode != 12 || rel.VersionName != "0.2.0" || rel.Size != 11 || rel.IOS == nil || rel.IOS.Size != 11 {
		t.Fatalf("unexpected release metadata: %+v", rel)
	}

	rr = httptest.NewRecorder()
	s.handleMobileApk(rr, httptest.NewRequest("GET", "/mobile/racklume-mobile.apk", nil))
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("apk download = %d, ct=%q", rr.Code, rr.Header().Get("Content-Type"))
	}

	rr = httptest.NewRecorder()
	s.handleMobileIpa(rr, httptest.NewRequest("GET", "/mobile/racklume-ios.ipa", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "PK-mock-ipa" {
		t.Fatalf("ipa download = %d, body=%q", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	s.handleMobilePage(rr, httptest.NewRequest("GET", "http://rack.local/mobile", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "Download Android APK") || !strings.Contains(rr.Body.String(), "Download iOS IPA") {
		t.Fatalf("landing page missing buttons: %s", rr.Body.String())
	}
}
