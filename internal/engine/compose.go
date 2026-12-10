// SPDX-License-Identifier: MIT

package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// Compose applies overrides, merges and health rules. Pure; tested.
func Compose(in []model.Device, st *store.State, now time.Time) (visible, hidden, merged []model.Device) {
	byID := map[string]int{}
	devs := make([]model.Device, len(in))
	copy(devs, in)
	for i := range devs {
		byID[devs[i].ID] = i
		for _, a := range devs[i].Aliases {
			if _, ok := byID[a]; !ok {
				byID[a] = i
			}
		}
	}
	ov := func(d *model.Device) *store.DeviceOverride {
		if o := st.Overrides[d.ID]; o != nil {
			return o
		}
		for _, a := range d.Aliases {
			if o := st.Overrides[a]; o != nil {
				return o
			}
		}
		return nil
	}

	// 1. Per-device freshness before merging so a stale BMC can't hide
	// behind a fresh host agent.
	for i := range devs {
		freshness(&devs[i], st, now)
	}

	// 2. Operator-confirmed merges.
	consumed := map[int]bool{}
	for i := range devs {
		o := ov(&devs[i])
		if o == nil || o.MergeInto == "" {
			continue
		}
		j, ok := byID[o.MergeInto]
		if !ok || j == i || consumed[j] {
			continue
		}
		mergeInto(&devs[j], devs[i])
		consumed[i] = true
	}

	// 3. Overrides, thresholds, final status.
	for i := range devs {
		d := &devs[i]
		o := ov(d)
		applyOverride(d, o)
		evaluate(d, o)
		if consumed[i] {
			merged = append(merged, *d)
			continue
		}
		if o != nil && o.Hidden {
			hidden = append(hidden, *d)
			continue
		}
		visible = append(visible, *d)
	}
	sort.SliceStable(visible, func(a, b int) bool {
		ka, kb := kindOrder(visible[a].Kind), kindOrder(visible[b].Kind)
		if ka != kb {
			return ka < kb
		}
		return strings.ToLower(visible[a].Name) < strings.ToLower(visible[b].Name)
	})
	return visible, hidden, merged
}

func kindOrder(k model.Kind) int {
	switch k {
	case model.KindServer:
		return 0
	case model.KindBMC:
		return 1
	case model.KindStorage:
		return 2
	case model.KindNetwork:
		return 3
	case model.KindUPS:
		return 4
	case model.KindEnvironment:
		return 5
	}
	return 6
}

// freshness decides stale/offline from data age. Missing data is never
// shown as healthy.
func freshness(d *model.Device, st *store.State, now time.Time) {
	interval := d.ExpectedInterval
	if interval <= 0 {
		interval = 30
	}
	staleAfter := time.Duration(st.Settings.StaleAfterSec) * time.Second
	if staleAfter <= 0 {
		staleAfter = time.Duration(interval*3) * time.Second
		if staleAfter < 60*time.Second {
			staleAfter = 60 * time.Second
		}
	}
	offlineAfter := time.Duration(st.Settings.OfflineAfterSec) * time.Second
	if offlineAfter < staleAfter {
		offlineAfter = staleAfter * 2
	}
	age := now.Sub(d.LastSeen)
	switch {
	case d.LastSeen.IsZero():
		d.Status = model.StatusUnknown
		d.Reasons = append(d.Reasons, model.Reason{Code: "no_data", Severity: model.SevWarning, Text: "No data received yet"})
	case d.SourceStatus == model.StatusOffline || d.SourceSeverity == model.StatusOffline:
		d.Status = model.StatusOffline
	case age > offlineAfter:
		d.Status = model.StatusOffline
		d.Reasons = append(d.Reasons, model.Reason{Code: "no_data", Severity: model.SevCritical, Text: "No data for " + human(age)})
	case age > staleAfter || d.SourceSeverity == model.StatusStale:
		d.Status = model.StatusStale
		d.Reasons = append(d.Reasons, model.Reason{Code: "stale", Severity: model.SevWarning, Text: "Last update " + human(age) + " ago"})
	default:
		d.Status = "" // decided by evaluate
	}
}

