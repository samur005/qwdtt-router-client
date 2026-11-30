package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/connection"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
	"github.com/samur005/qwdtt-router-client/internal/routing"
)

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, s.mgr.Snapshot())
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProfileID     string `json:"profileId"`
		Mode          string `json:"mode"`
		AutoReconnect *bool  `json:"autoReconnect"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	list := s.loadProfiles()
	var prof profiles.Profile
	found := false
	for _, p := range list {
		if req.ProfileID != "" && p.ID == req.ProfileID {
			prof, found = p, true
			break
		}
		if req.ProfileID == "" && p.Active {
			prof, found = p, true
		}
	}
	if !found {
		writeError(w, r, "not_found", "no active profile", nil)
		return
	}
	if err := prof.Validate(); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	set := s.settings()
	mode := req.Mode
	if mode == "" {
		mode = prof.Mode
	}
	if mode == "" {
		mode = set.DefaultMode
	}
	auto := set.Autostart
	if req.AutoReconnect != nil {
		auto = *req.AutoReconnect
	}
	lan := ""
	if len(set.LANInterfaces) > 0 {
		lan = set.LANInterfaces[0]
	}
	err := s.mgr.Connect(r.Context(), connection.ConnectRequest{
		Profile:       prof,
		Mode:          mode,
		TunName:       set.TunName,
		LAN:           lan,
		LANList:       set.LANInterfaces,
		WAN:           set.WANInterface,
		AutoReconnect: auto,
		DeviceID:      s.deviceID(),
	})
	if err != nil {
		s.writeConnError(w, r, err)
		return
	}
	s.log.Audit("connect", clientIP(r), "profile "+prof.ID+" host "+prof.Host)
	writeJSON(w, r, http.StatusOK, s.mgr.Snapshot())
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Disconnect(); err != nil {
		s.writeConnError(w, r, err)
		return
	}
	s.log.Audit("disconnect", clientIP(r), "disconnect")
	writeJSON(w, r, http.StatusOK, s.mgr.Snapshot())
}

func (s *Server) writeConnError(w http.ResponseWriter, r *http.Request, err error) {
	if se, ok := err.(*connection.Error); ok {
		writeError(w, r, se.Code, se.Message, nil)
		return
	}
	writeError(w, r, "internal_error", err.Error(), nil)
}

func (s *Server) loadProfiles() []profiles.Profile {
	var list []profiles.Profile
	_ = s.store.Load("profiles.json", &list)
	return list
}

func (s *Server) saveProfiles(list []profiles.Profile) error {
	return s.store.Save("profiles.json", list, true)
}

func (s *Server) publicProfiles(list []profiles.Profile) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, p.Public())
	}
	return out
}

func (s *Server) handleProfilesList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, items(s.publicProfiles(s.loadProfiles())))
}

func (s *Server) handleProfilesGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, p := range s.loadProfiles() {
		if p.ID == id {
			writeJSON(w, r, http.StatusOK, p.Public())
			return
		}
	}
	writeError(w, r, "not_found", "profile not found", nil)
}

func (s *Server) profileFromBody(r *http.Request, existing *profiles.Profile) (profiles.Profile, error) {
	var raw map[string]any
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil && err != io.EOF {
		return profiles.Profile{}, err
	}
	p := profiles.Profile{Workers: s.settings().WorkersDefault, ListenPort: 9000, Mode: s.settings().DefaultMode}
	if existing != nil {
		p = *existing
	}
	if v, ok := raw["name"].(string); ok {
		p.Name = v
	}
	if v, ok := raw["host"].(string); ok {
		p.Host = v
	}
	if v, ok := raw["mode"].(string); ok {
		p.Mode = v
	}
	if v, ok := asInt(raw["dtlsPort"]); ok {
		p.DTLSPort = v
	}
	if v, ok := asInt(raw["wgPort"]); ok {
		p.WGPort = v
	}
	if v, ok := asInt(raw["listenPort"]); ok {
		p.ListenPort = v
	}
	if v, ok := asInt(raw["workers"]); ok {
		p.Workers = v
	}
	if v, ok := raw["password"].(string); ok && v != "" && v != profiles.Mask {
		p.Password = v
	}
	if v, ok := raw["hashes"].([]any); ok {
		var hs []string
		for _, e := range v {
			if s, ok := e.(string); ok && s != profiles.Mask {
				hs = append(hs, s)
			}
		}
		if len(hs) > 0 {
			p.Hashes = hs
		}
	}
	if v, ok := raw["hashes"].(string); ok && v != "" && v != profiles.Mask {
		p.Hashes = []string{v}
	}
	if p.ID == "" {
		p.ID = newID()
		p.CreatedAt = time.Now().UTC()
	}
	p.UpdatedAt = time.Now().UTC()
	return p, p.Validate()
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case json.Number:
		i, err := t.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func (s *Server) handleProfilesCreate(w http.ResponseWriter, r *http.Request) {
	p, err := s.profileFromBody(r, nil)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	list := append(s.loadProfiles(), p)
	if err := s.saveProfiles(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusCreated, p.Public())
}

func (s *Server) handleProfilesImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link string `json:"link"`
		URI  string `json:"uri"`
		Raw  string `json:"raw"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	link := firstNonEmpty(req.Link, req.URI, req.Raw)
	parsed, err := profiles.ParseLink(link)
	if err != nil {
		code := "validation_error"
		if strings.Contains(err.Error(), "unsupported_format") {
			code = "unsupported_format"
		}
		writeError(w, r, code, err.Error(), nil)
		return
	}
	p := profiles.FromLink(parsed, newID())
	if err := p.Validate(); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	list := append(s.loadProfiles(), p)
	if err := s.saveProfiles(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusCreated, p.Public())
}

