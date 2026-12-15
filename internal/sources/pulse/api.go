// SPDX-License-Identifier: MIT

package pulse

import (
	"encoding/json"
	"time"
)

// These types mirror the subset of Pulse's documented Unified Resources API
// (docs/API.md, pinned v6.10.0) that RackLume consumes. Every field is
// optional: a missing value stays unknown and is never coerced to zero.

type listResponse struct {
	Data []resource `json:"data"`
	Meta struct {
		Page       int `json:"page"`
		TotalPages int `json:"totalPages"`
		Total      int `json:"total"`
	} `json:"meta"`
}

type resource struct {
	ID           string                  `json:"id"`
	Type         string                  `json:"type"`
	Name         string                  `json:"name"`
	ParentID     string                  `json:"parentId"`
	Status       string                  `json:"status"`
	Sources      []string                `json:"sources"`
	SourceStatus map[string]sourceStatus `json:"sourceStatus"`
	Health       *health                 `json:"health"`
	Metrics      *metrics                `json:"metrics"`
	Temperature  *float64                `json:"temperature"`
	LastSeen     time.Time               `json:"lastSeen"`
	Uptime       *float64                `json:"uptime"`
	Identity     struct {
		MachineID   string   `json:"machineId"`
		Hostnames   []string `json:"hostnames"`
		IPAddresses []string `json:"ipAddresses"`
		ClusterName string   `json:"clusterName"`
	} `json:"identity"`
	Canonical struct {
		DisplayName string   `json:"displayName"`
		Hostname    string   `json:"hostname"`
		PrimaryID   string   `json:"primaryId"`
		Aliases     []string `json:"aliases"`
	} `json:"canonicalIdentity"`
	Agent        *agentData      `json:"agent"`
	Proxmox      *proxmoxData    `json:"proxmox"`
	Storage      *storageData    `json:"storage"`
	PhysicalDisk *physicalDisk   `json:"physicalDisk"`
	PBS          *pbsData        `json:"pbs"`
	Ceph         json.RawMessage `json:"ceph"`
	TrueNAS      json.RawMessage `json:"truenas"`
	// IncidentSummary is Pulse's human-readable explanation of an active
	// incident (e.g. Ceph health detail).
	IncidentSummary string `json:"incidentSummary"`
	// Incidents carry the platform's own explanation (e.g. TrueNAS alert text).
	Incidents []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Summary  string `json:"summary"`
		Source   string `json:"source"`
	} `json:"incidents"`
	Technology string      `json:"technology"`
	Docker     *dockerData `json:"docker"`
}

// dockerData is a container as reported by a Pulse agent with Docker
// monitoring enabled.
type dockerData struct {
	Image          string   `json:"image"`
	ComposeProject string   `json:"composeProject"`
	ContainerState string   `json:"containerState"` // running | exited | restarting | paused ...
	Health         string   `json:"health"`         // healthy | unhealthy | starting | ""
	RestartCount   int      `json:"restartCount"`
	UptimeSeconds  *float64 `json:"uptimeSeconds"`
	ExitCode       *int     `json:"exitCode"`
	OOMKilled      bool     `json:"oomKilled"`
}

type sourceStatus struct {
	Status                        string    `json:"status"`
	LastSeen                      time.Time `json:"lastSeen"`
	ExpectedUpdateIntervalSeconds int       `json:"expectedUpdateIntervalSeconds"`
}

type health struct {
	Verdict string `json:"verdict"`
	Reasons []struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	} `json:"reasons"`
}

type metric struct {
	Value   *float64 `json:"value"`
	Percent *float64 `json:"percent"`
	Used    *float64 `json:"used"`
	Total   *float64 `json:"total"`
}

type metrics struct {
	CPU    *metric `json:"cpu"`
	Memory *metric `json:"memory"`
	Disk   *metric `json:"disk"`
	NetIn  *metric `json:"netIn"`
	NetOut *metric `json:"netOut"`
}

type agentData struct {
	Hostname       string    `json:"hostname"`
	OSName         string    `json:"osName"`
	OSVersion      string    `json:"osVersion"`
	KernelVersion  string    `json:"kernelVersion"`
	Platform       string    `json:"platform"`
	Architecture   string    `json:"architecture"`
	AgentVersion   string    `json:"agentVersion"`
	IntervalSecond int       `json:"intervalSeconds"`
	UptimeSeconds  *float64  `json:"uptimeSeconds"`
	LastReportAt   time.Time `json:"lastReportAt"`
	CPUCount       int       `json:"cpuCount"`
	Stale          bool      `json:"stale"`
	Memory         *struct {
		Total     float64 `json:"total"`
		Used      float64 `json:"used"`
		Cache     float64 `json:"cache"`
		SwapUsed  float64 `json:"swapUsed"`
		SwapTotal float64 `json:"swapTotal"`
	} `json:"memory"`
	Disks []struct {
		Device     string  `json:"device"`
		Mountpoint string  `json:"mountpoint"`
		Filesystem string  `json:"filesystem"`
		Total      float64 `json:"total"`
		Used       float64 `json:"used"`
	} `json:"disks"`
	Sensors        *sensors `json:"sensors"`
	PackageUpdates *struct {
		Supported      bool `json:"supported"`
		PendingCount   int  `json:"pendingCount"`
		RebootRequired bool `json:"rebootRequired"`
	} `json:"packageUpdates"`
}

