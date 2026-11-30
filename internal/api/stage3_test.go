package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samur005/qwdtt-router-client/internal/routing"
	"github.com/samur005/qwdtt-router-client/internal/webui"
)

func TestWebUIEmbedded(t *testing.T) {
	if !webui.HasIndex() {
		t.Fatal("index.html must be embedded")
	}
	_, h := newTestServer(t)
	res := doJSON(t, h, http.MethodGet, "/", nil, nil, nil)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	s := string(body)
	if !strings.Contains(s, "qWDTT Router Client") || !strings.Contains(s, "не") || !strings.Contains(s, "KeeneticOS") {
		t.Fatalf("UI missing honest positioning: %s", s[:min(400, len(s))])
	}
}

func TestDNSAndDevicesAndPresetsAPI(t *testing.T) {
	_, h := newTestServer(t)
	cookies, csrf := setupAndLogin(t, h)
	hdr := map[string]string{"X-CSRF-Token": csrf}

	res := doJSON(t, h, http.MethodGet, "/api/v1/dns", nil, cookies, nil)
	m := decode(t, res)
	if res.StatusCode != 200 {
		t.Fatalf("dns %d %v", res.StatusCode, m)
	}
	warn, _ := m["warnings"].([]any)
	if len(warn) == 0 || !strings.Contains(mustJSON(warn), "DoH") {
		t.Fatalf("DoH warning missing: %v", m)
	}

	res = doJSON(t, h, http.MethodPatch, "/api/v1/dns", map[string]any{"leakProtect": true, "vpnResolver": "system"}, cookies, hdr)
	if res.StatusCode != 200 {
		t.Fatalf("dns patch %d %v", res.StatusCode, decode(t, res))
	}

	res = doJSON(t, h, http.MethodGet, "/api/v1/routing/presets", nil, cookies, nil)
	m = decode(t, res)
	items, _ := m["items"].([]any)
	ids := map[string]bool{}
	for _, it := range items {
		p := it.(map[string]any)
		ids[p["id"].(string)] = true
		if p["id"] == routing.PresetRUWhitelist && p["action"] != "direct" {
			t.Fatalf("whitelist action %v", p)
		}
	}
	for _, id := range []string{routing.PresetLocalPrivate, routing.PresetRUGov, routing.PresetRUBanks, routing.PresetRUServices, routing.PresetRUWhitelist} {
		if !ids[id] {
			t.Fatalf("missing preset %s in %v", id, ids)
		}
	}

	res = doJSON(t, h, http.MethodPost, "/api/v1/routing/presets/ru-whitelist-direct/enable", map[string]any{}, cookies, hdr)
	if res.StatusCode != 200 {
		t.Fatalf("enable %d %v", res.StatusCode, decode(t, res))
	}
	res = doJSON(t, h, http.MethodGet, "/api/v1/routing/presets", nil, cookies, nil)
	m = decode(t, res)
	var enabled bool
	for _, it := range m["items"].([]any) {
		p := it.(map[string]any)
		if p["id"] == "ru-whitelist-direct" && p["enabled"] == true {
			enabled = true
		}
	}
	if !enabled {
		t.Fatal("whitelist should be enabled")
	}
	res = doJSON(t, h, http.MethodGet, "/api/v1/routing/rules", nil, cookies, nil)
	rules := decode(t, res)
	raw, _ := json.Marshal(rules)
	if !strings.Contains(string(raw), "gosuslugi.ru") && !strings.Contains(string(raw), "preset:ru-whitelist-direct") {
		t.Fatalf("expected materialized whitelist rules: %s", raw)
	}

	res = doJSON(t, h, http.MethodPost, "/api/v1/routing/presets/import", map[string]any{
		"name": "Мой DIRECT", "action": "direct", "text": "example.org\n172.31.0.0/16\n", "enable": true,
	}, cookies, hdr)
	if res.StatusCode != 201 {
		t.Fatalf("import %d %v", res.StatusCode, decode(t, res))
	}
	imp := decode(t, res)
	if imp["action"] != "direct" || imp["kind"] != "custom" {
		t.Fatalf("%v", imp)
	}

	// devices: parse via scan of empty fake paths is ok; manual add + policy
	res = doJSON(t, h, http.MethodPost, "/api/v1/devices", map[string]any{
		"name": "laptop", "mac": "AA-BB-CC-DD-EE-FF", "ipv4": []string{"192.168.10.23"}, "interface": "br0", "policy": "vpn",
	}, cookies, hdr)
	if res.StatusCode != 201 {
		t.Fatalf("device %d %v", res.StatusCode, decode(t, res))
	}
	dev := decode(t, res)
	if dev["mac"] != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("mac canonical %v", dev)
	}

	res = doJSON(t, h, http.MethodGet, "/api/v1/statistics", nil, cookies, nil)
	st := decode(t, res)
	if _, ok := st["rxBytes"]; !ok || st["tunUp"] != false {
		t.Fatalf("stats should be honest when TUN is missing: %v", st)
	}

	res = doJSON(t, h, http.MethodGet, "/api/v1/servers", nil, cookies, nil)
	if res.StatusCode != 200 {
		t.Fatalf("servers %d", res.StatusCode)
	}
}

func TestStatisticsFromFakeSysfs(t *testing.T) {
	s, h := newTestServer(t)
	root := t.TempDir()
	dir := filepath.Join(root, "class", "net", "qwdtt0", "statistics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, val := range map[string]string{"rx_bytes": "4096", "tx_bytes": "512", "rx_packets": "10", "tx_packets": "4"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(val+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.collector.SetSysRoot(root, "qwdtt0")
	cookies, _ := setupAndLogin(t, h)
	res := doJSON(t, h, http.MethodGet, "/api/v1/statistics", nil, cookies, nil)
	st := decode(t, res)
	if st["tunUp"] != true || st["rxBytes"] != float64(4096) || st["txBytes"] != float64(512) {
		t.Fatalf("%v", st)
	}
}

func TestHealthAndUINoAuth(t *testing.T) {
	_, h := newTestServer(t)
	res := doJSON(t, h, http.MethodGet, "/styles.css", nil, nil, nil)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Contains(b, []byte("--accent")) {
		t.Fatalf("css %d", res.StatusCode)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
