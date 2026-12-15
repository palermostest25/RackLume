// SPDX-License-Identifier: MIT

// Package unifi reads a UniFi Network application (UniFi OS console or a
// classic controller) with an API key: gateway WAN/Internet health, switch
// ports and PoE, access points and client counts. Read-only: only GET
// requests are issued.
package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Config for one UniFi site.
type Config struct {
	URL     string `json:"url"`
	Site    string `json:"site,omitempty"`
	Classic bool   `json:"classic,omitempty"` // classic controller (no /proxy/network prefix)
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "unifi",
		Label:       "UniFi Network",
		Description: "Gateway WAN and Internet health, switches (ports, PoE), access points and clients from a UniFi console, using a read-only API key.",
		Interval:    30,
		Fields: []sources.Field{
			{Key: "url", Label: "Console URL", Kind: "url", Required: true, Placeholder: "https://192.168.1.1"},
			{Key: "apiKey", Label: "API key", Kind: "password", Secret: true, Required: true, Help: "UniFi Network → Settings → Control Plane → Integrations → Create API key."},
			{Key: "site", Label: "Site", Kind: "text", Placeholder: "default"},
			{Key: "classic", Label: "Classic controller (not a UniFi OS console)", Kind: "bool"},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "UniFi consoles use a self-signed certificate: pin its SHA-256 fingerprint."},
			{Key: "insecure", Label: "Skip TLS verification (not recommended)", Kind: "bool"},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c, secret("apiKey"))
		},
	})
}

// Adapter polls one site.
type Adapter struct {
	id   string
	cfg  Config
	base *url.URL
	key  string
	hc   *http.Client
}

// New builds an adapter.
func New(id string, c Config, key string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("console URL must be https://host")
	}
	if key == "" {
		return nil, errors.New("API key is required")
	}
	if c.Site == "" {
		c.Site = "default"
	}
	hc, err := httpx.Client(c.TLSOptions, 15*time.Second)
	if err != nil {
		return nil, err
	}
	return &Adapter{id: id, cfg: c, base: u, key: key, hc: hc}, nil
}

func (a *Adapter) get(ctx context.Context, path string, out any) error {
	prefix := "/proxy/network"
	if a.cfg.Classic {
		prefix = ""
	}
	u := a.base.String() + prefix + "/api/s/" + url.PathEscape(a.cfg.Site) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-KEY", a.key)
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("UniFi rejected the API key (HTTP %d)", resp.StatusCode)
	default:
		return fmt.Errorf("GET %s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	var health struct {
		Data []Health `json:"data"`
	}
	if err := a.get(ctx, "/stat/health", &health); err != nil {
		return nil, err
	}
	var devs struct {
		Data []Device `json:"data"`
	}
	if err := a.get(ctx, "/stat/device", &devs); err != nil {
		return nil, err
	}
	return Normalize(a.id, a.base.String(), health.Data, devs.Data, sources.Now()), nil
}

// Health is one /stat/health subsystem row.
type Health struct {
	Subsystem string   `json:"subsystem"`
	Status    string   `json:"status"`
	WANIP     string   `json:"wan_ip"`
	ISP       string   `json:"isp_name"`
	Latency   *float64 `json:"latency"`
	NumSta    *int     `json:"num_sta"`
	NumUser   *int     `json:"num_user"`
	Drops     *float64 `json:"drops"`
}

// Device is the subset of /stat/device RackLume uses.
type Device struct {
	MAC          string            `json:"mac"`
	Name         string            `json:"name"`
	Model        string            `json:"model"`
	Type         string            `json:"type"` // udm, ugw, uxg, usw, uap
	State        int               `json:"state"`
	Version      string            `json:"version"`
	IP           string            `json:"ip"`
	Serial       string            `json:"serial"`
	Uptime       *float64          `json:"uptime"`
	LastSeen     *float64          `json:"last_seen"`
	Upgradable   bool              `json:"upgradable"`
	Overheating  bool              `json:"overheating"`
	NumSta       *int              `json:"num_sta"`
	SystemStats  map[string]string `json:"system-stats"`
	GeneralTemp  *float64          `json:"general_temperature"`
	Temperatures []struct {
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Value float64 `json:"value"`
	} `json:"temperatures"`
	PortTable []struct {
		Idx      int     `json:"port_idx"`
		Name     string  `json:"name"`
		Up       bool    `json:"up"`
		Speed    int     `json:"speed"`
		Enable   *bool   `json:"enable"`
		IsUplink bool    `json:"is_uplink"`
		PortPoE  bool    `json:"port_poe"`
		PoEPower string  `json:"poe_power"`
		Media    string  `json:"media"`
		RxRate   float64 `json:"rx_bytes-r"`
		TxRate   float64 `json:"tx_bytes-r"`
	} `json:"port_table"`
	Uplink *struct {
		Name       string  `json:"uplink_device_name"`
		Speed      int     `json:"speed"`
		Up         *bool   `json:"up"`
		RxRate     float64 `json:"rx_bytes-r"`
		TxRate     float64 `json:"tx_bytes-r"`
		RemotePort int     `json:"uplink_remote_port"`
	} `json:"uplink"`
	WAN1 *struct {
		Up      bool     `json:"up"`
		IP      string   `json:"ip"`
		Speed   int      `json:"speed"`
		RxRate  float64  `json:"rx_bytes-r"`
		TxRate  float64  `json:"tx_bytes-r"`
		Latency *float64 `json:"latency"`
	} `json:"wan1"`
}

