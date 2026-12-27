package uiapi

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/reporting"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"strconv"
)

func financeReportGet(handler http.Handler, path, credential, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if credential != "" {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestFinanceReportRESTAndCSV(t *testing.T) {
	auth, db := testIdentity(t)
	testFinanceReportRESTAndCSV(t, auth, db)
}

func TestFinanceReportRESTAndCSVPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testFinanceReportRESTAndCSV(t, auth, db)
}

func testFinanceReportRESTAndCSV(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "report-rest@example.com", Password: "long-enough-password", WorkspaceName: "Reports"}, identity.AuditContext{})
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
	service := finance.NewService(db, auth)
	if _, err = service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "report-rest-account"}); err != nil {
		t.Fatal(err)
	}
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-02", DueOn: "2020-01-31", Reason: "Report bill", CategoryID: category.ID.String(), OperationKey: "report-rest-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed',document_number='=1+1' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, bill.ID); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service))
	base := fmt.Sprintf("%s/workspaces/%d/finance/reports", prefix, owner.WorkspaceID)

	response := financeReportGet(handler, base+"/supplier-bills?order=amount_desc", "service-secret", session.Secret)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("report JSON: %d %s headers=%v", response.Code, response.Body.String(), response.Header())
	}
	var payload struct {
		Report    string             `json:"report"`
		Title     string             `json:"title"`
		Scope     string             `json:"scope"`
		Role      string             `json:"role"`
		Columns   []reporting.Column `json:"columns"`
		Rows      [][]string         `json:"rows"`
		TotalRows int                `json:"totalRows"`
		Locale    string             `json:"locale"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload.Report != "supplier-bills" || payload.Title != "Supplier bills" || payload.Role != "owner" || payload.TotalRows != 1 || len(payload.Rows) != 1 || !strings.Contains(payload.Scope, "amount_desc") {
		t.Fatalf("report payload: %+v %v body=%s", payload, err, response.Body.String())
	}
	if len(payload.Rows[0]) != len(payload.Columns) || payload.Rows[0][0] != "2020-01-02" || payload.Rows[0][8] != "25.00" || payload.Rows[0][3] != "=1+1" {
		t.Fatalf("report row: %+v columns=%+v", payload.Rows, payload.Columns)
	}

	export := financeReportGet(handler, base+"/supplier-bills/export?order=amount_desc", "service-secret", session.Secret)
	if export.Code != http.StatusOK || !strings.HasPrefix(export.Header().Get("Content-Type"), "text/csv") || export.Header().Get("X-Report-Role") != "owner" || export.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("report CSV: %d headers=%v body=%s", export.Code, export.Header(), export.Body.String())
	}
	if !strings.Contains(export.Header().Get("Content-Disposition"), "supplier-bills.csv") {
		t.Fatalf("CSV disposition: %q", export.Header().Get("Content-Disposition"))
	}
	body := export.Body.String()
	if !strings.Contains(body, "'=1+1") || !strings.Contains(body, "2020-01-02") || !strings.Contains(body, "25.00") || strings.Contains(body, "'2020-01-02") {
		t.Fatalf("CSV body: %s", body)
	}

	empty := financeReportGet(handler, base+"/supplier-bills?from=2030-01-01", "service-secret", session.Secret)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"rows":[]`) || !strings.Contains(empty.Body.String(), `"totalRows":0`) {
		t.Fatalf("empty report: %d %s", empty.Code, empty.Body.String())
	}
	if response = financeReportGet(handler, base+"/payments?from=not-a-date", "service-secret", session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid filter: %d %s", response.Code, response.Body.String())
	}
	if response = financeReportGet(handler, base+"/payments?from=2020-01-03&to=2020-01-01", "service-secret", session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inverted range: %d %s", response.Code, response.Body.String())
	}
	if response = financeReportGet(handler, base+"/supplier-bills", "service-secret", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("missing session: %d %s", response.Code, response.Body.String())
	}
	if response = financeReportGet(handler, base+"/supplier-bills", "wrong-secret", session.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("bad credential: %d %s", response.Code, response.Body.String())
	}
	if response = financeReportGet(handler, base+"/current-inventory", "service-secret", session.Secret); response.Code != http.StatusNotFound {
		t.Fatalf("current inventory without Inventory composition: %d %s", response.Code, response.Body.String())
	}
	var deniedUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password_hash,created_at) SELECT 'report-rest-denied@example.com',password_hash,created_at FROM users WHERE id=$1 RETURNING id`, owner.UserID).Scan(&deniedUser); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,'viewer','2021-01-01')`, owner.WorkspaceID, deniedUser); err != nil {
		t.Fatal(err)
	}
	deniedSession, err := auth.CreateSession(ctx, identity.UserID(deniedUser), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response = financeReportGet(handler, base+"/supplier-bills", "service-secret", deniedSession.Secret); response.Code != http.StatusForbidden {
		t.Fatalf("denied report: %d %s", response.Code, response.Body.String())
	}
	if response = financeReportGet(handler, base+"/supplier-bills/export", "service-secret", deniedSession.Secret); response.Code != http.StatusForbidden {
		t.Fatalf("denied export: %d %s", response.Code, response.Body.String())
	}

	t.Run("filtered expenses across pages", func(t *testing.T) {
		for i := 1; i <= 51; i++ {
			_, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{
				SupplierID: supplier.ID, CategoryID: category.ID.String(), Currency: "USD", Locale: "en",
				Amount: fmt.Sprintf("%d.00", i), EffectiveOn: "2020-01-03", DueOn: "2020-01-31",
				Reason: "Gasto", OperationKey: fmt.Sprintf("report-rest-expense-%d", i),
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		path := base + "/expenses/export?support=unsupported&order=amount_desc"
		download := financeReportGet(handler, path, "service-secret", session.Secret)
		if download.Code != http.StatusOK || download.Header().Get("Content-Type") != "text/csv; charset=utf-8" || download.Header().Get("X-Report-Role") != "owner" {
			t.Fatalf("expenses export: %d %v", download.Code, download.Header())
		}
		rows, err := csv.NewReader(download.Body).ReadAll()
		if err != nil || len(rows) != 52 || rows[0][9] != "amount" {
			t.Fatalf("expenses CSV rows: %d, error: %v", len(rows), err)
		}
		for i, row := range rows[1:] {
			if row[7] != "unsupported" || row[9] != fmt.Sprintf("%d.00", 51-i) {
				t.Fatalf("wrong classification or order at row %d: %v", i, row)
			}
		}
		if denied := financeReportGet(handler, path, "service-secret", deniedSession.Secret); denied.Code != http.StatusForbidden || denied.Header().Get("Content-Disposition") != "" {
			t.Fatalf("restricted expenses download: %d", denied.Code)
		}
	})
}

func TestFinanceReportAuthorizationSQLite(t *testing.T) {
	auth, db := testIdentity(t)
	testFinanceReportAuthorizationREST(t, auth, db)
}

func TestFinanceReportAuthorizationPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testFinanceReportAuthorizationREST(t, auth, db)
}

func reportTestRoleSession(t *testing.T, ctx context.Context, auth *identity.Service, db *sql.DB, workspace identity.WorkspaceID, roleID string, permissions ...identity.Permission) string {
	t.Helper()
	var userID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,'2024-01-01') RETURNING id`, roleID+"-"+fmt.Sprint(workspace)+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2024-01-01') RETURNING id`, workspace, userID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	grants := make([]identity.RoleGrant, 0, len(permissions))
	for _, permission := range permissions {
		grants = append(grants, identity.RoleGrant{Permission: permission})
	}
	encoded, err := json.Marshal(grants)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,$2,1,$3,'[]',$4)`, workspace, roleID, roleID, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,$3)`, workspace, memberID, roleID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return session.Secret
}

