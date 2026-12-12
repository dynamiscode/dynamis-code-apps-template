package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type memberTokensFixture struct {
	handler      http.Handler
	service      *identity.Service
	owner        identity.BootstrapResult
	ownerSecret  string
	ownerCSRF    string
	blindSecret  string
	blindCSRF    string
	plainSecret  string
	plainCSRF    string
	target       identity.MemberSummary
	ownerMember  identity.MemberID
	targetUserID identity.UserID
}

func grantMemberTokenRole(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, userID identity.UserID, roleID string, permissions ...identity.Permission) {
	t.Helper()
	grants := make([]identity.RoleGrant, 0, len(permissions))
	for _, permission := range permissions {
		grants = append(grants, identity.RoleGrant{Permission: permission})
	}
	encoded, err := json.Marshal(grants)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', ?)`, workspaceID, roleID, roleID, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, ? FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, roleID, workspaceID, userID); err != nil {
		t.Fatal(err)
	}
}

func newMemberTokensFixture(t *testing.T) memberTokensFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	add := func(email string) identity.MemberSummary {
		invitation, err := service.CreateInvitation(ctx, inviter, email, identity.Admin, time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		proof, err := service.BeginInvitationEmailVerification(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
		userID, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "member-long-password", identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range mustMembers(t, service, inviter) {
			if m.UserID == userID {
				if err := service.ChangeMemberRole(ctx, inviter, m.ID, identity.Member, identity.AuditContext{}); err != nil {
					t.Fatal(err)
				}
				return identity.MemberSummary{ID: m.ID, UserID: userID, Email: email, Role: identity.Member}
			}
		}
		t.Fatalf("member %s not listed", email)
		return identity.MemberSummary{}
	}
	target := add("target@example.com")
	grantMemberTokenRole(t, db, owner.WorkspaceID, target.UserID, "token-target", identity.WorkspaceRead)
	blindMember := add("blind@example.com")
	plain := add("plain@example.com")
	grantMemberTokenRole(t, db, owner.WorkspaceID, blindMember.UserID, "blind-token-manager",
		"member_tokens:manage_others", identity.WorkspaceRead)
	session := func(userID identity.UserID) (string, string) {
		s, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return s.Secret, s.CSRFSecret
	}
	ownerSecret, ownerCSRF := session(owner.UserID)
	blindSecret, blindCSRF := session(blindMember.UserID)
	plainSecret, plainCSRF := session(plain.UserID)
	var ownerMember identity.MemberID
	for _, m := range mustMembers(t, service, inviter) {
		if m.UserID == owner.UserID {
			ownerMember = m.ID
		}
	}
	return memberTokensFixture{
		handler:      New(service, "service-secret", "https://app.example"),
		service:      service,
		owner:        owner,
		ownerSecret:  ownerSecret,
		ownerCSRF:    ownerCSRF,
		blindSecret:  blindSecret,
		blindCSRF:    blindCSRF,
		plainSecret:  plainSecret,
		plainCSRF:    plainCSRF,
		target:       target,
		ownerMember:  ownerMember,
		targetUserID: target.UserID,
	}
}

func mustMembers(t *testing.T, service *identity.Service, inviter identity.Principal) []identity.MemberSummary {
	t.Helper()
	members, err := service.ListMembers(context.Background(), inviter)
	if err != nil {
		t.Fatal(err)
	}
	return members
}

func (f memberTokensFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, request)
	return rec
}

func (f memberTokensFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/member-tokens%s", f.owner.WorkspaceID, suffix)
}

type memberTokenListJSON struct {
	Blind            bool  `json:"blind"`
	SelectedMemberID int64 `json:"selectedMemberId"`
	Members          []struct {
		ID      int64  `json:"id"`
		ShortID string `json:"shortId"`
		Email   string `json:"email"`
		Role    string `json:"role"`
	} `json:"members"`
	Tokens []struct {
		ID        int64    `json:"id"`
		ShortID   string   `json:"shortId"`
		Name      string   `json:"name"`
		Scopes    []string `json:"scopes"`
		RevokedAt string   `json:"revokedAt"`
	} `json:"tokens"`
}

type memberTokenActionJSON struct {
	OK        bool   `json:"ok"`
	Processed bool   `json:"processed"`
	Secret    string `json:"secret"`
	Token     *struct {
		ID      int64    `json:"id"`
		ShortID string   `json:"shortId"`
		Name    string   `json:"name"`
		Scopes  []string `json:"scopes"`
	} `json:"token"`
}

func memberTokenProblemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem decode: %v (%s)", err, rec.Body.String())
	}
	return problem.Code
}

func TestWorkspaceMemberTokensReadableFlow(t *testing.T) {
	f := newMemberTokensFixture(t)

	// Plain member without manage_others is denied.
	denied := f.request(http.MethodGet, f.path(""), "", f.plainSecret, "")
	if denied.Code != http.StatusForbidden || memberTokenProblemCode(t, denied) != "member-tokens-denied" {
		t.Fatalf("plain member GET = %d %s", denied.Code, denied.Body.String())
	}

	// Owner (readable manager) sees eligible members, never themselves.
	list := f.request(http.MethodGet, f.path(""), "", f.ownerSecret, "")
	if list.Code != http.StatusOK {
		t.Fatalf("owner GET = %d %s", list.Code, list.Body.String())
	}
	var ctx memberTokenListJSON
	if err := json.Unmarshal(list.Body.Bytes(), &ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Blind {
		t.Fatal("owner must not be blind")
	}
	foundTarget, foundOwner := false, false
	for _, m := range ctx.Members {
		if m.Email == "target@example.com" {
			foundTarget = true
			if m.ID != int64(f.target.ID) || m.ShortID != f.target.ID.String() {
				t.Fatalf("member identifiers = %+v", m)
			}
		}
		if m.ID == int64(f.ownerMember) {
			foundOwner = true
		}
	}
	if !foundTarget || foundOwner {
		t.Fatalf("members = %+v (target %v owner %v)", ctx.Members, foundTarget, foundOwner)
	}

	// Listing the owner's own tokens is concealed as not found.
	self := f.request(http.MethodGet, f.path(fmt.Sprintf("?member_id=%d", f.ownerMember)), "", f.ownerSecret, "")
	if self.Code != http.StatusNotFound {
		t.Fatalf("self GET = %d %s", self.Code, self.Body.String())
	}

	// Create with a scope the target does not hold is a 422 without a secret.
	rejected := f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"memberId":%d,"name":"draft","scopes":"clients:delete","expiresAt":"2099-12-31"}`, f.target.ID),
		f.ownerSecret, f.ownerCSRF)
	if rejected.Code != http.StatusUnprocessableEntity || memberTokenProblemCode(t, rejected) != "member-token-create-failed" {
		t.Fatalf("bad scope create = %d %s", rejected.Code, rejected.Body.String())
	}

	// Create succeeds and shows the secret exactly once.
	created := f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"memberId":%d,"name":"recipient token","scopes":"workspace:read","expiresAt":"2030-01-01"}`, f.target.ID),
		f.ownerSecret, f.ownerCSRF)
	if created.Code != http.StatusOK {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var action memberTokenActionJSON
	if err := json.Unmarshal(created.Body.Bytes(), &action); err != nil {
		t.Fatal(err)
	}
	if !action.OK || action.Secret == "" || action.Token == nil {
		t.Fatalf("create action = %+v", action)
	}
	if action.Token.ShortID != identity.APITokenID(action.Token.ID).String() {
		t.Fatalf("created token identifiers = %+v", action.Token)
	}
	secret := action.Secret

	// Later lists never re-display the secret.
	listed := f.request(http.MethodGet, f.path(fmt.Sprintf("?member_id=%d", f.target.ID)), "", f.ownerSecret, "")
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), secret) || !strings.Contains(listed.Body.String(), `"name":"recipient token"`) {
		t.Fatalf("list after create = %d %s", listed.Code, listed.Body.String())
	}
	var tokenList memberTokenListJSON
	if err := json.Unmarshal(listed.Body.Bytes(), &tokenList); err != nil {
		t.Fatal(err)
	}
	if len(tokenList.Tokens) != 1 || tokenList.Tokens[0].ID != action.Token.ID || tokenList.Tokens[0].ShortID != action.Token.ShortID {
		t.Fatalf("listed token identifiers = %+v", tokenList.Tokens)
	}

	// Update scopes, then revoke.
	updated := f.request(http.MethodPost, f.path("/update"),
		fmt.Sprintf(`{"memberId":%d,"tokenId":%d,"scopes":"workspace:read"}`, f.target.ID, action.Token.ID),
		f.ownerSecret, f.ownerCSRF)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d %s", updated.Code, updated.Body.String())
	}
	revoked := f.request(http.MethodPost, f.path("/revoke"),
		fmt.Sprintf(`{"memberId":%d,"tokenId":%d}`, f.target.ID, action.Token.ID),
		f.ownerSecret, f.ownerCSRF)
	if revoked.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", revoked.Code, revoked.Body.String())
	}
	after := f.request(http.MethodGet, f.path(fmt.Sprintf("?member_id=%d", f.target.ID)), "", f.ownerSecret, "")
	var afterCtx memberTokenListJSON
	if err := json.Unmarshal(after.Body.Bytes(), &afterCtx); err != nil {
		t.Fatal(err)
	}
	if len(afterCtx.Tokens) != 1 || afterCtx.Tokens[0].RevokedAt == "" {
		t.Fatalf("after revoke tokens = %+v", afterCtx.Tokens)
	}
}

