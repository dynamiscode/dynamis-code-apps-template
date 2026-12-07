package identity

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestManagedWorkspaceCreationRespectsAncestorCapacity(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	child := insertWorkspace(t, service, db, "Child manager")
	insertMembership(t, service, db, child, owner.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, owner.WorkspaceID, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit) VALUES (?, 1, 10)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, service, owner.UserID, child, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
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
	accept := func() error {
		_, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Grandchild"}, AuditContext{})
		return err
	}
	if err := accept(); !errors.Is(err, ErrManagedWorkspaceCountCapacity) || !errors.Is(err, ErrManagedWorkspaceCapacity) {
		t.Fatalf("ancestor capacity: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET descendant_workspace_limit = 2, membership_limit = 2 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := accept(); !errors.Is(err, ErrManagedMembershipCapacity) || !errors.Is(err, ErrManagedWorkspaceCapacity) {
		t.Fatalf("ancestor membership capacity: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 3 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := accept(); err != nil {
		t.Fatalf("retry after capacity increase: %v", err)
	}
}

func TestMembershipGrowthRespectsAncestorCapacity(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	child := insertWorkspace(t, service, db, "Child")
	insertMembership(t, service, db, child, owner.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, owner.WorkspaceID, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 2)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "new@example.com")
	actor := mustAuthorize(t, service, owner.UserID, child, MembersCreate)
	if err := service.AddMember(ctx, actor, user, Admin, AuditContext{}); !errors.Is(err, ErrManagedWorkspaceCapacity) {
		t.Fatalf("membership exceeded ancestor ceiling: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 3 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := service.AddMember(ctx, actor, user, Admin, AuditContext{}); err != nil {
		t.Fatalf("membership after capacity increase: %v", err)
	}
}

func TestMembershipGrowthFailsClosedWhenCapacityLockIsMissing(t *testing.T) {
	service, db := newTestService(t)
	var logs bytes.Buffer
	service.logger = slog.New(slog.NewTextHandler(&logs, nil))
	owner := bootstrapOwner(t, service)
	user := insertUser(t, service, db, "new@example.com")
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, MembersCreate)
	if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := service.AddMember(context.Background(), actor, user, Admin, AuditContext{}); !errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("missing capacity lock: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("missing persistent uncertainty audit: count=%d error=%v", count, err)
	}
	if !strings.Contains(logs.String(), "workspace capacity accounting uncertain") {
		t.Fatalf("missing operator alert: %s", logs.String())
	}
}
