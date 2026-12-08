//go:build oidclive

package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestPublicOIDCProviderFailureProbe(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	defer otel.SetTracerProvider(previous)
	defer provider.Shutdown(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	registry, err := identity.NewOIDCRegistry(ctx, config.OIDC{
		Enabled: true, ProviderID: "demo", ProviderName: "Demo",
		IssuerURL: "https://demo.duendesoftware.com", ClientID: "interactive.confidential",
		ClientSecret: "secret", RedirectURL: "https://app.example.com/auth/oidc/demo/callback",
	})
	if err != nil {
		t.Fatalf("public issuer discovery: %v", err)
	}
	handler, _, _, _ := testWebRaw(t, 0)
	handler.oidc = registry
	routes := handler.Routes()
	start := request(routes, http.MethodGet, "/auth/oidc/demo", nil, nil, nil)
	if start.Code != http.StatusFound {
		t.Fatalf("OIDC start status = %d", start.Code)
	}
	state := responseCookie(start, "oidc_state").Value
	if state == "" {
		t.Fatal("missing state")
	}
	exporter.Reset()
	callback := "/auth/oidc/demo/callback?" + url.Values{"state": {state}, "code": {"invalid-public-demo-code"}}.Encode()
	page := request(routes, http.MethodGet, callback, nil, start.Result().Cookies(), nil)
	if page.Code != http.StatusUnauthorized || !strings.Contains(page.Body.String(), "The identity provider sign-in could not be completed.") {
		t.Fatalf("failure status = %d or missing safe message", page.Code)
	}
	found := false
	for _, span := range exporter.GetSpans() {
		if span.Name != "HTTP POST" {
			continue
		}
		for _, attribute := range span.Attributes {
			if string(attribute.Key) == "http.response.status_code" && attribute.Value.AsInt64() >= 400 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("public issuer did not return an error to the token exchange")
	}
	if strings.Contains(page.Body.String(), "invalid-public-demo-code") {
		t.Fatal("provider code exposed")
	}
	csrf := responseCookie(page, "login_csrf")
	if csrf.Value == "" {
		t.Fatal("public issuer failure did not allow local login")
	}
	login := request(routes, http.MethodPost, "/login", url.Values{
		"csrf": {csrf.Value}, "email": {"owner@example.com"}, "password": {"long-enough-password"},
	}, []*http.Cookie{csrf}, nil)
	if login.Code != http.StatusSeeOther || responseCookie(login, "session").Value == "" {
		t.Fatal("local login did not recover from public issuer failure")
	}
}
