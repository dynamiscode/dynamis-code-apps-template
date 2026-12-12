package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type oauthAuthorizeWorkspaceJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type oauthAuthorizeParamsJSON struct {
	ClientID            string `json:"clientId"`
	RedirectURI         string `json:"redirectUri"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	Resource            string `json:"resource"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
}

type oauthAuthorizeDecisionResult struct {
	RedirectURL string `json:"redirectUrl"`
}

// oauthAuthorizeContext serves the consent read. Check order mirrors the
// legacy page: unavailable (404, route exists only when the MCP resource is
// configured) before invalid request (400), then session (401), then no
// eligible workspace (403). The returned params are Go-validated; the
// decision op re-validates them before building any redirect.
func (h *Handler) oauthAuthorizeContext(w http.ResponseWriter, r *http.Request) {
	if h.mcpResource == "" {
		writeProblem(w, http.StatusNotFound, "oauth-unavailable", "Authorization is unavailable.", requestID(r))
		return
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
		return
	}
	params, client, scopes, err := h.identity.ValidateOAuthAuthorizeRequest(r.Context(), h.mcpResource, values)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaces := h.oauthAuthorizeWorkspaces(r, session.UserID, scopes)
	if len(workspaces) == 0 {
		writeProblem(w, http.StatusForbidden, "oauth-forbidden", "The authorization request cannot be completed.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ClientName string                        `json:"clientName"`
		Scopes     []string                      `json:"scopes"`
		Workspaces []oauthAuthorizeWorkspaceJSON `json:"workspaces"`
		Params     oauthAuthorizeParamsJSON      `json:"params"`
	}{
		ClientName: client.Name,
		Scopes:     identity.OAuthScopeNames(scopes),
		Workspaces: workspaces,
		Params: oauthAuthorizeParamsJSON{
			ClientID: params.ClientID, RedirectURI: params.RedirectURI,
			CodeChallenge: params.CodeChallenge, CodeChallengeMethod: "S256",
			Resource: params.Resource, Scope: params.Scope, State: params.State,
		},
	})
}

// oauthAuthorizeWorkspaces lists workspaces where the user holds every
// requested scope, matching the legacy consent page.
func (h *Handler) oauthAuthorizeWorkspaces(r *http.Request, userID identity.UserID, scopes []identity.Permission) []oauthAuthorizeWorkspaceJSON {
	workspaces, err := h.identity.ListWorkspaces(r.Context(), userID)
	if err != nil {
		return nil
	}
	var choices []oauthAuthorizeWorkspaceJSON
	for _, workspace := range workspaces {
		allowed := true
		for _, scope := range scopes {
			actor := identity.Principal{UserID: userID, WorkspaceID: workspace.ID, AuthMethod: "session"}
			if _, err := h.identity.PlanResourceAccess(r.Context(), actor, workspace.ID, scope); err != nil {
				allowed = false
				break
			}
		}
		if allowed {
			choices = append(choices, oauthAuthorizeWorkspaceJSON{ID: workspace.ID.String(), Name: workspace.Name})
		}
	}
	return choices
}

type oauthAuthorizeDecision struct {
	Decision            string `json:"decision"`
	WorkspaceID         string `json:"workspaceId"`
	ClientID            string `json:"clientId"`
	RedirectURI         string `json:"redirectUri"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	Resource            string `json:"resource"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
}

// oauthAuthorizeDecision records approve/deny. Session + CSRF required (the
// service credential and exact origin are middleware checks). Every field is
// re-validated through the shared authorize validation, approve re-checks
// workspace scopes in the identity transaction, and the only redirect target
// returned is built by Go from the client's registered URIs.
func (h *Handler) oauthAuthorizeDecision(w http.ResponseWriter, r *http.Request) {
	if h.mcpResource == "" {
		writeProblem(w, http.StatusNotFound, "oauth-unavailable", "Authorization is unavailable.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input oauthAuthorizeDecision
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	values := url.Values{
		"response_type":         {"code"},
		"client_id":             {input.ClientID},
		"redirect_uri":          {input.RedirectURI},
		"code_challenge":        {input.CodeChallenge},
		"code_challenge_method": {input.CodeChallengeMethod},
		"resource":              {input.Resource},
		"scope":                 {input.Scope},
		"state":                 {input.State},
	}
	params, client, scopes, err := h.identity.ValidateOAuthAuthorizeRequest(r.Context(), h.mcpResource, values)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
		return
	}
	switch input.Decision {
	case "deny":
		target, err := identity.BuildOAuthRedirect(client, params.RedirectURI, url.Values{
			"error": {"access_denied"}, "state": {params.State},
		})
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
			return
		}
		writeJSON(w, http.StatusOK, oauthAuthorizeDecisionResult{RedirectURL: target})
		return
	case "approve":
	default:
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	code, err := h.identity.ApproveOAuthConsent(r.Context(), session, identity.ParseWorkspaceIDOrZero(input.WorkspaceID),
		client.ClientID, scopes, params.RedirectURI, params.CodeChallenge, params.Resource, audit)
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "oauth-forbidden", "The authorization request cannot be completed.", requestID(r))
		return
	case errors.Is(err, identity.ErrOAuthInvalidRequest), errors.Is(err, identity.ErrOAuthInvalidClient):
		writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
		return
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "oauth-decision-failed", "Unable to complete authorization.", requestID(r))
		return
	}
	target, err := identity.BuildOAuthRedirect(client, params.RedirectURI, url.Values{
		"code": {code}, "state": {params.State},
	})
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "oauth-invalid-request", "The authorization request is invalid.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, oauthAuthorizeDecisionResult{RedirectURL: target})
}
