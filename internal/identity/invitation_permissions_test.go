package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestExpireInvitationsReturnsIterationError(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// The first row scans successfully. SQLite evaluates the malformed JSON
	// only when the iterator advances to the second row.
	_, err = tx.ExecContext(ctx, `
		CREATE TEMP VIEW invitations AS
		SELECT 1 AS id, 1 AS workspace_id, 'invitee@example.com' AS active_email,
		       NULL AS expired_at, '' AS expires_at
		UNION ALL
		SELECT json_extract('invalid', '$'), 1, 'invitee@example.com', NULL, ''
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.expireInvitations(ctx, tx, 1, "invitee@example.com", service.now()); err == nil || !strings.Contains(err.Error(), "malformed JSON") {
		t.Fatalf("expireInvitations returned %v, want SQLite's iteration error", err)
	}
}

func TestInvitationActionsAndIssuerAuthority(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, "invitations:create")
	for _, role := range []struct{ id, grants string }{
		{"creator", `[{"Permission":"invitations:create"}]`},
		{"resender", `[{"Permission":"invitations:resend"}]`},
		{"reader", `[{"Permission":"invitations:read"}]`},
		{"deleter", `[{"Permission":"invitations:delete"}]`},
		{"offered", `[]`},
	} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, boot.WorkspaceID, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	user := insertUser(t, service, db, "manager@example.com")
	insertMembership(t, service, db, boot.WorkspaceID, user, Member)
	member := memberIDFor(t, service, owner, user)
	assign := func(role WorkspaceRoleID) Principal {
		t.Helper()
		if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{role}, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		actor, err := service.authorize(ctx, service.db, user, boot.WorkspaceID, "")
		if err != nil {
			t.Fatal(err)
		}
		return actor
	}
	creator := assign("creator")
	invite, err := service.CreateInvitation(ctx, creator, "one@example.com", Member, 0, AuditContext{}, "offered")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ListInvitations(ctx, creator); !errors.Is(err, ErrForbidden) {
		t.Fatalf("creator read = %v", err)
	}
	if _, err := service.ResendInvitation(ctx, creator, invite.ID, 0, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("creator resend = %v", err)
	}
	if err := service.RevokeInvitation(ctx, creator, invite.ID, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("creator revoke = %v", err)
	}
	if _, err := service.ReplaceInvitation(ctx, creator, invite.ID, "one@example.com", Member, 0, AuditContext{}, "offered"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("creator replace without delete = %v", err)
	}
	second, err := service.CreateInvitation(ctx, creator, "two@example.com", Member, 0, AuditContext{}, "offered")
	if err != nil {
		t.Fatal(err)
	}
	resender := assign("resender")
	if _, err := service.CreateInvitation(ctx, resender, "three@example.com", Member, 0, AuditContext{}, "offered"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("resender create = %v", err)
	}
	secret, err := service.ResendInvitation(ctx, resender, invite.ID, time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	recipient := insertUser(t, service, db, "one@example.com")
	verifyInvitationFixture(t, service, recipient)
	if _, err := service.AcceptInvitation(ctx, secret, recipient, AuditContext{}); err != nil {
		t.Fatalf("resend-only issuer rejected: %v", err)
	}
	secret, err = service.ResendInvitation(ctx, resender, second.ID, time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assign("reader")
	other := insertUser(t, service, db, "two@example.com")
	verifyInvitationFixture(t, service, other)
	if _, err := service.AcceptInvitation(ctx, secret, other, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("lost resend authority = %v", err)
	}
	reader := assign("reader")
	if _, err := service.ListInvitations(ctx, reader); err != nil {
		t.Fatalf("reader list: %v", err)
	}
	if err := service.RevokeInvitation(ctx, reader, second.ID, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("reader revoke = %v", err)
	}
	deleter := assign("deleter")
	if err := service.RevokeInvitation(ctx, deleter, second.ID, AuditContext{}); err != nil {
		t.Fatalf("deleter revoke: %v", err)
	}
}
