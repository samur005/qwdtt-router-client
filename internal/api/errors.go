package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/samur005/qwdtt-router-client/internal/profiles"
)

type ErrorBody struct {
	Error ErrorObj `json:"error"`
}

type ErrorObj struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   []ErrorDetail  `json:"details,omitempty"`
	RequestID string         `json:"requestId"`
}

type ErrorDetail struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

var httpByCode = map[string]int{
	"validation_error":    http.StatusBadRequest,
	"unsupported_format":  http.StatusBadRequest,
	"unauthorized":        http.StatusUnauthorized,
	"forbidden":           http.StatusForbidden,
	"csrf_failed":         http.StatusForbidden,
	"not_found":           http.StatusNotFound,
	"conflict":            http.StatusConflict,
	"state_conflict":      http.StatusConflict,
	"resource_busy":       http.StatusConflict,
	"protocol_rejected":   http.StatusUnprocessableEntity,
	"rate_limited":        http.StatusTooManyRequests,
	"internal_error":      http.StatusInternalServerError,
	"not_ready":           http.StatusServiceUnavailable,
}

func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		return id
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func writeError(w http.ResponseWriter, r *http.Request, code, message string, details []ErrorDetail) {
	status, ok := httpByCode[code]
	if !ok {
		status = http.StatusInternalServerError
		code = "internal_error"
	}
	id := requestID(r)
	w.Header().Set("X-Request-Id", id)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	body := ErrorBody{Error: ErrorObj{
		Code:      code,
		Message:   profiles.MaskText(message),
		Details:   details,
		RequestID: id,
	}}
	_ = json.NewEncoder(w).Encode(body)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	id := requestID(r)
	w.Header().Set("X-Request-Id", id)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// Mask secrets except on the CSRF endpoints (caller should pass already-public views).
	data, err := json.Marshal(v)
	if err != nil {
		writeError(w, r, "internal_error", "encode failed", nil)
		return
	}
	var generic any
	if err := json.Unmarshal(data, &generic); err == nil {
		generic = profiles.MaskValue(generic)
		// Restore csrfToken only when the handler opted in via header on the request context.
		if raw, ok := r.Context().Value(ctxCSRFRaw{}).(string); ok && raw != "" {
			if m, ok := generic.(map[string]any); ok {
				m["csrfToken"] = raw
			}
		}
		data, _ = json.Marshal(generic)
	}
	_, _ = w.Write(data)
	if !strings.HasSuffix(string(data), "\n") {
		_, _ = w.Write([]byte("\n"))
	}
}

type ctxCSRFRaw struct{}
type ctxSession struct{}
