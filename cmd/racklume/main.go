// SPDX-License-Identifier: MIT

// Command racklume is the RackLume server: a wallboard and device-health
// service built on Pulse plus direct adapters (NUT, SNMP, Redfish, HTTP).
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/palermostest25/RackLume/internal/alerts"
	"github.com/palermostest25/RackLume/internal/engine"
	"github.com/palermostest25/RackLume/internal/store"
	"github.com/palermostest25/RackLume/internal/web"

	// Adapters register themselves.
	_ "github.com/palermostest25/RackLume/internal/sources/checkmk"
	_ "github.com/palermostest25/RackLume/internal/sources/fancontrol"
	_ "github.com/palermostest25/RackLume/internal/sources/httpsensor"
	_ "github.com/palermostest25/RackLume/internal/sources/nut"
	_ "github.com/palermostest25/RackLume/internal/sources/probe"
	_ "github.com/palermostest25/RackLume/internal/sources/pulse"
	_ "github.com/palermostest25/RackLume/internal/sources/rackpilot"
	_ "github.com/palermostest25/RackLume/internal/sources/redfish"
	_ "github.com/palermostest25/RackLume/internal/sources/snmp"
	_ "github.com/palermostest25/RackLume/internal/sources/truenas"
	_ "github.com/palermostest25/RackLume/internal/sources/unifi"
)

var (
	version      = "dev"
	pulseVersion = "6.10.0" // Pulse release this build is tested against
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(healthcheck())
		case "reset-admin":
			os.Exit(resetAdmin(os.Args[2:]))
		case "version", "--version", "-v":
			fmt.Println("racklume", version, "(tested with Pulse", pulseVersion+")")
			return
		}
	}
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	lg := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	if err := run(lg); err != nil {
		lg.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(lg *slog.Logger) error {
	dataDir := env("RACKLUME_DATA_DIR", "/data")
	st, err := store.Open(dataDir)
	if err != nil {
		return fmt.Errorf("open data dir %s: %w", dataDir, err)
	}
	if err := bootstrap(st, lg); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	eng := engine.New(st, lg)
	n := alerts.New(st, lg)
	eng.OnView(n.Observe)
	engDone := make(chan struct{})
	go func() { eng.Run(ctx); close(engDone) }()

	srv := web.New(web.Config{Version: version, PulseVersion: pulseVersion, TrustProxy: env("RACKLUME_TRUST_PROXY", "false") == "true", SetupCode: os.Getenv("RACKLUME_SETUP_CODE")}, st, eng, n, lg)
	addr := env("RACKLUME_LISTEN", ":8080")
	hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	lg.Info("RackLume listening", "addr", addr, "version", version, "data", dataDir)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	select { // let the engine save its history
	case <-engDone:
	case <-time.After(5 * time.Second):
	}
	return nil
}

// bootstrap applies environment-managed configuration: an optional initial
// admin password file and an optional Pulse connection.
func bootstrap(st *store.Store, lg *slog.Logger) error {
	if f := os.Getenv("RACKLUME_ADMIN_PASSWORD_FILE"); f != "" && st.Get().Admin == nil {
		b, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("RACKLUME_ADMIN_PASSWORD_FILE: %w", err)
		}
		pw := strings.TrimRight(string(b), "\r\n")
		if len(pw) < 10 {
			return errors.New("RACKLUME_ADMIN_PASSWORD_FILE: password must be at least 10 characters")
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte(pw), 12)
		if err := st.Update(func(s *store.State) error {
			s.Admin = &store.Admin{Username: env("RACKLUME_ADMIN_USER", "admin"), PasswordHash: string(hash), CreatedAt: time.Now()}
			return nil
		}); err != nil {
			return err
		}
		lg.Info("administrator created from RACKLUME_ADMIN_PASSWORD_FILE")
	}

	pulseURL := os.Getenv("RACKLUME_PULSE_URL")
	if pulseURL == "" {
		return nil
	}
	tok := os.Getenv("RACKLUME_PULSE_TOKEN")
	if f := os.Getenv("RACKLUME_PULSE_TOKEN_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			lg.Warn("cannot read RACKLUME_PULSE_TOKEN_FILE; Pulse integration will report an error", "err", err)
		}
		tok = strings.TrimSpace(string(b))
	}
	const id = "pulse-env"
	if tok != "" {
		if err := st.Secrets().Set(id, "token", tok); err != nil {
			return err
		}
	}
	cfg, _ := json.Marshal(map[string]any{"url": pulseURL})
	if pub := os.Getenv("RACKLUME_PULSE_PUBLIC_URL"); pub != "" {
		_ = st.Update(func(s *store.State) error {
			if s.Settings.PulsePublicURL == "" {
				s.Settings.PulsePublicURL = pub
			}
			return nil
		})
	}
	return st.Update(func(s *store.State) error {
		rec := store.Integration{ID: id, Type: "pulse", Name: "Pulse", Enabled: true, IntervalSec: 10, Config: cfg, Managed: true}
		for i := range s.Integrations {
			if s.Integrations[i].ID == id {
				s.Integrations[i] = rec
				return nil
			}
		}
		s.Integrations = append([]store.Integration{rec}, s.Integrations...)
		return nil
	})
}

func healthcheck() int {
	addr := env("RACKLUME_LISTEN", ":8080")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return 1
	}
	return 0
}

// resetAdmin is the local recovery path: run inside the container
// (docker exec -it racklume racklume reset-admin). It needs filesystem access
// to the data directory, so it works even if remote auth is broken.
// Optional: --username NAME renames the administrator account.
func resetAdmin(args []string) int {
	fs := flag.NewFlagSet("reset-admin", flag.ContinueOnError)
	username := fs.String("username", "", "rename the administrator account (default: keep current)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*username = strings.TrimSpace(*username)
	if *username != "" && (len(*username) > 64 || strings.ContainsAny(*username, " \t\r\n")) {
		fmt.Fprintln(os.Stderr, "username must be 1–64 characters with no spaces")
		return 2
	}
	st, err := store.Open(env("RACKLUME_DATA_DIR", "/data"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Print("New administrator password (min 10 chars): ")
	pw, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	pw = strings.TrimRight(pw, "\r\n")
	if len(pw) < 10 || len(pw) > 72 {
		fmt.Fprintln(os.Stderr, "password must be 10–72 characters")
		return 1
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(pw), 12)
	err = st.Update(func(s *store.State) error {
		if s.Admin == nil {
			s.Admin = &store.Admin{Username: "admin", CreatedAt: time.Now()}
		}
		if *username != "" {
			s.Admin.Username = *username
		}
		s.Admin.PasswordHash = string(hash)
		var keep []store.Session
		for _, ss := range s.Sessions {
			if ss.Role != "admin" {
				keep = append(keep, ss)
			}
		}
		s.Sessions = keep
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Password reset for %q; all admin sessions signed out. Restart is not required.\n", st.Get().Admin.Username)
	return 0
}
