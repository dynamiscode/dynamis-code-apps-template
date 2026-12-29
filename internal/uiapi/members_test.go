package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type membersFixture struct {
	handler        http.Handler
	service        *identity.Service
	owner          identity.BootstrapResult
	secret         string
	csrf           string
	member         identity.MemberSummary
	plain          identity.MemberSummary
	outsider       identity.BootstrapResult
	outsiderSecret string
}

func newMembersFixture(t *testing.T) membersFixture {
	t.Helper()
	service, _ := testIdentity(t)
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
		members, err := service.ListMembers(ctx, inviter)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range members {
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
	_ = inviter
	member := add("second@example.com")
	plain := add("third@example.com")
	outsiderMember := add("outsider@example.com")
	outsiderSession, err := service.CreateSession(ctx, outsiderMember.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RemoveMember(ctx, inviter, outsiderMember.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	return membersFixture{
		handler: New(service, "service-secret", "https://app.example"),
		service: service, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		member: member, plain: plain, outsiderSecret: outsiderSession.Secret,
	}
}

func (f membersFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f membersFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/members%s", f.owner.WorkspaceID, suffix)
}

type membersContextJSON struct {
	WorkspaceID   int64 `json:"workspaceId"`
	CurrentUserID int64 `json:"currentUserId"`
	Blind         bool  `json:"blind"`
	Total         int   `json:"total"`
	Page          int   `json:"page"`
	Limit         int   `json:"limit"`
	CanDelete     bool  `json:"canDelete"`
	CanTransfer   bool  `json:"canTransfer"`
	Members       []struct {
		ID      int64  `json:"id"`
		ShortID string `json:"shortId"`
		Email   string `json:"email"`
		Role    string `json:"role"`
	} `json:"members"`
}

func TestWorkspaceMembersListSearchSortPageAndDenied(t *testing.T) {
	f := newMembersFixture(t)
	rec := f.request(http.MethodGet, f.path("?q=second&sort=-email"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var ctx membersContextJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Total != 1 || len(ctx.Members) != 1 || ctx.Members[0].Email != "second@example.com" {
		t.Fatalf("search result = %+v", ctx)
	}
	if ctx.Members[0].ID != int64(f.member.ID) || ctx.Members[0].ShortID != f.member.ID.String() {
		t.Fatalf("member identifiers = %+v", ctx.Members[0])
	}
	if !ctx.CanDelete || !ctx.CanTransfer {
		t.Fatalf("owner capabilities = %+v", ctx)
	}
	// role filter
	rec = f.request(http.MethodGet, f.path("?role=member&limit=2&page=2"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("page: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Total != 2 || len(ctx.Members) != 0 {
		t.Fatalf("paged result = %+v", ctx)
	}
	rec = f.request(http.MethodGet, f.path(fmt.Sprintf("?limit=2&page=%d", math.MaxInt)), "", f.secret, "")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ctx) != nil || ctx.Members == nil || len(ctx.Members) != 0 || ctx.Total != 3 {
		t.Fatalf("far page = %d %s", rec.Code, rec.Body.String())
	}
	// invalid sort / role
	for _, q := range []string{"?sort=bogus", "?role=bogus", "?limit=101", "?page=0"} {
		if rec := f.request(http.MethodGet, f.path(q), "", f.secret, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", q, rec.Code)
		}
	}
	// outsider denied, anonymous unauthorized, bad workspace 400
	if rec := f.request(http.MethodGet, f.path(""), "", f.outsiderSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon: %d", rec.Code)
	}
	if rec := f.request(http.MethodGet, "/workspaces/nope/settings/members", "", f.secret, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad ws: %d", rec.Code)
	}
}

func TestWorkspaceMemberRoleAndRemoveWithConfirmations(t *testing.T) {
	f := newMembersFixture(t)
	rolePath := f.path("/role")
	// unconfirmed refused
	body := fmt.Sprintf(`{"memberId":%d,"role":"admin","confirm":false}`, f.plain.ID)
	if rec := f.request(http.MethodPost, rolePath, body, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed role: %d %s", rec.Code, rec.Body.String())
	}
	// invalid role refused
	body = fmt.Sprintf(`{"memberId":%d,"role":"owner","confirm":true}`, f.plain.ID)
	if rec := f.request(http.MethodPost, rolePath, body, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad role: %d %s", rec.Code, rec.Body.String())
	}
	// CSRF refused
	body = fmt.Sprintf(`{"memberId":%d,"role":"admin","confirm":true}`, f.plain.ID)
	if rec := f.request(http.MethodPost, rolePath, body, f.secret, "wrong"); rec.Code != http.StatusForbidden {
		t.Fatalf("csrf: %d %s", rec.Code, rec.Body.String())
	}
	// promote persists
	if rec := f.request(http.MethodPost, rolePath, body, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("promote: %d %s", rec.Code, rec.Body.String())
	}
	actor, err := f.service.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := f.service.ListMembers(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.ID == f.plain.ID && m.Role == identity.Admin {
			found = true
		}
	}
	if !found {
		t.Fatalf("promoted role not persisted: %+v", members)
	}
	// remove the promoted admin (owner may), persists
	removePath := f.path("/remove")
	body = fmt.Sprintf(`{"memberId":%d,"confirm":true}`, f.plain.ID)
	if rec := f.request(http.MethodPost, removePath, body, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body.String())
	}
	members, err = f.service.ListMembers(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.ID == f.plain.ID {
			t.Fatalf("removed member still listed")
		}
	}
	// removing again is a concealed 404
	if rec := f.request(http.MethodPost, removePath, body, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("re-remove: %d %s", rec.Code, rec.Body.String())
	}
	// outsider cannot mutate
	body = fmt.Sprintf(`{"memberId":%d,"confirm":true}`, f.member.ID)
	if rec := f.request(http.MethodPost, removePath, body, f.outsiderSecret, f.csrf); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider remove: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWorkspaceMemberLastOwnerProtected(t *testing.T) {
	f := newMembersFixture(t)
	actor, err := f.service.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := f.service.ListMembers(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	var ownerMember identity.MemberSummary
	for _, m := range members {
		if m.UserID == f.owner.UserID {
			ownerMember = m
		}
	}
	body := fmt.Sprintf(`{"memberId":%d,"confirm":true}`, ownerMember.ID)
	rec := f.request(http.MethodPost, f.path("/remove"), body, f.secret, f.csrf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("last owner remove: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "last-owner") {
		t.Fatalf("last owner code missing: %s", rec.Body.String())
	}
}
