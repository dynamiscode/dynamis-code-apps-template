package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type ownershipFixture struct {
	handler       http.Handler
	service       *identity.Service
	owner         identity.BootstrapResult
	session       identity.NewSession
	target        identity.UserID
	member        identity.MemberID
	ownerMember   identity.MemberID
	targetSession identity.NewSession
}

func seedOwnershipMember(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, ownerUserID identity.UserID, email string) (identity.UserID, identity.MemberID) {
	t.Helper()
	var userID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, email, ownerUserID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, userID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	return userID, memberID
}

func newOwnershipFixture(t *testing.T) ownershipFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var ownerMember identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, owner.UserID).Scan(&ownerMember); err != nil {
		t.Fatal(err)
	}
	targetID, memberID := seedOwnershipMember(t, db, owner.WorkspaceID, owner.UserID, "target@example.com")
	targetSession, err := service.CreateSession(ctx, targetID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return ownershipFixture{
		handler: New(service, "service-secret", "https://app.example"), service: service,
		owner: owner, session: session, target: targetID, member: memberID, ownerMember: ownerMember, targetSession: targetSession,
	}
}

func (f ownershipFixture) request(method, path, body, csrf, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func TestOwnershipContextAndTransferFlow(t *testing.T) {
	f := newOwnershipFixture(t)
	ctx := context.Background()
	base := fmt.Sprintf("/workspaces/%d/settings/ownership", f.owner.WorkspaceID)
	ownerMember := f.ownerMember

	// Signed out: 401.
	if response := f.request(http.MethodGet, base, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out context status = %d, want 401", response.Code)
	}
	// Owner context: role, eligible members exclude self, no pending.
	response := f.request(http.MethodGet, base, "", "", f.session.Secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner context status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["role"] != "owner" || body["authMethod"] != "local" || body["pending"] != nil {
		t.Fatalf("owner context = %v, want owner/local/no pending", body)
	}
	members, _ := body["members"].([]any)
	if len(members) != 1 {
		t.Fatalf("eligible members = %v, want only the target", members)
	}
	eligible, _ := members[0].(map[string]any)
	if eligible["email"] != "target@example.com" || eligible["memberId"] != float64(f.member) {
		t.Fatalf("eligible member = %v, want target", eligible)
	}

	propose := func(memberID int64, confirm bool, password string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, base+"/propose",
			fmt.Sprintf(`{"memberId":%d,"confirm":%v,"password":%q}`, memberID, confirm, password),
			f.session.CSRFSecret, f.session.Secret)
	}
	// Guards: no CSRF 403, unconfirmed 422, wrong password 422, self 403, unknown 404.
	if response := f.request(http.MethodPost, base+"/propose", fmt.Sprintf(`{"memberId":%d,"confirm":true,"password":"owner-long-password"}`, f.member), "", f.session.Secret); response.Code != http.StatusForbidden {
		t.Fatalf("propose without CSRF = %d, want 403", response.Code)
	}
	if response := propose(int64(f.member), false, "owner-long-password"); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "confirmation-required") {
		t.Fatalf("unconfirmed propose = %d: %s, want 422 confirmation-required", response.Code, response.Body.String())
	}
	if response := propose(int64(f.member), true, "wrong-password"); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "reauthentication-failed") {
		t.Fatalf("wrong-password propose = %d: %s, want 422 reauthentication-failed", response.Code, response.Body.String())
	}
	if response := propose(int64(ownerMember), true, "owner-long-password"); response.Code != http.StatusForbidden {
		t.Fatalf("self propose = %d: %s, want 403", response.Code, response.Body.String())
	}
	if response := propose(999999, true, "owner-long-password"); response.Code != http.StatusNotFound {
		t.Fatalf("unknown-target propose = %d: %s, want 404", response.Code, response.Body.String())
	}
	if _, err := f.service.PendingOwnershipTransfer(ctx, f.owner.UserID, f.owner.WorkspaceID); err != identity.ErrNotFound {
		t.Fatalf("refused proposes created a pending transfer: %v", err)
	}

	// Non-owner target cannot propose.
	if response := f.request(http.MethodPost, base+"/propose", fmt.Sprintf(`{"memberId":%d,"confirm":true,"password":"owner-long-password"}`, f.member), f.targetSession.CSRFSecret, f.targetSession.Secret); response.Code != http.StatusForbidden {
		t.Fatalf("non-owner propose = %d: %s, want 403", response.Code, response.Body.String())
	}
	// OIDC begin without a registry is unavailable.
	if response := f.request(http.MethodPost, base+"/oidc-begin", `{"operation":"propose"}`, f.session.CSRFSecret, f.session.Secret); response.Code != http.StatusNotFound {
		t.Fatalf("oidc-begin without registry = %d: %s, want 404", response.Code, response.Body.String())
	}

	// Valid proposal, then duplicate is a conflict.
	if response := propose(int64(f.member), true, "owner-long-password"); response.Code != http.StatusOK {
		t.Fatalf("propose = %d: %s, want 200", response.Code, response.Body.String())
	}
	if response := propose(int64(f.member), true, "owner-long-password"); response.Code != http.StatusConflict {
		t.Fatalf("duplicate propose = %d: %s, want 409", response.Code, response.Body.String())
	}
	// Owner sees the pending offer; target sees the accept side.
	response = f.request(http.MethodGet, base, "", "", f.session.Secret)
	pending, _ := decodeJSON(t, response)["pending"].(map[string]any)
	if pending == nil || pending["viewerRole"] != "owner" || pending["targetEmail"] != "target@example.com" {
		t.Fatalf("owner pending = %v, want owner view of target offer", pending)
	}
	response = f.request(http.MethodGet, base, "", "", f.targetSession.Secret)
	pending, _ = decodeJSON(t, response)["pending"].(map[string]any)
	if pending == nil || pending["viewerRole"] != "target" {
		t.Fatalf("target pending = %v, want target view", pending)
	}
	// Target cannot cancel the owner's offer.
	if response := f.request(http.MethodPost, base+"/cancel", `{"confirm":true}`, f.targetSession.CSRFSecret, f.targetSession.Secret); response.Code != http.StatusConflict {
		t.Fatalf("target cancel = %d: %s, want 409", response.Code, response.Body.String())
	}

	accept := func(confirm bool, password string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, base+"/accept",
			fmt.Sprintf(`{"confirm":%v,"password":%q}`, confirm, password),
			f.targetSession.CSRFSecret, f.targetSession.Secret)
	}
	if response := accept(false, "owner-long-password"); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed accept = %d, want 422", response.Code)
	}
	if response := accept(true, "wrong-password"); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong-password accept = %d: %s, want 422", response.Code, response.Body.String())
	}
	if response := accept(true, "owner-long-password"); response.Code != http.StatusOK {
		t.Fatalf("accept = %d: %s, want 200", response.Code, response.Body.String())
	}
	roles := map[identity.UserID]identity.Role{}
	principal, err := f.service.Authorize(ctx, f.targetSession.UserID, f.owner.WorkspaceID, identity.MembersRead)
	if err != nil {
		// Target is now owner; members:read must hold either way.
		t.Fatalf("authorize after accept: %v", err)
	}
	for _, member := range mustListMembers(t, f.service, principal) {
		roles[member.UserID] = member.Role
	}
	if roles[f.target] != identity.Owner || roles[f.owner.UserID] != identity.Admin {
		t.Fatalf("roles after accept = %v, want target owner and former owner admin", roles)
	}
	if _, err := f.service.PendingOwnershipTransfer(ctx, f.target, f.owner.WorkspaceID); err != identity.ErrNotFound {
		t.Fatalf("pending transfer remains after accept: %v", err)
	}
}

