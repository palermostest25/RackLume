// SPDX-License-Identifier: MIT

// Package redfish reads hardware health from a BMC (HPE iLO 4+, Dell iDRAC
// 7+, Supermicro, Lenovo XCC) over the DMTF Redfish REST API using GET
// requests only. Use a read-only BMC account.
package redfish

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

// Config for one BMC.
type Config struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "redfish",
		Label:       "Server BMC (Redfish)",
		Description: "Inlet/exhaust temperatures, fans, power and hardware health from iLO, iDRAC, Supermicro or XCC via Redfish (read-only).",
		Interval:    30,
		Fields: []sources.Field{
			{Key: "url", Label: "BMC URL", Kind: "url", Required: true, Placeholder: "https://ilo.lan"},
			{Key: "username", Label: "Username", Kind: "text", Required: true, Help: "Create a read-only (login/monitor) BMC account."},
			{Key: "password", Label: "Password", Kind: "password", Secret: true, Required: true},
			{Key: "name", Label: "Display name", Kind: "text"},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "BMCs usually use self-signed certificates: pin the SHA-256 fingerprint shown on the BMC's certificate page."},
			{Key: "caPem", Label: "Custom CA (PEM)", Kind: "textarea"},
			{Key: "insecure", Label: "Skip TLS verification (not recommended)", Kind: "bool"},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c, secret("password"))
		},
	})
}

// Adapter polls one BMC.
type Adapter struct {
	id   string
	cfg  Config
	base *url.URL
	pass string
	hc   *http.Client
}

// New builds an adapter.
func New(id string, c Config, password string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("BMC URL must be https://host")
	}
	hc, err := httpx.Client(c.TLSOptions, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return &Adapter{id: id, cfg: c, base: u, pass: password, hc: hc}, nil
}

func (a *Adapter) get(ctx context.Context, path string, out any) error {
	u := *a.base
	if p, err := url.Parse(path); err == nil && p.Path != "" {
		u.Path = p.Path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(a.cfg.Username, a.pass)
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("BMC rejected the credentials (401)")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", u.Path, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

type link struct {
	ID string `json:"@odata.id"`
}

type collection struct {
	Members []link `json:"Members"`
}

type status struct {
	State  string `json:"State"`
	Health string `json:"Health"`
}

// System is the subset of ComputerSystem we read.
type System struct {
	ID           string `json:"Id"`
	Name         string `json:"Name"`
	HostName     string `json:"HostName"`
	Manufacturer string `json:"Manufacturer"`
	Model        string `json:"Model"`
	SerialNumber string `json:"SerialNumber"`
	UUID         string `json:"UUID"`
	PowerState   string `json:"PowerState"`
	BiosVersion  string `json:"BiosVersion"`
	Status       status `json:"Status"`
}

// Thermal is the legacy Thermal resource (widely supported incl. iLO 4).
type Thermal struct {
	Temperatures []struct {
		MemberID                  string   `json:"MemberId"`
		Name                      string   `json:"Name"`
		ReadingCelsius            *float64 `json:"ReadingCelsius"`
		PhysicalContext           string   `json:"PhysicalContext"`
		UpperThresholdNonCritical *float64 `json:"UpperThresholdNonCritical"`
		UpperThresholdCritical    *float64 `json:"UpperThresholdCritical"`
		Status                    status   `json:"Status"`
	} `json:"Temperatures"`
	Fans []struct {
		MemberID     string   `json:"MemberId"`
		Name         string   `json:"Name"`
		FanName      string   `json:"FanName"`
		Reading      *float64 `json:"Reading"`
		ReadingUnits string   `json:"ReadingUnits"`
		Status       status   `json:"Status"`
	} `json:"Fans"`
}

// Power is the legacy Power resource.
type Power struct {
	PowerControl []struct {
		PowerConsumedWatts *float64 `json:"PowerConsumedWatts"`
	} `json:"PowerControl"`
	PowerSupplies []struct {
		MemberID string `json:"MemberId"`
		Name     string `json:"Name"`
		Status   status `json:"Status"`
	} `json:"PowerSupplies"`
}

type chassis struct {
	ID      string `json:"Id"`
	Thermal link   `json:"Thermal"`
	Power   link   `json:"Power"`
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	var systems collection
	if err := a.get(ctx, "/redfish/v1/Systems", &systems); err != nil {
		return nil, err
	}
	if len(systems.Members) == 0 {
		return nil, errors.New("BMC lists no systems")
	}
	var sys System
	if err := a.get(ctx, systems.Members[0].ID, &sys); err != nil {
		return nil, err
	}
	var chs collection
	if err := a.get(ctx, "/redfish/v1/Chassis", &chs); err != nil {
		return nil, err
	}
	var th Thermal
	var pw Power
	for _, m := range chs.Members {
		var c chassis
		if err := a.get(ctx, m.ID, &c); err != nil {
			continue
		}
		if c.Thermal.ID != "" && len(th.Temperatures) == 0 {
			_ = a.get(ctx, c.Thermal.ID, &th)
		}
		if c.Power.ID != "" && len(pw.PowerSupplies) == 0 && len(pw.PowerControl) == 0 {
			_ = a.get(ctx, c.Power.ID, &pw)
		}
	}
	return []model.Device{Device(a.id, a.cfg.Name, a.base.Host, sys, th, pw, sources.Now())}, nil
}

func roleFor(ctx, name string) (model.SensorRole, bool) {
	c := strings.ToLower(ctx)
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "ps ") || strings.Contains(n, "power supply") || strings.Contains(n, "psu") || c == "powersupply":
		// "12-PS 2 Inlet" is the PSU's own intake, not room air.
		return model.RoleBoard, true
	case c == "intake" || strings.Contains(n, "inlet") || strings.Contains(n, "ambient"):
		return model.RoleInlet, false
	case c == "exhaust" || strings.Contains(n, "exhaust"):
		return model.RoleExhaust, false
	case c == "cpu" || strings.Contains(n, "cpu") || strings.Contains(n, "proc"):
		return model.RoleCPU, false
	case c == "gpu":
		return model.RoleGPU, false
	case c == "storagedevice" || strings.Contains(n, "hd") || strings.Contains(n, "drive"):
		return model.RoleDisk, true
	case c == "room":
		return model.RoleAmbient, false
	}
	return model.RoleChassis, true
}

