package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func oidcBeginRequest(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertOIDCUnavailable(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if got := response.Header().Get("Location"); got != "" {
		t.Fatalf("failed initiation redirected to %q", got)
	}
	body := response.Body.String()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(strings.NewReader(body)).Decode(&problem); err != nil {
		t.Fatal(err)
	}
	if problem.Code != "oidc-provider-unavailable" {
		t.Fatalf("problem code = %q, want oidc-provider-unavailable", problem.Code)
	}
	return body
}

func TestOIDCBeginWithoutRegistryFailsClosed(t *testing.T) {
	handler := New(nil, "service-secret", "https://app.example")
	assertOIDCUnavailable(t, oidcBeginRequest(t, handler, prefix+"/auth/oidc/company"))
}

func TestOIDCBeginUnknownProviderFailsClosed(t *testing.T) {
	registry, err := identity.NewOIDCRegistry(context.Background(), config.OIDC{Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(nil, "service-secret", "https://app.example", WithOIDC(registry))

	response := oidcBeginRequest(t, handler, prefix+"/auth/oidc/missing?returnTo=https://evil.example/phish")
	body := assertOIDCUnavailable(t, response)
	for _, leaked := range []string{"evil.example", "phish"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("error body reflected untrusted returnTo %q", leaked)
		}
	}
}
