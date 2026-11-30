package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/dns"
)

func (s *Server) handleDNSGet(w http.ResponseWriter, r *http.Request) {
	st := s.dns.Status()
	writeJSON(w, r, http.StatusOK, map[string]any{
		"leakProtect":      st.LeakProtect,
		"vpnResolver":      st.VPNResolver,
		"vpnResolverAddr":  st.VPNResolverAddr,
		"directResolver":   st.DirectResolver,
		"directResolverAddr": st.DirectResolverAddr,
		"forwarderPort":    st.ForwarderPort,
		"warnings":         st.Warnings,
		"ipsetAvailable":   st.IPSetAvailable,
		"ipsetFallback":    st.IPSetFallback,
		"lists":            st.Lists,
	})
}

func (s *Server) handleDNSPatch(w http.ResponseWriter, r *http.Request) {
	cfg := s.dns.Config()
	var raw map[string]any
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	if v, ok := raw["leakProtect"].(bool); ok {
		cfg.LeakProtect = v
	}
	if v, ok := raw["vpnResolver"].(string); ok {
		cfg.VPNResolver = v
	}
	if v, ok := raw["vpnResolverAddr"].(string); ok {
		cfg.VPNResolverAddr = v
	}
	if v, ok := raw["directResolver"].(string); ok {
		cfg.DirectResolver = v
	}
	if v, ok := raw["directResolverAddr"].(string); ok {
		cfg.DirectResolverAddr = v
	}
	if v, ok := asInt(raw["forwarderPort"]); ok {
		cfg.ForwarderPort = v
	}
	if err := s.dns.SetConfig(cfg); err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	s.handleDNSGet(w, r)
}

func (s *Server) handleDNSLists(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, items(s.dns.Lists()))
}

func (s *Server) handleDNSListCreate(w http.ResponseWriter, r *http.Request) {
	var l dns.List
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	if l.ID == "" {
		l.ID = newID()
	}
	l.UpdatedAt = time.Now().UTC()
	got, err := s.dns.PutList(l)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusCreated, got)
}

func (s *Server) handleDNSListPatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var found *dns.List
	for _, l := range s.dns.Lists() {
		if l.ID == id {
			cp := l
			found = &cp
			break
		}
	}
	if found == nil {
		writeError(w, r, "not_found", "list not found", nil)
		return
	}
	if err := json.NewDecoder(r.Body).Decode(found); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	found.ID = id
	got, err := s.dns.PutList(*found)
	if err != nil {
		writeError(w, r, "validation_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, got)
}

func (s *Server) handleDNSListDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.dns.DeleteList(r.PathValue("id")); err != nil {
		writeError(w, r, "not_found", "list not found", nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDNSResolved(w http.ResponseWriter, r *http.Request) {
	listID := r.URL.Query().Get("listId")
	domain := r.URL.Query().Get("domain")
	if domain != "" && len(s.dns.Resolved("", domain)) == 0 {
		res, err := s.dns.ResolveOne(r.Context(), domain, listID, "vpn")
		if err != nil {
			writeError(w, r, "validation_error", err.Error(), nil)
			return
		}
		writeJSON(w, r, http.StatusOK, items([]dns.Resolved{res}))
		return
	}
	writeJSON(w, r, http.StatusOK, items(s.dns.Resolved(listID, strings.ToLower(domain))))
}

func (s *Server) handleDNSRefresh(w http.ResponseWriter, r *http.Request) {
	got, err := s.dns.Refresh(r.Context())
	if err != nil && len(got) == 0 {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusOK, items(got))
}
