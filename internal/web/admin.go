// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/alerts"
	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/fully"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/store"
)

// integrationOut is an integration as the admin UI sees it: config without
// secrets, plus which secret fields are set.
type integrationOut struct {
	store.Integration
	SecretsSet map[string]bool           `json:"secretsSet"`
	Status     *engine.IntegrationStatus `json:"status,omitempty"`
}

type deviceOut struct {
	Device   model.Device          `json:"device"`
	State    string                `json:"state"` // visible | hidden | merged
	Override *store.DeviceOverride `json:"override,omitempty"`
}

func (s *Server) handleAdminState(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	v := s.eng.View()
	statuses := map[string]engine.IntegrationStatus{}
	for _, is := range v.Integrations {
		statuses[is.ID] = is
	}
	var ints []integrationOut
	for _, in := range st.Integrations {
		o := integrationOut{Integration: in, SecretsSet: map[string]bool{}}
		if spec, ok := sources.Get(in.Type); ok {
			for _, f := range spec.Fields {
				if f.Secret {
					o.SecretsSet[f.Key] = s.st.Secrets().Has(in.ID, f.Key)
				}
			}
		}
		if is, ok := statuses[in.ID]; ok {
			is := is
			o.Status = &is
		}
		ints = append(ints, o)
	}
	var devs []deviceOut
	add := func(ds []model.Device, state string) {
		for _, d := range ds {
			devs = append(devs, deviceOut{Device: d, State: state, Override: st.Overrides[d.ID]})
		}
	}
	add(v.Devices, "visible")
	add(v.Hidden, "hidden")
	add(v.Merged, "merged")
	var displays []map[string]any
	for _, d := range st.Displays {
		displays = append(displays, map[string]any{"display": d, "fullyPasswordSet": s.st.Secrets().Has("display:"+d.ID, "fullyPassword"),
			"online": time.Since(d.LastSeen) < 3*time.Minute})
	}
	var pend []map[string]any
	s.pmu.Lock()
	for _, p := range s.pairs {
		if p.DisplayID == "" && p.Expires.After(time.Now()) {
			pend = append(pend, map[string]any{"code": p.Code, "ip": p.IP, "userAgent": p.UA, "expires": p.Expires})
		}
	}
	s.pmu.Unlock()
	sort.Slice(pend, func(i, j int) bool { return pend[i]["code"].(string) < pend[j]["code"].(string) })
	_, agentOK := s.agentReady(st)
	tvRel, _ := s.tvRelease()
	mobileRel, _, _ := s.mobileRelease()
	writeJSON(w, 200, map[string]any{
		"settings":      st.Settings,
		"admin":         map[string]any{"username": st.Admin.Username},
		"integrations":  ints,
		"specs":         sources.All(),
		"devices":       devs,
		"suggestions":   engine.SuggestMerges(v),
		"boards":        st.Boards,
		"displays":      displays,
		"pendingPairs":  pend,
		"notifications": st.Notifications,
		"notifySecrets": map[string]bool{"ntfyToken": s.st.Secrets().Has("notifications", "ntfyToken"), "webhookAuth": s.st.Secrets().Has("notifications", "webhookAuth")},
		"demo":          v.Demo,
		"racks":         st.Racks,
		"links":         st.Links,
		"enrollments":   enrollList(st),
		"agent":         map[string]any{"pulseUrl": st.Settings.AgentPulseURL, "tokenSet": s.st.Secrets().Has("agent", "pulseToken"), "ready": agentOK},
		"tv":            tvRel,
		"mobile":        mobileRel,
		"version":       s.cfg.Version,
		"pulseVersion":  s.cfg.PulseVersion,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !readJSON(w, r, &in) {
		return
	}
	if in.Theme != "" && in.Theme != "dark" && in.Theme != "light" && in.Theme != "auto" {
		writeErr(w, 400, "theme must be dark, light or auto")
		return
	}
	if in.TempUnit != "" && in.TempUnit != "C" && in.TempUnit != "F" {
		writeErr(w, 400, "tempUnit must be C or F")
		return
	}
	if in.DemoMode != "" && in.DemoMode != "auto" && in.DemoMode != "on" && in.DemoMode != "off" {
		writeErr(w, 400, "demoMode must be auto, on or off")
		return
	}
	err := s.st.Update(func(st *store.State) error {
		in.SiteName = strings.TrimSpace(in.SiteName)
		if in.Thermal.RetentionHours == 0 {
			in.Thermal = st.Settings.Thermal
		} else if err := validateThermalConfig(&in.Thermal); err != nil {
			return err
		}
		if in.DefaultsRev == 0 {
			in.DefaultsRev = st.Settings.DefaultsRev
		}
		st.Settings = in
		return nil
	})
	if err == nil && s.eng != nil {
		s.eng.Kick()
	}
	respond(w, err)
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,40}$`)

type integrationIn struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Enabled     bool              `json:"enabled"`
	IntervalSec int               `json:"intervalSec"`
	Config      json.RawMessage   `json:"config"`
	Secrets     map[string]string `json:"secrets"` // only fields being changed; "" clears
}

func (s *Server) validateIntegration(in *integrationIn, existingID string) (sources.Source, error) {
	spec, ok := sources.Get(in.Type)
	if !ok {
		return nil, fmt.Errorf("unknown type %q", in.Type)
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, errors.New("name is required")
	}
	if in.IntervalSec != 0 && (in.IntervalSec < 5 || in.IntervalSec > 3600) {
		return nil, errors.New("interval must be 5–3600 seconds")
	}
	var cfg map[string]any
	if err := json.Unmarshal(in.Config, &cfg); err != nil {
		return nil, errors.New("config must be an object")
	}
	for _, f := range spec.Fields {
		if f.Secret {
			delete(cfg, f.Key) // secrets never live in config
		}
	}
	in.Config, _ = json.Marshal(cfg)
	secret := func(k string) string {
		if v, ok := in.Secrets[k]; ok {
			return v
		}
		if existingID != "" {
			return s.st.Secrets().Get(existingID, k)
		}
		return ""
	}
	for _, f := range spec.Fields {
		if f.Required && !f.Secret {
			if v, ok := cfg[f.Key]; !ok || v == "" || v == nil {
				return nil, fmt.Errorf("%s is required", f.Label)
			}
		}
		if f.Required && f.Secret && secret(f.Key) == "" {
			return nil, fmt.Errorf("%s is required", f.Label)
		}
	}
	return sources.Build(in.Type, "test", in.Config, secret)
}

func (s *Server) handleIntegrationSave(w http.ResponseWriter, r *http.Request) {
	var in integrationIn
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	st := s.st.Get()
	if id != "" {
		found := false
		for _, x := range st.Integrations {
			if x.ID == id {
				found = true
				if x.Managed {
					writeErr(w, 409, "this integration is managed by environment variables")
					return
				}
				in.Type = x.Type
			}
		}
		if !found {
			writeErr(w, 404, "integration not found")
			return
		}
	}
	if _, err := s.validateIntegration(&in, id); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if id == "" {
		id = store.NewID(in.Type + "-")
	}
	for k, v := range in.Secrets {
		if err := s.st.Secrets().Set(id, k, v); err != nil {
			writeErr(w, 500, "saving secret failed")
			return
		}
	}
	err := s.st.Update(func(st *store.State) error {
		rec := store.Integration{ID: id, Type: in.Type, Name: strings.TrimSpace(in.Name), Enabled: in.Enabled, IntervalSec: in.IntervalSec, Config: in.Config}
		for i := range st.Integrations {
			if st.Integrations[i].ID == id {
				st.Integrations[i] = rec
				return nil
			}
		}
		st.Integrations = append(st.Integrations, rec)
		return nil
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.eng.Kick()
	writeJSON(w, 200, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleIntegrationDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.st.Update(func(st *store.State) error {
		var keep []store.Integration
		for _, x := range st.Integrations {
			if x.ID == id {
				if x.Managed {
					return errors.New("managed by environment variables")
				}
				continue
			}
			keep = append(keep, x)
		}
		st.Integrations = keep
		return nil
	})
	if err == nil {
		_ = s.st.Secrets().DeleteOwner(id)
	}
	respond(w, err)
}

// handleIntegrationTest polls a draft integration once and previews what it
// would show, without saving anything.
func (s *Server) handleIntegrationTest(w http.ResponseWriter, r *http.Request) {
	var in integrationIn
	if !readJSON(w, r, &in) {
		return
	}
	src, err := s.validateIntegration(&in, in.ID)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	t0 := time.Now()
	devs, err := src.Poll(ctx)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "ms": time.Since(t0).Milliseconds()})
		return
	}
	type prev struct {
		Name    string         `json:"name"`
		Kind    model.Kind     `json:"kind"`
		Temps   []model.Sensor `json:"temps"`
		Other   []model.Sensor `json:"other"`
		Summary string         `json:"summary"`
	}
	var out []prev
	for _, d := range devs {
		p := prev{Name: d.Name, Kind: d.Kind, Other: d.Other}
		for _, t := range d.Temps {
			if !t.Hidden {
				p.Temps = append(p.Temps, t)
			}
		}
		var parts []string
		if d.CPU != nil {
			parts = append(parts, fmt.Sprintf("CPU %.0f%%", *d.CPU))
		}
		if len(d.Volumes) > 0 {
			parts = append(parts, fmt.Sprintf("%d volumes", len(d.Volumes)))
		}
		if len(d.Disks) > 0 {
			parts = append(parts, fmt.Sprintf("%d disks", len(d.Disks)))
		}
		if len(d.GPUs) > 0 {
			parts = append(parts, fmt.Sprintf("%d GPUs", len(d.GPUs)))
		}
		if d.UPS != nil {
			parts = append(parts, "UPS "+d.UPS.StatusText)
		}
		if d.Network != nil {
			parts = append(parts, fmt.Sprintf("%d/%d ports up", d.Network.PortsUp, d.Network.PortsTotal))
		}
		p.Summary = strings.Join(parts, " · ")
		out = append(out, p)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "devices": out, "ms": time.Since(t0).Milliseconds()})
}

func (s *Server) handleOverride(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in *store.DeviceOverride
	if !readJSON(w, r, &in) {
		return
	}
	if in != nil && in.MergeInto == id {
		writeErr(w, 400, "a device cannot merge into itself")
		return
	}
	if in != nil && in.Kind != "" {
		switch model.Kind(in.Kind) {
		case model.KindServer, model.KindStorage, model.KindNetwork, model.KindUPS, model.KindEnvironment, model.KindBMC, model.KindOther:
		default:
			writeErr(w, 400, "unknown kind")
			return
		}
	}
	err := s.st.Update(func(st *store.State) error {
		if in == nil || isEmptyOverride(in) {
			delete(st.Overrides, id)
			return nil
		}
		// Prevent merge chains/cycles: the target must not itself be merged.
		if in.MergeInto != "" {
			if t := st.Overrides[in.MergeInto]; t != nil && t.MergeInto != "" {
				return errors.New("target device is itself merged into another device")
			}
		}
		st.Overrides[id] = in
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.eng.Kick()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func isEmptyOverride(o *store.DeviceOverride) bool {
	b, _ := json.Marshal(o)
	return string(b) == "{}"
}

func validateBoards(bs []store.Board) error {
	if len(bs) == 0 {
		return errors.New("at least one board is required")
	}
	if len(bs) > 50 {
		return errors.New("too many boards")
	}
	seen := map[string]bool{}
	for i := range bs {
		b := &bs[i]
		if !idRe.MatchString(b.ID) {
			return fmt.Errorf("board id %q must be lowercase letters, digits, - or _", b.ID)
		}
		if seen[b.ID] {
			return fmt.Errorf("duplicate board id %q", b.ID)
		}
		seen[b.ID] = true
		if strings.TrimSpace(b.Name) == "" {
			return errors.New("board name is required")
		}
		if b.Mode != "auto" && b.Mode != "custom" {
			return fmt.Errorf("board %s: mode must be auto or custom", b.ID)
		}
		if b.Columns < 0 || b.Columns > 6 || b.Rows < 0 || b.Rows > 4 {
			return fmt.Errorf("board %s: columns 0–6, rows 0–4 (0 = automatic)", b.ID)
		}
		if b.RotateS != 0 && (b.RotateS < 5 || b.RotateS > 3600) {
			return fmt.Errorf("board %s: rotation must be 0 (off) or 5–3600 s", b.ID)
		}
		if len(b.Devices) > 500 {
			return errors.New("too many devices on a board")
		}
	}
	return nil
}

func (s *Server) handleBoards(w http.ResponseWriter, r *http.Request) {
	var in []store.Board
	if !readJSON(w, r, &in) {
		return
	}
	if err := validateBoards(in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	respond(w, s.st.Update(func(st *store.State) error {
		st.Boards = in
		return nil
	}))
}

func (s *Server) handleBoardReset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	respond(w, s.st.Update(func(st *store.State) error {
		for _, d := range store.DefaultBoards() {
			if d.ID == id {
				for i := range st.Boards {
					if st.Boards[i].ID == id {
						st.Boards[i] = d
						return nil
					}
				}
				st.Boards = append(st.Boards, d)
				return nil
			}
		}
		return errors.New("only built-in boards can be reset; delete custom boards instead")
	}))
}

// Export is the portable configuration file (no secrets, no sessions).
type Export struct {
	Format        string                           `json:"format"`
	SchemaVersion int                              `json:"schemaVersion"`
	ExportedAt    time.Time                        `json:"exportedAt"`
	Settings      *store.Settings                  `json:"settings,omitempty"`
	Boards        []store.Board                    `json:"boards,omitempty"`
	Overrides     map[string]*store.DeviceOverride `json:"overrides,omitempty"`
	Integrations  []store.Integration              `json:"integrations,omitempty"`
	Notifications *store.Notifications             `json:"notifications,omitempty"`
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	var ints []store.Integration
	for _, in := range st.Integrations {
		if !in.Managed {
			ints = append(ints, in)
		}
	}
	ex := Export{Format: "racklume-config", SchemaVersion: store.SchemaVersion, ExportedAt: time.Now().UTC(), Settings: &st.Settings, Boards: st.Boards, Overrides: st.Overrides, Integrations: ints, Notifications: &st.Notifications}
	if r.URL.Query().Get("boards") == "only" {
		ex = Export{Format: "racklume-config", SchemaVersion: store.SchemaVersion, ExportedAt: ex.ExportedAt, Boards: st.Boards}
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="racklume-%s.json"`, time.Now().Format("2006-01-02")))
	writeJSON(w, 200, ex)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var ex Export
	if !readJSON(w, r, &ex) {
		return
	}
	if ex.Format != "racklume-config" {
		writeErr(w, 400, "not a RackLume configuration export")
		return
	}
	if ex.SchemaVersion > store.SchemaVersion {
		writeErr(w, 400, fmt.Sprintf("export schema %d is newer than this RackLume (%d)", ex.SchemaVersion, store.SchemaVersion))
		return
	}
	if ex.Boards != nil {
		if err := validateBoards(ex.Boards); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	for _, in := range ex.Integrations {
		if _, ok := sources.Get(in.Type); !ok || !idRe.MatchString(in.ID) {
			writeErr(w, 400, "invalid integration "+in.ID)
			return
		}
	}
	err := s.st.Update(func(st *store.State) error {
		if ex.Settings != nil {
			st.Settings = *ex.Settings
		}
		if ex.Boards != nil {
			st.Boards = ex.Boards
		}
		if ex.Overrides != nil {
			st.Overrides = ex.Overrides
		}
		if ex.Notifications != nil {
			st.Notifications = *ex.Notifications
		}
		if ex.Integrations != nil {
			var managed []store.Integration
			for _, in := range st.Integrations {
				if in.Managed {
					managed = append(managed, in)
				}
			}
			for _, in := range ex.Integrations {
				in.Managed = false
				managed = append(managed, in)
			}
			st.Integrations = managed
		}
		return nil
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.eng.Kick()
	writeJSON(w, 200, map[string]any{"ok": true, "note": "Secrets are not part of exports: re-enter integration passwords/tokens."})
}

// --- displays -------------------------------------------------------------

func (s *Server) handlePairApprove(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name, Board string }
	if !readJSON(w, r, &in) {
		return
	}
	code := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.Code), " ", ""))
	s.pmu.Lock()
	p := s.pairs[code]
	if p == nil || p.Expires.Before(time.Now()) || p.DisplayID != "" {
		s.pmu.Unlock()
		writeErr(w, 404, "no pending display with that code (codes expire after 15 minutes)")
		return
	}
	id := store.NewID("tv-")
	p.DisplayID = id
	s.pmu.Unlock()
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Display " + code[:3]
		if strings.HasPrefix(p.UA, "HomeAssistant") {
			name = "Home Assistant"
		}
	}
	err := s.st.Update(func(st *store.State) error {
		board := in.Board
		if board == "" {
			board = st.Settings.DefaultBoard
		}
		st.Displays = append(st.Displays, store.Display{ID: id, Name: name, Board: board, CreatedAt: time.Now(), LastIP: p.IP, UserAgent: p.UA})
		return nil
	})
	respond(w, err)
}

