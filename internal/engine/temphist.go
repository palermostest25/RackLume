// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/thermal"
)

// TempSample is a single timestamped temperature reading in °C (0.1°C precision).
type TempSample struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// TempSeriesMeta describes one logged temperature sensor across the rack.
type TempSeriesMeta struct {
	Key        string       `json:"key"` // deviceID/sensorID
	DeviceID   string       `json:"deviceId"`
	DeviceName string       `json:"deviceName"`
	DeviceKind model.Kind   `json:"deviceKind"`
	SensorID   string       `json:"sensorId"`
	Label      string       `json:"label"`
	Role       string       `json:"role"` // ambient | inlet | exhaust | cpu | gpu | disk | board | vrm | dimm | other
	Primary    bool         `json:"primary,omitempty"`
	Hidden     bool         `json:"hidden,omitempty"`
	DiskType   string       `json:"diskType,omitempty"`
	Warn       *float64     `json:"warn,omitempty"`
	Crit       *float64     `json:"crit,omitempty"`
	Status     model.Status `json:"status"`
}

// TempSeriesOut is one queried temperature series with summary statistics.
type TempSeriesOut struct {
	TempSeriesMeta
	Pinned  bool         `json:"pinned,omitempty"`
	Current *float64     `json:"current,omitempty"`
	Min     *float64     `json:"min,omitempty"`
	Max     *float64     `json:"max,omitempty"`
	Avg     *float64     `json:"avg,omitempty"`
	Delta   *float64     `json:"delta,omitempty"`
	Points  []TempSample `json:"points"`
}

// TempQuery controls how /api/temps selects and downsamples logged series.
type TempQuery struct {
	Hours          int
	Mode           string   // simple | detail
	DeviceID       string   // optional single device
	Roles          []string // optional role whitelist
	IncludeHidden  bool
	IncludeDrives  bool
	MaxPoints      int
	PinnedSensors  []string
	HiddenSensors  []string
	ExcludeDevices map[string]bool // merged-away or hidden devices
	IgnoreHidden   bool            // true for CSV export or explicit device inspection
}

// TempQueryResult is the payload returned by GET /api/temps.
type TempQueryResult struct {
	From              int64            `json:"from"`
	To                int64            `json:"to"`
	Hours             int              `json:"hours"`
	RetentionHours    int              `json:"retentionHours"`
	SampleIntervalSec int              `json:"sampleIntervalSec"`
	Mode              string           `json:"mode"`
	Series            []TempSeriesOut  `json:"series"`
	AllSensors        []TempSeriesMeta `json:"allSensors"`
}

type tempEntry struct {
	Meta   TempSeriesMeta `json:"meta"`
	Points []TempSample   `json:"points"`
}

type tempSnapshot struct {
	Version int                   `json:"version"`
	SavedAt int64                 `json:"savedAt"`
	Entries map[string]*tempEntry `json:"entries"`
}

// TempHistory logs every temperature reading across all visible devices for a
// configurable retention window (default 24h, commonly 24-48h, up to 168h).
type TempHistory struct {
	mu         sync.Mutex
	retention  time.Duration
	step       time.Duration
	incDrives  bool
	entries    map[string]*tempEntry
	lastDevice map[string]time.Time
}

// NewTempHistory creates a temperature logger with retention and sampling step.
func NewTempHistory(retentionHours, sampleIntervalSec int, includeDrives bool) *TempHistory {
	th := &TempHistory{
		entries:    map[string]*tempEntry{},
		lastDevice: map[string]time.Time{},
	}
	th.Configure(retentionHours, sampleIntervalSec, includeDrives)
	return th
}

// Configure updates retention and sampling interval live and prunes expired samples.
func (th *TempHistory) Configure(retentionHours, sampleIntervalSec int, includeDrives bool) {
	if retentionHours < 1 {
		retentionHours = 24
	}
	if retentionHours > 168 {
		retentionHours = 168
	}
	if sampleIntervalSec < 10 {
		sampleIntervalSec = 60
	}
	if sampleIntervalSec > 600 {
		sampleIntervalSec = 600
	}
	th.mu.Lock()
	defer th.mu.Unlock()
	th.retention = time.Duration(retentionHours) * time.Hour
	th.step = time.Duration(sampleIntervalSec) * time.Second
	th.incDrives = includeDrives
	th.pruneLocked(time.Now())
}