func testFinanceReportAuthorizationREST(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "report-auth-rest@example.com", Password: "long-enough-password", WorkspaceName: "Report auth REST"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	account, err := service.Create(ctx, ownerActor, owner.WorkspaceID, finance.CreateInput{Name: "Report auth bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "report-auth-rest-account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := service.CreateSupplier(ctx, ownerActor, owner.WorkspaceID, finance.SupplierInput{Name: "Report auth supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, ownerActor, owner.WorkspaceID, 0, "Report auth supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, ownerActor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Report auth bill", CategoryID: category.ID.String(), OperationKey: "report-auth-rest-bill"})
	if err != nil {
		t.Fatal(err)
	}
	inventoryTable := reporting.Table{
		Report: "current-inventory", Title: "Current inventory", Role: "owner", Scope: "Current inventory · Current stock",
		Columns: []reporting.Column{{Key: "entryId", Kind: reporting.Identifier}},
		Rows:    [][]string{{"e1"}},
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service), WithInventory(&inventoryReportTestService{table: inventoryTable}))
	base := fmt.Sprintf("%s/workspaces/%d/finance/reports", prefix, owner.WorkspaceID)
	accountQuery := fmt.Sprintf("?accountId=%s&period=custom&start=2021-01-01&end=2021-01-02", account.ID.String())
	reportPath := func(root, report, suffix string) string {
		path := root + "/" + report + suffix
		if report == "cash-closing" {
			path += accountQuery
		}
		return path
	}
	reports := []string{"payments", "expenses", "upcoming-obligations", "supplier-bills", "ledger-movements", "cash-closing", "current-inventory"}
	for _, report := range reports {
		if response := financeReportGet(handler, reportPath(base, report, ""), "service-secret", session.Secret); response.Code != http.StatusOK {
			t.Fatalf("owner %s: %d %s", report, response.Code, response.Body.String())
		}
		if response := financeReportGet(handler, reportPath(base, report, "/export"), "service-secret", session.Secret); response.Code != http.StatusOK {
			t.Fatalf("owner %s export: %d %s", report, response.Code, response.Body.String())
		}
	}

	payablesReader := reportTestRoleSession(t, ctx, auth, db, owner.WorkspaceID, "report-rest-payables-reader", "payables:read", "suppliers:read", "currencies:read", "expense_categories:read")
	for _, report := range []string{"supplier-bills", "expenses"} {
		for _, suffix := range []string{"", "/export"} {
			if response := financeReportGet(handler, base+"/"+report+suffix, "service-secret", payablesReader); response.Code != http.StatusOK {
				t.Fatalf("payables reader %s%s: %d %s", report, suffix, response.Code, response.Body.String())
			}
		}
	}
	if response := financeReportGet(handler, base+"/supplier-bills", "service-secret", payablesReader); !strings.Contains(response.Body.String(), strconv.FormatInt(bill.ID, 10)) {
		t.Fatalf("payables reader missing authorized bill: %s", response.Body.String())
	}
	for _, report := range []string{"payments", "upcoming-obligations", "ledger-movements", "cash-closing", "current-inventory"} {
		for _, suffix := range []string{"", "/export"} {
			response := financeReportGet(handler, reportPath(base, report, suffix), "service-secret", payablesReader)
			if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Report auth supplier") || strings.Contains(response.Body.String(), "25.00") {
				t.Fatalf("payables reader denied %s%s: %d %s", report, suffix, response.Code, response.Body.String())
			}
		}
	}

	accountsReader := reportTestRoleSession(t, ctx, auth, db, owner.WorkspaceID, "report-rest-accounts-reader", "finance_accounts:read", "currencies:read")
	for _, report := range []string{"payments", "ledger-movements", "cash-closing"} {
		for _, suffix := range []string{"", "/export"} {
			if response := financeReportGet(handler, reportPath(base, report, suffix), "service-secret", accountsReader); response.Code != http.StatusOK {
				t.Fatalf("accounts reader %s%s: %d %s", report, suffix, response.Code, response.Body.String())
			}
		}
	}
	for _, report := range []string{"expenses", "upcoming-obligations", "supplier-bills", "current-inventory"} {
		for _, suffix := range []string{"", "/export"} {
			response := financeReportGet(handler, base+"/"+report+suffix, "service-secret", accountsReader)
			if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Report auth supplier") || strings.Contains(response.Body.String(), "25.00") {
				t.Fatalf("accounts reader denied %s%s: %d %s", report, suffix, response.Code, response.Body.String())
			}
		}
	}

	narrowPayablesReader := reportTestRoleSession(t, ctx, auth, db, owner.WorkspaceID, "report-rest-narrow-payables-reader", "payables:read")
	if response := financeReportGet(handler, base+"/supplier-bills", "service-secret", narrowPayablesReader); response.Code != http.StatusForbidden {
		t.Fatalf("narrow payables reader: %d %s", response.Code, response.Body.String())
	}
	inventoryReader := reportTestRoleSession(t, ctx, auth, db, owner.WorkspaceID, "report-rest-inventory-reader", "inventory:read", "catalog_entries:read", "prices:read", "currencies:read")
	for _, suffix := range []string{"", "/export"} {
		if response := financeReportGet(handler, base+"/current-inventory"+suffix, "service-secret", inventoryReader); response.Code != http.StatusOK {
			t.Fatalf("inventory reader %s: %d %s", suffix, response.Code, response.Body.String())
		}
	}
	if response := financeReportGet(handler, base+"/supplier-bills", "service-secret", inventoryReader); response.Code != http.StatusForbidden {
		t.Fatalf("inventory reader supplier bills: %d %s", response.Code, response.Body.String())
	}
	incompleteInventoryReader := reportTestRoleSession(t, ctx, auth, db, owner.WorkspaceID, "report-rest-incomplete-inventory-reader", "inventory:read", "catalog_entries:read", "currencies:read")
	if response := financeReportGet(handler, base+"/current-inventory", "service-secret", incompleteInventoryReader); response.Code != http.StatusForbidden {
		t.Fatalf("incomplete inventory reader: %d %s", response.Code, response.Body.String())
	}

	var viewerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('report-auth-rest-viewer@example.com','2024-01-01') RETURNING id`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,'viewer','2024-01-01')`, owner.WorkspaceID, viewerID); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "/export"} {
		response := financeReportGet(handler, base+"/supplier-bills"+suffix, "service-secret", viewerSession.Secret)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "25.00") {
			t.Fatalf("viewer supplier bills%s: %d %s", suffix, response.Code, response.Body.String())
		}
	}

	otherWorkspace, err := auth.CreateWorkspace(ctx, ownerActor, identity.WorkspaceCreateInput{Name: "Other report auth"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherBase := fmt.Sprintf("%s/workspaces/%d/finance/reports", prefix, otherWorkspace)
	for _, suffix := range []string{"", "/export"} {
		response := financeReportGet(handler, otherBase+"/supplier-bills"+suffix, "service-secret", payablesReader)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "25.00") {
			t.Fatalf("cross-workspace supplier bills%s: %d %s", suffix, response.Code, response.Body.String())
		}
	}
}

