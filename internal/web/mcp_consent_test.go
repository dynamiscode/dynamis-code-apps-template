package web

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	consentResource = "https://app.example.com/mcp"
	consentVerifier = "consent-verifier-with-enough-entropy-0123456789"
	consentRedirect = "https://client.example/callback"
)

func consentChallenge() string {
	sum := sha256.Sum256([]byte(consentVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func consentQuery(clientID string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {consentRedirect},
		"code_challenge": {consentChallenge()}, "code_challenge_method": {"S256"},
		"resource": {consentResource}, "scope": {"resources:read"}, "state": {"state-value-123"},
	}
}

func TestParseMCPCoreScopes(t *testing.T) {
	scopes, err := parseMCPScopes("resources:read resources:write resources:read")
	if err != nil || len(scopes) != 2 {
		t.Fatalf("scopes = %v, %v", scopes, err)
	}
	if _, err := parseMCPScopes("resources:invented"); err == nil {
		t.Fatal("unknown scope accepted")
	}
}

func TestParseMCPClientScopes(t *testing.T) {
	raw := "clients:read clients:create clients:update clients:archive clients:restore clients:delete client_fields:read client_fields:create client_fields:archive client_fields:restore client_fields:delete resources:read resources:write clients:read"
	scopes, err := parseMCPScopes(raw)
	if err != nil || len(scopes) != 13 {
		t.Fatalf("scopes = %v, %v", scopes, err)
	}
	if _, err := parseMCPScopes("clients:invented"); err == nil {
		t.Fatal("unknown scope accepted")
	}
}

func TestMCPConsentRequiresSessionAndApprovesOnce(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspaceID, _ := testWebConfigured(t, 10, false, func(h *Handler) {
		h.EnableMCPOAuth(consentResource)
	})
	client, err := auth.RegisterOAuthClient(ctx, "<script>alert(1)</script>Desk", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	query := consentQuery(client.ClientID).Encode()

	anonymous := request(handler, http.MethodGet, "/oauth/authorize?"+query, nil, nil, nil)
	if anonymous.Code != http.StatusSeeOther || !strings.HasPrefix(anonymous.Header().Get("Location"), "/login?return_to=") {
		t.Fatalf("anonymous consent = %d Location=%q", anonymous.Code, anonymous.Header().Get("Location"))
	}

	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{
		"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value},
	}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	csrf := cookies[1].Value

	localizedCookies := append(cookies, &http.Cookie{Name: "locale", Value: "es"})
	page := request(handler, http.MethodGet, "/oauth/authorize?"+query, nil, localizedCookies, nil)
	body := page.Body.String()
	if page.Code != http.StatusOK || page.Header().Get("Content-Language") != "es" ||
		page.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(body, `<title>Autorizar cliente MCP · Dynamis Code</title>`) ||
		!strings.Contains(body, `name="workspace_id" value="`+workspaceID.String()+`"`) ||
		strings.Contains(body, "data-webmcp-page") ||
		strings.Contains(body, "<script>alert(1)") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("consent page = %d %s", page.Code, body)
	}

	for _, required := range []string{`<!doctype html>`, `<meta name="viewport"`, `<main`, `<h1`} {
		if !strings.Contains(body, required) {
			t.Errorf("consent page lacks %s", required)
		}
	}
	if !hasHTMLRootLang(body, "es") || !strings.Contains(body, "Autorizar cliente MCP") {
		t.Errorf("consent page lacks Spanish language or heading: %s", body)
	}
	badRedirect := consentQuery(client.ClientID)
	badRedirect.Set("redirect_uri", "https://evil.example/callback")
	if rejected := request(handler, http.MethodGet, "/oauth/authorize?"+badRedirect.Encode(), nil, cookies, nil); rejected.Code != http.StatusBadRequest {
		t.Fatalf("unregistered redirect consent = %d", rejected.Code)
	} else if !strings.Contains(rejected.Body.String(), `role="alert"`) || !strings.Contains(rejected.Body.String(), `href="/"`) || rejected.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("invalid consent error page = %d %s headers=%+v", rejected.Code, rejected.Body.String(), rejected.Header())
	}
	wrongResource := consentQuery(client.ClientID)
	wrongResource.Set("resource", "https://other.example/mcp")
	if rejected := request(handler, http.MethodGet, "/oauth/authorize?"+wrongResource.Encode(), nil, cookies, nil); rejected.Code != http.StatusBadRequest {
		t.Fatalf("wrong resource consent = %d", rejected.Code)
	}
	if rejected := request(handler, http.MethodGet, "/oauth/authorize?"+wrongResource.Encode(), nil, cookies, nil); rejected.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("invalid consent cache policy = %q", rejected.Header().Get("Cache-Control"))
	}

	form := url.Values{
		"decision": {"approve"}, "workspace_id": {workspaceID.String()}, "csrf": {csrf},
	}
	for key, values := range consentQuery(client.ClientID) {
		form[key] = values
	}
	withoutCSRF := form.Encode()
	forged := request(handler, http.MethodPost, "/oauth/authorize", parseForm(t, withoutCSRF, "csrf"), cookies, nil)
	if forged.Code != http.StatusForbidden {
		t.Fatalf("POST without CSRF = %d", forged.Code)
	}

	approved := request(handler, http.MethodPost, "/oauth/authorize", form, cookies, nil)
	location, err := url.Parse(approved.Header().Get("Location"))
	if approved.Code != http.StatusSeeOther || err != nil || location.Host != "client.example" ||
		location.Query().Get("code") == "" || location.Query().Get("state") != "state-value-123" {
		t.Fatalf("approve = %d Location=%q", approved.Code, approved.Header().Get("Location"))
	}
	tokens, err := auth.ExchangeOAuthCode(ctx, location.Query().Get("code"), client.ClientID, consentRedirect,
		consentVerifier, consentResource, identity.AuditContext{})
	if err != nil || tokens.AccessToken == "" {
		t.Fatalf("exchange approved code = %v", err)
	}

	denied := request(handler, http.MethodPost, "/oauth/authorize", parseForm(t, withoutCSRFDeny(form), ""), cookies, nil)
	deniedLocation, _ := url.Parse(denied.Header().Get("Location"))
	if denied.Code != http.StatusSeeOther || deniedLocation.Query().Get("error") != "access_denied" ||
		deniedLocation.Query().Get("code") != "" {
		t.Fatalf("deny = %d Location=%q", denied.Code, denied.Header().Get("Location"))
	}
}

