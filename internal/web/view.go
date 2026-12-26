// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/store"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// CardDevice is the compact device shape sent to wallboards (a few hundred
// bytes each). Hidden sensors, facts and aliases stay server-side; the detail
// endpoint returns everything.
type CardDevice struct {
	model.Device
	MoreVols    int                  `json:"moreVolumes,omitempty"`
	DiskSummary *DiskSummary         `json:"diskSummary,omitempty"`
	FanSummary  *FanSummary          `json:"fanSummary,omitempty"`
	PowerW      *float64             `json:"powerW,omitempty"`
	Humidity    *float64             `json:"humidity,omitempty"`
	Wide        bool                 `json:"wide,omitempty"`
	Metrics     []string             `json:"metrics,omitempty"`
	Spark       map[string][]float64 `json:"spark,omitempty"`
	MoreGuests  int                  `json:"moreGuests,omitempty"`
	// GuestDots / AppDots encode every VM+CT / container as one status
	// character (r running, u unhealthy, p paused, s stopped) so a tile can
	// draw all of them without shipping the full list.
	GuestDots string `json:"guestDots,omitempty"`
	AppDots   string `json:"appDots,omitempty"`
}

func dotOf(status string) byte {
	switch status {
	case "running":
		return 'r'
	case "unhealthy", "attention":
		return 'u'
	case "paused":
		return 'p'
	}
	return 's'
}

// DiskSummary condenses physical disks for compact tiles.
type DiskSummary struct {
	Count    int      `json:"count"`
	Hottest  *float64 `json:"hottest,omitempty"`
	Problems int      `json:"problems"`
}

// FanSummary condenses fans for compact tiles.
type FanSummary struct {
	Count int      `json:"count"`
	Min   *float64 `json:"min,omitempty"`
	Unit  string   `json:"unit"`
	Bad   int      `json:"bad"`
}

const cardGuests = 12

