// SPDX-License-Identifier: MIT

// Package snmp reads switch/router/firewall health over SNMP (v3 preferred,
// v2c on isolated management networks) using GET/WALK only. Standard MIBs
// are used where devices implement them (SNMPv2-MIB, IF-MIB, ENTITY-MIB,
// ENTITY-SENSOR-MIB); vendor-specific values are added via custom OIDs.
// Temperature is shown only where the device actually reports it.
package snmp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Config for one SNMP agent.
type Config struct {
	Host       string `json:"host"`
	Port       int    `json:"port,omitempty"`
	Version    string `json:"version"` // v3 | v2c
	Name       string `json:"name,omitempty"`
	Kind       string `json:"kind,omitempty"` // network (default), ups, environment, storage, other
	Username   string `json:"username,omitempty"`
	AuthProto  string `json:"authProto,omitempty"` // SHA, SHA256, SHA512, MD5
	PrivProto  string `json:"privProto,omitempty"` // AES, AES256, DES, none
	Uplink     string `json:"uplink,omitempty"`    // interface name to report as uplink
	CustomOIDs string `json:"customOids,omitempty"`
}

func init() {
	sources.Register(sources.Spec{
		Type:        "snmp",
		Label:       "SNMP device",
		Description: "Switches, routers, firewalls, NAS and PDUs via SNMP v3 (or v2c on a trusted management network). Read-only.",
		Interval:    60,
		Fields: []sources.Field{
			{Key: "host", Label: "Host", Kind: "text", Required: true, Placeholder: "switch.lan"},
			{Key: "port", Label: "Port", Kind: "number", Default: 161},
			{Key: "version", Label: "SNMP version", Kind: "select", Options: []string{"v3", "v2c"}, Default: "v3"},
			{Key: "name", Label: "Display name", Kind: "text"},
			{Key: "kind", Label: "Device type", Kind: "select", Options: []string{"network", "storage", "ups", "environment", "other"}, Default: "network"},
			{Key: "username", Label: "v3 username", Kind: "text"},
			{Key: "authProto", Label: "v3 auth protocol", Kind: "select", Options: []string{"SHA", "SHA256", "SHA512", "MD5"}, Default: "SHA"},
			{Key: "authPass", Label: "v3 auth password", Kind: "password", Secret: true},
			{Key: "privProto", Label: "v3 privacy protocol", Kind: "select", Options: []string{"AES", "AES256", "DES", "none"}, Default: "AES"},
			{Key: "privPass", Label: "v3 privacy password", Kind: "password", Secret: true},
			{Key: "community", Label: "v2c community", Kind: "password", Secret: true, Help: "Only on an isolated management network."},
			{Key: "uplink", Label: "Uplink interface name", Kind: "text", Placeholder: "e.g. 1/49 or GigabitEthernet1/0/48"},
			{Key: "customOids", Label: "Custom OIDs", Kind: "textarea", Placeholder: "Chassis temp|1.3.6.1.4.1.9.6.1.101.83.1.1.1.0|C|1|chassis",
				Help: "One per line: label|OID|unit|scale|role. Unit C makes it a temperature (role: chassis, inlet, exhaust, ambient, cpu). Use Test to preview values."},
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
				c.Port = 161
			}
			if c.Version == "" {
				c.Version = "v3"
			}
			customs, err := ParseCustom(c.CustomOIDs)
			if err != nil {
				return nil, err
			}
			return &Adapter{id: id, cfg: c, customs: customs, community: secret("community"), authPass: secret("authPass"), privPass: secret("privPass")}, nil
		},
	})
}

// Custom is one operator-mapped OID.
type Custom struct {
	Label string
	OID   string
	Unit  string
	Scale float64
	Role  model.SensorRole
}

