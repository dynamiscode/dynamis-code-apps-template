//go:build oidcfixture

package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Success and exchange-failure paths against a loopback TLS provider fixture
// (the production registry accepts only public HTTPS issuers). Run with
// `go test -tags oidcfixture ./internal/uiapi/ -run TestOIDCCallback`.
func TestOIDCCallbackCompletesLoginAndRejectsReplay(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := jose.JSONWebKey{Key: &key.PublicKey, KeyID: "fixture-key", Algorithm: string(jose.RS256), Use: "sig"}
	var issuer string
	var nonce atomic.Value
	nonce.Store("")
	var tokenRequests atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
				"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []jose.JSONWebKey{publicKey}})
		case "/token":
			tokenRequests.Add(1)
			token, err := signFixtureIDToken(key, issuer, nonce.Load().(string))
			if err != nil {
				http.Error(w, "could not sign fixture token", http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "fixture-access-token", "token_type": "Bearer", "id_token": token,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	issuer = provider.URL

	ctx := context.Background()
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(ctx, config.OIDC{
		Enabled: true, ProviderID: "company", ProviderName: "Company", IssuerURL: issuer,
		ClientID: "fixture-client", ClientSecret: "fixture-client-secret",
		RedirectURL: "https://app.example.com/auth/oidc/company/callback",
	}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	service, _ := testIdentity(t)
	if _, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithOIDC(registry))

	begin := func() (cookies []*http.Cookie, state string) {
		t.Helper()
		transaction, _, err := registry.Begin(ctx, service, "company", "browser-session-value")
		if err != nil {
			t.Fatal(err)
		}
		nonce.Store(transaction.Nonce)
		return []*http.Cookie{
			{Name: "oidc_flow", Value: "login"},
			{Name: "oidc_browser", Value: "browser-session-value"},
			{Name: "oidc_state", Value: transaction.State},
			{Name: "oidc_verifier", Value: transaction.PKCEVerifier},
			{Name: "oidc_nonce", Value: transaction.Nonce},
		}, transaction.State
	}

	cookies, state := begin()
	body := `{"providerId":"company","code":"fixture-code-secret","state":"` + state + `","returnTo":"/workspaces/3"}`
	response := oidcCallbackRequest(handler, body, cookies...)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", response.Code, response.Body.String())
	}
	var result signInResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "signed_in" || result.SessionSecret == "" || result.CSRFSecret == "" || result.ExpiresAt == nil {
		t.Fatalf("unexpected callback result: %+v", result)
	}
	if result.ReturnTo != "/workspaces/3" {
		t.Fatalf("returnTo = %q, want state-bound /workspaces/3", result.ReturnTo)
	}
	for _, secret := range []string{"fixture-code-secret", state, "fixture-client-secret", "fixture-access-token"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Fatalf("response exposed %q", secret)
		}
	}

	// The session handed to the BFF is a real Go session.
	session, err := service.AuthenticateSession(ctx, result.SessionSecret)
	if err != nil || session.AuthMethod != "oidc" || session.OIDCProviderID != "company" {
		t.Fatalf("session = %+v, err %v", session, err)
	}

	// Replay: the consumed transaction cannot establish a second session.
	replay := oidcCallbackRequest(handler, body, cookies...)
	if replay.Code != http.StatusUnauthorized || strings.Contains(replay.Body.String(), "sessionSecret") {
		t.Fatalf("replay status = %d, body %s", replay.Code, replay.Body.String())
	}

	// An off-origin return target bound at initiation collapses to "/".
	evilCookies, evilState := begin()
	evilCookies = append(evilCookies, &http.Cookie{Name: "oidc_return", Value: "//evil.example/steal"})
	evil := oidcCallbackRequest(handler, `{"providerId":"company","code":"fixture-code-secret","state":"`+evilState+`","returnTo":"//evil.example/steal"}`, evilCookies...)
	if evil.Code != http.StatusOK {
		t.Fatalf("evil-return status = %d; body %s", evil.Code, evil.Body.String())
	}
	var evilResult signInResult
	if err := json.Unmarshal(evil.Body.Bytes(), &evilResult); err != nil {
		t.Fatal(err)
	}
	if evilResult.ReturnTo != "/" {
		t.Fatalf("returnTo = %q, want /", evilResult.ReturnTo)
	}
	if tokenRequests.Load() != 2 {
		t.Fatalf("token requests = %d, want 2 (replay must not re-exchange)", tokenRequests.Load())
	}
}

func signFixtureIDToken(key *rsa.PrivateKey, issuer, nonce string) (string, error) {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "fixture-key"),
	)
	if err != nil {
		return "", err
	}
	now := time.Now()
	return jwt.Signed(signer).Claims(map[string]any{
		"iss": issuer, "sub": "fixture-user", "aud": "fixture-client",
		"exp": now.Add(5 * time.Minute).Unix(), "iat": now.Unix(), "auth_time": now.Unix(), "nonce": nonce,
		"email": "oidc-user@example.com", "email_verified": true,
	}).Serialize()
}
