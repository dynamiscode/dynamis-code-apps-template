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
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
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
	expiredInvitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "expired@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	unexpiredInvitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "unexpired@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	realNow := time.Now().UTC()
	expiringAt := realNow.Add(2 * time.Hour)
	unexpiredAt := realNow.Add(3 * time.Hour)
	for _, invitation := range []struct {
		id        int64
		expiresAt time.Time
	}{
		{expiredInvitation.ID, expiringAt},
		{unexpiredInvitation.ID, unexpiredAt},
	} {
		setInvitationExpiry(t, db, invitation.id, invitation.expiresAt)
	}
	cleanupNow := expiringAt.Add(-30 * time.Second)
	delays := make(chan time.Duration, 2)
	release := make(chan struct{})
	stop := startManagedInvitationCleanup(ctx, service, managedInvitationCleanupOptions{
		now: func() time.Time { return cleanupNow },
		wait: func(ctx context.Context, delay time.Duration) bool {
			delays <- delay
			select {
			case <-ctx.Done():
				return false
			case <-release:
				return true
			}
		},
	})
	defer stop()
	receiveDelay := func() time.Duration {
		t.Helper()
		select {
		case delay := <-delays:
			return delay
		case <-time.After(time.Second):
			t.Fatal("cleanup did not sweep")
			return 0
		}
	}
	if delay := receiveDelay(); delay != 30*time.Second {
		t.Fatalf("cleanup wait = %v, want 30s until next expiry", delay)
	}
	expectInvitationSecret(t, db, expiredInvitation.ID, true)
	expectInvitationSecret(t, db, unexpiredInvitation.ID, true)

	setInvitationExpiry(t, db, expiredInvitation.ID, realNow.Add(-time.Minute))
	cleanupNow = expiringAt
	release <- struct{}{}
	if delay := receiveDelay(); delay != time.Minute {
		t.Fatalf("cleanup wait after expiry = %v, want 1m cap", delay)
	}
	expectInvitationSecret(t, db, expiredInvitation.ID, false)
	expectInvitationSecret(t, db, unexpiredInvitation.ID, true)
}

func setInvitationExpiry(t *testing.T, db *sql.DB, id int64, expiresAt time.Time) {
	t.Helper()
	expires := expiresAt.UTC().Format("2006-01-02T15:04:05.000000000Z")
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = ? WHERE id = ?`, expires, id); err != nil {
		t.Fatal(err)
	}
}

func expectInvitationSecret(t *testing.T, db *sql.DB, id int64, present bool) {
	t.Helper()
	var secret sql.NullString
	if err := db.QueryRow(`SELECT secret_hash FROM managed_workspace_invitations WHERE id = ?`, id).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret.Valid != present {
		t.Fatalf("invitation %d has secret credential = %t, want %t", id, secret.Valid, present)
	}
}
