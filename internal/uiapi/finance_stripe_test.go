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
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeRelatedReviewRESTScopeSQLite(t *testing.T) {
	auth, db := testIdentity(t)
	testStripeRelatedReviewRESTScope(t, auth, db)
}

func TestStripeRelatedReviewRESTScopePostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testStripeRelatedReviewRESTScope(t, auth, db)
}

func testStripeRelatedReviewRESTScope(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-review-rest@example.com", Password: "long-enough-password", WorkspaceName: "Stripe scope"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('stripe-rest-member@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "stripe rest scoped", Grants: []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:update"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"}, {Permission: "members:read"}, {Permission: "transactions:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}}}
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
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Hidden client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	receivable, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "stripe-rest-scope-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	var collectionID int64
	err = db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_rest_scope','test','payment_intent','pi_rest_scope','Historical','rest-scope','rest-scope',$3,'2021') RETURNING id`, owner.WorkspaceID, receivable.ID, owner.UserID).Scan(&collectionID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []struct{ id, kind, object, pi string }{
		{"evt_rest_scope_pi", "payment_intent", "pi_rest_scope", ""},
		{"evt_rest_scope_refund", "refund", "re_rest_scope", "pi_rest_scope"},
	} {
		_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status,review_payment_intent_id) VALUES($1,'acct_rest_scope','test',$2,$3,$4,$5,'2021','2021',54321,'usd','succeeded',$6)`, owner.WorkspaceID, event.id, event.kind+".created", event.kind, event.object, event.pi)
		if err != nil {
			t.Fatal(err)
		}
	}
	var reviewID int64
	for _, review := range []struct{ kind, object, pi, event, status string }{
		{"payment_intent", "pi_rest_scope", "", "evt_rest_scope_pi", "matched"},
		{"refund", "re_rest_scope", "pi_rest_scope", "evt_rest_scope_refund", "unknown"},
	} {
		err = db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,payment_intent_id,provider_status,reconciliation_status,original_event_id,latest_event_id,review_note,created_at,updated_at) VALUES($1,'acct_rest_scope','test',$2,$3,54321,'usd',$4,'succeeded',$5,$6,$6,'secret related note','2021','2021') RETURNING id`, owner.WorkspaceID, review.kind, review.object, review.pi, review.status, review.event).Scan(&reviewID)
		if err != nil {
			t.Fatal(err)
		}
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	handler := New(auth, "service-secret", "https://app.example", WithReceivables(service), WithStripe(finance.NewStripeService(db, auth, &keys)))
	request := func(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_rest_scope','test','evt_unsafe_rest','refund.future','refund','re_unsafe_rest','2021','2021')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_rest_scope','test','event','evt_unsafe_rest','evt_unsafe_rest','evt_unsafe_rest','2021','2021')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	root := fmt.Sprintf("/workspaces/%d", owner.WorkspaceID)
	assertHidden := func(rec *httptest.ResponseRecorder, status int) {
		t.Helper()
		if rec.Code != status || strings.Contains(rec.Body.String(), "54321") || strings.Contains(rec.Body.String(), "secret related note") || strings.Contains(rec.Body.String(), "re_rest_scope") {
			t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
		}
	}
	memberList := request(http.MethodGet, root+"/stripe", "", memberSession.Secret, "")
	assertHidden(memberList, http.StatusOK)
	var memberState struct {
		UnresolvedProviderRecords bool `json:"unresolvedProviderRecords"`
	}
	if err = json.Unmarshal(memberList.Body.Bytes(), &memberState); err != nil || memberState.UnresolvedProviderRecords || strings.Contains(memberList.Body.String(), "evt_unsafe_rest") {
		t.Fatalf("member received unresolved indicator or details: %s %v", memberList.Body.String(), err)
	}
	detail := fmt.Sprintf("/finance/provider-collections/%d/review", collectionID)
	assertHidden(request(http.MethodGet, root+detail, "", memberSession.Secret, ""), http.StatusNotFound)
	reconcile := fmt.Sprintf("/stripe/reviews/%d/reconcile", reviewID)
	assertHidden(request(http.MethodPost, root+reconcile, `{"status":"reviewed","note":"denied"}`, memberSession.Secret, memberSession.CSRFSecret), http.StatusNotFound)
	ownerList := request(http.MethodGet, root+"/stripe", "", ownerSession.Secret, "")
	if ownerList.Code != http.StatusOK || !strings.Contains(ownerList.Body.String(), "secret related note") || !strings.Contains(ownerList.Body.String(), "54321") {
		t.Fatalf("owner queue: %d %s", ownerList.Code, ownerList.Body.String())
	}
	var ownerState struct {
		UnresolvedProviderRecords bool `json:"unresolvedProviderRecords"`
	}
	if err = json.Unmarshal(ownerList.Body.Bytes(), &ownerState); err != nil || !ownerState.UnresolvedProviderRecords || strings.Contains(ownerList.Body.String(), "evt_unsafe_rest") {
		t.Fatalf("owner unresolved indicator leaked details or was missing: %s %v", ownerList.Body.String(), err)
	}
	other, err := auth.CreateWorkspace(ctx, admin, identity.WorkspaceCreateInput{Name: "Other Stripe REST"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherRoot := fmt.Sprintf("/workspaces/%d", other)
	evidenceBody := `{"accountId":"acct_rest_scope","environment":"test","objectType":"refund","objectId":"re_rest_scope","eventId":"evt_rest_scope_refund","paymentIntentId":"pi_rest_scope","evidenceReference":"external evidence","reason":"Reviewed","operationKey":"rest-evidence","attested":true}`
	memberDenied := request(http.MethodPost, root+"/stripe/review-evidence", evidenceBody, memberSession.Secret, memberSession.CSRFSecret)
	wrongAccount := strings.Replace(evidenceBody, `"acct_rest_scope"`, `"acct_wrong"`, 1)
	wrongDenied := request(http.MethodPost, root+"/stripe/review-evidence", wrongAccount, ownerSession.Secret, ownerSession.CSRFSecret)
	crossDenied := request(http.MethodPost, otherRoot+"/stripe/review-evidence", evidenceBody, ownerSession.Secret, ownerSession.CSRFSecret)
	for _, denied := range []*httptest.ResponseRecorder{memberDenied, wrongDenied, crossDenied} {
		if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "The evidence could not be accepted.") || strings.Contains(denied.Body.String(), "re_rest_scope") {
			t.Fatalf("evidence denial disclosed details: %d %s", denied.Code, denied.Body.String())
		}
	}
	if got := request(http.MethodPost, root+"/stripe/review-evidence", evidenceBody, ownerSession.Secret, ownerSession.CSRFSecret); got.Code != http.StatusOK {
		t.Fatalf("authorized evidence: %d %s", got.Code, got.Body.String())
	}
	assertHidden(request(http.MethodGet, otherRoot+"/stripe", "", ownerSession.Secret, ""), http.StatusOK)
	assertHidden(request(http.MethodGet, otherRoot+detail, "", ownerSession.Secret, ""), http.StatusNotFound)
	assertHidden(request(http.MethodPost, otherRoot+reconcile, `{"status":"reviewed","note":"foreign"}`, ownerSession.Secret, ownerSession.CSRFSecret), http.StatusNotFound)
}

