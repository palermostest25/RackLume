// SPDX-License-Identifier: MIT

// Package httpx builds HTTP clients with explicit, reviewable TLS trust:
// system roots, an operator-supplied CA, or a pinned leaf fingerprint for
// self-signed appliances (Proxmox, BMCs). Blanket verification bypass is only
// available as an explicit per-integration opt-in and is labelled as such.
package httpx

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// TLSOptions are the common trust settings for HTTPS integrations.
type TLSOptions struct {
	CAPEM       string `json:"caPem,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"` // SHA-256 of leaf cert, hex with or without colons
	Insecure    bool   `json:"insecure,omitempty"`
}

// Client returns an HTTP client honouring opts.
func Client(opts TLSOptions, timeout time.Duration) (*http.Client, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	switch {
	case opts.Fingerprint != "":
		want := normFP(opts.Fingerprint)
		if len(want) != 64 {
			return nil, errors.New("fingerprint must be a SHA-256 hex digest")
		}
		// Pinning replaces chain validation: the leaf must match exactly.
		cfg.InsecureSkipVerify = true
		cfg.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no peer certificate")
			}
			sum := sha256.Sum256(raw[0])
			if hex.EncodeToString(sum[:]) != want {
				return fmt.Errorf("certificate fingerprint mismatch")
			}
			return nil
		}
	case opts.CAPEM != "":
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(opts.CAPEM)) {
			return nil, errors.New("CA certificate is not valid PEM")
		}
		cfg.RootCAs = pool
	case opts.Insecure:
		cfg.InsecureSkipVerify = true
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = cfg
	tr.MaxIdleConnsPerHost = 4
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		// Follow only same-origin redirects (e.g. iLO's /Systems → /Systems/):
		// credentials are never forwarded to another host or scheme.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}, nil
}

func normFP(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, ":", "")
	return strings.TrimPrefix(s, "sha256=")
}
