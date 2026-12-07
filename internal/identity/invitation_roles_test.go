package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestInvitationRolesAndReplacement(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, InvitationsManage)
	for _, role := range []struct{ id, grants string }{{"reader", `[{"Permission":"workspace:read","Conditions":null}]`}, {"members", `[{"Permission":"members:read","Conditions":null}]`}} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, bootstrap.WorkspaceID, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.CreateInvitation(ctx, owner, "recipient@example.com", Member, 0, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless offer: %v", err)
	}
	first, err := service.CreateInvitation(ctx, owner, "Recipient@example.com", Member, time.Hour, AuditContext{}, "reader", "members")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateInvitation(ctx, owner, "recipient@example.com", Member, 0, AuditContext{}, "reader"); !errors.Is(err, ErrActiveInvitation) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := service.ReplaceInvitation(ctx, owner, first.ID, "other@example.com", Member, 0, AuditContext{}, "reader"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("replacement with another email: %v", err)
	}
	if _, err := service.InvitationForSecret(ctx, first.Secret); err != nil {
		t.Fatalf("failed replacement invalidated original: %v", err)
	}
	handoff, err := service.BeginInvitationReturn(ctx, first.Secret)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.ReplaceInvitation(ctx, owner, first.ID, "recipient@example.com", Member, time.Hour, AuditContext{}, "reader", "members")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.InvitationForSecret(ctx, first.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old link: %v", err)
	}
	if _, err := service.InvitationForReturn(ctx, handoff.Token, handoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old handoff: %v", err)
	}
	rotated, err := service.ResendInvitation(ctx, owner, second.ID, time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.InvitationForSecret(ctx, second.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("resent link: %v", err)
	}
	user := insertUser(t, service, db, "recipient@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, rotated, user, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	member := memberIDFor(t, service, owner, user)
	roles, err := service.ListMemberWorkspaceRoles(ctx, owner, member)
	if err != nil || len(roles) != 2 {
		t.Fatalf("assigned roles = %v, %v", roles, err)
	}
	assertDatabaseDoesNotContain(t, db, first.Secret)
	assertDatabaseDoesNotContain(t, db, second.Secret)
	assertDatabaseDoesNotContain(t, db, rotated)
}

func TestInvitationRejectsChangedAccessAndPreservesMember(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, InvitationsManage)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'parent',1,'Parent','[]','[]'), (?, 'child',1,'Child','["parent"]','[]')`, bootstrap.WorkspaceID, bootstrap.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateInvitation(ctx, owner, "existing@example.com", Member, 0, AuditContext{}, "child")
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "existing@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Viewer)
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read","Conditions":null}]' WHERE workspace_id = ? AND id = 'parent'`, bootstrap.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, invitation.Secret, user, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("changed parent: %v", err)
	}
	if _, err := service.ResendInvitation(ctx, owner, invitation.ID, 0, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("resend changed offer: %v", err)
	}
	replacement, err := service.ReplaceInvitation(ctx, owner, invitation.ID, "existing@example.com", Admin, 0, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, replacement.Secret, user, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var role Role
	if err := db.QueryRow(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, bootstrap.WorkspaceID, user).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != Viewer {
		t.Fatalf("existing role changed to %s", role)
	}
}

func TestInvitationDelegationAndCurrentAuthority(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, InvitationsManage)
	for _, role := range []struct{ id, grants string }{
		{"manager", `[{"Permission":"invitations:create","Conditions":null},{"Permission":"workspace:read","Conditions":null}]`},
		{"allowed", `[{"Permission":"workspace:read","Conditions":null}]`},
		{"denied", `[{"Permission":"members:read","Conditions":null}]`},
	} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, bootstrap.WorkspaceID, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	scoped := owner
	scoped.AuthMethod = "api_token"
	scoped.Permissions = map[Permission]bool{"invitations:create": true}
	if _, err := service.CreateInvitation(ctx, scoped, "scoped@example.com", Member, 0, AuditContext{}, "allowed"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("credential delegated beyond scope: %v", err)
	}
	if _, err := service.CreateInvitation(ctx, scoped, "scoped-admin@example.com", Admin, 0, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("credential delegated admin bypass: %v", err)
	}
	managerID := insertUser(t, service, db, "manager@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	memberID := memberIDFor(t, service, owner, managerID)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, memberID, []WorkspaceRoleID{"manager"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, "invitations:create")
	if _, err := service.CreateInvitation(ctx, manager, "denied@example.com", Member, 0, AuditContext{}, "denied"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delegated excess: %v", err)
	}
	invitation, err := service.CreateInvitation(ctx, manager, "allowed@example.com", Member, 0, AuditContext{}, "allowed")
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "allowed@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	if err := service.SetMemberWorkspaceRoles(ctx, owner, memberID, nil, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, invitation.Secret, user, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("lost inviter authority: %v", err)
	}
	resent, err := service.ResendInvitation(ctx, owner, invitation.ID, 0, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, resent, user, AuditContext{}); err != nil {
		t.Fatalf("current sender could not take responsibility: %v", err)
	}
}

func fixtureInvitationRole(t *testing.T, service *Service, workspaceID WorkspaceID) WorkspaceRoleID {
	t.Helper()
	const id WorkspaceRoleID = "invitation-test-role"
	if _, err := service.db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, 'Invitation test role', '[]', '[]')`, workspaceID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func verifyInvitationFixture(t *testing.T, service *Service, userID UserID) {
	t.Helper()
	if _, err := service.db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), userID); err != nil {
		t.Fatal(err)
	}
}
