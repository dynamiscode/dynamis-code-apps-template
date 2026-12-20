package finance

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCardPaymentSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardPayment(t, db, config.SQLite)
}

func TestCardPaymentPostgres(t *testing.T) {
	testCardPayment(t, testdb.Postgres(t), config.Postgres)
}

func testCardPayment(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-payment@example.com", Password: "long-enough-password", WorkspaceName: "Card payment"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.03", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "bank"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Card", Currency: "USD", Amount: "80.02", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	input := CardPaymentInput{AccountID: int64(account.ID), Amount: "20.01", Locale: "en", EffectiveOn: "2021-01-01", Reference: "payment", Reason: "Historical", OperationKey: "payment", ExpectedAccountBalanceMinor: "10003", ExpectedAccountRevision: "1", Revision: card.Revision}
	extraMovements := 0
	assertState := func(bank, liability, revision int64, payments int) {
		t.Helper()
		gotAccount, movements, err := s.Get(ctx, actor, owner.WorkspaceID, account.ID)
		if err != nil || gotAccount.BalanceMinor != bank || len(movements) != payments+1+extraMovements {
			t.Fatalf("bank balance/history: %+v %+v %v", gotAccount, movements, err)
		}
		gotCard, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
		if err != nil || gotCard.CurrentLiabilityMinor != liability || gotCard.Revision != revision {
			t.Fatalf("card liability/revision: %+v %v", gotCard, err)
		}
		history, err := s.ListCardPayments(ctx, actor, owner.WorkspaceID, card.ID)
		if err != nil || len(history) != payments {
			t.Fatalf("payment history: %+v %v", history, err)
		}
	}

	preview, err := s.PreviewCardPayment(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || preview.Amount != 2001 || preview.AccountBefore != 10003 || preview.AccountAfter != 8002 || preview.CardBefore != 8002 || preview.CardAfter != 6001 || preview.Currency != "USD" || preview.AccountRevision != "1" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	assertState(10003, 8002, 1, 0)

	lowBank, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Low bank", Currency: "USD", OpeningAmount: "10.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "low-bank"})
	if err != nil {
		t.Fatal(err)
	}
	insufficient := input
	insufficient.AccountID = int64(lowBank.ID)
	insufficient.ExpectedAccountBalanceMinor = "1000"
	insufficient.OperationKey = "insufficient-bank-only"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, insufficient); !errors.Is(err, ErrConflict) {
		t.Fatalf("insufficient bank with sufficient liability: %v", err)
	}
	lowAfter, lowMovements, err := s.Get(ctx, actor, owner.WorkspaceID, lowBank.ID)
	if err != nil || lowAfter.BalanceMinor != 1000 || len(lowMovements) != 1 {
		t.Fatalf("insufficient payment changed bank: %+v %+v %v", lowAfter, lowMovements, err)
	}
	zero := input
	zero.Amount = "0"
	zero.OperationKey = "zero"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, zero); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero payment: %v", err)
	}
	assertState(10003, 8002, 1, 0)

	for _, tc := range []struct {
		name  string
		input CardPaymentInput
	}{
		{"insufficient bank funds", func() CardPaymentInput {
			v := input
			v.Amount = "100.04"
			return v
		}()},
		{"payment exceeds liability", func() CardPaymentInput {
			v := input
			v.Amount = "80.03"
			return v
		}()},
		{"stale bank balance", func() CardPaymentInput {
			v := input
			v.ExpectedAccountBalanceMinor = "10002"
			return v
		}()},
		{"stale card revision", func() CardPaymentInput {
			v := input
			v.Revision++
			return v
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, tc.input); !errors.Is(err, ErrConflict) {
				t.Fatalf("payment: %v", err)
			}
			assertState(10003, 8002, 1, 0)
		})
	}
	invalid := input
	invalid.Amount = "20.001"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("fractional minor unit: %v", err)
	}
	var readerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('card-payment-reader@example.com','2020') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020')`, owner.WorkspaceID, readerID, identity.Member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := s.PayCard(ctx, reader, owner.WorkspaceID, card.ID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized payment: %v", err)
	}
	assertState(10003, 8002, 1, 0)

	paid, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || paid != preview {
		t.Fatalf("payment: %+v %v", paid, err)
	}
	assertState(8002, 6001, 2, 1)
	accountAfter, movements, err := s.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil || accountAfter.Revision != 2 || movements[1].AmountMinor != -2001 || movements[1].SourceType != "card_payment" {
		t.Fatalf("payment movement: %+v %+v %v", accountAfter, movements, err)
	}
	history, err := s.ListCardPayments(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || len(history) != 1 || history[0].AmountMinor != 2001 || history[0].AccountID != int64(account.ID) || history[0].Reference != "payment" {
		t.Fatalf("recorded payment: %+v %v", history, err)
	}
	staleBalance := input
	staleBalance.OperationKey = "stale-balance"
	staleBalance.Revision = 2
	staleBalance.ExpectedAccountRevision = "2"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, staleBalance); !errors.Is(err, ErrConflict) {
		t.Fatalf("previously reviewed bank balance: %v", err)
	}
	staleRevision := input
	staleRevision.OperationKey = "stale-revision"
	staleRevision.ExpectedAccountBalanceMinor = "8002"
	staleRevision.ExpectedAccountRevision = "2"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, staleRevision); !errors.Is(err, ErrConflict) {
		t.Fatalf("previously reviewed card revision: %v", err)
	}
	assertState(8002, 6001, 2, 1)
	other, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Other bank", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "other-bank"})
	if err != nil {
		t.Fatal(err)
	}
	out := TransferInput{AccountID: account.ID, DestinationAccountID: other.ID, Amount: "1.00", Locale: "en", EffectiveOn: "2021-01-01", OperationKey: "aba-out", ExpectedBalanceMinor: "8002", ExpectedRevision: "2", ExpectedDestinationBalanceMinor: "0", ExpectedDestinationRevision: "1"}
	if _, err := s.Transfer(ctx, actor, owner.WorkspaceID, out); err != nil {
		t.Fatal(err)
	}
	back := TransferInput{AccountID: other.ID, DestinationAccountID: account.ID, Amount: "1.00", Locale: "en", EffectiveOn: "2021-01-01", OperationKey: "aba-back", ExpectedBalanceMinor: "100", ExpectedRevision: "2", ExpectedDestinationBalanceMinor: "7902", ExpectedDestinationRevision: "3"}
	if _, err := s.Transfer(ctx, actor, owner.WorkspaceID, back); err != nil {
		t.Fatal(err)
	}
	extraMovements = 2
	staleAccountRevision := input
	staleAccountRevision.OperationKey = "stale-account-revision"
	staleAccountRevision.ExpectedAccountBalanceMinor = "8002"
	staleAccountRevision.ExpectedAccountRevision = "2"
	staleAccountRevision.Revision = 2
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, staleAccountRevision); !errors.Is(err, ErrConflict) {
		t.Fatalf("unchanged bank balance with stale revision: %v", err)
	}
	assertState(8002, 6001, 2, 1)
	changed := input
	changed.Amount = "20.02"
	if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed idempotency request: %v", err)
	}

	race := input
	race.Amount = "40.00"
	race.ExpectedAccountBalanceMinor = "8002"
	race.ExpectedAccountRevision = "4"
	race.Revision = 2
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		attempt := race
		attempt.OperationKey = key
		go func() {
			<-start
			_, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, attempt)
			results <- err
		}()
	}
	close(start)
	successes := 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("concurrent payment: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent successes: %d", successes)
	}
	assertState(4002, 2001, 3, 2)

	sameKey := input
	sameKey.Amount = "1.00"
	sameKey.ExpectedAccountBalanceMinor = "4002"
	sameKey.ExpectedAccountRevision = "5"
	sameKey.Revision = 3
	sameKey.OperationKey = "same-key-race"
	type paymentResult struct {
		preview CardPaymentPreview
		err     error
	}
	sameStart := make(chan struct{})
	sameResults := make(chan paymentResult, 2)
	for range 2 {
		go func() {
			<-sameStart
			result, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, sameKey)
			sameResults <- paymentResult{result, err}
		}()
	}
	close(sameStart)
	first, second := <-sameResults, <-sameResults
	if first.err != nil || second.err != nil || first.preview != second.preview || first.preview.CardAfter != 1901 {
		t.Fatalf("same-key payment race: %+v %+v", first, second)
	}
	assertState(3902, 1901, 4, 3)

	payoff := input
	payoff.Amount = "19.01"
	payoff.ExpectedAccountBalanceMinor = "3902"
	payoff.ExpectedAccountRevision = "6"
	payoff.Revision = 4
	payoff.OperationKey = "exact-payoff"
	if result, err := s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, payoff); err != nil || result.CardAfter != 0 || result.AccountAfter != 2001 {
		t.Fatalf("exact payoff: %+v %v", result, err)
	}
	assertState(2001, 0, 5, 4)

	// A fresh service must replay the original result even after later changes.
	replayed, err := NewService(db, auth).PayCard(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || replayed != paid {
		t.Fatalf("durable replay: %+v %v", replayed, err)
	}
	assertState(2001, 0, 5, 4)
}
