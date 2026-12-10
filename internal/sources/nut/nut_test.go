// SPDX-License-Identifier: MIT

package nut

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func TestSplitQuoted(t *testing.T) {
	got := splitQuoted(`VAR ups device.mfr "American \"Power\" Conv"`)
	want := []string{"VAR", "ups", "device.mfr", `American "Power" Conv`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if g := splitQuoted(`VAR ups device.mfr ""`); len(g) != 4 || g[3] != "" {
		t.Fatalf("empty quoted value lost: %q", g)
	}
}

func TestStates(t *testing.T) {
	now := time.Now()
	ol := Device("i", "h", "ups", map[string]string{"ups.status": "OL", "battery.charge": "100", "ups.load": "26"}, now)
	if ol.SourceSeverity != model.StatusOK || ol.UPS.OnBattery {
		t.Fatalf("online UPS: %+v", ol)
	}
	ob := Device("i", "h", "ups", map[string]string{"ups.status": "OB DISCHRG", "battery.charge": "60"}, now)
	if ob.SourceSeverity != model.StatusWarning || !ob.UPS.OnBattery {
		t.Fatalf("on battery: %+v", ob)
	}
	lb := Device("i", "h", "ups", map[string]string{"ups.status": "OB LB"}, now)
	if lb.SourceSeverity != model.StatusCritical {
		t.Fatalf("low battery must be critical")
	}
	none := Device("i", "h", "ups", map[string]string{}, now)
	if none.SourceSeverity != model.StatusUnknown || none.UPS.Charge != nil {
		t.Fatalf("missing data must be unknown, not zero: %+v", none.UPS)
	}
}

// Fake upsd speaking the real protocol, with variables captured from a real
// blazer_usb UPS (NUT 2.8.1).
func TestPollAgainstFakeUpsd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch strings.TrimSpace(l) {
			case "LIST UPS":
				c.Write([]byte("BEGIN LIST UPS\nUPS powershield \"Line interactive\"\nEND LIST UPS\n"))
			case "LIST VAR powershield":
				c.Write([]byte("BEGIN LIST VAR powershield\n" +
					"VAR powershield battery.charge \"100\"\n" +
					"VAR powershield device.mfr \"\"\n" +
					"VAR powershield ups.model \"LIHVX2K0\"\n" +
					"VAR powershield ups.load \"26\"\n" +
					"VAR powershield input.voltage \"236.3\"\n" +
					"VAR powershield ups.temperature \"31.7\"\n" +
					"VAR powershield ups.status \"OL\"\n" +
					"END LIST VAR powershield\n"))
			case "LOGOUT":
				c.Write([]byte("OK Goodbye\n"))
				return
			default:
				c.Write([]byte("ERR UNKNOWN-COMMAND\n"))
			}
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	var p int
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	a := &Adapter{id: "nut1", cfg: Config{Host: host, Port: p}}
	ds, err := a.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].Name != "powershield" || ds[0].UPS.StatusText != "Online" || *ds[0].UPS.Charge != 100 || len(ds[0].Temps) != 1 {
		t.Fatalf("unexpected: %+v", ds)
	}
}
