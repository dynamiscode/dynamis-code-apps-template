package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const prefix = "/_internal/ui/v1"

type Handler struct {
	identity *identity.Service
	oidc     *identity.OIDCRegistry
	secret   string
	origin   string
}

func New(auth *identity.Service, serviceCredential, publicOrigin string, oidc ...*identity.OIDCRegistry) http.Handler {
	h := &Handler{identity: auth, secret: serviceCredential, origin: strings.TrimRight(publicOrigin, "/")}
	if len(oidc) > 0 {
		h.oidc = oidc[0]
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/session", h.session)
	mux.HandleFunc("GET "+prefix+"/shell-context", h.shellContext)
	mux.HandleFunc("GET "+prefix+"/auth/sign-in-context", h.signInContext)
	mux.HandleFunc("POST "+prefix+"/auth/sign-in", h.signIn)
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

type oidcProviderJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// signInContext is the unauthenticated login-page read: configured OIDC
// providers for handoff buttons, whether first-owner setup still owns
// /login, and the sanitized return target. Service credential only.
func (h *Handler) signInContext(w http.ResponseWriter, r *http.Request) {
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "sign-in-context-failed", "Unable to load sign-in options.", requestID(r))
		return
	}
	providers := make([]oidcProviderJSON, 0)
	if h.oidc != nil {
		for _, provider := range h.oidc.Providers() {
			providers = append(providers, oidcProviderJSON{ID: provider.ID, Name: provider.Name})
		}
	}
	writeJSON(w, http.StatusOK, struct {
		OIDCProviders  []oidcProviderJSON `json:"oidcProviders"`
		SetupAvailable bool               `json:"setupAvailable"`
		ReturnTo       string             `json:"returnTo"`
	}{OIDCProviders: providers, SetupAvailable: !bootstrapped, ReturnTo: safeReturnTo(r.URL.Query().Get("returnTo"))})
}

type signInResult struct {
	Outcome            string     `json:"outcome"`
	SessionSecret      string     `json:"sessionSecret,omitempty"`
	CSRFSecret         string     `json:"csrfSecret,omitempty"`
	ExpiresAt          *time.Time `json:"expiresAt,omitempty"`
	ChallengeToken     string     `json:"challengeToken,omitempty"`
	ChallengeExpiresAt *time.Time `json:"challengeExpiresAt,omitempty"`
	ReturnTo           string     `json:"returnTo"`
}

// signIn reuses the legacy local credential path. Secrets go only to the
// authenticated BFF (which sets the __Host cookies); MFA-enrolled users get
// a challenge handoff and never a session from the password alone. Every
// credential failure is the same generic problem, so the response cannot
// enumerate accounts.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		ReturnTo string `json:"returnTo"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	ctx := r.Context()
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	userID, err := h.identity.AuthenticateLocal(ctx, input.Email, input.Password)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "invalid-credentials", "The email or password is invalid.", requestID(r))
		return
	}
	returnTo := safeReturnTo(input.ReturnTo)
	enrolled, err := h.identity.MFAEnrolled(ctx, userID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID(r))
		return
	}
	if enrolled {
		challenge, err := h.identity.BeginMFALogin(ctx, userID, audit)
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID(r))
			return
		}
		expires := challenge.ExpiresAt
		writeJSON(w, http.StatusOK, signInResult{Outcome: "mfa_required", ChallengeToken: challenge.Token, ChallengeExpiresAt: &expires, ReturnTo: returnTo})
		return
	}
	session, err := h.identity.CreateSession(ctx, userID, "local", "", 0, audit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID(r))
		return
	}
	expires := session.ExpiresAt
	writeJSON(w, http.StatusOK, signInResult{Outcome: "signed_in", SessionSecret: session.Secret, CSRFSecret: session.CSRFSecret, ExpiresAt: &expires, ReturnTo: returnTo})
}

// safeReturnTo accepts only same-origin local paths. Anything else —
// absolute or protocol-relative URLs, backslash tricks, control
// characters, or a bounce back to /login or /setup — collapses to "/".
func safeReturnTo(value string) string {
	if value == "" || len(value) > 2048 || strings.Contains(value, "\\") {
		return "/"
	}
	for _, c := range value {
		if c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Path == "" || parsed.Path[0] != '/' || strings.HasPrefix(parsed.Path, "//") {
		return "/"
	}
	if parsed.Path == "/login" || parsed.Path == "/setup" {
		return "/"
	}
	return parsed.RequestURI()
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
