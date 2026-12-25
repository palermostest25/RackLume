// SPDX-License-Identifier: MIT

package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/palermostest25/RackLume/internal/store"
)

// ---- racks -----------------------------------------------------------------

var slotStyles = map[string]bool{"": true, "server": true, "storage": true, "switch": true, "router": true, "ups": true, "pdu": true, "patch": true, "shelf": true, "blank": true, "other": true}

func validateRacks(rs []store.Rack) error {
	if len(rs) == 0 {
		return errors.New("keep at least one rack")
	}
	ids := map[string]bool{}
	for i := range rs {
		r := &rs[i]
		r.Name = strings.TrimSpace(r.Name)
		if r.ID == "" || ids[r.ID] {
			return fmt.Errorf("rack %q needs a unique id", r.Name)
		}
		ids[r.ID] = true
		if r.Units < 1 || r.Units > 60 {
			return fmt.Errorf("%s: height must be 1–60U", r.Name)
		}
		used := make([]string, r.Units+1)
		for j := range r.Slots {
			sl := &r.Slots[j]
			if sl.ID == "" {
				sl.ID = store.NewID("slot")
			}
			if sl.Height < 1 {
				sl.Height = 1
			}
			if !slotStyles[sl.Style] {
				return fmt.Errorf("unknown style %q", sl.Style)
			}
			if sl.DeviceID == "" && strings.TrimSpace(sl.Label) == "" {
				return errors.New("each rack item needs a device or a label")
			}
			if sl.U < 1 || sl.U+sl.Height-1 > r.Units {
				return fmt.Errorf("%s: %s does not fit at U%d", r.Name, firstNonEmpty(sl.Label, sl.DeviceID), sl.U)
			}
			for u := sl.U; u < sl.U+sl.Height; u++ {
				if used[u] != "" {
					return fmt.Errorf("%s: U%d is used by both %s and %s", r.Name, u, used[u], firstNonEmpty(sl.Label, sl.DeviceID))
				}
				used[u] = firstNonEmpty(sl.Label, sl.DeviceID)
			}
		}
	}
	return nil
}

func (s *Server) handleRacks(w http.ResponseWriter, r *http.Request) {
	var in []store.Rack
	if !readJSON(w, r, &in) {
		return
	}
	if err := validateRacks(in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	respond(w, s.st.Update(func(st *store.State) error { st.Racks = in; return nil }))
}

// ---- links -----------------------------------------------------------------

func (s *Server) handleLinks(w http.ResponseWriter, r *http.Request) {
	var in []store.Link
	if !readJSON(w, r, &in) {
		return
	}
	if len(in) > 24 {
		writeErr(w, 400, "at most 24 links")
		return
	}
	for i := range in {
		in[i].Label = strings.TrimSpace(in[i].Label)
		u, err := url.Parse(strings.TrimSpace(in[i].URL))
		if in[i].Label == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, 400, fmt.Sprintf("link %d needs a label and an http(s) URL", i+1))
			return
		}
		in[i].URL = u.String()
	}
	respond(w, s.st.Update(func(st *store.State) error { st.Links = in; return nil }))
}

// ---- enrollment ("Add a server") -------------------------------------------

const enrollTTL = 2 * time.Hour

var slugRe = regexp.MustCompile(`[^a-z0-9-]+`)

func slugify(name string) string {
	s := slugRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	s = strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(s, "-"), "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	return s
}

func hashCode(c string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(c))))
	return hex.EncodeToString(sum[:])
}

func newEnrollCode() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	out := make([]byte, 0, 14)
	for i, v := range b {
		if i == 4 || i == 8 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(v)%len(alphabet)])
	}
	return string(out)
}

// agentSettings is what the "Add a server" page needs to work.
func (s *Server) agentReady(st *store.State) (string, bool) {
	u := firstNonEmpty(st.Settings.AgentPulseURL, st.Settings.PulsePublicURL)
	return u, u != "" && s.st.Secrets().Has("agent", "pulseToken")
}