func parseForm(t *testing.T, encoded, drop string) url.Values {
	t.Helper()
	values, err := url.ParseQuery(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if drop != "" {
		values.Del(drop)
	}
	return values
}

func withoutCSRFDeny(form url.Values) string {
	copied := url.Values{}
	for key, values := range form {
		copied[key] = values
	}
	copied.Set("decision", "deny")
	return copied.Encode()
}

func TestMCPTransactionConsent(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspaceID, _ := testWebConfigured(t, 10, false, func(h *Handler) {
		h.EnableMCPOAuth(consentResource)
	})
	client, err := auth.RegisterOAuthClient(ctx, "Transactions client", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{
		"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value},
	}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	params := consentQuery(client.ClientID)
	params.Set("scope", "transactions:create payment_methods:read currencies:read")
	page := request(handler, http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, append(cookies, &http.Cookie{Name: "locale", Value: "es"}), nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Crear transacciones") || !strings.Contains(page.Body.String(), "Leer métodos de pago") {
		t.Fatalf("transaction consent page = %d %s", page.Code, page.Body.String())
	}
	params.Set("decision", "approve")
	params.Set("workspace_id", workspaceID.String())
	params.Set("csrf", cookies[1].Value)
	approved := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(approved.Header().Get("Location"))
	if approved.Code != http.StatusSeeOther || err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve transaction consent = %d %s", approved.Code, approved.Header().Get("Location"))
	}
	tokens, err := auth.ExchangeOAuthCode(ctx, location.Query().Get("code"), client.ClientID, consentRedirect, consentVerifier, consentResource, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.AuthenticateOAuthAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.PlanResourceAccess(ctx, principal, workspaceID, "transactions:create"); err != nil {
		t.Fatalf("approved transaction action: %v", err)
	}
	if _, err := auth.PlanResourceAccess(ctx, principal, workspaceID, "transactions:read"); err == nil {
		t.Fatal("unapproved transaction read was granted")
	}
}

func TestMCPClientCascadeConsent(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspaceID, _ := testWebConfigured(t, 10, false, func(h *Handler) { h.EnableMCPOAuth(consentResource) })
	client, err := auth.RegisterOAuthClient(ctx, "Client manager", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value}}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	params := consentQuery(client.ClientID)
	params.Set("scope", "clients:delete engagements:delete")
	page := request(handler, http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, append(cookies, &http.Cookie{Name: "locale", Value: "es"}), nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Eliminar clientes") || !strings.Contains(page.Body.String(), "Eliminar gestiones") {
		t.Fatalf("cascade consent page = %d %s", page.Code, page.Body.String())
	}
	params.Set("decision", "approve")
	params.Set("workspace_id", workspaceID.String())
	params.Set("csrf", cookies[1].Value)
	approved := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(approved.Header().Get("Location"))
	if approved.Code != http.StatusSeeOther || err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve cascade consent = %d", approved.Code)
	}
	tokens, err := auth.ExchangeOAuthCode(ctx, location.Query().Get("code"), client.ClientID, consentRedirect, consentVerifier, consentResource, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.AuthenticateOAuthAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []identity.Permission{"clients:delete", "engagements:delete"} {
		if _, err := auth.PlanResourceAccess(ctx, principal, workspaceID, scope); err != nil {
			t.Fatalf("approved %s: %v", scope, err)
		}
	}
}
