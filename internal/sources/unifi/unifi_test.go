// SPDX-License-Identifier: MIT

package unifi

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

const devJSON = `[
 {"mac":"aa:aa","model":"UDR","type":"udm","name":"Gateway","state":1,"version":"6.0","uptime":100,
  "system-stats":{"cpu":"37.5","mem":"82.7"},"temperatures":[{"name":"CPU","type":"cpu","value":58.6}],
  "wan1":{"up":true,"ip":"198.51.100.7","rx_bytes-r":1000,"tx_bytes-r":500},
  "port_table":[{"port_idx":2,"name":"Port 2","up":true,"speed":1000},{"port_idx":1,"name":"Port 1","up":false,"speed":10,"port_poe":true,"poe_power":"3.5"}]},
 {"mac":"bb:bb","model":"U7LR","type":"uap","state":0}
]`

func TestNormalize(t *testing.T) {
	var devs []Device
	if err := json.Unmarshal([]byte(devJSON), &devs); err != nil {
		t.Fatal(err)
	}
	lat := 3.0
	n := 44
	out := Normalize("i", "https://gw", []Health{{Subsystem: "wan", ISP: "Example ISP", NumSta: &n}, {Subsystem: "www", Status: "ok", Latency: &lat}}, devs, time.Unix(1000, 0))
	if len(out) != 2 {
		t.Fatalf("want 2 devices, got %d", len(out))
	}
	gw := out[0]
	if gw.Icon != "router" || gw.Network.WAN != "up" || *gw.Network.LatencyMs != 3 || *gw.Network.Clients != 44 || gw.Network.ISP != "Example ISP" {
		t.Fatalf("gateway wrong: %+v", gw.Network)
	}
	if *gw.Network.InBps != 8000 || gw.Network.PortsUp != 1 || gw.Network.Ports[0].N != 1 || *gw.Network.PoEW != 3.5 {
		t.Fatalf("ports/rates wrong: %+v", gw.Network)
	}
	if gw.CPU == nil || *gw.CPU != 37.5 || len(gw.Temps) != 1 || !gw.Temps[0].Valid {
		t.Fatalf("cpu/temps wrong")
	}
	ap := out[1]
	if ap.SourceStatus != model.StatusOffline || ap.Name != "AC LR" || len(ap.Reasons) == 0 {
		t.Fatalf("disconnected AP should be offline with a reason: %+v", ap)
	}
}
