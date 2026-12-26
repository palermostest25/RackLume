// SPDX-License-Identifier: MIT

// Package web serves the RackLume API and the single-page wallboard/admin UI.
package web

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/palermostest25/RackLume/internal/alerts"
	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/store"
)

//go:embed all:dist
var distFS embed.FS

// Config for the HTTP server.
type Config struct {
	Version      string
	PulseVersion string
	TrustProxy   bool // honour X-Forwarded-* from a reverse proxy/tunnel
	SetupCode    string
}

// Server holds handler dependencies.
type Server struct {
	cfg       Config
	st        *store.Store
	eng       *engine.Engine
	notifier  *alerts.Notifier
	lg        *slog.Logger
	lim       *limiter
	setupCode string

	pmu   sync.Mutex
	pairs map[string]*pending

	dmu   sync.Mutex
	dseen map[string]time.Time
}

// New builds the server. If no admin exists yet a one-time setup code is
// generated (or taken from cfg.SetupCode), logged, and written to
// data/setup-code.txt so only someone with server access can claim it.
func New(cfg Config, st *store.Store, eng *engine.Engine, n *alerts.Notifier, lg *slog.Logger) *Server {
	s := &Server{cfg: cfg, st: st, eng: eng, notifier: n, lg: lg, lim: &limiter{fail: map[string][]time.Time{}}, pairs: map[string]*pending{}, dseen: map[string]time.Time{}}
	if st.Get().Admin == nil {
		s.setupCode = cfg.SetupCode
		if s.setupCode == "" {
			s.setupCode = randomCode(10)
		}
		_ = os.WriteFile(filepath.Join(st.Dir(), "setup-code.txt"), []byte(s.setupCode+"\n"), 0o600)
		lg.Warn("first-run setup required: open RackLume in a browser and enter this setup code", "setupCode", s.setupCode)
	}
	return s
}

func randomCode(n int) string {
	const a = "ACDEFGHJKLMNPQRTUVWXY34679"
	out := make([]byte, n)
	for i := range out {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(len(a))))
		out[i] = a[x.Int64()]
	}
	return string(out)
}

