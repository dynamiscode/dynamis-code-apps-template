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

func extractedOIDCFixture(t *testing.T, service *identity.Service) (*identity.OIDCRegistry, http.Handler, *atomic.Value) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var issuer string
	nonce := &atomic.Value{}
	nonce.Store("")
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "fixture-key", Algorithm: string(jose.RS256), Use: "sig"}}})
		case "/token":
			token, err := signFixtureIDToken(key, issuer, nonce.Load().(string))
			if err != nil {
				http.Error(w, "signing failed", 500)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": token})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.Close)
	issuer = provider.URL
	registry, err := identity.NewOIDCRegistryForLoopbackTestFixture(context.Background(), config.OIDC{Enabled: true, ProviderID: "company", IssuerURL: issuer, ClientID: "fixture-client", ClientSecret: "secret", RedirectURL: "https://app.example.com/auth/oidc/company/callback"}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	h := oidcflow.New(service, registry)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/oidc/{providerId}", h.Begin)
	mux.HandleFunc("GET /auth/oidc/{providerId}/callback", h.Callback)
	return registry, mux, nonce
}

func extractedCallback(mux http.Handler, transaction identity.OIDCTransaction, flow, session, extraQuery string, extra ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?state="+url.QueryEscape(transaction.State)+extraQuery, nil)
	for name, value := range map[string]string{"session": session, "oidc_flow": flow, "oidc_state": transaction.State, "oidc_verifier": transaction.PKCEVerifier, "oidc_nonce": transaction.Nonce} {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	for _, c := range extra {
		req.AddCookie(c)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	return response
}

func TestExtractedOIDCInvitationAndMFA(t *testing.T) {
	f := testMFAIdentity(t)
	ctx := context.Background()
	registry, mux, nonce := extractedOIDCFixture(t, f.service)
	local, err := f.service.CreateSession(ctx, f.userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := registry.BeginLink(ctx, f.service, "company", local.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	nonce.Store(link.Nonce)
	response := extractedCallback(mux, link, "link", local.Secret, "&code=fixture-code")
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/security" {
		t.Fatalf("link = %d %s", response.Code, response.Header().Get("Location"))
	}
	workspaces, err := f.service.ListWorkspaces(ctx, f.userID)
	if err != nil || len(workspaces) != 1 {
		t.Fatalf("workspaces: %v", err)
	}
	invitation, err := f.service.CreateInvitation(ctx, identity.Principal{UserID: f.userID, WorkspaceID: workspaces[0].ID}, "invitee@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := f.service.BeginInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}

	begin := httptest.NewRecorder()
	mux.ServeHTTP(begin, httptest.NewRequest(http.MethodGet, "/auth/oidc/company", nil))
	cookies := begin.Result().Cookies()
	var state string
	for _, c := range cookies {
		if c.Name == "oidc_state" {
			state = c.Value
		}
		if c.Name == "oidc_nonce" {
			nonce.Store(c.Value)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?code=fixture-code&state="+url.QueryEscape(state), nil)
	req.AddCookie(&http.Cookie{Name: "invitation_handoff", Value: handoff.Token})
	req.AddCookie(&http.Cookie{Name: "invitation_handoff_binding", Value: handoff.Binding})
	for _, c := range cookies {
		req.AddCookie(c)
	}
	out := httptest.NewRecorder()
	mux.ServeHTTP(out, req)
	if out.Code != http.StatusSeeOther || out.Header().Get("Location") != "/mfa" {
		t.Fatalf("MFA = %d %s", out.Code, out.Header().Get("Location"))
	}
	var challenge, target, session string
	for _, c := range out.Result().Cookies() {
		switch c.Name {
		case "mfa_challenge":
			challenge = c.Value
		case "mfa_return_to":
			target = c.Value
		case "session":
			session = c.Value
		}
	}
	if challenge == "" || target != "/invitations/continue" || session != "" {
		t.Fatalf("MFA cookies: challenge=%t target=%q session=%t", challenge != "", target, session != "")
	}
}

func TestExtractedOIDCOwnershipDenial(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	ctx := context.Background()
	registry, mux, nonce := extractedOIDCFixture(t, f.service)
	session, err := f.service.CreateSession(ctx, f.owner.UserID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other := f.verifiedUser(t, "target@example.com")
	var target identity.MemberID
	if err := f.db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, f.owner.WorkspaceID, other.UserID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&target); err != nil {
		t.Fatal(err)
	}
	local, err := f.service.CreateSession(ctx, f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := registry.BeginLink(ctx, f.service, "company", local.ID, f.owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	nonce.Store(link.Nonce)
	if linked := extractedCallback(mux, link, "link", local.Secret, "&code=fixture-code"); linked.Code != http.StatusSeeOther {
		t.Fatalf("link = %d", linked.Code)
	}
	success, _, err := registry.BeginOwnershipReauthentication(ctx, f.service, session.Secret, f.owner.WorkspaceID, "propose", target)
	if err != nil {
		t.Fatal(err)
	}
	nonce.Store(success.Nonce)
	contextCookie := &http.Cookie{Name: "ownership_context", Value: f.owner.WorkspaceID.String() + ":propose:" + target.String()}
	otherSession, err := f.service.CreateSession(ctx, other.UserID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if rejected := extractedCallback(mux, success, "ownership", otherSession.Secret, "&code=fixture-code", contextCookie); rejected.Code == http.StatusSeeOther && rejected.Header().Get("Location") == "/workspaces/"+f.owner.WorkspaceID.String()+"/ownership?member_id="+target.String() {
		t.Fatal("cross-user reauthentication succeeded")
	}
	completed := extractedCallback(mux, success, "ownership", session.Secret, "&code=fixture-code", contextCookie)
	if completed.Code != http.StatusSeeOther || completed.Header().Get("Location") != "/workspaces/"+f.owner.WorkspaceID.String()+"/ownership?member_id="+target.String() {
		t.Fatalf("ownership success = %d %q", completed.Code, completed.Header().Get("Location"))
	}
	var proof string
	for _, c := range completed.Result().Cookies() {
		if c.Name == "ownership_reauth" {
			proof = c.Value
		}
	}
	if proof == "" {
		t.Fatal("ownership proof missing")
	}
	transaction, _, err := registry.BeginOwnershipReauthentication(ctx, f.service, session.Secret, f.owner.WorkspaceID, "propose", target)
	if err != nil {
		t.Fatal(err)
	}
	contextCookie = &http.Cookie{Name: "ownership_context", Value: f.owner.WorkspaceID.String() + ":propose:" + target.String()}
	response := extractedCallback(mux, transaction, "ownership", session.Secret, "&error=access_denied", contextCookie)
	want := "/workspaces/" + f.owner.WorkspaceID.String() + "/ownership?member_id=" + target.String() + "&reauth=failed"
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != want {
		t.Fatalf("denial = %d %s", response.Code, response.Header().Get("Location"))
	}
	if replay := extractedCallback(mux, transaction, "ownership", session.Secret, "&error=access_denied", contextCookie); replay.Code != http.StatusUnauthorized {
		t.Fatalf("replay = %d", replay.Code)
	}
}

func TestExtractedOIDCInvitationContinuation(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	ctx := context.Background()
	registry, mux, nonce := extractedOIDCFixture(t, f.service)
	local, err := f.service.CreateSession(ctx, f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := registry.BeginLink(ctx, f.service, "company", local.ID, f.owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	nonce.Store(link.Nonce)
	if response := extractedCallback(mux, link, "link", local.Secret, "&code=fixture-code"); response.Code != http.StatusSeeOther {
		t.Fatalf("link = %d", response.Code)
	}
	token, binding, _ := f.handoff(t, "invitee@example.com")
	managedToken, managedBinding := f.managedHandoff(t, "managed@example.com")
	cases := []struct {
		name     string
		handoffs []*http.Cookie
		want     string
	}{
		{"invitation", []*http.Cookie{{Name: "invitation_handoff", Value: token}, {Name: "invitation_handoff_binding", Value: binding}}, "/invitations/continue"},
		{"managed", []*http.Cookie{{Name: "managed_invitation_handoff", Value: managedToken}, {Name: "managed_invitation_binding", Value: managedBinding}}, "/managed-invitations/continue"},
		{"invalid binding", []*http.Cookie{{Name: "invitation_handoff", Value: token}, {Name: "invitation_handoff_binding", Value: "wrong"}}, "/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			begin := httptest.NewRecorder()
			mux.ServeHTTP(begin, httptest.NewRequest(http.MethodGet, "/auth/oidc/company", nil))
			var state string
			for _, c := range begin.Result().Cookies() {
				if c.Name == "oidc_state" {
					state = c.Value
				}
				if c.Name == "oidc_nonce" {
					nonce.Store(c.Value)
				}
			}
			req := httptest.NewRequest(http.MethodGet, "/auth/oidc/company/callback?code=fixture-code&state="+url.QueryEscape(state), nil)
			for _, c := range begin.Result().Cookies() {
				req.AddCookie(c)
			}
			for _, c := range tc.handoffs {
				req.AddCookie(c)
			}
			out := httptest.NewRecorder()
			mux.ServeHTTP(out, req)
			if out.Code != http.StatusSeeOther || out.Header().Get("Location") != tc.want {
				t.Fatalf("callback = %d %q", out.Code, out.Header().Get("Location"))
			}
			var secret string
			for _, c := range out.Result().Cookies() {
				if c.Name == "session" {
					secret = c.Value
				}
			}
			if _, err := f.service.AuthenticateSession(ctx, secret); err != nil {
				t.Fatalf("session: %v", err)
			}
		})
	}
}