func TestStripeSettingsRESTAuthorizationAndValidation(t *testing.T) {
	auth, db := testIdentity(t)
	testStripeSettingsRESTAuthorizationAndValidation(t, auth, db)
}

func TestStripeSettingsRESTAuthorizationAndValidationPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testStripeSettingsRESTAuthorizationAndValidation(t, auth, db)
}

func testStripeSettingsRESTAuthorizationAndValidation(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-rest@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	handler := New(auth, "service-secret", "https://app.example", WithStripe(finance.NewStripeService(db, auth, &keys)))
	request := func(method, path, body, cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	path := fmt.Sprintf("/workspaces/%d/stripe", owner.WorkspaceID)
	if got := request(http.MethodGet, path, "", "", ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", got.Code)
	}
	got := request(http.MethodGet, path, "", session.Secret, "")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"reviews":[]`) || strings.Contains(got.Body.String(), "endpointToken") {
		t.Fatalf("settings status=%d body=%s", got.Code, got.Body.String())
	}
	if got = request(http.MethodGet, path+"?page=0", "", session.Secret, ""); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("page status=%d", got.Code)
	}
	body := `{"environment":"test","apiKey":"invalid-synthetic-secret","webhookSecret":"whsec_synthetic"}`
	if got = request(http.MethodPost, path, body, session.Secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status=%d", got.Code)
	}
	got = request(http.MethodPost, path, body, session.Secret, session.CSRFSecret)
	if got.Code != http.StatusUnprocessableEntity || strings.Contains(got.Body.String(), "invalid-synthetic-secret") {
		t.Fatalf("invalid key status=%d body=%s", got.Code, got.Body.String())
	}
	matchPath := path + "/reviews/1/match"
	if got = request(http.MethodPost, matchPath, `{}`, session.Secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("missing match CSRF status=%d", got.Code)
	}
	if got = request(http.MethodPost, matchPath, `{}`, session.Secret, session.CSRFSecret); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid match status=%d body=%s", got.Code, got.Body.String())
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	receivable, err := finance.NewService(db, auth).CreateReceivable(ctx, actor, owner.WorkspaceID, finance.ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "rest-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_rest','test','evt_rest','payment_intent.succeeded','payment_intent','pi_rest','2021','2021',1000,'usd','succeeded')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var reviewID int64
	err = db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_rest','test','payment_intent','pi_rest',1000,'usd','succeeded','unknown','evt_rest','evt_rest','2021','2021') RETURNING id`, owner.WorkspaceID).Scan(&reviewID)
	if err != nil {
		t.Fatal(err)
	}
	matchPath = fmt.Sprintf("%s/reviews/%d/match", path, reviewID)
	if got = request(http.MethodPost, matchPath, `{}`, "", ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous match status=%d", got.Code)
	}
	results := make(chan int, 2)
	start := make(chan struct{})
	for _, key := range []string{"rest-match-1", "rest-match-2"} {
		go func() {
			<-start
			payload := fmt.Sprintf(`{"receivableId":%q,"amount":"10.00","currency":"USD","collectedOn":"2021-01-01","reason":"Historical","operationKey":%q,"latestEventId":"evt_rest","expectedOutstandingMinor":"10000"}`, receivable.ID.String(), key)
			results <- request(http.MethodPost, matchPath, payload, session.Secret, session.CSRFSecret).Code
		}()
	}
	close(start)
	var created, conflict int
	for range 2 {
		switch status := <-results; status {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected concurrent match status=%d", status)
		}
	}
	if created != 1 || conflict != 1 {
		t.Fatalf("concurrent match: %d created, %d conflicts", created, conflict)
	}
}
