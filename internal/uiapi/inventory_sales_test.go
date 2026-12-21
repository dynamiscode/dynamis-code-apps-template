package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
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
	fs := finance.NewService(f.db, f.auth)
	if _, err = transactions.NewService(f.db, f.auth).ListMethods(ctx, actor, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	account, err := fs.Create(ctx, actor, f.owner.WorkspaceID, finance.CreateInput{Name: "Till", Currency: "USD", OpeningAmount: "10.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "sale-rest-account"})
	if err != nil {
		t.Fatal(err)
	}
	stockRevision := func() int64 {
		t.Helper()
		var revision int64
		if err = f.db.QueryRowContext(ctx, `SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2`, f.owner.WorkspaceID, entry).Scan(&revision); err != nil {
			t.Fatal(err)
		}
		return revision
	}
	previewBody := fmt.Sprintf(`{"priceId":%q,"quantity":1,"agreedPrice":"2.00","currency":"USD","effectiveOn":"2020-02-03","reason":"POS sale","expectedRevision":%d,"expectedPriceRevision":1,"recordReceipt":true,"accountId":%q,"paymentMethod":"cash","supportReference":"POS-1"}`, price.String(), stockRevision(), account.ID.String())
	if denied = f.request(http.MethodPost, path+"/preview", previewBody, f.secret, ""); denied.Code != http.StatusForbidden {
		t.Fatalf("preview CSRF: %d %s", denied.Code, denied.Body.String())
	}
	if denied = f.request(http.MethodPost, path+"/preview", previewBody, f.viewerSecret, f.csrf); denied.Code != http.StatusForbidden {
		t.Fatalf("preview viewer: %d %s", denied.Code, denied.Body.String())
	}
	preview := f.request(http.MethodPost, path+"/preview", previewBody, f.secret, f.csrf)
	if preview.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	var previewResult struct {
		Sale struct {
			TotalMinor  string  `json:"totalMinor"`
			MarginMinor *string `json:"marginMinor"`
			CostAmounts []struct {
				Currency    string `json:"currency"`
				AmountMinor string `json:"amountMinor"`
			} `json:"costAmounts"`
			Receipt struct {
				AccountID   string `json:"accountId"`
				AmountMinor string `json:"amountMinor"`
			} `json:"receipt"`
		} `json:"sale"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(preview.Body.Bytes(), &previewResult); err != nil || previewResult.Sale.TotalMinor != "200" || previewResult.Sale.MarginMinor == nil || *previewResult.Sale.MarginMinor != "100" || len(previewResult.Sale.CostAmounts) != 1 || previewResult.Sale.CostAmounts[0].AmountMinor != "100" || previewResult.Sale.Receipt.AccountID != account.ID.String() || previewResult.Sale.Receipt.AmountMinor != "200" || previewResult.Stock.Quantity != 0 {
		t.Fatalf("preview result: %s %v", preview.Body.String(), err)
	}
	var salesBeforePreview, movementsBeforePreview int
	if err = f.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2),(SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$3)`, f.owner.WorkspaceID, entry, account.ID).Scan(&salesBeforePreview, &movementsBeforePreview); err != nil || salesBeforePreview != 2 || movementsBeforePreview != 1 {
		t.Fatalf("preview mutated records: %d %d %v", salesBeforePreview, movementsBeforePreview, err)
	}
	paidBody := fmt.Sprintf(`{"priceId":%q,"quantity":1,"agreedPrice":"2.00","currency":"USD","effectiveOn":"2020-02-03","reason":"POS sale","operationKey":"sale-paid","expectedRevision":%d,"expectedPriceRevision":1,"recordReceipt":true,"accountId":%q,"paymentMethod":"cash","supportReference":"POS-1"}`, price.String(), stockRevision(), account.ID.String())
	paid := f.request(http.MethodPost, path, paidBody, f.secret, f.csrf)
	if paid.Code != http.StatusOK {
		t.Fatalf("paid sale: %d %s", paid.Code, paid.Body.String())
	}
	var paidResult struct {
		Sale struct {
			ID          string `json:"id"`
			TotalMinor  string `json:"totalMinor"`
			MarginMinor string `json:"marginMinor"`
			HasReceipt  bool   `json:"hasReceipt"`
			SupportRef  string `json:"supportReference"`
			Receipt     *struct {
				ID           string `json:"id"`
				AccountID    string `json:"accountId"`
				AmountMinor  string `json:"amountMinor"`
				CorrectionOf string `json:"correctionOf"`
			} `json:"receipt"`
		} `json:"sale"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(paid.Body.Bytes(), &paidResult); err != nil || paidResult.Sale.ID == "" || paidResult.Sale.TotalMinor != "200" || paidResult.Sale.MarginMinor != "100" || !paidResult.Sale.HasReceipt || paidResult.Sale.SupportRef != "POS-1" || paidResult.Sale.Receipt == nil || paidResult.Sale.Receipt.AccountID != account.ID.String() || paidResult.Sale.Receipt.AmountMinor != "200" || paidResult.Sale.Receipt.CorrectionOf != "" || paidResult.Stock.Quantity != 0 {
		t.Fatalf("paid result: %s %v", paid.Body.String(), err)
	}
	paidReplay := f.request(http.MethodPost, path, paidBody, f.secret, f.csrf)
	if paidReplay.Code != http.StatusOK || paidReplay.Body.String() != paid.Body.String() {
		t.Fatalf("paid replay: %d %s", paidReplay.Code, paidReplay.Body.String())
	}
	history := f.request(http.MethodGet, path, "", f.secret, "")
	if history.Code != http.StatusOK || !strings.Contains(history.Body.String(), `"canReceipt":true`) || !strings.Contains(history.Body.String(), `"amountMinor":"200"`) || !strings.Contains(history.Body.String(), `"hasReceipt":true`) {
		t.Fatalf("sale history: %d %s", history.Code, history.Body.String())
	}
	paidCorrectionBody := fmt.Sprintf(`{"effectiveOn":"2020-02-04","reason":"Customer return","operationKey":"cancel-paid","expectedRevision":%d}`, stockRevision())
	paidCorrection := f.request(http.MethodPost, path+"/"+paidResult.Sale.ID+"/corrections", paidCorrectionBody, f.secret, f.csrf)
	if paidCorrection.Code != http.StatusOK {
		t.Fatalf("paid correction: %d %s", paidCorrection.Code, paidCorrection.Body.String())
	}
	var correctedResult struct {
		Sale struct {
			CorrectionOf string `json:"correctionOf"`
			Receipt      *struct {
				AmountMinor  string `json:"amountMinor"`
				CorrectionOf string `json:"correctionOf"`
			} `json:"receipt"`
		} `json:"sale"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(paidCorrection.Body.Bytes(), &correctedResult); err != nil || correctedResult.Sale.CorrectionOf != paidResult.Sale.ID || correctedResult.Sale.Receipt == nil || correctedResult.Sale.Receipt.AmountMinor != "-200" || correctedResult.Sale.Receipt.CorrectionOf != paidResult.Sale.Receipt.ID || correctedResult.Stock.Quantity != 1 {
		t.Fatalf("paid correction result: %s %v", paidCorrection.Body.String(), err)
	}
	zeroReceiptBody := fmt.Sprintf(`{"priceId":%q,"quantity":1,"agreedPrice":"0.00","currency":"USD","effectiveOn":"2020-02-05","reason":"Complimentary","operationKey":"sale-zero-receipt","expectedRevision":%d,"expectedPriceRevision":1,"recordReceipt":true,"accountId":%q,"paymentMethod":"cash"}`, price.String(), stockRevision(), account.ID.String())
	zeroReceipt := f.request(http.MethodPost, path, zeroReceiptBody, f.secret, f.csrf)
	if zeroReceipt.Code != http.StatusOK {
		t.Fatalf("zero receipt sale: %d %s", zeroReceipt.Code, zeroReceipt.Body.String())
	}
	var zeroResult struct {
		Sale struct {
			HasReceipt bool `json:"hasReceipt"`
			Receipt    any  `json:"receipt"`
		} `json:"sale"`
		Stock struct {
			Quantity int64 `json:"quantity"`
		} `json:"stock"`
	}
	if err = json.Unmarshal(zeroReceipt.Body.Bytes(), &zeroResult); err != nil || zeroResult.Sale.HasReceipt || zeroResult.Sale.Receipt != nil || zeroResult.Stock.Quantity != 0 {
		t.Fatalf("zero receipt result: %s %v", zeroReceipt.Body.String(), err)
	}
	var movementCount, transactionCount int
	if err = f.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1)`, f.owner.WorkspaceID, account.ID).Scan(&movementCount, &transactionCount); err != nil || movementCount != 3 || transactionCount != 1 {
		t.Fatalf("finance records after zero-price sale: movements=%d transactions=%d %v", movementCount, transactionCount, err)
	}
	oversellBody := fmt.Sprintf(`{"priceId":%q,"quantity":2,"agreedPrice":"2.00","currency":"USD","effectiveOn":"2020-02-06","reason":"Oversell","operationKey":"sale-oversell-rest","expectedRevision":%d,"expectedPriceRevision":1,"recordReceipt":true,"accountId":%q,"paymentMethod":"cash"}`, price.String(), stockRevision(), account.ID.String())
	oversell := f.request(http.MethodPost, path, oversellBody, f.secret, f.csrf)
	if oversell.Code != http.StatusConflict {
		t.Fatalf("oversell REST: %d %s", oversell.Code, oversell.Body.String())
	}
}