func (s *Server) handleAgentSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PulseURL string  `json:"pulseUrl"`
		Token    *string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.PulseURL = strings.TrimRight(strings.TrimSpace(in.PulseURL), "/")
	if in.PulseURL != "" {
		if u, err := url.Parse(in.PulseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, 400, "Pulse URL must be http(s)://host:port")
			return
		}
	}
	if in.Token != nil {
		if err := s.st.Secrets().Set("agent", "pulseToken", strings.TrimSpace(*in.Token)); err != nil {
			respond(w, err)
			return
		}
	}
	respond(w, s.st.Update(func(st *store.State) error { st.Settings.AgentPulseURL = in.PulseURL; return nil }))
}

func baseURL(r *http.Request, trust bool) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if trust {
		if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
			scheme = p
		}
		if h := r.Header.Get("X-Forwarded-Host"); h != "" {
			host = h
		}
	}
	return scheme + "://" + host
}

func (s *Server) handleEnrollCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Docker bool   `json:"docker"`
		RackID string `json:"rackId"`
		U      int    `json:"u"`
		Height int    `json:"height"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	slug := slugify(in.Name)
	if in.Name == "" || slug == "" || len(in.Name) > 60 {
		writeErr(w, 400, "give the server a name (letters or numbers, up to 60 characters)")
		return
	}
	switch in.Kind {
	case "server", "proxmox", "docker", "storage":
	default:
		in.Kind = "server"
	}
	st := s.st.Get()
	if _, ok := s.agentReady(st); !ok {
		writeErr(w, 409, "set the Pulse agent URL and token first (Add a server → Settings)")
		return
	}
	if in.U > 0 {
		if in.Height < 1 {
			in.Height = 1
		}
		var rk *store.Rack
		for i := range st.Racks {
			if st.Racks[i].ID == in.RackID {
				rk = &st.Racks[i]
			}
		}
		if rk == nil {
			writeErr(w, 400, "unknown rack")
			return
		}
		test := *rk
		test.Slots = append(append([]store.RackSlot(nil), rk.Slots...), store.RackSlot{ID: "new", Label: in.Name, U: in.U, Height: in.Height})
		if err := validateRacks([]store.Rack{test}); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	code := newEnrollCode()
	e := store.Enrollment{ID: store.NewID("enr"), CodeHash: hashCode(code), Name: in.Name, Hostname: slug, Kind: in.Kind,
		Docker: in.Docker || in.Kind == "docker", RackID: in.RackID, U: in.U, Height: in.Height, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(enrollTTL)}
	if err := s.st.Update(func(st *store.State) error { st.Enrollments = append(st.Enrollments, e); return nil }); err != nil {
		respond(w, err)
		return
	}
	base := baseURL(r, s.cfg.TrustProxy)
	cmd := fmt.Sprintf("curl -fsSL %s/enroll.sh | sudo sh -s -- %s", base, code)
	writeJSON(w, 200, map[string]any{"id": e.ID, "code": code, "command": cmd, "expiresAt": e.ExpiresAt, "hostname": slug})
}

func (s *Server) handleEnrollDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	respond(w, s.st.Update(func(st *store.State) error {
		keep := st.Enrollments[:0]
		for _, e := range st.Enrollments {
			if e.ID != id {
				keep = append(keep, e)
			}
		}
		st.Enrollments = keep
		return nil
	}))
}

// handleEnroll is called by enroll.sh on the new host. It exchanges a valid,
// unused code for the Pulse agent settings, records the chosen display name
// and (optionally) reserves the rack position.
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.cfg.TrustProxy)
	if s.lim.blocked(ip) {
		writeErr(w, 429, "too many attempts; wait a few minutes")
		return
	}
	var in struct {
		Code     string `json:"code"`
		Hostname string `json:"hostname"`
		Docker   bool   `json:"docker"`
		Proxmox  bool   `json:"proxmox"`
		OS       string `json:"os"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	h := hashCode(in.Code)
	var got *store.Enrollment
	err := s.st.Update(func(st *store.State) error {
		for i := range st.Enrollments {
			e := &st.Enrollments[i]
			if e.CodeHash != h {
				continue
			}
			if !e.UsedAt.IsZero() {
				return errors.New("this code was already used; create a new one in RackLume")
			}
			if time.Now().After(e.ExpiresAt) {
				return errors.New("this code has expired; create a new one in RackLume")
			}
			e.UsedAt, e.UsedFrom, e.Reported = time.Now(), ip, slugify(in.Hostname)
			if in.Docker {
				e.Docker = true
			}
			st.NameClaims[e.Hostname] = e.Name
			if e.U > 0 {
				for ri := range st.Racks {
					if st.Racks[ri].ID == e.RackID {
						st.Racks[ri].Slots = append(st.Racks[ri].Slots, store.RackSlot{ID: store.NewID("slot"), DeviceID: "host:" + e.Hostname, Label: e.Name, Style: styleFor(e.Kind), U: e.U, Height: e.Height})
						if validateRacks([]store.Rack{st.Racks[ri]}) != nil {
							st.Racks[ri].Slots = st.Racks[ri].Slots[:len(st.Racks[ri].Slots)-1] // position taken since; skip
						}
					}
				}
			}
			c := *e
			got = &c
			return nil
		}
		return errInvalidCode
	})
	if err != nil {
		if errors.Is(err, errInvalidCode) {
			s.lim.failed(ip)
			writeErr(w, 403, "unknown enrollment code")
			return
		}
		writeErr(w, 409, err.Error())
		return
	}
	st := s.st.Get()
	pulseURL, _ := s.agentReady(st)
	token := s.st.Secrets().Get("agent", "pulseToken")
	s.lg.Info("server enrolled", "name", got.Name, "hostname", got.Hostname, "from", ip)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	docker := "0"
	if got.Docker {
		docker = "1"
	}
	// Plain KEY=value lines: trivially parsed by POSIX sh without jq. Every
	// value is restricted to a shell-safe character set.
	fmt.Fprintf(w, "PULSE_URL=%s\nAGENT_TOKEN=%s\nAGENT_HOSTNAME=%s\nENABLE_DOCKER=%s\nDISPLAY_NAME=%s\n",
		shellSafe(pulseURL), shellSafe(token), got.Hostname, docker, shellSafe(got.Name))
}

