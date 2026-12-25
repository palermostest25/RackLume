// SPDX-License-Identifier: MIT

// Package store persists RackLume configuration as versioned JSON in the data
// directory. Writes are atomic (temp file + rename) and serialized.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Store guards the persisted state.
type Store struct {
	dir     string
	mu      sync.RWMutex
	state   *State
	secrets *Secrets
	subs    map[int]func()
	nextSub int

	// External-change detection: another process (racklume reset-admin, an
	// operator restoring a backup) may replace state.json while the server
	// runs. fi is the file as last written or loaded by this process.
	fi         os.FileInfo
	lastCheck  atomic.Int64 // unix nanos of the last disk check made by Get
	checkEvery time.Duration
}

// Open loads (or initialises) the store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, checkEvery: time.Second}
	sec, err := openSecrets(dir)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	s.secrets = sec
	st, err := s.load()
	if err != nil {
		return nil, err
	}
	s.state = st
	return s, s.write(st)
}

// changedOnDiskLocked reports whether state.json was replaced or modified by
// someone other than this Store since it was last written or loaded.
func (s *Store) changedOnDiskLocked() bool {
	cur, err := os.Stat(s.path())
	if err != nil || s.fi == nil {
		return false
	}
	return !os.SameFile(cur, s.fi) || !cur.ModTime().Equal(s.fi.ModTime()) || cur.Size() != s.fi.Size()
}

// reloadLocked replaces the in-memory state with the file on disk. On a load
// error the current state is kept (and will overwrite the bad file on the next
// Update), so a half-edited file can never take the server down.
func (s *Store) reloadLocked() bool {
	st, err := s.load()
	if err != nil {
		if fi, err := os.Stat(s.path()); err == nil {
			s.fi = fi // don't retry the same bad file on every call
		}
		return false
	}
	s.state = st
	if fi, err := os.Stat(s.path()); err == nil {
		s.fi = fi
	}
	return true
}

func (s *Store) notify() {
	s.mu.RLock()
	subs := make([]func(), 0, len(s.subs))
	for _, f := range s.subs {
		subs = append(subs, f)
	}
	s.mu.RUnlock()
	for _, f := range subs {
		f()
	}
}

// refreshFromDisk reloads state.json if another process changed it. Checks are
// rate-limited so the hot read path costs at most one stat per checkEvery.
func (s *Store) refreshFromDisk() {
	now := time.Now().UnixNano()
	last := s.lastCheck.Load()
	if now-last < int64(s.checkEvery) || !s.lastCheck.CompareAndSwap(last, now) {
		return
	}
	s.mu.Lock()
	reloaded := s.changedOnDiskLocked() && s.reloadLocked()
	s.mu.Unlock()
	if reloaded {
		s.notify()
	}
}

func (s *Store) path() string { return filepath.Join(s.dir, "state.json") }

func (s *Store) load() (*State, error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		st := &State{SchemaVersion: SchemaVersion}
		applyDefaults(st)
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("state.json is not valid JSON: %w", err)
	}
	var ver int
	_ = json.Unmarshal(raw["schemaVersion"], &ver)
	if ver > SchemaVersion {
		return nil, fmt.Errorf("state.json schema %d is newer than this RackLume (%d); refusing to downgrade — restore a backup or run a newer version", ver, SchemaVersion)
	}
	if ver < SchemaVersion {
		backup := fmt.Sprintf("%s.v%d.%s.bak", s.path(), ver, time.Now().UTC().Format("20060102T150405"))
		if err := os.WriteFile(backup, b, 0o600); err != nil {
			return nil, fmt.Errorf("backup before migration: %w", err)
		}
		b, err = migrate(ver, b)
		if err != nil {
			return nil, err
		}
	}
	st := &State{}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, err
	}
	st.SchemaVersion = SchemaVersion
	applyDefaults(st)
	return st, nil
}

func (s *Store) write(st *State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWrite(s.path(), b, 0o600); err != nil {
		return err
	}
	if fi, err := os.Stat(s.path()); err == nil {
		s.fi = fi
	}
	return nil
}

func atomicWrite(path string, b []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Get returns a deep copy of the current state.
func (s *Store) Get() *State {
	s.refreshFromDisk()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.state)
}

