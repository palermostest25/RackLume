// SPDX-License-Identifier: MIT

// Package probe runs lightweight service checks from RackLume itself: HTTP(S)
// requests (status, latency, certificate expiry) and TCP connects. One
// integration becomes one "Services" tile listing every check. Probes only
// issue GET/HEAD requests and plain TCP connects.
package probe

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/sources"
)

// Config for a set of checks.
type Config struct {
	// Checks, one per line: "Name = URL" or "Group / Name = URL".
	// URL is http(s)://… or tcp://host:port.
	Checks string `json:"checks"`
	// TrustLAN accepts self-signed certificates (status and latency are
	// still checked; certificate expiry is still reported).
	TrustLAN    bool `json:"trustLan,omitempty"`
	SlowMs      int  `json:"slowMs,omitempty"`
	CertWarnDay int  `json:"certWarnDays,omitempty"`
}

func init() {
	sources.Register(sources.Spec{
		Type:        "probe",
		Label:       "Service checks (HTTP / TCP)",
		Description: "RackLume checks your web UIs and ports itself: up/down, response time and certificate expiry. Shown as a Services tile.",
		Interval:    60,
		Fields: []sources.Field{
			{Key: "checks", Label: "Checks", Kind: "textarea", Required: true, Placeholder: "Infrastructure / TrueNAS = https://192.0.2.2\nInfrastructure / Proxmox = https://192.0.2.3:8006\nApps / Home Assistant = http://192.0.2.10:8123\nDNS = tcp://192.0.2.53:53",
				Help: "One per line: Name = URL, or Group / Name = URL. URL is http(s)://… or tcp://host:port."},
			{Key: "trustLan", Label: "Accept self-signed certificates (LAN appliances)", Kind: "bool", Default: true},
			{Key: "slowMs", Label: "Slow response warning (ms)", Kind: "number", Placeholder: "1500"},
			{Key: "certWarnDays", Label: "Certificate expiry warning (days)", Kind: "number", Placeholder: "14"},
		},
		New: func(id string, raw json.RawMessage, _ sources.Secret) (sources.Source, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			return New(id, c)
		},
	})
}

// Target is one parsed check.
type Target struct {
	Group, Name string
	URL         *url.URL
}

// Parse reads the checks text.
func Parse(text string) ([]Target, error) {
	var out []Target
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, raw, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected \"Name = URL\"", n+1)
		}
		name, raw = strings.TrimSpace(name), strings.TrimSpace(raw)
		group := ""
		if g, nm, ok := strings.Cut(name, "/"); ok {
			group, name = strings.TrimSpace(g), strings.TrimSpace(nm)
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("line %d: %q is not a URL", n+1, raw)
		}
		switch u.Scheme {
		case "http", "https":
		case "tcp":
			if u.Port() == "" {
				return nil, fmt.Errorf("line %d: tcp:// needs a port", n+1)
			}
		default:
			return nil, fmt.Errorf("line %d: use http://, https:// or tcp://", n+1)
		}
		if name == "" {
			name = u.Host
		}
		out = append(out, Target{Group: group, Name: name, URL: u})
	}
	if len(out) == 0 {
		return nil, errors.New("add at least one check")
	}
	if len(out) > 100 {
		return nil, errors.New("at most 100 checks per integration")
	}
	return out, nil
}

// Adapter runs the checks.
type Adapter struct {
	id      string
	cfg     Config
	targets []Target
	hc      *http.Client
	mu      sync.Mutex
	since   map[string]time.Time
	last    map[string]model.Status
}

// New builds an adapter.
func New(id string, c Config) (*Adapter, error) {
	ts, err := Parse(c.Checks)
	if err != nil {
		return nil, err
	}
	if c.SlowMs <= 0 {
		c.SlowMs = 1500
	}
	if c.CertWarnDay <= 0 {
		c.CertWarnDay = 14
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: c.TrustLAN}
	tr.DisableKeepAlives = true // measure a full connection every time
	hc := &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Adapter{id: id, cfg: c, targets: ts, hc: hc, since: map[string]time.Time{}, last: map[string]model.Status{}}, nil
}

