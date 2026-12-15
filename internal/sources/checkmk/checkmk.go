// SPDX-License-Identifier: MIT

// Package checkmk shows a Checkmk site's current problems (hosts down and
// services not OK) as one "Checkmk" tile. It uses the REST API with a
// read-only automation user and only issues GET requests.
package checkmk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
)

// Config for one site.
type Config struct {
	URL       string `json:"url"` // e.g. http://checkmk:5000/cmk
	Username  string `json:"username"`
	PublicURL string `json:"publicUrl,omitempty"`
	// IncludeHandled also lists acknowledged problems and those in downtime.
	IncludeHandled bool `json:"includeHandled,omitempty"`
	httpx.TLSOptions
}

func init() {
	sources.Register(sources.Spec{
		Type:        "checkmk",
		Label:       "Checkmk",
		Description: "Current Checkmk problems (hosts down, services WARN/CRIT/UNKNOWN) as a tile, via the REST API and a read-only automation user.",
		Interval:    60,
		Fields: []sources.Field{
			{Key: "url", Label: "Site URL", Kind: "url", Required: true, Placeholder: "http://checkmk:5000/cmk"},
			{Key: "username", Label: "Automation user", Kind: "text", Required: true, Help: "Create a user with the Guest role and an automation secret."},
			{Key: "secret", Label: "Automation secret", Kind: "password", Secret: true, Required: true},
			{Key: "publicUrl", Label: "Link URL (optional)", Kind: "url", Help: "Where the tile links to, if different from the site URL."},
			{Key: "includeHandled", Label: "Include acknowledged problems and downtimes", Kind: "bool"},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text"},
			{Key: "insecure", Label: "Skip TLS verification (not recommended)", Kind: "bool"},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c, secret("secret"))
		},
	})
}

// Adapter polls one site.
type Adapter struct {
	id     string
	cfg    Config
	base   string
	secret string
	hc     *http.Client
}

// New builds an adapter.
func New(id string, c Config, secret string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("site URL must look like http://host:5000/cmk")
	}
	if c.Username == "" || secret == "" {
		return nil, errors.New("automation user and secret are required")
	}
	hc, err := httpx.Client(c.TLSOptions, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return &Adapter{id: id, cfg: c, base: u.String(), secret: secret, hc: hc}, nil
}

