package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceInvitationGrantSnapshot(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}, Connections: ManagementRight{Exercise: true}}
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", grants, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	recipient := insertUser(t, service, db, "recipient@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), recipient); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, recipient)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding)
	if err != nil || offer.Grants != grants {
		t.Fatalf("offer grants = %+v, error = %v", offer.Grants, err)
	}
	child, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var encoded string
	if err := db.QueryRow(`SELECT grants FROM managed_workspace_relationships WHERE workspace_id = ?`, child).Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	accepted, err := decodeManagementGrants(encoded)
	if err != nil || accepted != grants {
		t.Fatalf("accepted grants = %+v, error = %v", accepted, err)
	}
	if _, err := service.Authorize(ctx, owner.UserID, child, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("manager gained membership access: %v", err)
	}
	childActor := mustAuthorize(t, service, recipient, child, InvitationsManage)
	if _, err := service.CreateManagedWorkspaceInvitation(ctx, childActor, "next@example.com", ManagementGrants{Connections: ManagementRight{Exercise: true}}, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("undelegated connection grant = %v", err)
	}
	if _, err := service.CreateManagedWorkspaceInvitation(ctx, childActor, "next@example.com", ManagementGrants{Limits: ManagementRight{Exercise: true}}, AuditContext{}); err != nil {
		t.Fatalf("delegated limit grant: %v", err)
	}
}
