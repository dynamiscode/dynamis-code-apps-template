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

func TestPayableRESTExactMoneyAndCSRF(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "payables-rest@example.com", Password: "long-enough-password", WorkspaceName: "Payables"}, identity.AuditContext{})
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
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithPayables(service))
	path := fmt.Sprintf("%s/workspaces/%d/finance/payables", prefix, owner.WorkspaceID)
	send := func(method, path, body, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("X-CSRF-Token", csrf)
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	body := fmt.Sprintf(`{"supplierId":%q,"categoryId":%q,"amount":"90071992547409.93","currency":"USD","effectiveOn":"2021-01-01","dueOn":"2021-01-31","reason":"Historical bill","operationKey":"bill"}`, supplier.ID.String(), category.ID.String())
	if response := send("POST", path, body, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", response.Code)
	}
	response := send("POST", path, body, session.CSRFSecret)
	if response.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", response.Code, response.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("create response: %s %v", response.Body.String(), err)
	}
	response = send("GET", path+"/"+created.ID, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", response.Code, response.Body.String())
	}
	var detail struct {
		Payable struct {
			OutstandingMinor string `json:"outstandingMinor"`
		} `json:"payable"`
		Revisions []struct {
			AmountMinor string `json:"amountMinor"`
		} `json:"revisions"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &detail); err != nil || detail.Payable.OutstandingMinor != "9007199254740993" || len(detail.Revisions) != 1 || detail.Revisions[0].AmountMinor != "9007199254740993" {
		t.Fatalf("exact response: %s %v", response.Body.String(), err)
	}
	account, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	payment := fmt.Sprintf(`{"accountId":%q,"categoryId":%q,"amount":"10.00","currency":"USD","effectiveOn":"2021-02-01","reason":"Historical payment","methodId":"cash","operationKey":"payment","expectedOutstandingMinor":"9007199254740993","expectedAccountBalanceMinor":"10000","expectedAccountRevision":"1"}`, account.ID.String(), category.ID.String())
	response = send("POST", path+"/"+created.ID+"/payments", payment, session.CSRFSecret)
	if response.Code != http.StatusCreated {
		t.Fatalf("payment: %d %s", response.Code, response.Body.String())
	}
	response = send("GET", path+"/"+created.ID, "", "")
	if err = json.Unmarshal(response.Body.Bytes(), &detail); response.Code != http.StatusOK || err != nil || detail.Payable.OutstandingMinor != "9007199254739993" {
		t.Fatalf("payment exact remainder: %d %s %v", response.Code, response.Body.String(), err)
	}
	credit := `{"reference":"CN-1","amount":"1.00","currency":"USD","effectiveOn":"2021-02-02","reason":"Historical credit","operationKey":"credit","expectedOutstandingMinor":"9007199254739993","revision":2,"attested":true}`
	creditPath := path + "/" + created.ID + "/credits"
	if response = send("POST", creditPath, credit, ""); response.Code != http.StatusForbidden {
		t.Fatalf("credit missing CSRF: %d", response.Code)
	}
	if response = send("POST", creditPath, strings.Replace(credit, `"attested":true`, `"attested":false`, 1), session.CSRFSecret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("credit without attestation: %d %s", response.Code, response.Body.String())
	}
	if response = send("POST", creditPath, credit, session.CSRFSecret); response.Code != http.StatusCreated {
		t.Fatalf("credit: %d %s", response.Code, response.Body.String())
	}
	if response = send("POST", creditPath, credit, session.CSRFSecret); response.Code != http.StatusCreated {
		t.Fatalf("credit replay: %d %s", response.Code, response.Body.String())
	}
	response = send("GET", path+"/"+created.ID, "", "")
	if err = json.Unmarshal(response.Body.Bytes(), &detail); response.Code != http.StatusOK || err != nil || detail.Payable.OutstandingMinor != "9007199254739893" {
		t.Fatalf("credit exact remainder: %d %s %v", response.Code, response.Body.String(), err)
	}
	if response = send("POST", creditPath, strings.Replace(credit, `"operationKey":"credit"`, `"operationKey":"stale"`, 1), session.CSRFSecret); response.Code != http.StatusConflict {
		t.Fatalf("stale credit: %d %s", response.Code, response.Body.String())
	}
	invalid := strings.Replace(strings.Replace(body, "90071992547409.93", "12.345", 1), "\"bill\"", "\"invalid\"", 1)
	response = send("POST", path, invalid, session.CSRFSecret)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("precision: %d %s", response.Code, response.Body.String())
	}
}
