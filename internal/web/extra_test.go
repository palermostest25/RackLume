// SPDX-License-Identifier: MIT

package web

import (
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
