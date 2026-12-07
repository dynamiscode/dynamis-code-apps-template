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

func TestSingleModeAllowsBootstrapButNotAdditionalWorkspaces(t *testing.T) {
	service, _ := newTestService(t)
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	owner := bootstrapOwner(t, service)
	actor := Principal{UserID: owner.UserID, AuthMethod: "local", AuthLevel: AuthLevelPassword}
	if _, err := service.CreateWorkspace(context.Background(), actor, WorkspaceCreateInput{Name: "Additional"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreationDisabled) {
		t.Fatalf("single-mode additional workspace: %v", err)
	}
}

func TestManagedInvitationSurvivesModeTransitions(t *testing.T) {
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
	invitations, err := service.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || invitations[0].Status != "pending" {
		t.Fatalf("single-mode pending invitation: %+v, %v", invitations, err)
	}
	if _, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreationDisabled) {
		t.Fatalf("single-mode acceptance: %v", err)
	}
	service.SetWorkspaceMode(config.WorkspaceModeMulti)
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding); err != nil {
		t.Fatalf("existing invitation did not survive mode transition: %v", err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, inv.ID, AuditContext{})
	if err != nil {
		t.Fatalf("explicit resend: %v", err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old handoff remained usable after resend: %v", err)
	}
	handoff, err = service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatalf("acceptance after explicit resend: %v", err)
	}
	if _, err := service.Authorize(ctx, user, workspace, WorkspaceRead); err != nil {
		t.Fatalf("recipient cannot enter workspace: %v", err)
	}
	if _, err := service.Authorize(ctx, owner.UserID, workspace, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("management granted membership: %v", err)
	}
}