var errInvalidCode = errors.New("invalid code")

func styleFor(kind string) string {
	switch kind {
	case "storage":
		return "storage"
	}
	return "server"
}

func shellSafe(s string) string {
	return regexp.MustCompile(`[^A-Za-z0-9 ._:/@+=,-]`).ReplaceAllString(s, "")
}

func (s *Server) handleEnrollScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, strings.ReplaceAll(enrollScript, "@@RACKLUME@@", baseURL(r, s.cfg.TrustProxy)))
}

// ---- Google TV app -----------------------------------------------------------

func (s *Server) tvDir() string {
	if d := os.Getenv("RACKLUME_TV_DIR"); d != "" {
		return d
	}
	return filepath.Join(s.st.Dir(), "tv")
}

type tvRelease struct {
	VersionCode int    `json:"versionCode"`
	VersionName string `json:"versionName"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
}

func (s *Server) tvRelease() (*tvRelease, string) {
	dir := s.tvDir()
	apk := filepath.Join(dir, "racklume-tv.apk")
	fi, err := os.Stat(apk)
	if err != nil {
		return nil, ""
	}
	rel := &tvRelease{Size: fi.Size()}
	if b, err := os.ReadFile(filepath.Join(dir, "release.json")); err == nil {
		_ = json.Unmarshal(b, rel)
	}
	rel.Size = fi.Size()
	return rel, apk
}

func (s *Server) handleTVLatest(w http.ResponseWriter, r *http.Request) {
	rel, _ := s.tvRelease()
	if rel == nil {
		writeErr(w, 404, "no TV app is published on this server")
		return
	}
	writeJSON(w, 200, rel)
}

func (s *Server) handleTVApk(w http.ResponseWriter, r *http.Request) {
	_, path := s.tvRelease()
	if path == "" {
		http.Error(w, "The RackLume TV app has not been published on this server.", 404)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="racklume-tv.apk"`)
	http.ServeFile(w, r, path)
}