// Config returns current retentionHours and sampleIntervalSec.
func (th *TempHistory) Config() (int, int) {
	th.mu.Lock()
	defer th.mu.Unlock()
	return int(th.retention / time.Hour), int(th.step / time.Second)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func defaultThresholds(role, diskType string) (*float64, *float64) {
	return thermal.Defaults(model.SensorRole(role), diskType)
}

// Add records all valid temperature readings from device d if the sample step elapsed.
func (th *TempHistory) Add(d model.Device, now time.Time) {
	if d.Status == model.StatusStale || d.Status == model.StatusOffline {
		return
	}
	th.mu.Lock()
	defer th.mu.Unlock()
	if last, ok := th.lastDevice[d.ID]; ok && now.Sub(last) < th.step {
		return
	}
	th.lastDevice[d.ID] = now
	ts := now.Unix()
	cutoff := now.Add(-th.retention).Unix()

	record := func(meta TempSeriesMeta, val float64) {
		if math.IsNaN(val) || math.IsInf(val, 0) || val < -40 || val > 160 {
			return
		}
		meta.Key = d.ID + "/" + meta.SensorID
		e, ok := th.entries[meta.Key]
		if !ok {
			e = &tempEntry{}
			th.entries[meta.Key] = e
		}
		e.Meta = meta
		e.Points = append(e.Points, TempSample{T: ts, V: round1(val)})
		trimSamples(&e.Points, cutoff)
	}

	// 1. All device temperature sensors (always recorded; hidden flag preserved).
	for _, s := range d.Temps {
		if !s.Valid || s.Value == nil {
			continue
		}
		if s.Unit != "" && !strings.EqualFold(s.Unit, "C") && !strings.EqualFold(s.Unit, "°C") {
			continue
		}
		role := string(s.Role)
		if role == "" {
			if d.Kind == model.KindEnvironment {
				role = "ambient"
			} else {
				role = "other"
			}
		}
		w, c := s.Warn, s.Crit
		if w == nil || c == nil {
			dw, dc := defaultThresholds(role, "")
			if w == nil {
				w = dw
			}
			if c == nil {
				c = dc
			}
		}
		st := s.Status
		if st == "" {
			st = model.StatusOK
			if c != nil && *s.Value >= *c {
				st = model.StatusCritical
			} else if w != nil && *s.Value >= *w {
				st = model.StatusWarning
			}
		}
		record(TempSeriesMeta{
			DeviceID:   d.ID,
			DeviceName: d.Name,
			DeviceKind: d.Kind,
			SensorID:   s.ID,
			Label:      s.Label,
			Role:       role,
			Primary:    s.ID == d.Primary || d.Kind == model.KindEnvironment,
			Hidden:     s.Hidden,
			Warn:       w,
			Crit:       c,
			Status:     st,
		}, *s.Value)
	}

	// 2. Individual physical drive temperatures (deduplicated by normalized device name).
	if th.incDrives {
		seenDisk := map[string]bool{}
		for _, s := range d.Temps {
			if s.Valid && s.Role == model.RoleDisk {
				seenDisk[normDiskName(s.Label)] = true
			}
		}
		var hottestIdx = -1
		var hottestVal float64
		for i, dk := range d.Disks {
			if dk.Temperature != nil && *dk.Temperature > 0 {
				if hottestIdx < 0 || *dk.Temperature > hottestVal {
					hottestIdx = i
					hottestVal = *dk.Temperature
				}
			}
		}
		for i, dk := range d.Disks {
			if dk.Temperature == nil || *dk.Temperature <= 0 {
				continue
			}
			lbl := dk.Device
			if lbl == "" {
				lbl = dk.ID
			}
			nk := normDiskName(lbl)
			if seenDisk[nk] {
				continue
			}
			seenDisk[nk] = true
			dw, dc := defaultThresholds("disk", dk.Type)
			if dk.Pool != "" {
				lbl = lbl + " (" + dk.Pool + ")"
			}
			st := dk.Status
			if st == "" {
				st = model.StatusOK
			}
			record(TempSeriesMeta{
				DeviceID:   d.ID,
				DeviceName: d.Name,
				DeviceKind: d.Kind,
				SensorID:   "disk:" + dk.ID,
				Label:      lbl,
				Role:       "disk",
				Primary:    i == hottestIdx && d.Kind == model.KindStorage,
				DiskType:   dk.Type,
				Warn:       dw,
				Crit:       dc,
				Status:     st,
			}, *dk.Temperature)
		}
	}

	// 3. GPU temperatures (if not already present as a temp sensor).
	for _, g := range d.GPUs {
		if g.Temperature != nil && *g.Temperature > 0 {
			dw, dc := defaultThresholds("gpu", "")
			record(TempSeriesMeta{
				DeviceID:   d.ID,
				DeviceName: d.Name,
				DeviceKind: d.Kind,
				SensorID:   "gpu:" + g.ID,
				Label:      g.Name,
				Role:       "gpu",
				Warn:       dw,
				Crit:       dc,
				Status:     model.StatusOK,
			}, *g.Temperature)
		}
		if g.Hotspot != nil && *g.Hotspot > 0 {
			dw, dc := defaultThresholds("gpu", "")
			record(TempSeriesMeta{
				DeviceID:   d.ID,
				DeviceName: d.Name,
				DeviceKind: d.Kind,
				SensorID:   "gpu:" + g.ID + ":hotspot",
				Label:      g.Name + " Hotspot",
				Role:       "gpu",
				Hidden:     true,
				Warn:       dw,
				Crit:       dc,
				Status:     model.StatusOK,
			}, *g.Hotspot)
		}
	}
}

func trimSamples(pts *[]TempSample, cutoff int64) {
	s := *pts
	i := 0
	for i < len(s) && s[i].T < cutoff {
		i++
	}
	if i > 0 {
		*pts = append([]TempSample(nil), s[i:]...)
	}
}

func (th *TempHistory) pruneLocked(now time.Time) {
	cutoff := now.Add(-th.retention).Unix()
	for k, e := range th.entries {
		trimSamples(&e.Points, cutoff)
		if len(e.Points) == 0 {
			delete(th.entries, k)
		}
	}
}

// Save writes all temperature series gzip-compressed atomically to path.
func (th *TempHistory) Save(path string) error {
	th.mu.Lock()
	snap := tempSnapshot{
		Version: 1,
		SavedAt: time.Now().Unix(),
		Entries: make(map[string]*tempEntry, len(th.entries)),
	}
	for k, e := range th.entries {
		cp := &tempEntry{
			Meta:   e.Meta,
			Points: append([]TempSample(nil), e.Points...),
		}
		snap.Entries[k] = cp
	}
	th.mu.Unlock()

	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(gz).Encode(snap); err != nil {
		gz.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(path))
}

// Load restores gzip-compressed temperature series from path, pruning old points.
func (th *TempHistory) Load(path string, now time.Time) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw []byte
	if len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return
		}
		raw, err = io.ReadAll(gz)
		gz.Close()
		if err != nil {
			return
		}
	} else {
		raw = b
	}
	var snap tempSnapshot
	if json.Unmarshal(raw, &snap) != nil || snap.Entries == nil {
		return
	}
	th.mu.Lock()
	defer th.mu.Unlock()
	cutoff := now.Add(-th.retention).Unix()
	nowUnix := now.Unix()
	for k, e := range snap.Entries {
		if e == nil {
			continue
		}
		keep := make([]TempSample, 0, len(e.Points))
		for _, p := range e.Points {
			if p.T >= cutoff && p.T <= nowUnix {
				keep = append(keep, p)
			}
		}
		if len(keep) == 0 {
			continue
		}
		e.Points = keep
		if e.Meta.Key == "" {
			e.Meta.Key = k
		}
		th.entries[k] = e
		lastT := time.Unix(keep[len(keep)-1].T, 0)
		if prev, ok := th.lastDevice[e.Meta.DeviceID]; !ok || lastT.After(prev) {
			th.lastDevice[e.Meta.DeviceID] = lastT
		}
	}
}

