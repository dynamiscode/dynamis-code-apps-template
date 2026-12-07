package bootstrap

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestManagedInvitationCleanupRunsAtExpiry(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(400 * time.Millisecond).Format("2006-01-02T15:04:05.000000000Z")
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = ? WHERE id = ?`, expires, invitation.ID); err != nil {
		t.Fatal(err)
	}
	stop := startManagedInvitationCleanup(ctx, service)
	defer stop()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var secret sql.NullString
		if err := db.QueryRow(`SELECT secret_hash FROM managed_workspace_invitations WHERE id = ?`, invitation.ID).Scan(&secret); err != nil {
			t.Fatal(err)
		}
		if !secret.Valid {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expired invitation credential was not removed promptly")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