func human(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func mergeInto(t *model.Device, s model.Device) {
	pre := func(xs []model.Sensor) []model.Sensor {
		out := make([]model.Sensor, len(xs))
		for i, x := range xs {
			x.ID = s.ID + "#" + x.ID
			out[i] = x
		}
		return out
	}
	t.Temps = append(t.Temps, pre(s.Temps)...)
	t.Fans = append(t.Fans, pre(s.Fans)...)
	t.Power = append(t.Power, pre(s.Power)...)
	t.Other = append(t.Other, pre(s.Other)...)
	t.Sources = append(t.Sources, s.Sources...)
	t.Aliases = append(t.Aliases, s.ID)
	if t.CPU == nil {
		t.CPU = s.CPU
	}
	if t.Memory == nil {
		t.Memory = s.Memory
	}
	if t.UPS == nil {
		t.UPS = s.UPS
	}
	if t.Network == nil {
		t.Network = s.Network
	}
	t.GPUs = append(t.GPUs, s.GPUs...)
	t.Volumes = append(t.Volumes, s.Volumes...)
	t.Disks = append(t.Disks, s.Disks...)
	for _, f := range s.Facts {
		t.Facts = append(t.Facts, model.Fact{Label: s.Name + " · " + f.Label, Value: f.Value})
	}
	srcName := s.Name
	if len(s.Sources) > 0 {
		srcName = strings.ToUpper(s.Sources[0].Type)
	}
	for _, r := range s.Reasons {
		r.Text = srcName + ": " + r.Text
		t.Reasons = append(t.Reasons, r)
	}
	switch s.Status {
	case model.StatusStale, model.StatusOffline, model.StatusUnknown:
		// The merged source's own staleness is already a reason; it must not
		// mark the whole machine offline when its primary source is live.
		t.Reasons = append(t.Reasons, model.Reason{Code: "merged_source_" + string(s.Status), Severity: model.SevWarning, Text: srcName + " data is " + string(s.Status)})
		t.SourceSeverity = model.Worst(t.SourceSeverity, model.StatusWarning)
	default:
		t.SourceSeverity = model.Worst(t.SourceSeverity, s.SourceSeverity)
	}
}

func applyOverride(d *model.Device, o *store.DeviceOverride) {
	if o == nil {
		return
	}
	if o.Name != "" {
		d.Name = o.Name
	}
	if o.Icon != "" {
		d.Icon = o.Icon
	}
	if o.Kind != "" {
		d.Kind = model.Kind(o.Kind)
	}
	if o.Location != "" {
		d.Location = o.Location
	}
	if len(o.HiddenVolumes) > 0 {
		var keep []model.Volume
		for _, v := range d.Volumes {
			skip := false
			for _, h := range o.HiddenVolumes {
				if v.ID == h {
					skip = true
				}
			}
			if !skip {
				keep = append(keep, v)
			}
		}
		d.Volumes = keep
	}
	for _, set := range []*[]model.Sensor{&d.Temps, &d.Fans, &d.Power, &d.Other} {
		for i := range *set {
			s := &(*set)[i]
			so := o.Sensors[s.ID]
			if so == nil {
				continue
			}
			if so.Label != "" {
				s.Label = so.Label
			}
			s.Hidden = so.Hidden
			if so.Warn != nil {
				s.Warn = so.Warn
			}
			if so.Crit != nil {
				s.Crit = so.Crit
			}
		}
	}
}

func fmtT(v float64) string {
	return fmt.Sprintf("%.0f °C", math.Round(v))
}

// evaluate applies thresholds, chooses the primary sensor and decides the
// final status.
func evaluate(d *model.Device, o *store.DeviceOverride) {
	sev := d.SourceSeverity
	if sev == "" || sev == model.StatusStale || sev == model.StatusOffline {
		sev = model.StatusOK
	}
	diskType := map[string]string{}
	for _, dk := range d.Disks {
		diskType[dk.Device] = dk.Type
	}
	for i := range d.Temps {
		s := &d.Temps[i]
		if s.Warn == nil && s.Crit == nil {
			dt := ""
			if s.Role == model.RoleDisk {
				dt = diskType[strings.TrimPrefix(s.Group, "Disk ")]
				if strings.HasPrefix(s.Group, "NVMe") {
					dt = "nvme"
				}
			}
			s.Warn, s.Crit = thermal.Defaults(s.Role, dt)
		}
		s.Status = model.StatusOK
		if !s.Valid || s.Value == nil {
			s.Status = model.StatusUnknown
			continue
		}
		v := *s.Value
		switch {
		case s.Crit != nil && v >= *s.Crit:
			s.Status = model.StatusCritical
		case s.Warn != nil && v >= *s.Warn:
			s.Status = model.StatusWarning
		}
		if s.Hidden || s.Status == model.StatusOK {
			continue
		}
		sev = model.Worst(sev, s.Status)
		lim := s.Warn
		svr := model.SevWarning
		if s.Status == model.StatusCritical {
			lim, svr = s.Crit, model.SevCritical
		}
		d.Reasons = append(d.Reasons, model.Reason{Code: "temp_" + string(s.Role), Severity: svr, Text: fmt.Sprintf("%s %s (limit %s)", s.Label, fmtT(v), fmtT(*lim))})
	}
	for i := range d.Volumes {
		v := &d.Volumes[i]
		if v.Usage != nil && v.Usage.Percent != nil {
			p := *v.Usage.Percent
			switch {
			case p >= 97:
				v.Status = model.Worst(v.Status, model.StatusCritical)
			case p >= 90:
				v.Status = model.Worst(v.Status, model.StatusWarning)
			}
			if p >= 90 {
				d.Reasons = append(d.Reasons, model.Reason{Code: "storage_full", Severity: sevFor(v.Status), Text: fmt.Sprintf("%s is %.0f%% full", v.Name, p)})
			}
		}
		if v.Status == model.StatusWarning || v.Status == model.StatusCritical {
			sev = model.Worst(sev, v.Status)
		}
	}
	for _, g := range d.Other {
		if g.Role == "humidity" && g.Valid && g.Value != nil && (*g.Value >= 70 || *g.Value <= 15) && !g.Hidden {
			sev = model.Worst(sev, model.StatusWarning)
			d.Reasons = append(d.Reasons, model.Reason{Code: "humidity", Severity: model.SevWarning, Text: fmt.Sprintf("%s %.0f%%", g.Label, *g.Value)})
		}
	}
	d.Primary = choosePrimary(d, o)
	if d.Status == "" {
		d.Status = sev
	}
	d.Reasons = dedupeReasons(d.Reasons)
	sort.SliceStable(d.Reasons, func(i, j int) bool { return sevRank(d.Reasons[i].Severity) > sevRank(d.Reasons[j].Severity) })
}

func sevFor(s model.Status) model.Severity {
	if s == model.StatusCritical {
		return model.SevCritical
	}
	return model.SevWarning
}

func sevRank(s model.Severity) int {
	switch s {
	case model.SevCritical:
		return 3
	case model.SevWarning:
		return 2
	}
	return 1
}

func dedupeReasons(in []model.Reason) []model.Reason {
	seen := map[string]bool{}
	var out []model.Reason
	for _, r := range in {
		k := r.Code + "|" + r.Text
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

// choosePrimary picks the card's headline temperature: operator choice, else
// the hottest valid CPU package/socket, else GPU, then ambient/inlet.
func choosePrimary(d *model.Device, o *store.DeviceOverride) string {
	if o != nil && o.PrimarySensor != "" {
		for _, s := range d.Temps {
			if s.ID == o.PrimarySensor {
				return s.ID
			}
		}
	}
	order := []model.SensorRole{model.RoleCPU, model.RoleGPU, model.RoleAmbient, model.RoleInlet, model.RoleChassis, model.RoleUPS, model.RoleExhaust, model.RoleBoard, model.RoleDisk}
	for _, role := range order {
		best := -1
		for i, s := range d.Temps {
			if s.Role != role || s.Hidden || !s.Valid || s.Value == nil {
				continue
			}
			if best < 0 || *s.Value > *d.Temps[best].Value {
				best = i
			}
		}
		if best >= 0 {
			return d.Temps[best].ID
		}
	}
	return ""
}
