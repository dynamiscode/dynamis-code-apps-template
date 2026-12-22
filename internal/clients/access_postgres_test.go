package clients

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedFeatureRestrictedClientReadIsForbiddenPostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Restricted",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := principalFor(t, auth, boot.UserID, boot.WorkspaceID, identity.ResourcesWrite)
	service := NewService(db, config.Postgres, auth, 50)
	client, err := service.Create(ctx, actor, boot.WorkspaceID, Input{DisplayName: "Restricted client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var manager identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Manager", now).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, manager, boot.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES ($1, $2, $3, $4)`, boot.WorkspaceID, manager, now, `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	managerActor, err := auth.Authorize(ctx, boot.UserID, manager, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, managerActor, boot.WorkspaceID, "clients", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Get(ctx, actor, boot.WorkspaceID, client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("Get() error = %v, want ErrForbidden", err)
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := service.GetInTx(ctx, tx, actor, boot.WorkspaceID, client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("GetInTx() error = %v, want ErrForbidden", err)
	}
}
