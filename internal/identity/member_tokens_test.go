package identity

import (
	"context"
	"errors"
	"testing"
)

func TestMemberTokenManagementAuthority(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	managerID := insertUser(t, service, db, "token-manager@example.com")
	targetID := insertUser(t, service, db, "token-target@example.com")
	adminID := insertUser(t, service, db, "token-admin@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	insertMembership(t, service, db, bootstrap.WorkspaceID, targetID, Member)
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, managerID, "token-manager", "member_tokens:manage_others", MembersRead, "clients:read")
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, targetID, "token-target", "clients:read", "clients:update")
	memberID := func(user UserID) MemberID {
		t.Helper()
		var member MemberID
		if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, bootstrap.WorkspaceID, user).Scan(&member); err != nil {
			t.Fatal(err)
		}
		return member
	}
	manager := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, "member_tokens:manage_others")
	target := memberID(targetID)
	created, err := service.CreateMemberAPIToken(ctx, manager, target, "delegated", []Permission{"clients:read"}, nil, AuditContext{})
	if err != nil || created.Secret == "" || created.UserID != targetID {
		t.Fatalf("create = %+v, %v", created, err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, created.Secret, "clients:read", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateMemberAPIToken(ctx, manager, target, "excess", []Permission{"clients:update"}, nil, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("scope beyond manager = %v", err)
	}
	if _, err := service.CreateMemberAPIToken(ctx, manager, memberID(adminID), "protected", []Permission{"clients:read"}, nil, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin target = %v", err)
	}
	limited, err := service.CreateAPIToken(ctx, manager, "manager token", []Permission{"member_tokens:manage_others", MembersRead}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := service.AuthenticateAPIToken(ctx, limited.Secret, "member_tokens:manage_others", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateMemberAPIToken(ctx, scoped, target, "scope escape", []Permission{"clients:read"}, nil, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("scope beyond credential = %v", err)
	}
	listed, err := service.ListMemberAPITokens(ctx, manager, target)
	if err != nil || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("list = %+v, %v", listed, err)
	}
	if err := service.RevokeMemberAPIToken(ctx, manager, target, created.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, created.Secret, "clients:read", AuditContext{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token = %v", err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ?`, bootstrap.WorkspaceID, memberID(managerID)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ListMemberAPITokens(ctx, manager, target); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked manager authority = %v", err)
	}
}

func TestMemberTokenWritesConcealUnreadableMember(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	managerID := insertUser(t, service, db, "blind-token-manager@example.com")
	targetID := insertUser(t, service, db, "blind-token-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	insertMembership(t, service, db, bootstrap.WorkspaceID, targetID, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, managerID, "blind-token-manager", "member_tokens:manage_others", "clients:read")
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, targetID, "blind-token-target", "clients:read")
	actor := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, "member_tokens:manage_others")
	var target MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, bootstrap.WorkspaceID, targetID).Scan(&target); err != nil {
		t.Fatal(err)
	}
	for _, member := range []MemberID{target, target + 9999} {
		token, err := service.CreateMemberAPIToken(ctx, actor, member, "blind", []Permission{"clients:read"}, nil, AuditContext{})
		if err != nil || token.Secret != "" || token.ID != 0 {
			t.Fatalf("blind create = %+v, %v", token, err)
		}
		if err := service.RevokeMemberAPIToken(ctx, actor, member, 9999, AuditContext{}); err != nil {
			t.Fatalf("blind revoke = %v", err)
		}
		if _, err := service.ListMemberAPITokens(ctx, actor, member); !errors.Is(err, ErrNotFound) {
			t.Fatalf("blind list = %v", err)
		}
	}
}
