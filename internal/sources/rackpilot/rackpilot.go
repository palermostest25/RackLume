// SPDX-License-Identifier: MIT

// Package rackpilot shows the rack cooler that RackPilot
// (https://github.com/palermostest25/RackPilot) looks after, and passes on
// the operator's choices: on (for a while), off, auto and the rule's settings. RackPilot owns the smart plug, the
// temperature rule and the minimum run time: RackLume never talks to the plug
// and never decides to switch it.
package rackpilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
)

// Schema is the contract this adapter understands; v1 only ever gains fields.
const Schema = "rackpilot.climate/v1"

// A temperature older than this is shown as old, not as the current one. USB
// loggers commonly record every 15 minutes, so this allows for a missed one.
const tempMaxAge = 40 * time.Minute

// Config for one RackPilot.
type Config struct {
	URL string `json:"url"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "rackpilot",
		Label:       "RackPilot cooler",
		Description: "Whether the rack cooler is on, why, and what it draws, from RackPilot. Administrators can switch it, set how long it runs and change the automatic rule; RackPilot does the switching.",
		Interval:    10,
		Fields: []sources.Field{
			{Key: "url", Label: "RackPilot URL", Kind: "url", Required: true, Placeholder: "https://rackpilot.lan:8787"},
			{Key: "token", Label: "Cooler token", Kind: "password", Secret: true, Required: true, Help: "Created in RackPilot. It can only read and control the cooler."},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "For RackPilot's self-signed certificate."},
			{Key: "caPem", Label: "Custom CA (PEM)", Kind: "textarea", Help: "Instead of the fingerprint."},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c, secret("token"))
		},
	})
}

// Adapter polls one RackPilot and forwards cooler commands to it.
type Adapter struct {
	id    string
	base  string
	token string
	hc    *http.Client
	cmd   *http.Client // slower: RackPilot reads the plug back before answering
}

// New builds an adapter.
func New(id string, c Config, token string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimSpace(c.URL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return nil, errors.New("URL must look like https://host:port")
	}
	if token == "" {
		return nil, errors.New("a cooler token is required")
	}
	c.Insecure = false
	hc, err := httpx.Client(c.TLSOptions, 8*time.Second)
	if err != nil {
		return nil, err
	}
	slow := *hc
	slow.Timeout = 20 * time.Second
	return &Adapter{id: id, base: u.Scheme + "://" + u.Host, token: token, hc: hc, cmd: &slow}, nil
}

// Snapshot is GET /api/v1/climate.
type Snapshot struct {
	Schema  string    `json:"schema"`
	Devices []Climate `json:"devices"`
}

// Climate is one cooler as RackPilot reports it.
type Climate struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Model           string     `json:"model"`
	On              *bool      `json:"on"`
	Mode            string     `json:"mode"`
	Reachable       bool       `json:"reachable"`
	CanControl      bool       `json:"can_control"`
	PowerW          *float64   `json:"power_w"`
	TodayWh         *float64   `json:"today_wh"`
	MonthWh         *float64   `json:"month_wh"`
	TemperatureC    *float64   `json:"temperature_c"`
	TemperatureAt   *time.Time `json:"temperature_at"`
	OnAboveC        *float64   `json:"on_above_c"`
	OffAtOrBelowC   *float64   `json:"off_at_or_below_c"`
	MinOnSec        int        `json:"min_on_sec"`
	OnSince         *time.Time `json:"on_since"`
	MinOnUntil      *time.Time `json:"min_on_until"`
	RunUntil        *time.Time `json:"run_until"`
	CanRunTimer     bool       `json:"can_run_timer"`
	CanConfigure    bool       `json:"can_configure"`
	AutoArmed       *bool      `json:"auto_armed"`
	AutomationArmed *bool      `json:"automation_armed"`
	AutoPausedUntil *time.Time `json:"auto_paused_until"`
	Reason          string     `json:"reason"`
	Health          string     `json:"health"`
	HealthReason    string     `json:"health_reason"`
	SampledAt       *time.Time `json:"sampled_at"`
}

func (a *Adapter) do(ctx context.Context, hc *http.Client, method, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("RackPilot does not accept the token (HTTP %d): it was revoked, or is of another kind", resp.StatusCode)
	default:
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return fmt.Errorf("RackPilot: %s", e.Error)
		}
		if resp.StatusCode == http.StatusNotFound {
			return errors.New("this RackPilot has no cooler support (HTTP 404): update it")
		}
		return fmt.Errorf("RackPilot answered HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("unexpected answer from RackPilot: %w", err)
	}
	return nil
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	var snap Snapshot
	if err := a.do(ctx, a.hc, http.MethodGet, "/api/v1/climate", nil, &snap); err != nil {
		return nil, err
	}
	if snap.Schema != Schema {
		return nil, fmt.Errorf("unknown snapshot %q, expected %s", snap.Schema, Schema)
	}
	out := make([]model.Device, 0, len(snap.Devices))
	for _, c := range snap.Devices {
		out = append(out, Device(a.id, a.base, c, sources.Now()))
	}
	return out, nil
}

// Command implements sources.Controller.
func (a *Adapter) Command(ctx context.Context, coolerID, command string, runSec int) (model.Device, error) {
	req := map[string]any{"command": command}
	if runSec > 0 {
		req["run_sec"] = runSec
	}
	return a.change(ctx, http.MethodPost, coolerID, "command", req)
}

// SetRule implements sources.Controller.
func (a *Adapter) SetRule(ctx context.Context, coolerID string, r sources.CoolerRule) (model.Device, error) {
	req := map[string]any{}
	if r.OnAboveC != nil {
		req["on_above_c"] = *r.OnAboveC
	}
	if r.OffAtOrBelowC != nil {
		req["off_at_or_below_c"] = *r.OffAtOrBelowC
	}
	if r.MinOnSec != nil {
		req["min_on_sec"] = *r.MinOnSec
	}
	if r.AutoEnabled != nil {
		req["auto_armed"] = *r.AutoEnabled
	}
	return a.change(ctx, http.MethodPut, coolerID, "rule", req)
}

func (a *Adapter) change(ctx context.Context, method, coolerID, what string, req map[string]any) (model.Device, error) {
	body, _ := json.Marshal(req)
	var c Climate
	if err := a.do(ctx, a.cmd, method, "/api/v1/climate/"+url.PathEscape(coolerID)+"/"+what, body, &c); err != nil {
		return model.Device{}, err
	}
	if c.ID != coolerID {
		return model.Device{}, errors.New("unexpected answer from RackPilot: it does not describe this cooler")
	}
	return Device(a.id, a.base, c, sources.Now()), nil
}

// Device converts one cooler (pure; tested). Its freshness is RackPilot's last
// successful plug read, so an old state is never passed off as the current one.
func Device(integration, base string, c Climate, now time.Time) model.Device {
	var seen time.Time
	if c.SampledAt != nil {
		seen = *c.SampledAt
	}
	d := model.Device{
		ID: "rackpilot:" + integration + ":" + c.ID, Name: c.Name, Kind: model.KindEnvironment, Icon: "cooler", Subtitle: c.Model,
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: seen, ExpectedInterval: 30,
		Sources: []model.SourceRef{{Integration: integration, Type: "rackpilot", Detail: strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://"), LastSeen: seen}},
		Links:   []model.Link{{Label: "RackPilot", URL: base}},
	}
	if d.Name == "" {
		d.Name = "Cooler"
	}
	k := &model.Cooler{
		Integration: integration, RemoteID: c.ID,
		On: c.On, Mode: c.Mode, Reachable: c.Reachable, CanControl: c.CanControl,
		PowerW: c.PowerW, TodayWh: c.TodayWh, MonthWh: c.MonthWh,
		TemperatureC: c.TemperatureC, TemperatureAt: c.TemperatureAt,
		OnAboveC: c.OnAboveC, OffAtOrBelowC: c.OffAtOrBelowC, MinOnSec: c.MinOnSec,
		CanTimer: c.CanRunTimer, CanConfigure: c.CanConfigure, AutoEnabled: c.AutoArmed, RunUntil: c.RunUntil,
		OnSince: c.OnSince, MinOnUntil: c.MinOnUntil, AutoPausedUntil: c.AutoPausedUntil, Reason: c.Reason,
	}
	k.TemperatureOld = c.TemperatureC != nil && (c.TemperatureAt == nil || now.Sub(*c.TemperatureAt) > tempMaxAge)
	k.AutoBlocked = c.AutoArmed != nil && *c.AutoArmed && c.AutomationArmed != nil && !*c.AutomationArmed
	d.Cooler = k
	switch c.Health {
	case "warning", "critical":
		text := c.HealthReason
		if text == "" {
			text = "RackPilot reports a problem with the cooler"
		}
		d.SourceSeverity = model.Status(c.Health)
		d.Reasons = append(d.Reasons, model.Reason{Code: "cooler", Severity: model.Severity(c.Health), Text: text})
	}
	if !c.Reachable {
		k.Forget()
		d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
		if c.Health != "warning" && c.Health != "critical" {
			d.Reasons = append(d.Reasons, model.Reason{Code: "cooler_unreachable", Severity: model.SevWarning, Text: "RackPilot can't reach the cooler's plug"})
		}
	}
	if k.PowerW != nil {
		d.Power = []model.Sensor{{ID: "rackpilot/power", Label: "Cooler power", Role: model.RoleOther, Value: k.PowerW, Unit: "W", Source: "rackpilot", Valid: true}}
	}
	return d
}
