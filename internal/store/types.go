// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json"
	"time"
)

// SchemaVersion is bumped whenever State changes incompatibly. Migrations in
// migrate.go upgrade older files in place (after writing a backup copy).
const SchemaVersion = 1

// State is everything RackLume persists, except secrets (see secrets.go).
type State struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Admin         *Admin                     `json:"admin,omitempty"`
	Settings      Settings                   `json:"settings"`
	Integrations  []Integration              `json:"integrations"`
	Boards        []Board                    `json:"boards"`
	Overrides     map[string]*DeviceOverride `json:"overrides"`
	Displays      []Display                  `json:"displays"`
	Notifications Notifications              `json:"notifications"`
	Sessions      []Session                  `json:"sessions"`
	Racks         []Rack                     `json:"racks"`
	Links         []Link                     `json:"links"`
	Enrollments   []Enrollment               `json:"enrollments,omitempty"`
	// NameClaims maps a lower-case hostname to the display name chosen when
	// the host was enrolled with the "add a server" command.
	NameClaims map[string]string `json:"nameClaims,omitempty"`
}

// Rack is a physical rack elevation. U positions count from 1 at the bottom.
type Rack struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Units int        `json:"units"`
	Slots []RackSlot `json:"slots"`
}

// RackSlot places a monitored device (DeviceID) or an unmonitored item
// (Label only: patch panel, shelf, cable management) in the rack.
type RackSlot struct {
	ID       string `json:"id"`
	DeviceID string `json:"deviceId,omitempty"`
	Label    string `json:"label,omitempty"`
	Style    string `json:"style,omitempty"` // server | storage | switch | router | ups | pdu | patch | shelf | blank | other
	U        int    `json:"u"`
	Height   int    `json:"height"`
}

// Link is a labelled shortcut shown in the header and admin (Pulse, Checkmk...).
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Enrollment is a one-time code created by "Add a server". Only the SHA-256
// of the code is stored; the code is shown once to the admin.
type Enrollment struct {
	ID        string    `json:"id"`
	CodeHash  string    `json:"codeHash"`
	Name      string    `json:"name"`
	Hostname  string    `json:"hostname"`
	Kind      string    `json:"kind"` // server | proxmox | docker | storage
	Docker    bool      `json:"docker"`
	RackID    string    `json:"rackId,omitempty"`
	U         int       `json:"u,omitempty"`
	Height    int       `json:"height,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	UsedAt    time.Time `json:"usedAt,omitempty"`
	UsedFrom  string    `json:"usedFrom,omitempty"`
	Reported  string    `json:"reported,omitempty"` // hostname the script saw
}

// Admin is the single local administrator. Local login always works, so an
// external identity provider outage can never lock the owner out.
type Admin struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"passwordHash"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Session is a browser or display session. Only the SHA-256 of the token is
// stored.
type Session struct {
	TokenHash string    `json:"tokenHash"`
	Role      string    `json:"role"` // admin | display
	DisplayID string    `json:"displayId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Settings are global appearance and behaviour options.
type Settings struct {
	SiteName        string `json:"siteName"`
	Theme           string `json:"theme"`      // dark | light | auto
	TempUnit        string `json:"tempUnit"`   // C | F
	DemoMode        string `json:"demoMode"`   // auto | on | off
	PublicView      bool   `json:"publicView"` // allow unauthenticated read-only view (LAN kiosks without pairing)
	DefaultBoard    string `json:"defaultBoard"`
	StaleAfterSec   int    `json:"staleAfterSec"`   // 0 = 3x the source interval (min 60s)
	OfflineAfterSec int    `json:"offlineAfterSec"` // default 600
	Clock24h        bool   `json:"clock24h"`
	PulsePublicURL  string `json:"pulsePublicUrl,omitempty"` // for "Open in Pulse" links
	// AgentPulseURL is the Pulse URL enrolled hosts report to (defaults to
	// PulsePublicURL). The agent token itself lives in the secret store.
	AgentPulseURL string `json:"agentPulseUrl,omitempty"`
	// DefaultsRev records which built-in defaults have been applied, so new
	// built-in boards reach existing installs exactly once.
	DefaultsRev int `json:"defaultsRev,omitempty"`
	// Thermal configures the 24-48h temperature history logger, line graph
	// views (simple/detail), and TV board rotation.
	Thermal ThermalConfig `json:"thermal"`
}

// ThermalConfig controls rack-wide temperature logging, chart defaults,
// sensor selection, and TV board rotation.
type ThermalConfig struct {
	RetentionHours     int      `json:"retentionHours"`           // 1..168 (default 24; 24-48 typical)
	SampleIntervalSec  int      `json:"sampleIntervalSec"`        // 10..600 (default 60)
	DefaultWindowHours int      `json:"defaultWindowHours"`       // 1..168 (default 24)
	DefaultMode        string   `json:"defaultMode"`              // simple | detail (default simple)
	GroupBy            string   `json:"groupBy"`                  // device | role | overlay (default device)
	IncludeDrives      *bool    `json:"includeDrives,omitempty"`  // default true
	IncludeHidden      bool     `json:"includeHidden,omitempty"`  // default false
	ShowThresholds     *bool    `json:"showThresholds,omitempty"` // default true
	PinnedSensors      []string `json:"pinnedSensors,omitempty"`  // "deviceId/sensorId"
	HiddenSensors      []string `json:"hiddenSensors,omitempty"`  // "deviceId/sensorId"
	TVCycleBoards      *bool    `json:"tvCycleBoards,omitempty"`  // default true
	TVCycleList        []string `json:"tvCycleList,omitempty"`    // board IDs cycled on TV
	TVRotateSec        int      `json:"tvRotateSec,omitempty"`    // default 25
}

func boolDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// BoolPtr returns a pointer to v (helper for JSON tri-state bools).
func BoolPtr(v bool) *bool { return &v }

// IncludeDrivesOn reports whether individual disk temperatures are logged/shown.
func (c ThermalConfig) IncludeDrivesOn() bool { return boolDefault(c.IncludeDrives, true) }

// ShowThresholdsOn reports whether warn/crit reference lines are drawn on graphs.
func (c ThermalConfig) ShowThresholdsOn() bool { return boolDefault(c.ShowThresholds, true) }

// TVCycleBoardsOn reports whether TV displays cycle across boards automatically.
func (c ThermalConfig) TVCycleBoardsOn() bool { return boolDefault(c.TVCycleBoards, true) }

// Integration is one configured data source. Config is type specific (see
// each adapter); secrets live in the encrypted secret store keyed by ID.
type Integration struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"` // pulse | nut | snmp | redfish | http
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	IntervalSec int             `json:"intervalSec"`
	Config      json.RawMessage `json:"config"`
	// Managed integrations come from environment variables and are read-only
	// in the UI.
	Managed bool `json:"managed,omitempty"`
}

