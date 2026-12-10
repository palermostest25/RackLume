// SPDX-License-Identifier: MIT

// Package nut reads UPS state from an existing Network UPS Tools server
// (upsd, TCP 3493) using only read commands (LIST UPS, LIST VAR). It never
// issues INSTCMD, SET or FSD.
package nut

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Config for one NUT server.
type Config struct {
	Host     string `json:"host"`
	Port     int    `json:"port,omitempty"`
	UPS      string `json:"ups,omitempty"` // empty = all UPSes on the server
	Username string `json:"username,omitempty"`
}

func init() {
	sources.Register(sources.Spec{
		Type:        "nut",
		Label:       "UPS (NUT)",
		Description: "UPS status, charge, runtime and load from an existing NUT server (read-only).",
		Interval:    10,
		Fields: []sources.Field{
			{Key: "host", Label: "NUT server host", Kind: "text", Required: true, Placeholder: "nut.lan"},
			{Key: "port", Label: "Port", Kind: "number", Default: 3493},
			{Key: "ups", Label: "UPS name", Kind: "text", Help: "Leave empty to show every UPS on the server."},
			{Key: "username", Label: "Username (optional)", Kind: "text", Help: "Only needed if upsd restricts reads. Use a read-only (no actions) user."},
			{Key: "password", Label: "Password (optional)", Kind: "password", Secret: true},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			if c.Host == "" {
				return nil, errors.New("host is required")
			}
			if c.Port == 0 {
				c.Port = 3493
			}
			return &Adapter{id: id, cfg: c, password: secret("password")}, nil
		},
	})
}

// Adapter polls one upsd.
type Adapter struct {
	id       string
	cfg      Config
	password string
}

type conn struct {
	c net.Conn
	r *bufio.Reader
}

func (c *conn) cmd(line string) error {
	_ = c.c.SetDeadline(time.Now().Add(8 * time.Second))
	_, err := fmt.Fprintf(c.c, "%s\n", line)
	return err
}

func (c *conn) readLine() (string, error) {
	s, err := c.r.ReadString('\n')
	return strings.TrimRight(s, "\r\n"), err
}

func (c *conn) list(query, kind string) ([][]string, error) {
	if err := c.cmd("LIST " + query); err != nil {
		return nil, err
	}
	first, err := c.readLine()
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(first, "ERR ") {
		return nil, fmt.Errorf("upsd: %s", strings.TrimPrefix(first, "ERR "))
	}
	if !strings.HasPrefix(first, "BEGIN LIST ") {
		return nil, fmt.Errorf("upsd: unexpected reply %q", first)
	}
	var out [][]string
	for i := 0; i < 2000; i++ {
		l, err := c.readLine()
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(l, "END LIST ") {
			return out, nil
		}
		f := splitQuoted(l)
		if len(f) > 0 && f[0] == kind {
			out = append(out, f[1:])
		}
	}
	return nil, errors.New("upsd: list too long")
}

