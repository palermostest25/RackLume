// SPDX-License-Identifier: MIT

package store

import (
	"testing"
	"time"
)

// A second process (e.g. `racklume reset-admin`) changing state.json while the
// server runs must be picked up, and never overwritten by stale memory.
func TestExternalChangeIsReloaded(t *testing.T) {
	dir := t.TempDir()
	server, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	server.checkEvery = 0
	if err := server.Update(func(s *State) error { s.Admin = &Admin{Username: "admin", PasswordHash: "old"}; return nil }); err != nil {
		t.Fatal(err)
	}
	changed := make(chan struct{}, 1)
	server.OnChange(func() { changed <- struct{}{} })

	cli, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Update(func(s *State) error { s.Admin.Username = "denby"; s.Admin.PasswordHash = "new"; return nil }); err != nil {
		t.Fatal(err)
	}

	if got := server.Get().Admin; got.Username != "denby" || got.PasswordHash != "new" {
		t.Fatalf("server did not reload external change: %+v", got)
	}
	select {
	case <-changed:
	case <-time.After(time.Second):
		t.Fatal("subscribers not notified of external reload")
	}

	// A later server-side update keeps the external change.
	if err := cli.Update(func(s *State) error { s.Admin.Username = "ops"; return nil }); err != nil {
		t.Fatal(err)
	}
	server.checkEvery = time.Hour // Get won't refresh; Update must.
	if err := server.Update(func(s *State) error { s.Sessions = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if u := reopened.Get().Admin.Username; u != "ops" {
		t.Fatalf("server update clobbered external change: username %q", u)
	}
}