var modelNames = map[string]string{
	"UDR": "Dream Router", "UDM": "Dream Machine", "UDMPRO": "Dream Machine Pro", "UDMPROSE": "Dream Machine SE",
	"UDMA6A8": "Cloud Gateway Fiber", "UCGMAX": "Cloud Gateway Max", "UCGULTRA": "Cloud Gateway Ultra", "UXG": "Next-Gen Gateway",
	"USMINI": "USW Flex Mini", "US8P60": "USW 8 PoE", "USL16LP": "USW Lite 16 PoE", "USL8LP": "USW Lite 8 PoE",
	"U7PG2": "AC Pro", "U7LR": "AC LR", "U7LT": "AC Lite", "U6LR": "U6 Long-Range", "U6PRO": "U6 Pro", "U6LITE": "U6 Lite",
}

func isGateway(t string) bool { return t == "udm" || t == "ugw" || t == "uxg" }

// Normalize turns UniFi health + devices into canonical devices.
func Normalize(integration, base string, health []Health, devs []Device, now time.Time) []model.Device {
	hs := map[string]Health{}
	for _, h := range health {
		hs[h.Subsystem] = h
	}
	var out []model.Device
	for _, u := range devs {
		mname := modelNames[u.Model]
		if mname == "" {
			mname = u.Model
		}
		name := u.Name
		if name == "" {
			name = mname
		}
		d := model.Device{
			ID:               "unifi:" + integration + ":" + strings.ToLower(u.MAC),
			Name:             name,
			Kind:             model.KindNetwork,
			Subtitle:         "UniFi " + mname,
			Icon:             map[bool]string{true: "router", false: "network"}[isGateway(u.Type)],
			SourceStatus:     model.StatusOK,
			SourceSeverity:   model.StatusOK,
			ExpectedInterval: 30,
			LastSeen:         now,
			Link:             base,
			Network:          &model.Network{},
			IPs:              nonEmpty(u.IP),
			Serial:           u.Serial,
		}
		if u.Type == "uap" {
			d.Icon = "wifi"
		}
		// A connected device is vouched for by the controller right now; its
		// last_seen lags by up to a minute and would read as stale.
		if u.State != 1 && u.LastSeen != nil && *u.LastSeen > 0 {
			d.LastSeen = time.Unix(int64(*u.LastSeen), 0)
		}
		switch u.State {
		case 1:
		case 0:
			d.SourceStatus = model.StatusOffline
			d.Reasons = append(d.Reasons, model.Reason{Code: "unifi_disconnected", Severity: model.SevCritical, Text: name + " is disconnected from the controller"})
		default:
			d.SourceSeverity = model.StatusWarning
			d.Reasons = append(d.Reasons, model.Reason{Code: "unifi_state", Severity: model.SevWarning, Text: fmt.Sprintf("Device state %s", stateName(u.State))})
		}
		if u.Overheating {
			d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
			d.Reasons = append(d.Reasons, model.Reason{Code: "unifi_overheating", Severity: model.SevWarning, Text: "Device reports overheating"})
		}
		if u.Uptime != nil {
			d.UptimeS = *u.Uptime
		}
		if v, ok := pf(u.SystemStats["cpu"]); ok && u.State == 1 {
			d.CPU = &v
		}
		if v, ok := pf(u.SystemStats["mem"]); ok && u.State == 1 {
			d.Memory = &model.Usage{Used: v, Total: 100, Percent: model.F(v)}
		}
		for _, t := range u.Temperatures {
			role := model.RoleBoard
			if strings.EqualFold(t.Type, "cpu") {
				role = model.RoleCPU
			}
			d.Temps = append(d.Temps, thermalSensor("unifi/"+strings.ToLower(t.Name), t.Name, role, t.Value))
		}
		if len(u.Temperatures) == 0 && u.GeneralTemp != nil {
			d.Temps = append(d.Temps, thermalSensor("unifi/general", "Board", model.RoleBoard, *u.GeneralTemp))
		}
		n := d.Network
		var poe float64
		for _, p := range u.PortTable {
			port := model.Port{N: p.Idx, Name: p.Name, Up: p.Up, Uplink: p.IsUplink, PoE: p.PortPoE, SFP: strings.Contains(strings.ToUpper(p.Media), "SFP"), RateBps: (p.RxRate + p.TxRate) * 8}
			if p.Up {
				port.SpeedMbps = p.Speed
				n.PortsUp++
			}
			if p.Enable != nil && !*p.Enable {
				port.Disabled = true
			}
			if w, ok := pf(p.PoEPower); ok {
				poe += w
			}
			n.Ports = append(n.Ports, port)
			n.PortsTotal++
		}
		sort.Slice(n.Ports, func(i, j int) bool { return n.Ports[i].N < n.Ports[j].N })
		if poe > 0 {
			n.PoEW = model.F(poe)
		}
		if u.NumSta != nil && u.State == 1 {
			c := *u.NumSta
			n.Clients = &c
		}
		if u.Uplink != nil && u.Uplink.Name != "" {
			n.Uplink = u.Uplink.Name
			if u.Uplink.Speed > 0 {
				n.Uplink += fmt.Sprintf(" · %s", speed(u.Uplink.Speed))
			}
		}
		if u.Uplink != nil && u.State == 1 && !isGateway(u.Type) {
			n.InBps, n.OutBps = model.F(u.Uplink.RxRate*8), model.F(u.Uplink.TxRate*8)
		}
		if isGateway(u.Type) {
			d.Icon = "router"
			if w := u.WAN1; w != nil {
				n.WAN = map[bool]string{true: "up", false: "down"}[w.Up]
				n.WANIP = w.IP
				n.InBps, n.OutBps = model.F(w.RxRate*8), model.F(w.TxRate*8)
				if !w.Up {
					d.SourceSeverity = model.StatusCritical
					d.Reasons = append(d.Reasons, model.Reason{Code: "unifi_wan_down", Severity: model.SevCritical, Text: "WAN is down"})
				}
			}
			if h, ok := hs["wan"]; ok {
				n.ISP = h.ISP
				if n.WANIP == "" {
					n.WANIP = h.WANIP
				}
				if h.NumSta != nil {
					c := *h.NumSta
					n.Clients = &c
				}
			}
			if h, ok := hs["www"]; ok {
				n.LatencyMs = h.Latency
				if h.Status != "" && h.Status != "ok" && u.State == 1 {
					d.SourceSeverity = model.Worst(d.SourceSeverity, model.StatusWarning)
					d.Reasons = append(d.Reasons, model.Reason{Code: "unifi_internet", Severity: model.SevWarning, Text: "Internet health: " + h.Status})
				}
			}
		}
		d.Facts = compact([]model.Fact{
			{Label: "Model", Value: mname},
			{Label: "Firmware", Value: u.Version},
			{Label: "IP", Value: u.IP},
			{Label: "MAC", Value: u.MAC},
		})
		if u.Upgradable {
			d.Facts = append(d.Facts, model.Fact{Label: "Update", Value: "Firmware update available"})
		}
		d.Sources = []model.SourceRef{{Integration: integration, Type: "unifi", Detail: u.Model, LastSeen: d.LastSeen}}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return order(out[i]) < order(out[j]) })
	return out
}

func order(d model.Device) int {
	switch d.Icon {
	case "router":
		return 0
	case "network":
		return 1
	}
	return 2
}

func thermalSensor(id, label string, role model.SensorRole, v float64) model.Sensor {
	s := model.Sensor{ID: id, Label: label, Role: role, Unit: "C", Source: "unifi", Value: model.F(v)}
	s.Valid = thermal.Valid(role, s.Value)
	return s
}

func stateName(s int) string {
	switch s {
	case 2:
		return "pending adoption"
	case 4:
		return "upgrading"
	case 5:
		return "provisioning"
	case 6:
		return "heartbeat missed"
	case 7:
		return "adopting"
	case 9:
		return "adoption failed"
	case 10:
		return "isolated"
	}
	return strconv.Itoa(s)
}

func speed(mbps int) string {
	if mbps >= 1000 {
		return fmt.Sprintf("%g Gbps", float64(mbps)/1000)
	}
	return fmt.Sprintf("%d Mbps", mbps)
}

func pf(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func compact(fs []model.Fact) []model.Fact {
	var out []model.Fact
	for _, f := range fs {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}
