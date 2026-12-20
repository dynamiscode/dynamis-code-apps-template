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
)

func TestProviderCollectionAPIDeniesUnauthorizedMember(t *testing.T) {
	f := newClientDetailFixture(t)
	handler := New(f.auth, "service-secret", "https://app.example", WithReceivables(finance.NewService(f.db, f.auth)))
	path := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections", prefix, f.owner.WorkspaceID)
	request := httptest.NewRequest("GET", path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.plain})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member without finance permission: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest("POST", fmt.Sprintf("%s/workspaces/%d/finance/provider-settlements", prefix, f.owner.WorkspaceID), strings.NewReader(`{}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("X-CSRF-Token", f.readerCSRF)
	request.AddCookie(&http.Cookie{Name: "session", Value: f.reader})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member without settlement permission: %d %s", response.Code, response.Body.String())
	}
}

func TestProviderCollectionAPIIsolationAndConflict(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "provider-api@example.com", Password: "long-enough-password", WorkspaceName: "Collections"}, identity.AuditContext{})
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
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other collections"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Collection client',1,'2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	receivable, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "provider-api-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	account, err := service.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "provider-api-account"})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithReceivables(service), WithFinanceAccounts(service), WithStripe(finance.NewStripeService(db, auth, nil)))
	send := func(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("X-CSRF-Token", csrf)
		if secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	root := fmt.Sprintf("%s/workspaces/%d/finance", prefix, owner.WorkspaceID)
	path := root + "/receivables/" + receivable.ID.String() + "/provider-collections"
	input := `{"amount":"40.00","currency":"USD","collectedOn":"2021-01-01","provider":"manual","providerReference":"provider-api-source","reason":"Historical collection","operationKey":"provider-api-collection"}`
	if r := send("POST", path, input, session.Secret, ""); r.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d %s", r.Code, r.Body.String())
	}
	if r := send("GET", path, "", "", ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("missing session: %d %s", r.Code, r.Body.String())
	}
	otherPath := fmt.Sprintf("%s/workspaces/%d/finance/receivables/%s/provider-collections", prefix, other, receivable.ID.String())
	if r := send("GET", otherPath, "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace read: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", otherPath, input, session.Secret, session.CSRFSecret); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace identify: %d %s", r.Code, r.Body.String())
	}
	if r := send("GET", root+"/provider-collections?after=invalid", "", session.Secret, ""); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid cursor: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", path, strings.Replace(input, "40.00", "40.001", 1), session.Secret, session.CSRFSecret); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid precision: %d %s", r.Code, r.Body.String())
	}
	created := send("POST", path, input, session.Secret, session.CSRFSecret)
	var collection struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &collection); created.Code != http.StatusCreated || err != nil || collection.ID == "" {
		t.Fatalf("identify: %d %s %v", created.Code, created.Body.String(), err)
	}
	if r := send("GET", root+"/provider-collections?id="+collection.ID, "", session.Secret, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "provider-api-source") {
		t.Fatalf("selected collection: %d %s", r.Code, r.Body.String())
	}
	reviewPath := root + "/provider-collections/" + collection.ID + "/review"
	if r := send("GET", reviewPath, "", session.Secret, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"status":"not-applicable"`) {
		t.Fatalf("manual collection review: %d %s", r.Code, r.Body.String())
	}
	otherReview := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/%s/review", prefix, other, collection.ID)
	if r := send("GET", otherReview, "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace provider review: %d %s", r.Code, r.Body.String())
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_test','test','evt_api','payment_intent.succeeded','payment_intent','pi_api','2021','2021',1000,'usd','succeeded')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_test','test','payment_intent','pi_api',1000,'usd','succeeded','reviewed','evt_api','evt_api','2021','2021')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	stripeInput := `{"amount":"10.00","currency":"USD","collectedOn":"2021-01-01","provider":"stripe","providerAccount":"acct_test","providerEnvironment":"test","providerObjectType":"payment_intent","providerReference":"pi_api","reason":"Historical collection","operationKey":"provider-api-stripe"}`
	stripeCreated := send("POST", path, stripeInput, session.Secret, session.CSRFSecret)
	var stripeCollection struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(stripeCreated.Body.Bytes(), &stripeCollection); stripeCreated.Code != http.StatusCreated || err != nil || stripeCollection.ID == "" {
		t.Fatalf("identify Stripe: %d %s %v", stripeCreated.Code, stripeCreated.Body.String(), err)
	}
	if r := send("GET", root+"/provider-collections/"+stripeCollection.ID+"/review", "", session.Secret, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"providerStatus":"succeeded"`) || !strings.Contains(r.Body.String(), `"reconciliationStatus":"reviewed"`) {
		t.Fatalf("linked Stripe review: %d %s", r.Code, r.Body.String())
	}
	if r := send("GET", fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/%s/review", prefix, other, stripeCollection.ID), "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace Stripe review: %d %s", r.Code, r.Body.String())
	}
	settlementPath := root + "/provider-settlements"
	settlement := fmt.Sprintf(`{"accountId":%q,"collectionIds":[%q],"settledOn":"2021-01-03","amount":"40.00","currency":"USD","reference":"deposit","reason":"Historical deposit","expectedRevision":%q,"operationKey":"provider-api-settlement"}`, account.ID.String(), collection.ID, fmt.Sprint(account.Revision))
	if r := send("POST", settlementPath, strings.Replace(settlement, `"expectedRevision":"`, `"expectedRevision":"bad`, 1), session.Secret, session.CSRFSecret); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("malformed revision: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", settlementPath+"/preview", strings.Replace(settlement, `"amount":"40.00"`, `"amount":"39.99"`, 1), session.Secret, session.CSRFSecret); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unreconciled preview: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", settlementPath+"/preview", settlement, session.Secret, session.CSRFSecret); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"gross"`) || !strings.Contains(r.Body.String(), `"net"`) {
		t.Fatalf("settlement preview: %d %s", r.Code, r.Body.String())
	}
	deposited := send("POST", settlementPath, settlement, session.Secret, session.CSRFSecret)
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(deposited.Body.Bytes(), &result); deposited.Code != http.StatusCreated || err != nil || result.ID == "" {
		t.Fatalf("settle: %d %s %v", deposited.Code, deposited.Body.String(), err)
	}
	if r := send("GET", settlementPath+"/"+result.ID, "", session.Secret, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "provider-api-source") {
		t.Fatalf("settlement detail: %d %s", r.Code, r.Body.String())
	}
	accountPath := root + "/accounts/" + account.ID.String()
	if r := send("GET", accountPath, "", session.Secret, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"settlementId":"`+result.ID+`"`) {
		t.Fatalf("account movement settlement link: %d %s", r.Code, r.Body.String())
	}
	duplicate := strings.Replace(settlement, "provider-api-settlement", "provider-api-second-deposit", 1)
	if r := send("POST", settlementPath, duplicate, session.Secret, session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("double settlement: %d %s", r.Code, r.Body.String())
	}
	otherSettlement := fmt.Sprintf("%s/workspaces/%d/finance/provider-settlements/%s", prefix, other, result.ID)
	if r := send("GET", otherSettlement, "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace settlement: %d %s", r.Code, r.Body.String())
	}

	legacyReceivable, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "legacy-api-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	var legacyID int64
	err = db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_legacy_api','Historical','legacy-api','hash',$3,'2021') RETURNING id`, owner.WorkspaceID, legacyReceivable.ID, owner.UserID).Scan(&legacyID)
	if err != nil {
		t.Fatal(err)
	}
	attestPath := fmt.Sprintf("%s/provider-collections/%d/attestation", root, legacyID)
	attestation := `{"amount":"10.00","currency":"USD","evidenceReference":"Statement","reason":"Reviewed","attested":true,"operationKey":"attest-api"}`
	if r := send("POST", attestPath, attestation, session.Secret, ""); r.Code != http.StatusForbidden {
		t.Fatalf("attestation without CSRF: %d %s", r.Code, r.Body.String())
	}
	otherAttest := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/%d/attestation", prefix, other, legacyID)
	if r := send("POST", otherAttest, attestation, session.Secret, session.CSRFSecret); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace attestation: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", attestPath, strings.Replace(attestation, "10.00", "9.99", 1), session.Secret, session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("mismatched attestation: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", attestPath, attestation, session.Secret, session.CSRFSecret); r.Code != http.StatusOK {
		t.Fatalf("matching attestation: %d %s", r.Code, r.Body.String())
	}
}
