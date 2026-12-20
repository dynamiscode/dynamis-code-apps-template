package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestInventorySaleREST(t *testing.T) {
	testInventorySaleREST(t, newCatalogFixture(t))
}

func TestInventorySaleRESTPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "sale-rest@example.com", Password: "long-enough-password", WorkspaceName: "Sale REST"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var viewer identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "sale-viewer@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&viewer); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4)`, owner.WorkspaceID, viewer, identity.Viewer, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewer, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	testInventorySaleREST(t, catalogFixture{auth: auth, db: db, owner: owner, secret: session.Secret, csrf: session.CSRFSecret, viewerSecret: viewerSession.Secret})
}

func testInventorySaleREST(t *testing.T, f catalogFixture) {
	t.Helper()
	ctx := context.Background()
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = f.db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Sale') RETURNING id`, f.owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var price catalog.PriceID
	if err = f.db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','2.00','USD','Default','') RETURNING id`, entry).Scan(&price); err != nil {
		t.Fatal(err)
	}
	s := inventory.NewService(f.db, f.auth)
	if _, err = s.Enable(ctx, actor, f.owner.WorkspaceID, entry, inventory.EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	var movement int64
	if err = f.db.QueryRowContext(ctx, `SELECT id FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2`, f.owner.WorkspaceID, entry).Scan(&movement); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, actor, f.owner.WorkspaceID, entry, inventory.CostLotInput{Quantity: 1, Sources: []inventory.LotSourceInput{{MovementID: movement, Quantity: 1}}, UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "cost", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(s))
	path := f.path("/" + entry.String() + "/sales")
	body := fmt.Sprintf(`{"priceId":%q,"quantity":1,"agreedPrice":"0.00","currency":"USD","effectiveOn":"2020-02-01","reason":"complimentary","operationKey":"sale","expectedRevision":2,"expectedPriceRevision":1}`, price.String())
	denied := f.request(http.MethodPost, path, body, f.secret, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("CSRF: %d %s", denied.Code, denied.Body.String())
	}
	denied = f.request(http.MethodPost, path, body, f.viewerSecret, f.csrf)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("read-only: %d %s", denied.Code, denied.Body.String())
	}
	created := f.request(http.MethodPost, path, body, f.secret, f.csrf)
	if created.Code != http.StatusOK {
		t.Fatalf("sale: %d %s", created.Code, created.Body.String())
	}
	var result struct {
		Sale struct {
			ID         string `json:"id"`
			MovementID string `json:"movementId"`
		} `json:"sale"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.Sale.ID == "" || result.Sale.MovementID == "" || result.Stock.Quantity != 0 {
		t.Fatalf("sale result: %s %v", created.Body.String(), err)
	}
	retry := f.request(http.MethodPost, path, body, f.secret, f.csrf)
	if retry.Code != http.StatusOK || retry.Body.String() != created.Body.String() {
		t.Fatalf("replay: %d %s", retry.Code, retry.Body.String())
	}
	stale := fmt.Sprintf(`{"priceId":%q,"quantity":1,"agreedPrice":"2.00","currency":"USD","effectiveOn":"2020-02-02","reason":"backdated","operationKey":"another","expectedRevision":2,"expectedPriceRevision":1}`, price.String())
	conflict := f.request(http.MethodPost, path, stale, f.secret, f.csrf)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("stale stock: %d %s", conflict.Code, conflict.Body.String())
	}
	correction := f.request(http.MethodPost, path+"/"+result.Sale.ID+"/corrections", `{"effectiveOn":"2020-02-02","reason":"cancel","operationKey":"cancel","expectedRevision":3}`, f.secret, f.csrf)
	if correction.Code != http.StatusOK {
		t.Fatalf("correction: %d %s", correction.Code, correction.Body.String())
	}
}
