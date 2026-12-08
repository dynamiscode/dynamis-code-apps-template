//go:build browser

package browsertest

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func (fixture *browserFixture) openIsolatedWorkspace(t *testing.T, tab context.Context) string {
	t.Helper()
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: fixture.appDBFile, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var workspace identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := tx.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, t.Name(), now).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	email := "native-" + workspace.String() + "@example.com"
	var user identity.UserID
	if err := tx.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, email, now, fixtureOwnerEmail).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspace, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, workspace, user); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: fixture.appDBFile, MaxOpenConns: 1, MaxIdleConns: 1})
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanup.Close()
		for _, query := range []string{
			`DELETE FROM audit_events WHERE workspace_id = ?`,
			`DELETE FROM workspaces WHERE id = ?`,
		} {
			if _, err := cleanup.Exec(query, workspace); err != nil {
				t.Errorf("clean isolated workspace: %v", err)
				return
			}
		}
		if _, err := cleanup.Exec(`DELETE FROM users WHERE id = ?`, user); err != nil {
			t.Errorf("clean isolated user: %v", err)
		}
	})
	signInAs(t, tab, email, fixturePassword)
	return "/workspaces/" + workspace.String()
}
