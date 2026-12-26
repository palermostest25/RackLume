// SPDX-License-Identifier: MIT

// Package engine runs integrations, merges their devices with operator
// overrides and computes the health that every view displays. It is the only
// place health is decided, so TV, desktop and mobile always agree.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/demo"
	"github.com/palermostest25/RackLume/internal/store"
)

// IntegrationStatus is the operational state of one integration.
type IntegrationStatus struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Name        string    `json:"name"`
	Enabled     bool      `json:"enabled"`
	LastAttempt time.Time `json:"lastAttempt"`
	LastSuccess time.Time `json:"lastSuccess"`
	LastError   string    `json:"lastError,omitempty"`
	Devices     int       `json:"devices"`
	DurationMs  int64     `json:"durationMs"`
}

// View is one composed snapshot.
type View struct {
	Version      uint64              `json:"version"`
	At           time.Time           `json:"at"`
	Demo         bool                `json:"demo"`
	Devices      []model.Device      `json:"devices"` // visible, ordered
	Hidden       []model.Device      `json:"-"`       // hidden by operator
	Merged       []model.Device      `json:"-"`       // merged into another device
	Integrations []IntegrationStatus `json:"integrations"`
}

type runner struct {
	cancel context.CancelFunc
	hash   string
	mu     sync.Mutex
	status IntegrationStatus
	devs   []model.Device
	src    sources.Source
	cmdAt  time.Time // when the last command finished
}

// Engine is the composition root for live data.
type Engine struct {
	st *store.Store
	lg *slog.Logger

	mu      sync.Mutex
	runners map[string]*runner
	demo    *runner
	view    *View
	version uint64
	hist    *History
	temps   *TempHistory
	subs    map[chan struct{}]struct{}
	kick    chan struct{}
	onView  []func(*View)
}

// New creates an engine; call Run to start it.
func New(st *store.Store, lg *slog.Logger) *Engine {
	thCfg := st.Get().Settings.Thermal
	retH := thCfg.RetentionHours
	if retH <= 0 {
		retH = 24
	}
	stepS := thCfg.SampleIntervalSec
	if stepS <= 0 {
		stepS = 60
	}
	maxPts := (retH * 3600) / stepS
	if maxPts < 240 {
		maxPts = 240
	}
	e := &Engine{
		st:      st,
		lg:      lg,
		runners: map[string]*runner{},
		hist:    NewHistory(maxPts, time.Duration(stepS)*time.Second),
		temps:   NewTempHistory(retH, stepS, thCfg.IncludeDrivesOn()),
		subs:    map[chan struct{}]struct{}{},
		kick:    make(chan struct{}, 1),
	}
	e.view = &View{At: time.Now()}
	now := time.Now()
	e.hist.Load(e.historyPath(), now)
	e.temps.Load(e.tempHistoryPath(), now)
	st.OnChange(func() { e.Kick() })
	return e
}

// OnView registers a callback for each new composed view (alerts).
func (e *Engine) OnView(f func(*View)) { e.onView = append(e.onView, f) }

// Kick requests a reconcile + recompose soon.
func (e *Engine) Kick() {
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

// Run reconciles runners and recomposes until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	save := time.NewTicker(5 * time.Minute)
	defer save.Stop()
	e.reconcile(ctx)
	e.compose()
	for {
		select {
		case <-ctx.Done():
			e.saveHistory()
			e.mu.Lock()
			for _, r := range e.runners {
				r.cancel()
			}
			if e.demo != nil {
				e.demo.cancel()
			}
			e.mu.Unlock()
			return
		case <-e.kick:
			e.reconcile(ctx)
			e.compose()
		case <-tick.C:
			e.compose()
		case <-save.C:
			e.saveHistory()
		}
	}
}

func (e *Engine) historyPath() string {
	if e.st == nil || e.st.Dir() == "" {
		return ""
	}
	return filepath.Join(e.st.Dir(), "history.json")
}

func (e *Engine) tempHistoryPath() string {
	if e.st == nil || e.st.Dir() == "" {
		return ""
	}
	return filepath.Join(e.st.Dir(), "temp-history.json.gz")
}

func (e *Engine) saveHistory() {
	if p := e.historyPath(); p != "" {
		if err := e.hist.Save(p); err != nil {
			e.lg.Warn("save history", "err", err)
		}
	}
	if p := e.tempHistoryPath(); p != "" {
		if err := e.temps.Save(p); err != nil {
			e.lg.Warn("save temp history", "err", err)
		}
	}
}

