package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

const prefix = "/_internal/ui/v1"

type Handler struct {
	identity *identity.Service
	home     *engagement.Service
	secret   string
	origin   string
}

func New(auth *identity.Service, serviceCredential, publicOrigin string) http.Handler {
	return newHandler(auth, nil, serviceCredential, publicOrigin)
}

// NewWithEngagement enables the workspace-home read backed by the engagement service.
func NewWithEngagement(auth *identity.Service, eng *engagement.Service, serviceCredential, publicOrigin string) http.Handler {
	return newHandler(auth, eng, serviceCredential, publicOrigin)
}

func newHandler(auth *identity.Service, eng *engagement.Service, serviceCredential, publicOrigin string) http.Handler {
	h := &Handler{identity: auth, home: eng, secret: serviceCredential, origin: strings.TrimRight(publicOrigin, "/")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/session", h.session)
	mux.HandleFunc("GET "+prefix+"/shell-context", h.shellContext)
	if eng != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/home", h.workspaceHome)
	}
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

type homeActionJSON struct {
	ClientID       string `json:"clientId"`
	ClientName     string `json:"clientName"`
	EngagementID   string `json:"engagementId"`
	EngagementName string `json:"engagementName"`
	Text           string `json:"text"`
	DueDate        string `json:"dueDate"`
	Overdue        bool   `json:"overdue"`
}

type homeStageJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count *int   `json:"count"`
}

type homeActivityJSON struct {
	Kind           string  `json:"kind"`
	ClientID       *string `json:"clientId"`
	ClientName     string  `json:"clientName"`
	EngagementID   *string `json:"engagementId"`
	EngagementName string  `json:"engagementName"`
	Type           string  `json:"type"`
	Text           string  `json:"text"`
	FromStageName  string  `json:"fromStageName"`
	ToStageName    string  `json:"toStageName"`
	CreatedAt      string  `json:"createdAt"`
}

// workspaceHome serves the resume dashboard for one workspace. The reader
// gate is workspace:read (403 otherwise); sections inside degrade
// per-resource in the engagement query and never surface unreadable rows.
func (h *Handler) workspaceHome(w http.ResponseWriter, r *http.Request) {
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
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	principal, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	home, err := h.home.WorkspaceHome(ctx, principal, workspaceID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "workspace-home-failed", "Unable to load workspace home.", requestID(r))
		return
	}
	workspaceName := ""
	if summaries, listErr := h.identity.ListWorkspaces(ctx, session.UserID); listErr == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				workspaceName = summary.Name
			}
		}
	}
	permissions := make([]string, 0, len(principal.Permissions))
	for permission, allowed := range principal.Permissions {
		if allowed {
			permissions = append(permissions, string(permission))
		}
	}
	slices.Sort(permissions)
	actions := make([]homeActionJSON, 0, len(home.DueActions))
	for _, action := range home.DueActions {
		actions = append(actions, homeActionJSON{action.ClientID.String(), action.ClientName, action.EngagementID.String(), action.EngagementName, action.Text, action.DueDate, action.Overdue})
	}
	stages := make([]homeStageJSON, 0, len(home.Stages))
	for _, stage := range home.Stages {
		stages = append(stages, homeStageJSON{stage.Stage.ID.String(), stage.Stage.Name, stage.Count})
	}
	activity := make([]homeActivityJSON, 0, len(home.Activity))
	for _, event := range home.Activity {
		entry := homeActivityJSON{Kind: event.Kind, ClientName: event.ClientName, EngagementName: event.EngagementName, Type: event.Type, Text: event.Text, FromStageName: event.FromStageName, ToStageName: event.ToStageName, CreatedAt: event.CreatedAt}
		if event.ClientID != nil {
			value := event.ClientID.String()
			entry.ClientID = &value
		}
		if event.EngagementID != nil {
			value := event.EngagementID.String()
			entry.EngagementID = &value
		}
		activity = append(activity, entry)
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID       int64              `json:"workspaceId"`
		WorkspaceName     string             `json:"workspaceName"`
		Permissions       []string           `json:"permissions"`
		OverdueCount      int                `json:"overdueCount"`
		TodayCount        int                `json:"todayCount"`
		ActionsAvailable  bool               `json:"actionsAvailable"`
		DueActions        []homeActionJSON   `json:"dueActions"`
		StagesAvailable   bool               `json:"stagesAvailable"`
		Stages            []homeStageJSON    `json:"stages"`
		ActivityAvailable bool               `json:"activityAvailable"`
		Activity          []homeActivityJSON `json:"activity"`
	}{
		WorkspaceID: parsed, WorkspaceName: workspaceName, Permissions: permissions,
		OverdueCount: home.OverdueCount, TodayCount: home.TodayCount,
		ActionsAvailable: home.ActionsAvailable, DueActions: actions,
		StagesAvailable: home.StagesAvailable, Stages: stages,
		ActivityAvailable: home.ActivityAvailable, Activity: activity,
	})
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
