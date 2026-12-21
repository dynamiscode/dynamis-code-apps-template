package finance

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestProviderReportingSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderReporting(t, newReceiptFixture(t, db, config.SQLite))
}

func TestProviderReportingPostgres(t *testing.T) {
	testProviderReporting(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testProviderReporting(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "report-source", Reason: "Historical collection", OperationKey: "report-collection"})
	if err != nil {
		t.Fatal(err)
	}
	var category transactions.CategoryID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES($1,'Processing') RETURNING id`, f.workspace).Scan(&category); err != nil {
		t.Fatal(err)
	}
	settlement, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-03", Amount: "38.00", Currency: "USD", Locale: "en", Reference: "report-deposit", Reason: "Historical deposit", OperationKey: "report-settlement", Lines: []ProviderSettlementLineInput{{Kind: "fee", Amount: "2.00", CategoryID: category, Classification: "variable", Reference: "statement fee"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || len(movements) != 2 || movements[1].SettlementID == nil || *movements[1].SettlementID != settlement.ID {
		t.Fatalf("settlement movement link: %+v %v", movements, err)
	}
	before, err := f.service.Report(ctx, f.actor, f.workspace, "2021-01-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Currencies) != 1 || before.Currencies[0].Receivables.AmountMinor != 6000 || len(before.Currencies[0].Expenses) != 0 {
		t.Fatalf("before deposit: %+v", before)
	}
	after, err := f.service.Report(ctx, f.actor, f.workspace, "2021-01-03")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Currencies) != 1 || after.Currencies[0].Accounts.AmountMinor != 13800 || after.Currencies[0].Receivables.AmountMinor != 6000 || len(after.Currencies[0].Expenses) != 1 {
		t.Fatalf("after deposit: %+v", after)
	}
	expense := after.Currencies[0].Expenses[0]
	if expense.Classification != "variable" || expense.RegisteredMinor != 200 || expense.PaidMinor != 200 || len(expense.Sources) != 1 || expense.Sources[0].SourceType != "provider_settlement" {
		t.Fatalf("fee reporting: %+v", expense)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	collections := sections["financeProviderCollections"].([]providerCollectionExport)
	deposits := sections["financeProviderSettlements"].([]providerSettlementExport)
	lines := sections["financeProviderSettlementLines"].([]providerSettlementLineExport)
	if len(collections) != 1 || collections[0].SettlementID == nil || *collections[0].SettlementID != settlement.ID || collections[0].Reason != "Historical collection" || len(deposits) != 1 || deposits[0].Reason != "Historical deposit" || len(lines) != 1 || lines[0].CategoryID == nil || *lines[0].CategoryID != category {
		t.Fatalf("settlement export: %+v %+v %+v", collections, deposits, lines)
	}
}
