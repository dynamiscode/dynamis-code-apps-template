package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardPositionRespectsStripeHoldSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardPositionRespectsStripeHold(t, newReceiptFixture(t, db, config.SQLite))
}

func TestCardPositionRespectsStripeHoldPostgres(t *testing.T) {
	testCardPositionRespectsStripeHold(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testCardPositionRespectsStripeHold(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	supplier, err := f.service.CreateSupplier(ctx, f.actor, f.workspace, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(f.db, f.auth).ChangeCategory(ctx, f.actor, f.workspace, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := f.service.CreatePayable(ctx, f.actor, f.workspace, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical", CategoryID: category.ID.String(), OperationKey: "hold-bill"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := f.service.CreateCard(ctx, f.actor, f.workspace, CardCreateInput{Name: "Card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "hold-card"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.PurchasePayableWithCard(ctx, f.actor, f.workspace, CardPayablePurchaseInput{PayableID: bill.ID, CardID: card.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", Reference: "purchase", Reason: "Historical", OperationKey: "hold-purchase", ExpectedOutstandingMinor: "5000", ExpectedCardRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Report(ctx, f.actor, f.workspace, "2021-02-02"); err != nil {
		t.Fatalf("position before hold: %v", err)
	}
	var id int64
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_card_hold','Historical collection','card-hold','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Report(ctx, f.actor, f.workspace, "2021-02-02"); !errors.Is(err, ErrConflict) {
		t.Fatalf("held position exposed totals: %v", err)
	}
	attestation := StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "card-hold-review"}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, attestation); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Report(ctx, f.actor, f.workspace, "2021-02-02"); err != nil {
		t.Fatalf("position after review: %v", err)
	}
}