func mustListMembers(t *testing.T, service *identity.Service, principal identity.Principal) []identity.MemberSummary {
	t.Helper()
	members, err := service.ListMembers(context.Background(), principal)
	if err != nil {
		t.Fatal(err)
	}
	return members
}

func TestOwnershipCancelAndLeave(t *testing.T) {
	f := newOwnershipFixture(t)
	ctx := context.Background()
	base := fmt.Sprintf("/workspaces/%d/settings/ownership", f.owner.WorkspaceID)

	if response := f.request(http.MethodPost, base+"/propose", fmt.Sprintf(`{"memberId":%d,"confirm":true,"password":"owner-long-password"}`, f.member), f.session.CSRFSecret, f.session.Secret); response.Code != http.StatusOK {
		t.Fatalf("propose = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, base+"/cancel", `{"confirm":false}`, f.session.CSRFSecret, f.session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed cancel = %d, want 422", response.Code)
	}
	if response := f.request(http.MethodPost, base+"/cancel", `{"confirm":true}`, f.session.CSRFSecret, f.session.Secret); response.Code != http.StatusOK {
		t.Fatalf("cancel = %d: %s, want 200", response.Code, response.Body.String())
	}
	if _, err := f.service.PendingOwnershipTransfer(ctx, f.owner.UserID, f.owner.WorkspaceID); err != identity.ErrNotFound {
		t.Fatalf("pending transfer remains after cancel: %v", err)
	}
	if response := f.request(http.MethodPost, base+"/cancel", `{"confirm":true}`, f.session.CSRFSecret, f.session.Secret); response.Code != http.StatusConflict {
		t.Fatalf("second cancel = %d: %s, want 409", response.Code, response.Body.String())
	}
	// After cancel the target can no longer accept.
	if response := f.request(http.MethodPost, base+"/accept", `{"confirm":true,"password":"owner-long-password"}`, f.targetSession.CSRFSecret, f.targetSession.Secret); response.Code != http.StatusConflict {
		t.Fatalf("accept after cancel = %d: %s, want 409", response.Code, response.Body.String())
	}
	// Non-owner leave removes membership; owner leave is refused by the service.
	if response := f.request(http.MethodPost, base+"/leave", `{"confirm":true}`, f.targetSession.CSRFSecret, f.targetSession.Secret); response.Code != http.StatusOK {
		t.Fatalf("member leave = %d: %s, want 200", response.Code, response.Body.String())
	}
	principal, err := f.service.Authorize(ctx, f.session.UserID, f.owner.WorkspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range mustListMembers(t, f.service, principal) {
		if member.UserID == f.target {
			t.Fatalf("left member still listed: %v", member)
		}
	}
	if response := f.request(http.MethodPost, base+"/leave", `{"confirm":true}`, f.session.CSRFSecret, f.session.Secret); response.Code == http.StatusOK {
		t.Fatalf("owner leave = 200, want refusal")
	}
}
