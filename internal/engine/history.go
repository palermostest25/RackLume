// SPDX-License-Identifier: MIT

package engine

import (
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

// Point is one history sample used for detail sparklines. Long-term history
// for Pulse-sourced hosts lives in Pulse; this short in-memory window covers
// every source uniformly and is intentionally not persisted.
type Point struct {
	T    int64    `json:"t"`
	Temp *float64 `json:"temp,omitempty"`
	CPU  *float64 `json:"cpu,omitempty"`
	Mem  *float64 `json:"mem,omitempty"`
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
	}
	pts := append(h.data[d.ID], p)
	if len(pts) > h.size {
		pts = pts[len(pts)-h.size:]
	}
	h.data[d.ID] = pts
}

// Get returns a copy of a device's points.
func (h *History) Get(id string) []Point {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Point(nil), h.data[id]...)
}