// Query filters, computes stats, and downsamples temperature history for charts.
func (th *TempHistory) Query(q TempQuery, now time.Time) TempQueryResult {
	th.mu.Lock()
	retHours := int(th.retention / time.Hour)
	stepSec := int(th.step / time.Second)
	snap := make([]*tempEntry, 0, len(th.entries))
	for _, e := range th.entries {
		snap = append(snap, &tempEntry{
			Meta:   e.Meta,
			Points: append([]TempSample(nil), e.Points...),
		})
	}
	th.mu.Unlock()

	hours := q.Hours
	if hours <= 0 {
		hours = 24
	}
	if hours > retHours {
		hours = retHours
	}
	mode := q.Mode
	if mode != "detail" {
		mode = "simple"
	}
	from := now.Add(-time.Duration(hours) * time.Hour).Unix()
	to := now.Unix()

	pinnedSet := map[string]bool{}
	for _, k := range q.PinnedSensors {
		pinnedSet[k] = true
	}
	hiddenSet := map[string]bool{}
	for _, k := range q.HiddenSensors {
		hiddenSet[k] = true
	}
	roleSet := map[string]bool{}
	for _, r := range q.Roles {
		if r != "" {
			roleSet[strings.ToLower(r)] = true
		}
	}

	// Build sorted catalog of all known sensors (for configurator UI).
	sort.Slice(snap, func(i, j int) bool {
		a, b := snap[i].Meta, snap[j].Meta
		if kindRank(a.DeviceKind) != kindRank(b.DeviceKind) {
			return kindRank(a.DeviceKind) < kindRank(b.DeviceKind)
		}
		if a.DeviceName != b.DeviceName {
			return a.DeviceName < b.DeviceName
		}
		if a.Primary != b.Primary {
			return a.Primary
		}
		if roleRank(a.Role) != roleRank(b.Role) {
			return roleRank(a.Role) < roleRank(b.Role)
		}
		return a.Label < b.Label
	})

	allSensors := make([]TempSeriesMeta, 0, len(snap))
	for _, e := range snap {
		if q.ExcludeDevices[e.Meta.DeviceID] {
			continue
		}
		allSensors = append(allSensors, e.Meta)
	}

	// In simple mode without explicit pinned list, pick one clean sensor per
	// role per device: rack ambient/inlet, primary (or hottest) CPU/device
	// temp, and hottest physical drive.
	simplePick := map[string]bool{}
	if mode == "simple" && q.DeviceID == "" {
		hottestDisk := map[string]*tempEntry{}
		bestCPU := map[string]*tempEntry{}
		bestAir := map[string]*tempEntry{}
		for _, e := range snap {
			if q.ExcludeDevices[e.Meta.DeviceID] || hiddenSet[e.Meta.Key] {
				continue
			}
			if pinnedSet[e.Meta.Key] {
				simplePick[e.Meta.Key] = true
				continue
			}
			if e.Meta.Hidden && !q.IncludeHidden {
				continue
			}
			if e.Meta.Role == "disk" {
				if !q.IncludeDrives {
					continue
				}
				cur := hottestDisk[e.Meta.DeviceID]
				if cur == nil || lastVal(e.Points) > lastVal(cur.Points) {
					hottestDisk[e.Meta.DeviceID] = e
				}
				continue
			}
			if e.Meta.Role == "ambient" || e.Meta.Role == "inlet" || e.Meta.DeviceKind == model.KindEnvironment {
				cur := bestAir[e.Meta.DeviceID]
				if cur == nil || (e.Meta.Primary && !cur.Meta.Primary) {
					bestAir[e.Meta.DeviceID] = e
				}
				continue
			}
			if e.Meta.Primary || e.Meta.Role == "cpu" {
				cur := bestCPU[e.Meta.DeviceID]
				if cur == nil || (e.Meta.Primary && !cur.Meta.Primary) || (e.Meta.Primary == cur.Meta.Primary && lastVal(e.Points) > lastVal(cur.Points)) {
					bestCPU[e.Meta.DeviceID] = e
				}
			}
		}
		for _, e := range bestAir {
			simplePick[e.Meta.Key] = true
		}
		for _, e := range bestCPU {
			simplePick[e.Meta.Key] = true
		}
		for _, e := range hottestDisk {
			simplePick[e.Meta.Key] = true
		}
	}

	var out []TempSeriesOut
	for _, e := range snap {
		m := e.Meta
		if q.ExcludeDevices[m.DeviceID] {
			continue
		}
		if q.DeviceID != "" && m.DeviceID != q.DeviceID {
			continue
		}
		if !q.IgnoreHidden && hiddenSet[m.Key] {
			continue
		}
		if m.Hidden && !q.IncludeHidden && !pinnedSet[m.Key] {
			continue
		}
		if m.Role == "disk" && !q.IncludeDrives && !pinnedSet[m.Key] {
			continue
		}
		if len(roleSet) > 0 && !roleSet[strings.ToLower(m.Role)] {
			continue
		}
		if mode == "simple" && q.DeviceID == "" {
			if len(pinnedSet) > 0 && !simplePick[m.Key] {
				// If user explicitly pinned sensors, show pinned plus rack ambient.
				if !pinnedSet[m.Key] && m.Role != "ambient" && m.DeviceKind != model.KindEnvironment {
					continue
				}
			} else if !simplePick[m.Key] {
				continue
			}
		}

		// Filter points to requested window.
		win := make([]TempSample, 0, len(e.Points))
		for _, p := range e.Points {
			if p.T >= from && p.T <= to {
				win = append(win, p)
			}
		}
		if len(win) == 0 {
			continue
		}
		sOut := TempSeriesOut{
			TempSeriesMeta: m,
			Pinned:         pinnedSet[m.Key],
		}
		minV, maxV, sumV := win[0].V, win[0].V, 0.0
		for _, p := range win {
			if p.V < minV {
				minV = p.V
			}
			if p.V > maxV {
				maxV = p.V
			}
			sumV += p.V
		}
		curV := win[len(win)-1].V
		avgV := round1(sumV / float64(len(win)))
		deltaV := round1(curV - win[0].V)
		sOut.Current = &curV
		sOut.Min = &minV
		sOut.Max = &maxV
		sOut.Avg = &avgV
		sOut.Delta = &deltaV
		sOut.Points = downsampleTemp(win, q.MaxPoints)
		out = append(out, sOut)
	}

	if out == nil {
		out = []TempSeriesOut{}
	}
	return TempQueryResult{
		From:              from,
		To:                to,
		Hours:             hours,
		RetentionHours:    retHours,
		SampleIntervalSec: stepSec,
		Mode:              mode,
		Series:            out,
		AllSensors:        allSensors,
	}
}

