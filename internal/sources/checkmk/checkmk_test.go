// SPDX-License-Identifier: MIT

package checkmk

import (
	"testing"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

func r(m map[string]any) row { return row{Extensions: m} }

func TestNormalize(t *testing.T) {
	hosts := []row{r(map[string]any{"name": "pve", "state": 0.0}), r(map[string]any{"name": "nas", "state": 1.0, "plugin_output": "CRIT - Host unreachable"})}
	svcs := []row{
		r(map[string]any{"host_name": "pve", "description": "CPU", "state": 0.0}),
		r(map[string]any{"host_name": "pve", "description": "Filesystem /", "state": 2.0, "state_type": 1.0, "plugin_output": "Used: 95% (!!)"}),
		r(map[string]any{"host_name": "pve", "description": "Memory", "state": 1.0, "state_type": 1.0, "acknowledged": 1.0}),
		r(map[string]any{"host_name": "nas", "description": "Disk", "state": 2.0, "state_type": 1.0}),
	}
	d := Normalize("i", "http://x/cmk", hosts, svcs, false, time.Now())
	if len(d.Checks) != 2 {
		t.Fatalf("want host-down + 1 unhandled service, got %+v", d.Checks)
	}
	if d.Checks[0].Status != model.StatusCritical || d.SourceSeverity != model.StatusCritical {
		t.Fatalf("severity wrong: %+v", d.Checks)
	}
	for _, c := range d.Checks {
		if c.Group == "nas" && c.Name == "Disk" {
			t.Fatal("services on a down host must be folded into the host row")
		}
		if c.Text == "Used: 95% (!!)" {
			t.Fatal("state markers should be stripped")
		}
	}
}
