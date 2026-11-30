package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/connection"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
	"github.com/samur005/qwdtt-router-client/internal/routing"
	"github.com/samur005/qwdtt-router-client/internal/stats"
	"github.com/samur005/qwdtt-router-client/internal/store"
)

type Server struct {
	store  *store.Store
	mgr    *connection.Manager
	log    *logs.Logger
	stats  *stats.Counters
	client *http.Client

	sessMu    sync.Mutex
	sessions  map[string]*session
	rateMu    sync.Mutex
	loginRate map[string]*loginAttempt

	http *http.Server
}

func New(st *store.Store, mgr *connection.Manager, lg *logs.Logger, stc *stats.Counters) *Server {
	if lg == nil {
		lg, _ = logs.New("", 200)
	}
	if stc == nil {
		stc = &stats.Counters{}
	}
	s := &Server{
		store:    st,
		mgr:      mgr,
		log:      lg,
		stats:    stc,
		sessions: map[string]*session{},
		client:   &http.Client{Timeout: 30 * time.Second},
	}
	s.ensureDefaults()
	return s
}

func (s *Server) ensureDefaults() {
	if !s.store.Exists("settings.json") {
		_ = s.store.Save("settings.json", DefaultSettings(), false)
	}
	if !s.store.Exists("profiles.json") {
		_ = s.store.Save("profiles.json", []profiles.Profile{}, true)
	}
	if !s.store.Exists("subscriptions.json") {
		_ = s.store.Save("subscriptions.json", []profiles.Subscription{}, false)
	}
	if !s.store.Exists("routing.json") {
		_ = s.store.Save("routing.json", routingDoc{Mode: "direct-default", Rules: []routing.Rule{}}, false)
	}
	if !s.store.Exists("state/device.json") {
		_ = s.store.Save("state/device.json", map[string]string{"deviceId": s.generateDeviceID()}, false)
	}
}

func (s *Server) generateDeviceID() string {
	set := s.settings()
	var b [6]byte
	_, _ = rand.Read(b[:])
	suf := set.DeviceIDSuffix
	if suf == "" {
		suf = "router"
	}
	return "qwdtt-" + suf + "-" + hex.EncodeToString(b[:])
}

func (s *Server) deviceID() string {
	var d struct {
		DeviceID string `json:"deviceId"`
	}
	if err := s.store.Load("state/device.json", &d); err == nil && d.DeviceID != "" {
		return d.DeviceID
	}
	id := s.generateDeviceID()
	_ = s.store.Save("state/device.json", map[string]string{"deviceId": id}, false)
	return id
}

func (s *Server) settings() Settings {
	set := DefaultSettings()
	_ = s.store.Load("settings.json", &set)
	return set
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/auth/setup-required", s.handleSetupRequired)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.authn(s.handleLogout))
	mux.HandleFunc("POST /api/v1/auth/password", s.authn(s.handlePassword))
	mux.HandleFunc("GET /api/v1/auth/csrf", s.handleCSRF)
	mux.HandleFunc("GET /api/v1/auth/session", s.handleSession)

	mux.HandleFunc("GET /api/v1/status", s.authn(s.handleStatus))
	mux.HandleFunc("POST /api/v1/connect", s.authn(s.handleConnect))
	mux.HandleFunc("POST /api/v1/disconnect", s.authn(s.handleDisconnect))

	mux.HandleFunc("GET /api/v1/profiles", s.authn(s.handleProfilesList))
	mux.HandleFunc("POST /api/v1/profiles", s.authn(s.handleProfilesCreate))
	mux.HandleFunc("POST /api/v1/profiles/import", s.authn(s.handleProfilesImport))
	mux.HandleFunc("GET /api/v1/profiles/{id}", s.authn(s.handleProfilesGet))
	mux.HandleFunc("PUT /api/v1/profiles/{id}", s.authn(s.handleProfilesPut))
	mux.HandleFunc("PATCH /api/v1/profiles/{id}", s.authn(s.handleProfilesPut))
	mux.HandleFunc("DELETE /api/v1/profiles/{id}", s.authn(s.handleProfilesDelete))
	mux.HandleFunc("POST /api/v1/profiles/{id}/activate", s.authn(s.handleProfilesActivate))

	mux.HandleFunc("GET /api/v1/subscriptions", s.authn(s.handleSubsList))
	mux.HandleFunc("POST /api/v1/subscriptions", s.authn(s.handleSubsCreate))
	mux.HandleFunc("POST /api/v1/subscriptions/{id}/refresh", s.authn(s.handleSubsRefresh))
	mux.HandleFunc("DELETE /api/v1/subscriptions/{id}", s.authn(s.handleSubsDelete))

	mux.HandleFunc("GET /api/v1/routing", s.authn(s.handleRoutingGet))
	mux.HandleFunc("PUT /api/v1/routing/mode", s.authn(s.handleRoutingMode))
	mux.HandleFunc("GET /api/v1/routing/rules", s.authn(s.handleRulesList))
	mux.HandleFunc("POST /api/v1/routing/rules", s.authn(s.handleRulesCreate))
	mux.HandleFunc("PUT /api/v1/routing/rules/{id}", s.authn(s.handleRulesPut))
	mux.HandleFunc("PATCH /api/v1/routing/rules/{id}", s.authn(s.handleRulesPut))
	mux.HandleFunc("DELETE /api/v1/routing/rules/{id}", s.authn(s.handleRulesDelete))

	mux.HandleFunc("GET /api/v1/statistics", s.authn(s.handleStatistics))
	mux.HandleFunc("GET /api/v1/logs", s.authn(s.handleLogs))
	mux.HandleFunc("GET /api/v1/logs/raw", s.authn(s.handleLogsRaw))

	mux.HandleFunc("GET /api/v1/settings", s.authn(s.handleSettingsGet))
	mux.HandleFunc("PATCH /api/v1/settings", s.authn(s.handleSettingsPatch))
	mux.HandleFunc("POST /api/v1/settings/rotate-device-id", s.authn(s.handleRotateDeviceID))

	return s.withAudit(mux)
}

func (s *Server) withAudit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			s.log.Audit(r.Method+" "+r.URL.Path, clientIP(r), profiles.MaskText(r.URL.RawQuery))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Start(bind string) error {
	if bind == "" {
		bind = s.settings().Bind
	}
	if bind == "" {
		bind = "127.0.0.1:8787"
	}
	s.http = &http.Server{
		Addr:              bind,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.log.Log(logs.LevelInfo, "api listening on "+bind)
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.http == nil {
		return nil
	}
	return s.http.Shutdown(ctx)
}

func newID() string {
	var b [10]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func items[T any](list []T) map[string]any {
	return map[string]any{"items": list, "total": len(list)}
}

var _ = strings.TrimSpace
