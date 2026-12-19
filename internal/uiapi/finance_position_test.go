package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestFinancePositionREST(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "position-rest@example.com", Password: "long-enough-password", WorkspaceName: "Position"}, identity.AuditContext{})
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
	_, err = service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "123.45", Locale: "en", OpeningOn: "2020-01-02", OpeningReference: "Statement", OperationKey: "position-rest-account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expense", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-02", DueOn: "2020-01-31", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: "position-rest-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed',document_number='INV-1' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, bill.ID); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service))
	path := fmt.Sprintf("%s/workspaces/%d/finance/position", prefix, owner.WorkspaceID)
	get := func(date string, credential, secret string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path+"?asOf="+date, nil)
		request.Header.Set("Authorization", "Bearer "+credential)
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := get("2020-01-01", "service-secret", session.Secret); response.Code != http.StatusOK || !json.Valid(response.Body.Bytes()) {
		t.Fatalf("before opening: %d %s", response.Code, response.Body.String())
	}
	response := get("2020-01-02", "service-secret", session.Secret)
	var report struct {
		AsOf       string `json:"asOf"`
		Currencies []struct {
			Currency string `json:"currency"`
			Decimals int    `json:"decimals"`
			Expenses []struct {
				Classification  string `json:"classification"`
				RegisteredMinor string `json:"registeredMinor"`
				Sources         []struct {
					ID string `json:"id"`
				} `json:"sources"`
			} `json:"expenses"`
			Accounts struct {
				Sources []struct {
					Name   string `json:"name"`
					Amount string `json:"amount"`
				} `json:"sources"`
			} `json:"accounts"`
			Payables struct {
				Sources []struct {
					Name           string `json:"name"`
					DocumentNumber string `json:"documentNumber"`
				} `json:"sources"`
			} `json:"payables"`
		} `json:"currencies"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || report.AsOf != "2020-01-02" || len(report.Currencies) != 1 || report.Currencies[0].Currency != "USD" || len(report.Currencies[0].Accounts.Sources) != 1 || report.Currencies[0].Accounts.Sources[0].Amount != "USD 123.45" {
		t.Fatalf("position: %d %s %v", response.Code, response.Body.String(), err)
	}
	if report.Currencies[0].Accounts.Sources[0].Name != "Bank" || len(report.Currencies[0].Payables.Sources) != 1 || report.Currencies[0].Payables.Sources[0].Name != "Supplier" || report.Currencies[0].Payables.Sources[0].DocumentNumber != "INV-1" {
		t.Fatalf("position source names: %s", response.Body.String())
	}
	if report.Currencies[0].Decimals != 2 || len(report.Currencies[0].Expenses) != 1 || report.Currencies[0].Expenses[0].Classification != "fixed" || report.Currencies[0].Expenses[0].RegisteredMinor != "2500" || len(report.Currencies[0].Expenses[0].Sources) != 1 || report.Currencies[0].Expenses[0].Sources[0].ID != fmt.Sprint(bill.ID) {
		t.Fatalf("classified expense response: %d %s", response.Code, response.Body.String())
	}
	if response = get("2023-02-29", "service-secret", session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid date: %d %s", response.Code, response.Body.String())
	}
	if response = get("2020-01-02", "bad-secret", session.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("service denied: %d", response.Code)
	}
	if response = get("2020-01-02", "service-secret", "invalid"); response.Code != http.StatusUnauthorized {
		t.Fatalf("session denied: %d", response.Code)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	receivable, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "99.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "position-rest-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at) VALUES($1,$2,2,9000,'USD','2020-01-01','',false,'Legacy correction','position-rest-legacy',$3,'2021-01-01')`, owner.WorkspaceID, receivable.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	response = get("2020-01-02", "service-secret", session.Secret)
	if response.Code != http.StatusConflict || strings.Contains(response.Body.String(), "123.45") || strings.Contains(response.Body.String(), "99.00") {
		t.Fatalf("legacy must suppress amounts: %d %s", response.Code, response.Body.String())
	}
}
