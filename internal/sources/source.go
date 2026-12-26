// SPDX-License-Identifier: MIT

// Package sources defines the adapter contract and registry. An adapter turns
// one configured integration into canonical devices on each poll. Polling is
// read-only by design. The one exception to "RackLume only looks" is the
// optional Controller interface, used solely to pass an administrator's
// choices for the rack cooler to RackPilot.
package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
)

// Source polls one integration.
type Source interface {
	Poll(ctx context.Context) ([]model.Device, error)
}

// Commands a Controller accepts.
const (
	CommandOn   = "on"
	CommandOff  = "off"
	CommandAuto = "auto"
)

// Limits of a timed run.
const (
	MinRunSec = 30 * 60
	MaxRunSec = 24 * 3600
)

// CoolerRule changes the automatic rule; nil fields stay as they are.
type CoolerRule struct {
	OnAboveC      *float64 `json:"onAboveC"`
	OffAtOrBelowC *float64 `json:"offAtOrBelowC"`
	MinOnSec      *int     `json:"minOnSec"`
	AutoEnabled   *bool    `json:"autoEnabled"`
}

// Controller is a Source that also forwards an administrator's cooler
// commands. Both calls return the cooler as read back afterwards.
type Controller interface {
	// Command sends on, off or auto. runSec > 0 limits an "on" to that long.
	Command(ctx context.Context, coolerID, command string, runSec int) (model.Device, error)
	SetRule(ctx context.Context, coolerID string, rule CoolerRule) (model.Device, error)
}

// Secret looks up a decrypted secret field of this integration.
type Secret func(field string) string

// Spec describes an integration type for the generic admin form.
type Spec struct {
	Type        string                                                              `json:"type"`
	Label       string                                                              `json:"label"`
	Description string                                                              `json:"description"`
	Interval    int                                                                 `json:"defaultIntervalSec"`
	Fields      []Field                                                             `json:"fields"`
	New         func(id string, cfg json.RawMessage, secret Secret) (Source, error) `json:"-"`
}

// Field is one form field.
type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Kind        string   `json:"kind"` // text | url | number | password | bool | select | textarea
	Required    bool     `json:"required,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Options     []string `json:"options,omitempty"`
	Default     any      `json:"default,omitempty"`
}

var registry = map[string]Spec{}

// Register adds an adapter type. Called from adapter init functions.
func Register(s Spec) { registry[s.Type] = s }

// Get returns a registered spec.
func Get(t string) (Spec, bool) { s, ok := registry[t]; return s, ok }

// All returns specs sorted by label.
func All() []Spec {
	out := make([]Spec, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

// Build instantiates an integration.
func Build(typ, id string, cfg json.RawMessage, secret Secret) (Source, error) {
	s, ok := registry[typ]
	if !ok {
		return nil, fmt.Errorf("unknown integration type %q", typ)
	}
	if len(cfg) == 0 {
		cfg = json.RawMessage("{}")
	}
	return s.New(id, cfg, secret)
}

// Now is overridable in tests.
var Now = time.Now
