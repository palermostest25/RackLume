// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
)

// StatusSchema identifies the /api/status contract. Fields may be added;
// anything that breaks readers needs a new number.
const StatusSchema = "racklume.status/v1"

// StatusPayload is the combined health of every visible device, for other
// software such as Home Assistant. Unlike /api/view it does not depend on
// which board a display shows.
type StatusPayload struct {
	Schema   string         `json:"schema"`
	Version  string         `json:"version"`
	Site     string         `json:"site"`
	At       time.Time      `json:"at"`
	Demo     bool           `json:"demo"`
	Status   model.Status   `json:"status"`
	Problems []ProblemItem  `json:"problems"`
	Devices  []StatusDevice `json:"devices"`
	Hottest  *Reading       `json:"hottest"`
	Ambient  *Reading       `json:"ambient"`
	Sources  []StatusSource `json:"sources"`
}

// StatusDevice is one device's health. Aliases are its earlier or merged IDs.
type StatusDevice struct {
	ID       string       `json:"id"`
	Aliases  []string     `json:"aliases"`
	Name     string       `json:"name"`
	Kind     model.Kind   `json:"kind"`
	Status   model.Status `json:"status"`
	Reasons  []string     `json:"reasons"`
	LastSeen *time.Time   `json:"lastSeen"`
}

// StatusSource says whether one connected source answers. The error text
// stays in Administration: it can hold internal addresses.
type StatusSource struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	Failing     bool       `json:"failing"`
	LastSuccess *time.Time `json:"lastSuccess"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.touchDisplay(s.who(r), r)
	writeJSON(w, 200, buildStatus(s.cfg.Version, s.st.Get(), s.eng.View()))
}

func buildStatus(version string, st *store.State, v *engine.View) StatusPayload {
	var b store.Board // the default board may pick the ambient sensor
	for _, x := range st.Boards {
		if x.ID == st.Settings.DefaultBoard {
			b = x
		}
	}
	sum := summarize(v.Devices, b)
	out := StatusPayload{Schema: StatusSchema, Version: strings.TrimPrefix(version, "v"), Site: st.Settings.SiteName, At: v.At, Demo: v.Demo,
		Status: model.StatusUnknown, Problems: sum.Problems, Hottest: sum.Hottest, Ambient: sum.Ambient,
		Devices: []StatusDevice{}, Sources: []StatusSource{}}
	if out.Problems == nil {
		out.Problems = []ProblemItem{}
	}
	when := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		return &t
	}
	known := false
	for _, d := range v.Devices {
		sd := StatusDevice{ID: d.ID, Aliases: append([]string{}, d.Aliases...), Name: d.Name, Kind: d.Kind, Status: d.Status, Reasons: []string{}, LastSeen: when(d.LastSeen)}
		for _, x := range d.Reasons {
			sd.Reasons = append(sd.Reasons, x.Text)
		}
		out.Devices = append(out.Devices, sd)
		// One device without a health verdict must not hide the others', and
		// no verdict at all must not read as healthy.
		if d.Status == model.StatusUnknown || d.Status == "" {
			continue
		}
		if !known {
			out.Status, known = d.Status, true
		} else {
			out.Status = model.Worst(out.Status, d.Status)
		}
	}
	for _, in := range v.Integrations {
		if !in.Enabled {
			continue
		}
		failing := in.LastError != ""
		out.Sources = append(out.Sources, StatusSource{ID: in.ID, Name: in.Name, Type: in.Type, Failing: failing, LastSuccess: when(in.LastSuccess)})
		if failing && out.Status == model.StatusOK {
			out.Status = model.StatusWarning
		}
	}
	return out
}
