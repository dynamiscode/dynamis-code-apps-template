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

func TestMCPConsentRejectsMalformedRequestsAndRecovers(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspace, _ := testWebConfigured(t, 10, false, func(h *Handler) { h.EnableMCPOAuth(consentResource) })
	client, err := auth.RegisterOAuthClient(ctx, "Consent client", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value}}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}

	for _, tc := range []struct {
		name   string
		key    string
		values []string
	}{
		{"response type", "response_type", []string{"token"}},
		{"client", "client_id", []string{"unknown"}},
		{"redirect", "redirect_uri", []string{"https://evil.example/callback"}},
		{"resource", "resource", []string{"https://evil.example/mcp"}},
		{"scope", "scope", []string{"resources:invented"}},
		{"challenge method", "code_challenge_method", []string{"plain"}},
		{"malformed challenge", "code_challenge", []string{"short"}},
		{"duplicate state", "state", []string{"first", "second"}},
		{"oversized state", "state", []string{strings.Repeat("x", 513)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := consentQuery(client.ClientID)
			params[tc.key] = tc.values
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				path := "/oauth/authorize"
				var form url.Values
				if method == http.MethodGet {
					path += "?" + params.Encode()
				} else {
					form = params
				}
				response := request(handler, method, path, form, cookies, nil)
				if response.Code != http.StatusBadRequest || response.Header().Get("Location") != "" {
					t.Fatalf("%s: status %d location %q", method, response.Code, response.Header().Get("Location"))
				}
			}
		})
	}
	params := consentQuery(client.ClientID)
	if response := request(handler, http.MethodGet, "/oauth/authorize?"+params.Encode()+";bad=1", nil, cookies, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("malformed query: %d", response.Code)
	}
	params.Set("csrf", cookies[1].Value)
	params.Set("workspace_id", workspace.String())
	for _, decision := range []string{"", "invalid"} {
		params.Set("decision", decision)
		if response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("decision %q: %d", decision, response.Code)
		}
	}
	params.Set("decision", "approve")
	params.Set("workspace_id", "0")
	if response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil); response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized workspace: %d", response.Code)
	}
	params.Del("workspace_id")
	if response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil); response.Code != http.StatusForbidden {
		t.Fatalf("approval without workspace: %d", response.Code)
	}
	params.Set("workspace_id", workspace.String())
	response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(response.Header().Get("Location"))
	if response.Code != http.StatusSeeOther || err != nil || location.Query().Get("code") == "" {
		t.Fatalf("valid approval after errors: %d %q", response.Code, response.Header().Get("Location"))
	}
}

func TestMCPConsentDenialWithoutWorkspace(t *testing.T) {
	ctx := context.Background()
	handler, auth, _, _ := testWebConfigured(t, 10, false, func(h *Handler) { h.EnableMCPOAuth(consentResource) })
	redirect := consentRedirect + "?keep=value&code=old&error=old&state=old"
	client, err := auth.RegisterOAuthClient(ctx, "Consent client", []string{redirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	loginPage := request(handler, http.MethodGet, "/login", nil, nil, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf")
	loggedIn := request(handler, http.MethodPost, "/login", url.Values{"email": {"owner@example.com"}, "password": {"long-enough-password"}, "csrf": {loginCSRF.Value}}, []*http.Cookie{loginCSRF}, nil)
	cookies := []*http.Cookie{responseCookie(loggedIn, "session"), responseCookie(loggedIn, "csrf")}
	params := consentQuery(client.ClientID)
	params.Set("redirect_uri", redirect)
	params.Set("decision", "deny")
	params.Del("state")
	if response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil); response.Code != http.StatusForbidden {
		t.Fatalf("denial without CSRF: %d", response.Code)
	}
	params.Set("csrf", cookies[1].Value)
	response := request(handler, http.MethodPost, "/oauth/authorize", params, cookies, nil)
	location, err := url.Parse(response.Header().Get("Location"))
	if response.Code != http.StatusSeeOther || err != nil || location.Query().Get("error") != "access_denied" ||
		location.Query().Has("code") || location.Query().Has("state") || location.Query().Get("keep") != "value" {
		t.Fatalf("denial: %d %q", response.Code, response.Header().Get("Location"))
	}
}
