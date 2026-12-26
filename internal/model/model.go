// SPDX-License-Identifier: MIT

// Package model defines RackLume's normalized device model. Every source
// adapter (Pulse, NUT, SNMP, Redfish, HTTP sensors, demo) produces Devices in
// this shape; the engine applies operator overrides and computes final health.
package model

import "time"

// Kind is the physical role of a device. It drives default board membership
// and card layout, never health.
type Kind string

const (
	KindServer      Kind = "server"
	KindStorage     Kind = "storage"
	KindNetwork     Kind = "network"
	KindUPS         Kind = "ups"
	KindEnvironment Kind = "environment"
	KindBMC         Kind = "bmc"
	KindService     Kind = "service" // logical: service checks, monitoring roll-ups
	KindOther       Kind = "other"
)

// Status is the displayed state. Offline, stale, unknown and healthy are
// deliberately distinct (handoff §5 temperature rule 8).
type Status string

const (
	StatusOK       Status = "ok"
	StatusWarning  Status = "warning"
	StatusCritical Status = "critical"
	StatusStale    Status = "stale"
	StatusOffline  Status = "offline"
	StatusUnknown  Status = "unknown"
)

// Rank orders statuses from least to most severe for "worst of" aggregation.
func (s Status) Rank() int {
	switch s {
	case StatusOK:
		return 1
	case StatusUnknown:
		return 2
	case StatusStale:
		return 3
	case StatusWarning:
		return 4
	case StatusCritical:
		return 5
	case StatusOffline:
		return 6
	}
	return 0
}

// Worst returns the more severe status.
func Worst(a, b Status) Status {
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// Severity of a single reason.
type Severity string

const (
	SevInfo     Severity = "info"
	SevWarning  Severity = "warning"
	SevCritical Severity = "critical"
)

// Reason explains why a device is not simply OK.
type Reason struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Text     string   `json:"text"`
}

// SensorRole classifies a temperature sensor's physical location.
type SensorRole string

const (
	RoleCPU     SensorRole = "cpu"
	RoleGPU     SensorRole = "gpu"
	RoleDisk    SensorRole = "disk"
	RoleAmbient SensorRole = "ambient"
	RoleInlet   SensorRole = "inlet"
	RoleExhaust SensorRole = "exhaust"
	RoleChassis SensorRole = "chassis"
	RoleBoard   SensorRole = "board"
	RoleNetwork SensorRole = "network"
	RoleUPS     SensorRole = "ups"
	RoleOther   SensorRole = "other"
)

// Sensor is one physical reading. ID is the raw, source-scoped sensor key and
// is what overrides are keyed on (never the display label).
type Sensor struct {
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	Role   SensorRole `json:"role"`
	Value  *float64   `json:"value,omitempty"`
	Unit   string     `json:"unit"` // "C", "%", "RPM", "W"
	Source string     `json:"source"`
	Valid  bool       `json:"valid"`
	// Warn/Crit thresholds after defaults + overrides are applied by the engine.
	Warn   *float64 `json:"warn,omitempty"`
	Crit   *float64 `json:"crit,omitempty"`
	Status Status   `json:"status,omitempty"`
	Hidden bool     `json:"hidden,omitempty"`
	// Group lets the UI cluster related readings (e.g. a socket or a GPU).
	Group string `json:"group,omitempty"`
}

// Usage is a used/total pair. Percent is precomputed and nil when unknown.
type Usage struct {
	Used    float64  `json:"used"`
	Total   float64  `json:"total"`
	Percent *float64 `json:"percent,omitempty"`
}

// NewUsage builds a Usage, leaving Percent nil if total is not positive.
func NewUsage(used, total float64) *Usage {
	u := &Usage{Used: used, Total: total}
	if total > 0 {
		p := used / total * 100
		u.Percent = &p
	}
	return u
}

// Volume is one deduplicated storage location: a ZFS pool, a filesystem, a
// Proxmox storage or a network share. Datasets are never summed into pools.
type Volume struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"` // zfs, ceph, dir, lvm, nfs, cifs, pbs, fs, pool
	Usage  *Usage   `json:"usage,omitempty"`
	Health string   `json:"health,omitempty"` // ONLINE, DEGRADED...
	Status Status   `json:"status"`
	Notes  []string `json:"notes,omitempty"`
	Shared bool     `json:"shared,omitempty"`
}

