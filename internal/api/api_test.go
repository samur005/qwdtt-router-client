package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/samur005/qwdtt-router-client/internal/connection"
	"github.com/samur005/qwdtt-router-client/internal/core"
	"github.com/samur005/qwdtt-router-client/internal/logs"
	"github.com/samur005/qwdtt-router-client/internal/store"
)

type holdTunnel struct{}

func (holdTunnel) Start(ctx context.Context, _ core.Config) error {
	<-ctx.Done()
	return ctx.Err()
}

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lg, err := logs.New(t.TempDir(), 100)
	if err != nil {
		t.Fatal(err)
	}
	mgr := connection.New(connection.Options{Tunnel: holdTunnel{}})
	s := New(st, mgr, lg, nil)
	return s, s.Handler()
}

func decode(t *testing.T, res *http.Response) map[string]any {
	t.Helper()
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json %s: %s", err, b)
	}
	return m
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie, hdr map[string]string) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr.Result()
}

func setupAndLogin(t *testing.T, h http.Handler) (cookies []*http.Cookie, csrf string) {
	t.Helper()
	res := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]string{"password": "correcthorsebattery"}, nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("setup %d %v", res.StatusCode, decode(t, res))
	}
	m := decode(t, res)
	csrf, _ = m["csrfToken"].(string)
	if csrf == "" || csrf == "********" {
		t.Fatalf("csrf not issued: %v", m)
	}
	cookies = res.Cookies()
	if len(cookies) == 0 {
		t.Fatal("no session cookie")
	}
	return cookies, csrf
}

func TestHealthNoAuth(t *testing.T) {
	_, h := newTestServer(t)
	res := doJSON(t, h, http.MethodGet, "/api/v1/health", nil, nil, nil)
	m := decode(t, res)
	if res.StatusCode != 200 || m["ok"] != true {
		t.Fatalf("%d %v", res.StatusCode, m)
	}
}

func TestSetupLoginCSRFAndUnauthorized(t *testing.T) {
	_, h := newTestServer(t)
	res := doJSON(t, h, http.MethodGet, "/api/v1/auth/setup-required", nil, nil, nil)
	m := decode(t, res)
	if m["required"] != true {
		t.Fatalf("%v", m)
	}
	res = doJSON(t, h, http.MethodGet, "/api/v1/profiles", nil, nil, nil)
	m = decode(t, res)
	if res.StatusCode != 401 {
		t.Fatalf("%d", res.StatusCode)
	}
	errObj, _ := m["error"].(map[string]any)
	if errObj["code"] != "unauthorized" {
		t.Fatalf("%v", m)
	}

	cookies, csrf := setupAndLogin(t, h)

	// mutating without CSRF
	res = doJSON(t, h, http.MethodPost, "/api/v1/profiles", map[string]any{
		"name": "X", "host": "1.2.3.4", "dtlsPort": 56000, "password": "pw", "hashes": []string{"h"}, "workers": 9,
	}, cookies, nil)
	m = decode(t, res)
	if res.StatusCode != 403 {
		t.Fatalf("expected csrf_failed, got %d %v", res.StatusCode, m)
	}
	errObj, _ = m["error"].(map[string]any)
	if errObj["code"] != "csrf_failed" {
		t.Fatalf("%v", m)
	}

	res = doJSON(t, h, http.MethodPost, "/api/v1/profiles", map[string]any{
		"name": "X", "host": "1.2.3.4", "dtlsPort": 56000, "password": "super-secret-pass", "hashes": []string{"vkhash123"}, "workers": 9,
	}, cookies, map[string]string{"X-CSRF-Token": csrf})
	if res.StatusCode != 201 {
		t.Fatalf("%d %v", res.StatusCode, decode(t, res))
	}
	created := decode(t, res)
	if created["password"] != "********" {
		t.Fatalf("password not masked: %v", created)
	}
	hs, _ := created["hashes"].([]any)
	if len(hs) != 1 || hs[0] != "********" {
		t.Fatalf("hashes not masked: %v", created)
	}
	if strings.Contains(mustJSON(created), "super-secret-pass") || strings.Contains(mustJSON(created), "vkhash123") {
		t.Fatalf("secret leaked: %v", created)
	}

	res = doJSON(t, h, http.MethodGet, "/api/v1/profiles", nil, cookies, nil)
	listed := decode(t, res)
	raw, _ := json.Marshal(listed)
	if strings.Contains(string(raw), "super-secret-pass") || strings.Contains(string(raw), "vkhash123") {
		t.Fatalf("list leaked secrets: %s", raw)
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	_, h := newTestServer(t)
	_, _ = setupAndLogin(t, h)
	res := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{"password": "wrong-password"}, nil, nil)
	m := decode(t, res)
	if res.StatusCode != 401 {
		t.Fatalf("%d %v", res.StatusCode, m)
	}
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "wrong-password") || strings.Contains(string(raw), "correcthorsebattery") {
		t.Fatalf("secret in error: %s", raw)
	}
}

func TestBearerSkipsCSRFAndSettingsHideReservedWritable(t *testing.T) {
	s, h := newTestServer(t)
	cookies, csrf := setupAndLogin(t, h)
	// grab session token
	var token string
	for _, c := range cookies {
		if c.Name == "qwdtt_session" {
			token = c.Value
		}
	}
	res := doJSON(t, h, http.MethodGet, "/api/v1/settings", nil, cookies, nil)
	m := decode(t, res)
	if res.StatusCode != 200 {
		t.Fatalf("%d %v", res.StatusCode, m)
	}
	rf, _ := m["reservedForbidden"].(map[string]any)
	if rf == nil {
		t.Fatalf("missing reservedForbidden: %v", m)
	}
	// PATCH reservedForbidden must not be applied (we simply ignore unknown writable); tables 301 rejected
	res = doJSON(t, h, http.MethodPatch, "/api/v1/settings", map[string]any{"tablePool": []int{301}}, cookies, map[string]string{"X-CSRF-Token": csrf})
	if res.StatusCode != 400 {
		t.Fatalf("expected validation, got %d %v", res.StatusCode, decode(t, res))
	}

	res = doJSON(t, h, http.MethodPost, "/api/v1/profiles/import", map[string]string{
		"link": "wdtt://203.0.113.10:56000:56001:9000:s3cret:h1,h2#Home",
	}, nil, map[string]string{"Authorization": "Bearer " + token})
	if res.StatusCode != 201 {
		t.Fatalf("bearer import %d %v", res.StatusCode, decode(t, res))
	}
	imported := decode(t, res)
	if imported["password"] != "********" || imported["name"] != "Home" {
		t.Fatalf("%v", imported)
	}
	_ = s
}

func TestErrorEnvelopeHasRequestID(t *testing.T) {
	_, h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("X-Request-Id", "req-test-1")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	res := rr.Result()
	if res.Header.Get("X-Request-Id") != "req-test-1" {
		t.Fatalf("header %s", res.Header.Get("X-Request-Id"))
	}
	m := decode(t, res)
	errObj := m["error"].(map[string]any)
	if errObj["requestId"] != "req-test-1" {
		t.Fatalf("%v", m)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
