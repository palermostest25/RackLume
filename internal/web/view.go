// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
)

// CardDevice is the compact device shape sent to wallboards (a few hundred
// bytes each). Hidden sensors, facts and aliases stay server-side; the detail
// endpoint returns everything.
type CardDevice struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Kind     model.Kind        `json:"kind"`
	Subtitle string            `json:"subtitle,omitempty"`
	Icon     string            `json:"icon,omitempty"`
	Location string            `json:"location,omitempty"`
	Status   model.Status      `json:"status"`
	Reasons  []model.Reason    `json:"reasons,omitempty"`
	LastSeen time.Time         `json:"lastSeen"`
	CPU      *float64          `json:"cpu,omitempty"`
	CPUCount int               `json:"cpuCount,omitempty"`
	Memory   *model.Usage      `json:"memory,omitempty"`
	Temps    []model.Sensor    `json:"temps,omitempty"`
	Primary  string            `json:"primary,omitempty"`
	GPUs     []model.GPU       `json:"gpus,omitempty"`
	Volumes  []model.Volume    `json:"volumes,omitempty"`
	MoreVols int               `json:"moreVolumes,omitempty"`
	Disks    *DiskSummary      `json:"disks,omitempty"`
	UPS      *model.UPS        `json:"ups,omitempty"`
	Network  *model.Network    `json:"network,omitempty"`
	Fans     *FanSummary       `json:"fans,omitempty"`
	PowerW   *float64          `json:"powerW,omitempty"`
	Humidity *float64          `json:"humidity,omitempty"`
	Guests   *model.GuestCount `json:"guests,omitempty"`
	UptimeS  float64           `json:"uptimeSec,omitempty"`
	Demo     bool              `json:"demo,omitempty"`
	Wide     bool              `json:"wide,omitempty"`
	Metrics  []string          `json:"metrics,omitempty"`
}

// DiskSummary is the overview's disk line: count, hottest and problems.
type DiskSummary struct {
	Count    int      `json:"count"`
	Hottest  *float64 `json:"hottest,omitempty"`
	Problems int      `json:"problems"`
}

// FanSummary summarises fans for the card.
type FanSummary struct {
	Count int      `json:"count"`
	Min   *float64 `json:"min,omitempty"`
	Unit  string   `json:"unit"`
	Bad   int      `json:"bad"`
}

func card(d model.Device, o *store.DeviceOverride, opts store.CardOptions) CardDevice {
	c := CardDevice{ID: d.ID, Name: d.Name, Kind: d.Kind, Subtitle: d.Subtitle, Icon: d.Icon, Location: d.Location, Status: d.Status, Reasons: d.Reasons,
		LastSeen: d.LastSeen, CPU: d.CPU, CPUCount: d.CPUCount, Memory: d.Memory, Primary: d.Primary, GPUs: d.GPUs, UPS: d.UPS, Network: d.Network,
		Guests: d.Guests, UptimeS: d.UptimeS, Demo: d.Demo, Wide: opts.Wide, Metrics: opts.Metrics}
	if len(c.Reasons) > 4 {
		c.Reasons = c.Reasons[:4]
	}
	for _, s := range d.Temps {
		if !s.Hidden && s.Role != model.RoleDisk {
			c.Temps = append(c.Temps, s)
		}
	}
	max := 3
	if o != nil && o.MaxVolumes > 0 {
		max = o.MaxVolumes
	}
	if len(d.Volumes) > max {
		c.Volumes = d.Volumes[:max]
		c.MoreVols = len(d.Volumes) - max
	} else {
		c.Volumes = d.Volumes
	}
	if len(d.Disks) > 0 {
		ds := &DiskSummary{Count: len(d.Disks)}
		for _, dk := range d.Disks {
			if dk.Temperature != nil && (ds.Hottest == nil || *dk.Temperature > *ds.Hottest) {
				v := *dk.Temperature
				ds.Hottest = &v
			}
			if dk.Status == model.StatusWarning || dk.Status == model.StatusCritical {
				ds.Problems++
			}
		}
		c.Disks = ds
	}
	if len(d.Fans) > 0 {
		fs := &FanSummary{}
		for _, f := range d.Fans {
			if f.Hidden {
				continue
			}
			fs.Count++
			fs.Unit = f.Unit
			if !f.Valid || f.Value == nil {
				fs.Bad++
				continue
			}
			if fs.Min == nil || *f.Value < *fs.Min {
				v := *f.Value
				fs.Min = &v
			}
		}
		if fs.Count > 0 {
			c.Fans = fs
		}
	}
	var pw float64
	for _, p := range d.Power {
		if p.Valid && p.Value != nil && !strings.Contains(p.Label, "Memory") && !strings.Contains(p.Label, "CPU package") {
			pw += *p.Value
			c.PowerW = &pw
		}
	}
	for _, s := range d.Other {
		if s.Role == "humidity" && s.Valid && s.Value != nil {
			v := *s.Value
			c.Humidity = &v
		}
	}
	return c
}

