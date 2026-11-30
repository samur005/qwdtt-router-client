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
	"github.com/samur005/qwdtt-router-client/internal/devices"
	"github.com/samur005/qwdtt-router-client/internal/dns"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
	"github.com/samur005/qwdtt-router-client/internal/routing"
	"github.com/samur005/qwdtt-router-client/internal/stats"
	"github.com/samur005/qwdtt-router-client/internal/store"
	"github.com/samur005/qwdtt-router-client/internal/webui"
)

type Server struct {
	store  *store.Store
	mgr    *connection.Manager
	log    *logs.Logger
	stats  *stats.Counters
	client *http.Client

	dns        *dns.Manager
	devices    *devices.Manager
	collector  *stats.Collector
	backend    *keenetic.Backend
	started    time.Time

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
		store:     st,
		mgr:       mgr,
		log:       lg,
		stats:     stc,
		sessions:  map[string]*session{},
		client:    &http.Client{Timeout: 30 * time.Second},
		started:   time.Now().UTC(),
		dns:       dns.NewManager(st, dns.SystemResolver{}, dns.NewMemorySets()),
		collector: stats.NewCollector("qwdtt0"),
	}
	s.ensureDefaults()
	set := s.settings()
	s.devices = devices.NewManager(st, nil, set.LANInterfaces)
	if set.TunName != "" {
		s.collector.SetSysRoot("/sys", set.TunName)
	}
	return s
}

func (s *Server) SetDNS(m *dns.Manager) { s.dns = m }
func (s *Server) SetDevices(m *devices.Manager) { s.devices = m }
func (s *Server) SetCollector(c *stats.Collector) { s.collector = c }
func (s *Server) SetBackend(b *keenetic.Backend) { s.backend = b }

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
	if !s.store.Exists("dns.json") {
		_ = s.store.Save("dns.json", dns.DefaultConfig(), false)
	}
	if !s.store.Exists("devices.json") {
		_ = s.store.Save("devices.json", []devices.Device{}, false)
	}
	if !s.store.Exists("presets.json") {
		_ = s.store.Save("presets.json", []routing.Preset{}, false)
	}
	if !s.store.Exists("servers.json") {
		_ = s.store.Save("servers.json", []map[string]any{}, true)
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

	mux.HandleFunc("POST /api/v1/routing/rules/reorder", s.authn(s.handleRulesReorder))
	mux.HandleFunc("GET /api/v1/routing/presets", s.authn(s.handlePresetsList))
	mux.HandleFunc("POST /api/v1/routing/presets/import", s.authn(s.handlePresetsImport))
	mux.HandleFunc("POST /api/v1/routing/presets/{id}/enable", s.authn(s.handlePresetEnable))
	mux.HandleFunc("POST /api/v1/routing/presets/{id}/disable", s.authn(s.handlePresetDisable))
	mux.HandleFunc("PATCH /api/v1/routing/presets/{id}", s.authn(s.handlePresetPatch))
	mux.HandleFunc("POST /api/v1/routing/presets/{id}/refresh", s.authn(s.handlePresetRefresh))
	mux.HandleFunc("DELETE /api/v1/routing/presets/{id}", s.authn(s.handlePresetDelete))

	mux.HandleFunc("GET /api/v1/dns", s.authn(s.handleDNSGet))
	mux.HandleFunc("PUT /api/v1/dns", s.authn(s.handleDNSPatch))
	mux.HandleFunc("PATCH /api/v1/dns", s.authn(s.handleDNSPatch))
	mux.HandleFunc("GET /api/v1/dns/lists", s.authn(s.handleDNSLists))
	mux.HandleFunc("POST /api/v1/dns/lists", s.authn(s.handleDNSListCreate))
	mux.HandleFunc("PATCH /api/v1/dns/lists/{id}", s.authn(s.handleDNSListPatch))
	mux.HandleFunc("DELETE /api/v1/dns/lists/{id}", s.authn(s.handleDNSListDelete))
	mux.HandleFunc("GET /api/v1/dns/resolved", s.authn(s.handleDNSResolved))
	mux.HandleFunc("POST /api/v1/dns/refresh", s.authn(s.handleDNSRefresh))

	mux.HandleFunc("GET /api/v1/devices", s.authn(s.handleDevicesList))
	mux.HandleFunc("POST /api/v1/devices/scan", s.authn(s.handleDevicesScan))
	mux.HandleFunc("POST /api/v1/devices", s.authn(s.handleDevicesCreate))
	mux.HandleFunc("PATCH /api/v1/devices/{id}", s.authn(s.handleDevicesPatch))
	mux.HandleFunc("DELETE /api/v1/devices/{id}", s.authn(s.handleDevicesDelete))

	mux.HandleFunc("GET /api/v1/servers", s.authn(s.handleServersList))
	mux.HandleFunc("POST /api/v1/servers/{id}/probe", s.authn(s.handleServerProbe))
	mux.HandleFunc("POST /api/v1/servers/{id}/activate", s.authn(s.handleServerActivate))
	mux.HandleFunc("POST /api/v1/profiles/{id}/servers", s.authn(s.handleProfileServerAdd))
	mux.HandleFunc("PATCH /api/v1/servers/{id}", s.authn(s.handleServerPatch))
	mux.HandleFunc("DELETE /api/v1/servers/{id}", s.authn(s.handleServerDelete))
	mux.HandleFunc("POST /api/v1/servers/{id}/hashes", s.authn(s.handleServerHashes))

	mux.HandleFunc("GET /api/v1/statistics", s.authn(s.handleStatistics))
	mux.HandleFunc("GET /api/v1/logs", s.authn(s.handleLogs))
	mux.HandleFunc("GET /api/v1/logs/raw", s.authn(s.handleLogsRaw))

	mux.HandleFunc("GET /api/v1/settings", s.authn(s.handleSettingsGet))
	mux.HandleFunc("PATCH /api/v1/settings", s.authn(s.handleSettingsPatch))
	mux.HandleFunc("POST /api/v1/settings/rotate-device-id", s.authn(s.handleRotateDeviceID))
	mux.HandleFunc("POST /api/v1/settings/backup", s.authn(s.handleSettingsBackup))
	mux.HandleFunc("GET /api/v1/settings/export", s.authn(s.handleSettingsExport))

	mux.Handle("/", webui.Handler())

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
