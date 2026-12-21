package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardPayablePurchaseSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardPayablePurchase(t, db, config.SQLite)
}
func TestCardPayablePurchasePostgres(t *testing.T) {
	testCardPayablePurchase(t, testdb.Postgres(t), config.Postgres)
}

func testCardPayablePurchase(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-purchase@example.com", Password: "long-enough-password", WorkspaceName: "Card purchase"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical", CategoryID: category.ID.String(), OperationKey: "bill"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	in := CardPayablePurchaseInput{PayableID: bill.ID, CardID: card.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", Reference: "purchase-1", Reason: "Historical", OperationKey: "purchase", ExpectedOutstandingMinor: "5000", ExpectedCardRevision: 1}
	before := in
	before.EffectiveOn = "2019-12-31"
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, before); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("opening cutoff: %v", err)
	}
	wrongCurrency := in
	wrongCurrency.Currency = "EUR"
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, wrongCurrency); !errors.Is(err, ErrConflict) {
		t.Fatalf("implicit FX: %v", err)
	}
	statement := CardStatementInput{StatementOn: "2021-01-31", IssuerBalance: "10.00", AvailableCredit: "100.00", Reference: "Statement", OperationKey: "purchase-boundary-statement", Locale: "en", Revision: 1}
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, statement); err != nil {
		t.Fatalf("confirm purchase boundary statement: %v", err)
	}
	for _, date := range []string{"2021-01-30", "2021-01-31"} {
		blocked := in
		blocked.EffectiveOn = date
		blocked.ExpectedCardRevision = 2
		blocked.OperationKey = "blocked-purchase-" + date
		if _, err := s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, blocked); !errors.Is(err, ErrConflict) {
			t.Fatalf("purchase on %s after statement: %v", date, err)
		}
	}
	blockedHistory, err := s.ListPayableCardPurchases(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(blockedHistory) != 0 {
		t.Fatalf("blocked purchase history: %+v %v", blockedHistory, err)
	}
	in.ExpectedCardRevision = 2
	paid, err := s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, in)
	if err != nil || paid.OutstandingMinor != 0 || paid.AmountMinor != 5000 {
		t.Fatalf("purchase: %+v %v", paid, err)
	}
	replay, err := s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, in)
	if err != nil || replay.Revision != paid.Revision {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	detail, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.CurrentLiabilityMinor != 6000 || detail.Revision != 3 {
		t.Fatalf("liability: %+v %v", detail, err)
	}
	history, err := s.ListPayableCardPurchases(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(history) != 1 || history[0].AmountMinor != 5000 {
		t.Fatalf("history: %+v %v", history, err)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("bank movement: %d %v", count, err)
	}
	another, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical", CategoryID: category.ID.String(), OperationKey: "second-bill"})
	if err != nil {
		t.Fatal(err)
	}
	duplicate := in
	duplicate.PayableID = another.ID
	duplicate.OperationKey = "duplicate"
	duplicate.ExpectedCardRevision = 3
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate reference: %v", err)
	}
	correction := CardPayablePurchaseCorrection{EffectiveOn: "2021-03-01", Reason: "Reversed", OperationKey: "reverse", ExpectedOutstandingMinor: "0", ExpectedCardRevision: 3}
	corrected, err := s.CorrectCardPayablePurchase(ctx, actor, owner.WorkspaceID, history[0].ID, correction)
	if err != nil || corrected.OutstandingMinor != 5000 {
		t.Fatalf("correction: %+v %v", corrected, err)
	}
	detail, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.CurrentLiabilityMinor != 1000 || detail.Revision != 4 {
		t.Fatalf("corrected liability: %+v %v", detail, err)
	}
	history, err = s.ListPayableCardPurchases(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || !history[0].Corrected || history[0].CorrectionOn != "2021-03-01" {
		t.Fatalf("corrected history: %+v %v", history, err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"financeCardPayablePurchases"`, `"reference":"purchase-1"`, `"amountMinor":"5000"`, `"effectiveOn":"2021-02-01"`, `"effectiveOn":"2021-03-01"`, `"reason":"Reversed"`, `"correctionOf":`} {
		if !strings.Contains(string(document), expected) {
			t.Fatalf("purchase export missing %q", expected)
		}
	}
	for _, secret := range []string{`"operationKey"`, `"requestHash"`} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("purchase export exposed %q", secret)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	partial, exported, err := s.exportCards(ctx, tx, actor, owner.WorkspaceID, nil, 0, 3)
	if err != nil || partial != nil || exported != 3 {
		tx.Rollback()
		t.Fatalf("bounded purchase export: %v %d %v", partial, exported, err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var readerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('card-purchase-reader@example.com','2020') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020')`, owner.WorkspaceID, readerID, identity.Member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := s.exportCards(ctx, tx, reader, owner.WorkspaceID, nil, 0, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(sections)
	if err != nil || strings.Contains(string(encoded), "purchase-1") || strings.Contains(string(encoded), "Reversed") {
		t.Fatalf("restricted purchase export: %s %v", encoded, err)
	}
	for _, check := range []struct {
		date          string
		payable, card int64
	}{{"2021-01-15", 10000, 1000}, {"2021-02-15", 5000, 6000}, {"2021-03-15", 10000, 1000}} {
		report, e := s.Report(ctx, actor, owner.WorkspaceID, check.date)
		if e != nil || len(report.Currencies) != 1 || report.Currencies[0].Payables.AmountMinor != check.payable || report.Currencies[0].Cards.AmountMinor != check.card {
			t.Fatalf("position %s: %+v %v", check.date, report, e)
		}
	}
	second, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Second", Currency: "USD", Amount: "0", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "second-card"})
	if err != nil {
		t.Fatal(err)
	}
	firstRace := in
	firstRace.PayableID = another.ID
	firstRace.CardID = card.ID
	firstRace.ExpectedCardRevision = 4
	firstRace.Reference = "race-1"
	firstRace.OperationKey = "race-1"
	secondRace := firstRace
	secondRace.CardID = second.ID
	secondRace.ExpectedCardRevision = 1
	secondRace.Reference = "race-2"
	secondRace.OperationKey = "race-2"
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, attempt := range []CardPayablePurchaseInput{firstRace, secondRace} {
		go func(input CardPayablePurchaseInput) {
			<-start
			_, e := s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, input)
			results <- e
		}(attempt)
	}
	close(start)
	successes := 0
	for range 2 {
		e := <-results
		if e == nil {
			successes++
		} else if !errors.Is(e, ErrConflict) {
			t.Fatalf("concurrent purchase: %v", e)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent successes: %d", successes)
	}
}
