package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestConsumptionRESTSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testConsumptionREST(t, db, config.SQLite)
}

func TestConsumptionRESTPostgres(t *testing.T) {
	testConsumptionREST(t, testdb.Postgres(t), config.Postgres)
}

func testConsumptionREST(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "consumption-http@example.com", Password: "long-enough-password", WorkspaceName: "Consumption HTTP"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var viewer identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "consumption-viewer@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&viewer); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4)`, owner.WorkspaceID, viewer, identity.Viewer, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewer, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := finance.NewService(db, auth).CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'HTTP item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	service := inventory.NewService(db, auth)
	if _, err = service.Enable(ctx, actor, owner.WorkspaceID, entry, inventory.EnableInput{Unit: "pieces", EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Purchase(ctx, actor, owner.WorkspaceID, entry, inventory.PurchaseInput{Quantity: 3, UnitCost: "1.25", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-01", Reason: "Historical purchase", OperationKey: "purchase", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other HTTP workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	f := catalogFixture{handler: New(auth, "service-secret", "https://app.example", WithInventory(service)), auth: auth, db: db, owner: owner, secret: session.Secret, csrf: session.CSRFSecret}
	path := f.path("/" + entry.String() + "/stock/consumptions")
	foreignPath := f.path("/"+entry.String()+"/stock/consumptions", other)
	day := time.Now().UTC().Format("2006-01-02")
	body := fmt.Sprintf(`{"quantity":2,"effectiveOn":%q,"reason":"Used","categoryId":%q,"classification":"variable","expectedRevision":2,"operationKey":"http-consume"}`, day, category.ID.String())
	readState := func() (int64, int64, int64) {
		t.Helper()
		var quantity, revision, count int64
		err := db.QueryRowContext(ctx, `SELECT (SELECT COALESCE(SUM(quantity),0) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2),(SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2),(SELECT COUNT(*) FROM inventory_consumptions WHERE workspace_id=$1 AND entry_id=$2)`, owner.WorkspaceID, entry).Scan(&quantity, &revision, &count)
		if err != nil {
			t.Fatal(err)
		}
		return quantity, revision, count
	}
	assertState := func(quantity, revision, count int64) {
		t.Helper()
		q, r, c := readState()
		if q != quantity || r != revision || c != count {
			t.Fatalf("stock state: quantity=%d revision=%d consumptions=%d", q, r, c)
		}
	}
	response := f.request(http.MethodPost, path+"/preview", body, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", response.Code, response.Body.String())
	}
	var preview struct {
		Amounts []struct {
			Currency    string `json:"currency"`
			AmountMinor string `json:"amountMinor"`
		} `json:"amounts"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &preview); err != nil || len(preview.Amounts) != 1 || preview.Amounts[0].Currency != "USD" || preview.Amounts[0].AmountMinor != "250" || preview.Stock.Quantity != 1 {
		t.Fatalf("preview result: %+v %v", preview, err)
	}
	assertState(3, 2, 0)
	response = f.request(http.MethodPost, path, body, viewerSession.Secret, viewerSession.CSRFSecret)
	if response.Code != http.StatusForbidden {
		t.Fatalf("denied: %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, foreignPath, body, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant: %d %s", response.Code, response.Body.String())
	}
	insufficient := fmt.Sprintf(`{"quantity":4,"effectiveOn":%q,"reason":"Used","categoryId":%q,"classification":"variable","expectedRevision":2,"operationKey":"too-many"}`, day, category.ID.String())
	response = f.request(http.MethodPost, path, insufficient, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusConflict {
		t.Fatalf("insufficient: %d %s", response.Code, response.Body.String())
	}
	assertState(3, 2, 0)
	response = f.request(http.MethodPost, path, body, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", response.Code, response.Body.String())
	}
	var committed inventory.Consumption
	if err = json.Unmarshal(response.Body.Bytes(), &committed); err != nil || committed.ID <= 0 || len(committed.Amounts) != 1 || committed.Amounts[0].AmountMinor != 250 || committed.Stock.Quantity != 1 {
		t.Fatalf("commit result: %+v %v", committed, err)
	}
	assertState(1, 3, 1)
	response = f.request(http.MethodPost, path, body, session.Secret, session.CSRFSecret)
	var replay inventory.Consumption
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &replay) != nil || replay.ID != committed.ID {
		t.Fatalf("replay: %d %s", response.Code, response.Body.String())
	}
	stale := fmt.Sprintf(`{"quantity":1,"effectiveOn":%q,"reason":"Used","categoryId":%q,"classification":"variable","expectedRevision":2,"operationKey":"stale"}`, day, category.ID.String())
	response = f.request(http.MethodPost, path, stale, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusConflict {
		t.Fatalf("stale: %d %s", response.Code, response.Body.String())
	}
	changed := fmt.Sprintf(`{"quantity":1,"effectiveOn":%q,"reason":"Used","categoryId":%q,"classification":"variable","expectedRevision":2,"operationKey":"http-consume"}`, day, category.ID.String())
	response = f.request(http.MethodPost, path, changed, session.Secret, session.CSRFSecret)
	if response.Code != http.StatusConflict {
		t.Fatalf("changed replay: %d %s", response.Code, response.Body.String())
	}
	assertState(1, 3, 1)
}
