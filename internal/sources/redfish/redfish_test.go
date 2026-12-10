// SPDX-License-Identifier: MIT

package redfish

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/palermostest25/RackLume/internal/model"
)

// Minimal iLO-4-shaped Redfish tree.
var tree = map[string]string{
	"/redfish/v1/Systems":    `{"Members":[{"@odata.id":"/redfish/v1/Systems/1/"}]}`,
	"/redfish/v1/Systems/1/": `{"Id":"1","HostName":"dl360","Manufacturer":"HPE","Model":"ProLiant DL360 Gen9","SerialNumber":"CZJ0000","PowerState":"On","Status":{"Health":"OK","State":"Enabled"}}`,
	"/redfish/v1/Chassis":    `{"Members":[{"@odata.id":"/redfish/v1/Chassis/1/"}]}`,
	"/redfish/v1/Chassis/1/": `{"Id":"1","Thermal":{"@odata.id":"/redfish/v1/Chassis/1/Thermal/"},"Power":{"@odata.id":"/redfish/v1/Chassis/1/Power/"}}`,
	"/redfish/v1/Chassis/1/Thermal/": `{"Temperatures":[
	  {"MemberId":"0","Name":"01-Inlet Ambient","PhysicalContext":"Intake","ReadingCelsius":22,"UpperThresholdCritical":42,"UpperThresholdNonCritical":40,"Status":{"Health":"OK","State":"Enabled"}},
	  {"MemberId":"1","Name":"02-CPU 1","PhysicalContext":"CPU","ReadingCelsius":40,"UpperThresholdCritical":70,"Status":{"Health":"OK","State":"Enabled"}},
	  {"MemberId":"2","Name":"03-CPU 2","PhysicalContext":"CPU","ReadingCelsius":40,"UpperThresholdCritical":70,"Status":{"Health":"OK","State":"Enabled"}},
	  {"MemberId":"9","Name":"10-P/S 2","PhysicalContext":"PowerSupply","ReadingCelsius":0,"Status":{"State":"Absent"}}],
	  "Fans":[{"MemberId":"0","FanName":"Fan 1","Reading":23,"ReadingUnits":"Percent","Status":{"Health":"OK","State":"Enabled"}},
	          {"MemberId":"1","FanName":"Fan 2","Reading":23,"ReadingUnits":"Percent","Status":{"Health":"Critical","State":"Enabled"}}]}`,
	"/redfish/v1/Chassis/1/Power/": `{"PowerControl":[{"PowerConsumedWatts":143}],"PowerSupplies":[{"MemberId":"0","Name":"PSU 1","Status":{"Health":"OK","State":"Enabled"}}]}`,
}

func TestRedfishPoll(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("adapter must be read-only, got %s", r.Method)
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "monitor" || p != "pw" {
			w.WriteHeader(401)
			return
		}
		b, ok := tree[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(b))
	}))
	defer srv.Close()
	a, err := New("rf", Config{URL: srv.URL, Username: "monitor"}, "pw")
	if err != nil {
		t.Fatal(err)
	}
	a.hc = srv.Client()
	ds, err := a.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	d := ds[0]
	if d.Name != "dl360" || d.Kind != model.KindBMC {
		t.Errorf("device = %s %s", d.Name, d.Kind)
	}
	// Two CPU sensors with identical values must both remain (rule 4).
	cpus, inlet := 0, 0
	for _, s := range d.Temps {
		switch s.Role {
		case model.RoleCPU:
			cpus++
		case model.RoleInlet:
			inlet++
			if s.Crit == nil || *s.Crit != 42 || s.Warn == nil || *s.Warn != 40 {
				t.Errorf("device thresholds not used: %+v", s)
			}
		}
	}
	if cpus != 2 || inlet != 1 {
		t.Errorf("cpus=%d inlet=%d (absent PSU sensor must be skipped): %+v", cpus, inlet, d.Temps)
	}
	if d.SourceSeverity != model.StatusCritical {
		t.Errorf("critical fan must make device critical, got %s", d.SourceSeverity)
	}
	if len(d.Fans) != 2 || d.Fans[0].Unit != "%" {
		t.Errorf("fans = %+v", d.Fans)
	}
	if len(d.Power) != 1 || *d.Power[0].Value != 143 {
		t.Errorf("power = %+v", d.Power)
	}
}
