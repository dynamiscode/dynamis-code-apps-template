//go:build oidcfixture

package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestOwnershipOIDCDenialWithTransaction(t *testing.T) {
	var issuer string
	var tokenRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			tokenRequests.Add(1)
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
	defer server.Close()
	issuer = server.URL
	ctx := context.Background()
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(ctx, config.OIDC{Enabled: true, ProviderID: "company", IssuerURL: issuer, ClientID: "client", RedirectURL: "https://app.example.com/auth/oidc/company/callback"}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	handler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	handler.oidc = registry
	var target identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "oidc-denial@example.com", owner.UserID).Scan(&target); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspace, target, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	local, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ProposeOwnershipTransfer(ctx, local.Secret, workspace, member, identity.OwnershipReauthentication{Password: "long-enough-password"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, target, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	transaction, _, err := registry.BeginOwnershipReauthentication(ctx, auth, session.Secret, workspace, "accept", 0)
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{
		{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret},
		{Name: "oidc_flow", Value: "ownership"}, {Name: "oidc_state", Value: transaction.State},
		{Name: "oidc_verifier", Value: transaction.PKCEVerifier}, {Name: "oidc_nonce", Value: transaction.Nonce},
		{Name: "ownership_context", Value: workspace.String() + ":accept:"},
	}
	routes := handler.Routes()
	callback := "/auth/oidc/company/callback?error=access_denied&state=" + transaction.State
	otherSession, err := auth.CreateSession(ctx, owner.UserID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies[0] = &http.Cookie{Name: "session", Value: otherSession.Secret}
	if wrongUser := request(routes, http.MethodGet, callback, nil, cookies, nil); wrongUser.Code != http.StatusUnauthorized || wrongUser.Header().Get("Location") != "" {
		t.Fatalf("cross-user denial status = %d", wrongUser.Code)
	}
	cookies[0] = &http.Cookie{Name: "session", Value: session.Secret}
	cookies[3] = &http.Cookie{Name: "oidc_state", Value: "wrong-state"}
	if wrongState := request(routes, http.MethodGet, "/auth/oidc/company/callback?error=access_denied&state=wrong-state", nil, cookies, nil); wrongState.Code != http.StatusUnauthorized || wrongState.Header().Get("Location") != "" {
		t.Fatalf("unknown state denial status = %d", wrongState.Code)
	}
	cookies[3] = &http.Cookie{Name: "oidc_state", Value: transaction.State}
	response := request(routes, http.MethodGet, callback, nil, cookies, nil)
	path := "/workspaces/" + workspace.String() + "/ownership?reauth=failed"
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != path {
		t.Fatalf("denial status = %d, location = %q", response.Code, response.Header().Get("Location"))
	}
	if replay := request(routes, http.MethodGet, callback, nil, cookies, nil); replay.Code != http.StatusUnauthorized || replay.Header().Get("Location") != "" {
		t.Fatalf("replay status = %d", replay.Code)
	}
	page := request(routes, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Reauthentication failed") || !strings.Contains(page.Body.String(), "Reauthenticate") {
		t.Fatalf("retry page status = %d, missing retry message or action", page.Code)
	}
	if _, err := auth.AuthenticateSession(ctx, session.Secret); err != nil {
		t.Fatalf("session changed: %v", err)
	}
	if _, err := auth.PendingOwnershipTransfer(ctx, target, workspace); err != nil {
		t.Fatalf("pending transfer changed: %v", err)
	}
	if tokenRequests.Load() != 0 {
		t.Fatal("denial contacted the provider after discovery")
	}
}
