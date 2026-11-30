package api

import (
	"net/http"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/connection"
)

func (s *Server) handleStatistics(w http.ResponseWriter, r *http.Request) {
	st := s.mgr.Snapshot()
	now := time.Now().UTC()
	var (
		rx, tx, rp, tp, rec, up, proc, rxBps, txBps int64
		tunUp bool
		tunName, lastErr string
		since time.Time
	)
	if s.collector != nil {
		rep := s.collector.Report(now)
		rx, tx, rp, tp = rep.BytesIn, rep.BytesOut, rep.PacketsIn, rep.PacketsOut
		rec, up, proc = rep.Reconnects, rep.UptimeSeconds, rep.ProcessUptimeSeconds
		rxBps, txBps = rep.RXBps, rep.TXBps
		tunUp, tunName, lastErr, since = rep.TunUp, rep.TunName, rep.LastError, rep.Since
	} else {
		snap := s.stats.Snapshot()
		rx, tx, rp, tp = snap.BytesIn, snap.BytesOut, snap.PacketsIn, snap.PacketsOut
		rec, up, since = snap.Reconnects, snap.UptimeSeconds, snap.Since
	}
	if rec == 0 {
		rec = st.ReconnectCount
	}
	if lastErr == "" && st.Error != nil {
		lastErr = st.Error.Message
	}
	if tunName == "" {
		tunName = st.Tun.Name
	}
	if st.Tun.Up {
		tunUp = true
	}
	if !s.started.IsZero() && proc == 0 {
		proc = int64(now.Sub(s.started).Seconds())
	}
	endpointOK := false
	switch st.State {
	case connection.StateConnected:
		endpointOK = true
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"state":                st.State,
		"profileName":          st.ProfileName,
		"serverHost":           st.ServerHost,
		"mode":                 st.Mode,
		"connectedSince":       since,
		"uptimeSeconds":        up,
		"processUptimeSeconds": proc,
		"rxBytes":              rx,
		"txBytes":              tx,
		"rxPackets":            rp,
		"txPackets":            tp,
		"rxBps":                rxBps,
		"txBps":                txBps,
		"reconnectCount":       rec,
		"lastReconnectAt":      st.LastReconnectAt,
		"lastError":            lastErr,
		"tunUp":                tunUp,
		"tunName":              tunName,
		"health": map[string]any{
			"endpointReachable": endpointOK,
			"lastTunRxAt":       nil,
			"coreAlive":         st.State == connection.StateConnected || st.State == connection.StateDegraded || st.State == connection.StateReconnecting,
		},
	})
}

func (s *Server) handleSettingsBackup(w http.ResponseWriter, r *http.Request) {
	// Snapshot current secret and non-secret documents into backups/ via the atomic store.
	type doc struct{ Name string }
	for _, f := range []struct {
		rel    string
		secret bool
	}{
		{"settings.json", false},
		{"profiles.json", true},
		{"routing.json", false},
		{"dns.json", false},
		{"devices.json", false},
		{"presets.json", false},
		{"subscriptions.json", true},
		{"servers.json", true},
	} {
		if !s.store.Exists(f.rel) {
			continue
		}
		var raw any
		if err := s.store.Load(f.rel, &raw); err != nil {
			continue
		}
		_ = s.store.Save(f.rel, raw, f.secret) // Save rotates a timestamped backup
	}
	s.log.Audit("settings.backup", clientIP(r), "snapshot written under backups/")
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "dir": "backups"})
}

func (s *Server) handleSettingsExport(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, map[string]any{
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
		"settings":   s.settings().Public(),
		"routing":    s.loadRouting(),
		"dns":        s.dns.Status(),
		"devices":    s.devices.List(),
		"presets":    s.catalog(),
		"note":       "Секреты профилей в этом JSON замаскированы. Полный снимок с паролями сохраняется локально через POST /api/v1/settings/backup в каталог backups/.",
	})
}
