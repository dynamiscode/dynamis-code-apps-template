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
)

func TestOwnershipTransferAndRolelessRecipientJourney(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	var targetID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "target@example.com", owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, targetID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	targetSession, err := auth.CreateSession(ctx, targetID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerCookies := []*http.Cookie{{Name: "session", Value: ownerSession.Secret}, {Name: "csrf", Value: ownerSession.CSRFSecret}}
	targetCookies := []*http.Cookie{{Name: "session", Value: targetSession.Secret}, {Name: "csrf", Value: targetSession.CSRFSecret}}
	routes := handler.Routes()
	path := "/workspaces/" + workspaceID.String() + "/ownership"
	proposal := request(routes, http.MethodGet, path+"?member_id="+memberID.String(), nil, ownerCookies, nil)
	if proposal.Code != http.StatusOK || !strings.Contains(proposal.Body.String(), "target@example.com") {
		t.Fatalf("proposal page = %d: %s", proposal.Code, proposal.Body.String())
	}
	form := url.Values{"csrf": {ownerSession.CSRFSecret}, "action": {"propose"}, "member_id": {memberID.String()}, "confirm": {"yes"}, "password": {"wrong-password"}}
	denied := request(routes, http.MethodPost, path, form, ownerCookies, nil)
	if denied.Code != http.StatusConflict {
		t.Fatalf("invalid reauthentication = %d", denied.Code)
	}
	form.Set("password", "long-enough-password")
	created := request(routes, http.MethodPost, path, form, ownerCookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("proposal = %d: %s", created.Code, created.Body.String())
	}
	if _, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.OwnershipTransfer); err != nil {
		t.Fatalf("proposal changed owner: %v", err)
	}
	handler.workspaceMode = config.WorkspaceModeSingle
	landing := request(routes, http.MethodGet, "/", nil, targetCookies, nil)
	if landing.Code != http.StatusFound || landing.Header().Get("Location") != path {
		t.Fatalf("single-workspace landing = %d, location %q", landing.Code, landing.Header().Get("Location"))
	}
	offer := request(routes, http.MethodGet, path, nil, targetCookies, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), `href="/?workspaces=1"`) {
		t.Fatalf("offer back link = %d: %s", offer.Code, offer.Body.String())
	}
	selector := request(routes, http.MethodGet, "/?workspaces=1", nil, targetCookies, nil)
	if selector.Code != http.StatusOK || !strings.Contains(selector.Body.String(), path) {
		t.Fatalf("roleless recipient cannot find proposal: %d: %s", selector.Code, selector.Body.String())
	}
	accept := url.Values{"csrf": {targetSession.CSRFSecret}, "action": {"accept"}, "confirm": {"yes"}, "password": {"long-enough-password"}}
	accepted := request(routes, http.MethodPost, path, accept, targetCookies, nil)
	if accepted.Code != http.StatusSeeOther {
		t.Fatalf("acceptance = %d: %s", accepted.Code, accepted.Body.String())
	}
	if _, err := auth.Authorize(ctx, targetID, workspaceID, identity.OwnershipTransfer); err != nil {
		t.Fatalf("recipient did not become owner: %v", err)
	}
	if _, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.OwnershipTransfer); err == nil {
		t.Fatal("former owner retained owner-only authority")
	}
	leave := url.Values{"csrf": {ownerSession.CSRFSecret}, "action": {"leave"}, "leave": {"1"}, "confirm": {"yes"}}
	left := request(routes, http.MethodPost, path, leave, ownerCookies, nil)
	if left.Code != http.StatusSeeOther {
		t.Fatalf("former owner could not leave: %d: %s", left.Code, left.Body.String())
	}
	workspaces, err := auth.ListWorkspaces(ctx, owner.UserID)
	if err != nil || len(workspaces) != 0 {
		t.Fatalf("former owner's memberships = %v, %v", workspaces, err)
	}
}

func TestOwnershipReturnPathRejectsForeignRedirects(t *testing.T) {
	for _, raw := range []string{"https://evil.example", "1:propose:https://evil.example", "1:accept:extra", "1:unknown:", ""} {
		if path, ok := ownershipReturnPath(raw); ok {
			t.Errorf("accepted untrusted context %q as %q", raw, path)
		}
	}
}

func TestOwnershipOIDCDenialRejectsInvalidCallbacks(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	registry, err := identity.NewOIDCRegistry(ctx, config.OIDC{})
	if err != nil {
		t.Fatal(err)
	}
	handler.oidc = registry
	var targetID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "oidc-recipient@example.com", owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, targetID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ProposeOwnershipTransfer(ctx, ownerSession.Secret, workspaceID, memberID, identity.OwnershipReauthentication{Password: "long-enough-password"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, targetID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	routes := handler.Routes()
	for _, tc := range []struct {
		name, flow, state, verifier, nonce, context, provider, wantLocation string

		wantStatus int
	}{
		{"unknown provider", "ownership", "state", "verifier", "nonce", workspaceID.String() + ":accept:", "company", "", http.StatusUnauthorized},
		{"mismatched state", "ownership", "other", "verifier", "nonce", workspaceID.String() + ":accept:", "company", "", http.StatusUnauthorized},
		{"missing verifier", "ownership", "state", "", "nonce", workspaceID.String() + ":accept:", "company", "", http.StatusUnauthorized},
		{"missing nonce", "ownership", "state", "verifier", "", workspaceID.String() + ":accept:", "company", "", http.StatusUnauthorized},
		{"invalid context", "ownership", "state", "verifier", "nonce", "https://evil.example", "company", "", http.StatusUnauthorized},
		{"wrong provider", "ownership", "state", "verifier", "nonce", workspaceID.String() + ":accept:", "other", "", http.StatusUnauthorized},
		{"sign-in denial", "login", "state", "verifier", "nonce", workspaceID.String() + ":accept:", "company", "", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cookies := []*http.Cookie{
				{Name: "session", Value: session.Secret},
				{Name: "csrf", Value: session.CSRFSecret},
				{Name: "oidc_flow", Value: tc.flow},
				{Name: "oidc_browser", Value: "browser"},
				{Name: "oidc_state", Value: "state"},
				{Name: "oidc_verifier", Value: tc.verifier},
				{Name: "oidc_nonce", Value: tc.nonce},
				{Name: "ownership_context", Value: tc.context},
			}
			callback := "/auth/oidc/" + tc.provider + "/callback?error=access_denied&state=" + tc.state
			response := request(routes, http.MethodGet, callback, nil, cookies, nil)
			if response.Code != tc.wantStatus || response.Header().Get("Location") != tc.wantLocation {
				t.Fatalf("callback status = %d, location = %q", response.Code, response.Header().Get("Location"))
			}
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "session" || cookie.Name == "csrf" || cookie.Name == "ownership_reauth" {
					t.Errorf("callback unexpectedly changed %s cookie", cookie.Name)
				}
			}
			if _, err := auth.AuthenticateSession(ctx, session.Secret); err != nil {
				t.Fatalf("session no longer valid: %v", err)
			}
			if _, err := auth.PendingOwnershipTransfer(ctx, targetID, workspaceID); err != nil {
				t.Fatalf("pending transfer changed: %v", err)
			}
		})
	}
}