// Update applies fn to a copy of the state and persists it if fn succeeds.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	if s.changedOnDiskLocked() {
		s.reloadLocked() // never overwrite another process's change with stale memory
	}
	next := clone(s.state)
	if err := fn(next); err != nil {
		s.mu.Unlock()
		return err
	}
	applyDefaults(next)
	if err := s.write(next); err != nil {
		s.mu.Unlock()
		return err
	}
	s.state = next
	subs := make([]func(), 0, len(s.subs))
	for _, f := range s.subs {
		subs = append(subs, f)
	}
	s.mu.Unlock()
	for _, f := range subs {
		f()
	}
	return nil
}

// OnChange registers a callback invoked after every successful Update and
// returns a function that unregisters it.
func (s *Store) OnChange(f func()) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs == nil {
		s.subs = map[int]func(){}
	}
	s.nextSub++
	id := s.nextSub
	s.subs[id] = f
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

// Secrets returns the encrypted secret store.
func (s *Store) Secrets() *Secrets { return s.secrets }

// Dir is the data directory.
func (s *Store) Dir() string { return s.dir }

func clone(st *State) *State {
	b, _ := json.Marshal(st)
	out := &State{}
	_ = json.Unmarshal(b, out)
	if out.Overrides == nil {
		out.Overrides = map[string]*DeviceOverride{}
	}
	return out
}

// NewID returns a short random identifier.
func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func migrate(from int, b []byte) ([]byte, error) {
	// Schema 1 is the first release; future migrations chain here:
	// if from < 2 { b = migrate1to2(b) } ...
	if from < 1 {
		return b, nil
	}
	return b, nil
}

func applyDefaults(st *State) {
	if st.Overrides == nil {
		st.Overrides = map[string]*DeviceOverride{}
	}
	if st.Settings.SiteName == "" {
		st.Settings.SiteName = "Home Rack"
	}
	if st.Settings.Theme == "" {
		st.Settings.Theme = "dark"
	}
	if st.Settings.TempUnit == "" {
		st.Settings.TempUnit = "C"
	}
	if st.Settings.DemoMode == "" {
		st.Settings.DemoMode = "auto"
	}
	if st.Settings.OfflineAfterSec == 0 {
		st.Settings.OfflineAfterSec = 600
	}
	if len(st.Boards) == 0 {
		st.Boards = DefaultBoards()
		st.Settings.DefaultsRev = DefaultsRev
	}
	if st.Settings.DefaultsRev < 2 {
		// v2 added the rack elevation and services boards.
		if !hasBoard(st, "rack") {
			st.Boards = append([]Board{rackBoard()}, st.Boards...)
		}
		if !hasBoard(st, "services") {
			st.Boards = append(st.Boards, servicesBoard())
		}
		st.Settings.DefaultsRev = 2
	}
	if st.Settings.DefaultsRev < 3 {
		// v3 adds the dedicated Temperatures line-graph board right after Overview.
		if !hasBoard(st, "temps") {
			idx := len(st.Boards)
			for i, b := range st.Boards {
				if b.ID == "overview" {
					idx = i + 1
					break
				}
			}
			out := make([]Board, 0, len(st.Boards)+1)
			out = append(out, st.Boards[:idx]...)
			out = append(out, tempsBoard())
			out = append(out, st.Boards[idx:]...)
			st.Boards = out
		}
		st.Settings.DefaultsRev = 3
	}
	applyThermalDefaults(&st.Settings.Thermal)
	if len(st.Racks) == 0 {
		st.Racks = []Rack{{ID: "main", Name: "Main rack", Units: 24}}
	}
	if st.NameClaims == nil {
		st.NameClaims = map[string]string{}
	}
	// Forget enrollment codes a week after they expire.
	keep := st.Enrollments[:0]
	for _, e := range st.Enrollments {
		if time.Since(e.ExpiresAt) < 7*24*time.Hour || !e.UsedAt.IsZero() && time.Since(e.UsedAt) < 30*24*time.Hour {
			keep = append(keep, e)
		}
	}
	st.Enrollments = keep
	if st.Settings.DefaultBoard == "" || !hasBoard(st, st.Settings.DefaultBoard) {
		st.Settings.DefaultBoard = st.Boards[0].ID
	}
	n := &st.Notifications
	if n.DebounceSec == 0 {
		n.DebounceSec = 60
	}
	if n.CooldownSec == 0 {
		n.CooldownSec = 1800
	}
	if n.Scope == "" {
		n.Scope = "adapters"
	}
	if n.MinSeverity == "" {
		n.MinSeverity = "warning"
	}
	// Drop expired sessions.
	now := time.Now()
	live := st.Sessions[:0]
	for _, ss := range st.Sessions {
		if ss.ExpiresAt.After(now) {
			live = append(live, ss)
		}
	}
	st.Sessions = live
}

