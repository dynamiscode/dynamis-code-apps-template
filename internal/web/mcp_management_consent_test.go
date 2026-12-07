package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestMCPManagementConsentScopes(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspace, _ := testWebConfigured(t, 10, false, func(h *Handler) { h.EnableMCPOAuth(consentResource) })
	client, err := auth.RegisterOAuthClient(ctx, "Management client", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value}}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	params := consentQuery(client.ClientID)
	params.Set("scope", "workspace:read workspace:update invitations:read invitations:create")
	page := request(handler, http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "approve or reject management requests") || !strings.Contains(page.Body.String(), "request management grant changes") {
		t.Fatalf("management consent: %d %s", page.Code, page.Body.String())
	}
	params.Set("decision", "approve")
	params.Set("workspace_id", workspace.String())
	params.Set("csrf", cookies[1].Value)
	approved := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(approved.Header().Get("Location"))
	if approved.Code != http.StatusSeeOther || err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve management consent: %d %s", approved.Code, approved.Header().Get("Location"))
	}
	tokens, err := auth.ExchangeOAuthCode(ctx, location.Query().Get("code"), client.ClientID, consentRedirect, consentVerifier, consentResource, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.AuthenticateOAuthAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, permission := range []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate, "invitations:read", "invitations:create"} {
		if _, err := auth.AuthorizePrincipal(ctx, principal, workspace, permission); err != nil {
			t.Fatalf("approved scope %s: %v", permission, err)
		}
	}
}

func TestMCPWorkspaceDeleteConsentScope(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspace, _ := testWebConfigured(t, 10, false, func(h *Handler) { h.EnableMCPOAuth(consentResource) })
	client, err := auth.RegisterOAuthClient(ctx, "Deletion client", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value}}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	params := consentQuery(client.ClientID)
	params.Set("scope", "workspace:delete")
	page := request(handler, http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Delete the workspace") || !strings.Contains(page.Body.String(), `value="`+workspace.String()+`"`) {
		t.Fatalf("deletion consent: %d %s", page.Code, page.Body.String())
	}
	params.Set("decision", "approve")
	params.Set("workspace_id", workspace.String())
	params.Set("csrf", cookies[1].Value)
	approved := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(approved.Header().Get("Location"))
	if approved.Code != http.StatusSeeOther || err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve deletion consent: %d %s", approved.Code, approved.Header().Get("Location"))
	}
	tokens, err := auth.ExchangeOAuthCode(ctx, location.Query().Get("code"), client.ClientID, consentRedirect, consentVerifier, consentResource, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.AuthenticateOAuthAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.AuthorizePrincipal(ctx, principal, workspace, identity.WorkspaceDelete); err != nil {
		t.Fatalf("approved deletion scope: %v", err)
	}
	if _, err := auth.AuthorizePrincipal(ctx, principal, workspace, identity.WorkspaceUpdate); err == nil {
		t.Fatal("deletion-only token granted workspace update")
	}
}
