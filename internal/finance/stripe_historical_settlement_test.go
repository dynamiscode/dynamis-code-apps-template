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
	third, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Third", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "third"})
	if err != nil {
		t.Fatal(err)
	}
	var second, secondSource, secondDestination int64
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_transfers(workspace_id,source_account_id,destination_account_id,amount_minor,effective_on,operation_key,request_hash,reason,created_by,created_at) VALUES($1,$2,$3,100,'2021-01-04','historical-transfer-two','hash','Historical',$4,'2021') RETURNING id`, f.workspace, destination.ID, third.ID, f.actor.UserID).Scan(&second)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,-100,'2021-01-04','transfer',$3,$4,'2021','historical-transfer-two') RETURNING id`, f.workspace, destination.ID, strconv.FormatInt(second, 10), f.actor.UserID).Scan(&secondSource)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,100,'2021-01-04','transfer',$3,$4,'2021','historical-transfer-two-destination') RETURNING id`, f.workspace, third.ID, strconv.FormatInt(second, 10), f.actor.UserID).Scan(&secondDestination)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_transfers SET source_movement_id=$1,destination_movement_id=$2 WHERE workspace_id=$3 AND id=$4`, secondSource, secondDestination, f.workspace, second); err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.service.Get(ctx, f.actor, f.workspace, third.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("second transfer destination exposed disputed balance: %v", err)
	}
	for _, account := range []AccountID{f.account.ID, destination.ID, third.ID} {
		for _, end := range []string{"2020-12-31", "2021-02-01"} {
			report, err := f.service.Closing(ctx, f.actor, f.workspace, account, "day", "", end)
			if !errors.Is(err, ErrConflict) || report.Closing.AmountMinor != 0 || len(report.Closing.Sources) != 0 {
				t.Fatalf("held historical closing disclosed totals: %+v %v", report, err)
			}
		}
	}
	direct.AccountID, direct.ExpectedBalanceMinor, direct.OperationKey = destination.ID, "400", "held-destination-direct"
	if _, err = f.service.RecordDirect(ctx, f.actor, f.workspace, direct); !errors.Is(err, ErrConflict) {
		t.Fatalf("transfer destination authorized dependent movement: %v", err)
	}
	safe, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Safe", Currency: "USD", OpeningAmount: "12.34", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "safe"})
	if err != nil {
		t.Fatal(err)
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
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_accounts SET opening_amount_minor=$1 WHERE workspace_id=$2 AND id=$3`, int64(9223372036854775807), f.workspace, f.account.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_account_movements SET amount_minor=$1 WHERE workspace_id=$2 AND account_id=$3 AND source_type='opening'`, int64(9223372036854775807), f.workspace, f.account.ID); err != nil {
		t.Fatal(err)
	}
	sections := export()
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_accounts SET opening_amount_minor=$1 WHERE workspace_id=$2 AND id=$3`, f.account.OpeningAmountMinor, f.workspace, f.account.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_account_movements SET amount_minor=$1 WHERE workspace_id=$2 AND account_id=$3 AND source_type='opening'`, f.account.OpeningAmountMinor, f.workspace, f.account.ID); err != nil {
		t.Fatal(err)
	}
	var exportedAccounts []struct {
		ID                     string          `json:"id"`
		BalanceMinor           json.RawMessage `json:"balanceMinor"`
		ReconciliationRequired bool            `json:"reconciliationRequired"`
	}
	if err = json.Unmarshal(sections["financeAccounts"], &exportedAccounts); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, account := range exportedAccounts {
		seen[account.ID] = true
		if account.ID == safe.ID.String() {
			if account.ReconciliationRequired || string(account.BalanceMinor) != `"1234"` {
				t.Fatalf("safe account export: %+v", account)
			}
		} else if !account.ReconciliationRequired || account.BalanceMinor != nil {
			t.Fatalf("held account exported balance: %+v", account)
		}
	}
	for _, id := range []AccountID{f.account.ID, destination.ID, third.ID, safe.ID} {
		if !seen[id.String()] {
			t.Fatalf("account %v missing from export", id)
		}
	}
	var held []map[string]any
	if err = json.Unmarshal(sections["financeProviderSettlements"], &held); err != nil || len(held) != 1 || held[0]["reconciliationRequired"] != true {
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
	type closingResult struct {
		report ClosingReport
		err    error
	}
	raced := make(chan closingResult, 1)
	go func() {
		report, err := f.service.Closing(ctx, f.actor, f.workspace, third.ID, "day", "", "2021-02-01")
		raced <- closingResult{report, err}
	}()
	err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, collection, input)
	result := <-raced
	var state interface{ SQLState() string }
	if err != nil {
		if !errors.As(err, &state) || state.SQLState() != "40001" {
			t.Fatalf("settled evidence review: %v", err)
		}
		if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, collection, input); err != nil {
			t.Fatalf("retry settled evidence review: %v", err)
		}
	}
	state = nil
	if result.err != nil && !errors.Is(result.err, ErrConflict) && !(errors.As(result.err, &state) && state.SQLState() == "40001") {
		t.Fatalf("closing race failed: %v", result.err)
	}
	if result.err == nil && result.report.Closing.AmountMinor != 100 {
		t.Fatalf("closing race returned an inconsistent balance: %+v", result.report)
	}
	if report, err := f.service.Closing(ctx, f.actor, f.workspace, third.ID, "day", "", "2021-02-01"); err != nil || report.Closing.AmountMinor != 100 {
		t.Fatalf("review did not restore closing: %+v %v", report, err)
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
	if err != nil || destination.BalanceMinor != 400 {
		t.Fatalf("review did not restore transfer destination: %+v %v", destination, err)
	}
	third, _, err = f.service.Get(ctx, f.actor, f.workspace, third.ID)
	if err != nil || third.BalanceMinor != 100 {
		t.Fatalf("review did not restore second transfer destination: %+v %v", third, err)
	}
}
