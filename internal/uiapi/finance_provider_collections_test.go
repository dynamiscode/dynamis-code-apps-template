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
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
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
	refundPath := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/1/refunds", prefix, f.owner.WorkspaceID)
	request = httptest.NewRequest("GET", refundPath, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.plain})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member without refund read permission: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest("POST", refundPath, strings.NewReader(`{}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("X-CSRF-Token", f.readerCSRF)
	request.AddCookie(&http.Cookie{Name: "session", Value: f.reader})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member without refund permission: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest("POST", refundPath+"/validate-amount", strings.NewReader(`{"amount":"5.00"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("X-CSRF-Token", f.readerCSRF)
	request.AddCookie(&http.Cookie{Name: "session", Value: f.reader})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("member without refund validation permission: %d %s", response.Code, response.Body.String())
	}
}

func TestProviderCollectionAPIIsolationAndConflict(t *testing.T) {
	auth, db := testIdentity(t)
	testProviderCollectionAPIIsolationAndConflict(t, auth, db)
}

func TestProviderCollectionAPIIsolationAndConflictPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testProviderCollectionAPIIsolationAndConflict(t, auth, db)
}

func testProviderCollectionAPIIsolationAndConflict(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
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

	transitInput := `{"amount":"20.00","currency":"USD","collectedOn":"2021-01-01","provider":"manual","providerReference":"refund-api-source","reason":"Historical collection","operationKey":"refund-api-collection"}`
	transitCreated := send("POST", path, transitInput, session.Secret, session.CSRFSecret)
	var transit struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(transitCreated.Body.Bytes(), &transit); transitCreated.Code != http.StatusCreated || err != nil || transit.ID == "" {
		t.Fatalf("identify transit collection: %d %s %v", transitCreated.Code, transitCreated.Body.String(), err)
	}
	refundPath := root + "/provider-collections/" + transit.ID + "/refunds"
	validatePath := refundPath + "/validate-amount"
	for _, tc := range []struct {
		locale, amount string
		valid          bool
	}{
		{"en-IN", "1,23,456.78", true},
		{"de-DE", "1.234,56", true},
		{"ar-EG-u-nu-arab", "١٢٣٫٤٥", true},
		{"ar-EG", "١٢٣٫٤٥", false},
		{"de-DE", "5,001", false},
		{"de-DE", "0,00", false},
		{"de-DE", "-1,00", false},
	} {
		t.Run(tc.locale+"/"+tc.amount, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, `UPDATE workspaces SET locale = $1 WHERE id = $2`, tc.locale, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(map[string]string{"amount": tc.amount})
			if err != nil {
				t.Fatal(err)
			}
			r := send("POST", validatePath, string(body), session.Secret, session.CSRFSecret)
			var result struct {
				Valid *bool `json:"valid"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &result); r.Code != http.StatusOK || err != nil || result.Valid == nil || *result.Valid != tc.valid {
				t.Fatalf("validate amount: %d %s, decode error %v; want valid=%t", r.Code, r.Body.String(), err, tc.valid)
			}
		})
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET locale = 'en' WHERE id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if r := send("POST", validatePath, `{"amount":"5.00"}`, session.Secret, ""); r.Code != http.StatusForbidden {
		t.Fatalf("refund validation without CSRF: %d %s", r.Code, r.Body.String())
	}
	otherValidate := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/%s/refunds/validate-amount", prefix, other, transit.ID)
	if r := send("POST", otherValidate, `{"amount":"5.00"}`, session.Secret, session.CSRFSecret); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace refund validation: %d %s", r.Code, r.Body.String())
	}
	transitRefund := `{"amount":"5.00","currency":"USD","effectiveOn":"2021-01-02","reference":"transit-reversal","reason":"Historical refund","operationKey":"transit-refund"}`
	if r := send("GET", refundPath, "", "", ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("refund history without session: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", refundPath, transitRefund, session.Secret, ""); r.Code != http.StatusForbidden {
		t.Fatalf("refund without CSRF: %d %s", r.Code, r.Body.String())
	}
	otherRefund := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections/%s/refunds", prefix, other, transit.ID)
	if r := send("GET", otherRefund, "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace refund history: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", otherRefund, transitRefund, session.Secret, session.CSRFSecret); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace refund: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", refundPath, strings.Replace(transitRefund, "5.00", "5.001", 1), session.Secret, session.CSRFSecret); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid refund precision: %d %s", r.Code, r.Body.String())
	}
	firstRefund := send("POST", refundPath, transitRefund, session.Secret, session.CSRFSecret)
	var recorded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(firstRefund.Body.Bytes(), &recorded); firstRefund.Code != http.StatusCreated || err != nil || recorded.ID == "" {
		t.Fatalf("transit refund: %d %s %v", firstRefund.Code, firstRefund.Body.String(), err)
	}
	replayed := send("POST", refundPath, transitRefund, session.Secret, session.CSRFSecret)
	var replay struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(replayed.Body.Bytes(), &replay); replayed.Code != http.StatusCreated || err != nil || replay.ID != recorded.ID {
		t.Fatalf("refund replay: %d %s %v", replayed.Code, replayed.Body.String(), err)
	}
	if r := send("POST", refundPath, strings.Replace(transitRefund, "5.00", "6.00", 1), session.Secret, session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("changed replay: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", refundPath, strings.Replace(strings.Replace(transitRefund, "5.00", "20.00", 1), "transit-refund", "over-refund", 1), session.Secret, session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("over refund: %d %s", r.Code, r.Body.String())
	}
	history := send("GET", refundPath, "", session.Secret, "")
	var refundHistory struct {
		Remaining string                                       `json:"remaining"`
		Refunds   []struct{ ID, AccountID, MovementID string } `json:"refunds"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &refundHistory); history.Code != http.StatusOK || err != nil || len(refundHistory.Refunds) != 1 || refundHistory.Refunds[0].ID != recorded.ID || refundHistory.Refunds[0].AccountID != "" || refundHistory.Refunds[0].MovementID != "" || !strings.Contains(refundHistory.Remaining, "15") {
		t.Fatalf("transit refund history: %d %s %v", history.Code, history.Body.String(), err)
	}
	accountResponse := send("GET", accountPath, "", session.Secret, "")
	var accountDetail struct {
		Account struct {
			MovementVersion string `json:"movementVersion"`
		} `json:"account"`
	}
	if err := json.Unmarshal(accountResponse.Body.Bytes(), &accountDetail); accountResponse.Code != http.StatusOK || err != nil || accountDetail.Account.MovementVersion == "" {
		t.Fatalf("read refund account revision: %d %s %v", accountResponse.Code, accountResponse.Body.String(), err)
	}
	settledRefundPath := root + "/provider-collections/" + collection.ID + "/refunds"
	settledRefund := fmt.Sprintf(`{"amount":"7.00","currency":"USD","effectiveOn":"2021-01-04","reference":"settled-reversal","reason":"Historical refund","accountId":%q,"expectedRevision":%q,"operationKey":"settled-refund"}`, account.ID.String(), accountDetail.Account.MovementVersion)
	if r := send("POST", settledRefundPath, settledRefund, session.Secret, session.CSRFSecret); r.Code != http.StatusCreated {
		t.Fatalf("settled refund: %d %s", r.Code, r.Body.String())
	}
	settledHistory := send("GET", settledRefundPath, "", session.Secret, "")
	if err := json.Unmarshal(settledHistory.Body.Bytes(), &refundHistory); settledHistory.Code != http.StatusOK || err != nil || len(refundHistory.Refunds) != 1 || refundHistory.Refunds[0].AccountID != account.ID.String() || refundHistory.Refunds[0].MovementID == "" {
		t.Fatalf("settled refund history: %d %s %v", settledHistory.Code, settledHistory.Body.String(), err)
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
	var evidenceFileID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,detected_mime,size,status,created_at,updated_at) VALUES($1,$2,'provider-api-evidence','evidence.txt','text/plain',9,'ready','2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&evidenceFileID); err != nil {
		t.Fatal(err)
	}
	evidenceFileShort := platformid.EncodeKey(platformid.TypeFile, evidenceFileID)
	attestPath := fmt.Sprintf("%s/provider-collections/%d/attestation", root, legacyID)
	attestation := `{"amount":"10.00","currency":"USD","evidenceReference":"Statement","reason":"Reviewed","attested":true,"operationKey":"attest-api","fileId":"` + evidenceFileShort + `"}`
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
	evidenceList := root + "/provider-collections?id=" + fmt.Sprint(legacyID)
	var collectionView struct {
		Collections []struct {
			ID           string `json:"id"`
			Attestations []struct {
				EvidenceReference string `json:"evidenceReference"`
				EvidenceAvailable *bool  `json:"evidenceAvailable"`
				FileID            string `json:"fileId"`
				File              *struct {
					OriginalName string `json:"originalName"`
					DetectedMIME string `json:"detectedMime"`
					Size         int64  `json:"size"`
				} `json:"file"`
			} `json:"attestations"`
		} `json:"collections"`
	}
	evidenceResponse := send("GET", evidenceList, "", session.Secret, "")
	if evidenceResponse.Code != http.StatusOK {
		t.Fatalf("authorized evidence list: %d %s", evidenceResponse.Code, evidenceResponse.Body.String())
	}
	if err = json.Unmarshal(evidenceResponse.Body.Bytes(), &collectionView); err != nil || len(collectionView.Collections) != 1 || len(collectionView.Collections[0].Attestations) != 1 || collectionView.Collections[0].Attestations[0].EvidenceReference != "Statement" || collectionView.Collections[0].Attestations[0].EvidenceAvailable == nil || !*collectionView.Collections[0].Attestations[0].EvidenceAvailable || collectionView.Collections[0].Attestations[0].FileID != evidenceFileShort || collectionView.Collections[0].Attestations[0].File == nil || collectionView.Collections[0].Attestations[0].File.OriginalName != "evidence.txt" || collectionView.Collections[0].Attestations[0].File.DetectedMIME != "text/plain" || collectionView.Collections[0].Attestations[0].File.Size != 9 {
		t.Fatalf("authorized evidence metadata: %d %s %v", evidenceResponse.Code, evidenceResponse.Body.String(), err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, evidenceFileID); err != nil {
		t.Fatal(err)
	}
	unavailableResponse := send("GET", evidenceList, "", session.Secret, "")
	if unavailableResponse.Code != http.StatusOK {
		t.Fatalf("unavailable evidence list: %d %s", unavailableResponse.Code, unavailableResponse.Body.String())
	}
	body := unavailableResponse.Body.String()
	if !strings.Contains(body, `"evidenceAvailable":false`) || strings.Contains(body, evidenceFileShort) || strings.Contains(body, "evidence.txt") {
		t.Fatalf("unavailable evidence leaked metadata: %s", body)
	}
	otherEvidence := fmt.Sprintf("%s/workspaces/%d/finance/provider-collections?id=%d", prefix, other, legacyID)
	if r := send("GET", otherEvidence, "", session.Secret, ""); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace evidence list: %d %s", r.Code, r.Body.String())
	}
}
