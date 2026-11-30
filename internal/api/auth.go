package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const cookieName = "qwdtt_session"

type authFile struct {
	PasswordHash string `json:"passwordHash"`
	DeviceID     string `json:"deviceId"`
}

type session struct {
	Token     string
	CSRF      string
	ExpiresAt time.Time
	IP        string
}

type loginAttempt struct {
	n    int
	until time.Time
}

func (s *Server) loadAuth() authFile {
	var a authFile
	_ = s.store.Load("auth.json", &a)
	return a
}

func (s *Server) setupRequired() bool {
	a := s.loadAuth()
	return a.PasswordHash == ""
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, map[string]any{
		"ok":    true,
		"state": s.mgr.State(),
		"time":  time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleSetupRequired(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, map[string]any{"required": s.setupRequired()})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.setupRequired() {
		writeError(w, r, "conflict", "password already set", nil)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Password) < 8 {
		writeError(w, r, "validation_error", "password must be at least 8 characters", []ErrorDetail{{Field: "password", Issue: "min"}})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, r, "internal_error", "cannot hash password", nil)
		return
	}
	a := authFile{PasswordHash: string(hash), DeviceID: s.deviceID()}
	if err := s.store.Save("auth.json", a, true); err != nil {
		writeError(w, r, "internal_error", "cannot save auth", nil)
		return
	}
	s.log.Audit("auth.setup", clientIP(r), "ui password created")
	sess := s.newSession(clientIP(r))
	s.setCookie(w, sess)
	ctx := context.WithValue(r.Context(), ctxCSRFRaw{}, sess.CSRF)
	writeJSON(w, r.WithContext(ctx), http.StatusOK, map[string]any{"ok": true, "csrfToken": sess.CSRF, "expiresAt": sess.ExpiresAt.Format(time.RFC3339)})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.setupRequired() {
		writeError(w, r, "not_ready", "setup required", nil)
		return
	}
	ip := clientIP(r)
	if !s.allowLogin(ip) {
		writeError(w, r, "rate_limited", "too many login attempts", nil)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	a := s.loadAuth()
	if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(req.Password)) != nil {
		s.log.Audit("auth.login_failed", ip, "invalid password")
		writeError(w, r, "unauthorized", "invalid credentials", nil)
		return
	}
	s.resetLogin(ip)
	sess := s.newSession(ip)
	s.setCookie(w, sess)
	s.log.Audit("auth.login", ip, "login ok")
	ctx := context.WithValue(r.Context(), ctxCSRFRaw{}, sess.CSRF)
	writeJSON(w, r.WithContext(ctx), http.StatusOK, map[string]any{"ok": true, "csrfToken": sess.CSRF, "expiresAt": sess.ExpiresAt.Format(time.RFC3339)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sess := s.sessionFrom(r); sess != nil {
		s.dropSession(sess.Token)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	s.log.Audit("auth.logout", clientIP(r), "logout")
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.NewPassword) < 8 {
		writeError(w, r, "validation_error", "newPassword must be at least 8 characters", nil)
		return
	}
	a := s.loadAuth()
	if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(req.CurrentPassword)) != nil {
		writeError(w, r, "unauthorized", "invalid credentials", nil)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, r, "internal_error", "cannot hash password", nil)
		return
	}
	a.PasswordHash = string(hash)
	if err := s.store.Save("auth.json", a, true); err != nil {
		writeError(w, r, "internal_error", "cannot save auth", nil)
		return
	}
	cur := s.sessionFrom(r)
	s.dropOtherSessions(cur)
	s.log.Audit("auth.password", clientIP(r), "password changed")
	writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCSRF(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFrom(r)
	if sess == nil {
		writeError(w, r, "unauthorized", "authentication required", nil)
		return
	}
	ctx := context.WithValue(r.Context(), ctxCSRFRaw{}, sess.CSRF)
	writeJSON(w, r.WithContext(ctx), http.StatusOK, map[string]any{"csrfToken": sess.CSRF})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFrom(r)
	if sess == nil {
		writeJSON(w, r, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated": true,
		"expiresAt":     sess.ExpiresAt.UTC().Format(time.RFC3339),
		"sourceIp":      sess.IP,
	})
}

func (s *Server) newSession(ip string) *session {
	tok := randomHex(32)
	csrf := randomHex(16)
	days := s.settings().SessionDays
	if days <= 0 {
		days = 7
	}
	sess := &session{Token: tok, CSRF: csrf, ExpiresAt: time.Now().Add(time.Duration(days) * 24 * time.Hour), IP: ip}
	s.sessMu.Lock()
	s.sessions[tok] = sess
	s.sessMu.Unlock()
	return sess
}

func (s *Server) dropSession(token string) {
	s.sessMu.Lock()
	delete(s.sessions, token)
	s.sessMu.Unlock()
}

func (s *Server) dropOtherSessions(keep *session) {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	for k := range s.sessions {
		if keep == nil || k != keep.Token {
			delete(s.sessions, k)
		}
	}
}

func (s *Server) setCookie(w http.ResponseWriter, sess *session) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    sess.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  sess.ExpiresAt,
	})
}

func (s *Server) sessionFrom(r *http.Request) *session {
	var token string
	if c, err := r.Cookie(cookieName); err == nil {
		token = c.Value
	}
	if token == "" {
		if a := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(a), "bearer ") {
			token = strings.TrimSpace(a[7:])
		}
	}
	if token == "" {
		return nil
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	sess := s.sessions[token]
	if sess == nil || time.Now().After(sess.ExpiresAt) {
		delete(s.sessions, token)
		return nil
	}
	return sess
}

func (s *Server) authn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := s.sessionFrom(r)
		if sess == nil {
			writeError(w, r, "unauthorized", "authentication required", nil)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			// Bearer token (no cookie) skips CSRF; cookie requests must send the header.
			_, cookieErr := r.Cookie(cookieName)
			authz := r.Header.Get("Authorization")
			viaBearer := cookieErr != nil && strings.HasPrefix(strings.ToLower(authz), "bearer ")
			if !viaBearer {
				got := r.Header.Get("X-CSRF-Token")
				if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRF)) != 1 {
					writeError(w, r, "csrf_failed", "invalid CSRF token", nil)
					return
				}
			}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxSession{}, sess)))
	}
}

func (s *Server) allowLogin(ip string) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if s.loginRate == nil {
		s.loginRate = map[string]*loginAttempt{}
	}
	a := s.loginRate[ip]
	if a == nil || time.Now().After(a.until) {
		s.loginRate[ip] = &loginAttempt{n: 1, until: time.Now().Add(5 * time.Minute)}
		return true
	}
	a.n++
	return a.n <= 10
}

func (s *Server) resetLogin(ip string) {
	s.rateMu.Lock()
	delete(s.loginRate, ip)
	s.rateMu.Unlock()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func tokenFingerprint(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:8])
}

// silence unused if not referenced yet
var _ = tokenFingerprint
var _ sync.Mutex