func lastVal(pts []TempSample) float64 {
	if len(pts) == 0 {
		return -999
	}
	return pts[len(pts)-1].V
}

// downsampleTemp reduces pts to roughly maxPoints while keeping first, last,
// and each bucket's min and max so temperature spikes are never hidden.
func downsampleTemp(pts []TempSample, maxPoints int) []TempSample {
	if maxPoints <= 0 || len(pts) <= maxPoints {
		return pts
	}
	if maxPoints < 4 {
		return []TempSample{pts[0], pts[len(pts)-1]}
	}
	buckets := (maxPoints - 2) / 2
	if buckets < 1 {
		buckets = 1
	}
	inner := pts[1 : len(pts)-1]
	out := make([]TempSample, 0, maxPoints)
	out = append(out, pts[0])
	step := float64(len(inner)) / float64(buckets)
	for b := 0; b < buckets; b++ {
		lo := int(math.Floor(float64(b) * step))
		hi := int(math.Floor(float64(b+1) * step))
		if hi > len(inner) {
			hi = len(inner)
		}
		if lo >= hi {
			continue
		}
		minIdx, maxIdx := lo, lo
		for i := lo + 1; i < hi; i++ {
			if inner[i].V < inner[minIdx].V {
				minIdx = i
			}
			if inner[i].V > inner[maxIdx].V {
				maxIdx = i
			}
		}
		if minIdx == maxIdx {
			out = append(out, inner[minIdx])
		} else if minIdx < maxIdx {
			out = append(out, inner[minIdx], inner[maxIdx])
		} else {
			out = append(out, inner[maxIdx], inner[minIdx])
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}

func normDiskName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "/dev/")
	if i := strings.Index(s, " "); i > 0 {
		s = s[:i]
	}
	return s
}

func kindRank(k model.Kind) int {
	switch k {
	case model.KindEnvironment:
		return 0
	case model.KindServer:
		return 1
	case model.KindStorage:
		return 2
	case model.KindBMC:
		return 3
	case model.KindNetwork:
		return 4
	case model.KindUPS:
		return 5
	}
	return 6
}

func roleRank(r string) int {
	switch r {
	case "ambient", "inlet":
		return 0
	case "cpu":
		return 1
	case "gpu":
		return 2
	case "disk":
		return 3
	case "board", "vrm", "dimm":
		return 4
	case "exhaust":
		return 5
	}
	return 6
}
