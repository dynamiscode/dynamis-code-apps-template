package workspaceemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func testOperationalApprovalSQLite(t *testing.T) (*Service, *sql.DB, identity.Principal) {
	t.Helper()
	service, db, owner, _ := testService(t, nil)
	return service, db, owner
}

func addOperationalApprovalMember(t *testing.T, db *sql.DB, auth *identity.Service, driver config.DatabaseDriver, workspaceID identity.WorkspaceID, email string) identity.Principal {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	if err := db.QueryRow(database.Rebind(driver, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`), email, now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(database.Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?) RETURNING id`), workspaceID, userID, now).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'email-writer', 1, 'Email writer', '[]', ?)`),
		workspaceID, `[{"Permission":"workspace_email:read"},{"Permission":"workspace_email:update"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'email-writer')`), workspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, userID, workspaceID, "workspace_email:read")
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func TestOperationalEmailApprovalSQLite(t *testing.T) {
	service, db, owner := testOperationalApprovalSQLite(t)
	exerciseOperationalEmailApproval(t, service, db, owner)
}

func TestOperationalEmailApprovalPostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "operational-owner@example.com", Password: "long-enough-password", WorkspaceName: "Operational",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "workspace_email:update")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.Postgres, auth, secretbox.Keyring{}, nil, slog.Default())
	exerciseOperationalEmailApprovalService(t, db, config.Postgres, service, auth, owner)
}

func exerciseOperationalEmailApproval(t *testing.T, service *Service, db *sql.DB, owner identity.Principal) {
	t.Helper()
	exerciseOperationalEmailApprovalService(t, db, config.SQLite, service, service.auth, owner)
}

func exerciseOperationalEmailApprovalService(t *testing.T, db *sql.DB, driver config.DatabaseDriver, service *Service, auth *identity.Service, owner identity.Principal) {
	t.Helper()
	ctx := context.Background()
	initial, err := service.Get(ctx, owner, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if initial.OperationalApproval.Status != OperationalApprovalStatusNotConfigured || initial.OperationalApproval.Effective ||
		initial.OperationalApproval.Reason != OperationalBasisReasonMissing || !initial.OperationalApproval.CanManage ||
		initial.OperationalApproval.RequiredPolicyVersion != OperationalEmailPolicyVersion ||
		len(initial.OperationalApproval.RequiredCategories) != 3 {
		t.Fatalf("initial operational approval = %+v", initial.OperationalApproval)
	}
	if _, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "approve", LawfulBasis: " "}, identity.AuditContext{}); !errors.Is(err, ErrOperationalApprovalInvalid) {
		t.Fatalf("blank basis error = %v", err)
	}
	if _, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "invalid"}, identity.AuditContext{}); !errors.Is(err, ErrOperationalApprovalInvalid) {
		t.Fatalf("invalid action error = %v", err)
	}
	member := addOperationalApprovalMember(t, db, auth, driver, owner.WorkspaceID, "operational-member@example.com")
	if _, err := service.SaveOperationalApproval(ctx, member, owner.WorkspaceID, OperationalApprovalInput{Action: "approve", LawfulBasis: "Member basis"}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member approval error = %v, want forbidden", err)
	}
	approved, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "approve", LawfulBasis: "Deployment approved operational lawful basis", ExpectedRevision: 0}, identity.AuditContext{RequestID: "operational-approve"})
	if err != nil || !approved.Effective || approved.Reason != "" || approved.Status != OperationalApprovalStatusApproved ||
		approved.LawfulBasis != "Deployment approved operational lawful basis" || approved.PolicyVersion != OperationalEmailPolicyVersion ||
		approved.Revision != 1 || approved.ApprovedByUserID == nil || *approved.ApprovedByUserID != owner.UserID || approved.ApprovedAt == nil ||
		len(approved.Categories) != 3 {
		t.Fatalf("approved operational approval = %+v, %v", approved, err)
	}
	memberView, err := service.Get(ctx, member, owner.WorkspaceID)
	if err != nil || !memberView.OperationalApproval.Effective || memberView.OperationalApproval.CanManage {
		t.Fatalf("member read-only approval = %+v, %v", memberView.OperationalApproval, err)
	}
	if _, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "approve", LawfulBasis: "Other", ExpectedRevision: 0}, identity.AuditContext{}); !errors.Is(err, ErrOperationalApprovalConflict) {
		t.Fatalf("stale approval error = %v", err)
	}
	withdrawn, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "withdraw", ExpectedRevision: 1}, identity.AuditContext{RequestID: "operational-withdraw"})
	if err != nil || withdrawn.Effective || withdrawn.Reason != OperationalBasisReasonWithdrawn || withdrawn.Status != OperationalApprovalStatusWithdrawn ||
		withdrawn.Revision != 2 || withdrawn.WithdrawnByUserID == nil || *withdrawn.WithdrawnByUserID != owner.UserID || withdrawn.WithdrawnAt == nil {
		t.Fatalf("withdrawn operational approval = %+v, %v", withdrawn, err)
	}
	reapproved, err := service.SaveOperationalApproval(ctx, owner, owner.WorkspaceID, OperationalApprovalInput{Action: "approve", LawfulBasis: "Renewed operational lawful basis", ExpectedRevision: 2}, identity.AuditContext{})
	if err != nil || !reapproved.Effective || reapproved.Revision != 3 {
		t.Fatalf("reapproved operational approval = %+v, %v", reapproved, err)
	}
	if _, err := db.ExecContext(ctx, database.Rebind(driver, `UPDATE workspace_email_operational_approvals SET policy_version = 'stale-policy' WHERE workspace_id = ?`), owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	changed, err := service.Get(ctx, owner, owner.WorkspaceID)
	if err != nil || changed.OperationalApproval.Effective || changed.OperationalApproval.Reason != OperationalBasisReasonChanged {
		t.Fatalf("changed operational approval = %+v, %v", changed.OperationalApproval, err)
	}
	var auditCount int
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type IN ('workspace_email.operational_approval_approved', 'workspace_email.operational_approval_withdrawn')`), owner.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("operational approval audit count = %d, %v; want 3", auditCount, err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	section, count, err := service.ExportSection(ctx, tx, owner, owner.WorkspaceID, 10)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("operational approval export count = %d, want 1", count)
	}
	encoded, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, expected := range []string{"workspaceEmailOperationalApproval", "Renewed operational lawful basis", "stale-policy"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("operational approval export missing %q: %s", expected, text)
		}
	}
	for _, forbidden := range []string{"password", "secret", "token", "ciphertext"} {
		if strings.Contains(strings.ToLower(text), forbidden) {
			t.Fatalf("operational approval export leaked %q: %s", forbidden, text)
		}
	}
}
