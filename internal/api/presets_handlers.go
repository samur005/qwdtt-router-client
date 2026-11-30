package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/dns"
	"github.com/samur005/qwdtt-router-client/internal/routing"
)

func (s *Server) loadCustomPresets() []routing.Preset {
	var list []routing.Preset
	_ = s.store.Load("presets.json", &list)
	return list
}

func (s *Server) saveCustomPresets(list []routing.Preset) error {
	return s.store.Save("presets.json", list, false)
}

func (s *Server) resolvePreset(id string) (routing.Preset, bool, bool) {
	if p, ok := routing.BuiltinByID(id); ok {
		return p, true, false
	}
	for _, p := range s.loadCustomPresets() {
		if p.ID == id {
			return p, true, true
		}
	}
	return routing.Preset{}, false, false
}

func (s *Server) catalog() []routing.Preset {
	return routing.CatalogWithState(s.loadCustomPresets(), s.loadRouting().Rules)
}

func (s *Server) handlePresetsList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, items(s.catalog()))
}

func (s *Server) setPresetEnabled(id string, enabled bool) (routing.Preset, error) {
	p, ok, custom := s.resolvePreset(id)
	if !ok {
		return routing.Preset{}, errNotFound
	}
	p.Enabled = enabled
	rt := s.loadRouting()
	rt.Rules = routing.ApplyPreset(rt.Rules, p, time.Now().UTC())
	if err := s.saveRouting(rt); err != nil {
		return p, err
	}
	if len(p.Domains) > 0 {
		action := string(p.Action)
		if enabled {
			_, _ = s.dns.PutList(dns.List{
				ID: routing.DomainListIDs(p), Name: p.Name, Action: action,
				Domains: p.Domains, UpdatedAt: time.Now().UTC(),
			})
		} else {
			_ = s.dns.DeleteList(routing.DomainListIDs(p))
		}
	}
	if custom {
		list := s.loadCustomPresets()
		for i := range list {
			if list[i].ID == id {
				list[i].Enabled = enabled
			}
		}
		_ = s.saveCustomPresets(list)
	}
	p.Enabled = enabled
	return p, nil
}

var errNotFound = jsonError{code: "not_found", msg: "preset not found"}

type jsonError struct{ code, msg string }

func (e jsonError) Error() string { return e.msg }

func (s *Server) handlePresetEnable(w http.ResponseWriter, r *http.Request) {
	p, err := s.setPresetEnabled(r.PathValue("id"), true)
	if err != nil {
		s.writePresetErr(w, r, err)
		return
	}
	s.log.Audit("preset.enable", clientIP(r), p.ID)
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "preset": p})
}

func (s *Server) handlePresetDisable(w http.ResponseWriter, r *http.Request) {
	p, err := s.setPresetEnabled(r.PathValue("id"), false)
	if err != nil {
		s.writePresetErr(w, r, err)
		return
	}
	s.log.Audit("preset.disable", clientIP(r), p.ID)
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "preset": p})
}

func (s *Server) handlePresetPatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		writeError(w, r, "validation_error", "enabled is required", nil)
		return
	}
	p, err := s.setPresetEnabled(r.PathValue("id"), *req.Enabled)
	if err != nil {
		s.writePresetErr(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, p)
}

func (s *Server) handlePresetsImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Action  string `json:"action"`
		Text    string `json:"text"`
		URL     string `json:"url"`
		Enable  *bool  `json:"enable"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	raw := req.Text
	if strings.TrimSpace(raw) == "" && strings.TrimSpace(req.URL) != "" {
		body, err := routing.FetchList(s.client, req.URL)
		if err != nil {
			writeError(w, r, "validation_error", "cannot fetch list: "+err.Error(), nil)
			return
		}
		raw = string(body)
	}
	cidrs, domains, action, err := routing.ParseListText(raw, req.Action)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Свой список"
	}
	p := routing.Preset{
		ID: "custom-" + newID(), Name: name, Description: "Импортированный список",
		Action: action, Kind: "custom", Priority: 80, CIDRs: cidrs, Domains: domains,
		SourceURL: strings.TrimSpace(req.URL), Editable: true,
	}
	if req.Enable == nil || *req.Enable {
		p.Enabled = true
	}
	if err := routing.ValidatePreset(p); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	list := append(s.loadCustomPresets(), p)
	if err := s.saveCustomPresets(list); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	if p.Enabled {
		if _, err := s.setPresetEnabled(p.ID, true); err != nil {
			writeError(w, r, "internal_error", err.Error(), nil)
			return
		}
	}
	s.log.Audit("preset.import", clientIP(r), p.ID)
	writeJSON(w, r, http.StatusCreated, p)
}

func (s *Server) handlePresetRefresh(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list := s.loadCustomPresets()
	idx := -1
	for i, p := range list {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, r, "not_found", "preset not found or is built-in", nil)
		return
	}
	p := list[idx]
	if p.SourceURL == "" {
		writeError(w, r, "validation_error", "preset has no source URL", nil)
		return
	}
	body, err := routing.FetchList(s.client, p.SourceURL)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	cidrs, domains, action, err := routing.ParseListText(string(body), string(p.Action))
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	p.CIDRs, p.Domains, p.Action = cidrs, domains, action
	list[idx] = p
	_ = s.saveCustomPresets(list)
	if routing.PresetEnabled(s.loadRouting().Rules, p.ID) {
		p.Enabled = true
		_, _ = s.setPresetEnabled(p.ID, true)
	}
	writeJSON(w, r, http.StatusOK, p)
}

func (s *Server) handlePresetDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if routing.IsBuiltinID(id) {
		writeError(w, r, "forbidden", "built-in presets cannot be deleted; disable them instead", nil)
		return
	}
	_, _ = s.setPresetEnabled(id, false)
	var out []routing.Preset
	found := false
	for _, p := range s.loadCustomPresets() {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		writeError(w, r, "not_found", "preset not found", nil)
		return
	}
	if out == nil {
		out = []routing.Preset{}
	}
	if err := s.saveCustomPresets(out); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRulesReorder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.IDs) == 0 {
		writeError(w, r, "validation_error", "ids is required", nil)
		return
	}
	rt := s.loadRouting()
	index := map[string]routing.Rule{}
	for _, rule := range rt.Rules {
		index[rule.ID] = rule
	}
	var out []routing.Rule
	used := map[string]bool{}
	for i, id := range req.IDs {
		rule, ok := index[id]
		if !ok {
			writeError(w, r, "not_found", "unknown rule "+id, nil)
			return
		}
		rule.Priority = i * 10
		out = append(out, rule)
		used[id] = true
	}
	for _, rule := range rt.Rules {
		if !used[rule.ID] {
			out = append(out, rule)
		}
	}
	rt.Rules = out
	if err := s.saveRouting(rt); err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, items(routing.SortByPriority(rt.Rules)))
}

func (s *Server) writePresetErr(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := err.(jsonError); ok {
		writeError(w, r, e.code, e.msg, nil)
		return
	}
	writeError(w, r, "internal_error", err.Error(), nil)
}