func (a *Adapter) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/check_mk/api/1.0"+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Username+" "+a.secret)
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("Checkmk rejected the automation user (HTTP %d)", resp.StatusCode)
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("Checkmk %s: HTTP %d %s", path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

type row struct {
	Extensions map[string]any `json:"extensions"`
}

type collection struct {
	Value []row `json:"value"`
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	cols := func(c ...string) url.Values {
		q := url.Values{}
		for _, v := range c {
			q.Add("columns", v)
		}
		return q
	}
	var hosts, svcs collection
	if err := a.get(ctx, "/domain-types/host/collections/all", cols("name", "state", "acknowledged", "scheduled_downtime_depth", "plugin_output", "last_state_change"), &hosts); err != nil {
		return nil, err
	}
	if err := a.get(ctx, "/domain-types/service/collections/all", cols("host_name", "description", "state", "state_type", "acknowledged", "scheduled_downtime_depth", "plugin_output", "last_state_change"), &svcs); err != nil {
		return nil, err
	}
	link := a.cfg.PublicURL
	if link == "" {
		link = a.base
	}
	return []model.Device{Normalize(a.id, link, hosts.Value, svcs.Value, a.cfg.IncludeHandled, sources.Now())}, nil
}

func num(m map[string]any, k string) float64 {
	switch v := m[k].(type) {
	case float64:
		return v
	case bool:
		if v {
			return 1
		}
	}
	return 0
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// Normalize builds the Checkmk tile.
func Normalize(integration, link string, hosts, svcs []row, includeHandled bool, now time.Time) model.Device {
	d := model.Device{
		ID: "checkmk:" + integration, Name: "Checkmk", Kind: model.KindService, Icon: "checks",
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 60, Link: link,
		Sources: []model.SourceRef{{Integration: integration, Type: "checkmk", LastSeen: now}},
	}
	down := map[string]bool{}
	var hostsUp, svcOK int
	for _, h := range hosts {
		e := h.Extensions
		name := str(e, "name")
		if num(e, "state") == 0 {
			hostsUp++
			continue
		}
		down[name] = true
		handled := num(e, "acknowledged") > 0 || num(e, "scheduled_downtime_depth") > 0
		if handled && !includeHandled {
			continue
		}
		st := model.StatusCritical
		if handled {
			st = model.StatusWarning
		}
		d.Checks = append(d.Checks, model.Check{ID: "host/" + name, Name: name, Group: "Host", Status: st, Text: firstLine(str(e, "plugin_output"), "Host is down"), Since: since(e)})
	}
	for _, s := range svcs {
		e := s.Extensions
		state := int(num(e, "state"))
		if state == 0 {
			svcOK++
			continue
		}
		host := str(e, "host_name")
		if down[host] {
			continue // the host row already explains it
		}
		handled := num(e, "acknowledged") > 0 || num(e, "scheduled_downtime_depth") > 0
		if handled && !includeHandled {
			continue
		}
		st := map[int]model.Status{1: model.StatusWarning, 2: model.StatusCritical, 3: model.StatusUnknown}[state]
		if num(e, "state_type") == 0 && st == model.StatusCritical {
			st = model.StatusWarning // soft state: not yet confirmed
		}
		d.Checks = append(d.Checks, model.Check{ID: "svc/" + host + "/" + str(e, "description"), Name: str(e, "description"), Group: host, Status: st, Text: firstLine(str(e, "plugin_output"), ""), Since: since(e)})
	}
	sort.SliceStable(d.Checks, func(i, j int) bool {
		if a, b := d.Checks[i].Status.Rank(), d.Checks[j].Status.Rank(); a != b {
			return a > b
		}
		return d.Checks[i].Group+d.Checks[i].Name < d.Checks[j].Group+d.Checks[j].Name
	})
	crit, warn := 0, 0
	for _, c := range d.Checks {
		switch c.Status {
		case model.StatusCritical:
			crit++
		case model.StatusWarning, model.StatusUnknown:
			warn++
		}
	}
	switch {
	case crit > 0:
		d.SourceSeverity = model.StatusCritical
	case warn > 0:
		d.SourceSeverity = model.StatusWarning
	}
	if crit+warn > 0 {
		d.Reasons = append(d.Reasons, model.Reason{Code: "checkmk_problems", Severity: map[bool]model.Severity{true: model.SevCritical, false: model.SevWarning}[crit > 0],
			Text: fmt.Sprintf("Checkmk: %d critical, %d warning", crit, warn)})
	}
	d.Subtitle = fmt.Sprintf("%d hosts · %d services", len(hosts), len(svcs))
	d.Facts = []model.Fact{
		{Label: "Hosts up", Value: fmt.Sprintf("%d / %d", hostsUp, len(hosts))},
		{Label: "Services OK", Value: fmt.Sprintf("%d / %d", svcOK, len(svcs))},
		{Label: "Unhandled problems", Value: fmt.Sprint(crit + warn)},
	}
	if len(d.Checks) > 40 {
		d.Checks = d.Checks[:40]
	}
	return d
}

func since(e map[string]any) time.Time {
	if v := num(e, "last_state_change"); v > 0 {
		return time.Unix(int64(v), 0)
	}
	return time.Time{}
}

func firstLine(s, def string) string {
	s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	// Checkmk marks states inline as (!) / (!!); they add nothing on a TV.
	s = strings.NewReplacer("(!!)", "", "(!)", "").Replace(s)
	if len(s) > 160 {
		s = s[:157] + "…"
	}
	if s == "" {
		return def
	}
	return s
}
