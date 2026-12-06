package identity

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagedWorkspaceInvitationsRespectSingleMode(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	inv, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, inv.Email)
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, inv.Secret)
	if err != nil {
		t.Fatal(err)
	}
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	if _, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "other@example.com", ManagementGrants{}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreationDisabled) {
		t.Fatalf("single-mode invitation create: %v", err)
	}
	if _, err := service.ResendManagedWorkspaceInvitation(ctx, actor, inv.ID, AuditContext{}); !errors.Is(err, ErrWorkspaceCreationDisabled) {
		t.Fatalf("single-mode resend: %v", err)
	}
	if _, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Blocked"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreationDisabled) {
		t.Fatalf("single-mode acceptance: %v", err)
	}
	if err := service.RevokeManagedWorkspaceInvitation(ctx, actor, inv.ID, AuditContext{}); err != nil {
		t.Fatalf("single-mode revoke: %v", err)
	}
}