// splitQuoted splits a NUT protocol line honouring "quoted strings".
func splitQuoted(s string) []string {
	var out []string
	var cur strings.Builder
	inQ, esc := false, false
	flush := func() {
		out = append(out, cur.String())
		cur.Reset()
	}
	started := false
	for _, r := range s {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\' && inQ:
			esc = true
		case r == '"':
			inQ = !inQ
			started = true
		case r == ' ' && !inQ:
			if started || cur.Len() > 0 {
				flush()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started || cur.Len() > 0 {
		flush()
	}
	return out
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", net.JoinHostPort(a.cfg.Host, strconv.Itoa(a.cfg.Port)))
	if err != nil {
		return nil, err
	}
	defer nc.Close()
	c := &conn{c: nc, r: bufio.NewReader(nc)}
	if a.cfg.Username != "" {
		if err := c.cmd("USERNAME " + a.cfg.Username); err != nil {
			return nil, err
		}
		if l, _ := c.readLine(); !strings.HasPrefix(l, "OK") {
			return nil, fmt.Errorf("upsd USERNAME: %s", l)
		}
		if err := c.cmd("PASSWORD " + a.password); err != nil {
			return nil, err
		}
		if l, _ := c.readLine(); !strings.HasPrefix(l, "OK") {
			return nil, fmt.Errorf("upsd PASSWORD rejected")
		}
	}
	names := []string{}
	if a.cfg.UPS != "" {
		names = append(names, a.cfg.UPS)
	} else {
		ups, err := c.list("UPS", "UPS")
		if err != nil {
			return nil, err
		}
		for _, u := range ups {
			if len(u) > 0 {
				names = append(names, u[0])
			}
		}
	}
	now := sources.Now()
	var out []model.Device
	for _, n := range names {
		rows, err := c.list("VAR "+n, "VAR")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		vars := map[string]string{}
		for _, r := range rows {
			if len(r) >= 3 {
				vars[r[1]] = r[2]
			}
		}
		out = append(out, Device(a.id, a.cfg.Host, n, vars, now))
	}
	_ = c.cmd("LOGOUT")
	return out, nil
}

func num(vars map[string]string, k string) *float64 {
	s, ok := vars[k]
	if !ok {
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return &f
}

// Device converts NUT variables to a canonical UPS device (pure; tested).
func Device(integration, host, name string, vars map[string]string, now time.Time) model.Device {
	status := strings.Fields(vars["ups.status"])
	has := func(f string) bool {
		for _, s := range status {
			if s == f {
				return true
			}
		}
		return false
	}
	u := &model.UPS{
		OnBattery:   has("OB"),
		LowBattery:  has("LB"),
		StatusText:  statusText(status),
		Charge:      num(vars, "battery.charge"),
		RuntimeSec:  num(vars, "battery.runtime"),
		LoadPercent: num(vars, "ups.load"),
		InputV:      num(vars, "input.voltage"),
		OutputV:     num(vars, "output.voltage"),
	}
	model_ := strings.TrimSpace(strings.TrimSpace(vars["ups.mfr"]+" "+vars["ups.model"]) + "")
	if model_ == "" {
		model_ = strings.TrimSpace(vars["device.mfr"] + " " + vars["device.model"])
	}
	d := model.Device{
		ID:               fmt.Sprintf("nut:%s:%s@%s", integration, name, host),
		Name:             name,
		Kind:             model.KindUPS,
		Icon:             "ups",
		Subtitle:         strings.TrimSpace("UPS " + model_),
		SourceStatus:     model.StatusOK,
		SourceSeverity:   model.StatusOK,
		LastSeen:         now,
		ExpectedInterval: 10,
		UPS:              u,
		Sources:          []model.SourceRef{{Integration: integration, Type: "nut", Detail: name + "@" + host, LastSeen: now}},
		Serial:           vars["ups.serial"],
	}
	if len(status) == 0 {
		d.SourceSeverity = model.StatusUnknown
		d.Reasons = append(d.Reasons, model.Reason{Code: "ups_status_unknown", Severity: model.SevWarning, Text: "UPS did not report a status"})
	}
	if has("OB") {
		d.SourceSeverity = model.StatusWarning
		d.Reasons = append(d.Reasons, model.Reason{Code: "ups_on_battery", Severity: model.SevWarning, Text: "Running on battery"})
	}
	if has("LB") {
		d.SourceSeverity = model.StatusCritical
		d.Reasons = append(d.Reasons, model.Reason{Code: "ups_low_battery", Severity: model.SevCritical, Text: "Battery low"})
	}
	if has("RB") {
		d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
		d.Reasons = append(d.Reasons, model.Reason{Code: "ups_replace_battery", Severity: model.SevWarning, Text: "Battery needs replacement"})
	}
	if has("OVER") {
		d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusCritical)
		d.Reasons = append(d.Reasons, model.Reason{Code: "ups_overload", Severity: model.SevCritical, Text: "UPS overloaded"})
	}
	if v := num(vars, "ups.temperature"); v != nil {
		d.Temps = append(d.Temps, model.Sensor{ID: "nut/ups.temperature", Label: "UPS", Role: model.RoleUPS, Value: v, Unit: "C", Source: "nut", Valid: thermal.Valid(model.RoleUPS, v), Group: "UPS"})
	}
	if v := num(vars, "battery.temperature"); v != nil {
		d.Temps = append(d.Temps, model.Sensor{ID: "nut/battery.temperature", Label: "Battery", Role: model.RoleUPS, Value: v, Unit: "C", Source: "nut", Valid: thermal.Valid(model.RoleUPS, v), Group: "UPS"})
	}
	if v := num(vars, "ups.realpower"); v != nil {
		d.Power = append(d.Power, model.Sensor{ID: "nut/ups.realpower", Label: "Output power", Role: model.RoleUPS, Value: v, Unit: "W", Source: "nut", Valid: true})
	} else if l, p := u.LoadPercent, num(vars, "ups.realpower.nominal"); l != nil && p != nil {
		w := *l / 100 * *p
		d.Power = append(d.Power, model.Sensor{ID: "nut/estimated-power", Label: "Output power (estimated)", Role: model.RoleUPS, Value: &w, Unit: "W", Source: "nut", Valid: true})
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		if strings.HasPrefix(k, "driver.") || strings.HasPrefix(k, "ups.delay") || strings.HasPrefix(k, "ups.timer") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d.Facts = append(d.Facts, model.Fact{Label: k, Value: vars[k]})
	}
	return d
}

func statusText(flags []string) string {
	words := map[string]string{
		"OL": "Online", "OB": "On battery", "LB": "Low battery", "HB": "High battery",
		"RB": "Replace battery", "CHRG": "Charging", "DISCHRG": "Discharging",
		"BYPASS": "Bypass", "CAL": "Calibrating", "OFF": "Off", "OVER": "Overloaded",
		"TRIM": "Trimming voltage", "BOOST": "Boosting voltage", "FSD": "Forced shutdown",
	}
	var out []string
	for _, f := range flags {
		if w, ok := words[f]; ok {
			out = append(out, w)
		} else {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return "Unknown"
	}
	return strings.Join(out, ", ")
}