// Summary is the wallboard's top strip.
type Summary struct {
	Total    int           `json:"total"`
	Online   int           `json:"online"`
	Warning  int           `json:"warning"`
	Critical int           `json:"critical"`
	Stale    int           `json:"stale"`
	Offline  int           `json:"offline"`
	Ambient  *Reading      `json:"ambient,omitempty"`
	Humidity *Reading      `json:"humidity,omitempty"`
	Hottest  *Reading      `json:"hottest,omitempty"`
	UPS      *UPSReading   `json:"ups,omitempty"`
	Problems []ProblemItem `json:"problems,omitempty"`
}

// Reading is one summary value.
type Reading struct {
	Label    string       `json:"label"`
	Value    float64      `json:"value"`
	Unit     string       `json:"unit"`
	Status   model.Status `json:"status"`
	DeviceID string       `json:"deviceId,omitempty"`
	Stale    bool         `json:"stale,omitempty"`
}

// UPSReading summarises the main UPS.
type UPSReading struct {
	Name     string       `json:"name"`
	Text     string       `json:"text"`
	Charge   *float64     `json:"charge,omitempty"`
	Runtime  *float64     `json:"runtimeSec,omitempty"`
	Status   model.Status `json:"status"`
	DeviceID string       `json:"deviceId"`
}

// ProblemItem feeds the persistent warning banner.
type ProblemItem struct {
	DeviceID string       `json:"deviceId"`
	Name     string       `json:"name"`
	Status   model.Status `json:"status"`
	Text     string       `json:"text"`
}

func summarize(devs []model.Device, b store.Board) Summary {
	s := Summary{Total: len(devs)}
	for _, d := range devs {
		switch d.Status {
		case model.StatusOffline:
			s.Offline++
		case model.StatusStale:
			s.Stale++
			s.Online++
		case model.StatusWarning:
			s.Warning++
			s.Online++
		case model.StatusCritical:
			s.Critical++
			s.Online++
		case model.StatusOK:
			s.Online++
		}
		if d.Status != model.StatusOK && d.Status != model.StatusUnknown {
			text := string(d.Status)
			if len(d.Reasons) > 0 {
				text = d.Reasons[0].Text
			}
			s.Problems = append(s.Problems, ProblemItem{DeviceID: d.ID, Name: d.Name, Status: d.Status, Text: text})
		}
	}
	sort.SliceStable(s.Problems, func(i, j int) bool { return s.Problems[i].Status.Rank() > s.Problems[j].Status.Rank() })

	find := func(id string) *model.Device {
		for i := range devs {
			if devs[i].ID == id {
				return &devs[i]
			}
			for _, a := range devs[i].Aliases {
				if a == id {
					return &devs[i]
				}
			}
		}
		return nil
	}
	// Ambient: configured device[/sensor], else first environment sensor,
	// else first BMC inlet.
	pick := func(d *model.Device, sensorID string, roles ...model.SensorRole) *Reading {
		for _, t := range d.Temps {
			if sensorID != "" && t.ID != sensorID {
				continue
			}
			for _, r := range roles {
				if (sensorID != "" || t.Role == r) && t.Valid && t.Value != nil {
					return &Reading{Label: t.Label, Value: *t.Value, Unit: "C", Status: model.Worst(t.Status, staleOf(d.Status)), DeviceID: d.ID, Stale: d.Status == model.StatusStale || d.Status == model.StatusOffline}
				}
			}
		}
		return nil
	}
	var envDev *model.Device
	if b.Ambient != "" {
		parts := strings.SplitN(b.Ambient, "/", 2)
		if d := find(parts[0]); d != nil {
			sid := ""
			if len(parts) == 2 {
				sid = parts[1]
			}
			s.Ambient = pick(d, sid, model.RoleAmbient, model.RoleInlet, model.RoleChassis)
			envDev = d
		}
	}
	if s.Ambient == nil {
		for i := range devs {
			if r := pick(&devs[i], "", model.RoleAmbient); r != nil {
				s.Ambient, envDev = r, &devs[i]
				break
			}
		}
	}
	if s.Ambient == nil {
		for i := range devs {
			if r := pick(&devs[i], "", model.RoleInlet); r != nil {
				s.Ambient = r
				break
			}
		}
	}
	hum := func(d *model.Device) *Reading {
		for _, o := range d.Other {
			if o.Role == "humidity" && o.Valid && o.Value != nil {
				return &Reading{Label: o.Label, Value: *o.Value, Unit: "%", Status: staleOf(d.Status), DeviceID: d.ID, Stale: d.Status == model.StatusStale || d.Status == model.StatusOffline}
			}
		}
		return nil
	}
	if envDev != nil {
		s.Humidity = hum(envDev)
	}
	if s.Humidity == nil {
		for i := range devs {
			if r := hum(&devs[i]); r != nil {
				s.Humidity = r
				break
			}
		}
	}
	// Hottest primary CPU/GPU reading among live devices.
	for _, d := range devs {
		if d.Status == model.StatusStale || d.Status == model.StatusOffline {
			continue
		}
		for _, t := range d.Temps {
			if t.ID == d.Primary && t.Valid && t.Value != nil && (t.Role == model.RoleCPU || t.Role == model.RoleGPU) {
				if s.Hottest == nil || *t.Value > s.Hottest.Value {
					s.Hottest = &Reading{Label: d.Name, Value: *t.Value, Unit: "C", Status: t.Status, DeviceID: d.ID}
				}
			}
		}
	}
	var ups *model.Device
	if b.UPS != "" {
		ups = find(b.UPS)
	}
	if ups == nil {
		for i := range devs {
			if devs[i].UPS != nil {
				ups = &devs[i]
				break
			}
		}
	}
	if ups != nil && ups.UPS != nil {
		s.UPS = &UPSReading{Name: ups.Name, Text: ups.UPS.StatusText, Charge: ups.UPS.Charge, Runtime: ups.UPS.RuntimeSec, Status: ups.Status, DeviceID: ups.ID}
	}
	return s
}