func integrationHash(in store.Integration, sec *store.Secrets) string {
	h := sha256.New()
	b, _ := json.Marshal(in)
	h.Write(b)
	if spec, ok := sources.Get(in.Type); ok {
		for _, f := range spec.Fields {
			if f.Secret {
				h.Write([]byte(f.Key + "=" + sec.Get(in.ID, f.Key) + ";"))
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (e *Engine) reconcile(ctx context.Context) {
	st := e.st.Get()
	thCfg := st.Settings.Thermal
	if thCfg.RetentionHours > 0 && thCfg.SampleIntervalSec > 0 {
		maxPts := (thCfg.RetentionHours * 3600) / thCfg.SampleIntervalSec
		if maxPts < 240 {
			maxPts = 240
		}
		e.hist.Configure(maxPts, time.Duration(thCfg.SampleIntervalSec)*time.Second)
		e.temps.Configure(thCfg.RetentionHours, thCfg.SampleIntervalSec, thCfg.IncludeDrivesOn())
	}
	sec := e.st.Secrets()
	e.mu.Lock()
	defer e.mu.Unlock()
	want := map[string]store.Integration{}
	for _, in := range st.Integrations {
		if in.Enabled {
			want[in.ID] = in
		}
	}
	for id, r := range e.runners {
		in, ok := want[id]
		if !ok || integrationHash(in, sec) != r.hash {
			r.cancel()
			delete(e.runners, id)
		}
	}
	for id, in := range want {
		if _, ok := e.runners[id]; ok {
			continue
		}
		in := in
		src, err := sources.Build(in.Type, in.ID, in.Config, func(f string) string { return sec.Get(in.ID, f) })
		rctx, cancel := context.WithCancel(ctx)
		r := &runner{cancel: cancel, hash: integrationHash(in, sec), status: IntegrationStatus{ID: in.ID, Type: in.Type, Name: in.Name, Enabled: true}}
		e.runners[id] = r
		if err != nil {
			r.status.LastError = "configuration: " + err.Error()
			continue
		}
		r.src = src
		interval := time.Duration(in.IntervalSec) * time.Second
		if interval <= 0 {
			if spec, ok := sources.Get(in.Type); ok {
				interval = time.Duration(spec.Interval) * time.Second
			} else {
				interval = 30 * time.Second
			}
		}
		go e.loop(rctx, r, src, interval)
	}
	demoOn := st.Settings.DemoMode == "on" || (st.Settings.DemoMode == "auto" && len(st.Integrations) == 0)
	if demoOn && e.demo == nil {
		rctx, cancel := context.WithCancel(ctx)
		src := demo.New()
		e.demo = &runner{cancel: cancel, src: src, status: IntegrationStatus{ID: "demo", Type: "demo", Name: "Demo data", Enabled: true}}
		go e.loop(rctx, e.demo, src, 5*time.Second)
	} else if !demoOn && e.demo != nil {
		e.demo.cancel()
		e.demo = nil
	}
}

func (e *Engine) loop(ctx context.Context, r *runner, src sources.Source, interval time.Duration) {
	// Small jitter so many integrations don't poll in lockstep.
	select {
	case <-time.After(time.Duration(rand.Int63n(int64(time.Second)))):
	case <-ctx.Done():
		return
	}
	for {
		timeout := interval
		if timeout > 30*time.Second {
			timeout = 30 * time.Second
		}
		if timeout < 5*time.Second {
			timeout = 5 * time.Second
		}
		pctx, cancel := context.WithTimeout(ctx, timeout)
		t0 := time.Now()
		devs, err := src.Poll(pctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		r.status.LastAttempt = t0
		r.status.DurationMs = time.Since(t0).Milliseconds()
		if err != nil {
			if r.status.LastError != err.Error() {
				e.lg.Warn("integration poll failed", "integration", r.status.ID, "type", r.status.Type, "err", err)
			}
			r.status.LastError = err.Error()
			// Keep the previous devices: their LastSeen ages naturally, so
			// they turn stale and then offline instead of vanishing.
		} else {
			if r.status.LastError != "" {
				e.lg.Info("integration recovered", "integration", r.status.ID)
			}
			r.status.LastError = ""
			r.status.LastSuccess = time.Now()
			// A poll that began before a command finished may carry the
			// state from before it: wait for the next one.
			if !r.cmdAt.After(t0) {
				r.devs = devs
			}
			r.status.Devices = len(devs)
		}
		r.mu.Unlock()
		e.Kick()
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Errors that are the caller's fault, not the controller's.
var (
	ErrNoCooler   = errors.New("this device has no cooler to control")
	ErrBadCommand = errors.New("command must be on, off or auto")
	ErrBadRun     = errors.New("a timed run must be on, for 30 minutes to 24 hours")
	ErrBadRule    = errors.New("nothing to change")
	ErrTooOld     = errors.New("this RackPilot is too old for that: update it")
)

// Command sends on/off/auto for the cooler of a device to the system that owns
// it. runSec > 0 limits an "on" to that long.
func (e *Engine) Command(ctx context.Context, deviceID, command string, runSec int) (*model.Cooler, error) {
	switch command {
	case sources.CommandOn, sources.CommandOff, sources.CommandAuto:
	default:
		return nil, ErrBadCommand
	}
	if runSec != 0 && (command != sources.CommandOn || runSec < sources.MinRunSec || runSec > sources.MaxRunSec) {
		return nil, ErrBadRun
	}
	return e.control(deviceID, func(c *model.Cooler, ctl sources.Controller) (model.Device, error) {
		if !c.CanControl {
			return model.Device{}, errors.New("this cooler does not accept commands right now")
		}
		if runSec > 0 && !c.CanTimer {
			return model.Device{}, ErrTooOld
		}
		return ctl.Command(ctx, c.RemoteID, command, runSec)
	})
}

// SetCoolerRule changes the automatic rule of a device's cooler.
func (e *Engine) SetCoolerRule(ctx context.Context, deviceID string, rule sources.CoolerRule) (*model.Cooler, error) {
	if rule == (sources.CoolerRule{}) {
		return nil, ErrBadRule
	}
	return e.control(deviceID, func(c *model.Cooler, ctl sources.Controller) (model.Device, error) {
		if !c.CanConfigure {
			return model.Device{}, ErrTooOld
		}
		return ctl.SetRule(ctx, c.RemoteID, rule)
	})
}

// control runs one change and shows the state that was read back right away.
func (e *Engine) control(deviceID string, change func(*model.Cooler, sources.Controller) (model.Device, error)) (*model.Cooler, error) {
	d, ok := e.View().Lookup(deviceID)
	if !ok || d.Cooler == nil {
		return nil, ErrNoCooler
	}
	e.mu.Lock()
	r := e.runners[d.Cooler.Integration]
	if r == nil && d.Demo {
		r = e.demo
	}
	e.mu.Unlock()
	if r == nil {
		return nil, ErrNoCooler
	}
	ctl, ok := r.src.(sources.Controller)
	if !ok {
		return nil, ErrNoCooler
	}
	nd, err := change(d.Cooler, ctl)
	r.mu.Lock()
	r.cmdAt = time.Now()
	if err == nil {
		// Composed views share the old slice: replace it, don't edit it.
		devs := append([]model.Device(nil), r.devs...)
		for i := range devs {
			if devs[i].ID == nd.ID {
				devs[i] = nd
			}
		}
		r.devs = devs
	}
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	e.Kick()
	return nd.Cooler, nil
}

// View returns the current composed view.
func (e *Engine) View() *View {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.view
}

// History returns history points for a device.
func (e *Engine) History(id string) []Point { return e.hist.Get(id) }

// HistorySince returns history points for a device since sinceUnix.
func (e *Engine) HistorySince(id string, sinceUnix int64) []Point {
	return e.hist.GetSince(id, sinceUnix)
}

// QueryTemps returns logged rack-wide temperature series for line graphs.
func (e *Engine) QueryTemps(q TempQuery) TempQueryResult {
	if len(q.ExcludeDevices) == 0 && e.st != nil {
		st := e.st.Get()
		excl := map[string]bool{}
		for id, o := range st.Overrides {
			if o != nil && (o.MergeInto != "" || o.Hidden) {
				excl[id] = true
			}
		}
		for _, m := range e.View().Merged {
			excl[m.ID] = true
		}
		q.ExcludeDevices = excl
	}
	return e.temps.Query(q, time.Now())
}

// Spark returns recent per-metric samples for card sparklines.
func (e *Engine) Spark(id string, n int) map[string][]float64 { return e.hist.Spark(id, n) }

// Subscribe returns a channel signalled when the view changes.
func (e *Engine) Subscribe() (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	e.mu.Lock()
	e.subs[ch] = struct{}{}
	e.mu.Unlock()
	return ch, func() {
		e.mu.Lock()
		delete(e.subs, ch)
		e.mu.Unlock()
	}
}

func (e *Engine) compose() {
	st := e.st.Get()
	e.mu.Lock()
	var all []model.Device
	var statuses []IntegrationStatus
	isDemo := e.demo != nil && (st.Settings.DemoMode == "on" || len(st.Integrations) == 0)
	ids := make([]string, 0, len(e.runners))
	for id := range e.runners {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r := e.runners[id]
		r.mu.Lock()
		statuses = append(statuses, r.status)
		if !isDemo {
			all = append(all, r.devs...)
		}
		r.mu.Unlock()
	}
	if isDemo {
		e.demo.mu.Lock()
		all = append(all, e.demo.devs...)
		statuses = append(statuses, e.demo.status)
		e.demo.mu.Unlock()
	}
	// Include disabled integrations in status for the admin UI.
	for _, in := range st.Integrations {
		if !in.Enabled {
			statuses = append(statuses, IntegrationStatus{ID: in.ID, Type: in.Type, Name: in.Name})
		}
	}
	prevVersion := e.version
	e.mu.Unlock()

	now := time.Now()
	visible, hidden, merged := Compose(all, st, now)
	for _, d := range visible {
		e.hist.Add(d, now)
		if !isMergeSource(d, st.Overrides) {
			e.temps.Add(d, now)
		}
	}
	v := &View{At: now, Demo: isDemo, Devices: visible, Hidden: hidden, Merged: merged, Integrations: statuses}

	e.mu.Lock()
	changed := e.view == nil || viewKey(e.view) != viewKey(v)
	if changed {
		e.version = prevVersion + 1
	}
	v.Version = e.version
	e.view = v
	subs := make([]chan struct{}, 0, len(e.subs))
	for ch := range e.subs {
		subs = append(subs, ch)
	}
	cbs := e.onView
	e.mu.Unlock()
	for _, f := range cbs {
		f(v)
	}
	if changed {
		for _, ch := range subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

func isMergeSource(d model.Device, ov map[string]*store.DeviceOverride) bool {
	if o := ov[d.ID]; o != nil && o.MergeInto != "" {
		return true
	}
	for _, a := range d.Aliases {
		if o := ov[a]; o != nil && o.MergeInto != "" {
			return true
		}
	}
	return false
}

// viewKey fingerprints the parts of a view clients render. Device ages are
// rendered client-side from LastSeen, so pure clock advance isn't a change.
func viewKey(v *View) string {
	h := sha256.New()
	b, _ := json.Marshal(struct {
		D []model.Device
		I []IntegrationStatus
		X bool
	}{v.Devices, v.Integrations, v.Demo})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// Lookup finds a device (visible, hidden or merged) by ID or alias.
func (v *View) Lookup(id string) (*model.Device, bool) {
	for _, set := range [][]model.Device{v.Devices, v.Hidden, v.Merged} {
		for i := range set {
			if set[i].ID == id {
				return &set[i], true
			}
			for _, a := range set[i].Aliases {
				if a == id {
					return &set[i], true
				}
			}
		}
	}
	return nil, false
}

// SuggestMerges proposes operator-confirmed merges (never applied
// automatically): a non-Pulse device whose serial, machine ID, hostname or IP
// matches a Pulse host.
func SuggestMerges(v *View) []Suggestion {
	var out []Suggestion
	all := append(append([]model.Device{}, v.Devices...), v.Hidden...)
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if i := strings.Index(s, "."); i > 0 {
			s = s[:i]
		}
		return s
	}
	for _, a := range all {
		if strings.HasPrefix(a.ID, "pulse:") || a.Demo {
			continue
		}
		for _, b := range all {
			if !strings.HasPrefix(b.ID, "pulse:") || b.Kind != model.KindServer && b.Kind != model.KindStorage {
				continue
			}
			why := ""
			switch {
			case a.Serial != "" && a.Serial == b.Serial:
				why = "matching serial number"
			case a.MachineID != "" && strings.EqualFold(a.MachineID, b.MachineID):
				why = "matching machine ID"
			default:
				for _, ha := range a.Hostnames {
					for _, hb := range append(b.Hostnames, b.Name) {
						if ha != "" && norm(ha) == norm(hb) {
							why = "matching hostname " + norm(ha) + " (confirm it is the same machine)"
						}
					}
				}
			}
			if why != "" {
				out = append(out, Suggestion{From: a.ID, FromName: a.Name, Into: b.ID, IntoName: b.Name, Why: why})
			}
		}
	}
	return out
}

// Suggestion is a proposed merge.
type Suggestion struct {
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Into     string `json:"into"`
	IntoName string `json:"intoName"`
	Why      string `json:"why"`
}
