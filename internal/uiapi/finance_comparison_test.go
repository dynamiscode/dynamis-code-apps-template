package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestFinanceComparisonREST(t *testing.T) {
	auth, db := testIdentity(t)
	testFinanceComparisonREST(t, auth, db)
}

func TestFinanceComparisonRESTPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testFinanceComparisonREST(t, auth, db)
}

func testFinanceComparisonREST(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "comparison-rest@example.com", Password: "long-enough-password", WorkspaceName: "Comparison REST"}, identity.AuditContext{})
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
	if _, err = service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "5000.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "comparison-rest-account"}); err != nil {
		t.Fatal(err)
	}
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expenses", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-02", DueOn: "2020-02-01", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: "comparison-rest-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, bill.ID); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service))
	path := fmt.Sprintf("%s/workspaces/%d/finance/comparison", prefix, owner.WorkspaceID)
	get := func(values url.Values, credential, secret string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path+"?"+values.Encode(), nil)
		request.Header.Set("Authorization", "Bearer "+credential)
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	query := url.Values{"period": {"month"}, "end": {"2020-01-31"}}
	response := get(query, "service-secret", session.Secret)
	var report struct {
		Status     string `json:"status"`
		Period     string `json:"period"`
		Start      string `json:"start"`
		End        string `json:"end"`
		Currency   string `json:"currency"`
		Locale     string `json:"locale"`
		Currencies []struct {
			Currency   string `json:"currency"`
			Decimals   int    `json:"decimals"`
			Recognized struct {
				Sales         struct{ AmountMinor string }
				FixedExpenses struct {
					AmountMinor string `json:"amountMinor"`
					Sources     []struct {
						ID   string `json:"id"`
						Kind string `json:"kind"`
					} `json:"sources"`
				} `json:"fixedExpenses"`
				VariableExpenses struct{ AmountMinor string }
				OtherCosts       struct{ AmountMinor string }
				TotalExpenses    struct{ AmountMinor string }
				OperatingResult  struct{ AmountMinor string }
			} `json:"recognized"`
			CashFlow struct {
				Receipts struct{ AmountMinor string }
				Payments struct{ AmountMinor string }
				Net      struct{ AmountMinor string }
			} `json:"cashFlow"`
		} `json:"currencies"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil {
		t.Fatalf("comparison REST: %d %s (%v)", response.Code, response.Body.String(), err)
	}
	if report.Status != "available" || report.Period != "month" || report.Start != "2020-01-01" || report.End != "2020-01-31" || report.Locale != "en" || len(report.Currencies) != 1 {
		t.Fatalf("comparison REST report: %+v", report)
	}
	group := report.Currencies[0]
	if group.Currency != "USD" || group.Decimals != 2 || group.Recognized.FixedExpenses.AmountMinor != "2500" || group.Recognized.TotalExpenses.AmountMinor != "2500" || group.Recognized.OperatingResult.AmountMinor != "-2500" || len(group.Recognized.FixedExpenses.Sources) != 1 || group.Recognized.FixedExpenses.Sources[0].ID != fmt.Sprint(bill.ID) || group.Recognized.FixedExpenses.Sources[0].Kind != "supplier_bill" {
		t.Fatalf("comparison REST values: %s", response.Body.String())
	}
	if group.CashFlow.Receipts.AmountMinor != "0" || group.CashFlow.Payments.AmountMinor != "0" || group.CashFlow.Net.AmountMinor != "0" {
		t.Fatalf("comparison REST cash flow: %+v", group.CashFlow)
	}
	response = get(url.Values{"period": {"month"}, "end": {"2020-01-31"}, "currency": {"USD"}}, "service-secret", session.Secret)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"currency":"USD"`) {
		t.Fatalf("currency filter: %d %s", response.Code, response.Body.String())
	}
	for _, values := range []url.Values{
		{"period": {"unknown"}, "end": {"2020-01-31"}},
		{"period": {"custom"}, "start": {"2020-01-02"}, "end": {"2020-01-01"}},
		{"period": {"month"}, "end": {"2020-01-31"}, "currency": {"ZZZ"}},
	} {
		response = get(values, "service-secret", session.Secret)
		if response.Code != http.StatusUnprocessableEntity || strings.Contains(response.Body.String(), "2500") {
			t.Fatalf("invalid comparison %v: %d %s", values, response.Code, response.Body.String())
		}
	}

	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('comparison-rest-reader@example.com','2020-01-01') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01') RETURNING id`, owner.WorkspaceID, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'comparison-rest-reader',1,'Comparison reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"finance_accounts:read"},{"Permission":"currencies:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'comparison-rest-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	readerSession, err := auth.CreateSession(ctx, readerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = get(query, "service-secret", readerSession.Secret)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"restricted"`) || strings.Contains(response.Body.String(), "2500") || strings.Contains(response.Body.String(), `"currencies":[`) && strings.Contains(response.Body.String(), `"currency":"USD"`) {
		t.Fatalf("restricted comparison: %d %s", response.Code, response.Body.String())
	}
	if response = get(query, "bad-secret", readerSession.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("service denied: %d", response.Code)
	}
	if response = get(query, "service-secret", "invalid"); response.Code != http.StatusUnauthorized {
		t.Fatalf("session denied: %d", response.Code)
	}

	if _, err = db.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at,correction_on) VALUES($1,$2,2,$3,2500,'USD','2020-01-02','2020-02-01',FALSE,'Legacy correction',$4,'2021-01-01',NULL)`, owner.WorkspaceID, bill.ID, category.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	response = get(query, "service-secret", session.Secret)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"unresolved"`) || strings.Contains(response.Body.String(), "2500") || strings.Contains(response.Body.String(), `"currency":"USD"`) {
		t.Fatalf("unresolved comparison: %d %s", response.Code, response.Body.String())
	}
}
