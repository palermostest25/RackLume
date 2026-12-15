// SPDX-License-Identifier: MIT

// Package pulse adapts a Pulse Community server (github.com/rcourtman/Pulse,
// MIT) through its documented, read-only Unified Resources API using a
// monitoring:read API token. RackLume never modifies Pulse and never uses its
// undocumented /ws payload; see docs/upstream-audit.md.
package pulse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
	"github.com/palermostest25/RackLume/internal/sources/httpx"
)

// Config is the integration configuration.
type Config struct {
	URL string `json:"url"`
	httpx.TLSOptions
	// DetailEvery fetches per-host detail (sensors, SMART) every Nth poll.
	// 1 = every poll.
	DetailEvery int `json:"detailEvery,omitempty"`
}

func init() {
	sources.Register(sources.Spec{
		Type:        "pulse",
		Label:       "Pulse",
		Description: "Hosts, Proxmox VE/PBS, TrueNAS, disks and pools from a Pulse server (read-only monitoring:read token).",
		Interval:    10,
		Fields: []sources.Field{
			{Key: "url", Label: "Pulse URL", Kind: "url", Required: true, Placeholder: "http://pulse:7655"},
			{Key: "token", Label: "API token (monitoring:read)", Kind: "password", Secret: true, Required: true, Help: "Pulse → Settings → Security → API tokens. Grant only monitoring:read."},
			{Key: "fingerprint", Label: "Pinned certificate SHA-256", Kind: "text", Help: "For self-signed HTTPS. Leave empty for HTTP or a trusted certificate."},
			{Key: "caPem", Label: "Custom CA (PEM)", Kind: "textarea"},
		},
		New: func(id string, raw json.RawMessage, secret sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c, secret("token"))
		},
	})
}

// Adapter polls one Pulse server.
type Adapter struct {
	id    string
	base  *url.URL
	token string
	hc    *http.Client
	every int

	mu      sync.Mutex
	polls   int
	details map[string]*resource // last detail per host id
}

// New validates config and returns an adapter.
func New(id string, c Config, token string) (*Adapter, error) {
	u, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("pulse URL must be http(s)://host:port")
	}
	if token == "" {
		return nil, errors.New("pulse API token is required: create a monitoring:read token in Pulse (Settings → Security → API tokens) and give it to RackLume")
	}
	hc, err := httpx.Client(c.TLSOptions, 20*time.Second)
	if err != nil {
		return nil, err
	}
	every := c.DetailEvery
	if every <= 0 {
		every = 1
	}
	return &Adapter{id: id, base: u, token: token, hc: hc, every: every, details: map[string]*resource{}}, nil
}

func (a *Adapter) get(ctx context.Context, path string, q url.Values, out any) error {
	u := *a.base
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Token", a.token) // header only; never in the URL
	req.Header.Set("Accept", "application/json")
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return errors.New("pulse rejected the API token (401)")
	case http.StatusForbidden:
		return errors.New("pulse token lacks monitoring:read scope (403)")
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("pulse %s: HTTP %d %s", path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out)
}

func (a *Adapter) list(ctx context.Context, types string) ([]resource, error) {
	var all []resource
	for page := 1; page <= 50; page++ {
		var r listResponse
		q := url.Values{"type": {types}, "limit": {"100"}, "page": {fmt.Sprint(page)}}
		if err := a.get(ctx, "/api/resources", q, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Data...)
		if r.Meta.TotalPages <= page {
			break
		}
	}
	return all, nil
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	hosts, err := a.list(ctx, "agent,pbs")
	if err != nil {
		return nil, err
	}
	storages, err := a.list(ctx, "storage,ceph")
	if err != nil {
		return nil, err
	}
	disks, err := a.list(ctx, "physical_disk")
	if err != nil {
		return nil, err
	}
	guests, err := a.list(ctx, "vm,system-container,app-container")
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	a.polls++
	refresh := a.polls%a.every == 1 || a.every == 1
	a.mu.Unlock()

	// Detail carries sensors/SMART/disks; the list carries health (the
	// detail endpoint returns health:null at v6.10.0 — see audit §6).
	details := map[string]*resource{}
	for _, h := range hosts {
		if h.Type != "agent" {
			continue
		}
		a.mu.Lock()
		prev := a.details[h.ID]
		a.mu.Unlock()
		if refresh || prev == nil {
			var d resource
			if err := a.get(ctx, "/api/resources/"+url.PathEscape(h.ID), nil, &d); err == nil {
				prev = &d
				a.mu.Lock()
				a.details[h.ID] = prev
				a.mu.Unlock()
			}
		}
		if prev != nil {
			details[h.ID] = prev
		}
	}
	return Normalize(a.id, hosts, details, storages, disks, guests), nil
}
