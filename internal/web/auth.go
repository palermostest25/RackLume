// SPDX-License-Identifier: MIT

package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/palermostest25/RackLume/internal/store"
)

const (
	sessionCookie = "rl_session"
	pairCookie    = "rl_pair"
	adminTTL      = 30 * 24 * time.Hour
	displayTTL    = 400 * 24 * time.Hour
)

type principal struct {
	Role      string // admin | display | public
	DisplayID string
}

func token() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashTok(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

func (s *Server) secureCookies(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, role, displayID string, ttl time.Duration) error {
	t := token()
	err := s.st.Update(func(st *store.State) error {
		st.Sessions = append(st.Sessions, store.Session{TokenHash: hashTok(t), Role: role, DisplayID: displayID, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(ttl)})
		st.Sessions = pruneSessions(st.Sessions, time.Now())
		return nil
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: t, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secureCookies(r), MaxAge: int(ttl.Seconds())})
	return nil
}

const maxAdminSessions = 200

// pruneSessions drops expired sessions and bounds the administrator ones,
// oldest first. Display sessions are bounded by approval and always kept:
// signing in often must not disconnect a TV or Home Assistant.
func pruneSessions(in []store.Session, now time.Time) []store.Session {
	admins := 0
	for _, ss := range in {
		if ss.Role == "admin" && ss.ExpiresAt.After(now) {
			admins++
		}
	}
	var out []store.Session
	for _, ss := range in {
		if !ss.ExpiresAt.After(now) {
			continue
		}
		if ss.Role == "admin" {
			if admins--; admins >= maxAdminSessions {
				continue
			}
		}
		out = append(out, ss)
	}
	return out
}

func (s *Server) who(r *http.Request) *principal {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		h := hashTok(c.Value)
		st := s.st.Get()
		for _, ss := range st.Sessions {
			if subtle.ConstantTimeCompare([]byte(ss.TokenHash), []byte(h)) == 1 && ss.ExpiresAt.After(time.Now()) {
				if ss.Role == "display" {
					ok := false
					for _, d := range st.Displays {
						if d.ID == ss.DisplayID {
							ok = true
						}
					}
					if !ok {
						return nil // display revoked
					}
				}
				return &principal{Role: ss.Role, DisplayID: ss.DisplayID}
			}
		}
	}
	if s.st.Get().Settings.PublicView {
		return &principal{Role: "public"}
	}
	return nil
}

// --- login rate limiting -------------------------------------------------

type limiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-5 * time.Minute)
	var keep []time.Time
	for _, t := range l.fail[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.fail[ip] = keep
	return len(keep) >= 8
}

func (l *limiter) failed(ip string) {
	l.mu.Lock()
	l.fail[ip] = append(l.fail[ip], time.Now())
	l.mu.Unlock()
}