func (s *Server) handleProfilesPut(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list := s.loadProfiles()
	idx := -1
	var cur profiles.Profile
	for i, p := range list {
		if p.ID == id {
			idx, cur = i, p
			break
		}
	}
	if idx < 0 {
		writeError(w, r, "not_found", "profile not found", nil)
		return
	}
	p, err := s.profileFromBody(r, &cur)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	p.ID = id
	list[idx] = p
	if err := s.saveProfiles(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, p.Public())
}

func (s *Server) handleProfilesDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	snap := s.mgr.Snapshot()
	if snap.ProfileID == id && (snap.State == connection.StateConnected || snap.State == connection.StateStarting || snap.State == connection.StateReconnecting || snap.State == connection.StateDegraded) {
		writeError(w, r, "conflict", "cannot delete the active profile while connected", nil)
		return
	}
	list := s.loadProfiles()
	var out []profiles.Profile
	found := false
	for _, p := range list {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		writeError(w, r, "not_found", "profile not found", nil)
		return
	}
	if err := s.saveProfiles(out); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleProfilesActivate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list := s.loadProfiles()
	found := false
	for i := range list {
		list[i].Active = list[i].ID == id
		if list[i].Active {
			found = true
		}
	}
	if !found {
		writeError(w, r, "not_found", "profile not found", nil)
		return
	}
	if err := s.saveProfiles(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) loadSubs() []profiles.Subscription {
	var list []profiles.Subscription
	_ = s.store.Load("subscriptions.json", &list)
	return list
}

func (s *Server) saveSubs(list []profiles.Subscription) error {
	return s.store.Save("subscriptions.json", list, true)
}

func (s *Server) handleSubsList(w http.ResponseWriter, r *http.Request) {
	list := s.loadSubs()
	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		out = append(out, x.Public())
	}
	writeJSON(w, r, http.StatusOK, items(out))
}

