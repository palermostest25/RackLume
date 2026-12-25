// SPDX-License-Identifier: MIT

// Package fancontrol reads the thermal snapshot of Rack Fan Control
// (https://github.com/palermostest25/rack-fan-control): GET /api/v1/thermal
// with a read-only "thermal" token. One device per server it looks after.
// RackLume never changes a fan; the device links to the controller for that.
package fancontrol

import (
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
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Schema is the contract this adapter understands; v1 only ever gains fields.
const Schema = "fan-control.thermal/v1"

// Config for one Fan Control.
type Config struct {
	URL string `json:"url"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "fancontrol",
		Label:       "Rack Fan Control",
		Description: "CPU package, inlet and drive temperatures, fan speeds, active profile and fan faults from Rack Fan Control (read-only).",
		Interval:    15,
		Fields: []sources.Field{
			{Key: "url", Label: "Fan Control URL", Kind: "url", Required: true, Placeholder: "https://fans.lan:8444", Help: "The page of one machine, or the central one that shows them all."},
			{Key: "token", Label: "Thermal token", Kind: "password", Secret: true, Required: true, Help: "In Fan Control: Systems, thermal token. It can read this and nothing else."},
			{Key: "caPem", Label: "Custom CA (PEM)", Kind: "textarea", Help: "Fan Control's own authority: download it from /ca.crt there."},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "Instead of the CA; has to be updated when the certificate is renewed."},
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

// Adapter polls one Fan Control.
type Adapter struct {
	id    string
	base  string
	token string
	hc    *http.Client
}

// New builds an adapter.
func New(id string, c Config, token string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimSpace(c.URL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return nil, errors.New("URL must look like https://host:port")
	}
	if token == "" {
		return nil, errors.New("a thermal token is required")
	}
	c.Insecure = false
	hc, err := httpx.Client(c.TLSOptions, 8*time.Second)
	if err != nil {
		return nil, err
	}
	return &Adapter{id: id, base: u.Scheme + "://" + u.Host, token: token, hc: hc}, nil
}

// Snapshot is the part of the v1 document RackLume shows.
type Snapshot struct {
	Schema  string   `json:"schema"`
	Servers []Server `json:"servers"`
}

// Server is one machine in the snapshot.
type Server struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Model        string    `json:"model"`
	Control      string    `json:"control"`
	LastSample   time.Time `json:"last_sample_at"`
	HottestCPU   *float64  `json:"hottest_cpu_celsius"`
	Inlet        *float64  `json:"inlet_celsius"`
	HottestDrive *float64  `json:"hottest_drive_celsius"`
	Watts        *float64  `json:"power_watts"`
	State        string    `json:"state"`
	Detail       string    `json:"state_detail"`
	Reason       string    `json:"reason"`
	Health       string    `json:"health"`
	HealthReason string    `json:"health_reason"`
	Faults       []string  `json:"faults"`
	Path         string    `json:"path"`
	Requested    *float64  `json:"requested_minimum_percent"`
	Confirmed    *float64  `json:"confirmed_minimum_percent"`
	Profile      *struct {
		Name string `json:"name"`
	} `json:"profile"`
	Target *struct {
		Celsius float64 `json:"celsius"`
		Unmet   bool    `json:"unmet"`
	} `json:"target"`
	Packages []struct {
		Name    string   `json:"name"`
		Celsius *float64 `json:"celsius"`
		Quality string   `json:"quality"`
	} `json:"cpu_packages"`
	Fans []struct {
		Name    string   `json:"name"`
		Duty    *float64 `json:"duty_percent"`
		RPM     *float64 `json:"rpm"`
		Healthy bool     `json:"healthy"`
		Quality string   `json:"quality"`
	} `json:"fans"`
	Events []struct {
		At      time.Time `json:"at"`
		Level   string    `json:"level"`
		Message string    `json:"message"`
	} `json:"events"`
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/api/v1/thermal", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("Fan Control does not accept the token (HTTP %d): it was revoked, or is of another kind", resp.StatusCode)
	default:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var snap Snapshot
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&snap); err != nil {
		return nil, fmt.Errorf("not a thermal snapshot: %w", err)
	}
	if snap.Schema != Schema {
		return nil, fmt.Errorf("unknown snapshot %q, expected %s", snap.Schema, Schema)
	}
	out := make([]model.Device, 0, len(snap.Servers))
	for _, s := range snap.Servers {
		out = append(out, Device(a.id, a.base, s))
	}
	return out, nil
}

func pct(v *float64) string {
	if v == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f %%", *v)
}

// Device converts one server (pure; tested). Its freshness is the server's own
// last sample, so a controller that answers with old readings shows as stale.
func Device(integration, base string, s Server) model.Device {
	d := model.Device{
		ID: "fancontrol:" + integration + ":" + s.ID, Name: s.Name, Kind: model.KindBMC, Icon: "server", Subtitle: s.Model,
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: s.LastSample, ExpectedInterval: 30,
		Sources: []model.SourceRef{{Integration: integration, Type: "fancontrol", Detail: strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://"), LastSeen: s.LastSample}},
	}
	if strings.HasPrefix(s.Path, "/") {
		d.Links = []model.Link{{Label: "Fan Control", URL: base + s.Path}}
	}
	if s.Health == "stale" {
		d.SourceSeverity = model.StatusStale
	} else if s.Health == "warning" || s.Health == "critical" {
		d.SourceSeverity = model.Status(s.Health)
		if len(s.Faults) == 0 {
			d.Reasons = append(d.Reasons, model.Reason{Code: "fan_control", Severity: model.Severity(s.Health), Text: s.HealthReason})
		}
		for _, f := range s.Faults {
			d.Reasons = append(d.Reasons, model.Reason{Code: "fan_control", Severity: model.Severity(s.Health), Text: f})
		}
	}
	if s.Target != nil && s.Target.Unmet {
		d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
		d.Reasons = append(d.Reasons, model.Reason{Code: "target_unmet", Severity: model.SevWarning, Text: fmt.Sprintf("CPU target of %.0f °C is out of reach", s.Target.Celsius)})
	}
	temp := func(id, label string, role model.SensorRole, v *float64, fresh bool) {
		if v != nil {
			d.Temps = append(d.Temps, model.Sensor{ID: "fancontrol/" + id, Label: label, Role: role, Value: v, Unit: "C", Source: "fancontrol", Valid: fresh && thermal.Valid(role, v)})
		}
	}
	for i, p := range s.Packages {
		temp(fmt.Sprintf("cpu%d", i), p.Name, model.RoleCPU, p.Celsius, p.Quality == "ok")
	}
	if len(s.Packages) == 0 {
		temp("cpu", "CPU", model.RoleCPU, s.HottestCPU, true)
	}
	temp("inlet", "Inlet", model.RoleInlet, s.Inlet, true)
	temp("drive", "Hottest drive", model.RoleDisk, s.HottestDrive, true)
	for _, f := range s.Fans {
		v, unit := f.Duty, "%"
		if v == nil {
			v, unit = f.RPM, "RPM"
		}
		d.Fans = append(d.Fans, model.Sensor{ID: "fancontrol/fan/" + f.Name, Label: f.Name, Role: model.RoleChassis, Value: v, Unit: unit, Source: "fancontrol", Valid: v != nil && f.Quality == "ok"})
	}
	if s.Watts != nil {
		d.Power = append(d.Power, model.Sensor{ID: "fancontrol/power", Label: "Server power", Role: model.RoleOther, Value: s.Watts, Unit: "W", Source: "fancontrol", Valid: true})
	}
	fact := func(k, v string) {
		if v != "" {
			d.Facts = append(d.Facts, model.Fact{Label: k, Value: v})
		}
	}
	fact("Fan control", strings.TrimSpace(s.State+" · "+s.Detail))
	if s.Profile != nil {
		fact("Fan profile", s.Profile.Name)
	}
	if s.Control == "minimum_floor" {
		fact("Fan minimum", "asked "+pct(s.Requested)+", confirmed "+pct(s.Confirmed))
	}
	if s.Target != nil {
		fact("CPU target", fmt.Sprintf("%.0f °C", s.Target.Celsius))
	}
	fact("Why", s.Reason)
	if len(s.Events) > 0 {
		fact("Last fan alert", s.Events[0].At.Local().Format("15:04")+" "+s.Events[0].Message)
	}
	return d
}