func staleOf(s model.Status) model.Status {
	if s == model.StatusStale || s == model.StatusOffline {
		return s
	}
	return model.StatusOK
}

// boardDevices resolves which devices a board shows, in order.
func boardDevices(b store.Board, devs []model.Device) []model.Device {
	match := func(d model.Device) bool {
		if b.Filter.Problems && d.Status == model.StatusOK {
			return false
		}
		if len(b.Filter.Kinds) == 0 {
			return true
		}
		for _, k := range b.Filter.Kinds {
			if string(d.Kind) == k {
				return true
			}
		}
		return false
	}
	byID := map[string]model.Device{}
	for _, d := range devs {
		byID[d.ID] = d
		for _, a := range d.Aliases {
			byID[a] = d
		}
	}
	var out []model.Device
	used := map[string]bool{}
	for _, id := range b.Devices {
		d, ok := byID[id]
		if !ok || used[d.ID] {
			continue
		}
		if b.Mode == "custom" || match(d) {
			out = append(out, d)
			used[d.ID] = true
		}
	}
	if b.Mode == "custom" {
		return out
	}
	for _, d := range devs {
		if !used[d.ID] && match(d) {
			out = append(out, d)
			used[d.ID] = true
		}
	}
	return out
}

// ViewPayload is what /api/view and the SSE stream send.
type ViewPayload struct {
	Version  uint64         `json:"version"`
	At       time.Time      `json:"at"`
	Site     string         `json:"site"`
	Demo     bool           `json:"demo"`
	Settings PublicSettings `json:"settings"`
	Board    store.Board    `json:"board"`
	Boards   []BoardRef     `json:"boards"`
	Devices  []CardDevice   `json:"devices"`
	Summary  Summary        `json:"summary"`
	Display  *DisplayInfo   `json:"display,omitempty"`
	Role     string         `json:"role"`
	Sources  SourceHealth   `json:"sources"`
}

// PublicSettings are the settings wallboards need.
type PublicSettings struct {
	TempUnit string `json:"tempUnit"`
	Clock24h bool   `json:"clock24h"`
	Theme    string `json:"theme"`
}

// BoardRef is a board link.
type BoardRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DisplayInfo lets a paired screen react to remote commands.
type DisplayInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Command   string    `json:"command,omitempty"`
	CommandAt time.Time `json:"commandAt,omitempty"`
}

// SourceHealth tells viewers whether data collection itself is failing.
type SourceHealth struct {
	Total  int      `json:"total"`
	Failed []string `json:"failed,omitempty"`
}

