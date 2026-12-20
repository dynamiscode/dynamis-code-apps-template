package uiapi

import (
	"context"
	"database/sql"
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
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestFinanceObligationsREST(t *testing.T) {
	auth, db := testIdentity(t)
	testFinanceObligationsREST(t, auth, db)
}

func TestFinanceObligationsRESTPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testFinanceObligationsREST(t, auth, db)
}

func testFinanceObligationsREST(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "obligations-rest@example.com", Password: "long-enough-password", WorkspaceName: "Obligations"}, identity.AuditContext{})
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
	account, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "1000.00", Locale: "en", OpeningOn: "2024-11-01", OpeningReference: "Statement", OperationKey: "obligations-rest-account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "REST supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-20", DueOn: "2024-12-01", Reason: "Bill", CategoryID: category.ID.String(), OperationKey: "obligations-rest-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET document_number='INV-465' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, bill.ID); err != nil {
		t.Fatal(err)
	}
	bank, _, err := service.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.PayPayable(ctx, actor, owner.WorkspaceID, finance.PayablePaymentInput{PayableID: bill.ID, AccountID: account.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-12-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Payment", OperationKey: "obligations-rest-payment", ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: fmt.Sprint(bank.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(bank.Revision)}); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service))
	path := fmt.Sprintf("%s/workspaces/%d/finance/obligations", prefix, owner.WorkspaceID)
	get := func(date, credential, secret string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path+"?cutoff="+date, nil)
		request.Header.Set("Authorization", "Bearer "+credential)
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	response := get("2024-11-30", "service-secret", session.Secret)
	var report struct {
		Status          string `json:"status"`
		Cutoff          string `json:"cutoff"`
		UpcomingThrough string `json:"upcomingThrough"`
		Locale          string `json:"locale"`
		SupplierBills   []struct {
			Currency    string `json:"currency"`
			Decimals    int    `json:"decimals"`
			AmountMinor string `json:"amountMinor"`
			Items       []struct {
				ID                 string `json:"id"`
				SupplierName       string `json:"supplierName"`
				DocumentNumber     string `json:"documentNumber"`
				DueOn              string `json:"dueOn"`
				AmountMinor        string `json:"amountMinor"`
				SettledAfterCutoff bool   `json:"settledAfterCutoff"`
				SettledOn          string `json:"settledOn"`
				LaterPayments      []struct {
					EffectiveOn string `json:"effectiveOn"`
					AmountMinor string `json:"amountMinor"`
					Kind        string `json:"kind"`
				} `json:"laterPayments"`
			} `json:"items"`
		} `json:"supplierBills"`
		Upcoming []struct {
			Currency       string `json:"currency"`
			ScheduledMinor string `json:"scheduledMinor"`
			Items          []struct {
				Kind           string `json:"kind"`
				SourceID       string `json:"sourceId"`
				DueOn          string `json:"dueOn"`
				ScheduledMinor string `json:"scheduledMinor"`
				PrincipalMinor string `json:"principalMinor"`
			} `json:"items"`
		} `json:"upcoming"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || report.Status != "available" || report.Cutoff != "2024-11-30" || report.UpcomingThrough != "2024-12-07" || report.Locale != "en" {
		t.Fatalf("obligations: %d %s %v", response.Code, response.Body.String(), err)
	}
	if len(report.SupplierBills) != 1 || report.SupplierBills[0].Currency != "USD" || report.SupplierBills[0].AmountMinor != "10000" || len(report.SupplierBills[0].Items) != 1 || report.SupplierBills[0].Items[0].DocumentNumber != "INV-465" || !report.SupplierBills[0].Items[0].SettledAfterCutoff || report.SupplierBills[0].Items[0].SettledOn != "2024-12-01" || len(report.SupplierBills[0].Items[0].LaterPayments) != 1 || report.SupplierBills[0].Items[0].LaterPayments[0].AmountMinor != "10000" {
		t.Fatalf("historical supplier bill: %s", response.Body.String())
	}
	if len(report.Upcoming) != 1 || report.Upcoming[0].ScheduledMinor != "10000" || len(report.Upcoming[0].Items) != 1 || report.Upcoming[0].Items[0].Kind != "supplier_bill" || report.Upcoming[0].Items[0].DueOn != "2024-12-01" || report.Upcoming[0].Items[0].ScheduledMinor != "10000" || report.Upcoming[0].Items[0].PrincipalMinor != "10000" {
		t.Fatalf("historical upcoming: %s", response.Body.String())
	}
	response = get("2024-12-01", "service-secret", session.Secret)
	if err = json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || len(report.SupplierBills) != 0 || len(report.Upcoming) != 0 {
		t.Fatalf("later cutoff excludes paid bill: %d %s %v", response.Code, response.Body.String(), err)
	}
	revised, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-25", DueOn: "2024-12-01", Reason: "Revised due date", CategoryID: category.ID.String(), OperationKey: "obligations-rest-revised-bill"})
	if err != nil {
		t.Fatal(err)
	}
	revised, err = service.CorrectPayable(ctx, actor, owner.WorkspaceID, revised.ID, finance.PayableCorrection{Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-25", DueOn: "2024-12-20", CorrectionOn: "2024-12-10", Reason: "Corrected due date", OperationKey: "obligations-rest-revised-correction", CategoryID: category.ID.String(), ExpectedRevision: revised.Revision})
	if err != nil {
		t.Fatal(err)
	}
	response = get("2024-11-30", "service-secret", session.Secret)
	if err = json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || len(report.SupplierBills) != 1 || len(report.SupplierBills[0].Items) != 2 {
		t.Fatalf("historical revised bill: %d %s %v", response.Code, response.Body.String(), err)
	}
	foundRevisedBill, foundRevisedUpcoming := false, false
	for _, item := range report.SupplierBills[0].Items {
		if item.ID == fmt.Sprint(revised.ID) && item.DueOn == "2024-12-01" && item.AmountMinor == "6000" {
			foundRevisedBill = true
		}
	}
	for _, group := range report.Upcoming {
		for _, item := range group.Items {
			if item.Kind == "supplier_bill" && item.SourceID == fmt.Sprint(revised.ID) && item.DueOn == "2024-12-01" && item.ScheduledMinor == "6000" {
				foundRevisedUpcoming = true
			}
		}
	}
	if !foundRevisedBill || !foundRevisedUpcoming {
		t.Fatalf("earlier cutoff ignored payable revision: %s", response.Body.String())
	}
	response = get("2024-12-10", "service-secret", session.Secret)
	if err = json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || len(report.SupplierBills) != 1 || len(report.SupplierBills[0].Items) != 1 || report.SupplierBills[0].Items[0].DueOn != "2024-12-20" || len(report.Upcoming) != 0 {
		t.Fatalf("correction at cutoff: %d %s %v", response.Code, response.Body.String(), err)
	}
	response = get("", "service-secret", session.Secret)
	var defaulted struct {
		Status          string `json:"status"`
		Cutoff          string `json:"cutoff"`
		UpcomingThrough string `json:"upcomingThrough"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &defaulted); response.Code != http.StatusOK || err != nil || defaulted.Status != "available" || len(defaulted.Cutoff) != 10 || defaulted.UpcomingThrough <= defaulted.Cutoff {
		t.Fatalf("default cutoff: %d %s %v", response.Code, response.Body.String(), err)
	}
	if response = get("2024-02-30", "service-secret", session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid cutoff: %d %s", response.Code, response.Body.String())
	}
	if response = get("2024-11-30", "bad-secret", session.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("service denied: %d", response.Code)
	}
	if response = get("2024-11-30", "service-secret", "invalid"); response.Code != http.StatusUnauthorized {
		t.Fatalf("session denied: %d", response.Code)
	}
	var user identity.UserID
	var member identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('obligations-rest-member@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "obligations rest limited", Grants: []identity.RoleGrant{{Permission: "finance_accounts:read"}, {Permission: "currencies:read"}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err = auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	memberSession, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = get("2024-11-30", "service-secret", memberSession.Secret)
	var restricted struct {
		Status        string `json:"status"`
		SupplierBills []any  `json:"supplierBills"`
		Upcoming      []any  `json:"upcoming"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &restricted); response.Code != http.StatusOK || err != nil || restricted.Status != "restricted" || len(restricted.SupplierBills) != 0 || len(restricted.Upcoming) != 0 || strings.Contains(response.Body.String(), "10000") || strings.Contains(response.Body.String(), "REST supplier") {
		t.Fatalf("restricted obligations disclosed data: %d %s %v", response.Code, response.Body.String(), err)
	}
}