// DeviceOverride is an operator's adjustment to a canonical device. Keys are
// raw device/sensor IDs, never display labels.
type DeviceOverride struct {
	Name          string                     `json:"name,omitempty"`
	Icon          string                     `json:"icon,omitempty"`
	Kind          string                     `json:"kind,omitempty"`
	Location      string                     `json:"location,omitempty"`
	Hidden        bool                       `json:"hidden,omitempty"`
	PrimarySensor string                     `json:"primarySensor,omitempty"`
	MergeInto     string                     `json:"mergeInto,omitempty"`
	Sensors       map[string]*SensorOverride `json:"sensors,omitempty"`
	MaxVolumes    int                        `json:"maxVolumes,omitempty"`
	HiddenVolumes []string                   `json:"hiddenVolumes,omitempty"`
}

// SensorOverride renames, hides or re-thresholds a single sensor.
type SensorOverride struct {
	Label  string   `json:"label,omitempty"`
	Hidden bool     `json:"hidden,omitempty"`
	Warn   *float64 `json:"warn,omitempty"`
	Crit   *float64 `json:"crit,omitempty"`
}

// Board is a persisted dashboard definition. The same board drives TV,
// desktop and mobile layouts.
type Board struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Mode    string                 `json:"mode"` // auto | custom
	Filter  BoardFilter            `json:"filter"`
	Devices []string               `json:"devices,omitempty"` // custom: explicit list; auto: preferred order
	Columns int                    `json:"columns"`           // 0 = automatic
	Rows    int                    `json:"rows"`              // 0 = automatic
	Compact bool                   `json:"compact"`
	RotateS int                    `json:"rotateSec"`         // page auto-rotation, 0 = off
	Summary []string               `json:"summary"`           // summary tiles: online, alerts, ambient, humidity, hottest, ups, power
	Ambient string                 `json:"ambient,omitempty"` // deviceID[/sensorID] for the rack temperature tile
	UPS     string                 `json:"ups,omitempty"`     // deviceID for the UPS tile
	Cards   map[string]CardOptions `json:"cards,omitempty"`
	BuiltIn bool                   `json:"builtIn,omitempty"`
	Layout  string                 `json:"layout,omitempty"` // grid (default) | rack | temps
	RackID  string                 `json:"rackId,omitempty"`
}

// BoardFilter selects devices for auto boards.
type BoardFilter struct {
	Kinds    []string `json:"kinds,omitempty"`
	Problems bool     `json:"problems,omitempty"` // only non-OK devices
}

// CardOptions customise one card on one board.
type CardOptions struct {
	Wide    bool     `json:"wide,omitempty"`
	Metrics []string `json:"metrics,omitempty"` // cpu, memory, storage, gpu, disks, ups, network, fans, power
}

// Display is a paired TV or kiosk.
type Display struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Board     string    `json:"board"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen"`
	LastIP    string    `json:"lastIp,omitempty"`
	UserAgent string    `json:"userAgent,omitempty"`
	// Fully Kiosk Browser remote admin (optional; password in secret store).
	FullyURL string `json:"fullyUrl,omitempty"`
	// Pending commands delivered to the page on its next heartbeat.
	Command   string    `json:"command,omitempty"`
	CommandAt time.Time `json:"commandAt,omitempty"`
}

// Notifications configure outbound alerts for RackLume-evaluated conditions.
type Notifications struct {
	Enabled     bool   `json:"enabled"`
	NtfyURL     string `json:"ntfyUrl,omitempty"` // e.g. https://ntfy.sh/my-topic
	WebhookURL  string `json:"webhookUrl,omitempty"`
	DebounceSec int    `json:"debounceSec"`
	CooldownSec int    `json:"cooldownSec"`
	Recovery    bool   `json:"recovery"`
	Scope       string `json:"scope"`       // adapters (non-Pulse devices only, Pulse already alerts) | all
	MinSeverity string `json:"minSeverity"` // warning | critical
}
