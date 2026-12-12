package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceAPITokenScopeJSON struct {
	Permission string `json:"permission"`
	Group      string `json:"group"`
	Action     string `json:"action"`
}

type workspaceAPITokenItemJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

type workspaceAPITokensJSON struct {
	WorkspaceID   int64                        `json:"workspaceId"`
	WorkspaceName string                       `json:"workspaceName"`
	Role          string                       `json:"role"`
	Tokens        []workspaceAPITokenItemJSON  `json:"tokens"`
	Scopes        []workspaceAPITokenScopeJSON `json:"scopes"`
}

type workspaceAPITokenResultJSON struct {
	TokenID string `json:"tokenId,omitempty"`
	Name    string `json:"name,omitempty"`
	Secret  string `json:"secret,omitempty"`
	Revoked bool   `json:"revoked,omitempty"`
}

func parseTokenWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

// tokenActor resolves the session user's current principal in the workspace.
// Entry requires membership only, matching the legacy page; the identity
// service rechecks personal-token access (and scope subset) per operation.
func (h *Handler) tokenActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.AuthorizePrincipal(r.Context(), identity.Principal{
		UserID: session.UserID, WorkspaceID: workspaceID,
	}, workspaceID, "")
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func writeTokenFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:token-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.", "instance": "urn:request:" + requestID(r),
		"code": "token-invalid", "requestId": requestID(r), "fields": fields,
	})
}

func (h *Handler) tokenProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested token action is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "token-not-found", "The token was not found.", requestID(r))
	case errors.Is(err, identity.ErrInvalidTokenExpiration):
		writeTokenFields(w, r, map[string]string{"expiresAt": "The token expiration is invalid."})
	default:
		writeProblem(w, http.StatusInternalServerError, "token-failed", "Unable to complete the token request.", requestID(r))
	}
}

func tokenStatus(token identity.APIToken, now time.Time) string {
	if token.RevokedAt != nil {
		return "revoked"
	}
	if token.ExpiresAt != nil && !token.ExpiresAt.After(now) {
		return "expired"
	}
	return "active"
}

// workspaceAPITokens serves the legacy read: the current user's own tokens
// (never secrets) plus the scopes their current permissions allow.
func (h *Handler) workspaceAPITokens(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseTokenWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.tokenActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	ctx := r.Context()
	tokens, err := h.identity.ListAPITokens(ctx, principal)
	if err != nil {
		h.tokenProblem(w, r, err)
		return
	}
	available, err := h.identity.AvailableAPITokenScopes(ctx, principal)
	if err != nil {
		h.tokenProblem(w, r, err)
		return
	}
	workspaceName := ""
	if summaries, err := h.identity.ListWorkspaces(ctx, session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				workspaceName = summary.Name
			}
		}
	}
	now := time.Now().UTC()
	items := make([]workspaceAPITokenItemJSON, 0, len(tokens))
	for _, token := range tokens {
		scopes := make([]string, 0, len(token.Scopes))
		for _, scope := range token.Scopes {
			scopes = append(scopes, string(scope))
		}
		items = append(items, workspaceAPITokenItemJSON{
			ID: token.ID.String(), Name: token.Name, Scopes: scopes,
			Status: tokenStatus(token, now), CreatedAt: token.CreatedAt,
			ExpiresAt: token.ExpiresAt, LastUsedAt: token.LastUsedAt, RevokedAt: token.RevokedAt,
		})
	}
	scopeItems := make([]workspaceAPITokenScopeJSON, 0, len(available))
	for _, entry := range available {
		scopeItems = append(scopeItems, workspaceAPITokenScopeJSON{
			Permission: string(entry.Permission), Group: entry.Group, Action: entry.Action,
		})
	}
	writeJSON(w, http.StatusOK, workspaceAPITokensJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: workspaceName, Role: string(principal.Role),
		Tokens: items, Scopes: scopeItems,
	})
}

func (h *Handler) decodeTokenBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

type createWorkspaceAPITokenInput struct {
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt *string  `json:"expiresAt"`
}

func (h *Handler) createWorkspaceAPIToken(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseTokenWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.tokenActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input createWorkspaceAPITokenInput
	if !h.decodeTokenBody(w, r, &input) {
		return
	}
	fields := map[string]string{}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 100 {
		fields["name"] = "Enter a token name of 1 to 100 characters."
	}
	if len(input.Scopes) == 0 {
		fields["scopes"] = "Select at least one scope for the token."
	}
	var expiresAt *time.Time
	if input.ExpiresAt != nil && strings.TrimSpace(*input.ExpiresAt) != "" {
		value, err := time.Parse("2006-01-02", strings.TrimSpace(*input.ExpiresAt))
		if err != nil {
			fields["expiresAt"] = "The token expiration is invalid."
		} else {
			expiresAt = &value
		}
	}
	if len(fields) > 0 {
		writeTokenFields(w, r, fields)
		return
	}
	scopes := make([]identity.Permission, 0, len(input.Scopes))
	for _, scope := range input.Scopes {
		scopes = append(scopes, identity.Permission(scope))
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	token, err := h.identity.CreateAPIToken(r.Context(), principal, name, scopes, expiresAt, audit)
	if err != nil {
		h.tokenProblem(w, r, err)
		return
	}
	// The secret is returned exactly once, in this response only.
	writeJSON(w, http.StatusOK, workspaceAPITokenResultJSON{
		TokenID: token.ID.String(), Name: token.Name, Secret: token.Secret,
	})
}

type revokeWorkspaceAPITokenInput struct {
	TokenID string `json:"tokenId"`
	Confirm bool   `json:"confirm"`
}

func (h *Handler) revokeWorkspaceAPIToken(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseTokenWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.tokenActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input revokeWorkspaceAPITokenInput
	if !h.decodeTokenBody(w, r, &input) {
		return
	}
	tokenID, err := identity.ParseAPITokenID(input.TokenID)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "token-not-found", "The token was not found.", requestID(r))
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm token revocation to continue.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.RevokeAPIToken(r.Context(), principal, tokenID, audit); err != nil {
		h.tokenProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceAPITokenResultJSON{TokenID: tokenID.String(), Revoked: true})
}