func hasBoard(st *State, id string) bool {
	for _, b := range st.Boards {
		if b.ID == id {
			return true
		}
	}
	return false
}

// DefaultsRev is the current built-in defaults revision.
const DefaultsRev = 3

var defaultSummary = []string{"online", "alerts", "ambient", "humidity", "hottest", "ups"}

func applyThermalDefaults(t *ThermalConfig) {
	if t.RetentionHours <= 0 {
		t.RetentionHours = 24
	}
	if t.RetentionHours > 168 {
		t.RetentionHours = 168
	}
	if t.SampleIntervalSec <= 0 {
		t.SampleIntervalSec = 60
	}
	if t.SampleIntervalSec < 10 {
		t.SampleIntervalSec = 10
	}
	if t.SampleIntervalSec > 600 {
		t.SampleIntervalSec = 600
	}
	if t.DefaultWindowHours <= 0 {
		t.DefaultWindowHours = 24
	}
	if t.DefaultWindowHours > t.RetentionHours {
		t.DefaultWindowHours = t.RetentionHours
	}
	if t.DefaultMode != "simple" && t.DefaultMode != "detail" {
		t.DefaultMode = "simple"
	}
	if t.GroupBy != "device" && t.GroupBy != "role" && t.GroupBy != "overlay" {
		t.GroupBy = "device"
	}
	if t.IncludeDrives == nil {
		t.IncludeDrives = BoolPtr(true)
	}
	if t.ShowThresholds == nil {
		t.ShowThresholds = BoolPtr(true)
	}
	if t.TVCycleBoards == nil {
		t.TVCycleBoards = BoolPtr(true)
	}
	if t.TVRotateSec <= 0 {
		t.TVRotateSec = 25
	}
	if len(t.TVCycleList) == 0 {
		t.TVCycleList = []string{"rack", "overview", "temps"}
	}
}

func rackBoard() Board {
	return Board{ID: "rack", Name: "Rack", Mode: "auto", Layout: "rack", RackID: "main", Summary: defaultSummary, BuiltIn: true}
}

func tempsBoard() Board {
	return Board{ID: "temps", Name: "Temperatures", Mode: "auto", Layout: "temps", RotateS: 25, Summary: defaultSummary, BuiltIn: true}
}

func servicesBoard() Board {
	return Board{ID: "services", Name: "Services", Mode: "auto", Filter: BoardFilter{Kinds: []string{"service"}}, Summary: defaultSummary, BuiltIn: true}
}

// DefaultBoards are the out-of-box pages.
func DefaultBoards() []Board {
	sum := defaultSummary
	return []Board{
		rackBoard(),
		{ID: "overview", Name: "Overview", Mode: "auto", Summary: sum, RotateS: 20, BuiltIn: true},
		tempsBoard(),
		{ID: "servers", Name: "Servers", Mode: "auto", Filter: BoardFilter{Kinds: []string{"server", "bmc"}}, Summary: sum, BuiltIn: true},
		{ID: "storage", Name: "Storage", Mode: "auto", Filter: BoardFilter{Kinds: []string{"storage"}}, Summary: sum, BuiltIn: true},
		{ID: "network", Name: "Network", Mode: "auto", Filter: BoardFilter{Kinds: []string{"network"}}, Summary: sum, BuiltIn: true},
		{ID: "power", Name: "Power & Environment", Mode: "auto", Filter: BoardFilter{Kinds: []string{"ups", "environment"}}, Summary: sum, BuiltIn: true},
		servicesBoard(),
		{ID: "alerts", Name: "Alerts", Mode: "auto", Filter: BoardFilter{Problems: true}, Summary: sum, BuiltIn: true},
	}
}
