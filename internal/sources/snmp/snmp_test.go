// SPDX-License-Identifier: MIT

package snmp

import (
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func TestParseCustom(t *testing.T) {
	c, err := ParseCustom("# comment\nChassis|.1.3.6.1.4.1.9.6.1.101.83.1.1.1.0|C|1|chassis\nLoad|1.3.6.1.4.1.2021.10.1.5.1|%|0.01")
	if err != nil || len(c) != 2 || c[0].OID != "1.3.6.1.4.1.9.6.1.101.83.1.1.1.0" || c[1].Scale != 0.01 {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := ParseCustom("bad|not.an.oid"); err == nil {
		t.Fatal("non-numeric OID accepted")
	}
}

// Fixture modelled on a 48-port managed switch with ENTITY-SENSOR-MIB.
func snap(in, out uint64) *Snapshot {
	return &Snapshot{
		Scalars: map[string]any{
			oidSysName:        []byte("procurve"),
			oidSysDescr:       []byte("HP J9772A 2530-48G-PoEP Switch, revision YA.16.10"),
			oidSysUpTime:      uint32(360000),
			"1.3.6.1.4.1.1.0": 412,
		},
		Tables: map[string]map[string]any{
			oidIfType:      {"1": 6, "2": 6, "3": 6, "49": 6, "100": 24}, // 24 = loopback, ignored
			oidIfOper:      {"1": 1, "2": 2, "3": 1, "49": 1, "100": 1},
			oidIfName:      {"1": []byte("1"), "2": []byte("2"), "3": []byte("3"), "49": []byte("49")},
			oidIfHighSpeed: {"49": uint64(1000)},
			oidIfHCIn:      {"1": uint64(0), "49": in},
			oidIfHCOut:     {"1": uint64(0), "49": out},
			oidEntSensType: {"5": 8, "6": 8},
			oidEntSensScl:  {"5": 9, "6": 9},
			oidEntSensPrec: {"5": 0, "6": 1},
			oidEntSensVal:  {"5": 37, "6": 412},
			oidEntSensOper: {"5": 1, "6": 1},
			oidEntPhysName: {"5": []byte("Chassis Temperature"), "6": []byte("Inlet Sensor")},
		},
	}
}

func TestBuild(t *testing.T) {
	cfg := Config{Host: "10.0.0.2", Uplink: "49"}
	t0 := time.Unix(1000, 0)
	_, prev := Build("s", cfg, nil, snap(0, 0), nil, t0)
	d, _ := Build("s", cfg, []Custom{{Label: "PSU temp", OID: "1.3.6.1.4.1.1.0", Unit: "C", Scale: 0.1, Role: model.RoleChassis}}, snap(125_000_000, 250_000_000), prev, t0.Add(10*time.Second))
	if d.Name != "procurve" || d.Kind != model.KindNetwork {
		t.Fatalf("%s %s", d.Name, d.Kind)
	}
	if d.Network.PortsTotal != 4 || d.Network.PortsUp != 3 {
		t.Errorf("ports %d/%d", d.Network.PortsUp, d.Network.PortsTotal)
	}
	if d.Network.InBps == nil || *d.Network.InBps != 100e6 || *d.Network.OutBps != 200e6 {
		t.Errorf("uplink rates wrong: %v %v", d.Network.InBps, d.Network.OutBps)
	}
	if d.Network.Uplink != "49 1 Gb/s" {
		t.Errorf("uplink = %q", d.Network.Uplink)
	}
	if len(d.Temps) != 3 {
		t.Fatalf("temps = %+v", d.Temps)
	}
	for _, s := range d.Temps {
		switch s.ID {
		case "snmp/ent/6":
			if *s.Value != 41.2 || s.Role != model.RoleInlet {
				t.Errorf("precision/role: %+v", s)
			}
		case "snmp/oid/1.3.6.1.4.1.1.0":
			if *s.Value != 41.2 {
				t.Errorf("custom scale: %v", *s.Value)
			}
		}
	}
	if d.UptimeS != 3600 {
		t.Errorf("uptime %v", d.UptimeS)
	}
}

func TestNoTemperatureWhenNotReported(t *testing.T) {
	s := snap(0, 0)
	delete(s.Tables, oidEntSensType)
	d, _ := Build("s", Config{Host: "h"}, nil, s, nil, time.Now())
	if len(d.Temps) != 0 {
		t.Fatalf("must not invent temperatures: %+v", d.Temps)
	}
}
