// SPDX-License-Identifier: MIT

// Package truenas reads temperatures (CPU and every disk) from TrueNAS SCALE
// 25.04+ over its JSON-RPC WebSocket API with a read-only API key. Pulse
// already covers pools, apps and alerts; this adapter fills the thermal gap
// and is merged into the Pulse TrueNAS tile. Only read methods are called.
package truenas

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Config for one TrueNAS system.
type Config struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "truenas",
		Label:       "TrueNAS (temperatures)",
		Description: "CPU and per-disk temperatures straight from TrueNAS SCALE (25.04+) with a read-only API key. Merge it into the TrueNAS tile from Pulse.",
		Interval:    60,
		Fields: []sources.Field{
			{Key: "url", Label: "TrueNAS URL", Kind: "url", Required: true, Placeholder: "https://truenas.lan"},
			{Key: "username", Label: "API key owner", Kind: "text", Required: true, Help: "A user with the Read-Only Administrator role."},
			{Key: "apiKey", Label: "API key", Kind: "password", Secret: true, Required: true},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "TrueNAS uses a self-signed certificate by default: pin its fingerprint."},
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

// Adapter polls one system.
type Adapter struct {
	id   string
	cfg  Config
	ws   string
	key  string
	tlsc *tls.Config
	seq  atomic.Int64
}

// New builds an adapter.
func New(id string, c Config, key string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("TrueNAS URL must be https://host")
	}
	if c.Username == "" || key == "" {
		return nil, errors.New("API key owner and API key are required")
	}
	hc, err := httpx.Client(c.TLSOptions, 15*time.Second)
	if err != nil {
		return nil, err
	}
	ws := "wss://" + u.Host + "/api/current"
	if u.Scheme == "http" {
		ws = "ws://" + u.Host + "/api/current"
	}
	return &Adapter{id: id, cfg: c, ws: ws, key: key, tlsc: hc.Transport.(*http.Transport).TLSClientConfig}, nil
}

type rpcResp struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
		Data    *struct {
			Reason string `json:"reason"`
		} `json:"data"`
	} `json:"error"`
}

func (a *Adapter) call(c *websocket.Conn, method string, params []any, out any) error {
	id := a.seq.Add(1)
	if params == nil {
		params = []any{}
	}
	if err := c.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return err
	}
	for {
		var r rpcResp
		if err := c.ReadJSON(&r); err != nil {
			return err
		}
		if r.ID != id {
			continue // notifications / other replies
		}
		if r.Error != nil {
			msg := r.Error.Message
			if r.Error.Data != nil && r.Error.Data.Reason != "" {
				msg = r.Error.Data.Reason
			}
			return fmt.Errorf("%s: %s", method, msg)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(r.Result, out)
	}
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	d := websocket.Dialer{TLSClientConfig: a.tlsc, HandshakeTimeout: 10 * time.Second}
	c, _, err := d.DialContext(ctx, a.ws, nil)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", a.ws, err)
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetReadDeadline(dl)
		_ = c.SetWriteDeadline(dl)
	}
	var login struct {
		ResponseType string `json:"response_type"`
	}
	if err := a.call(c, "auth.login_ex", []any{map[string]any{"mechanism": "API_KEY_PLAIN", "username": a.cfg.Username, "api_key": a.key}}, &login); err != nil {
		return nil, err
	}
	if login.ResponseType != "SUCCESS" {
		return nil, fmt.Errorf("TrueNAS rejected the API key (%s)", login.ResponseType)
	}
	var info SystemInfo
	if err := a.call(c, "system.info", nil, &info); err != nil {
		return nil, err
	}
	var temps map[string]*float64
	if err := a.call(c, "disk.temperatures", nil, &temps); err != nil {
		return nil, err
	}
	var disks []DiskInfo
	_ = a.call(c, "disk.query", []any{[]any{}, map[string]any{"select": []string{"name", "serial", "model", "type", "size", "pool"}}}, &disks)
	now := sources.Now()
	var cpu []Report
	_ = a.call(c, "reporting.netdata_get_data", []any{[]any{map[string]any{"name": "cputemp"}}, map[string]any{"start": now.Add(-3 * time.Minute).Unix(), "end": now.Unix()}}, &cpu)
	return []model.Device{Normalize(a.id, info, temps, disks, cpu, now)}, nil
}

