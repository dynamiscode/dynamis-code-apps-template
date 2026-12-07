package identity

import (
	"context"
	"database/sql"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedEmailRecoverySQLite(t *testing.T) {
	s, _ := newTestService(t)
	testManagedEmailRecovery(t, s)
}

func TestManagedEmailRecoveryPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testManagedEmailRecovery(t, s)
}

func testManagedEmailRecovery(t *testing.T, s *Service) {
	t.Helper()
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	insertWorkspace := func(name string, parent WorkspaceID) WorkspaceID {
		t.Helper()
		var workspace WorkspaceID
		if err := s.queryRow(ctx, s.db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, 'en', ?) RETURNING id`, name, timestamp(s.now())).Scan(&workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, s.db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, root.UserID, Owner, timestamp(s.now())); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, s.db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, parent, timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
			t.Fatal(err)
		}
		return workspace
	}
	manager := insertWorkspace("Manager", root.WorkspaceID)
	for _, revoke := range []bool{false, true} {
		target := insertWorkspace("Target", manager)
		child := insertWorkspace("Child", target)
		for _, edge := range [][2]WorkspaceID{{target, manager}, {child, target}} {
			if _, err := s.exec(ctx, s.db, `INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'ciphertext', 1, '', 0, '', ?, ?)`, edge[0], edge[1], timestamp(s.now()), timestamp(s.now())); err != nil {
				t.Fatal(err)
			}
		}
		actor := mustAuthorize(t, s, root.UserID, target, WorkspaceDelete)
		preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		var secret string
		if err := s.queryRow(ctx, s.db, `SELECT encrypted_password FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, target, manager).Scan(&secret); err != nil || secret != "ciphertext" {
			t.Fatalf("retained target configuration: %q, %v", secret, err)
		}
		var count int
		if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, child, target).Scan(&count); err != nil || count != 0 {
			t.Fatalf("deleted manager configuration on surviving child: %d, %v", count, err)
		}
		if revoke {
			grants := unrestrictedManagementGrants()
			grants.Connections = ManagementRight{}
			if _, err := s.exec(ctx, s.db, `UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(grants), manager); err != nil {
				t.Fatal(err)
			}
		}
		session := ownershipTestSession(t, s, root.UserID)
		recovery, err := s.AuthenticateRecoverySession(ctx, session)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RestoreWorkspace(ctx, recovery, target, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		err = s.queryRow(ctx, s.db, `SELECT encrypted_password FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, target, manager).Scan(&secret)
		if revoke {
			if err != sql.ErrNoRows {
				t.Fatalf("unauthorized configuration retained after restoration: %v", err)
			}
		} else if err != nil || secret != "ciphertext" {
			t.Fatalf("restored configuration: %q, %v", secret, err)
		}
	}
}
