package identity

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedWorkspaceInvitationResendInvalidatesHandoffs(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, invite.Email)
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	oldHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	invitations, err := service.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || !invitations[0].ExpiresAt.Equal(invite.ExpiresAt) || invitations[0].Email != invite.Email {
		t.Fatalf("resend changed offer or expiry: invitations=%v error=%v", invitations, err)
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old link works: %v", err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, oldHandoff.Token, oldHandoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old handoff works: %v", err)
	}
	newHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeclineManagedWorkspaceInvitation(ctx, session, newHandoff.Token, newHandoff.Binding, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("declined link works: %v", err)
	}
}

func TestManagedWorkspaceInvitationDeliveryTracksCurrentAttempt(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assertDelivery := func(unknown, failed bool) {
		t.Helper()
		invitations, err := service.ListManagedWorkspaceInvitations(ctx, actor)
		if err != nil || len(invitations) != 1 || invitations[0].DeliveryUnknown != unknown || invitations[0].DeliveryFailed != failed {
			t.Fatalf("delivery: invitations=%v error=%v, want unknown=%v failed=%v", invitations, err, unknown, failed)
		}
	}
	assertDelivery(true, false)
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, invite.Secret, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	assertDelivery(false, false)
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assertDelivery(true, false)
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, invite.Secret, false, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("stale delivery result: %v", err)
	}
	assertDelivery(true, false)
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, secret, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	assertDelivery(false, true)
	secret, err = service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assertDelivery(true, false)
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, secret, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	assertDelivery(false, false)
}

func TestManagedWorkspaceResendUsesCurrentSenderAuthority(t *testing.T) {
	service, _ := newTestService(t)
	testManagedWorkspaceResendUsesCurrentSenderAuthority(t, service)
}

func TestPostgresManagedWorkspaceResendUsesCurrentSenderAuthority(t *testing.T) {
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testManagedWorkspaceResendUsesCurrentSenderAuthority(t, service)
}

func testManagedWorkspaceResendUsesCurrentSenderAuthority(t *testing.T, service *Service) {
	t.Helper()
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	first := postgresInsertUser(t, service, "first-manager@example.com")
	second := postgresInsertUser(t, service, "second-manager@example.com")
	for _, user := range []UserID{first, second} {
		if _, err := service.exec(ctx, service.db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, user, Admin, timestamp(service.now())); err != nil {
			t.Fatal(err)
		}
	}
	firstActor := mustAuthorize(t, service, first, owner.WorkspaceID, InvitationsManage)
	secondActor := mustAuthorize(t, service, second, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, firstActor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, service, invite.Email)
	if _, err := service.exec(ctx, service.db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	oldHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.exec(ctx, service.db, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, owner.WorkspaceID, first); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ResendManagedWorkspaceInvitation(ctx, firstActor, invite.ID, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("resend after authority loss = %v", err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, secondActor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old link works: %v", err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, oldHandoff.Token, oldHandoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old handoff works: %v", err)
	}
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding)
	if err != nil || !offer.ExpiresAt.Equal(invite.ExpiresAt) || offer.Email != invite.Email || offer.Grants != invite.Grants {
		t.Fatalf("resend changed offer or expiry: offer=%+v error=%v", offer, err)
	}
	if _, err := service.exec(ctx, service.db, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, owner.WorkspaceID, second); err != nil {
		t.Fatal(err)
	}
	accept := func() error {
		_, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
		return err
	}
	if err := accept(); !errors.Is(err, ErrForbidden) {
		t.Fatalf("acceptance after sender authority loss = %v", err)
	}
	if _, err := service.exec(ctx, service.db, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Admin, owner.WorkspaceID, second); err != nil {
		t.Fatal(err)
	}
	if err := accept(); err != nil {
		t.Fatalf("acceptance with current sender authorized = %v", err)
	}
}
