package transactions

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestSummaryExactSQLite(t *testing.T) {
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testSummaryExact(t, db, config.SQLite)
}

func TestSummaryExactPostgres(t *testing.T) {
	testSummaryExact(t, testdb.Postgres(t), config.Postgres)
}

func testSummaryExact(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "summary@example.com", Password: "long-enough-password", WorkspaceName: "Summary"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	ws := owner.WorkspaceID
	if err := currency.NewService(db, auth).SetCurrencies(ctx, actor, ws, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	category, err := s.ChangeCategory(ctx, actor, ws, 0, "Refunds", false)
	if err != nil {
		t.Fatal(err)
	}
	create := func(input Input) Entry {
		t.Helper()
		entry, err := s.Create(ctx, actor, ws, input)
		if err != nil {
			t.Fatalf("create %q (%s %s %d refund=%d cat=%v): %v", input.Description, input.Direction, input.Currency, input.AmountMinor, input.RefundOfEntryID, input.CategoryID, err)
		}
		return entry
	}
	receipt := create(Input{Description: "Receipt", Direction: "in", AmountMinor: 1000, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-10"})
	create(Input{Description: "Sale", Direction: "in", AmountMinor: 250, Currency: "USD", PaymentMethod: "card", OccurredOn: "2024-01-10"})
	create(Input{Description: "Coffee", Direction: "out", AmountMinor: 300, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-10"})
	create(Input{Description: "EUR sale", Direction: "in", AmountMinor: 700, Currency: "EUR", PaymentMethod: "cash", OccurredOn: "2024-01-05"})
	create(Input{Description: "EUR coffee", Direction: "out", AmountMinor: 400, Currency: "EUR", PaymentMethod: "cash", OccurredOn: "2024-01-05"})
	voided := create(Input{Description: "Mistake", Direction: "out", AmountMinor: 999, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-10"})
	create(Input{Description: "Refund", Direction: "out", AmountMinor: 200, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-10", CategoryID: &category.ID, RefundOfEntryID: receipt.ID})
	if _, err := s.Void(ctx, actor, ws, voided.ID, "mistake", "non_refund"); err != nil {
		t.Fatal(err)
	}

	// ListPage still returns the voided row (total 7); Summary excludes it,
	// while the active refund counts in its own (out) direction.
	if _, total, err := s.ListPage(ctx, actor, ws, ListFilter{Page: 1}); err != nil || total != 7 {
		t.Fatalf("list total = %d, %v", total, err)
	}
	got, err := s.Summary(ctx, actor, ws, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	want := []SummaryRow{
		{Currency: "EUR", Direction: "in", Count: 1, AmountMinor: 700},
		{Currency: "EUR", Direction: "out", Count: 1, AmountMinor: 400},
		{Currency: "USD", Direction: "in", Count: 2, AmountMinor: 1250},
		{Currency: "USD", Direction: "out", Count: 2, AmountMinor: 500},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	got, err = s.Summary(ctx, actor, ws, ListFilter{Direction: "out"})
	if err != nil {
		t.Fatalf("filtered summary = %+v, %v", got, err)
	}
	wantOut := []SummaryRow{want[1], want[3]}
	if !reflect.DeepEqual(got, wantOut) {
		t.Fatalf("direction summary = %+v, want %+v", got, wantOut)
	}
	if got, err = s.Summary(ctx, actor, ws, ListFilter{From: "2024-01-06"}); err != nil || !reflect.DeepEqual(got, want[2:]) {
		t.Fatalf("from summary = %+v, %v", got, err)
	}
	if _, err := s.Summary(ctx, actor, ws, ListFilter{Direction: "sideways"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid direction err = %v", err)
	}
}

func TestSummaryConcealmentParity(t *testing.T) {
	ctx := context.Background()

	// transactions:read without currencies:read: entries mask currency and
	// the summary is empty, never a cross-currency lump.
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read"},
	})
	if _, err := service.Create(ctx, owner, actor.WorkspaceID, Input{Description: "Sale", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	entries, _, err := service.ListPage(ctx, actor, actor.WorkspaceID, ListFilter{Page: 1})
	if err != nil || len(entries) != 1 || entries[0].Currency != "" {
		t.Fatalf("masked entries = %+v, %v", entries, err)
	}
	summary, err := service.Summary(ctx, actor, actor.WorkspaceID, ListFilter{})
	if err != nil || summary == nil || len(summary) != 0 {
		t.Fatalf("concealed summary = %+v, %v", summary, err)
	}

	// Own-only read plan: summary sees only the actor's own entries.
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	service, _, owner, actor, _ = transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read", Conditions: own},
		{Permission: "transactions:create"},
		{Permission: "currencies:read"},
		{Permission: "payment_methods:read"},
	})
	ws := actor.WorkspaceID
	if _, err := service.Create(ctx, owner, ws, Input{Description: "Theirs", Direction: "in", AmountMinor: 1000, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, actor, ws, Input{Description: "Mine", Direction: "in", AmountMinor: 250, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	summary, err = service.Summary(ctx, actor, ws, ListFilter{})
	want := []SummaryRow{{Currency: "USD", Direction: "in", Count: 1, AmountMinor: 250}}
	if err != nil || !reflect.DeepEqual(summary, want) {
		t.Fatalf("own summary = %+v, %v", summary, err)
	}
}