func clientIP(r *http.Request, trust bool) string {
	if trust {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			return strings.TrimSpace(strings.Split(f, ",")[0])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// --- handlers --------------------------------------------------------------

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	p := s.who(r)
	out := map[string]any{
		"setupRequired": st.Admin == nil,
		"siteName":      st.Settings.SiteName,
		"theme":         st.Settings.Theme,
		"version":       s.cfg.Version,
	}
	if p != nil {
		out["role"] = p.Role
		out["displayId"] = p.DisplayID
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SetupCode string `json:"setupCode"`
		Username  string `json:"username"`
		Password  string `json:"password"`
		SiteName  string `json:"siteName"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if s.st.Get().Admin != nil {
		writeErr(w, 409, "setup already completed")
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.SetupCode)), []byte(s.setupCode)) != 1 {
		s.lim.failed(clientIP(r, s.cfg.TrustProxy))
		writeErr(w, 403, "setup code is incorrect — find it in the RackLume log or data/setup-code.txt")
		return
	}
	if err := validPassword(in.Password); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	user := strings.TrimSpace(in.Username)
	if user == "" {
		user = "admin"
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	err := s.st.Update(func(st *store.State) error {
		if st.Admin != nil {
			return errors.New("setup already completed")
		}
		st.Admin = &store.Admin{Username: user, PasswordHash: string(hash), CreatedAt: time.Now()}
		if n := strings.TrimSpace(in.SiteName); n != "" {
			st.Settings.SiteName = n
		}
		return nil
	})
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.clearSetupCode()
	_ = s.setSession(w, r, "admin", "", adminTTL)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func validPassword(p string) error {
	if len(p) < 10 {
		return errors.New("password must be at least 10 characters")
	}
	if len(p) > 72 {
		return errors.New("password must be at most 72 bytes")
	}
	return nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.cfg.TrustProxy)
	if s.lim.blocked(ip) {
		writeErr(w, 429, "too many attempts; wait a few minutes")
		return
	}
	var in struct{ Username, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	a := s.st.Get().Admin
	if a == nil {
		writeErr(w, 409, "setup required")
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.Username)), []byte(a.Username)) == 1
	pwErr := bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(in.Password))
	if !userOK || pwErr != nil {
		s.lim.failed(ip)
		s.lg.Warn("failed login", "ip", ip)
		writeErr(w, 401, "incorrect username or password")
		return
	}
	if err := s.setSession(w, r, "admin", "", adminTTL); err != nil {
		writeErr(w, 500, "could not create session")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		h := hashTok(c.Value)
		_ = s.st.Update(func(st *store.State) error {
			var keep []store.Session
			for _, ss := range st.Sessions {
				if ss.TokenHash != h {
					keep = append(keep, ss)
				}
			}
			st.Sessions = keep
			return nil
		})
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, New string }
	if !readJSON(w, r, &in) {
		return
	}
	a := s.st.Get().Admin
	if a == nil || bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(in.Current)) != nil {
		writeErr(w, 403, "current password is incorrect")
		return
	}
	if err := validPassword(in.New); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.New), 12)
	_ = s.st.Update(func(st *store.State) error {
		st.Admin.PasswordHash = string(hash)
		// Sign out other admin sessions; keep displays paired.
		var keep []store.Session
		for _, ss := range st.Sessions {
			if ss.Role != "admin" {
				keep = append(keep, ss)
			}
		}
		st.Sessions = keep
		return nil
	})
	_ = s.setSession(w, r, "admin", "", adminTTL)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// --- display pairing ------------------------------------------------------

type pending struct {
	Code      string
	Secret    string // hash of cookie value
	IP, UA    string
	Expires   time.Time
	DisplayID string // set on approval
}

const codeAlphabet = "ACDEFGHJKLMNPQRTUVWXY34679" // no 0/O, 1/I, 5/S, 8/B, 2/Z

func pairCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	out := make([]byte, 6)
	for i := range b {
		out[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(out)
}

func (s *Server) handlePairStart(w http.ResponseWriter, r *http.Request) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	now := time.Now()
	for k, p := range s.pairs {
		if p.Expires.Before(now) {
			delete(s.pairs, k)
		}
	}
	if len(s.pairs) > 20 {
		writeErr(w, 429, "too many pending pairings")
		return
	}
	// Reuse an existing pending pairing for this browser.
	if c, err := r.Cookie(pairCookie); err == nil {
		for _, p := range s.pairs {
			if p.Secret == hashTok(c.Value) && p.DisplayID == "" {
				writeJSON(w, 200, map[string]any{"code": p.Code, "expiresIn": int(time.Until(p.Expires).Seconds())})
				return
			}
		}
	}
	sec := token()
	p := &pending{Code: pairCode(), Secret: hashTok(sec), IP: clientIP(r, s.cfg.TrustProxy), UA: trunc(r.UserAgent(), 160), Expires: now.Add(15 * time.Minute)}
	s.pairs[p.Code] = p
	http.SetCookie(w, &http.Cookie{Name: pairCookie, Value: sec, Path: "/api/pair", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: s.secureCookies(r), MaxAge: 900})
	writeJSON(w, 200, map[string]any{"code": p.Code, "expiresIn": 900})
}

func (s *Server) handlePairPoll(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(pairCookie)
	if err != nil {
		writeJSON(w, 200, map[string]any{"paired": false, "expired": true})
		return
	}
	h := hashTok(c.Value)
	s.pmu.Lock()
	var hit *pending
	for k, p := range s.pairs {
		if p.Secret == h {
			hit = p
			if p.DisplayID != "" || p.Expires.Before(time.Now()) {
				delete(s.pairs, k)
			}
		}
	}
	s.pmu.Unlock()
	if hit == nil || hit.Expires.Before(time.Now()) {
		writeJSON(w, 200, map[string]any{"paired": false, "expired": true})
		return
	}
	if hit.DisplayID == "" {
		writeJSON(w, 200, map[string]any{"paired": false})
		return
	}
	if err := s.setSession(w, r, "display", hit.DisplayID, displayTTL); err != nil {
		writeErr(w, 500, "could not create display session")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: pairCookie, Value: "", Path: "/api/pair", MaxAge: -1})
	writeJSON(w, 200, map[string]any{"paired": true})
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
