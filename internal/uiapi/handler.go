package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const prefix = "/_internal/ui/v1"

type Handler struct {
	identity *identity.Service
	secret   string
	origin   string
}

func New(auth *identity.Service, serviceCredential, publicOrigin string) http.Handler {
	h := &Handler{identity: auth, secret: serviceCredential, origin: strings.TrimRight(publicOrigin, "/")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/session", h.session)
	mux.HandleFunc("PATCH "+prefix+"/account/locale", h.locale)
	mux.HandleFunc(prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
	})
	return h.middleware(mux)
}

func (h *Handler) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if !validRequestID(requestID) {
			requestID = newRequestID()
		}
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("Cache-Control", "private, no-store")
		if h.secret == "" || !bearerMatches(r.Header.Get("Authorization"), h.secret) {
			writeProblem(w, http.StatusUnauthorized, "service-authentication-required", "The service credential is invalid.", requestID)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if h.origin == "" || r.Header.Get("Origin") != h.origin {
				writeProblem(w, http.StatusForbidden, "origin-forbidden", "The request origin is not allowed.", requestID)
				return
			}
		}
		next.ServeHTTP(w, contextWithRequestID(r, requestID))
	})
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		UserID    identity.UserID `json:"userId"`
		SessionID string          `json:"sessionId"`
		ExpiresAt time.Time       `json:"expiresAt"`
	}{session.UserID, session.ID, session.ExpiresAt})
}

func (h *Handler) locale(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	var input struct {
		Locale string `json:"locale"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if err := h.identity.SetUserLocale(r.Context(), session.UserID, input.Locale, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-locale", "The locale is invalid.", requestID(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func sessionSecret(r *http.Request) (string, bool) {
	cookies := r.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || cookies[0].Value == "" {
		return "", false
	}
	return cookies[0].Value, true
}

func bearerMatches(header, credential string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) || len(header) != len(prefix)+len(credential) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header[len(prefix):]), []byte(credential)) == 1
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProblem(w http.ResponseWriter, status int, code, detail, requestID string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status), "status": status, "detail": detail, "instance": "urn:request:" + requestID, "code": code, "requestId": requestID})
}

func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "unavailable"
	}
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func validRequestID(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

// Request IDs are kept local to this private adapter to avoid widening public HTTP APIs.
func contextWithRequestID(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
}

type requestIDKey struct{}

func requestID(r *http.Request) string {
	value, _ := r.Context().Value(requestIDKey{}).(string)
	return value
}
