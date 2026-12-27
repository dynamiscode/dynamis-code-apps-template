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
)

func TestDebtRESTExactRepayment(t *testing.T) {
	auth, db := testIdentity(t)
	testDebtRESTExactRepayment(t, auth, db)
}

func TestDebtRESTExactRepaymentPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testDebtRESTExactRepayment(t, auth, db)
}

func testDebtRESTExactRepayment(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "debt-rest@example.com", Password: "long-enough-password", WorkspaceName: "Debt"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := finance.NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "90071992547409.93", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, finance.PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "90071992547409.93", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Statement", Reason: "Recorded from statement", OperationKey: "movement", ExpectedBalanceMinor: "9007199254740993", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithDebts(s), WithFinanceAccounts(s))
	path := fmt.Sprintf("%s/workspaces/%d/finance/debts", prefix, owner.WorkspaceID)
	send := func(method, path, body, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer service-secret")
		r.Header.Set("Origin", "https://app.example")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	body := `{"counterparty":"Lender","direction":"owe","principal":"90071992547409.93","currency":"USD","startOn":"2024-01-01","reason":"Opening balance","operationKey":"opening"}`
	if r := send("POST", path, body, ""); r.Code != http.StatusForbidden {
		t.Fatalf("CSRF: %d", r.Code)
	}
	created := send("POST", path, body, session.CSRFSecret)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var result struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.ID == 0 {
		t.Fatalf("create response: %s %v", created.Body.String(), err)
	}
	detail := fmt.Sprintf("%s/%d", path, result.ID)
	r := send("GET", detail, "", "")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"outstandingMinor":"9007199254740993"`) {
		t.Fatalf("detail: %d %s", r.Code, r.Body.String())
	}
	installment := send("POST", detail+"/installments", `{"dueOn":"2024-02-01","principal":"10.00","revision":1,"operationKey":"installment"}`, session.CSRFSecret)
	if installment.Code != http.StatusOK {
		t.Fatalf("installment: %d %s", installment.Code, installment.Body.String())
	}
	var scheduled struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(installment.Body.Bytes(), &scheduled); err != nil || scheduled.ID == 0 {
		t.Fatalf("installment response: %s %v", installment.Body.String(), err)
	}
	r = send("GET", detail, "", "")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"principalMinor":"1000"`) || !strings.Contains(r.Body.String(), `"paidMinor":"0"`) {
		t.Fatalf("scheduled: %d %s", r.Code, r.Body.String())
	}
	payment := fmt.Sprintf(`{"movementId":%q,"amount":"90071992547409.93","revision":2,"operationKey":"payment","allocations":[{"installmentId":%d,"amount":"5.00"}]}`, movement.String(), scheduled.ID)
	review := send("POST", detail+"/review", payment, session.CSRFSecret)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), "90,071,992,547,409.93") {
		t.Fatalf("review: %d %s", review.Code, review.Body.String())
	}
	for range 2 {
		r = send("POST", detail+"/repayments", payment, session.CSRFSecret)
		if r.Code != http.StatusOK {
			t.Fatalf("payment retry: %d %s", r.Code, r.Body.String())
		}
	}
	r = send("GET", detail, "", "")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"outstandingMinor":"0"`) || !strings.Contains(r.Body.String(), `"paidMinor":"500"`) || !strings.Contains(r.Body.String(), "90,071,992,547,409.93") {
		t.Fatalf("settled: %d %s", r.Code, r.Body.String())
	}
	for _, target := range []string{detail, path + "?movements=1"} {
		r = send("GET", target, "", "")
		if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"movements":[]`) {
			t.Fatalf("fully used principal offered again: %d %s", r.Code, r.Body.String())
		}
	}
}