func (s *Server) buildView(p *principal, boardID string) (*ViewPayload, error) {
	st := s.st.Get()
	v := s.eng.View()
	var disp *store.Display
	if p.Role == "display" {
		for i := range st.Displays {
			if st.Displays[i].ID == p.DisplayID {
				disp = &st.Displays[i]
			}
		}
		if boardID == "" && disp != nil {
			boardID = disp.Board
		}
	}
	if boardID == "" {
		boardID = st.Settings.DefaultBoard
	}
	var board *store.Board
	for i := range st.Boards {
		if st.Boards[i].ID == boardID {
			board = &st.Boards[i]
		}
	}
	if board == nil {
		board = &st.Boards[0]
	}
	out := &ViewPayload{Version: v.Version, At: v.At, Site: st.Settings.SiteName, Demo: v.Demo, Board: *board, Role: p.Role,
		Settings: PublicSettings{TempUnit: st.Settings.TempUnit, Clock24h: st.Settings.Clock24h, Theme: st.Settings.Theme}}
	for _, b := range st.Boards {
		out.Boards = append(out.Boards, BoardRef{ID: b.ID, Name: b.Name})
	}
	for _, d := range boardDevices(*board, v.Devices) {
		out.Devices = append(out.Devices, card(d, st.Overrides[d.ID], board.Cards[d.ID]))
	}
	if out.Devices == nil {
		out.Devices = []CardDevice{}
	}
	out.Summary = summarize(v.Devices, *board)
	if disp != nil {
		out.Display = &DisplayInfo{ID: disp.ID, Name: disp.Name, Command: disp.Command, CommandAt: disp.CommandAt}
	}
	for _, in := range v.Integrations {
		if !in.Enabled || in.Type == "demo" {
			continue
		}
		out.Sources.Total++
		if in.LastError != "" {
			out.Sources.Failed = append(out.Sources.Failed, in.Name)
		}
	}
	return out, nil
}

func (s *Server) touchDisplay(p *principal, r *http.Request) {
	if p.Role != "display" {
		return
	}
	s.dmu.Lock()
	last := s.dseen[p.DisplayID]
	if time.Since(last) < time.Minute {
		s.dmu.Unlock()
		return
	}
	s.dseen[p.DisplayID] = time.Now()
	s.dmu.Unlock()
	ip := clientIP(r, s.cfg.TrustProxy)
	ua := trunc(r.UserAgent(), 160)
	_ = s.st.Update(func(st *store.State) error {
		for i := range st.Displays {
			if st.Displays[i].ID == p.DisplayID {
				st.Displays[i].LastSeen = time.Now()
				st.Displays[i].LastIP = ip
				st.Displays[i].UserAgent = ua
			}
		}
		return nil
	})
}

func (s *Server) handleView(w http.ResponseWriter, r *http.Request) {
	p := s.who(r)
	s.touchDisplay(p, r)
	v, err := s.buildView(p, r.URL.Query().Get("board"))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, v)
}

// handleStream pushes the compact board view over Server-Sent Events. It
// reconnects automatically in every browser/WebView and passes cleanly
// through reverse proxies and Cloudflare Tunnel.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	p := s.who(r)
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, cancel := s.eng.Subscribe()
	defer cancel()
	stCh := make(chan struct{}, 1)
	unsub := s.st.OnChange(func() {
		select {
		case stCh <- struct{}{}:
		default:
		}
	})
	defer unsub()
	board := r.URL.Query().Get("board")
	var lastKey string
	send := func() bool {
		// Re-check authorisation on every push: a revoked display or
		// logged-out session stops receiving data immediately.
		if s.who(r) == nil {
			fmt.Fprint(w, "event: unauthorized\ndata: {}\n\n")
			fl.Flush()
			return false
		}
		s.touchDisplay(p, r)
		v, err := s.buildView(p, board)
		if err != nil {
			return true
		}
		b, _ := json.Marshal(v)
		k := string(b)
		if k == lastKey {
			return true
		}
		lastKey = k
		fmt.Fprintf(w, "event: view\ndata: %s\n\n", b)
		fl.Flush()
		return true
	}
	fmt.Fprint(w, "retry: 3000\n\n")
	if !send() {
		return
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-stCh:
			if !send() {
				return
			}
		case <-ping.C:
			fmt.Fprintf(w, "event: ping\ndata: {\"at\":%d}\n\n", time.Now().Unix())
			fl.Flush()
		}
	}
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v := s.eng.View()
	d, ok := v.Lookup(id)
	if !ok {
		writeErr(w, 404, "device not found")
		return
	}
	st := s.st.Get()
	names := map[string]string{}
	for _, in := range st.Integrations {
		names[in.ID] = in.Name
	}
	srcs := make([]map[string]any, 0, len(d.Sources))
	for _, sr := range d.Sources {
		srcs = append(srcs, map[string]any{"integration": names[sr.Integration], "type": sr.Type, "detail": sr.Detail, "lastSeen": sr.LastSeen})
	}
	link := ""
	if strings.HasPrefix(d.ID, "pulse:") {
		link = st.Settings.PulsePublicURL
	}
	writeJSON(w, 200, map[string]any{"device": d, "history": s.eng.History(d.ID), "sources": srcs, "link": link, "demo": v.Demo})
}

var _ = engine.Point{}
