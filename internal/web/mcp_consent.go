package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

// EnableMCPOAuth turns on the browser consent page for the built-in MCP
// authorization server. It must be called before Routes.
func (h *Handler) EnableMCPOAuth(resourceURL string) {
	h.mcpResource = resourceURL
}

func (h *Handler) mcpAuthorizePage(writer http.ResponseWriter, request *http.Request) {
	values, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	params, client, scopes, err := h.validateMCPAuthorize(request.Context(), values)
	if err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	session, csrf, ok := h.consentSession(request)
	if !ok {
		h.redirect(writer, request, "/login?return_to="+url.QueryEscape(request.URL.RequestURI()))
		return
	}
	choices := h.consentWorkspaces(request.Context(), session.UserID, scopes)
	if len(choices) == 0 {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	h.render(writer, http.StatusOK, "mcp-consent.html", viewmodel.PageData{
		Title: "Authorize MCP client", CSRF: csrf,
		MCPConsent: &viewmodel.McpConsentView{ClientName: client.Name, Scopes: scopeNames(scopes), Workspaces: choices, Params: params},
	})
}

func (h *Handler) mcpAuthorize(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	params, client, scopes, err := h.validateMCPAuthorize(request.Context(), request.Form)
	if err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	session, _, ok := h.consentSession(request)
	if !ok {
		h.redirect(writer, request, "/login")
		return
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	switch request.FormValue("decision") {
	case "deny":
		h.redirectMCPResult(writer, request, client, params.RedirectURI, url.Values{
			"error": {"access_denied"}, "state": {params.State},
		})
		return
	case "approve":
	default:
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	code, err := h.identity.ApproveOAuthConsent(request.Context(), session, identity.ParseWorkspaceIDOrZero(request.FormValue("workspace_id")),
		client.ClientID, scopes, params.RedirectURI, params.CodeChallenge, params.Resource,
		auditContext(request))
	switch {
	case errors.Is(err, identity.ErrForbidden):
		h.renderError(writer, http.StatusForbidden)
		return
	case errors.Is(err, identity.ErrOAuthInvalidRequest), errors.Is(err, identity.ErrOAuthInvalidClient):
		h.renderError(writer, http.StatusBadRequest)
		return
	case err != nil:
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	h.redirectMCPResult(writer, request, client, params.RedirectURI, url.Values{
		"code": {code}, "state": {params.State},
	})
}

// validateMCPAuthorize checks the OAuth authorization request. Errors are shown
// on the page rather than redirected, because the redirect target is untrusted
// until the client and redirect URI have been matched.
func (h *Handler) validateMCPAuthorize(
	ctx context.Context,
	values url.Values,
) (viewmodel.McpAuthorizeParams, identity.OAuthClient, []identity.Permission, error) {
	params, client, scopes, err := h.identity.ValidateOAuthAuthorizeRequest(ctx, h.mcpResource, values)
	if err != nil {
		return viewmodel.McpAuthorizeParams{}, identity.OAuthClient{}, nil, err
	}
	return viewmodel.McpAuthorizeParams{
		ClientID: params.ClientID, RedirectURI: params.RedirectURI,
		CodeChallenge: params.CodeChallenge, Resource: params.Resource,
		Scope: params.Scope, State: params.State,
	}, client, scopes, nil
}

func parseMCPScopes(value string) ([]identity.Permission, error) {
	return identity.ParseMCPScopes(value)
}

func scopeNames(scopes []identity.Permission) []string {
	return identity.OAuthScopeNames(scopes)
}

// consentSession authenticates the browser session and returns its CSRF token.
func (h *Handler) consentSession(request *http.Request) (identity.Session, string, bool) {
	secret := cookieValue(request, "session")
	csrf := cookieValue(request, "csrf")
	if secret == "" || csrf == "" {
		return identity.Session{}, "", false
	}
	session, err := h.identity.AuthenticateSession(request.Context(), secret)
	if err != nil {
		return identity.Session{}, "", false
	}
	return session, csrf, true
}

// consentWorkspaces lists workspaces where the user holds every requested scope.
func (h *Handler) consentWorkspaces(ctx context.Context, userID identity.UserID, scopes []identity.Permission) []viewmodel.McpWorkspaceChoice {
	workspaces, err := h.identity.ListWorkspaces(ctx, userID)
	if err != nil {
		return nil
	}
	var choices []viewmodel.McpWorkspaceChoice
	for _, workspace := range workspaces {
		allowed := true
		for _, scope := range scopes {
			actor := identity.Principal{UserID: userID, WorkspaceID: workspace.ID, AuthMethod: "session"}
			if _, err := h.identity.PlanResourceAccess(ctx, actor, workspace.ID, scope); err != nil {
				allowed = false
				break
			}
		}
		if allowed {
			choices = append(choices, viewmodel.McpWorkspaceChoice{ID: workspace.ID.String(), Name: workspace.Name})
		}
	}
	return choices
}

// redirectMCPResult sends the browser back to the client. The target must be
// one of the client's registered redirect URIs; this is re-checked here so the
// guard is local to the redirect, not only in validation.
func (h *Handler) redirectMCPResult(
	writer http.ResponseWriter,
	request *http.Request,
	client identity.OAuthClient,
	redirectURI string,
	values url.Values,
) {
	target, err := identity.BuildOAuthRedirect(client, redirectURI, values)
	if err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	http.Redirect(writer, request, target, http.StatusSeeOther)
}
