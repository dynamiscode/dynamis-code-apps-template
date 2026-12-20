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

func TestStripeReviewLinkAttestationSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeReviewLinkAttestation(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeReviewLinkAttestationPostgres(t *testing.T) {
	testStripeReviewLinkAttestation(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeReviewLinkAttestation(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_link','test','payment_intent','pi_link','Historical','collection-link','hash',$3,'2021')`, f.workspace, f.receivable.ID, f.actor.UserID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_link','test','evt_link','refund.created','refund','re_link','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_link','test','event','evt_link','evt_link','evt_link','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_link','test','refund','re_link','evt_link','evt_link','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(nil, 0)
	s := NewStripeService(f.db, f.auth, &keys)
	input := StripeReviewLinkEvidence{Account: "acct_link", Environment: "test", ObjectType: "refund", ObjectID: "re_link", EventID: "evt_link", PaymentIntentID: "pi_link", EvidenceReference: "statement-42", Reason: "Verified statement", OperationKey: "private-operation-key", Attested: true}
	before, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	bad := input
	bad.Attested = false
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing attestation: %v", err)
	}
	bad = input
	bad.EvidenceReference = " "
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing evidence: %v", err)
	}
	bad = input
	bad.Reason = " "
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing reason: %v", err)
	}
	for _, mutate := range []func(*StripeReviewLinkEvidence){
		func(v *StripeReviewLinkEvidence) { v.Account = "acct_other" },
		func(v *StripeReviewLinkEvidence) { v.Environment = "live" },
		func(v *StripeReviewLinkEvidence) { v.ObjectType = "dispute" },
		func(v *StripeReviewLinkEvidence) { v.ObjectID = "re_other" },
		func(v *StripeReviewLinkEvidence) { v.EventID = "evt_other" },
		func(v *StripeReviewLinkEvidence) { v.PaymentIntentID = "pi_other" },
	} {
		bad = input
		mutate(&bad)
		if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("mismatch %+v: %v", bad, err)
		}
	}
	denied := identity.Principal{UserID: 99999999, WorkspaceID: f.workspace, AuthMethod: "test"}
	if err = s.AttestReviewLink(ctx, denied, f.workspace, input); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unauthorized: %v", err)
	}
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, input); err != nil {
		t.Fatalf("attest: %v", err)
	}
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, input); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err = s.LookupStripeReview(ctx, f.actor, f.workspace, "acct_link", "test", "event", "evt_link"); err != nil {
		t.Fatalf("normalized review remained inaccessible: %v", err)
	}
	if _, err = s.LookupStripeReview(ctx, f.actor, f.workspace, "acct_link", "test", "refund", "re_link"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("attestation linked a different review: %v", err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_provider_collections SET provider_reference='pi_drift' WHERE workspace_id=$1 AND provider_reference='pi_link'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err = s.LookupStripeReview(ctx, f.actor, f.workspace, "acct_link", "test", "event", "evt_link"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("attestation survived changed collection identity: %v", err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_provider_collections SET provider_reference='pi_link' WHERE workspace_id=$1 AND provider_reference='pi_drift'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,review_payment_intent_id) VALUES($1,'acct_link','test','evt_conflict','refund.created','refund','re_conflict','2021','2021','pi_verified')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_link','test','refund','re_conflict','evt_conflict','evt_conflict','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	bad = input
	bad.EventID, bad.ObjectID, bad.OperationKey = "evt_conflict", "re_conflict", "conflict-key"
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("conflicting verified payment intent accepted: %v", err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_link','test','evt_unproven','refund.updated','refund','re_conflict','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	bad.EventID = "evt_unproven"
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("previous verified payment intent ignored: %v", err)
	}
	bad = input
	bad.Reason = "Different reason"
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	bad = input
	bad.OperationKey = "different-key"
	if err = s.AttestReviewLink(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate event: %v", err)
	}
	var count int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_review_attestations WHERE workspace_id=$1`, f.workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("attestation count %d: %v", count, err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND event_type='finance.stripe.review_link_attested'`, f.workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count %d: %v", count, err)
	}
	after, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || after.BalanceMinor != before.BalanceMinor || after.Revision != before.Revision {
		t.Fatalf("balance changed: %+v %v", after, err)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, exportErr := s.ExportSection(ctx, tx, f.actor, f.workspace, 100)
	tx.Rollback()
	if exportErr != nil {
		t.Fatal(exportErr)
	}
	payload, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "statement-42") || strings.Contains(string(payload), "private-operation-key") || strings.Contains(string(payload), "requestHash") {
		t.Fatalf("unsafe or missing attestation export: %s", payload)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, exportErr = s.ExportSection(ctx, tx, denied, f.workspace, 100)
	tx.Rollback()
	payload, err = json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	if exportErr == nil && strings.Contains(string(payload), "statement-42") {
		t.Fatalf("restricted export disclosed evidence: %s", payload)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_link','test','evt_evidence_race','refund.created','refund','re_evidence_race','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_link','test','refund','re_evidence_race','evt_evidence_race','evt_evidence_race','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	input.EventID, input.ObjectID = "evt_evidence_race", "re_evidence_race"
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, key := range []string{"evidence-race-1", "evidence-race-2"} {
		raceInput := input
		raceInput.OperationKey = key
		go func() {
			<-start
			results <- s.AttestReviewLink(ctx, f.actor, f.workspace, raceInput)
		}()
	}
	close(start)
	var successes, conflicts int
	for range 2 {
		err = <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent evidence error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent evidence: %d successes, %d conflicts", successes, conflicts)
	}
}
