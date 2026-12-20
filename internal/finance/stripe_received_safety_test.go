package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeIntendedAmountDoesNotAuthorizeCollectionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeIntendedAmountDoesNotAuthorizeCollection(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeIntendedAmountDoesNotAuthorizeCollectionPostgres(t *testing.T) {
	testStripeIntendedAmountDoesNotAuthorizeCollection(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestLegacyStripeCollectionCannotSettleSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testLegacyStripeCollectionCannotSettle(t, newReceiptFixture(t, db, config.SQLite))
}

func TestLegacyStripeCollectionCannotSettlePostgres(t *testing.T) {
	testLegacyStripeCollectionCannotSettle(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestLegacyStripeCollectionBlocksReceiptSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testLegacyStripeCollectionBlocksReceipt(t, newReceiptFixture(t, db, config.SQLite))
}

func TestLegacyStripeCollectionBlocksReceiptPostgres(t *testing.T) {
	testLegacyStripeCollectionBlocksReceipt(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestLegacyStripeReconciliationSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testLegacyStripeReconciliation(t, newReceiptFixture(t, db, config.SQLite))
}

func TestLegacyStripeReconciliationPostgres(t *testing.T) {
	testLegacyStripeReconciliation(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testLegacyStripeReconciliation(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_review','Historical collection','legacy-review','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	otherReceivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "5.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "unrelated"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.service.ListReceivables(ctx, f.actor, f.workspace, "", 1)
	if err != nil || len(list) != 2 {
		t.Fatalf("held receivable hid list: %+v %v", list, err)
	}
	var held, unrelated bool
	for _, r := range list {
		if r.ID == f.receivable.ID {
			held = r.ReconciliationRequired && r.Status == "unknown"
		}
		if r.ID == otherReceivable.ID {
			unrelated = !r.ReconciliationRequired && r.Status != "unknown"
		}
	}
	if !held || !unrelated {
		t.Fatalf("incorrect receivable status: %+v", list)
	}
	unknown, err := f.service.ListReceivablesFiltered(ctx, f.actor, f.workspace, "", 1, 0, 0, "unknown")
	if err != nil || len(unknown) != 1 || unknown[0].ID != f.receivable.ID {
		t.Fatalf("unknown filter: %+v %v", unknown, err)
	}
	input := StripeCollectionAttestation{Amount: "9.99", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "review"}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched evidence accepted: %v", err)
	}
	input.Amount = "10.00"
	input.Attested = false
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing attestation accepted: %v", err)
	}
	input.Attested = true
	denied := identity.Principal{UserID: 99999999, WorkspaceID: f.workspace, AuthMethod: "test"}
	if err = f.service.AttestStripeCollection(ctx, denied, f.workspace, id, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized evidence review: %v", err)
	}
	other, err := f.auth.CreateWorkspace(ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(ctx, f.actor.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.service.AttestStripeCollection(ctx, otherActor, other, id, input); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace evidence review: %v", err)
	}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); err != nil {
		t.Fatalf("matching evidence rejected: %v", err)
	}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); err != nil {
		t.Fatalf("identical attestation retry rejected: %v", err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_test','test','evt_later','payment_intent.succeeded','payment_intent','pi_review','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	receipt := f.input()
	receipt.ExpectedOutstandingMinor = "9000"
	if _, err = f.service.RecordReceipt(ctx, f.actor, f.workspace, receipt); !errors.Is(err, ErrConflict) {
		t.Fatalf("later unknown evidence did not restore hold: %v", err)
	}
	input.OperationKey = "review-again"
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); err != nil {
		t.Fatalf("fresh evidence review rejected: %v", err)
	}
	if _, err = f.service.RecordReceipt(ctx, f.actor, f.workspace, receipt); err != nil {
		t.Fatalf("reviewed matching evidence did not release hold: %v", err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_test','test','evt_conflict','payment_intent.updated','payment_intent','pi_review','2021','2021',900,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	input.OperationKey = "conflicting-review"
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting received evidence accepted: %v", err)
	}
}

func testLegacyStripeCollectionBlocksReceipt(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_legacy','Historical collection','legacy','hash',$3,'2021')`, f.workspace, f.receivable.ID, f.actor.UserID)
	if err != nil {
		t.Fatal(err)
	}
	input := f.input()
	input.ExpectedOutstandingMinor = "9000"
	_, err = f.service.RecordReceipt(ctx, f.actor, f.workspace, input)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("disputed receivable authorized dependent receipt: %v", err)
	}
	account, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if account.BalanceMinor != 10000 || account.Revision != f.account.Revision {
		t.Fatalf("held receivable changed account: %+v", account)
	}
}

func testLegacyStripeCollectionCannotSettle(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_legacy','Historical collection','legacy','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	before, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: before.Revision, CollectionIDs: []int64{id}, SettledOn: "2021-01-03", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "legacy deposit", Reason: "Historical deposit", OperationKey: "legacy-settlement"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("legacy collection without received evidence authorized settlement: %v", err)
	}
	after, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.BalanceMinor != before.BalanceMinor || after.Revision != before.Revision {
		t.Fatalf("held collection changed account: before=%+v after=%+v", before, after)
	}
}

func testStripeIntendedAmountDoesNotAuthorizeCollection(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_test','test','evt_intended','payment_intent.succeeded','payment_intent','pi_intended','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_test','test','payment_intent','pi_intended',1000,'usd','succeeded','reviewed','evt_intended','evt_intended','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_test", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_intended", Reason: "Historical collection", OperationKey: "intended-only"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("intended amount without received evidence authorized collection: %v", err)
	}
	var count int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_provider_collections WHERE workspace_id=$1 AND provider_reference='pi_intended'`, f.workspace).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("intended amount created %d collections", count)
	}
}
