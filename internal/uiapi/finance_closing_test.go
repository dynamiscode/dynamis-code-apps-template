package uiapi

import (
	"context"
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
)

func TestFinanceClosingREST(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "closing-rest@example.com", Password: "long-enough-password", WorkspaceName: "Closing"}, identity.AuditContext{})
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
	account, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "123.45", Locale: "en", OpeningOn: "2020-01-02", OpeningReference: "Statement", OperationKey: "closing-rest-account"})
	if err != nil {
		t.Fatal(err)
	}
	safe, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Safe", Currency: "USD", OpeningAmount: "7.89", Locale: "en", OpeningOn: "2020-01-02", OpeningReference: "Statement", OperationKey: "closing-rest-safe"})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Archived", Currency: "USD", OpeningAmount: "1.00", Locale: "en", OpeningOn: "2020-01-02", OpeningReference: "Statement", OperationKey: "closing-rest-archived"})
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Update(ctx, actor, owner.WorkspaceID, archived.ID, archived.Revision, archived.Name, true, "closing-rest-archive"); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithFinancePosition(service))
	path := fmt.Sprintf("%s/workspaces/%d/finance/closing", prefix, owner.WorkspaceID)
	get := func(values url.Values, credential, secret string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path+"?"+values.Encode(), nil)
		req.Header.Set("Authorization", "Bearer "+credential)
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	query := url.Values{"accountId": {account.ID.String()}, "period": {"day"}, "end": {"2020-01-03"}}
	response := get(query, "service-secret", session.Secret)
	var report struct {
		Start   string `json:"start"`
		End     string `json:"end"`
		Opening struct {
			Amount string `json:"amountMinor"`
		} `json:"opening"`
		Closing struct {
			Amount string `json:"amountMinor"`
		} `json:"closing"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); response.Code != http.StatusOK || err != nil || report.Start != "2020-01-03" || report.End != "2020-01-03" || report.Opening.Amount != "12345" || report.Closing.Amount != "12345" {
		t.Fatalf("closing: %d %s (%v)", response.Code, response.Body.String(), err)
	}
	var client, receivable, settlement int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO finance_receivables(workspace_id,client_id,amount_minor,currency,issue_on,created_by,created_at) VALUES($1,$2,1000,'USD','2020-01-02',$3,'2020') RETURNING id`, owner.WorkspaceID, client, owner.UserID).Scan(&receivable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO finance_provider_settlements(workspace_id,account_id,gross_minor,fee_minor,adjustment_minor,adjustment_reason,net_minor,currency,settled_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,0,0,'',1000,'USD','2020-01-03','Synthetic','Historical','closing-held-deposit','hash',$3,'2020') RETURNING id`, owner.WorkspaceID, account.ID, owner.UserID).Scan(&settlement); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,settlement_id,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2020-01-02','stripe','acct_test','test','payment_intent','pi_closing','Historical',$3,'closing-held-collection','hash',$4,'2020')`, owner.WorkspaceID, receivable, settlement, owner.UserID); err != nil {
		t.Fatal(err)
	}
	response = get(query, "service-secret", session.Secret)
	if response.Code != http.StatusConflict || strings.Contains(response.Body.String(), "12345") || strings.Contains(response.Body.String(), "amountMinor") {
		t.Fatalf("held closing disclosed totals: %d %s", response.Code, response.Body.String())
	}
	response = get(url.Values{"choices": {"1"}}, "service-secret", session.Secret)
	var choices struct {
		Accounts []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"accounts"`
		HasNext bool `json:"hasNext"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &choices); response.Code != http.StatusOK || err != nil || len(choices.Accounts) != 2 || choices.Accounts[0].ID != account.ID.String() || choices.Accounts[1].ID != safe.ID.String() || choices.HasNext || strings.Contains(response.Body.String(), "amount") || strings.Contains(response.Body.String(), "balance") {
		t.Fatalf("choices with held account: %d %s (%v)", response.Code, response.Body.String(), err)
	}
	response = get(url.Values{"choices": {"1"}, "archived": {"1"}}, "service-secret", session.Secret)
	if err := json.Unmarshal(response.Body.Bytes(), &choices); response.Code != http.StatusOK || err != nil || len(choices.Accounts) != 1 || choices.Accounts[0].ID != archived.ID.String() {
		t.Fatalf("archived choices: %d %s (%v)", response.Code, response.Body.String(), err)
	}
	response = get(url.Values{"choices": {"1"}, "page": {"2"}}, "service-secret", session.Secret)
	if err := json.Unmarshal(response.Body.Bytes(), &choices); response.Code != http.StatusOK || err != nil || len(choices.Accounts) != 0 || choices.HasNext {
		t.Fatalf("choices page two: %d %s (%v)", response.Code, response.Body.String(), err)
	}
	response = get(url.Values{"accountId": {safe.ID.String()}, "period": {"day"}, "end": {"2020-01-03"}}, "service-secret", session.Secret)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"amountMinor":"789"`) || !strings.Contains(response.Body.String(), `"status":"unresolved"`) {
		t.Fatalf("safe closing with held obligations: %d %s", response.Code, response.Body.String())
	}
	if response = get(url.Values{"choices": {"1"}, "page": {"0"}}, "service-secret", session.Secret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid choices page: %d %s", response.Code, response.Body.String())
	}
	if response = get(url.Values{"choices": {"1"}}, "bad-secret", session.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("choices service denied: %d", response.Code)
	}
	if response = get(url.Values{"choices": {"1"}}, "service-secret", "invalid"); response.Code != http.StatusUnauthorized {
		t.Fatalf("choices session denied: %d", response.Code)
	}
	query.Set("period", "custom")
	query.Set("start", "2020-01-04")
	response = get(query, "service-secret", session.Secret)
	if response.Code != http.StatusUnprocessableEntity || strings.Contains(response.Body.String(), "12345") {
		t.Fatalf("invalid range must not expose balances: %d %s", response.Code, response.Body.String())
	}
	if response = get(query, "bad-secret", session.Secret); response.Code != http.StatusUnauthorized {
		t.Fatalf("service denied: %d", response.Code)
	}
	if response = get(query, "service-secret", "invalid"); response.Code != http.StatusUnauthorized {
		t.Fatalf("session denied: %d", response.Code)
	}
}
