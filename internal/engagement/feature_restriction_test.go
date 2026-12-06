package engagement

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestClientsRestrictionBlocksMutationsButAllowsOwnerRecovery(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	audit := identity.AuditContext{}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Manager"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.CreateWorkspace(ctx, manager, identity.WorkspaceCreateInput{Name: "Managed"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, boot.WorkspaceID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	client, err := clientService.Create(ctx, owner, child, clients.Input{DisplayName: "Existing"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, config.SQLite, auth)
	stage, err := svc.CreateStage(ctx, owner, child, StageInput{Name: "Open", Kind: "open"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	engagement, err := svc.Create(ctx, owner, child, Input{Name: "Existing", ClientID: client.ID, StageID: stage.ID}, audit)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, owner, "client only", []identity.Permission{"clients:delete"}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := auth.AuthenticateAPIToken(ctx, token.Secret, "clients:delete", audit)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", true, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := clientService.Create(ctx, owner, child, clients.Input{DisplayName: "Blocked"}, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("client create under restriction = %v", err)
	}
	if err := svc.SetName(ctx, owner, child, engagement.ID, "Blocked", audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("engagement update under restriction = %v", err)
	}
	if _, err := svc.CreateStage(ctx, owner, child, StageInput{Name: "Blocked", Kind: "open"}, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("stage create under restriction = %v", err)
	}
	if err := clientService.Delete(ctx, scoped, child, client.ID, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("delete without engagement scope = %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := clientService.ExportClients(ctx, tx, owner, child, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if len(exported.Clients) != 1 || exported.Clients[0].DisplayName != "Existing" {
		t.Fatalf("owner export under restriction = %+v", exported.Clients)
	}
	if err := clientService.Delete(ctx, owner, child, client.ID, audit); err != nil {
		t.Fatalf("owner delete under restriction = %v", err)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM engagements WHERE workspace_id = ? AND client_id = ?`, child, client.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("remaining engagements = %d, %v", remaining, err)
	}
}
