package uiapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	oauthAuthorizeResource = "https://app.example/mcp"
	oauthAuthorizeRedirect = "https://client.example/callback"
	oauthAuthorizeVerifier = "consent-verifier-with-enough-entropy-0123456789"
)

type oauthAuthorizeFixture struct {
	handler   http.Handler
	disabled  http.Handler
	service   *identity.Service
	owner     identity.BootstrapResult
	session   identity.NewSession
	client    identity.OAuthClient
	challenge string
}

func newOAuthAuthorizeFixture(t *testing.T) oauthAuthorizeFixture {
	t.Helper()
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := service.RegisterOAuthClient(ctx, "Desk Client", []string{oauthAuthorizeRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(oauthAuthorizeVerifier))
	return oauthAuthorizeFixture{
		handler:   New(service, "service-secret", "https://app.example", WithMCPOAuth(oauthAuthorizeResource)),
		disabled:  New(service, "service-secret", "https://app.example"),
		service:   service,
		owner:     owner,
		session:   session,
		client:    client,
		challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
	}
}

func (f oauthAuthorizeFixture) query() url.Values {
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {f.client.ClientID},
		"redirect_uri":          {oauthAuthorizeRedirect},
		"code_challenge":        {f.challenge},
		"code_challenge_method": {"S256"},
		"resource":              {oauthAuthorizeResource},
		"scope":                 {"resources:read"},
		"state":                 {"state-value-123"},
	}
}

func (f oauthAuthorizeFixture) authorizeRequest(handler http.Handler, method, path, body string, csrf string, signedIn bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if signedIn {
		request.AddCookie(&http.Cookie{Name: "session", Value: f.session.Secret})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func (f oauthAuthorizeFixture) decisionBody(t *testing.T, decision, workspaceID string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"decision":            decision,
		"workspaceId":         workspaceID,
		"clientId":            f.client.ClientID,
		"redirectUri":         oauthAuthorizeRedirect,
		"codeChallenge":       f.challenge,
		"codeChallengeMethod": "S256",
		"resource":            oauthAuthorizeResource,
		"scope":               "resources:read",
		"state":               "state-value-123",
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestOAuthAuthorizeUnavailableWhenMCPNotConfigured(t *testing.T) {
	f := newOAuthAuthorizeFixture(t)
	response := f.authorizeRequest(f.disabled, http.MethodGet, "/oauth/authorize?"+f.query().Encode(), "", "", true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("unconfigured authorize = %d, want 404: %s", response.Code, response.Body.String())
	}
	problem := decodeJSON(t, response)
	if problem["code"] != "oauth-unavailable" {
		t.Fatalf("problem code = %v, want oauth-unavailable", problem["code"])
	}
}

func TestOAuthAuthorizeValidatesRequestAndListsWorkspaces(t *testing.T) {
	f := newOAuthAuthorizeFixture(t)

	if response := f.authorizeRequest(f.handler, http.MethodGet, "/oauth/authorize?"+f.query().Encode(), "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out authorize = %d, want 401", response.Code)
	}

	badRedirect := f.query()
	badRedirect.Set("redirect_uri", "https://evil.example/callback")
	if response := f.authorizeRequest(f.handler, http.MethodGet, "/oauth/authorize?"+badRedirect.Encode(), "", "", true); response.Code != http.StatusBadRequest {
		t.Fatalf("unregistered redirect = %d, want 400: %s", response.Code, response.Body.String())
	}

	response := f.authorizeRequest(f.handler, http.MethodGet, "/oauth/authorize?"+f.query().Encode(), "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("valid authorize = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["clientName"] != "Desk Client" {
		t.Fatalf("clientName = %v, want Desk Client", body["clientName"])
	}
	scopes, _ := body["scopes"].([]any)
	if len(scopes) != 1 || scopes[0] != "resources:read" {
		t.Fatalf("scopes = %v, want [resources:read]", scopes)
	}
	workspaces, _ := body["workspaces"].([]any)
	if len(workspaces) != 1 {
		t.Fatalf("workspaces = %v, want the owner's workspace", workspaces)
	}
	workspace, _ := workspaces[0].(map[string]any)
	if workspace["name"] != "Alpha" || workspace["id"] == nil {
		t.Fatalf("workspace = %v, want Alpha with an id", workspace)
	}
	params, _ := body["params"].(map[string]any)
	if params["clientId"] != f.client.ClientID || params["redirectUri"] != oauthAuthorizeRedirect || params["state"] != "state-value-123" {
		t.Fatalf("params = %v, want validated echo", params)
	}
}

func TestOAuthAuthorizeApproveAndDenyReturnValidatedRedirects(t *testing.T) {
	f := newOAuthAuthorizeFixture(t)
	ctx := context.Background()

	forged := f.authorizeRequest(f.handler, http.MethodPost, "/oauth/authorize",
		f.decisionBody(t, "approve", f.owner.WorkspaceID.String()), "", true)
	if forged.Code != http.StatusForbidden {
		t.Fatalf("approve without CSRF = %d, want 403", forged.Code)
	}

	tampered := strings.Replace(f.decisionBody(t, "approve", f.owner.WorkspaceID.String()),
		oauthAuthorizeRedirect, "https://evil.example/callback", 1)
	if response := f.authorizeRequest(f.handler, http.MethodPost, "/oauth/authorize", tampered, f.session.CSRFSecret, true); response.Code != http.StatusBadRequest {
		t.Fatalf("approve with tampered redirect = %d, want 400: %s", response.Code, response.Body.String())
	}

	approved := f.authorizeRequest(f.handler, http.MethodPost, "/oauth/authorize",
		f.decisionBody(t, "approve", f.owner.WorkspaceID.String()), f.session.CSRFSecret, true)
	if approved.Code != http.StatusOK {
		t.Fatalf("approve = %d, want 200: %s", approved.Code, approved.Body.String())
	}
	location, err := url.Parse(decodeJSON(t, approved)["redirectUrl"].(string))
	if err != nil || location.Host != "client.example" || location.Query().Get("code") == "" || location.Query().Get("state") != "state-value-123" {
		t.Fatalf("approve redirect = %v, want code+state to client.example", approved.Body.String())
	}
	tokens, err := f.service.ExchangeOAuthCode(ctx, location.Query().Get("code"), f.client.ClientID, oauthAuthorizeRedirect,
		oauthAuthorizeVerifier, oauthAuthorizeResource, identity.AuditContext{})
	if err != nil || tokens.AccessToken == "" {
		t.Fatalf("exchange approved code = %v", err)
	}

	denied := f.authorizeRequest(f.handler, http.MethodPost, "/oauth/authorize",
		f.decisionBody(t, "deny", ""), f.session.CSRFSecret, true)
	if denied.Code != http.StatusOK {
		t.Fatalf("deny = %d, want 200: %s", denied.Code, denied.Body.String())
	}
	denyLocation, err := url.Parse(decodeJSON(t, denied)["redirectUrl"].(string))
	if err != nil || denyLocation.Query().Get("error") != "access_denied" || denyLocation.Query().Get("code") != "" || denyLocation.Query().Get("state") != "state-value-123" {
		t.Fatalf("deny redirect = %v, want access_denied+state", denied.Body.String())
	}
}