func (s *Server) handleSubsCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		URL      string `json:"url"`
		AutoSync bool   `json:"autoSync"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeError(w, r, "validation_error", "url is required", []ErrorDetail{{Field: "url", Issue: "required"}})
		return
	}
	sub := profiles.Subscription{ID: newID(), Name: req.Name, URL: req.URL, AutoSync: req.AutoSync, UpdatedAt: time.Now().UTC()}
	if err := s.importSubscription(r, &sub); err != nil {
		sub.LastError = err.Error()
	}
	list := append(s.loadSubs(), sub)
	if err := s.saveSubs(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusCreated, sub.Public())
}

func (s *Server) handleSubsRefresh(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list := s.loadSubs()
	idx := -1
	for i, x := range list {
		if x.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, r, "not_found", "subscription not found", nil)
		return
	}
	if err := s.importSubscription(r, &list[idx]); err != nil {
		list[idx].LastError = err.Error()
		_ = s.saveSubs(list)
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	list[idx].LastError = ""
	list[idx].UpdatedAt = time.Now().UTC()
	_ = s.saveSubs(list)
	writeJSON(w, r, http.StatusOK, list[idx].Public())
}

func (s *Server) handleSubsDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var out []profiles.Subscription
	found := false
	for _, x := range s.loadSubs() {
		if x.ID == id {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		writeError(w, r, "not_found", "subscription not found", nil)
		return
	}
	if out == nil {
		out = []profiles.Subscription{}
	}
	if err := s.saveSubs(out); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) importSubscription(r *http.Request, sub *profiles.Subscription) error {
	js, _, err := profiles.FetchSubscription(s.client, sub.URL)
	if err != nil {
		return err
	}
	links, err := profiles.EntriesToLinks(js)
	if err != nil {
		return err
	}
	if sub.Name == "" {
		sub.Name = js.SubscriptionName
	}
	existing := s.loadProfiles()
	for _, l := range links {
		p := profiles.FromLink(l, newID())
		p.Source = "subscription:" + sub.ID
		existing = append(existing, p)
	}
	return s.saveProfiles(existing)
}

type routingDoc struct {
	Mode  string         `json:"mode"`
	Rules []routing.Rule `json:"rules"`
}

func (s *Server) loadRouting() routingDoc {
	d := routingDoc{Mode: "direct-default"}
	_ = s.store.Load("routing.json", &d)
	if d.Mode == "" {
		d.Mode = "direct-default"
	}
	return d
}

func (s *Server) saveRouting(d routingDoc) error {
	return s.store.Save("routing.json", d, false)
}

func (s *Server) handleRoutingGet(w http.ResponseWriter, r *http.Request) {
	d := s.loadRouting()
	writeJSON(w, r, http.StatusOK, map[string]any{"mode": d.Mode, "rules": d.Rules, "total": len(d.Rules)})
}

func (s *Server) handleRoutingMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	switch req.Mode {
	case "vpn-default", "direct-default", "exceptions-only":
	default:
		writeError(w, r, "validation_error", "mode must be vpn-default, direct-default or exceptions-only", nil)
		return
	}
	d := s.loadRouting()
	d.Mode = req.Mode
	if err := s.saveRouting(d); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "mode": d.Mode})
}

func (s *Server) handleRulesList(w http.ResponseWriter, r *http.Request) {
	d := s.loadRouting()
	writeJSON(w, r, http.StatusOK, items(routing.SortByPriority(d.Rules)))
}

func (s *Server) handleRulesCreate(w http.ResponseWriter, r *http.Request) {
	var rule routing.Rule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	rule.ID = newID()
	rule.UpdatedAt = time.Now().UTC()
	if err := routing.ValidateRule(rule, false); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	d := s.loadRouting()
	d.Rules = append(d.Rules, rule)
	if err := s.saveRouting(d); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusCreated, rule)
}

func (s *Server) handleRulesPut(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d := s.loadRouting()
	idx := -1
	for i, x := range d.Rules {
		if x.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, r, "not_found", "rule not found", nil)
		return
	}
	cur := d.Rules[idx]
	if err := json.NewDecoder(r.Body).Decode(&cur); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	cur.ID = id
	cur.UpdatedAt = time.Now().UTC()
	if err := routing.ValidateRule(cur, false); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	d.Rules[idx] = cur
	if err := s.saveRouting(d); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, cur)
}

func (s *Server) handleRulesDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d := s.loadRouting()
	var out []routing.Rule
	found := false
	for _, x := range d.Rules {
		if x.ID == id {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		writeError(w, r, "not_found", "rule not found", nil)
		return
	}
	d.Rules = out
	if err := s.saveRouting(d); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}


func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("source")
	level := r.URL.Query().Get("level")
	limit := 200
	if v, err := parseQueryInt(r.URL.Query().Get("limit")); err == nil && v > 0 && v < 2000 {
		limit = v
	}
	ents := s.log.Recent(limit, src)
	if level != "" {
		var filtered []logs.Entry
		for _, e := range ents {
			if string(e.Level) == level {
				filtered = append(filtered, e)
			}
		}
		ents = filtered
	}
	writeJSON(w, r, http.StatusOK, items(ents))
}

func parseQueryInt(s string) (int, error) {
	if s == "" {
		return 0, errEmpty
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errEmpty
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

var errEmpty = errInt
var errInt = errString("bad int")
type errString string
func (e errString) Error() string { return string(e) }

func (s *Server) handleLogsRaw(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("source")
	name := "app.log"
	if src == "audit" {
		name = "audit.log"
	}
	text, err := s.log.ReadFile(name, 500)
	if err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(text))
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, s.settings().Public())
}

func (s *Server) handleSettingsPatch(w http.ResponseWriter, r *http.Request) {
	set := s.settings()
	var raw map[string]any
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	if v, ok := raw["defaultMode"].(string); ok {
		if v != "raw" && v != "wireguard" && v != "vpn" && v != "rawtun" {
			writeError(w, r, "validation_error", "unsupported defaultMode", nil)
			return
		}
		set.DefaultMode = v
	}
	if v, ok := raw["autostart"].(bool); ok {
		set.Autostart = v
	}
	if v, ok := raw["killSwitch"].(bool); ok {
		set.KillSwitch = v
	}
	if v, ok := raw["bindSecondaryLan"].(bool); ok {
		set.BindSecondaryLan = v
	}
	if v, ok := asInt(raw["listenPort"]); ok {
		if v <= 0 || v > 65535 {
			writeError(w, r, "validation_error", "listenPort is invalid", nil)
			return
		}
		set.ListenPort = v
	}
	if v, ok := raw["tunName"].(string); ok {
		if s.mgr.State() != connection.StateStopped {
			writeError(w, r, "state_conflict", "tunName can be changed only in STOPPED", nil)
			return
		}
		set.TunName = v
	}
	if v, ok := asInt(raw["workersDefault"]); ok {
		if err := profiles.ValidateWorkers(v, set.WorkersStrictMultipleOf9); err != nil {
			writeError(w, r, "validation_error", err.Error(), nil)
			return
		}
		set.WorkersDefault = v
	}
	if v, ok := asInt(raw["sessionDays"]); ok {
		set.SessionDays = v
	}
	if v, ok := asInt(raw["minFreeOptMib"]); ok {
		set.MinFreeOptMib = v
	}
	if v, ok := raw["wanInterface"].(string); ok {
		set.WANInterface = v
	}
	if v, ok := raw["dnsLeakProtect"].(bool); ok {
		set.DNSLeakProtect = v
	}
	if v, ok := raw["tablePool"].([]any); ok {
		var pool []int
		for _, e := range v {
			n, ok := asInt(e)
			if !ok {
				continue
			}
			if keenetic.IsForbiddenTable(n) {
				writeError(w, r, "validation_error", "table is reserved", nil)
				return
			}
			pool = append(pool, n)
		}
		if s.mgr.State() != connection.StateStopped {
			writeError(w, r, "state_conflict", "table pool can be changed only in STOPPED", nil)
			return
		}
		set.TablePool = pool
	}
	if err := s.store.Save("settings.json", set, false); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, set.Public())
}

func (s *Server) handleRotateDeviceID(w http.ResponseWriter, r *http.Request) {
	if s.mgr.State() != connection.StateStopped {
		writeError(w, r, "state_conflict", "device id can be rotated only in STOPPED", nil)
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if !req.Confirm {
		writeError(w, r, "validation_error", "confirm must be true", nil)
		return
	}
	id := s.generateDeviceID()
	if err := s.store.Save("state/device.json", map[string]string{"deviceId": id}, false); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	s.log.Audit("settings.rotate-device-id", clientIP(r), "rotated")
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "deviceIdSuffix": s.settings().DeviceIDSuffix})
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