func TestWorkspaceMemberTokensBlindFlow(t *testing.T) {
	f := newMemberTokensFixture(t)

	blind := f.request(http.MethodGet, f.path(""), "", f.blindSecret, "")
	if blind.Code != http.StatusOK {
		t.Fatalf("blind GET = %d %s", blind.Code, blind.Body.String())
	}
	var ctx memberTokenListJSON
	if err := json.Unmarshal(blind.Body.Bytes(), &ctx); err != nil {
		t.Fatal(err)
	}
	if !ctx.Blind || len(ctx.Members) != 0 || strings.Contains(blind.Body.String(), "target@example.com") {
		t.Fatalf("blind context = %+v body %s", ctx, blind.Body.String())
	}

	// Blind create processes without ever showing a secret.
	created := f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"memberId":%d,"name":"blind token","scopes":"workspace:read","expiresAt":""}`, f.target.ID),
		f.blindSecret, f.blindCSRF)
	if created.Code != http.StatusOK {
		t.Fatalf("blind create = %d %s", created.Code, created.Body.String())
	}
	var action memberTokenActionJSON
	if err := json.Unmarshal(created.Body.Bytes(), &action); err != nil {
		t.Fatal(err)
	}
	if !action.OK || !action.Processed || action.Secret != "" {
		t.Fatalf("blind create action = %+v", action)
	}
	// The token exists (visible to a readable manager) even though blind saw no secret.
	listed := f.request(http.MethodGet, f.path(fmt.Sprintf("?member_id=%d", f.target.ID)), "", f.ownerSecret, "")
	if !strings.Contains(listed.Body.String(), "blind token") || strings.Contains(listed.Body.String(), action.Secret) && action.Secret != "" {
		t.Fatalf("owner list after blind create = %d %s", listed.Code, listed.Body.String())
	}

	// Blind mutations against unknown targets still just process.
	bogus := f.request(http.MethodPost, f.path("/revoke"), `{"memberId":999999,"tokenId":999999}`, f.blindSecret, f.blindCSRF)
	if bogus.Code != http.StatusOK {
		t.Fatalf("blind bogus revoke = %d %s", bogus.Code, bogus.Body.String())
	}
}

func TestWorkspaceMemberTokensGuards(t *testing.T) {
	f := newMemberTokensFixture(t)

	// No session.
	anon := f.request(http.MethodGet, f.path(""), "", "", "")
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon GET = %d", anon.Code)
	}
	// Mutation without CSRF.
	noCSRF := f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"memberId":%d,"name":"x","scopes":"workspace:read","expiresAt":""}`, f.target.ID),
		f.ownerSecret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("no CSRF create = %d %s", noCSRF.Code, noCSRF.Body.String())
	}
	// Self-target create is a validation failure without a secret.
	self := f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"memberId":%d,"name":"self","scopes":"workspace:read","expiresAt":""}`, f.ownerMember),
		f.ownerSecret, f.ownerCSRF)
	if self.Code != http.StatusUnprocessableEntity || strings.Contains(self.Body.String(), "secret") && !strings.Contains(self.Body.String(), "member-token") {
		t.Fatalf("self create = %d %s", self.Code, self.Body.String())
	}
	// Bad query and bad workspace are rejected.
	badQuery := f.request(http.MethodGet, f.path("?member_id=nope"), "", f.ownerSecret, "")
	if badQuery.Code != http.StatusBadRequest {
		t.Fatalf("bad query = %d %s", badQuery.Code, badQuery.Body.String())
	}
	badWS := f.request(http.MethodGet, "/workspaces/0/settings/member-tokens", "", f.ownerSecret, "")
	if badWS.Code != http.StatusBadRequest {
		t.Fatalf("bad workspace = %d", badWS.Code)
	}
}
