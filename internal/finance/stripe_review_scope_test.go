package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeRelatedReviewScopeSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeRelatedReviewScope(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeRelatedReviewScopePostgres(t *testing.T) {
	testStripeRelatedReviewScope(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeRelatedReviewScope(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var user identity.UserID
	var member identity.MemberID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('stripe-scope@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, f.workspace, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := f.auth.Authorize(ctx, f.actor.UserID, f.workspace, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "stripe scoped", Grants: []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:update"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"}, {Permission: "members:read"}, {Permission: "transactions:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}}}
	preview, err := f.auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := f.auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err = f.auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped := identity.Principal{UserID: user, WorkspaceID: f.workspace, AuthMethod: "test"}
	var client int64
	if err = f.db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Visible',1,'2020','2020') RETURNING id`, f.workspace, user).Scan(&client); err != nil {
		t.Fatal(err)
	}
	visible, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "stripe-scope-visible"})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		pi         string
		receivable ReceivableID
	}{{"pi_scope_hidden", f.receivable.ID}, {"pi_scope_visible", visible.ID}} {
		_, err = f.db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_scope','test','payment_intent',$3,'Historical',$3,$3,$4,'2021')`, f.workspace, c.receivable, c.pi, f.actor.UserID)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, collision := range []struct{ account, environment, pi string }{
		{"acct_other", "test", "pi_wrong_account"},
		{"acct_scope", "live", "pi_wrong_environment"},
	} {
		_, err = f.db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe',$3,$4,'payment_intent',$5,'Historical',$5,$5,$6,'2021')`, f.workspace, visible.ID, collision.account, collision.environment, collision.pi, f.actor.UserID)
		if err != nil {
			t.Fatal(err)
		}
	}
	insertReview := func(objectType, objectID, pi, eventPI, note string, amount int64) int64 {
		t.Helper()
		event := "evt_" + objectID
		_, e := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status,review_payment_intent_id) VALUES($1,'acct_scope','test',$2,$3,$4,$5,'2021-01-01T00:00:00Z','2021',$6,'usd','succeeded',$7)`, f.workspace, event, objectType+".created", objectType, objectID, amount, eventPI)
		if e != nil {
			t.Fatal(e)
		}
		var id int64
		e = f.db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,payment_intent_id,provider_status,reconciliation_status,original_event_id,latest_event_id,review_note,created_at,updated_at) VALUES($1,'acct_scope','test',$2,$3,$4,'usd',$5,'succeeded','unknown',$6,$6,$7,'2021','2021') RETURNING id`, f.workspace, objectType, objectID, amount, pi, event, note).Scan(&id)
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	type reviewCase struct {
		objectType, objectID string
		id                   int64
	}
	hidden := []reviewCase{
		{"refund", "re_scope_hidden", insertReview("refund", "re_scope_hidden", "pi_scope_hidden", "pi_scope_hidden", "hidden refund note", 54321)},
		{"dispute", "dp_scope_hidden", insertReview("dispute", "dp_scope_hidden", "pi_scope_hidden", "pi_scope_hidden", "hidden dispute note", 65432)},
		{"refund", "re_scope_unknown", insertReview("refund", "re_scope_unknown", "pi_scope_unknown", "pi_scope_unknown", "unknown link note", 76543)},
		{"dispute", "dp_scope_missing", insertReview("dispute", "dp_scope_missing", "pi_scope_visible", "", "missing evidence note", 87654)},
		{"refund", "re_scope_mismatch", insertReview("refund", "re_scope_mismatch", "pi_scope_visible", "pi_scope_hidden", "mismatched evidence note", 98765)},
		{"refund", "re_wrong_account", insertReview("refund", "re_wrong_account", "pi_wrong_account", "pi_wrong_account", "wrong account note", 77777)},
		{"refund", "re_wrong_environment", insertReview("refund", "re_wrong_environment", "pi_wrong_environment", "pi_wrong_environment", "wrong environment note", 88888)},
	}
	visibleID := insertReview("refund", "re_scope_visible", "pi_scope_visible", "pi_scope_visible", "visible note", 1234)
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	stripe := NewStripeService(f.db, f.auth, &keys)
	evidence := StripeReviewLinkEvidence{Account: "acct_scope", Environment: "test", ObjectType: "dispute", ObjectID: "dp_scope_missing", EventID: "evt_dp_scope_missing", PaymentIntentID: "pi_scope_visible", EvidenceReference: "external evidence", Reason: "Reviewed", OperationKey: "scope-evidence", Attested: true}
	if err = stripe.AttestReviewLink(ctx, scoped, f.workspace, evidence); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("existing restricted member attested: %v", err)
	}
	unresolved, err := stripe.UnresolvedReviews(ctx, f.actor, f.workspace)
	if err != nil || !unresolved {
		t.Fatalf("authorized owner did not receive unresolved indicator: %v %v", unresolved, err)
	}
	unresolved, err = stripe.UnresolvedReviews(ctx, scoped, f.workspace)
	if err != nil || unresolved {
		t.Fatalf("restricted member received unresolved indicator: %v %v", unresolved, err)
	}
	token, err := f.auth.CreateAPIToken(ctx, f.actor, "stripe read only", []identity.Permission{"finance_accounts:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := f.auth.AuthenticateAPIToken(ctx, token.Secret, "finance_accounts:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	unresolved, err = stripe.UnresolvedReviews(ctx, limited, f.workspace)
	if err != nil || unresolved {
		t.Fatalf("read-only owner token received unresolved indicator: %v %v", unresolved, err)
	}
	reviews, err := stripe.Reviews(ctx, scoped, f.workspace, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 || reviews[0].ID != visibleID || reviews[0].ReviewNote != "visible note" || reviews[0].AmountMinor == nil || *reviews[0].AmountMinor != 1234 {
		t.Fatalf("scoped review queue disclosed hidden details or omitted visible review: %+v", reviews)
	}
	exportTx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, exportErr := stripe.ExportSection(ctx, exportTx, scoped, f.workspace, 100)
	exportTx.Rollback()
	if exportErr != nil {
		t.Fatalf("restricted export failed: %v", exportErr)
	}
	encoded, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "visible note") {
		t.Fatalf("restricted export omitted visible review: %s", encoded)
	}
	for _, secret := range []string{"hidden refund note", "hidden dispute note", "unknown link note", "missing evidence note", "mismatched evidence note", "54321", "65432", "stripeUnresolvedRecords"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("restricted export disclosed %q: %s", secret, encoded)
		}
	}
	for _, review := range hidden {
		if _, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", review.objectType, review.objectID); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("lookup %s: %v", review.objectID, err)
		}
		if err = stripe.Reconcile(ctx, scoped, f.workspace, review.id, "reviewed", "should not be saved"); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("reconcile %s: %v", review.objectID, err)
		}
	}
	if _, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "refund", "re_nonexistent"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("unknown lookup: %v", err)
	}
	if err = stripe.Reconcile(ctx, scoped, f.workspace, visibleID+1000000, "reviewed", "unknown"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("unknown reconcile: %v", err)
	}
	got, err := stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "refund", "re_scope_visible")
	if err != nil || got.ID != visibleID || got.ReviewNote != "visible note" {
		t.Fatalf("visible lookup: %+v %v", got, err)
	}
	if err = stripe.Reconcile(ctx, scoped, f.workspace, visibleID, "reviewed", "authorized note"); err != nil {
		t.Fatalf("visible reconcile: %v", err)
	}
	got, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "refund", "re_scope_visible")
	if err != nil || got.ReconciliationStatus != "reviewed" || got.ReviewNote != "authorized note" {
		t.Fatalf("updated visible review: %+v %v", got, err)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_stripe_object_reviews SET payment_intent_id='pi_scope_hidden' WHERE workspace_id=$1 AND id=$2`, f.workspace, visibleID); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	result := make(chan error, 1)
	started := make(chan struct{})
	go func() {
		close(started)
		result <- stripe.Reconcile(ctx, scoped, f.workspace, visibleID, "unmatched", "concurrent change")
	}()
	<-started
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = <-result; !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("concurrent reference change was not denied: %v", err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_stripe_object_reviews SET payment_intent_id='pi_scope_visible' WHERE workspace_id=$1 AND id=$2`, f.workspace, visibleID); err != nil {
		t.Fatal(err)
	}
	got, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "refund", "re_scope_visible")
	if err != nil || got.ReconciliationStatus != "reviewed" || got.ReviewNote != "authorized note" {
		t.Fatalf("denied concurrent reconcile changed review: %+v %v", got, err)
	}
	if _, err = stripe.LookupStripeReview(ctx, f.actor, f.workspace, "acct_scope", "test", "refund", "re_scope_hidden"); err != nil {
		t.Fatalf("owner hidden review lookup: %v", err)
	}
	if _, err = stripe.LookupStripeReview(ctx, f.actor, f.workspace, "acct_scope", "test", "refund", "re_scope_unknown"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("owner unknown link lookup: %v", err)
	}
	if err = stripe.Reconcile(ctx, f.actor, f.workspace, hidden[2].id, "reviewed", "unknown"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("owner unknown link reconcile: %v", err)
	}
	var hiddenStatus, hiddenNote string
	if err = f.db.QueryRowContext(ctx, `SELECT reconciliation_status,review_note FROM finance_stripe_object_reviews WHERE id=$1`, hidden[0].id).Scan(&hiddenStatus, &hiddenNote); err != nil || hiddenStatus != "unknown" || hiddenNote != "hidden refund note" {
		t.Fatalf("denied reconcile changed hidden review: %q %q %v", hiddenStatus, hiddenNote, err)
	}
	other, err := f.auth.CreateWorkspace(ctx, admin, identity.WorkspaceCreateInput{Name: "Other stripe scope"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(ctx, f.actor.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	unresolved, err = stripe.UnresolvedReviews(ctx, otherActor, other)
	if err != nil || unresolved {
		t.Fatalf("cross-workspace unresolved indicator: %v %v", unresolved, err)
	}
	if _, err = stripe.LookupStripeReview(ctx, otherActor, other, "acct_scope", "test", "refund", "re_scope_visible"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("cross-workspace lookup: %v", err)
	}
	if err = stripe.Reconcile(ctx, otherActor, other, visibleID, "reviewed", "foreign"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("cross-workspace reconcile: %v", err)
	}
	if err = stripe.AttestReviewLink(ctx, otherActor, other, evidence); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("cross-workspace attestation: %v", err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, f.actor.UserID, f.workspace, client); err != nil {
		t.Fatal(err)
	}
	if _, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "refund", "re_scope_visible"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("lookup after client access revoked: %v", err)
	}
	if err = stripe.Reconcile(ctx, scoped, f.workspace, visibleID, "unmatched", "after revocation"); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("reconcile after client access revoked: %v", err)
	}
	reviews, err = stripe.Reviews(ctx, scoped, f.workspace, 1)
	if err != nil || len(reviews) != 0 {
		t.Errorf("queue after client access revoked: %+v %v", reviews, err)
	}
	if err = stripe.AttestReviewLink(ctx, f.actor, f.workspace, evidence); err != nil {
		t.Fatalf("owner evidence attestation failed: %v", err)
	}
	if _, err = stripe.LookupStripeReview(ctx, f.actor, f.workspace, "acct_scope", "test", "dispute", "dp_scope_missing"); err != nil {
		t.Fatalf("owner cannot review attested event: %v", err)
	}
	if _, err = stripe.LookupStripeReview(ctx, scoped, f.workspace, "acct_scope", "test", "dispute", "dp_scope_missing"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("attestation disclosed revoked related record: %v", err)
	}
}
