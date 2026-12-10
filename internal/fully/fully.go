// SPDX-License-Identifier: MIT

// Package fully talks to Fully Kiosk Browser's Remote Administration REST
// interface (requires Fully PLUS, enabled on the TV, reachable on the LAN).
// Only an allow-list of display commands is exposed; arbitrary commands,
// app installs and settings changes are not.
//
// Fully's API takes the admin password as a query parameter by design, so
// requests are made server-side only and the URL is never logged.
package fully

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Allowed maps RackLume command names to Fully cmd values.
var Allowed = map[string]string{
	"loadStart":  "loadStartURL",
	"screenOn":   "screenOn",
	"screenOff":  "screenOff",
	"foreground": "toForeground",
	"reload":     "loadStartURL",
}

// Info is the subset of deviceInfo RackLume displays.
type Info struct {
	DeviceName     string `json:"deviceName"`
	DeviceModel    string `json:"deviceModel"`
	AndroidVer     string `json:"androidVersion"`
	AppVersion     string `json:"appVersionName"`
	ScreenOn       *bool  `json:"screenOn"`
	IsInForeground *bool  `json:"isInForeground"`
	CurrentPage    string `json:"currentPage"`
	BatteryLevel   *int   `json:"batteryLevel"`
	IP4            string `json:"ip4"`
}

var hc = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func build(base, password, cmd string, extra url.Values) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/") + "/")
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("Fully URL must be http://tv-address:2323")
	}
	q := url.Values{"cmd": {cmd}, "type": {"json"}, "password": {password}}
	for k, v := range extra {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// DeviceInfo reads status.
func DeviceInfo(ctx context.Context, base, password string) (*Info, error) {
	s, err := build(base, password, "deviceInfo", nil)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, errors.New("TV not reachable (screen off, standby or Fully remote admin disabled?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Fully returned HTTP %d", resp.StatusCode)
	}
	var in Info
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, errors.New("unexpected Fully response (wrong password?)")
	}
	return &in, nil
}

// Command runs one allow-listed command and confirms with deviceInfo.
func Command(ctx context.Context, base, password, name string) (*Info, error) {
	cmd, ok := Allowed[name]
	if !ok {
		return nil, fmt.Errorf("command %q not supported", name)
	}
	s, err := build(base, password, cmd, nil)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, errors.New("TV not reachable")
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Fully returned HTTP %d", resp.StatusCode)
	}
	time.Sleep(1500 * time.Millisecond)
	// Confirm state instead of assuming success.
	return DeviceInfo(ctx, base, password)
}

// Screenshot fetches a PNG (may omit protected content of other apps).
func Screenshot(ctx context.Context, base, password string) ([]byte, error) {
	s, err := build(base, password, "getScreenshot", nil)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, errors.New("TV not reachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return nil, errors.New("screenshot unavailable")
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}
