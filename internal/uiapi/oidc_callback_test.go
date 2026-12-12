package uiapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func oidcCallbackRequest(handler http.Handler, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/oidc-callback", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func oidcFlowCookies(state string) []*http.Cookie {
	return []*http.Cookie{
		{Name: "oidc_flow", Value: "login"},
		{Name: "oidc_browser", Value: "browser-session-secret"},
		{Name: "oidc_state", Value: state},
		{Name: "oidc_verifier", Value: "verifier-secret"},
		{Name: "oidc_nonce", Value: "nonce-secret"},
	}
}

func linkFlowCookies() []*http.Cookie {
	cookies := oidcFlowCookies("state-secret")
	cookies[0].Value = "link"
	return cookies
}

// Every callback failure is the same generic problem: no session secrets, no
// provider detail, and none of the code/state/transaction secrets echoed back.
func TestOIDCCallbackFailuresAreGenericAndNeverAuthenticate(t *testing.T) {
	service, _ := testIdentity(t)
	if _, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	registry, err := identity.NewOIDCRegistry(context.Background(), config.OIDC{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithOIDC(registry))
	noRegistry := New(service, "service-secret", "https://app.example")

	cases := []struct {
		name    string
		handler http.Handler
		body    string
		cookies []*http.Cookie
	}{
		{name: "registry disabled", handler: handler, body: `{"providerId":"company","code":"code-secret","state":"state-secret"}`, cookies: oidcFlowCookies("state-secret")},
		{name: "no registry", handler: noRegistry, body: `{"providerId":"company","code":"code-secret","state":"state-secret"}`, cookies: oidcFlowCookies("state-secret")},
		{name: "provider denied", handler: handler, body: `{"providerId":"company","state":"state-secret","error":"access_denied"}`, cookies: oidcFlowCookies("state-secret")},
		{name: "tampered state", handler: handler, body: `{"providerId":"company","code":"code-secret","state":"state-secret"}`, cookies: oidcFlowCookies("other-state")},
		{name: "missing state cookie", handler: handler, body: `{"providerId":"company","code":"code-secret","state":"state-secret"}`, cookies: oidcFlowCookies("")[:4]},
		{name: "missing code", handler: handler, body: `{"providerId":"company","state":"state-secret"}`, cookies: oidcFlowCookies("state-secret")},
		{name: "link flow rejected", handler: handler, body: `{"providerId":"company","code":"code-secret","state":"state-secret"}`, cookies: linkFlowCookies()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := oidcCallbackRequest(tc.handler, tc.body, tc.cookies...)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; body %s", response.Code, response.Body.String())
			}
			body := response.Body.String()
			if !strings.Contains(body, `"code":"oidc-callback-failed"`) || !strings.Contains(body, "The identity provider sign-in could not be completed.") {
				t.Fatalf("expected one generic problem, got %s", body)
			}
			for _, secret := range []string{"code-secret", "state-secret", "other-state", "verifier-secret", "nonce-secret", "browser-session-secret", "sessionSecret", "csrfSecret"} {
				if strings.Contains(body, secret) {
					t.Fatalf("response exposed %q: %s", secret, body)
				}
			}
		})
	}
}
