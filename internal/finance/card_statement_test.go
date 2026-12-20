package finance

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardStatementsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardStatements(t, db, config.SQLite)
}

func TestCardStatementsPostgres(t *testing.T) {
	testCardStatements(t, testdb.Postgres(t), config.Postgres)
}

func testCardStatements(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-statements@example.com", Password: "long-enough-password", WorkspaceName: "Statements"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Card fees", false)
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Card", Currency: "USD", Amount: "100.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	input := CardStatementInput{StatementOn: "2021-01-01", IssuerBalance: "100.00", AvailableCredit: "250.00", AnnualRate: "12.5", MinimumPayment: "5.00", DueOn: "2021-02-01", Reference: "First statement", OperationKey: "statement-1", Locale: "en", Revision: card.Revision}

	for _, tc := range []struct {
		name   string
		change func(*CardStatementInput)
	}{
		{"malformed date", func(i *CardStatementInput) { i.StatementOn = "2021-02-30" }},
		{"before opening", func(i *CardStatementInput) { i.StatementOn = "2019-12-31" }},
		{"future date", func(i *CardStatementInput) { i.StatementOn = "9999-01-01"; i.DueOn = "" }},
		{"due before statement", func(i *CardStatementInput) { i.DueOn = "2020-12-31" }},
		{"negative credit", func(i *CardStatementInput) { i.AvailableCredit = "-1.00" }},
		{"matching with adjustment", func(i *CardStatementInput) { i.AdjustmentType = "fee"; i.Reason = "Fee" }},
		{"negative fee", func(i *CardStatementInput) { i.IssuerBalance = "95.00"; i.AdjustmentType = "fee"; i.Reason = "Fee" }},
		{"negative interest", func(i *CardStatementInput) {
			i.IssuerBalance = "95.00"
			i.AdjustmentType = "interest"
			i.Reason = "Interest"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := input
			tc.change(&invalid)
			if _, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, invalid); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("preview: %v", err)
			}
		})
	}
	for _, tc := range []struct {
		issuer     string
		difference int64
	}{{"105.00", 500}, {"95.00", -500}} {
		mismatch := input
		mismatch.IssuerBalance = tc.issuer
		mismatch.OperationKey = "unclassified-" + tc.issuer
		result, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, mismatch)
		if err != nil || result.CalculatedBalance != 10000 || result.Difference != tc.difference {
			t.Fatalf("unclassified mismatch %s preview: %+v %v", tc.issuer, result, err)
		}
		if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, mismatch); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unclassified mismatch %s confirm: %v", tc.issuer, err)
		}
	}
	preview, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || preview.CalculatedBalance != 10000 || preview.IssuerBalance != 10000 || preview.Difference != 0 || preview.AvailableCredit != 25000 || preview.MinimumPayment == nil || *preview.MinimumPayment != 500 || preview.Currency != "USD" || preview.AnnualRate != "12.5" || preview.DueOn != "2021-02-01" {
		t.Fatalf("matching preview: %+v %v", preview, err)
	}
	history, err := s.ListCardStatements(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || len(history) != 0 {
		t.Fatalf("preview changed history: %+v %v", history, err)
	}
	detail, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.Revision != 1 || detail.CurrentLiabilityMinor != 10000 {
		t.Fatalf("preview changed card: %+v %v", detail, err)
	}
	confirmed, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || !reflect.DeepEqual(confirmed, preview) {
		t.Fatalf("confirm: %+v %v", confirmed, err)
	}
	replay, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, input)
	if err != nil || !reflect.DeepEqual(replay, confirmed) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	changed := input
	changed.AvailableCredit = "249.00"
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	stale := input
	stale.OperationKey = "stale-revision"
	stale.StatementOn = "2021-02-01"
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	stale.Revision = 2
	stale.StatementOn = "2020-12-31"
	if _, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale date: %v", err)
	}

	for _, date := range []string{"2020-12-31", "2021-01-01"} {
		correction := CardCorrectionInput{Amount: "90.00", Locale: "en", EffectiveOn: date, Reason: "Correct balance", Revision: 2, OperationKey: "blocked-" + date}
		if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); !errors.Is(err, ErrConflict) {
			t.Fatalf("correction on %s: %v", date, err)
		}
	}

	positive := CardStatementInput{StatementOn: "2021-02-01", IssuerBalance: "105.00", AvailableCredit: "245.00", Reference: "Fee statement", AdjustmentType: "fee", CategoryID: int64(category.ID), Classification: "variable", Reason: "Issuer fee", OperationKey: "statement-2", Locale: "en", Revision: 2}
	for _, kind := range []string{"fee", "interest", "charge_correction"} {
		candidate := positive
		candidate.AdjustmentType = kind
		if kind == "charge_correction" {
			candidate.CategoryID = 0
			candidate.Classification = ""
		}
		result, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, candidate)
		if err != nil || result.CalculatedBalance != 10000 || result.Difference != 500 {
			t.Fatalf("positive %s: %+v %v", kind, result, err)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*CardStatementInput)
	}{
		{"reason", func(i *CardStatementInput) { i.Reason = "" }},
		{"category", func(i *CardStatementInput) { i.CategoryID = 0 }},
		{"classification", func(i *CardStatementInput) { i.Classification = "" }},
	} {
		incomplete := positive
		tc.change(&incomplete)
		incomplete.OperationKey = "missing-" + tc.name
		result, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, incomplete)
		if err != nil || result.Difference != 500 {
			t.Fatalf("missing %s preview: %+v %v", tc.name, result, err)
		}
		if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, incomplete); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("missing %s confirm: %v", tc.name, err)
		}
	}
	limitedToken, err := auth.CreateAPIToken(ctx, actor, "card without categories", []identity.Permission{"finance_accounts:read", "finance_accounts:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, limitedToken.Secret, "finance_accounts:update", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	control := positive
	control.CategoryID = 0
	control.Classification = ""
	if _, err := s.PreviewCardStatement(ctx, limited, owner.WorkspaceID, card.ID, control); err != nil {
		t.Fatalf("unclassified preview without category permission: %v", err)
	}
	if _, err := s.PreviewCardStatement(ctx, limited, owner.WorkspaceID, card.ID, positive); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("inaccessible category preview: %v", err)
	}
	if _, err := s.ConfirmCardStatement(ctx, limited, owner.WorkspaceID, card.ID, positive); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("inaccessible category confirm: %v", err)
	}
	otherWorkspace, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other statements"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, otherWorkspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherCategory, err := transactions.NewService(db, auth).ChangeCategory(ctx, otherActor, otherWorkspace, 0, "Other fees", false)
	if err != nil {
		t.Fatal(err)
	}
	foreign := positive
	foreign.CategoryID = int64(otherCategory.ID)
	foreign.OperationKey = "foreign-category"
	if _, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, foreign); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign category preview: %v", err)
	}
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, foreign); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign category confirm: %v", err)
	}
	feeConfirmed, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, positive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, category.ID, "Card fees", true); err != nil {
		t.Fatal(err)
	}
	feeReplay, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, positive)
	if err != nil || !reflect.DeepEqual(feeReplay, feeConfirmed) {
		t.Fatalf("archived category replay: %+v %v", feeReplay, err)
	}
	archived := positive
	archived.OperationKey = "archived-category-fresh"
	archived.StatementOn = "2021-03-01"
	archived.IssuerBalance = "110.00"
	archived.Revision = 3
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, archived); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("fresh statement with archived category: %v", err)
	}
	archivedHistory, err := s.ListCardStatements(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || len(archivedHistory) != 2 {
		t.Fatalf("archived category changed history: %+v %v", archivedHistory, err)
	}
	beforeFee, err := s.Report(ctx, actor, owner.WorkspaceID, "2021-01-31")
	if err != nil || len(beforeFee.Currencies) != 1 || len(beforeFee.Currencies[0].CardExpenses) != 0 {
		t.Fatalf("position before fee: %+v %v", beforeFee, err)
	}
	feeReport, err := s.Report(ctx, actor, owner.WorkspaceID, "2021-02-01")
	if err != nil || len(feeReport.Currencies) != 1 || len(feeReport.Currencies[0].CardExpenses) != 1 {
		t.Fatalf("fee position: %+v %v", feeReport, err)
	}
	fee := feeReport.Currencies[0].CardExpenses[0]
	if fee.AmountMinor != 500 || fee.CategoryID != category.ID.String() || fee.CategoryName != "Card fees" || fee.Classification != "variable" || fee.AdjustmentType != "fee" || fee.EffectiveOn != "2021-02-01" || len(feeReport.Currencies[0].Expenses) != 0 {
		t.Fatalf("fee classification or allocation: %+v", feeReport.Currencies[0])
	}
	negative := CardStatementInput{StatementOn: "2021-03-01", IssuerBalance: "98.00", AvailableCredit: "252.00", Reference: "Correction statement", AdjustmentType: "charge_correction", Reason: "Issuer reversal", OperationKey: "statement-3", Locale: "en", Revision: 3}
	result, err := s.PreviewCardStatement(ctx, actor, owner.WorkspaceID, card.ID, negative)
	if err != nil || result.CalculatedBalance != 10500 || result.IssuerBalance != 9800 || result.Difference != -700 {
		t.Fatalf("negative correction: %+v %v", result, err)
	}
	if _, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, negative); err != nil {
		t.Fatal(err)
	}
	detail, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.CurrentLiabilityMinor != 9800 || detail.Revision != 4 {
		t.Fatalf("adjusted liability: %+v %v", detail, err)
	}
	history, err = s.ListCardStatements(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || len(history) != 3 {
		t.Fatalf("history: %+v %v", history, err)
	}
	if history[0].CalculatedBalance != 10000 || history[0].IssuerBalance != 10000 || history[0].Difference != 0 || history[0].Reference != "First statement" || history[1].Difference != 500 || history[2].Difference != -700 {
		t.Fatalf("immutable history: %+v", history)
	}

	correction := CardCorrectionInput{Amount: "90.00", Locale: "en", EffectiveOn: "2021-03-02", Reason: "Later correction", Revision: 4, OperationKey: "later-correction"}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err != nil {
		t.Fatalf("later correction: %v", err)
	}
	after, err := s.ListCardStatements(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || !reflect.DeepEqual(after, history) {
		t.Fatalf("history changed after correction: %+v %v", after, err)
	}

	token, err := auth.CreateAPIToken(ctx, actor, "statement reader", []identity.Permission{"finance_accounts:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := auth.AuthenticateAPIToken(ctx, token.Secret, "finance_accounts:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	denied := negative
	denied.OperationKey = "denied"
	denied.Revision = 5
	if _, err := s.PreviewCardStatement(ctx, reader, owner.WorkspaceID, card.ID, denied); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied preview: %v", err)
	}
	if _, err := s.ConfirmCardStatement(ctx, reader, owner.WorkspaceID, card.ID, denied); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied confirm: %v", err)
	}

	raceCard, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Race card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "race-card"})
	if err != nil {
		t.Fatal(err)
	}
	race := CardStatementInput{StatementOn: "2021-01-01", IssuerBalance: "10.00", AvailableCredit: "20.00", Reference: "Race", OperationKey: "race-1", Locale: "en", Revision: raceCard.Revision}
	other := race
	other.OperationKey = "race-2"
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, attempt := range []CardStatementInput{race, other} {
		go func(in CardStatementInput) {
			<-start
			_, e := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, raceCard.ID, in)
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
			t.Fatalf("concurrent confirm: %v", e)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent successes: %d", successes)
	}
	raceHistory, err := s.ListCardStatements(ctx, actor, owner.WorkspaceID, raceCard.ID)
	if err != nil || len(raceHistory) != 1 {
		t.Fatalf("concurrent history: %+v %v", raceHistory, err)
	}

	bank, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Statement bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "statement-bank"})
	if err != nil {
		t.Fatal(err)
	}
	payment := CardPaymentInput{AccountID: int64(bank.ID), Amount: "2.00", Locale: "en", EffectiveOn: "2021-01-01", Reference: "Payment", Reason: "Historical", OperationKey: "boundary-payment", ExpectedAccountBalanceMinor: "10000", ExpectedAccountRevision: "1", Revision: 2}
	for _, date := range []string{"2020-12-31", "2021-01-01"} {
		payment.EffectiveOn = date
		if _, err := s.PayCard(ctx, actor, owner.WorkspaceID, raceCard.ID, payment); !errors.Is(err, ErrConflict) {
			t.Fatalf("payment on %s after statement: %v", date, err)
		}
	}
	payment.EffectiveOn = "2021-01-02"
	if result, err := s.PayCard(ctx, actor, owner.WorkspaceID, raceCard.ID, payment); err != nil || result.CardAfter != 800 || result.AccountAfter != 9800 {
		t.Fatalf("payment after statement: %+v %v", result, err)
	}
	paymentHistory, err := s.ListCardPayments(ctx, actor, owner.WorkspaceID, raceCard.ID)
	if err != nil || len(paymentHistory) != 1 || paymentHistory[0].EffectiveOn != "2021-01-02" {
		t.Fatalf("boundary payment history: %+v %v", paymentHistory, err)
	}

	concurrentCard, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Payment race card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "payment-race-card"})
	if err != nil {
		t.Fatal(err)
	}
	concurrentPayment := payment
	concurrentPayment.OperationKey = "payment-statement-race"
	concurrentPayment.EffectiveOn = "2021-02-01"
	concurrentPayment.ExpectedAccountBalanceMinor = "9800"
	concurrentPayment.ExpectedAccountRevision = "2"
	concurrentPayment.Revision = 1
	concurrentStatement := CardStatementInput{StatementOn: "2021-02-01", IssuerBalance: "10.00", AvailableCredit: "20.00", Reference: "Race", OperationKey: "statement-payment-race", Locale: "en", Revision: 1}
	concurrentStart := make(chan struct{})
	concurrentResults := make(chan error, 2)
	go func() {
		<-concurrentStart
		_, err := s.PayCard(ctx, actor, owner.WorkspaceID, concurrentCard.ID, concurrentPayment)
		concurrentResults <- err
	}()
	go func() {
		<-concurrentStart
		_, err := s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, concurrentCard.ID, concurrentStatement)
		concurrentResults <- err
	}()
	close(concurrentStart)
	successes = 0
	for range 2 {
		err := <-concurrentResults
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("payment versus statement race: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("payment versus statement successes: %d", successes)
	}
	concurrentPayments, err := s.ListCardPayments(ctx, actor, owner.WorkspaceID, concurrentCard.ID)
	if err != nil {
		t.Fatal(err)
	}
	concurrentStatements, err := s.ListCardStatements(ctx, actor, owner.WorkspaceID, concurrentCard.ID)
	if err != nil || len(concurrentPayments)+len(concurrentStatements) != 1 {
		t.Fatalf("payment versus statement history: %+v %+v %v", concurrentPayments, concurrentStatements, err)
	}
	concurrentDetail, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, concurrentCard.ID)
	if err != nil || concurrentDetail.Revision != 2 || concurrentDetail.CurrentLiabilityMinor != 1000-int64(len(concurrentPayments))*200 {
		t.Fatalf("payment versus statement card: %+v %v", concurrentDetail, err)
	}
	bankAfter, _, err := s.Get(ctx, actor, owner.WorkspaceID, bank.ID)
	if err != nil || bankAfter.BalanceMinor != 9800-int64(len(concurrentPayments))*200 {
		t.Fatalf("payment versus statement bank: %+v %v", bankAfter, err)
	}
}
