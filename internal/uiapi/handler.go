package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const prefix = "/_internal/ui/v1"

type Handler struct {
	identity       *identity.Service
	secret         string
	origin         string
	setupTokenHash string
}

func New(auth *identity.Service, serviceCredential, publicOrigin, setupToken string) http.Handler {
	setupTokenHash := ""
	if strings.TrimSpace(setupToken) != "" {
		setupTokenHash = identity.SecretHash(setupToken)
	}
	h := &Handler{identity: auth, secret: serviceCredential, origin: strings.TrimRight(publicOrigin, "/"), setupTokenHash: setupTokenHash}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/session", h.session)
	mux.HandleFunc("GET "+prefix+"/shell-context", h.shellContext)
	mux.HandleFunc("GET "+prefix+"/setup", h.setupStatus)
	mux.HandleFunc("POST "+prefix+"/setup", h.createFirstOwner)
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

type shellWorkspace struct {
	ID          identity.WorkspaceID `json:"id"`
	Name        string               `json:"name"`
	Role        identity.Role        `json:"role"`
	Locale      string               `json:"locale"`
	Permissions []string             `json:"permissions"`
}

// shellContext is the Go-owned read the authenticated shell needs: profile,
// accessible workspaces with live permission facts, and the current workspace
// (requested member workspace, else the user's default). No claims are issued;
// every permission list is recomputed from current membership on this request.
func (h *Handler) shellContext(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	profile, err := h.identity.GetUserProfile(ctx, session.UserID)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	summaries, err := h.identity.ListWorkspaces(ctx, session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "shell-context-failed", "Unable to load shell context.", requestID(r))
		return
	}
	workspaces := make([]shellWorkspace, 0, len(summaries))
	for _, summary := range summaries {
		principal, err := h.identity.Authorize(ctx, session.UserID, summary.ID, identity.WorkspaceRead)
		if err != nil {
			continue
		}
		permissions := make([]string, 0, len(principal.Permissions))
		for permission, allowed := range principal.Permissions {
			if allowed {
				permissions = append(permissions, string(permission))
			}
		}
		slices.Sort(permissions)
		workspaces = append(workspaces, shellWorkspace{summary.ID, summary.Name, summary.Role, summary.Locale, permissions})
	}
	var currentID *identity.WorkspaceID
	if raw := r.URL.Query().Get("workspaceId"); raw != "" {
		requested, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil {
			writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
			return
		}
		found := false
		for _, workspace := range workspaces {
			if int64(workspace.ID) == requested {
				id := workspace.ID
				currentID = &id
				found = true
			}
		}
		if !found {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
			return
		}
	} else if defaultID, ok, err := h.identity.DefaultWorkspaceID(ctx, session.UserID); err == nil && ok {
		for _, workspace := range workspaces {
			if workspace.ID == defaultID {
				id := workspace.ID
				currentID = &id
			}
		}
	}
	if currentID == nil && len(workspaces) > 0 {
		id := workspaces[0].ID
		currentID = &id
	}
	writeJSON(w, http.StatusOK, struct {
		User               profileJSON           `json:"user"`
		SessionID          string                `json:"sessionId"`
		ExpiresAt          time.Time             `json:"expiresAt"`
		Workspaces         []shellWorkspace      `json:"workspaces"`
		CurrentWorkspace   *shellWorkspace       `json:"currentWorkspace"`
		CurrentWorkspaceID *identity.WorkspaceID `json:"currentWorkspaceId"`
	}{
		User:      profileJSON{ID: int64(session.UserID), Email: profile.Email, DisplayName: profile.DisplayName, Locale: profile.Locale, Timezone: profile.Timezone, Theme: profile.Theme},
		SessionID: session.ID, ExpiresAt: session.ExpiresAt, Workspaces: workspaces,
		CurrentWorkspace: currentOf(workspaces, currentID), CurrentWorkspaceID: currentID,
	})
}

type profileJSON struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Locale      string `json:"locale"`
	Timezone    string `json:"timezone"`
	Theme       string `json:"theme"`
}

