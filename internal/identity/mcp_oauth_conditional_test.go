package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestOAuthConditionalClientScopesFollowCurrentAuthority(t *testing.T) {
	fixture, _ := newOAuthFixture(t)
	ctx := context.Background()
	s := fixture.service
	owner := mustAuthorize(t, s, fixture.ownerID, fixture.workspaceID, RolesCreate)
	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Own client reader", Grants: []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}},
	}}
	preview, err := s.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := s.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	user := insertUser(t, s, fixture.db, "oauth-conditional@example.com")
	insertMembership(t, s, fixture.db, fixture.workspaceID, user, Member)
	member := memberIDFor(t, s, owner, user)
	if err := s.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	fixture.session, err = s.CreateSession(ctx, user, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApproveOAuthConsent(ctx, fixture.session.Session, fixture.workspaceID, fixture.client.ClientID,
		[]Permission{"clients:update"}, testRedirectURI, testCodeChallenge, testResource, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unheld scope consent = %v", err)
	}
	code := fixture.approve(t, []Permission{"clients:read"})
	tokens := fixture.exchange(t, code)
	principal, err := s.AuthenticateOAuthAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if principal.Permissions["clients:read"] {
		t.Fatal("conditional scope became unconditional")
	}
	plan, err := s.PlanResourceAccess(ctx, principal, fixture.workspaceID, "clients:read")
	if err != nil || !plan.Allows(ResourceAttributes{CreatedBy: user}) || plan.Allows(ResourceAttributes{}) {
		t.Fatalf("conditional access = %+v, %v", plan, err)
	}
	if _, err := s.PlanResourceAccess(ctx, principal, fixture.workspaceID, "clients:update"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outside issued scopes = %v", err)
	}
	if err := s.SetMemberWorkspaceRoles(ctx, owner, member, nil, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PlanResourceAccess(ctx, principal, fixture.workspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed role access = %v", err)
	}
	if _, err := s.RefreshOAuthToken(ctx, tokens.RefreshToken, fixture.client.ClientID, AuditContext{}); !errors.Is(err, ErrOAuthInvalidGrant) {
		t.Fatalf("refresh without role = %v", err)
	}
	if err := s.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PlanResourceAccess(ctx, principal, fixture.workspaceID, "clients:read"); err != nil {
		t.Fatalf("restored role access = %v", err)
	}
	if err := s.RevokeOAuthToken(ctx, tokens.AccessToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PlanResourceAccess(ctx, principal, fixture.workspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked access = %v", err)
	}
}

func TestOAuthClientFieldScopes(t *testing.T) {
	fixture, _ := newOAuthFixture(t)
	scopes := []Permission{"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete"}
	code := fixture.approve(t, scopes)
	tokens := fixture.exchange(t, code)
	principal, err := fixture.service.AuthenticateOAuthAccessToken(context.Background(), tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range scopes {
		if _, err := fixture.service.PlanResourceAccess(context.Background(), principal, fixture.workspaceID, scope); err != nil {
			t.Errorf("%s: %v", scope, err)
		}
	}
	if _, err := fixture.service.PlanResourceAccess(context.Background(), principal, fixture.workspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unissued client scope = %v", err)
	}
}
