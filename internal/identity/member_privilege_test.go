package identity

import (
	"context"
	"errors"
	"testing"
)

func TestOnlyOwnerMayChangeAdminStatus(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	adminID := insertUser(t, service, db, "manager@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	admin := mustAuthorize(t, service, adminID, bootstrap.WorkspaceID, MembersManage)
	memberID := insertUser(t, service, db, "member@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, memberID, Member)
	member := memberIDFor(t, service, owner, memberID)
	if err := service.ChangeMemberRole(ctx, admin, member, Admin, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin promotion = %v, want forbidden", err)
	}
	if err := service.ChangeMemberRole(ctx, owner, member, Admin, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ChangeMemberRole(ctx, admin, member, Member, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin demotion = %v, want forbidden", err)
	}
	if err := service.RemoveMember(ctx, admin, member, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin removal = %v, want forbidden", err)
	}
	newUser := insertUser(t, service, db, "new-admin@example.com")
	if err := service.AddMember(ctx, admin, newUser, Admin, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin adding admin = %v, want forbidden", err)
	}
	if _, err := service.CreateInvitation(ctx, admin, "invited-admin@example.com", Admin, 0, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin inviting admin = %v, want forbidden", err)
	}
}

func TestAdminInvitationRequiresCurrentOwnerInviter(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, OwnershipTransfer)
	invite, err := service.CreateInvitation(ctx, owner, "invited@example.com", Admin, 0, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	invited := insertUser(t, service, db, "invited@example.com")
	newOwner := insertUser(t, service, db, "new-owner@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, newOwner, Admin)
	member := memberIDFor(t, service, owner, newOwner)
	ownerSession := ownershipTestSession(t, service, bootstrap.UserID)
	targetSession := ownershipTestSession(t, service, newOwner)
	if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.AcceptOwnershipTransfer(ctx, targetSession, bootstrap.WorkspaceID, OwnershipReauthentication{Password: "user-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(ctx, invite.Secret, invited, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("invitation from former owner = %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, bootstrap.WorkspaceID, invited).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("former owner invitation created membership")
	}
}
