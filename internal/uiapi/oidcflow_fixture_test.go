//go:build oidcfixture

package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/oidcflow"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/go-jose/go-jose/v4"
)

func TestExtractedOIDCLoginAndReplay(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := jose.JSONWebKey{Key: &key.PublicKey, KeyID: "fixture-key", Algorithm: string(jose.RS256), Use: "sig"}
	var issuer string
	var nonce atomic.Value
	nonce.Store("")
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []jose.JSONWebKey{publicKey}})
		case "/token":
			token, err := signFixtureIDToken(key, issuer, nonce.Load().(string))
			if err != nil {
				http.Error(w, "signing failed", http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture-access-token", "token_type": "Bearer", "id_token": token})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	issuer = provider.URL
	ctx := context.Background()
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(ctx, config.OIDC{Enabled: true, ProviderID: "company", ProviderName: "Company", IssuerURL: issuer, ClientID: "fixture-client", ClientSecret: "fixture-client-secret", RedirectURL: "https://app.example.com/auth/oidc/company/callback"}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	service, _ := testIdentity(t)
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	h := oidcflow.New(service, registry)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/oidc/{providerId}", h.Begin)
	mux.HandleFunc("GET /auth/oidc/{providerId}/callback", h.Callback)
	local, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := registry.BeginLink(ctx, service, "company", local.ID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	nonce.Store(link.Nonce)
	linkRequest := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?code=fixture-code-secret&state="+url.QueryEscape(link.State), nil)
	for name, value := range map[string]string{"session": local.Secret, "oidc_flow": "link", "oidc_state": link.State, "oidc_verifier": link.PKCEVerifier, "oidc_nonce": link.Nonce} {
		linkRequest.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	linkResponse := httptest.NewRecorder()
	mux.ServeHTTP(linkResponse, linkRequest)
	if linkResponse.Code != http.StatusSeeOther || linkResponse.Header().Get("Location") != "/security" {
		t.Fatalf("link status = %d, location = %q: %s", linkResponse.Code, linkResponse.Header().Get("Location"), linkResponse.Body.String())
	}
	begin := httptest.NewRecorder()
	mux.ServeHTTP(begin, httptest.NewRequest(http.MethodGet, "/auth/oidc/company", nil))
	if begin.Code != http.StatusFound {
		t.Fatalf("begin status = %d: %s", begin.Code, begin.Body.String())
	}
	cookies := begin.Result().Cookies()
	values := make(map[string]string)
	for _, cookie := range cookies {
		values[cookie.Name] = cookie.Value
	}
	if values["oidc_browser"] == "" || values["oidc_state"] == "" || values["oidc_verifier"] == "" || values["oidc_nonce"] == "" {
		t.Fatalf("missing transaction cookies: %v", values)
	}
	nonce.Store(values["oidc_nonce"])
	callback := func(state string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?code=fixture-code-secret&state="+url.QueryEscape(state), nil)
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	wrong := callback("wrong-state")
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong state status = %d", wrong.Code)
	}
	duplicate := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?code=fixture-code-secret&state="+url.QueryEscape(values["oidc_state"])+"&state=other", nil)
	for _, cookie := range cookies {
		duplicate.AddCookie(cookie)
	}
	duplicateResponse := httptest.NewRecorder()
	mux.ServeHTTP(duplicateResponse, duplicate)
	if duplicateResponse.Code != http.StatusUnauthorized {
		t.Fatalf("duplicate state status = %d", duplicateResponse.Code)
	}
	response := callback(values["oidc_state"])
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
		t.Fatalf("callback status = %d, location = %q: %s", response.Code, response.Header().Get("Location"), response.Body.String())
	}
	var secret string
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "session" {
			secret = cookie.Value
		}
	}
	if _, err := service.AuthenticateSession(ctx, secret); err != nil {
		t.Fatalf("session not authenticated: %v", err)
	}
	if replay := callback(values["oidc_state"]); replay.Code != http.StatusUnauthorized {
		t.Fatalf("replay status = %d", replay.Code)
	}
}