type inventoryReportTestService struct {
	inventoryTestService
	table reporting.Table
	err   error
}

func (s *inventoryReportTestService) CurrentInventoryReport(context.Context, identity.Principal, identity.WorkspaceID, string) (reporting.Table, error) {
	return s.table, s.err
}

func TestInventoryReportRESTAndCSV(t *testing.T) {
	testInventoryReportRESTAndCSV(t, newCatalogFixture(t))
}

func TestInventoryReportRESTAndCSVPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-report-rest@example.com", Password: "long-enough-password", WorkspaceName: "Inventory Reports"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var viewerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "inventory-report-viewer@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4)`, owner.WorkspaceID, viewerID, identity.Viewer, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	testInventoryReportRESTAndCSV(t, catalogFixture{auth: auth, db: db, owner: owner, secret: session.Secret, csrf: session.CSRFSecret, viewerSecret: viewerSession.Secret})
}

func testInventoryReportRESTAndCSV(t *testing.T, f catalogFixture) {
	t.Helper()
	table := reporting.Table{
		Report: "current-inventory", Title: "Current inventory", Role: "owner", Scope: "Current inventory · Current stock",
		Columns: []reporting.Column{{Key: "entryId", Kind: reporting.Identifier}, {Key: "quantity", Kind: reporting.Number}, {Key: "name", Kind: reporting.Text}},
		Rows:    [][]string{{"e1", "3", "=Item"}},
	}
	service := &inventoryReportTestService{table: table}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	base := fmt.Sprintf("/workspaces/%d/finance/reports/current-inventory", f.owner.WorkspaceID)
	response := f.request(http.MethodGet, base, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("inventory report: %d %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"report":"current-inventory"`) || !strings.Contains(response.Body.String(), `"rows":[["e1","3","=Item"]]`) {
		t.Fatalf("inventory report body: %s", response.Body.String())
	}
	export := f.request(http.MethodGet, base+"/export", "", f.secret, "")
	if export.Code != http.StatusOK || !strings.Contains(export.Body.String(), "'=Item") || !strings.Contains(export.Body.String(), "3") {
		t.Fatalf("inventory CSV: %d %s headers=%v", export.Code, export.Body.String(), export.Header())
	}
	deniedViewer := f.request(http.MethodGet, base, "", f.viewerSecret, "")
	if deniedViewer.Code != http.StatusForbidden {
		t.Fatalf("denied viewer inventory report: %d %s", deniedViewer.Code, deniedViewer.Body.String())
	}
	deniedExport := f.request(http.MethodGet, base+"/export", "", f.viewerSecret, "")
	if deniedExport.Code != http.StatusForbidden {
		t.Fatalf("denied viewer inventory export: %d %s", deniedExport.Code, deniedExport.Body.String())
	}
	service.err = identity.ErrForbidden
	denied := f.request(http.MethodGet, base, "", f.secret, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("denied inventory report: %d %s", denied.Code, denied.Body.String())
	}
}