// SystemInfo is the subset of system.info used.
type SystemInfo struct {
	Hostname      string  `json:"hostname"`
	Version       string  `json:"version"`
	Model         string  `json:"model"`
	Cores         int     `json:"cores"`
	UptimeSeconds float64 `json:"uptime_seconds"`
}

// DiskInfo is the subset of disk.query used.
type DiskInfo struct {
	Name   string  `json:"name"`
	Serial string  `json:"serial"`
	Model  string  `json:"model"`
	Type   string  `json:"type"`
	Size   float64 `json:"size"`
	Pool   string  `json:"pool"`
}

// Report is one reporting graph result.
type Report struct {
	Legend []string     `json:"legend"`
	Data   [][]*float64 `json:"data"`
}

// Normalize builds the temperature device.
func Normalize(integration string, info SystemInfo, temps map[string]*float64, disks []DiskInfo, cpu []Report, now time.Time) model.Device {
	host := strings.ToLower(info.Hostname)
	d := model.Device{
		ID: "truenas:" + integration, Name: firstNonEmpty(info.Hostname, "TrueNAS"), Kind: model.KindStorage, Icon: "storage",
		Subtitle:     "TrueNAS " + info.Version,
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 60,
		UptimeS:   info.UptimeSeconds,
		Hostnames: []string{host},
		Sources:   []model.SourceRef{{Integration: integration, Type: "truenas", Detail: "temperatures", LastSeen: now}},
	}
	// CPU: TrueNAS reports a package value ("cpu") plus per-core columns.
	if pkg, cores := cpuTemps(cpu); pkg != nil {
		s := model.Sensor{ID: "truenas/cpu", Label: "CPU", Role: model.RoleCPU, Value: pkg, Unit: "C", Source: "truenas", Group: "CPU"}
		s.Valid = thermal.Valid(model.RoleCPU, s.Value)
		d.Temps = append(d.Temps, s)
		d.Primary = s.ID
		if len(cores) > 0 {
			hot := cores[0]
			for _, v := range cores {
				hot = math.Max(hot, v)
			}
			hs := model.Sensor{ID: "truenas/cpu-hottest-core", Label: "Hottest core", Role: model.RoleCPU, Value: model.F(hot), Unit: "C", Source: "truenas", Group: "CPU"}
			hs.Valid = thermal.Valid(model.RoleCPU, hs.Value)
			d.Temps = append(d.Temps, hs)
		}
	}
	byName := map[string]DiskInfo{}
	for _, di := range disks {
		byName[di.Name] = di
	}
	names := make([]string, 0, len(temps))
	for n := range temps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		di := byName[n]
		dk := model.Disk{ID: "truenas/" + firstNonEmpty(di.Serial, n), Device: "/dev/" + n, Model: strings.ReplaceAll(di.Model, "_", " "), Serial: di.Serial, Type: strings.ToLower(di.Type), SizeBytes: di.Size, Pool: di.Pool, Status: model.StatusOK}
		if v := temps[n]; v != nil && thermal.Valid(model.RoleDisk, v) {
			t := math.Round(*v*10) / 10
			dk.Temperature = &t
		}
		d.Disks = append(d.Disks, dk)
	}
	return d
}

// cpuTemps returns the latest package temperature and per-core values.
func cpuTemps(rs []Report) (*float64, []float64) {
	if len(rs) == 0 || len(rs[0].Data) == 0 {
		return nil, nil
	}
	r := rs[0]
	for i := len(r.Data) - 1; i >= 0; i-- {
		row := r.Data[i]
		var pkg *float64
		var cores []float64
		for j, v := range row {
			if j >= len(r.Legend) || v == nil {
				continue
			}
			switch name := r.Legend[j]; {
			case name == "time":
			case name == "cpu":
				x := *v
				pkg = &x
			case strings.HasPrefix(name, "cpu"):
				cores = append(cores, *v)
			}
		}
		if pkg == nil && len(cores) > 0 {
			m := cores[0]
			for _, c := range cores {
				m = math.Max(m, c)
			}
			pkg = &m
		}
		if pkg != nil {
			return pkg, cores
		}
	}
	return nil, nil
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