// Poll implements sources.Source.
func (a *Adapter) Poll(ctx context.Context) ([]model.Device, error) {
	now := sources.Now()
	checks := make([]model.Check, len(a.targets))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 12)
	for i, t := range a.targets {
		wg.Add(1)
		go func(i int, t Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			checks[i] = a.check(ctx, t)
		}(i, t)
	}
	wg.Wait()
	a.mu.Lock()
	for i := range checks {
		c := &checks[i]
		if prev, ok := a.last[c.ID]; !ok || prev != c.Status {
			a.since[c.ID] = now
		}
		a.last[c.ID] = c.Status
		c.Since = a.since[c.ID]
	}
	a.mu.Unlock()

	d := model.Device{
		ID: "probe:" + a.id, Name: "Services", Kind: model.KindService, Icon: "checks",
		SourceStatus: model.StatusOK, SourceSeverity: model.StatusOK, LastSeen: now, ExpectedInterval: 60,
		Checks:  checks,
		Sources: []model.SourceRef{{Integration: a.id, Type: "probe", LastSeen: now}},
	}
	up, down, slow := 0, 0, 0
	for _, c := range checks {
		switch c.Status {
		case model.StatusOK:
			up++
		case model.StatusCritical:
			down++
		default:
			slow++
		}
	}
	d.Subtitle = fmt.Sprintf("%d of %d up", up, len(checks))
	if down > 0 {
		d.SourceSeverity = model.StatusCritical
		var names []string
		for _, c := range checks {
			if c.Status == model.StatusCritical {
				names = append(names, c.Name)
			}
		}
		d.Reasons = append(d.Reasons, model.Reason{Code: "probe_down", Severity: model.SevCritical, Text: "Down: " + strings.Join(names, ", ")})
	} else if slow > 0 {
		d.SourceSeverity = model.StatusWarning
		d.Reasons = append(d.Reasons, model.Reason{Code: "probe_warn", Severity: model.SevWarning, Text: fmt.Sprintf("%d check(s) slow or certificate expiring", slow)})
	}
	return []model.Device{d}, nil
}

func (a *Adapter) check(ctx context.Context, t Target) model.Check {
	c := model.Check{ID: t.Group + "/" + t.Name, Name: t.Name, Group: t.Group, URL: t.URL.String()}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	start := time.Now()
	if t.URL.Scheme == "tcp" {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", t.URL.Host)
		if err != nil {
			c.Status, c.Text = model.StatusCritical, shortErr(err)
			return c
		}
		conn.Close()
		c.LatencyMs = model.F(float64(time.Since(start).Microseconds()) / 1000)
		c.Status, c.Text = model.StatusOK, "Port open"
		return a.slow(c)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, t.URL.String(), nil)
	req.Header.Set("User-Agent", "RackLume-probe/1")
	resp, err := a.hc.Do(req)
	if err != nil {
		c.Status, c.Text = model.StatusCritical, shortErr(err)
		return c
	}
	resp.Body.Close()
	c.LatencyMs = model.F(float64(time.Since(start).Microseconds()) / 1000)
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		days := time.Until(resp.TLS.PeerCertificates[0].NotAfter).Hours() / 24
		c.CertDays = model.F(days)
	}
	switch {
	case resp.StatusCode >= 500:
		c.Status, c.Text = model.StatusCritical, fmt.Sprintf("HTTP %d", resp.StatusCode)
		return c
	case resp.StatusCode >= 400 && resp.StatusCode != 401 && resp.StatusCode != 403:
		c.Status, c.Text = model.StatusWarning, fmt.Sprintf("HTTP %d", resp.StatusCode)
		return c
	}
	c.Status, c.Text = model.StatusOK, fmt.Sprintf("HTTP %d", resp.StatusCode)
	if c.CertDays != nil {
		switch {
		case *c.CertDays < 0:
			c.Status, c.Text = model.StatusCritical, "Certificate expired"
			return c
		case *c.CertDays < float64(a.cfg.CertWarnDay):
			c.Status, c.Text = model.StatusWarning, fmt.Sprintf("Certificate expires in %.0f days", *c.CertDays)
			return c
		}
	}
	return a.slow(c)
}

func (a *Adapter) slow(c model.Check) model.Check {
	if c.LatencyMs != nil && *c.LatencyMs > float64(a.cfg.SlowMs) {
		c.Status, c.Text = model.StatusWarning, fmt.Sprintf("Slow: %.0f ms", *c.LatencyMs)
	}
	return c
}

func shortErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"):
		return "Connection refused"
	case strings.Contains(s, "no route to host"):
		return "No route to host"
	case strings.Contains(s, "deadline exceeded"), strings.Contains(s, "Timeout"), strings.Contains(s, "timeout"):
		return "Timed out"
	case strings.Contains(s, "no such host"):
		return "DNS lookup failed"
	case strings.Contains(s, "certificate"):
		return "TLS certificate not trusted"
	}
	if i := strings.LastIndex(s, ": "); i > 0 {
		s = s[i+2:]
	}
	return s
}