func (s *Server) handleTVPage(w http.ResponseWriter, r *http.Request) {
	rel, _ := s.tvRelease()
	base := baseURL(r, s.cfg.TrustProxy)
	ver := "not published yet"
	if rel != nil {
		ver = firstNonEmpty(rel.VersionName, "available")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, tvPage, ver, base, base)
}

// ---- Mobile apps (Android APK & iOS IPA) -----------------------------------

func (s *Server) mobileDir() string {
	if d := os.Getenv("RACKLUME_MOBILE_DIR"); d != "" {
		return d
	}
	return filepath.Join(s.st.Dir(), "mobile")
}

type iosRelease struct {
	VersionName string `json:"versionName,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size"`
}

type mobileRelease struct {
	VersionCode int         `json:"versionCode"`
	VersionName string      `json:"versionName"`
	SHA256      string      `json:"sha256"`
	Size        int64       `json:"size"`
	IOS         *iosRelease `json:"ios,omitempty"`
}

func (s *Server) mobileRelease() (*mobileRelease, string, string) {
	dir := s.mobileDir()
	apk := filepath.Join(dir, "racklume-mobile.apk")
	ipa := filepath.Join(dir, "racklume-ios.ipa")
	apkFi, apkErr := os.Stat(apk)
	ipaFi, ipaErr := os.Stat(ipa)
	if apkErr != nil && ipaErr != nil {
		return nil, "", ""
	}
	rel := &mobileRelease{}
	if b, err := os.ReadFile(filepath.Join(dir, "release.json")); err == nil {
		_ = json.Unmarshal(b, rel)
	}
	apkPath, ipaPath := "", ""
	if apkErr == nil {
		rel.Size = apkFi.Size()
		apkPath = apk
	}
	if ipaErr == nil {
		if rel.IOS == nil {
			rel.IOS = &iosRelease{}
		}
		if rel.IOS.VersionName == "" {
			rel.IOS.VersionName = rel.VersionName
		}
		rel.IOS.Size = ipaFi.Size()
		ipaPath = ipa
	}
	return rel, apkPath, ipaPath
}

func (s *Server) handleMobileLatest(w http.ResponseWriter, r *http.Request) {
	rel, _, _ := s.mobileRelease()
	if rel == nil {
		writeErr(w, 404, "no mobile app is published on this server")
		return
	}
	writeJSON(w, 200, rel)
}

func (s *Server) handleMobileApk(w http.ResponseWriter, r *http.Request) {
	_, path, _ := s.mobileRelease()
	if path == "" {
		http.Error(w, "The RackLume Android app has not been published on this server.", 404)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="racklume-mobile.apk"`)
	http.ServeFile(w, r, path)
}

func (s *Server) handleMobileIpa(w http.ResponseWriter, r *http.Request) {
	_, _, path := s.mobileRelease()
	if path == "" {
		http.Error(w, "The RackLume iOS app has not been published on this server.", 404)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="racklume-ios.ipa"`)
	http.ServeFile(w, r, path)
}

func (s *Server) handleMobilePage(w http.ResponseWriter, r *http.Request) {
	rel, apkPath, ipaPath := s.mobileRelease()
	base := baseURL(r, s.cfg.TrustProxy)
	ver := "not published yet"
	if rel != nil {
		ver = firstNonEmpty(rel.VersionName, "available")
	}
	var btns strings.Builder
	if apkPath != "" {
		btns.WriteString(`<a class="btn" href="/mobile/racklume-mobile.apk">Download Android APK</a> `)
	}
	if ipaPath != "" {
		btns.WriteString(`<a class="btn sec" href="/mobile/racklume-ios.ipa">Download iOS IPA</a> `)
	}
	btns.WriteString(`<a class="btn sec" href="/">Open web dashboard</a>`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, mobilePage, ver, btns.String(), base, base)
}

