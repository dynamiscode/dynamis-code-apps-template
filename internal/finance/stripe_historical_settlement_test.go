package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestHeldHistoricalSettlementSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testHeldHistoricalSettlement(t, newReceiptFixture(t, db, config.SQLite))
}

func TestHeldHistoricalSettlementPostgres(t *testing.T) {
	testHeldHistoricalSettlement(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testHeldHistoricalSettlement(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var settlement, movement, collection int64
	err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_settlements(workspace_id,account_id,gross_minor,fee_minor,adjustment_minor,adjustment_reason,net_minor,currency,settled_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,0,0,'',1000,'USD','2021-01-02','bank reference','Historical','old-deposit','hash',$3,'2021') RETURNING id`, f.workspace, f.account.ID, f.actor.UserID).Scan(&settlement)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,1000,'2021-01-02','provider_settlement',$3,$4,'2021','provider-settlement:old-deposit') RETURNING id`, f.workspace, f.account.ID, strconv.FormatInt(settlement, 10), f.actor.UserID).Scan(&movement)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_provider_settlements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, f.workspace, settlement); err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,settlement_id,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_settled','Historical',$3,'old-collection','hash',$4,'2021') RETURNING id`, f.workspace, f.receivable.ID, settlement, f.actor.UserID).Scan(&collection)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.service.Get(ctx, f.actor, f.workspace, f.account.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("held settlement exposed account balance: %v", err)
	}
	direct := DirectInput{AccountID: f.account.ID, Direction: "in", ReceiptCategory: "Sales", Amount: "1.00", Locale: "en", EffectiveOn: "2021-02-01", Description: "Manual receipt", Reference: "manual", PaymentMethod: "cash", OperationKey: "held-direct", ExpectedBalanceMinor: "11000", ExpectedRevision: "1"}
	if _, err = f.service.RecordDirect(ctx, f.actor, f.workspace, direct); !errors.Is(err, ErrConflict) {
		t.Fatalf("held account authorized dependent movement: %v", err)
	}
	item, _, err := f.service.GetProviderSettlement(ctx, f.actor, f.workspace, settlement)
	if err != nil || !item.ReconciliationRequired {
		t.Fatalf("settlement hold unavailable: %+v %v", item, err)
	}
	destination, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Destination", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "destination"})
	if err != nil {
		t.Fatal(err)
	}
	var transfer, sourceMovement, destinationMovement int64
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_transfers(workspace_id,source_account_id,destination_account_id,amount_minor,effective_on,operation_key,request_hash,reason,created_by,created_at) VALUES($1,$2,$3,500,'2021-01-03','historical-transfer','hash','Historical',$4,'2021') RETURNING id`, f.workspace, f.account.ID, destination.ID, f.actor.UserID).Scan(&transfer)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,-500,'2021-01-03','transfer',$3,$4,'2021','historical-transfer') RETURNING id`, f.workspace, f.account.ID, strconv.FormatInt(transfer, 10), f.actor.UserID).Scan(&sourceMovement)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,500,'2021-01-03','transfer',$3,$4,'2021','historical-transfer-destination') RETURNING id`, f.workspace, destination.ID, strconv.FormatInt(transfer, 10), f.actor.UserID).Scan(&destinationMovement)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_transfers SET source_movement_id=$1,destination_movement_id=$2 WHERE workspace_id=$3 AND id=$4`, sourceMovement, destinationMovement, f.workspace, transfer); err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.service.Get(ctx, f.actor, f.workspace, destination.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("transfer destination exposed disputed balance: %v", err)
	}
	direct.AccountID, direct.ExpectedBalanceMinor, direct.OperationKey = destination.ID, "500", "held-destination-direct"
	if _, err = f.service.RecordDirect(ctx, f.actor, f.workspace, direct); !errors.Is(err, ErrConflict) {
		t.Fatalf("transfer destination authorized dependent movement: %v", err)
	}
	export := func() map[string]json.RawMessage {
		tx, err := f.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		sections, _, err := f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(sections)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]json.RawMessage
		if err = json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	var held []map[string]any
	if err = json.Unmarshal(export()["financeProviderSettlements"], &held); err != nil || len(held) != 1 || held[0]["reconciliationRequired"] != true {
		t.Fatalf("held settlement export: %+v %v", held, err)
	}
	for _, key := range []string{"grossMinor", "feeMinor", "adjustmentMinor", "netMinor"} {
		if _, ok := held[0][key]; ok {
			t.Fatalf("held settlement exported uncertain %s", key)
		}
	}
	var exportedMovements []map[string]any
	if err = json.Unmarshal(export()["financeAccountMovements"], &exportedMovements); err != nil {
		t.Fatal(err)
	}
	var heldMovement, opening bool
	for _, m := range exportedMovements {
		if m["sourceType"] == "provider_settlement" {
			heldMovement = m["reconciliationRequired"] == true
			if _, ok := m["amountMinor"]; ok {
				t.Fatal("held movement exported uncertain amount")
			}
		}
		if m["sourceType"] == "opening" {
			_, opening = m["amountMinor"]
		}
	}
	if !heldMovement || !opening {
		t.Fatalf("movement export omitted status or safe opening amount: %+v", exportedMovements)
	}
	input := StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "settled-review"}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, collection, input); err != nil {
		t.Fatalf("settled evidence review: %v", err)
	}
	var attestations []map[string]any
	if err = json.Unmarshal(export()["financeStripeCollectionAttestations"], &attestations); err != nil || len(attestations) != 1 || attestations[0]["evidenceReference"] != "Statement" || attestations[0]["reason"] != "Reviewed" {
		t.Fatalf("attestation export: %+v %v", attestations, err)
	}
	account, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 10500 {
		t.Fatalf("review did not preserve account history: %+v %v", account, err)
	}
	destination, _, err = f.service.Get(ctx, f.actor, f.workspace, destination.ID)
	if err != nil || destination.BalanceMinor != 500 {
		t.Fatalf("review did not restore transfer destination: %+v %v", destination, err)
	}
}