func (s *Server) handleDisplayUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name          string  `json:"name"`
		Board         string  `json:"board"`
		FullyURL      string  `json:"fullyUrl"`
		FullyPassword *string `json:"fullyPassword"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.FullyPassword != nil {
		_ = s.st.Secrets().Set("display:"+id, "fullyPassword", *in.FullyPassword)
	}
	respond(w, s.st.Update(func(st *store.State) error {
		for i := range st.Displays {
			if st.Displays[i].ID == id {
				d := &st.Displays[i]
				if n := strings.TrimSpace(in.Name); n != "" {
					d.Name = n
				}
				if in.Board != "" && in.Board != d.Board {
					d.Board = in.Board
					d.Command, d.CommandAt = "board", time.Now()
				}
				d.FullyURL = strings.TrimSpace(in.FullyURL)
				return nil
			}
		}
		return errors.New("display not found")
	}))
}

func (s *Server) handleDisplayDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_ = s.st.Secrets().DeleteOwner("display:" + id)
	respond(w, s.st.Update(func(st *store.State) error {
		var keep []store.Display
		for _, d := range st.Displays {
			if d.ID != id {
				keep = append(keep, d)
			}
		}
		st.Displays = keep
		var ss []store.Session
		for _, x := range st.Sessions {
			if x.DisplayID != id {
				ss = append(ss, x)
			}
		}
		st.Sessions = ss
		return nil
	}))
}

// handleDisplayCommand runs a supported command. Page commands (reload,
// next/prev page, pause) go through the display's own live feed; power and
// foreground commands need Fully Kiosk remote admin. Results are confirmed,
// not assumed.
func (s *Server) handleDisplayCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct{ Command string }
	if !readJSON(w, r, &in) {
		return
	}
	var disp *store.Display
	for _, d := range s.st.Get().Displays {
		if d.ID == id {
			d := d
			disp = &d
		}
	}
	if disp == nil {
		writeErr(w, 404, "display not found")
		return
	}
	switch in.Command {
	case "reload", "next", "prev", "pause", "resume", "identify":
		err := s.st.Update(func(st *store.State) error {
			for i := range st.Displays {
				if st.Displays[i].ID == id {
					st.Displays[i].Command, st.Displays[i].CommandAt = in.Command, time.Now()
				}
			}
			return nil
		})
		online := time.Since(disp.LastSeen) < 3*time.Minute
		writeJSON(w, 200, map[string]any{"ok": err == nil, "delivered": online, "note": map[bool]string{true: "Sent to the display's live connection.", false: "Display is not connected; it will apply the command when it reconnects."}[online]})
		return
	}
	if _, ok := fully.Allowed[in.Command]; !ok && in.Command != "info" {
		writeErr(w, 400, "unsupported command")
		return
	}
	if disp.FullyURL == "" {
		writeErr(w, 409, "this command needs Fully Kiosk remote admin: set the Fully URL and password for this display")
		return
	}
	pw := s.st.Secrets().Get("display:"+id, "fullyPassword")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var info *fully.Info
	var err error
	if in.Command == "info" {
		info, err = fully.DeviceInfo(ctx, disp.FullyURL, pw)
	} else {
		info, err = fully.Command(ctx, disp.FullyURL, pw, in.Command)
	}
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "info": info})
}

func (s *Server) handleDisplayScreenshot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, d := range s.st.Get().Displays {
		if d.ID == id && d.FullyURL != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			b, err := fully.Screenshot(ctx, d.FullyURL, s.st.Secrets().Get("display:"+id, "fullyPassword"))
			if err != nil {
				writeErr(w, 502, err.Error())
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(b)
			return
		}
	}
	writeErr(w, 404, "screenshot needs Fully Kiosk remote admin configured for this display")
}

// --- notifications ----------------------------------------------------------

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	var in struct {
		store.Notifications
		NtfyToken   *string `json:"ntfyToken"`
		WebhookAuth *string `json:"webhookAuth"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	for _, u := range []string{in.NtfyURL, in.WebhookURL} {
		if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			writeErr(w, 400, "notification URLs must be http(s)")
			return
		}
	}
	if in.NtfyToken != nil {
		_ = s.st.Secrets().Set("notifications", "ntfyToken", *in.NtfyToken)
	}
	if in.WebhookAuth != nil {
		_ = s.st.Secrets().Set("notifications", "webhookAuth", *in.WebhookAuth)
	}
	respond(w, s.st.Update(func(st *store.State) error {
		st.Notifications = in.Notifications
		return nil
	}))
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	cfg := s.st.Get().Notifications
	if cfg.NtfyURL == "" && cfg.WebhookURL == "" {
		writeErr(w, 400, "configure ntfy or a webhook first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	err := s.notifier.Send(ctx, cfg, alerts.Message{Event: "test", Device: "RackLume", Severity: "info", Text: "Test notification from RackLume", At: time.Now()})
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func enrollList(st *store.State) []map[string]any {
	out := []map[string]any{}
	for i := len(st.Enrollments) - 1; i >= 0; i-- {
		e := st.Enrollments[i]
		state := "waiting"
		switch {
		case !e.UsedAt.IsZero():
			state = "used"
		case time.Now().After(e.ExpiresAt):
			state = "expired"
		}
		out = append(out, map[string]any{"id": e.ID, "name": e.Name, "hostname": e.Hostname, "kind": e.Kind, "state": state,
			"createdAt": e.CreatedAt, "expiresAt": e.ExpiresAt, "usedAt": e.UsedAt, "usedFrom": e.UsedFrom})
	}
	return out
}