// ParseCustom parses the custom OID text block.
func ParseCustom(s string) ([]Custom, error) {
	var out []Custom
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) < 2 {
			return nil, fmt.Errorf("custom OID line %d: want label|OID[|unit|scale|role]", i+1)
		}
		c := Custom{Label: strings.TrimSpace(f[0]), OID: strings.TrimPrefix(strings.TrimSpace(f[1]), "."), Scale: 1, Role: model.RoleChassis}
		if len(f) > 2 {
			c.Unit = strings.TrimSpace(f[2])
		}
		if len(f) > 3 && strings.TrimSpace(f[3]) != "" {
			v, err := strconv.ParseFloat(strings.TrimSpace(f[3]), 64)
			if err != nil {
				return nil, fmt.Errorf("custom OID line %d: bad scale", i+1)
			}
			c.Scale = v
		}
		if len(f) > 4 && strings.TrimSpace(f[4]) != "" {
			c.Role = model.SensorRole(strings.ToLower(strings.TrimSpace(f[4])))
		}
		for _, p := range strings.Split(c.OID, ".") {
			if _, err := strconv.Atoi(p); err != nil {
				return nil, fmt.Errorf("custom OID line %d: %q is not a numeric OID", i+1, c.OID)
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// Adapter polls one SNMP agent.
type Adapter struct {
	id        string
	cfg       Config
	customs   []Custom
	community string
	authPass  string
	privPass  string

	mu   sync.Mutex
	prev *counters
}

type counters struct {
	at       time.Time
	in, out  map[string]uint64
	errTotal uint64
}

func (a *Adapter) client() (*gosnmp.GoSNMP, error) {
	g := &gosnmp.GoSNMP{Target: a.cfg.Host, Port: uint16(a.cfg.Port), Timeout: 4 * time.Second, Retries: 1, MaxOids: 40, MaxRepetitions: 25}
	switch a.cfg.Version {
	case "v2c":
		if a.community == "" {
			return nil, errors.New("v2c requires a community")
		}
		g.Version = gosnmp.Version2c
		g.Community = a.community
	default:
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		usm := &gosnmp.UsmSecurityParameters{UserName: a.cfg.Username}
		level := gosnmp.NoAuthNoPriv
		if a.authPass != "" {
			level = gosnmp.AuthNoPriv
			usm.AuthenticationPassphrase = a.authPass
			switch strings.ToUpper(a.cfg.AuthProto) {
			case "MD5":
				usm.AuthenticationProtocol = gosnmp.MD5
			case "SHA256":
				usm.AuthenticationProtocol = gosnmp.SHA256
			case "SHA512":
				usm.AuthenticationProtocol = gosnmp.SHA512
			default:
				usm.AuthenticationProtocol = gosnmp.SHA
			}
			if a.privPass != "" && !strings.EqualFold(a.cfg.PrivProto, "none") {
				level = gosnmp.AuthPriv
				usm.PrivacyPassphrase = a.privPass
				switch strings.ToUpper(a.cfg.PrivProto) {
				case "DES":
					usm.PrivacyProtocol = gosnmp.DES
				case "AES256":
					usm.PrivacyProtocol = gosnmp.AES256
				default:
					usm.PrivacyProtocol = gosnmp.AES
				}
			}
		}
		g.MsgFlags = level
		g.SecurityParameters = usm
	}
	return g, nil
}

const (
	oidSysDescr    = "1.3.6.1.2.1.1.1.0"
	oidSysObjectID = "1.3.6.1.2.1.1.2.0"
	oidSysUpTime   = "1.3.6.1.2.1.1.3.0"
	oidSysName     = "1.3.6.1.2.1.1.5.0"
	oidIfDescr     = "1.3.6.1.2.1.2.2.1.2"
	oidIfType      = "1.3.6.1.2.1.2.2.1.3"
	oidIfOper      = "1.3.6.1.2.1.2.2.1.8"
	oidIfInErr     = "1.3.6.1.2.1.2.2.1.14"
	oidIfOutErr    = "1.3.6.1.2.1.2.2.1.20"
	oidIfName      = "1.3.6.1.2.1.31.1.1.1.1"
	oidIfHCIn      = "1.3.6.1.2.1.31.1.1.1.6"
	oidIfHCOut     = "1.3.6.1.2.1.31.1.1.1.10"
	oidIfHighSpeed = "1.3.6.1.2.1.31.1.1.1.15"
	oidEntSensType = "1.3.6.1.2.1.99.1.1.1.1"
	oidEntSensScl  = "1.3.6.1.2.1.99.1.1.1.2"
	oidEntSensPrec = "1.3.6.1.2.1.99.1.1.1.3"
	oidEntSensVal  = "1.3.6.1.2.1.99.1.1.1.4"
	oidEntSensOper = "1.3.6.1.2.1.99.1.1.1.5"
	oidEntPhysName = "1.3.6.1.2.1.47.1.1.1.1.7"
)

// Snapshot is the raw data gathered in one poll (exported for tests).
type Snapshot struct {
	Scalars map[string]any            // oid -> value
	Tables  map[string]map[string]any // column oid -> index -> value
}

func (a *Adapter) collect(ctx context.Context) (*Snapshot, error) {
	g, err := a.client()
	if err != nil {
		return nil, err
	}
	g.Context = ctx
	if err := g.Connect(); err != nil {
		return nil, err
	}
	defer g.Conn.Close()
	snap := &Snapshot{Scalars: map[string]any{}, Tables: map[string]map[string]any{}}
	oids := []string{oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysName}
	for _, c := range a.customs {
		oids = append(oids, c.OID)
	}
	for i := 0; i < len(oids); i += 20 {
		j := i + 20
		if j > len(oids) {
			j = len(oids)
		}
		res, err := g.Get(oids[i:j])
		if err != nil {
			return nil, err
		}
		for _, v := range res.Variables {
			if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.Null {
				continue
			}
			snap.Scalars[strings.TrimPrefix(v.Name, ".")] = v.Value
		}
	}
	if len(snap.Scalars) == 0 {
		return nil, errors.New("no SNMP response values (check credentials/ACL)")
	}
	for _, col := range []string{oidIfDescr, oidIfType, oidIfOper, oidIfInErr, oidIfOutErr, oidIfName, oidIfHCIn, oidIfHCOut, oidIfHighSpeed, oidEntSensType, oidEntSensScl, oidEntSensPrec, oidEntSensVal, oidEntSensOper} {
		m := map[string]any{}
		err := g.BulkWalk(col, func(p gosnmp.SnmpPDU) error {
			idx := strings.TrimPrefix(strings.TrimPrefix(p.Name, "."), col+".")
			m[idx] = p.Value
			return nil
		})
		if err == nil && len(m) > 0 {
			snap.Tables[col] = m
		}
	}
	// Names only for entities that are sensors.
	if sens := snap.Tables[oidEntSensType]; len(sens) > 0 {
		names := map[string]any{}
		var list []string
		for idx := range sens {
			list = append(list, oidEntPhysName+"."+idx)
		}
		for i := 0; i < len(list); i += 20 {
			j := i + 20
			if j > len(list) {
				j = len(list)
			}
			if res, err := g.Get(list[i:j]); err == nil {
				for _, v := range res.Variables {
					names[strings.TrimPrefix(strings.TrimPrefix(v.Name, "."), oidEntPhysName+".")] = v.Value
				}
			}
		}
		snap.Tables[oidEntPhysName] = names
	}
	return snap, nil
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	snap, err := a.collect(ctx)
	if err != nil {
		return nil, err
	}
	now := sources.Now()
	a.mu.Lock()
	d, cur := Build(a.id, a.cfg, a.customs, snap, a.prev, now)
	a.prev = cur
	a.mu.Unlock()
	return []model.Device{d}, nil
}

func str(v any) string {
	switch x := v.(type) {
	case []byte:
		return strings.TrimSpace(string(x))
	case string:
		return strings.TrimSpace(x)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func toF(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float64:
		return x, true
	case []byte:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(x)), 64)
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// Build converts a snapshot into a device (pure; tested). prev enables rate
// calculation; the returned counters become the next prev.
func Build(integration string, cfg Config, customs []Custom, s *Snapshot, prev *counters, now time.Time) (model.Device, *counters) {
	name := cfg.Name
	if name == "" {
		name = firstNonEmpty(str(s.Scalars[oidSysName]), cfg.Host)
	}
	kind := model.Kind(cfg.Kind)
	if kind == "" {
		kind = model.KindNetwork
	}
	descr := str(s.Scalars[oidSysDescr])
	d := model.Device{
		ID:               fmt.Sprintf("snmp:%s:%s", integration, cfg.Host),
		Name:             name,
		Kind:             kind,
		Icon:             string(kind),
		Subtitle:         shortDescr(descr),
		SourceStatus:     model.StatusOK,
		SourceSeverity:   model.StatusOK,
		LastSeen:         now,
		ExpectedInterval: 60,
		Sources:          []model.SourceRef{{Integration: integration, Type: "snmp", Detail: cfg.Host, LastSeen: now}},
		Hostnames:        []string{str(s.Scalars[oidSysName])},
	}
	if up, ok := toF(s.Scalars[oidSysUpTime]); ok {
		d.UptimeS = up / 100 // TimeTicks are 1/100 s
	}
	d.Facts = append(d.Facts, model.Fact{Label: "Description", Value: descr}, model.Fact{Label: "sysObjectID", Value: str(s.Scalars[oidSysObjectID])}, model.Fact{Label: "Address", Value: cfg.Host})

	// Interfaces: count physical Ethernet ports only.
	cur := &counters{at: now, in: map[string]uint64{}, out: map[string]uint64{}}
	types := s.Tables[oidIfType]
	if len(types) > 0 {
		n := &model.Network{}
		var errs uint64
		var uplinkIdx string
		for idx, tv := range types {
			t, _ := toF(tv)
			if t != 6 && t != 117 && t != 62 && t != 69 { // ethernetCsmacd, gigabitEthernet, fastEther, fastEtherFX
				continue
			}
			n.PortsTotal++
			if o, _ := toF(s.Tables[oidIfOper][idx]); o == 1 {
				n.PortsUp++
			}
			if v, ok := toU(s.Tables[oidIfHCIn][idx]); ok {
				cur.in[idx] = v
			}
			if v, ok := toU(s.Tables[oidIfHCOut][idx]); ok {
				cur.out[idx] = v
			}
			if v, ok := toU(s.Tables[oidIfInErr][idx]); ok {
				errs += v
			}
			if v, ok := toU(s.Tables[oidIfOutErr][idx]); ok {
				errs += v
			}
			nm := firstNonEmpty(str(s.Tables[oidIfName][idx]), str(s.Tables[oidIfDescr][idx]))
			if cfg.Uplink != "" && strings.EqualFold(nm, cfg.Uplink) {
				uplinkIdx = idx
			}
		}
		cur.errTotal = errs
		if prev != nil && now.Sub(prev.at) > time.Second {
			dt := now.Sub(prev.at).Seconds()
			var in, out float64
			sel := func(idx string) bool { return uplinkIdx == "" || idx == uplinkIdx }
			okIn, okOut := false, false
			for idx, v := range cur.in {
				if p, ok := prev.in[idx]; ok && v >= p && sel(idx) {
					in += float64(v-p) * 8 / dt
					okIn = true
				}
			}
			for idx, v := range cur.out {
				if p, ok := prev.out[idx]; ok && v >= p && sel(idx) {
					out += float64(v-p) * 8 / dt
					okOut = true
				}
			}
			if okIn {
				n.InBps = &in
			}
			if okOut {
				n.OutBps = &out
			}
			if errs >= prev.errTotal {
				e := float64(errs - prev.errTotal)
				n.Errors = &e
				if e > 0 {
					d.Reasons = append(d.Reasons, model.Reason{Code: "if_errors", Severity: model.SevInfo, Text: fmt.Sprintf("%.0f interface errors since last poll", e)})
				}
			}
		}
		if uplinkIdx != "" {
			sp, _ := toF(s.Tables[oidIfHighSpeed][uplinkIdx])
			o, _ := toF(s.Tables[oidIfOper][uplinkIdx])
			n.Uplink = fmt.Sprintf("%s %s", cfg.Uplink, speed(sp))
			if o != 1 {
				n.Uplink = cfg.Uplink + " down"
				d.SourceSeverity = model.StatusCritical
				d.Reasons = append(d.Reasons, model.Reason{Code: "uplink_down", Severity: model.SevCritical, Text: "Uplink " + cfg.Uplink + " is down"})
			}
		}
		d.Network = n
	}

	// ENTITY-SENSOR-MIB temperatures (type 8 = celsius) and fans (10 = rpm).
	for idx, tv := range s.Tables[oidEntSensType] {
		t, _ := toF(tv)
		if t != 8 && t != 10 {
			continue
		}
		raw, ok := toF(s.Tables[oidEntSensVal][idx])
		if !ok {
			continue
		}
		scale, _ := toF(s.Tables[oidEntSensScl][idx])
		prec, _ := toF(s.Tables[oidEntSensPrec][idx])
		val := raw * math.Pow(10, (scale-9)*3) / math.Pow(10, prec)
		oper, _ := toF(s.Tables[oidEntSensOper][idx])
		label := firstNonEmpty(str(s.Tables[oidEntPhysName][idx]), "Sensor "+idx)
		if t == 10 {
			d.Fans = append(d.Fans, model.Sensor{ID: "snmp/ent/" + idx, Label: label, Role: model.RoleChassis, Value: &val, Unit: "RPM", Source: "snmp", Valid: oper == 1})
			continue
		}
		role := model.RoleChassis
		ll := strings.ToLower(label)
		switch {
		case strings.Contains(ll, "inlet") || strings.Contains(ll, "intake"):
			role = model.RoleInlet
		case strings.Contains(ll, "exhaust") || strings.Contains(ll, "outlet"):
			role = model.RoleExhaust
		case strings.Contains(ll, "cpu"):
			role = model.RoleCPU
		}
		d.Temps = append(d.Temps, model.Sensor{ID: "snmp/ent/" + idx, Label: label, Role: role, Value: &val, Unit: "C", Source: "snmp", Valid: oper == 1 && thermal.Valid(role, &val), Group: label})
	}

	// Operator-mapped OIDs.
	for _, c := range customs {
		raw, ok := toF(s.Scalars[c.OID])
		var vp *float64
		if ok {
			v := raw * c.Scale
			vp = &v
		}
		id := "snmp/oid/" + c.OID
		switch strings.ToUpper(c.Unit) {
		case "C":
			d.Temps = append(d.Temps, model.Sensor{ID: id, Label: c.Label, Role: c.Role, Value: vp, Unit: "C", Source: "snmp", Valid: thermal.Valid(c.Role, vp), Group: c.Label})
		case "RPM":
			d.Fans = append(d.Fans, model.Sensor{ID: id, Label: c.Label, Role: model.RoleChassis, Value: vp, Unit: "RPM", Source: "snmp", Valid: vp != nil})
		case "W":
			d.Power = append(d.Power, model.Sensor{ID: id, Label: c.Label, Role: model.RoleOther, Value: vp, Unit: "W", Source: "snmp", Valid: vp != nil})
		default:
			d.Other = append(d.Other, model.Sensor{ID: id, Label: c.Label, Role: c.Role, Value: vp, Unit: c.Unit, Source: "snmp", Valid: vp != nil})
		}
	}
	return d, cur
}

func toU(v any) (uint64, bool) {
	switch x := v.(type) {
	case uint64:
		return x, true
	case uint32:
		return uint64(x), true
	case uint:
		return uint64(x), true
	case int:
		if x >= 0 {
			return uint64(x), true
		}
	case int64:
		if x >= 0 {
			return uint64(x), true
		}
	}
	return 0, false
}

func speed(mbps float64) string {
	switch {
	case mbps >= 1000:
		return fmt.Sprintf("%.0f Gb/s", mbps/1000)
	case mbps > 0:
		return fmt.Sprintf("%.0f Mb/s", mbps)
	}
	return ""
}

func shortDescr(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	if i := strings.IndexAny(s, ",\n"); i > 0 {
		s = s[:i]
	}
	if len(s) > 48 {
		s = s[:48] + "…"
	}
	return strings.TrimSpace(s)
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}