// Disk is one physical drive.
type Disk struct {
	ID          string   `json:"id"`
	Device      string   `json:"device"`
	Model       string   `json:"model,omitempty"`
	Serial      string   `json:"serial,omitempty"`
	Type        string   `json:"type,omitempty"`
	SizeBytes   float64  `json:"sizeBytes,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
	Health      string   `json:"health,omitempty"`
	Status      Status   `json:"status"`
	Notes       []string `json:"notes,omitempty"`
	Pool        string   `json:"pool,omitempty"`
}

// GPU is one graphics/compute card identified per card.
type GPU struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Temperature *float64 `json:"temperature,omitempty"`
	Hotspot     *float64 `json:"hotspot,omitempty"`
	Utilization *float64 `json:"utilization,omitempty"`
	Memory      *Usage   `json:"memory,omitempty"`
	PowerW      *float64 `json:"powerW,omitempty"`
}

// UPS holds UPS-specific readings.
type UPS struct {
	OnBattery   bool     `json:"onBattery"`
	LowBattery  bool     `json:"lowBattery"`
	StatusText  string   `json:"statusText"`
	Charge      *float64 `json:"charge,omitempty"`
	RuntimeSec  *float64 `json:"runtimeSec,omitempty"`
	LoadPercent *float64 `json:"loadPercent,omitempty"`
	InputV      *float64 `json:"inputV,omitempty"`
	OutputV     *float64 `json:"outputV,omitempty"`
}

// Cooler is a rack cooler that another controller (RackPilot) switches.
type Cooler struct {
	Integration string `json:"-"` // which integration takes its commands
	RemoteID    string `json:"-"`

	On         *bool  `json:"on"`   // null: not known right now
	Mode       string `json:"mode"` // on | off | auto
	Reachable  bool   `json:"reachable"`
	CanControl bool   `json:"canControl"`

	CanTimer     bool  `json:"canTimer,omitempty"`     // accepts "on for N hours"
	CanConfigure bool  `json:"canConfigure,omitempty"` // accepts rule changes
	AutoEnabled  *bool `json:"autoEnabled,omitempty"`  // the temperature rule may switch it
	AutoBlocked  bool  `json:"autoBlocked,omitempty"`  // enabled, but the controller's master switch is off

	PowerW  *float64 `json:"powerW,omitempty"`
	TodayWh *float64 `json:"todayWh,omitempty"`
	MonthWh *float64 `json:"monthWh,omitempty"`

	TemperatureC   *float64   `json:"temperatureC,omitempty"`
	TemperatureAt  *time.Time `json:"temperatureAt,omitempty"`
	TemperatureOld bool       `json:"temperatureOld,omitempty"`

	OnAboveC        *float64   `json:"onAboveC,omitempty"`
	OffAtOrBelowC   *float64   `json:"offAtOrBelowC,omitempty"`
	MinOnSec        int        `json:"minOnSec,omitempty"`
	OnSince         *time.Time `json:"onSince,omitempty"`
	MinOnUntil      *time.Time `json:"minOnUntil,omitempty"`
	RunUntil        *time.Time `json:"runUntil,omitempty"` // end of a timed run
	AutoPausedUntil *time.Time `json:"autoPausedUntil,omitempty"`
	Reason          string     `json:"reason,omitempty"`
}

// Forget drops what is only true of a live reading, so an old state can't be
// shown as the current one.
func (c *Cooler) Forget() {
	c.On, c.PowerW, c.OnSince, c.MinOnUntil, c.RunUntil, c.Reason = nil, nil, nil, nil, nil, ""
}

// Network holds switch/router summary readings.
type Network struct {
	PortsUp    int      `json:"portsUp"`
	PortsTotal int      `json:"portsTotal"`
	InBps      *float64 `json:"inBps,omitempty"`
	OutBps     *float64 `json:"outBps,omitempty"`
	Errors     *float64 `json:"errors,omitempty"`
	Uplink     string   `json:"uplink,omitempty"`
	// Gateway / WAN (routers only).
	WAN       string   `json:"wan,omitempty"` // "up" | "down" | ""
	WANIP     string   `json:"wanIp,omitempty"`
	ISP       string   `json:"isp,omitempty"`
	LatencyMs *float64 `json:"latencyMs,omitempty"`
	Clients   *int     `json:"clients,omitempty"`
	PoEW      *float64 `json:"poeW,omitempty"`
	Ports     []Port   `json:"ports,omitempty"`
}

// Port is one switch port, for faceplate rendering.
type Port struct {
	N         int     `json:"n"`
	Name      string  `json:"name,omitempty"`
	Up        bool    `json:"up"`
	SpeedMbps int     `json:"speedMbps,omitempty"`
	PoE       bool    `json:"poe,omitempty"`
	Uplink    bool    `json:"uplink,omitempty"`
	SFP       bool    `json:"sfp,omitempty"`
	Disabled  bool    `json:"disabled,omitempty"`
	RateBps   float64 `json:"rateBps,omitempty"`
}

// Guest is a VM, container or app hosted on a device (drill-down detail).
type Guest struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`   // vm | ct | app | docker
	Status  string   `json:"status"` // running | stopped | paused | unhealthy ...
	CPU     *float64 `json:"cpu,omitempty"`
	Mem     *float64 `json:"mem,omitempty"` // percent
	MemUsed float64  `json:"memUsed,omitempty"`
	Detail  string   `json:"detail,omitempty"` // e.g. "health check failing", "restarting (412×)"
}