const mobilePage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>RackLume Mobile</title><style>
body{font:16px/1.5 system-ui,sans-serif;background:#0b0d10;color:#e7e9ee;max-width:46rem;margin:2.5rem auto;padding:0 1.25rem}
h1{font-size:1.6rem;margin:0 0 .25rem}h2{font-size:1.15rem;margin:1.6rem 0 .45rem}
code,kbd{background:#181c22;padding:.12rem .38rem;border-radius:4px;font-size:.92em}
.btns{display:flex;flex-wrap:wrap;gap:.6rem;margin:.9rem 0 1.2rem}
a.btn{display:inline-block;background:#3fb8a8;color:#081012;padding:.72rem 1.1rem;border-radius:8px;text-decoration:none;font-weight:600}
a.btn.sec{background:#181c22;color:#e7e9ee;border:1px solid #2b313c}
li{margin:.38rem 0}.muted{color:#949ba8}</style></head><body>
<h1>RackLume Mobile</h1><p class="muted">Version: %s</p>
<div class="btns">%s</div>
<h2>Android</h2><ol>
<li>Download <code>racklume-mobile.apk</code> above and tap it to install (allow your browser to install unknown apps if prompted).</li>
<li>Open <b>RackLume</b>. It finds your server on Wi-Fi automatically (or enter <code>%s</code>).</li>
<li>Sign in with your administrator password, or tap <b>Pair as display</b> and approve the six-character code under <b>Administration → Displays</b>.</li>
<li>New Android releases published on this server are offered in <b>Settings → Check for updates</b>.</li></ol>
<h2>iPhone / iPad (iOS)</h2><ol>
<li>If an unsigned <code>racklume-ios.ipa</code> is listed above, sideload it with <b>AltStore</b>, <b>SideStore</b>, or <b>Sideloadly</b> — or open <code>ios/RackLume.xcodeproj</code> in Xcode on macOS and press <b>Run</b> with your Apple ID signing team.</li>
<li>Allow <b>Local Network</b> access on first launch so RackLume can find your server and stream live telemetry.</li></ol>
<p class="muted">Server: %s</p></body></html>`

const tvPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>RackLume for Google TV</title><style>
body{font:16px/1.5 system-ui,sans-serif;background:#0b0d0e;color:#e7e3d8;max-width:46rem;margin:3rem auto;padding:0 1.25rem}
h1{font-size:1.6rem;margin:0 0 .25rem}code,kbd{background:#1b1f21;padding:.1rem .35rem;border-radius:4px}
a.btn{display:inline-block;background:#f2a93b;color:#111;padding:.7rem 1.1rem;border-radius:6px;text-decoration:none;font-weight:600;margin:.5rem 0 1rem}
li{margin:.35rem 0}.muted{color:#9a978e}</style></head><body>
<h1>RackLume for Google TV</h1><p class="muted">Version: %s</p>
<a class="btn" href="/tv/racklume-tv.apk">Download racklume-tv.apk</a>
<h2>Install on the TV</h2><ol>
<li>Install <b>Downloader</b> (by AFTVnews) from the Play Store and allow it to <b>install unknown apps</b> (Settings → Apps → Security &amp; restrictions).</li>
<li>In Downloader, enter <code>%s/tv/racklume-tv.apk</code> and install.</li>
<li>Open <b>RackLume</b> from the Apps row. It finds this server on the network by itself (or type the address), then shows a six-character code: approve it under <b>Administration → Displays</b>.</li>
<li>When it asks, allow <b>Display over other apps</b>. That is what lets the wall come back on its own when the TV wakes or restarts.</li></ol>
<h2>Using it</h2><p>The D-pad moves between tiles, <kbd>OK</kbd> opens a device, <kbd>Back</kbd> closes it. <kbd>Back</kbd> on the wall itself opens the app menu: reload, change server, come back on wake, keep the screen on, check for updates. New versions published on this server are offered by the app itself.</p>
<p>The TV dims and sleeps on its own schedule (<b>Settings → System → Energy</b>). Wake it with the remote and RackLume comes back by itself. To keep the wall on permanently instead, choose <b>Keep the screen on</b> in the app menu.</p>
<h2>No permission screen?</h2><p>Some Google TV builds hide <b>Display over other apps</b>. With developer options and network debugging on (Settings → System → About → press <b>Android TV OS build</b> 7 times), from a computer: <code>adb connect TV-IP &amp;&amp; adb shell appops set app.racklume.tv SYSTEM_ALERT_WINDOW allow</code></p>
<p class="muted">Server: %s</p></body></html>`

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
