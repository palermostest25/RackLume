// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

// Point is one history sample used for detail sparklines. Long-term history
// for Pulse-sourced hosts lives in Pulse; this short window (two hours) covers
// every source uniformly. It is saved to the data directory now and then so
// that restarts and image upgrades do not blank the wall's charts.
type Point struct {
	T       int64    `json:"t"`
	Temp    *float64 `json:"temp,omitempty"`
	CPU     *float64 `json:"cpu,omitempty"`
	Mem     *float64 `json:"mem,omitempty"`
	PowerW  *float64 `json:"powerW,omitempty"`
	NetBps  *float64 `json:"netBps,omitempty"`
	Latency *float64 `json:"latencyMs,omitempty"`
	Load    *float64 `json:"load,omitempty"` // UPS load %
	Ambient *float64 `json:"ambient,omitempty"`
	Disk    *float64 `json:"disk,omitempty"` // hottest drive
}

// History is a per-device ring buffer.
type History struct {
	mu   sync.Mutex
	size int
	step time.Duration
	data map[string][]Point
	last map[string]time.Time
}

// NewHistory creates a history keeping size points at step resolution.
func NewHistory(size int, step time.Duration) *History {
	return &History{size: size, step: step, data: map[string][]Point{}, last: map[string]time.Time{}}
}

// Add samples a device if a step has elapsed.
func (h *History) Add(d model.Device, now time.Time) {
	if d.Status == model.StatusStale || d.Status == model.StatusOffline {
		return // never record old data as new samples
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if now.Sub(h.last[d.ID]) < h.step {
		return
	}
	h.last[d.ID] = now
	p := Point{T: now.Unix(), CPU: d.CPU}
	if d.Memory != nil {
		p.Mem = d.Memory.Percent
	}
	for _, s := range d.Temps {
		if s.ID == d.Primary && s.Valid {
			p.Temp = s.Value
		}
		if (s.Role == model.RoleAmbient || s.Role == model.RoleInlet) && s.Valid && p.Ambient == nil {
			p.Ambient = s.Value
		}
	}
	for _, dk := range d.Disks {
		if dk.Temperature != nil && *dk.Temperature > 0 && (p.Disk == nil || *dk.Temperature > *p.Disk) {
			v := *dk.Temperature
			p.Disk = &v
		}
	}
	var pw float64
	for _, s := range d.Power {
		if s.Valid && s.Value != nil && s.Unit == "W" && !strings.Contains(s.Label, "CPU") && !strings.Contains(s.Label, "Memory") {
			pw += *s.Value
			p.PowerW = &pw
		}
	}
	if n := d.Network; n != nil {
		if n.InBps != nil || n.OutBps != nil {
			v := deref(n.InBps) + deref(n.OutBps)
			p.NetBps = &v
		}
		p.Latency = n.LatencyMs
	}
	if d.UPS != nil {
		p.Load = d.UPS.LoadPercent
	}
	pts := append(h.data[d.ID], p)
	if len(pts) > h.size {
		pts = pts[len(pts)-h.size:]
	}
	h.data[d.ID] = pts
}

// Configure adjusts the history ring buffer size and step live.
func (h *History) Configure(size int, step time.Duration) {
	if size < 60 {
		size = 60
	}
	if step < 10*time.Second {
		step = 10 * time.Second
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.size = size
	h.step = step
	cutoff := time.Now().Add(-time.Duration(size) * step).Unix()
	for id, pts := range h.data {
		keep := pts[:0]
		for _, p := range pts {
			if p.T >= cutoff {
				keep = append(keep, p)
			}
		}
		if len(keep) > size {
			keep = keep[len(keep)-size:]
		}
		if len(keep) == 0 {
			delete(h.data, id)
		} else {
			h.data[id] = append([]Point(nil), keep...)
		}
	}
}

// GetSince returns points for a device recorded at or after sinceUnix.
func (h *History) GetSince(id string, sinceUnix int64) []Point {
	h.mu.Lock()
	defer h.mu.Unlock()
	pts := h.data[id]
	if sinceUnix <= 0 {
		return append([]Point(nil), pts...)
	}
	out := make([]Point, 0, len(pts))
	for _, p := range pts {
		if p.T >= sinceUnix {
			out = append(out, p)
		}
	}
	return out
}

// Get returns a copy of a device's points.
func (h *History) Get(id string) []Point {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Point(nil), h.data[id]...)
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// Spark returns the last n samples of each series that has data, oldest
// first, for card sparklines. Missing samples are NaN-free: they are skipped.
func (h *History) Spark(id string, n int) map[string][]float64 {
	pts := h.Get(id)
	if len(pts) > n {
		pts = pts[len(pts)-n:]
	}
	out := map[string][]float64{}
	add := func(k string, v *float64) {
		if v != nil {
			out[k] = append(out[k], *v)
		}
	}
	for _, p := range pts {
		add("cpu", p.CPU)
		add("mem", p.Mem)
		add("temp", p.Temp)
		add("power", p.PowerW)
		add("net", p.NetBps)
		add("latency", p.Latency)
		add("load", p.Load)
		add("ambient", p.Ambient)
		add("disk", p.Disk)
	}
	for k, v := range out {
		if len(v) < 3 {
			delete(out, k)
		}
	}
	return out
}

// Save writes every series to path atomically.
func (h *History) Save(path string) error {
	h.mu.Lock()
	b, err := json.Marshal(h.data)
	h.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(path))
}

// Load restores series saved by Save, dropping samples older than the
// window. A missing or unreadable file is not an error: history is a cache.
func (h *History) Load(path string, now time.Time) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var data map[string][]Point
	if json.Unmarshal(b, &data) != nil {
		return
	}
	oldest := now.Add(-time.Duration(h.size) * h.step).Unix()
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, pts := range data {
		keep := pts[:0]
		for _, p := range pts {
			if p.T >= oldest && p.T <= now.Unix() {
				keep = append(keep, p)
			}
		}
		if len(keep) > h.size {
			keep = keep[len(keep)-h.size:]
		}
		if len(keep) > 0 {
			h.data[id] = keep
			h.last[id] = time.Unix(keep[len(keep)-1].T, 0)
		}
	}
}
