package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestReceiptHoldAPISQLite(t *testing.T) {
	auth, db := testIdentity(t)
	testReceiptHoldAPI(t, auth, db)
}

func TestReceiptHoldAPIPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testReceiptHoldAPI(t, auth, db)
}

func testReceiptHoldAPI(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receipt-hold@example.com", Password: "long-enough-password", WorkspaceName: "Receipts"}, identity.AuditContext{})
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
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES ($1,'receipt-no-finance',1,'receipt-no-finance','[]','[{"Permission":"clients:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users (email,created_at) VALUES ('receipt-member@example.com','2026-01-01T00:00:00Z') RETURNING id`).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	memberActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.AddMember(ctx, memberActor, memberID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("receipt-no-finance")); err != nil {
		t.Fatal(err)
	}
	member, err := auth.CreateSession(ctx, memberID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	account, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "hold-account"})
	if err != nil {
		t.Fatal(err)
	}
	createReceivable := func(key string) finance.Receivable {
		t.Helper()
		r, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	held := createReceivable("held-receivable")
	normal := createReceivable("normal-receivable")
	receipt, err := service.RecordReceipt(ctx, actor, owner.WorkspaceID, finance.ReceiptInput{ReceivableID: held.ID, AccountID: account.ID, Amount: "40.00", Locale: "en", EffectiveOn: "2021-01-01", PaymentMethod: "cash", Reference: "historical payment", Reason: "Historical receipt", OperationKey: "historical-receipt", ExpectedOutstandingMinor: "10000", ExpectedBalanceMinor: "10000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_legacy_receipt','Historical','legacy-receipt-collection','hash',$3,'2021')`, owner.WorkspaceID, held.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}

	handler := New(auth, "service-secret", "https://app.example", WithReceivables(service), WithFinanceAccounts(service))
	path := func(id finance.ReceivableID) string {
		return fmt.Sprintf("%s/workspaces/%d/finance/receivables/%s/receipts", prefix, owner.WorkspaceID, id.String())
	}
	get := func(target, secret string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Authorization", "Bearer service-secret")
		if secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		return result
	}
	financialState := func() [10]int64 {
		t.Helper()
		var state [10]int64
		for i, table := range []string{"finance_receipt_allocations", "finance_account_movements", "finance_direct_movements", "transactions_entries", "finance_provider_collections"} {
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&state[i]); err != nil {
				t.Fatal(err)
			}
		}
		for i, table := range []string{"finance_receipt_allocations", "finance_account_movements", "finance_provider_collections"} {
			if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM `+table+` WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&state[i+5]); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entry_corrections WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&state[8]); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entry_links WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&state[9]); err != nil {
			t.Fatal(err)
		}
		return state
	}
	before := financialState()

	response := get(path(held.ID)+"?asOf=2022-01-01", session.Secret)
	if response.Code != http.StatusOK {
		t.Fatalf("held context: %d %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	for key, want := range map[string]any{"reconciliationRequired": true, "outstanding": nil, "outstandingMinor": nil, "canRecord": false, "canCorrect": false} {
		if got, ok := body[key]; !ok || got != want {
			t.Errorf("held context %s = %v (present %v), want %v", key, got, ok, want)
		}
	}
	for _, query := range []url.Values{
		{"asOf": {"2022-01-01"}, "preview": {"record"}, "amount": {"10.00"}, "effectiveOn": {"2021-02-01"}},
		{"asOf": {"2022-01-01"}, "preview": {"correct"}, "receiptId": {fmt.Sprint(receipt.ID)}, "accountId": {account.ID.String()}, "effectiveOn": {"2021-02-01"}},
	} {
		response = get(path(held.ID)+"?"+query.Encode(), session.Secret)
		if response.Code != http.StatusConflict {
			t.Errorf("held %s preview: %d %s", query.Get("preview"), response.Code, response.Body.String())
		}
	}
	for _, target := range []string{path(held.ID), path(held.ID) + "?preview=record&amount=10.00&effectiveOn=2021-02-01"} {
		if response = get(target, member.Secret); response.Code != http.StatusForbidden {
			t.Errorf("unauthorized member: %d %s", response.Code, response.Body.String())
		}
		if response = get(target, ""); response.Code != http.StatusUnauthorized {
			t.Errorf("missing session: %d %s", response.Code, response.Body.String())
		}
	}
	response = get(path(normal.ID)+"?asOf=2022-01-01", session.Secret)
	if response.Code != http.StatusOK {
		t.Fatalf("normal context: %d %s", response.Code, response.Body.String())
	}
	body = decodeJSON(t, response)
	if body["reconciliationRequired"] != false || body["outstandingMinor"] != "10000" || body["outstanding"] == nil || body["outstanding"] == "" || body["canRecord"] != true || body["canCorrect"] != true {
		t.Errorf("normal context: %s", response.Body.String())
	}
	response = get(path(normal.ID)+"?asOf=2022-01-01&preview=record&amount=10.00&effectiveOn=2021-02-01", session.Secret)
	if response.Code != http.StatusOK || decodeJSON(t, response)["resultingOutstanding"] == nil {
		t.Errorf("normal preview: %d %s", response.Code, response.Body.String())
	}
	if after := financialState(); after != before {
		t.Errorf("receipt context or preview changed financial state: before %v, after %v", before, after)
	}
}