func (s *Server) clearSetupCode() {
	s.setupCode = ""
	_ = os.Remove(filepath.Join(s.st.Dir(), "setup-code.txt"))
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Public
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("POST /api/setup", s.handleSetup)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("POST /api/pair/start", s.handlePairStart)
	mux.HandleFunc("GET /api/pair/poll", s.handlePairPoll)
	mux.HandleFunc("GET /enroll.sh", s.handleEnrollScript)
	mux.HandleFunc("POST /api/enroll", s.handleEnroll)
	mux.HandleFunc("GET /tv", s.handleTVPage)
	mux.HandleFunc("GET /tv/racklume-tv.apk", s.handleTVApk)
	mux.HandleFunc("GET /api/tv/latest", s.handleTVLatest)
	mux.HandleFunc("GET /mobile", s.handleMobilePage)
	mux.HandleFunc("GET /mobile/racklume-mobile.apk", s.handleMobileApk)
	mux.HandleFunc("GET /mobile/racklume-ios.ipa", s.handleMobileIpa)
	mux.HandleFunc("GET /api/mobile/latest", s.handleMobileLatest)
	// Viewer (admin, paired display, or public view if enabled)
	mux.Handle("GET /api/view", s.viewer(s.handleView))
	mux.Handle("GET /api/status", s.viewer(s.handleStatus))
	mux.Handle("GET /api/stream", s.viewer(s.handleStream))
	mux.Handle("GET /api/devices/{id}", s.viewer(s.handleDevice))
	mux.Handle("POST /api/devices/{id}/cooler", s.admin(s.handleCooler))
	mux.Handle("PUT /api/devices/{id}/cooler/rule", s.admin(s.handleCoolerRule))
	mux.Handle("GET /api/temps", s.viewer(s.handleTemps))
	mux.Handle("GET /api/temps/export", s.viewer(s.handleTempsExport))
	// Admin
	mux.Handle("GET /api/admin/state", s.admin(s.handleAdminState))
	mux.Handle("PUT /api/admin/settings", s.admin(s.handleSettings))
	mux.Handle("PUT /api/admin/thermal", s.admin(s.handleThermalSettings))
	mux.Handle("POST /api/admin/password", s.admin(s.handlePassword))
	mux.Handle("POST /api/admin/integrations", s.admin(s.handleIntegrationSave))
	mux.Handle("PUT /api/admin/integrations/{id}", s.admin(s.handleIntegrationSave))
	mux.Handle("DELETE /api/admin/integrations/{id}", s.admin(s.handleIntegrationDelete))
	mux.Handle("POST /api/admin/integrations-test", s.admin(s.handleIntegrationTest))
	mux.Handle("PUT /api/admin/devices/{id}/override", s.admin(s.handleOverride))
	mux.Handle("PUT /api/admin/boards", s.admin(s.handleBoards))
	mux.Handle("POST /api/admin/boards/{id}/reset", s.admin(s.handleBoardReset))
	mux.Handle("GET /api/admin/export", s.admin(s.handleExport))
	mux.Handle("POST /api/admin/import", s.admin(s.handleImport))
	mux.Handle("POST /api/admin/displays/pair", s.admin(s.handlePairApprove))
	mux.Handle("PUT /api/admin/displays/{id}", s.admin(s.handleDisplayUpdate))
	mux.Handle("DELETE /api/admin/displays/{id}", s.admin(s.handleDisplayDelete))
	mux.Handle("POST /api/admin/displays/{id}/command", s.admin(s.handleDisplayCommand))
	mux.Handle("GET /api/admin/displays/{id}/screenshot", s.admin(s.handleDisplayScreenshot))
	mux.Handle("PUT /api/admin/notifications", s.admin(s.handleNotifications))
	mux.Handle("PUT /api/admin/racks", s.admin(s.handleRacks))
	mux.Handle("PUT /api/admin/links", s.admin(s.handleLinks))
	mux.Handle("PUT /api/admin/agent", s.admin(s.handleAgentSettings))
	mux.Handle("POST /api/admin/enrollments", s.admin(s.handleEnrollCreate))
	mux.Handle("DELETE /api/admin/enrollments/{id}", s.admin(s.handleEnrollDelete))
	mux.Handle("POST /api/admin/notifications/test", s.admin(s.handleNotifyTest))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, 404, "not found") })
	mux.Handle("/", s.static())
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			// CSRF: state-changing API calls must carry a custom header
			// (impossible cross-site without a CORS preflight, which we never
			// grant) and, when present, a same-origin Origin.
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				if r.Header.Get("X-RackLume") != "1" {
					writeErr(w, 403, "missing X-RackLume header")
					return
				}
				if o := r.Header.Get("Origin"); o != "" && !sameOrigin(o, r, s.cfg.TrustProxy) {
					writeErr(w, 403, "cross-origin request refused")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(origin string, r *http.Request, trust bool) bool {
	host := r.Host
	if trust {
		if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
			host = fh
		}
	}
	o := strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
	return strings.EqualFold(o, host)
}

func (s *Server) viewer(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.who(r) == nil {
			writeErr(w, 401, "sign in or pair this display")
			return
		}
		h(w, r)
	})
}

func (s *Server) admin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.who(r)
		if p == nil || (p.Role != "admin") {
			if p != nil {
				writeErr(w, 403, "administrator only")
				return
			}
			writeErr(w, 401, "sign in required")
			return
		}
		h(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	v := s.eng.View()
	failed := 0
	for _, in := range v.Integrations {
		if in.Enabled && in.LastError != "" {
			failed++
		}
	}
	writeJSON(w, 200, map[string]any{"status": "ok", "version": s.cfg.Version, "integrations": len(v.Integrations), "failingIntegrations": failed, "devices": len(v.Devices), "viewAt": v.At})
}

func (s *Server) static() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" {
			if f, err := sub.Open(p); err == nil {
				st, _ := f.Stat()
				f.Close()
				if st != nil && !st.IsDir() {
					if strings.HasPrefix(p, "assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					}
					files.ServeHTTP(w, r)
					return
				}
			}
		}
		// SPA fallback
		f, err := sub.Open("index.html")
		if err != nil {
			// Built without the web UI (plain `go build`): the API still works.
			http.Error(w, "RackLume web UI is not built into this binary. Run `cd web && npm ci && npm run build` before `go build`, or use the container image.", 503)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		io.Copy(w, f)
	})
}

// --- helpers --------------------------------------------------------------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, 413, "request too large")
		} else {
			writeErr(w, 400, "invalid JSON: "+err.Error())
		}
		return false
	}
	return true
}

func respond(w http.ResponseWriter, err error) {
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
