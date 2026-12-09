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

func TestOwnershipConfirmationRetainsOIDCReauthentication(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	var targetID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "proof-target@example.com", owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, targetID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	const proof = "valid-ownership-proof"
	if _, err := db.Exec(`INSERT INTO ownership_reauthentication_proofs
		(secret_hash, user_id, session_id, workspace_id, operation, target_member_id, transfer_id, expires_at)
		VALUES (?, ?, ?, ?, 'propose', ?, '', ?)`, identity.SecretHash(proof), owner.UserID, session.ID, workspaceID, memberID, time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}, {Name: "ownership_reauth", Value: proof}}
	path := "/workspaces/" + workspaceID.String() + "/ownership"
	invalidCookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}, {Name: "ownership_reauth", Value: "invalid-proof"}}
	invalidForm := url.Values{"csrf": {session.CSRFSecret}, "action": {"propose"}, "member_id": {memberID.String()}, "confirm": {"yes"}}
	denied := request(handler.Routes(), http.MethodPost, path, invalidForm, invalidCookies, nil)
	if denied.Code != http.StatusConflict || !strings.Contains(denied.Body.String(), "Reauthentication failed") || !strings.Contains(denied.Body.String(), "Reauthenticate") {
		t.Fatalf("invalid proof retry = %d: %s", denied.Code, denied.Body.String())
	}
	if _, err := auth.PendingOwnershipTransfer(ctx, owner.UserID, workspaceID); err != identity.ErrNotFound {
		t.Fatalf("invalid proof created a proposal: %v", err)
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"propose"}, "member_id": {memberID.String()}}
	response := request(handler.Routes(), http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "Confirm that you understand") || !strings.Contains(response.Body.String(), "Reauthentication completed") {
		t.Fatalf("confirmation retry = %d: %s", response.Code, response.Body.String())
	}
	form.Set("confirm", "yes")
	response = request(handler.Routes(), http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("confirmed proposal = %d: %s", response.Code, response.Body.String())
	}
	if _, err := auth.PendingOwnershipTransfer(ctx, owner.UserID, workspaceID); err != nil {
		t.Fatalf("proposal missing after confirmation: %v", err)
	}
}

func TestOwnershipOwnerCanCancelOfferAfterRecipientLeaves(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	var targetID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "left-target@example.com", owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, targetID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ProposeOwnershipTransfer(ctx, session.Secret, workspaceID, memberID, identity.OwnershipReauthentication{Password: "long-enough-password"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_members WHERE id = ?`, memberID); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/ownership"
	routes := handler.Routes()
	page := request(routes, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Cancel offer") {
		t.Fatalf("stale offer page = %d: %s", page.Code, page.Body.String())
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"cancel"}, "confirm": {"yes"}}
	response := request(routes, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != path+"?cancelled=1&notification=failed" {
		t.Fatalf("cancel stale offer = %d, location %q", response.Code, response.Header().Get("Location"))
	}
	result := request(routes, http.MethodGet, response.Header().Get("Location"), nil, cookies, nil)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), "The change completed, but a notification could not be delivered.") || !strings.Contains(result.Body.String(), "The ownership offer was canceled.") {
		t.Fatalf("cancellation result = %d: %s", result.Code, result.Body.String())
	}
	if _, err := auth.PendingOwnershipTransfer(ctx, owner.UserID, workspaceID); err != identity.ErrNotFound {
		t.Fatalf("offer remains after cancellation: %v", err)
	}
}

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
	deniedCancel := url.Values{"csrf": {targetSession.CSRFSecret}, "action": {"cancel"}, "confirm": {"yes"}}
	cancelResponse := request(routes, http.MethodPost, path, deniedCancel, targetCookies, nil)
	if cancelResponse.Code != http.StatusConflict || !strings.Contains(cancelResponse.Body.String(), "This request could not be completed") {
		t.Fatalf("recipient cancellation = %d: %s", cancelResponse.Code, cancelResponse.Body.String())
	}
	if _, err := auth.PendingOwnershipTransfer(ctx, targetID, workspaceID); err != nil {
		t.Fatalf("denied cancellation changed offer: %v", err)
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
	replayed := request(routes, http.MethodPost, path, accept, targetCookies, nil)
	if replayed.Code != http.StatusConflict || !strings.Contains(replayed.Body.String(), "This transfer is no longer available") {
		t.Fatalf("stale acceptance = %d: %s", replayed.Code, replayed.Body.String())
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
