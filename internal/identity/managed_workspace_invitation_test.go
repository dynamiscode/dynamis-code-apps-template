package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceInvitationAcceptance(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	recipient := insertUser(t, service, db, "recipient@example.com")
	session := ownershipTestSession(t, service, recipient)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("unverified recipient saw offer: %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), recipient); err != nil {
		t.Fatal(err)
	}
	other := insertUser(t, service, db, "other@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), other); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, ownershipTestSession(t, service, other), handoff.Token, handoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("wrong account saw offer: %v", err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding); err != nil {
		t.Fatalf("verified offer: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 0)`, recipient); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Recipient workspace"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreatorAllowance) {
		t.Fatalf("capacity failure: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspaces WHERE name = ?`, "Recipient workspace").Scan(&count); err != nil || count != 0 {
		t.Fatalf("capacity failure left a partial workspace: count=%d error=%v", count, err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_creation_allowances WHERE user_id = ?`, recipient); err != nil {
		t.Fatal(err)
	}
	workspace, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Recipient workspace"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authorize(ctx, recipient, workspace, OwnershipTransfer); err != nil {
		t.Fatalf("recipient is not owner: %v", err)
	}
	if _, err := service.Authorize(ctx, owner.UserID, workspace, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("manager received workspace access: %v", err)
	}
	if _, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Duplicate"}, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("replayed invitation: %v", err)
	}
}