func healthSev(h string) model.Status {
	switch strings.ToLower(h) {
	case "warning":
		return model.StatusWarning
	case "critical":
		return model.StatusCritical
	}
	return model.StatusOK
}

// Device converts Redfish resources into one BMC device (pure; tested).
func Device(integration, name, host string, sys System, th Thermal, pw Power, now time.Time) model.Device {
	disp := name
	if disp == "" {
		disp = firstNonEmpty(sys.HostName, strings.TrimSpace(sys.Manufacturer+" "+sys.Model), host)
	}
	d := model.Device{
		ID:               "redfish:" + integration + ":" + firstNonEmpty(sys.SerialNumber, sys.UUID, host),
		Name:             disp,
		Kind:             model.KindBMC,
		Icon:             "server",
		Subtitle:         strings.TrimSpace(sys.Manufacturer + " " + sys.Model),
		SourceStatus:     model.StatusOK,
		SourceSeverity:   healthSev(sys.Status.Health),
		LastSeen:         now,
		ExpectedInterval: 30,
		Sources:          []model.SourceRef{{Integration: integration, Type: "redfish", Detail: host, LastSeen: now}},
		Serial:           sys.SerialNumber,
		Hostnames:        nonEmpty(sys.HostName),
	}
	if d.SourceSeverity != model.StatusOK {
		d.Reasons = append(d.Reasons, model.Reason{Code: "bmc_system_health", Severity: model.Severity(strings.ToLower(sys.Status.Health)), Text: "BMC reports system health " + sys.Status.Health})
	}
	if strings.EqualFold(sys.PowerState, "Off") {
		d.SourceStatus = model.StatusOffline
		d.Reasons = append(d.Reasons, model.Reason{Code: "powered_off", Severity: model.SevCritical, Text: "Server is powered off (BMC reachable)"})
	}
	for _, t := range th.Temperatures {
		if strings.EqualFold(t.Status.State, "Absent") || strings.EqualFold(t.Status.State, "Disabled") {
			continue
		}
		role, hidden := roleFor(t.PhysicalContext, t.Name)
		s := model.Sensor{ID: "redfish/" + firstNonEmpty(t.MemberID, t.Name), Label: t.Name, Role: role, Value: t.ReadingCelsius, Unit: "C", Source: "redfish", Valid: thermal.Valid(role, t.ReadingCelsius), Hidden: hidden, Group: t.PhysicalContext}
		// Device-provided limits take precedence over RackLume defaults.
		if t.UpperThresholdNonCritical != nil && *t.UpperThresholdNonCritical > 0 {
			s.Warn = t.UpperThresholdNonCritical
		}
		if t.UpperThresholdCritical != nil && *t.UpperThresholdCritical > 0 {
			s.Crit = t.UpperThresholdCritical
		}
		d.Temps = append(d.Temps, s)
		if sev := healthSev(t.Status.Health); sev != model.StatusOK {
			d.SourceSeverity = model.Worst(d.SourceSeverity, sev)
			d.Reasons = append(d.Reasons, model.Reason{Code: "bmc_temp", Severity: model.Severity(strings.ToLower(t.Status.Health)), Text: t.Name + " health " + t.Status.Health})
		}
	}
	for _, f := range th.Fans {
		if strings.EqualFold(f.Status.State, "Absent") {
			continue
		}
		unit := "RPM"
		if strings.EqualFold(f.ReadingUnits, "Percent") {
			unit = "%"
		}
		label := firstNonEmpty(f.Name, f.FanName, f.MemberID)
		d.Fans = append(d.Fans, model.Sensor{ID: "redfish/fan/" + firstNonEmpty(f.MemberID, label), Label: label, Role: model.RoleChassis, Value: f.Reading, Unit: unit, Source: "redfish", Valid: f.Reading != nil})
		if sev := healthSev(f.Status.Health); sev != model.StatusOK {
			d.SourceSeverity = model.Worst(d.SourceSeverity, sev)
			d.Reasons = append(d.Reasons, model.Reason{Code: "bmc_fan", Severity: model.Severity(strings.ToLower(f.Status.Health)), Text: label + " health " + f.Status.Health})
		}
	}
	for _, pc := range pw.PowerControl {
		if pc.PowerConsumedWatts != nil {
			d.Power = append(d.Power, model.Sensor{ID: "redfish/power", Label: "Server power", Role: model.RoleOther, Value: pc.PowerConsumedWatts, Unit: "W", Source: "redfish", Valid: true})
			break
		}
	}
	for i, ps := range pw.PowerSupplies {
		if strings.EqualFold(ps.Status.State, "Absent") {
			continue
		}
		if sev := healthSev(ps.Status.Health); sev != model.StatusOK {
			d.SourceSeverity = model.Worst(d.SourceSeverity, sev)
			d.Reasons = append(d.Reasons, model.Reason{Code: "bmc_psu", Severity: model.Severity(strings.ToLower(ps.Status.Health)), Text: psuText(ps.Name, ps.MemberID, i, ps.Status.Health, ps.Status.State)})
		}
	}
	d.Facts = append(d.Facts,
		model.Fact{Label: "Model", Value: strings.TrimSpace(sys.Manufacturer + " " + sys.Model)},
		model.Fact{Label: "Serial", Value: sys.SerialNumber},
		model.Fact{Label: "BIOS", Value: sys.BiosVersion},
		model.Fact{Label: "Power state", Value: sys.PowerState},
		model.Fact{Label: "BMC", Value: host},
	)
	return d
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, x := range s {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

// psuText names a power supply the way the label on the chassis does
// ("Power supply 1") rather than iLO's "HpServerPowerSupply".
func psuText(name, member string, idx int, health, state string) string {
	label := name
	if label == "" || !strings.ContainsAny(label, "0123456789") {
		n := member
		if n == "" || !strings.ContainsAny(n, "0123456789") {
			n = fmt.Sprint(idx + 1)
		} else if v, err := strconv.Atoi(n); err == nil {
			n = fmt.Sprint(v + 1) // Redfish member IDs are 0-based
		}
		label = "Power supply " + n
	}
	t := label + ": " + strings.ToLower(health)
	if state != "" && !strings.EqualFold(state, "Enabled") {
		t += " (" + strings.ToLower(strings.TrimPrefix(state, "Unavailable")) + ")"
	}
	return t
}