func card(d model.Device, o *store.DeviceOverride, opts store.CardOptions) CardDevice {
	c := CardDevice{Device: d, Wide: opts.Wide, Metrics: opts.Metrics}
	c.Temps = nil
	for _, s := range d.Temps {
		if !s.Hidden {
			c.Temps = append(c.Temps, s)
		}
	}
	c.Fans, c.Power, c.Other = visible(d.Fans), visible(d.Power), visible(d.Other)
	if o != nil && o.MaxVolumes > 0 && len(d.Volumes) > o.MaxVolumes {
		c.Volumes = d.Volumes[:o.MaxVolumes]
		c.MoreVols = len(d.Volumes) - o.MaxVolumes
	}
	var gd, ad []byte
	for _, g := range d.GuestList {
		if g.Type == "vm" || g.Type == "ct" {
			gd = append(gd, dotOf(g.Status))
		} else {
			ad = append(ad, dotOf(g.Status))
		}
	}
	c.GuestDots, c.AppDots = string(gd), string(ad)
	if len(c.GuestList) > cardGuests {
		// Keep every guest that is not simply running (up to 20) so a tile
		// can name what is down, then the busiest running ones.
		var odd, run []model.Guest
		for _, g := range d.GuestList {
			if g.Status == "running" {
				run = append(run, g)
			} else if len(odd) < 20 {
				odd = append(odd, g)
			}
		}
		keep := odd
		if n := cardGuests - len(odd); n > 0 {
			if n > len(run) {
				n = len(run)
			}
			keep = append(keep, run[:n]...)
		}
		c.MoreGuests = len(d.GuestList) - len(keep)
		c.GuestList = keep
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
		c.DiskSummary = ds
	}
	if len(c.Fans) > 0 {
		fs := &FanSummary{}
		for _, f := range c.Fans {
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
		c.FanSummary = fs
	}
	var pw float64
	for _, p := range c.Power {
		if p.Valid && p.Value != nil && p.Unit == "W" && !strings.Contains(p.Label, "Memory") && !strings.Contains(p.Label, "CPU") {
			pw += *p.Value
			c.PowerW = &pw
		}
	}
	for _, s := range c.Other {
		if s.Role == "humidity" && s.Valid && s.Value != nil {
			v := *s.Value
			c.Humidity = &v
		}
	}
	return c
}

func visible(in []model.Sensor) []model.Sensor {
	var out []model.Sensor
	for _, s := range in {
		if !s.Hidden {
			out = append(out, s)
		}
	}
	return out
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
	// Thermal is one row per device that reports any temperature: the
	// wallboard's always-visible temperature strip.
	Thermal []ThermalRow `json:"thermal,omitempty"`
	WAN     *WANReading  `json:"wan,omitempty"`
	Cooler  *CoolerState `json:"cooler,omitempty"`
}

// CoolerState is the rack cooler in the top strip. On is null when the state
// is not known right now.
type CoolerState struct {
	DeviceID string       `json:"deviceId"`
	Name     string       `json:"name"`
	On       *bool        `json:"on"`
	Mode     string       `json:"mode"`
	PowerW   *float64     `json:"powerW,omitempty"`
	Status   model.Status `json:"status"`
}

// TempPoint is one temperature with the thresholds that colour it.
type TempPoint struct {
	Label  string       `json:"label"`
	Value  float64      `json:"value"`
	Warn   *float64     `json:"warn,omitempty"`
	Crit   *float64     `json:"crit,omitempty"`
	Status model.Status `json:"status"`
}

// ThermalRow summarises a device's temperatures.
type ThermalRow struct {
	DeviceID string       `json:"deviceId"`
	Name     string       `json:"name"`
	Kind     model.Kind   `json:"kind"`
	Status   model.Status `json:"status"`
	Stale    bool         `json:"stale,omitempty"`
	CPU      *TempPoint   `json:"cpu,omitempty"`   // hottest CPU/GPU package
	Disk     *TempPoint   `json:"disk,omitempty"`  // hottest drive
	Disks    int          `json:"disks,omitempty"` // drives with a reading
	Air      *TempPoint   `json:"air,omitempty"`   // ambient / inlet / board / device
}

// WANReading is the Internet connection as seen by the gateway.
type WANReading struct {
	DeviceID  string       `json:"deviceId"`
	Name      string       `json:"name"`
	State     string       `json:"state"`
	IP        string       `json:"ip,omitempty"`
	ISP       string       `json:"isp,omitempty"`
	LatencyMs *float64     `json:"latencyMs,omitempty"`
	InBps     *float64     `json:"inBps,omitempty"`
	OutBps    *float64     `json:"outBps,omitempty"`
	Clients   *int         `json:"clients,omitempty"`
	Status    model.Status `json:"status"`
}

func tempPoint(label string, v float64, warn, crit *float64, st model.Status) *TempPoint {
	if st == "" {
		st = model.StatusOK
		if crit != nil && v >= *crit {
			st = model.StatusCritical
		} else if warn != nil && v >= *warn {
			st = model.StatusWarning
		}
	}
	return &TempPoint{Label: label, Value: v, Warn: warn, Crit: crit, Status: st}
}

func kindOrder(k model.Kind) int {
	switch k {
	case model.KindEnvironment:
		return 0
	case model.KindServer:
		return 1
	case model.KindStorage:
		return 2
	case model.KindBMC:
		return 3
	case model.KindNetwork:
		return 4
	case model.KindUPS:
		return 5
	}
	return 6
}

func thermalRows(devs []model.Device) []ThermalRow {
	var out []ThermalRow
	for _, d := range devs {
		r := ThermalRow{DeviceID: d.ID, Name: d.Name, Kind: d.Kind, Status: d.Status, Stale: d.Status == model.StatusStale || d.Status == model.StatusOffline}
		for _, t := range d.Temps {
			if t.Hidden || !t.Valid || t.Value == nil {
				continue
			}
			v := *t.Value
			switch t.Role {
			case model.RoleCPU, model.RoleGPU:
				if r.CPU == nil || v > r.CPU.Value {
					r.CPU = tempPoint(t.Label, v, t.Warn, t.Crit, t.Status)
				}
			case model.RoleDisk:
				// Disk sensors duplicate Disks[] when both exist; handled below.
			case model.RoleAmbient, model.RoleInlet:
				if r.Air == nil || v > r.Air.Value || r.Air.Label == "" {
					r.Air = tempPoint(t.Label, v, t.Warn, t.Crit, t.Status)
				}
			default:
				if r.Air == nil && (t.Role == model.RoleBoard || t.Role == model.RoleChassis || t.Role == model.RoleNetwork || t.Role == model.RoleUPS || t.Role == model.RoleOther) {
					r.Air = tempPoint(t.Label, v, t.Warn, t.Crit, t.Status)
				}
			}
		}
		for _, dk := range d.Disks {
			if dk.Temperature == nil || !thermal.Valid(model.RoleDisk, dk.Temperature) {
				continue
			}
			r.Disks++
			if r.Disk == nil || *dk.Temperature > r.Disk.Value {
				w, c := thermal.Defaults(model.RoleDisk, dk.Type)
				r.Disk = tempPoint(dk.Device, *dk.Temperature, w, c, "")
			}
		}
		if r.Disks == 0 {
			for _, t := range d.Temps {
				if t.Role == model.RoleDisk && !t.Hidden && t.Valid && t.Value != nil {
					r.Disks++
					if r.Disk == nil || *t.Value > r.Disk.Value {
						r.Disk = tempPoint(t.Label, *t.Value, t.Warn, t.Crit, t.Status)
					}
				}
			}
		}
		if r.CPU != nil || r.Disk != nil || r.Air != nil {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return kindOrder(out[i].Kind) < kindOrder(out[j].Kind) })
	return out
}

func wanReading(devs []model.Device) *WANReading {
	for _, d := range devs {
		if d.Network == nil || d.Network.WAN == "" {
			continue
		}
		n := d.Network
		st := model.StatusOK
		if n.WAN != "up" {
			st = model.StatusCritical
		}
		if d.Status == model.StatusStale || d.Status == model.StatusOffline {
			st = d.Status
		}
		return &WANReading{DeviceID: d.ID, Name: d.Name, State: n.WAN, IP: n.WANIP, ISP: n.ISP, LatencyMs: n.LatencyMs, InBps: n.InBps, OutBps: n.OutBps, Clients: n.Clients, Status: st}
	}
	return nil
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
	// A dedicated room/rack sensor (Elitech, Home Assistant, ...) beats a
	// server's own "ambient" reading, which sits inside its chassis airflow.
	for _, envOnly := range []bool{true, false} {
		if s.Ambient != nil {
			break
		}
		for i := range devs {
			if envOnly && devs[i].Kind != model.KindEnvironment {
				continue
			}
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
	s.Thermal = thermalRows(devs)
	s.WAN = wanReading(devs)
	for _, d := range devs {
		if c := d.Cooler; c != nil {
			s.Cooler = &CoolerState{DeviceID: d.ID, Name: d.Name, On: c.On, Mode: c.Mode, PowerW: c.PowerW, Status: d.Status}
			break
		}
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
	Rack     *RackView      `json:"rack,omitempty"`
	Links    []store.Link   `json:"links,omitempty"`
}

// RackView is a rack elevation with slots resolved to canonical device IDs.
type RackView struct {
	ID    string           `json:"id"`
	Name  string           `json:"name"`
	Units int              `json:"units"`
	Slots []store.RackSlot `json:"slots"`
}

// PublicSettings are the settings wallboards need.
type PublicSettings struct {
	TempUnit string              `json:"tempUnit"`
	Clock24h bool                `json:"clock24h"`
	Theme    string              `json:"theme"`
	Thermal  store.ThermalConfig `json:"thermal"`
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
		Settings: PublicSettings{TempUnit: st.Settings.TempUnit, Clock24h: st.Settings.Clock24h, Theme: st.Settings.Theme, Thermal: st.Settings.Thermal}}
	for _, b := range st.Boards {
		out.Boards = append(out.Boards, BoardRef{ID: b.ID, Name: b.Name})
	}
	var rv *RackView
	if board.Layout == "rack" {
		rv = rackView(st, board.RackID, v)
	}
	devs := boardDevices(*board, v.Devices)
	if rv != nil && board.Mode != "custom" {
		devs = rackDevices(rv, devs)
	}
	for _, d := range devs {
		c := card(d, st.Overrides[d.ID], board.Cards[d.ID])
		c.Spark = s.eng.Spark(d.ID, 60)
		out.Devices = append(out.Devices, c)
	}
	out.Rack = rv
	if p.Role == "admin" {
		out.Links = st.Links // tool shortcuts are for people at a desk, not TVs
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

// rackDevices narrows an automatic rack board to the equipment mounted in
// the rack, top to bottom. With nothing placed yet it shows everything.
func rackDevices(rv *RackView, devs []model.Device) []model.Device {
	slots := append([]store.RackSlot(nil), rv.Slots...)
	sort.SliceStable(slots, func(i, j int) bool { return slots[i].U > slots[j].U })
	byID := map[string]model.Device{}
	for _, d := range devs {
		byID[d.ID] = d
	}
	var out []model.Device
	seen := map[string]bool{}
	for _, sl := range slots {
		if d, ok := byID[sl.DeviceID]; ok && !seen[d.ID] {
			out = append(out, d)
			seen[d.ID] = true
		}
	}
	if len(out) == 0 {
		return devs
	}
	return out
}

func rackView(st *store.State, id string, v *engine.View) *RackView {
	var rk *store.Rack
	for i := range st.Racks {
		if st.Racks[i].ID == id || rk == nil {
			rk = &st.Racks[i]
		}
	}
	if rk == nil {
		return nil
	}
	rv := &RackView{ID: rk.ID, Name: rk.Name, Units: rk.Units}
	for _, sl := range rk.Slots {
		switch {
		case strings.HasPrefix(sl.DeviceID, "host:"):
			// Reserved by "Add a server": bind to the device once it reports.
			want := strings.TrimPrefix(sl.DeviceID, "host:")
			for _, d := range v.Devices {
				for _, h := range append([]string{d.Name}, d.Hostnames...) {
					if strings.EqualFold(h, want) {
						sl.DeviceID = d.ID
					}
				}
			}
		case sl.DeviceID != "":
			if d, ok := v.Lookup(sl.DeviceID); ok {
				sl.DeviceID = d.ID // follow merges to the canonical device
			}
		}
		rv.Slots = append(rv.Slots, sl)
	}
	return rv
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
	hash := ""
	if c, err := r.Cookie(sessionCookie); err == nil {
		hash = hashTok(c.Value)
	}
	_ = s.st.Update(func(st *store.State) error {
		for i := range st.Displays {
			if st.Displays[i].ID == p.DisplayID {
				st.Displays[i].LastSeen = time.Now()
				st.Displays[i].LastIP = ip
				st.Displays[i].UserAgent = ua
			}
		}
		// A display in use stays paired: past half its life, start again.
		for i := range st.Sessions {
			if ss := &st.Sessions[i]; ss.TokenHash == hash && time.Until(ss.ExpiresAt) < displayTTL/2 {
				ss.ExpiresAt = time.Now().Add(displayTTL)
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
	hours := st.Settings.Thermal.DefaultWindowHours
	if hours <= 0 {
		hours = 24
	}
	if hs := r.URL.Query().Get("hours"); hs != "" {
		if n, err := strconv.Atoi(hs); err == nil && n > 0 {
			hours = n
		}
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	temps := s.eng.QueryTemps(engine.TempQuery{
		Hours:         hours,
		Mode:          "detail",
		DeviceID:      d.ID,
		IncludeHidden: true,
		IncludeDrives: st.Settings.Thermal.IncludeDrivesOn(),
		MaxPoints:     300,
		IgnoreHidden:  true,
	})
	p := s.who(r)
	isAdmin := p != nil && p.Role == "admin"
	writeJSON(w, 200, map[string]any{
		"device":         d,
		"history":        s.eng.HistorySince(d.ID, since),
		"tempSeries":     temps.Series,
		"hours":          temps.Hours,
		"retentionHours": temps.RetentionHours,
		"sources":        srcs,
		"link":           link,
		"demo":           v.Demo,
		"canControl":     d.Cooler != nil && d.Cooler.CanControl && isAdmin,
	})
}

// handleCooler passes an administrator's on (for a while), off or auto to the
// system that owns the cooler and answers with the state it read back.
func (s *Server) handleCooler(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Command string `json:"command"`
		RunSec  int    `json:"runSec"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	// Seen through even if the browser goes away: half a command helps nobody.
	c, err := s.eng.Command(context.WithoutCancel(r.Context()), id, in.Command, in.RunSec)
	s.coolerResult(w, c, err, "device", id, "command", in.Command, "runSec", in.RunSec)
}

// handleCoolerRule changes the automatic rule, in the system that owns it.
func (s *Server) handleCoolerRule(w http.ResponseWriter, r *http.Request) {
	var in sources.CoolerRule
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	c, err := s.eng.SetCoolerRule(context.WithoutCancel(r.Context()), id, in)
	s.coolerResult(w, c, err, "device", id, "change", "rule")
}

func (s *Server) coolerResult(w http.ResponseWriter, c *model.Cooler, err error, attrs ...any) {
	switch {
	case errors.Is(err, engine.ErrBadCommand), errors.Is(err, engine.ErrBadRun), errors.Is(err, engine.ErrBadRule):
		writeErr(w, 400, err.Error())
	case errors.Is(err, engine.ErrNoCooler):
		writeErr(w, 404, err.Error())
	case errors.Is(err, engine.ErrTooOld):
		writeErr(w, 409, err.Error())
	case err != nil:
		s.lg.Warn("cooler change failed", append(attrs, "err", err)...)
		writeErr(w, 502, err.Error())
	default:
		s.lg.Info("cooler change", attrs...)
		writeJSON(w, 200, map[string]any{"cooler": c})
	}
}

var _ = engine.Point{}
