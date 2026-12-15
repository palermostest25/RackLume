// SPDX-License-Identifier: MIT

package pulse

import (
	"strings"
	"testing"

	"github.com/palermostest25/RackLume/internal/model"
)

func f64(v float64) *float64 { return &v }
func i(v int) *int           { return &v }

func TestDockerStatusMapping(t *testing.T) {
	cases := []struct {
		name       string
		status     string
		dk         dockerData
		wantStatus string
		wantDetail string
	}{
		{"healthy", "running", dockerData{ContainerState: "running", Health: "healthy", UptimeSeconds: f64(9000)}, "running", ""},
		{"restarting", "running", dockerData{ContainerState: "restarting", RestartCount: 12}, "unhealthy", "restarting (12×)"},
		{"crash loop", "running", dockerData{ContainerState: "running", RestartCount: 33717, UptimeSeconds: f64(20)}, "unhealthy", "restarting (33717×)"},
		{"many restarts long ago", "running", dockerData{ContainerState: "running", RestartCount: 9, UptimeSeconds: f64(86400)}, "running", ""},
		{"failing health check", "running", dockerData{ContainerState: "running", Health: "unhealthy", UptimeSeconds: f64(600)}, "unhealthy", "health check failing"},
		{"oom", "stopped", dockerData{ContainerState: "exited", OOMKilled: true, ExitCode: i(137)}, "stopped", "killed: out of memory"},
		{"exit code", "stopped", dockerData{ContainerState: "exited", ExitCode: i(1)}, "stopped", "exited with code 1"},
		{"clean exit", "stopped", dockerData{ContainerState: "exited", ExitCode: i(0)}, "stopped", ""},
		{"paused", "paused", dockerData{ContainerState: "paused"}, "paused", ""},
	}
	for _, c := range cases {
		dk := c.dk
		g := guestOf(resource{ID: "c1", Name: c.name, Type: "app-container", Status: c.status, Sources: []string{"docker"}, Docker: &dk})
		if g.Status != c.wantStatus || g.Detail != c.wantDetail {
			t.Errorf("%s: got %q/%q, want %q/%q", c.name, g.Status, g.Detail, c.wantStatus, c.wantDetail)
		}
		if g.Type != "docker" {
			t.Errorf("%s: type %q", c.name, g.Type)
		}
	}
}

func TestContainerReasonsWarnOnlyForUnhealthy(t *testing.T) {
	d := model.Device{GuestList: []model.Guest{
		{Name: "a", Type: "docker", Status: "unhealthy"},
		{Name: "b", Type: "docker", Status: "stopped"},
		{Name: "c", Type: "docker", Status: "running"},
	}}
	containerReasons(&d)
	if len(d.Reasons) != 1 || d.Reasons[0].Severity != model.SevWarning || !strings.Contains(d.Reasons[0].Text, "a") {
		t.Fatalf("reasons = %+v", d.Reasons)
	}
	clean := model.Device{GuestList: []model.Guest{{Name: "b", Type: "docker", Status: "stopped"}}}
	containerReasons(&clean)
	if len(clean.Reasons) != 0 {
		t.Fatalf("stopped containers alone must not warn: %+v", clean.Reasons)
	}
}

func TestMarkVirtualHosts(t *testing.T) {
	cpu := model.Sensor{ID: "cpu", Role: model.RoleCPU, Valid: true}
	out := []model.Device{
		{Name: "proxmox", Guests: &model.GuestCount{Total: 3}, Temps: []model.Sensor{cpu}, Primary: "cpu"},
		// An agent inside an LXC: reports the host's CPU sensors and disks.
		{Name: "Arcane", Temps: []model.Sensor{cpu}, Primary: "cpu", Disks: []model.Disk{{ID: "sda"}}, Apps: &model.GuestCount{Total: 10}},
		// Matched by IP only.
		{Name: "media", IPs: []string{"192.168.1.40"}, Temps: []model.Sensor{cpu}, Primary: "cpu"},
		// A physical box with no matching guest is left alone.
		{Name: "truenas", Temps: []model.Sensor{cpu}, Primary: "cpu"},
	}
	var ct, vm resource
	ct.Type, ct.Name, ct.ParentID = "system-container", "arcane", "node1"
	vm.Type, vm.Name, vm.ParentID = "vm", "mediavm", "node1"
	vm.Identity.IPAddresses = []string{"192.168.1.40", "fe80::1"}
	markVirtualHosts(out, []resource{ct, vm}, map[string]int{"node1": 0})

	if a := out[1]; len(a.Temps) != 0 || a.Primary != "" || a.Disks != nil || a.Icon != "container" || !strings.Contains(a.Subtitle, "LXC container on proxmox") {
		t.Errorf("Arcane not marked as LXC: %+v", a)
	}
	if m := out[2]; m.Primary != "" || m.Icon != "vm" || !strings.Contains(m.Subtitle, "VM on proxmox") {
		t.Errorf("media not marked as VM: %+v", m)
	}
	if p := out[0]; p.Primary != "cpu" || p.Subtitle != "" {
		t.Errorf("hypervisor changed: %+v", p)
	}
	if n := out[3]; n.Primary != "cpu" || n.Subtitle != "" {
		t.Errorf("physical host changed: %+v", n)
	}
}

func TestSourceIntervalCoversSlowPollers(t *testing.T) {
	if got := sourceInterval("agent", 15); got != 15 {
		t.Errorf("agent: %d", got)
	}
	if got := sourceInterval("truenas", 0); got != 60 {
		t.Errorf("truenas: %d", got)
	}
	if got := sourceInterval("docker", 0); got != 30 {
		t.Errorf("default: %d", got)
	}
}
