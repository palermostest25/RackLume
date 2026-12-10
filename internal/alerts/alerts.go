// SPDX-License-Identifier: MIT

// Package alerts sends debounced, deduplicated notifications (ntfy, generic
// webhook) for conditions RackLume evaluates. By default it only notifies for
// devices that do not come from Pulse, because Pulse already alerts on its own
// hosts; this avoids duplicate pages for the same fault.
package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/model"
	"github.com/palermostest25/RackLume/internal/store"
)

type active struct {
	since    time.Time
	notified bool
	sev      model.Severity
	text     string
	device   string
}

// Notifier tracks alert state across views.
type Notifier struct {
	st   *store.Store
	lg   *slog.Logger
	hc   *http.Client
	mu   sync.Mutex
	act  map[string]*active
	last map[string]time.Time // key -> last notification time (cooldown)
}

// New creates a notifier.
func New(st *store.Store, lg *slog.Logger) *Notifier {
	return &Notifier{st: st, lg: lg, hc: &http.Client{Timeout: 10 * time.Second}, act: map[string]*active{}, last: map[string]time.Time{}}
}

func inScope(d model.Device, scope string) bool {
	if d.Demo {
		return false
	}
	if scope == "all" {
		return true
	}
	for _, s := range d.Sources {
		if s.Type != "pulse" {
			return true
		}
	}
	return false
}

func sevOK(s model.Severity, min string) bool {
	if min == "critical" {
		return s == model.SevCritical
	}
	return s == model.SevCritical || s == model.SevWarning
}

// Observe is called with every composed view.
func (n *Notifier) Observe(v *engine.View) {
	st := n.st.Get()
	cfg := st.Notifications
	if !cfg.Enabled || (cfg.NtfyURL == "" && cfg.WebhookURL == "") || v.Demo {
		return
	}
	now := time.Now()
	seen := map[string]bool{}
	var send []func()
	n.mu.Lock()
	for _, d := range v.Devices {
		if !inScope(d, cfg.Scope) {
			continue
		}
		conds := map[string]model.Reason{}
		if d.Status == model.StatusOffline {
			conds["offline"] = model.Reason{Code: "offline", Severity: model.SevCritical, Text: "Offline"}
		} else {
			for _, r := range d.Reasons {
				if sevOK(r.Severity, cfg.MinSeverity) {
					conds[r.Code+"|"+r.Text] = r
				}
			}
		}
		for code, r := range conds {
			key := d.ID + "|" + code
			// Temperature text includes the live value; key on the code so
			// a changing reading doesn't count as a new alert.
			if strings.HasPrefix(r.Code, "temp_") || r.Code == "storage_full" || r.Code == "humidity" {
				key = d.ID + "|" + r.Code
			}
			seen[key] = true
			a := n.act[key]
			if a == nil {
				a = &active{since: now}
				n.act[key] = a
			}
			a.sev, a.text, a.device = r.Severity, r.Text, d.Name
			if !a.notified && now.Sub(a.since) >= time.Duration(cfg.DebounceSec)*time.Second {
				a.notified = true
				if now.Sub(n.last[key]) >= time.Duration(cfg.CooldownSec)*time.Second {
					n.last[key] = now
					msg := Message{Event: "problem", Device: d.Name, DeviceID: d.ID, Severity: string(r.Severity), Text: r.Text, At: now}
					send = append(send, func() { n.deliver(cfg, msg) })
				}
			}
		}
	}
	for key, a := range n.act {
		if seen[key] {
			continue
		}
		if a.notified && cfg.Recovery {
			msg := Message{Event: "recovered", Device: a.device, DeviceID: strings.SplitN(key, "|", 2)[0], Severity: "info", Text: "Recovered: " + a.text, At: now}
			send = append(send, func() { n.deliver(cfg, msg) })
		}
		delete(n.act, key)
	}
	n.mu.Unlock()
	for _, f := range send {
		go f()
	}
}

// Message is the webhook payload.
type Message struct {
	Event    string    `json:"event"`
	Device   string    `json:"device"`
	DeviceID string    `json:"deviceId"`
	Severity string    `json:"severity"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}

func (n *Notifier) deliver(cfg store.Notifications, m Message) {
	if err := n.Send(context.Background(), cfg, m); err != nil {
		n.lg.Warn("notification failed", "err", err)
	}
}

// Send delivers one message to every configured channel.
func (n *Notifier) Send(ctx context.Context, cfg store.Notifications, m Message) error {
	var errs []string
	if cfg.NtfyURL != "" {
		title := fmt.Sprintf("RackLume: %s", m.Device)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, cfg.NtfyURL, strings.NewReader(m.Text))
		req.Header.Set("Title", title)
		prio := "default"
		tags := "information_source"
		switch m.Severity {
		case "critical":
			prio, tags = "urgent", "rotating_light"
		case "warning":
			prio, tags = "high", "warning"
		}
		if m.Event == "recovered" {
			prio, tags = "default", "white_check_mark"
		}
		req.Header.Set("Priority", prio)
		req.Header.Set("Tags", tags)
		if tok := n.st.Secrets().Get("notifications", "ntfyToken"); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if err := n.do(req); err != nil {
			errs = append(errs, "ntfy: "+err.Error())
		}
	}
	if cfg.WebhookURL != "" {
		b, _ := json.Marshal(m)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, cfg.WebhookURL, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if tok := n.st.Secrets().Get("notifications", "webhookAuth"); tok != "" {
			req.Header.Set("Authorization", tok)
		}
		if err := n.do(req); err != nil {
			errs = append(errs, "webhook: "+err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (n *Notifier) do(req *http.Request) error {
	resp, err := n.hc.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