// Check is one service/health check result (HTTP probe, Checkmk service...).
type Check struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Group     string    `json:"group,omitempty"`
	Status    Status    `json:"status"`
	Text      string    `json:"text,omitempty"`
	LatencyMs *float64  `json:"latencyMs,omitempty"`
	CertDays  *float64  `json:"certDays,omitempty"`
	URL       string    `json:"url,omitempty"`
	Since     time.Time `json:"since,omitempty"`
}

// Link is a labelled URL.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// SourceRef records which integration contributed to a device.
type SourceRef struct {
	Integration string    `json:"integration"` // integration ID
	Type        string    `json:"type"`        // pulse, nut, snmp...
	Detail      string    `json:"detail,omitempty"`
	LastSeen    time.Time `json:"lastSeen"`
}

// Fact is a labelled piece of descriptive information for detail views.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Device is one canonical physical device.
type Device struct {
	ID       string   `json:"id"`
	Aliases  []string `json:"aliases,omitempty"`
	Name     string   `json:"name"`
	Kind     Kind     `json:"kind"`
	Subtitle string   `json:"subtitle,omitempty"` // e.g. "Proxmox VE 9.2"
	Icon     string   `json:"icon,omitempty"`
	Location string   `json:"location,omitempty"`
	Demo     bool     `json:"demo,omitempty"`

	// SourceStatus is what the source itself reported (online/offline/unknown)
	// and SourceSeverity is its own health verdict. The engine combines these
	// with freshness and thresholds into Status.
	SourceStatus   Status   `json:"-"`
	SourceSeverity Status   `json:"-"`
	Status         Status   `json:"status"`
	Reasons        []Reason `json:"reasons,omitempty"`

	LastSeen         time.Time `json:"lastSeen"`
	ExpectedInterval int       `json:"expectedIntervalSec"`

	CPU      *float64 `json:"cpu,omitempty"`
	CPUCount int      `json:"cpuCount,omitempty"`
	Memory   *Usage   `json:"memory,omitempty"`
	Swap     *Usage   `json:"swap,omitempty"`
	UptimeS  float64  `json:"uptimeSec,omitempty"`

	Temps   []Sensor `json:"temps,omitempty"`
	Fans    []Sensor `json:"fans,omitempty"`
	Power   []Sensor `json:"power,omitempty"`
	Other   []Sensor `json:"other,omitempty"` // humidity, custom metrics...
	Primary string   `json:"primarySensor,omitempty"`

	GPUs    []GPU    `json:"gpus,omitempty"`
	Volumes []Volume `json:"volumes,omitempty"`
	Disks   []Disk   `json:"disks,omitempty"`
	UPS     *UPS     `json:"ups,omitempty"`
	Network *Network `json:"network,omitempty"`
	Cooler  *Cooler  `json:"cooler,omitempty"`

	Guests    *GuestCount `json:"guests,omitempty"`
	GuestList []Guest     `json:"guestList,omitempty"`
	Apps      *GuestCount `json:"apps,omitempty"` // containers / TrueNAS apps
	Checks    []Check     `json:"checks,omitempty"`
	Links     []Link      `json:"links,omitempty"`
	Facts     []Fact      `json:"facts,omitempty"`
	Sources   []SourceRef `json:"sources"`
	Link      string      `json:"link,omitempty"` // deep link to the source UI

	// Hints used for merge suggestions; never used to merge automatically.
	Hostnames []string `json:"-"`
	IPs       []string `json:"-"`
	MachineID string   `json:"-"`
	Serial    string   `json:"-"`
}

// GuestCount summarises VMs/containers on a hypervisor (drill-down only).
type GuestCount struct {
	Running int `json:"running"`
	Total   int `json:"total"`
}

// F returns a pointer to v.
func F(v float64) *float64 { return &v }