type sensors struct {
	TemperatureCelsius map[string]float64 `json:"temperatureCelsius"`
	FanRPM             map[string]float64 `json:"fanRpm"`
	PowerWatts         map[string]float64 `json:"powerWatts"`
	Native             []nativeSensor     `json:"native"`
	GPU                []gpuSensor        `json:"gpu"`
	Custom             []customMetric     `json:"custom"`
	SMART              []smartDisk        `json:"smart"`
}

type nativeSensor struct {
	ID      string   `json:"id"`
	Chip    string   `json:"chip"`
	Channel string   `json:"channel"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Unit    string   `json:"unit"`
	Value   *float64 `json:"value"`
	Status  string   `json:"status"`
}

type gpuSensor struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	TemperatureCelsius *float64 `json:"temperatureCelsius"`
	UtilizationPercent *float64 `json:"utilizationPercent"`
	MemoryUsedBytes    *float64 `json:"memoryUsedBytes"`
	MemoryTotalBytes   *float64 `json:"memoryTotalBytes"`
}

type customMetric struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Group      string    `json:"group"`
	Subgroup   string    `json:"subgroup"`
	Kind       string    `json:"kind"`
	Unit       string    `json:"unit"`
	Value      *float64  `json:"value"`
	Status     string    `json:"status"`
	ObservedAt time.Time `json:"observedAt"`
	Error      string    `json:"error"`
	Stale      bool      `json:"stale"`
}

type smartDisk struct {
	Device      string `json:"device"`
	Model       string `json:"model"`
	Serial      string `json:"serial"`
	Type        string `json:"type"`
	SizeBytes   int64  `json:"sizeBytes"`
	Temperature int    `json:"temperature"`
	Health      string `json:"health"`
	Standby     bool   `json:"standby"`
	Pool        string `json:"pool"`
}

type proxmoxData struct {
	NodeName    string `json:"nodeName"`
	ClusterName string `json:"clusterName"`
	PVEVersion  string `json:"pveVersion"`
	CPUInfo     *struct {
		Model   string `json:"model"`
		Cores   int    `json:"cores"`
		Sockets int    `json:"sockets"`
	} `json:"cpuInfo"`
}

type storageData struct {
	Type    string   `json:"type"`
	Content string   `json:"content"`
	Shared  bool     `json:"shared"`
	Enabled bool     `json:"enabled"`
	Active  bool     `json:"active"`
	IsCeph  bool     `json:"isCeph"`
	IsZFS   bool     `json:"isZfs"`
	Path    string   `json:"path"`
	Pool    string   `json:"pool"`
	Nodes   []string `json:"nodes"`
	ZFSPool *struct {
		Name           string `json:"name"`
		State          string `json:"state"`
		Scan           string `json:"scan"`
		ReadErrors     int64  `json:"readErrors"`
		WriteErrors    int64  `json:"writeErrors"`
		ChecksumErrors int64  `json:"checksumErrors"`
	} `json:"zfsPool"`
	Risk *risk `json:"risk"`
}

type risk struct {
	Level   string `json:"level"`
	Reasons []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Summary  string `json:"summary"`
	} `json:"reasons"`
}

type physicalDisk struct {
	DevPath     string   `json:"devPath"`
	Model       string   `json:"model"`
	Serial      string   `json:"serial"`
	DiskType    string   `json:"diskType"`
	SizeBytes   float64  `json:"sizeBytes"`
	Health      string   `json:"health"`
	Temperature *float64 `json:"temperature"`
	Wearout     *float64 `json:"wearout"`
	Risk        *risk    `json:"risk"`
}

type pbsData struct {
	Hostname      string   `json:"hostname"`
	Version       string   `json:"version"`
	UptimeSeconds *float64 `json:"uptimeSeconds"`
	Datastores    []struct {
		Name         string  `json:"name"`
		Total        float64 `json:"total"`
		Used         float64 `json:"used"`
		UsagePercent float64 `json:"usagePercent"`
		Status       string  `json:"status"`
		Error        string  `json:"error"`
	} `json:"datastores"`
	PostureSummary string `json:"postureSummary"`
}
