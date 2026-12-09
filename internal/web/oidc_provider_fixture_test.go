//go:build oidcfixture

package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestOIDCProviderFailureAllowsSafeLocalRetry(t *testing.T) {
	var issuer string
	var tokenRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
				"jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"},
				"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/token":
			tokenRequests.Add(1)
			http.Error(w, "provider-private-error", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL
	cfg := config.OIDC{
		Enabled: true, ProviderID: "company", ProviderName: "Company", IssuerURL: issuer,
		ClientID: "fixture-client", ClientSecret: "fixture-client-secret",
		RedirectURL: "https://app.example.com/auth/oidc/company/callback",
	}
	ctx := context.Background()
	if _, err := identity.NewOIDCRegistry(ctx, cfg); err == nil {
		t.Fatal("production registry accepted a loopback issuer")
	}
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(ctx, cfg, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	handler, _, _, _ := testWebRaw(t, 0)
	handler.oidc = registry
	routes := handler.Routes()
	start := request(routes, http.MethodGet, "/auth/oidc/company", nil, nil, nil)
	if start.Code != http.StatusFound {
		t.Fatalf("OIDC start status = %d", start.Code)
	}
	authorize, err := url.Parse(start.Header().Get("Location"))
	if err != nil || authorize.Scheme != "https" || authorize.Host != strings.TrimPrefix(issuer, "https://") || authorize.Path != "/authorize" {
		t.Fatalf("unexpected authorization redirect: %q", start.Header().Get("Location"))
	}
	cookies := start.Result().Cookies()
	state := responseCookie(start, "oidc_state").Value
	if state == "" || authorize.Query().Get("state") != state {
		t.Fatal("authorization redirect lacks matching state")
	}
	callback := "/auth/oidc/company/callback?" + url.Values{"state": {state}, "code": {"fixture-code-secret"}}.Encode()
	page := request(routes, http.MethodGet, callback, nil, cookies, nil)
	if page.Code != http.StatusUnauthorized || !strings.Contains(page.Body.String(), "The identity provider sign-in could not be completed.") {
		t.Fatalf("provider failure status = %d, missing safe error", page.Code)
	}
	if tokenRequests.Load() == 0 {
		t.Fatal("callback did not contact the issuer token endpoint")
	}
	for _, secret := range []string{"provider-private-error", "fixture-code-secret", "fixture-client-secret", state,
		responseCookie(start, "oidc_browser").Value, responseCookie(start, "oidc_verifier").Value, responseCookie(start, "oidc_nonce").Value} {
		if secret == "" || strings.Contains(page.Body.String(), secret) || strings.Contains(page.Header().Get("Location"), secret) {
			t.Fatal("callback exposed a secret or started without required cookies")
		}
	}
	csrf := responseCookie(page, "login_csrf")
	if csrf.Value == "" || !csrf.HttpOnly || !csrf.Secure || csrf.SameSite != http.SameSiteLaxMode ||
		!strings.Contains(page.Body.String(), `name="csrf" value="`+csrf.Value+`"`) {
		t.Fatal("provider failure did not provide a protected login form")
	}
	beforeReplay := tokenRequests.Load()
	replay := request(routes, http.MethodGet, callback, nil, cookies, nil)
	if replay.Code != http.StatusUnauthorized || tokenRequests.Load() != beforeReplay {
		t.Fatal("failed OIDC transaction was reusable")
	}
	login := request(routes, http.MethodPost, "/login", url.Values{
		"csrf": {csrf.Value}, "email": {"owner@example.com"},
		"password": {"long-enough-password"}, "return_to": {"//evil.example/"},
	}, []*http.Cookie{csrf}, nil)
	if login.Code != http.StatusSeeOther || login.Header().Get("Location") != "/" {
		t.Fatalf("local retry = %d, location %q", login.Code, login.Header().Get("Location"))
	}
	if responseCookie(login, "session").Value == "" {
		t.Fatal("local retry did not create a session")
	}

	// Linking uses the authenticated session rather than the anonymous OIDC browser cookie.
	sessionCookies := []*http.Cookie{responseCookie(login, "session"), responseCookie(login, "csrf")}
	sessionCSRF := sessionCookies[1].Value
	security := request(routes, http.MethodGet, "/security", nil, sessionCookies, nil)
	if security.Code != http.StatusOK || sessionCSRF == "" ||
		!strings.Contains(security.Body.String(), `action="/security" method="post"`) ||
		!strings.Contains(security.Body.String(), `value="company"`) {
		t.Fatal("authenticated security page lacks the provider linking form")
	}
	form := url.Values{"csrf": {sessionCSRF}, "provider": {"company"}, "password": {"long-enough-password"}}
	withoutCSRF := url.Values{"provider": {"company"}, "password": {"long-enough-password"}}
	if rejected := request(routes, http.MethodPost, "/security", withoutCSRF, sessionCookies, nil); rejected.Code != http.StatusForbidden {
		t.Fatalf("link without CSRF = %d", rejected.Code)
	}
	link := request(routes, http.MethodPost, "/security", form, sessionCookies, nil)
	if link.Code != http.StatusFound {
		t.Fatalf("link start = %d", link.Code)
	}
	linkState := responseCookie(link, "oidc_state").Value
	if linkState == "" || responseCookie(link, "oidc_flow").Value != "link" {
		t.Fatal("link start lacks its transaction cookies")
	}
	linkCookies := append(append([]*http.Cookie{}, sessionCookies...), link.Result().Cookies()...)
	linkCallback := "/auth/oidc/company/callback?" + url.Values{"state": {linkState}, "code": {"link-code-secret"}}.Encode()
	beforeLink := tokenRequests.Load()
	failedLink := request(routes, http.MethodGet, linkCallback, nil, linkCookies, nil)
	afterLink := tokenRequests.Load()
	if failedLink.Code != http.StatusUnauthorized || afterLink <= beforeLink ||
		!strings.Contains(failedLink.Body.String(), "The identity provider sign-in could not be completed.") {
		t.Fatalf("link provider failure: status=%d token requests=%d before=%d safe message=%t", failedLink.Code, afterLink, beforeLink, strings.Contains(failedLink.Body.String(), "The identity provider sign-in could not be completed."))
	}
	for _, secret := range []string{"provider-private-error", "fixture-client-secret", "link-code-secret", linkState,
		responseCookie(link, "oidc_verifier").Value, responseCookie(link, "oidc_nonce").Value, sessionCookies[0].Value} {
		if secret == "" || strings.Contains(failedLink.Body.String(), secret) || strings.Contains(failedLink.Header().Get("Location"), secret) {
			t.Fatal("link provider failure exposed a secret or lacked a transaction cookie")
		}
	}
	replayedLink := request(routes, http.MethodGet, linkCallback, nil, linkCookies, nil)
	if replayedLink.Code != http.StatusUnauthorized || tokenRequests.Load() != afterLink {
		t.Fatal("failed link transaction was reusable")
	}
	security = request(routes, http.MethodGet, "/security", nil, sessionCookies, nil)
	if security.Code != http.StatusOK || !strings.Contains(security.Body.String(), `action="/security" method="post"`) {
		t.Fatal("provider failure did not preserve the authenticated security page")
	}
	retryLink := request(routes, http.MethodPost, "/security", form, sessionCookies, nil)
	if retryLink.Code != http.StatusFound || responseCookie(retryLink, "oidc_state").Value == "" ||
		responseCookie(retryLink, "oidc_state").Value == linkState {
		t.Fatal("provider failure did not allow a fresh link attempt")
	}
}