func currentOf(workspaces []shellWorkspace, id *identity.WorkspaceID) *shellWorkspace {
	if id == nil {
		return nil
	}
	for i := range workspaces {
		if workspaces[i].ID == *id {
			return &workspaces[i]
		}
	}
	return nil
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

// setupStatus reports whether first-owner setup is still available. When it
// is, it also issues the double-submit CSRF token the browser must echo in
// X-CSRF-Token on the create mutation. Unauthenticated: the service
// credential plus the exact-origin middleware check guard this operation.
func (h *Handler) setupStatus(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	if bootstrapped {
		writeJSON(w, http.StatusOK, struct {
			Available          bool   `json:"available"`
			SetupTokenRequired bool   `json:"setupTokenRequired"`
			CSRFToken          string `json:"csrfToken"`
		}{Available: false, SetupTokenRequired: false, CSRFToken: ""})
		return
	}
	token, err := newSetupCSRFToken()
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Available          bool   `json:"available"`
		SetupTokenRequired bool   `json:"setupTokenRequired"`
		CSRFToken          string `json:"csrfToken"`
	}{Available: true, SetupTokenRequired: h.setupTokenHash != "", CSRFToken: token})
}

func newSetupCSRFToken() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

func setupCSRFCookie(r *http.Request) (string, bool) {
	for _, cookie := range r.Cookies() {
		if cookie.Name == "setup_csrf" && cookie.Value != "" {
			return cookie.Value, true
		}
	}
	return "", false
}

// createFirstOwner runs the existing Go bootstrap exactly once. A completed
// instance refuses with 409 here, and BootstrapFirstOwner's own guard is the
// race-safe backstop. On success it creates a session and returns the raw
// session/CSRF secrets only to the authenticated BFF service, which sets the
// host-only browser cookies; the secrets never enter browser page data.
func (h *Handler) createFirstOwner(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	if bootstrapped {
		writeProblem(w, http.StatusConflict, "setup-unavailable", "Setup is already complete.", requestID(r))
		return
	}
	csrfCookie, ok := setupCSRFCookie(r)
	csrfHeader := r.Header.Get("X-CSRF-Token")
	if !ok || csrfHeader == "" || subtle.ConstantTimeCompare([]byte(csrfHeader), []byte(csrfCookie)) != 1 {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	var input struct {
		Email                string `json:"email"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"passwordConfirmation"`
		WorkspaceName        string `json:"workspaceName"`
		WorkspaceLocale      string `json:"workspaceLocale"`
		SetupToken           string `json:"setupToken"`
		SetupTokenFormat     string `json:"setupTokenFormat"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	token := input.SetupToken
	switch input.SetupTokenFormat {
	case "", "plain":
	case "base64":
		decoded, err := base64.StdEncoding.Strict().DecodeString(token)
		if err != nil || strings.ContainsAny(token, "\r\n") {
			token = ""
		} else {
			token = string(decoded)
		}
	default:
		token = ""
	}
	if h.setupTokenHash != "" && !identity.EqualSecretHash(token, h.setupTokenHash) {
		writeProblem(w, http.StatusForbidden, "setup-token-invalid", "The setup token is invalid.", requestID(r))
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeProblem(w, http.StatusUnprocessableEntity, "password-mismatch", "The passwords do not match.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	result, err := h.identity.BootstrapFirstOwner(r.Context(), identity.BootstrapInput{
		Email: input.Email, Password: input.Password, WorkspaceName: input.WorkspaceName,
		WorkspaceLocale: input.WorkspaceLocale,
	}, audit)
	if errors.Is(err, identity.ErrAlreadyBootstrapped) {
		writeProblem(w, http.StatusConflict, "setup-unavailable", "Setup is already complete.", requestID(r))
		return
	}
	if errors.Is(err, identity.ErrInvalidBootstrap) {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-bootstrap", "Enter a valid email, workspace name, and password.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	session, err := h.identity.CreateSession(r.Context(), result.UserID, "local", "", 0, audit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		UserID        identity.UserID      `json:"userId"`
		WorkspaceID   identity.WorkspaceID `json:"workspaceId"`
		SessionID     string               `json:"sessionId"`
		ExpiresAt     time.Time            `json:"expiresAt"`
		SessionSecret string               `json:"sessionSecret"`
		CSRFSecret    string               `json:"csrfSecret"`
	}{result.UserID, result.WorkspaceID, session.ID, session.ExpiresAt, session.Secret, session.CSRFSecret})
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
