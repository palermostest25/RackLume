// SPDX-License-Identifier: MIT

// Package httpsensor polls a JSON (or plain number) HTTP endpoint for
// environmental readings. It is the documented fallback for sensors without a
// native adapter — e.g. an Elitech logger exposed through Home Assistant
// (GET /api/states/sensor.rack_temperature) or a local gateway. The source's
// own observation time is honoured so a stuck sensor shows as stale.
package httpsensor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Config for one endpoint.
type Config struct {
	Name           string `json:"name"`
	URL            string `json:"url"`
	HeaderName     string `json:"headerName,omitempty"` // e.g. Authorization
	Kind           string `json:"kind,omitempty"`       // environment (default) | other
	Metrics        string `json:"metrics"`              // label|path|unit|role per line
	ObservedAtPath string `json:"observedAtPath,omitempty"`
	// IntervalPath points at the source's own update cadence in seconds (a
	// data logger that records every 10 min is not stale after 3 min).
	IntervalPath string `json:"intervalPath,omitempty"`
	// Facts are extra label|path lines shown in the detail view.
	Facts string `json:"facts,omitempty"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "http",
		Label:       "HTTP / JSON sensor",
		Description: "Rack temperature/humidity or any reading from a JSON endpoint (Home Assistant, Elitech gateway, ESPHome, custom). Read-only GET.",
		Interval:    30,
		Fields: []sources.Field{
			{Key: "name", Label: "Display name", Kind: "text", Required: true, Placeholder: "Rack sensor"},
			{Key: "url", Label: "URL", Kind: "url", Required: true, Placeholder: "http://homeassistant.lan:8123/api/states/sensor.rack_temperature"},
			{Key: "headerName", Label: "Auth header name", Kind: "text", Placeholder: "Authorization"},
			{Key: "headerValue", Label: "Auth header value", Kind: "password", Secret: true, Placeholder: "Bearer <long-lived token>"},
			{Key: "kind", Label: "Device type", Kind: "select", Options: []string{"environment", "other"}, Default: "environment"},
			{Key: "metrics", Label: "Readings", Kind: "textarea", Required: true, Placeholder: "Rack temperature|state|C|ambient\nHumidity|attributes.humidity|%|humidity",
				Help: "One per line: label|JSON path|unit|role. Path uses dots and array indexes (data.0.temp); leave empty for a plain-number body. Unit C = temperature; role ambient, inlet, exhaust, humidity."},
			{Key: "observedAtPath", Label: "Observation time path", Kind: "text", Placeholder: "last_updated", Help: "Optional. RFC3339 or Unix seconds; keeps an unchanged sensor from looking live."},
			{Key: "intervalPath", Label: "Update interval path", Kind: "text", Placeholder: "intervalSec", Help: "Optional. Seconds between the source's own readings, so a slow logger is not flagged stale."},
			{Key: "facts", Label: "Details", Kind: "textarea", Placeholder: "Model|model\nSerial|serial", Help: "Optional. label|JSON path per line, shown in the device details."},
			{Key: "caPem", Label: "Custom CA (PEM)", Kind: "textarea"},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text"},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			u, err := url.Parse(c.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, errors.New("URL must be http(s)")
			}
			if u.User != nil {
				return nil, errors.New("put credentials in the auth header, not the URL")
			}
			ms, err := ParseMetrics(c.Metrics)
			if err != nil {
				return nil, err
			}
			hc, err := httpx.Client(c.TLSOptions, 10*time.Second)
			if err != nil {
				return nil, err
			}
			return &Adapter{id: id, cfg: c, metrics: ms, header: secret("headerValue"), hc: hc}, nil
		},
	})
}

// Metric maps a JSON path to a reading.
type Metric struct {
	Label, Path, Unit string
	Role              model.SensorRole
}

// ParseMetrics parses the metrics text block.
func ParseMetrics(s string) ([]Metric, error) {
	var out []Metric
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		for len(f) < 4 {
			f = append(f, "")
		}
		m := Metric{Label: strings.TrimSpace(f[0]), Path: strings.TrimSpace(f[1]), Unit: strings.TrimSpace(f[2]), Role: model.SensorRole(strings.ToLower(strings.TrimSpace(f[3])))}
		if m.Label == "" {
			return nil, fmt.Errorf("readings line %d: label required", i+1)
		}
		if m.Role == "" {
			m.Role = model.RoleAmbient
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, errors.New("at least one reading is required")
	}
	return out, nil
}

// Adapter polls one endpoint.
type Adapter struct {
	id      string
	cfg     Config
	metrics []Metric
	header  string
	hc      *http.Client
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.URL, nil)
	if err != nil {
		return nil, err
	}
	if a.cfg.HeaderName != "" && a.header != "" {
		req.Header.Set(a.cfg.HeaderName, a.header)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return []model.Device{Build(a.id, a.cfg, a.metrics, body, sources.Now())}, nil
}

// Lookup resolves a dotted path in decoded JSON.
func Lookup(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, p := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			nv, ok := x[p]
			if !ok {
				return nil, false
			}
			v = nv
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
	}
	return v, true
}

func num(v any) *float64 {
	switch x := v.(type) {
	case float64:
		return &x
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return &f
		}
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return &f
		}
	}
	return nil
}

// Build converts a response body into a device (pure; tested).
func Build(integration string, cfg Config, metrics []Metric, body []byte, now time.Time) model.Device {
	kind := model.Kind(cfg.Kind)
	if kind == "" {
		kind = model.KindEnvironment
	}
	d := model.Device{
		ID:               "http:" + integration,
		Name:             cfg.Name,
		Kind:             kind,
		Icon:             "thermometer",
		Subtitle:         "Environment sensor",
		SourceStatus:     model.StatusOK,
		SourceSeverity:   model.StatusOK,
		LastSeen:         now,
		ExpectedInterval: 60,
		Sources:          []model.SourceRef{{Integration: integration, Type: "http", Detail: hostOf(cfg.URL), LastSeen: now}},
	}
	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		doc = strings.TrimSpace(string(body))
	}
	if cfg.ObservedAtPath != "" {
		if v, ok := Lookup(doc, cfg.ObservedAtPath); ok {
			if t, ok := parseTime(v); ok && t.Before(now) {
				d.LastSeen = t
				d.Sources[0].LastSeen = t
			}
		}
	}
	if cfg.IntervalPath != "" {
		if v, ok := Lookup(doc, cfg.IntervalPath); ok {
			if f := num(v); f != nil && *f > 0 {
				d.ExpectedInterval = int(*f)
				if d.ExpectedInterval < 60 {
					d.ExpectedInterval = 60
				}
			}
		}
	}
	missing := 0
	for _, m := range metrics {
		v, _ := Lookup(doc, m.Path)
		val := num(v)
		if s, ok := v.(string); ok && (s == "unavailable" || s == "unknown") {
			val = nil
		}
		if val == nil {
			missing++
		}
		id := "http/" + strings.ToLower(strings.ReplaceAll(m.Label, " ", "_"))
		switch {
		case strings.EqualFold(m.Unit, "C") || strings.EqualFold(m.Unit, "°C"):
			d.Temps = append(d.Temps, model.Sensor{ID: id, Label: m.Label, Role: m.Role, Value: val, Unit: "C", Source: "http", Valid: thermal.Valid(m.Role, val), Group: m.Label})
		case strings.EqualFold(m.Unit, "F") || strings.EqualFold(m.Unit, "°F"):
			if val != nil {
				c := (*val - 32) * 5 / 9
				val = &c
			}
			d.Temps = append(d.Temps, model.Sensor{ID: id, Label: m.Label, Role: m.Role, Value: val, Unit: "C", Source: "http", Valid: thermal.Valid(m.Role, val), Group: m.Label})
		default:
			role := m.Role
			if role == model.RoleAmbient && strings.Contains(m.Unit, "%") {
				role = "humidity"
			}
			d.Other = append(d.Other, model.Sensor{ID: id, Label: m.Label, Role: role, Value: val, Unit: m.Unit, Source: "http", Valid: val != nil && (role != "humidity" || (*val >= 0 && *val <= 100))})
		}
	}
	if missing == len(metrics) {
		d.SourceStatus = model.StatusUnknown
		d.Reasons = append(d.Reasons, model.Reason{Code: "no_readings", Severity: model.SevWarning, Text: "Endpoint responded but no configured reading was found"})
	}
	for _, line := range strings.Split(cfg.Facts, "\n") {
		label, path, ok := strings.Cut(strings.TrimSpace(line), "|")
		if !ok || strings.TrimSpace(label) == "" {
			continue
		}
		if v, ok := Lookup(doc, strings.TrimSpace(path)); ok && v != nil {
			txt := fmt.Sprint(v)
			if f, isNum := v.(float64); isNum {
				txt = strconv.FormatFloat(f, 'f', -1, 64)
			}
			if txt != "" {
				d.Facts = append(d.Facts, model.Fact{Label: strings.TrimSpace(label), Value: txt})
			}
		}
	}
	d.Facts = append(d.Facts, model.Fact{Label: "Endpoint", Value: hostOf(cfg.URL)})
	return d
}

func parseTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case string:
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			return t, true
		}
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return time.Unix(int64(f), 0), true
		}
	case float64:
		if x > 1e12 {
			return time.UnixMilli(int64(x)), true
		}
		return time.Unix(int64(x), 0), true
	}
	return time.Time{}, false
}

func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return u.Host
}
