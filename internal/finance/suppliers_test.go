package finance

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestSuppliersSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testSuppliers(t, db, config.SQLite)
}
func TestSuppliersPostgres(t *testing.T) { testSuppliers(t, testdb.Postgres(t), config.Postgres) }
func testSuppliers(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "suppliers@example.com", Password: "long-enough-password", WorkspaceName: "Suppliers"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := SupplierInput{Name: "Supplier", Email: "supplier@example.com"}
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, input); err != nil {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "  "}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty name: %v", err)
	}
	var clientID clients.ClientID
	err = db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES ($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&clientID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.LinkSupplierClient(ctx, actor, owner.WorkspaceID, supplier.ID, supplier.Revision, clientID); err != nil {
		t.Fatal(err)
	}
	detail, links, err := service.GetSupplier(ctx, actor, owner.WorkspaceID, supplier.ID)
	if err != nil || len(links) != 1 || links[0].ClientID != clientID {
		t.Fatalf("linked detail: %+v %+v %v", detail, links, err)
	}
	if err := service.UpdateSupplier(ctx, actor, owner.WorkspaceID, supplier.ID, supplier.Revision, input, true); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	outcomes := make([]error, 2)
	for i := range outcomes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			outcomes[i] = service.UpdateSupplier(ctx, actor, owner.WorkspaceID, supplier.ID, detail.Revision, input, true)
		}(i)
	}
	close(start)
	wg.Wait()
	successes := 0
	for _, err := range outcomes {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent updates: %v", outcomes)
	}
	active, err := service.ListSuppliers(ctx, actor, owner.WorkspaceID, false)
	if err != nil || len(active) != 1 {
		t.Fatalf("active: %+v %v", active, err)
	}
	archived, err := service.ListSuppliers(ctx, actor, owner.WorkspaceID, true)
	if err != nil || len(archived) != 1 {
		t.Fatalf("archived: %+v %v", archived, err)
	}
	_, links, err = service.GetSupplier(ctx, actor, owner.WorkspaceID, supplier.ID)
	if err != nil || len(links) != 1 {
		t.Fatalf("archive lost link: %+v %v", links, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.GetSupplier(ctx, otherActor, other, supplier.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("workspace isolation: %v", err)
	}
	if err := service.LinkSupplierClient(ctx, otherActor, other, supplier.ID, 1, clientID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("client isolation: %v", err)
	}
}
