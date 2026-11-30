package api

import (
	"encoding/json"
	"net/http"

	"github.com/samur005/qwdtt-router-client/internal/devices"
	"github.com/samur005/qwdtt-router-client/internal/routing"
)

func (s *Server) handleDevicesList(w http.ResponseWriter, r *http.Request) {
	list := s.devices.Filter(r.URL.Query().Get("interface"), r.URL.Query().Get("source"))
	writeJSON(w, r, http.StatusOK, items(list))
}

func (s *Server) handleDevicesScan(w http.ResponseWriter, r *http.Request) {
	list, err := s.devices.Scan(r.Context())
	if err != nil {
		writeError(w, r, "internal_error", err.Error(), nil)
		return
	}
	writeJSON(w, r, http.StatusAccepted, items(list))
}

func (s *Server) handleDevicesCreate(w http.ResponseWriter, r *http.Request) {
	var d devices.Device
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	got, err := s.devices.AddManual(d)
	if err != nil {
		code := "validation_error"
		if err.Error() == "device already exists" {
			code = "conflict"
		}
		writeError(w, r, code, err.Error(), nil)
		return
	}
	if got.Policy == "vpn" || got.Policy == "direct" {
		s.syncDeviceRule(got)
	}
	writeJSON(w, r, http.StatusCreated, got)
}

func (s *Server) handleDevicesPatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var raw map[string]any
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, r, "validation_error", "invalid JSON", nil)
		return
	}
	var u devices.Update
	if v, ok := raw["name"].(string); ok {
		u.Name = &v
	}
	if v, ok := raw["comment"].(string); ok {
		u.Comment = &v
	}
	if v, ok := raw["policy"].(string); ok {
		u.Policy = &v
	}
	if v, ok := raw["interface"].(string); ok {
		u.Interface = &v
	}
	got, err := s.devices.Update(id, u)
	if err != nil {
		code := "validation_error"
		if err.Error() == "not found" {
			code = "not_found"
		}
		writeError(w, r, code, err.Error(), nil)
		return
	}
	s.syncDeviceRule(got)
	writeJSON(w, r, http.StatusOK, got)
}

func (s *Server) handleDevicesDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	force := r.URL.Query().Get("force") == "true"
	rt := s.loadRouting()
	var refs int
	for _, rule := range rt.Rules {
		if rule.Selector.Type == routing.SelDevice && rule.Selector.DeviceID == id && rule.Enabled {
			refs++
		}
	}
	if refs > 0 && !force {
		writeError(w, r, "conflict", "device is referenced by enabled routing rules", nil)
		return
	}
	if force && refs > 0 {
		for i := range rt.Rules {
			if rt.Rules[i].Selector.Type == routing.SelDevice && rt.Rules[i].Selector.DeviceID == id {
				rt.Rules[i].Enabled = false
			}
		}
		_ = s.saveRouting(rt)
	}
	if err := s.devices.Delete(id); err != nil {
		writeError(w, r, "not_found", "device not found", nil)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) syncDeviceRule(d devices.Device) {
	if d.Policy == "" || d.Policy == "default" {
		return
	}
	rt := s.loadRouting()
	id := "device-policy-" + d.ID
	found := -1
	for i, r := range rt.Rules {
		if r.ID == id {
			found = i
			break
		}
	}
	rule := routing.Rule{
		ID: id, Name: "Устройство " + d.Name, Enabled: true, Priority: 20,
		Action: routing.Action(d.Policy),
		Selector: routing.Selector{Type: routing.SelDevice, DeviceID: d.ID, MAC: d.MAC},
		Comment: "device-policy",
	}
	if d.MAC != "" {
		rule.Selector.Type = routing.SelMAC
		rule.Selector.MAC = d.MAC
	}
	if found >= 0 {
		rt.Rules[found] = rule
	} else {
		rt.Rules = append(rt.Rules, rule)
	}
	_ = s.saveRouting(rt)
}
