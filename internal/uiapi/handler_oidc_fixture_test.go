//go:build oidcfixture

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

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type oidcBeginFixtureResult struct {
	AuthorizeURL   string `json:"authorizeUrl"`
	BrowserSession string `json:"browserSession"`
	State          string `json:"state"`
	PKCEVerifier   string `json:"pkceVerifier"`
	Nonce          string `json:"nonce"`
	ProviderID     string `json:"providerId"`
	ReturnTo       string `json:"returnTo"`
	ExpiresAt      string `json:"expiresAt"`
}

func oidcBeginFixtureHandler(t *testing.T) http.Handler {
	t.Helper()
	var issuer string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
			"jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	}))
	t.Cleanup(server.Close)
	issuer = server.URL
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(context.Background(), config.OIDC{
		Enabled: true, ProviderID: "company", ProviderName: "Company", IssuerURL: issuer,
		ClientID: "fixture-client", ClientSecret: "fixture-client-secret",
		RedirectURL: "https://app.example.com/auth/oidc/company/callback",
	}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	service, _ := testIdentity(t)
	return New(service, "service-secret", "https://app.example", WithOIDC(registry))
}

func oidcPKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestOIDCBeginMapsTransactionToAuthorizeURL(t *testing.T) {
	handler := oidcBeginFixtureHandler(t)

	request := httptest.NewRequest(http.MethodGet, prefix+"/auth/oidc/company?returnTo="+url.QueryEscape("/workspaces/1?tab=home"), nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "oidc_browser", Value: "browser-123"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result oidcBeginFixtureResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	authorize, err := url.Parse(result.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	query := authorize.Query()
	challenge := oidcPKCEChallenge(result.PKCEVerifier)
	if authorize.Path != "/authorize" || query.Get("state") != result.State || query.Get("nonce") != result.Nonce ||
		query.Get("code_challenge") != challenge || query.Get("code_challenge_method") != "S256" ||
		query.Get("redirect_uri") != "https://app.example.com/auth/oidc/company/callback" ||
		query.Get("client_id") != "fixture-client" || query.Get("response_type") != "code" {
		t.Fatalf("authorize URL = %q", result.AuthorizeURL)
	}
	for _, scope := range []string{"openid", "profile", "email"} {
		if !strings.Contains(query.Get("scope"), scope) {
			t.Fatalf("authorize scope = %q, missing %q", query.Get("scope"), scope)
		}
	}
	if result.State == "" || result.PKCEVerifier == "" || result.Nonce == "" || result.ExpiresAt == "" {
		t.Fatalf("incomplete begin result: %+v", result)
	}
	if result.BrowserSession != "browser-123" || result.ProviderID != "company" || result.ReturnTo != "/workspaces/1?tab=home" {
		t.Fatalf("begin result = %+v", result)
	}
}

func TestOIDCBeginGeneratesBrowserSessionAndSanitizesReturn(t *testing.T) {
	handler := oidcBeginFixtureHandler(t)

	request := httptest.NewRequest(http.MethodGet, prefix+"/auth/oidc/company?returnTo="+url.QueryEscape("https://evil.example/phish"), nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result oidcBeginFixtureResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.BrowserSession == "" {
		t.Fatal("begin did not generate a browser session")
	}
	if result.ReturnTo != "/" {
		t.Fatalf("returnTo = %q, want sanitized /", result.ReturnTo)
	}
	if strings.Contains(result.AuthorizeURL, "evil.example") {
		t.Fatalf("authorize URL reflected returnTo: %q", result.AuthorizeURL)
	}
}
