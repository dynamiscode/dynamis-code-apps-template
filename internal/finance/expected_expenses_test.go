package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestExpectedExpensesSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testExpectedExpenses(t, db, config.SQLite)
}

func TestExpectedExpensesPostgres(t *testing.T) {
	testExpectedExpenses(t, testdb.Postgres(t), config.Postgres)
}

func testExpectedExpenses(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "expected-expense@example.com", Password: "long-enough-password", WorkspaceName: "Expected expenses"}, identity.AuditContext{})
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
	input := ExpectedExpenseInput{SupplierID: supplier.ID, Concept: "Monthly supplies", Amount: "50.01", Currency: "USD", Locale: "en", DueOn: "2021-01-31", OperationKey: "forecast-create"}
	conversion := ExpectedExpenseConversion{Amount: "52.50", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", DocumentNumber: "INV-123", CategoryID: category.ID.String(), Classification: "variable", Reason: "Invoice received", OperationKey: "forecast-convert"}

	created, err := s.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.SupplierID != supplier.ID || created.Concept != input.Concept || created.AmountMinor != 5001 || created.Currency != "USD" || created.DueOn != input.DueOn || created.CreatedAt == "" || created.Status != "expected" || created.PayableID != nil {
		t.Fatalf("created forecast: %+v", created)
	}
	payables, err := s.ListPayables(ctx, actor, owner.WorkspaceID)
	if err != nil || len(payables) != 0 {
		t.Fatalf("forecast must not create payable: %+v %v", payables, err)
	}
	replayed, err := s.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, input)
	if err != nil || replayed.ID != created.ID {
		t.Fatalf("forecast replay: %+v %v", replayed, err)
	}
	changed := input
	changed.Amount = "50.02"
	if _, err := s.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed forecast replay: %v", err)
	}
	forecasts, err := s.ListExpectedExpenses(ctx, actor, owner.WorkspaceID)
	if err != nil || len(forecasts) != 1 || forecasts[0].ID != created.ID {
		t.Fatalf("forecast list after replay: %+v %v", forecasts, err)
	}

	for _, tc := range []struct {
		name string
		edit func(*ExpectedExpenseConversion)
	}{
		{"zero amount", func(v *ExpectedExpenseConversion) { v.Amount = "0" }},
		{"invalid due date", func(v *ExpectedExpenseConversion) { v.DueOn = "not-a-date" }},
		{"invalid classification", func(v *ExpectedExpenseConversion) { v.Classification = "other" }},
		{"invalid category", func(v *ExpectedExpenseConversion) { v.CategoryID = "0" }},
		{"missing operation key", func(v *ExpectedExpenseConversion) { v.OperationKey = "" }},
	} {
		t.Run("conversion "+tc.name, func(t *testing.T) {
			invalid := conversion
			invalid.OperationKey = "invalid-conversion-" + tc.name
			tc.edit(&invalid)
			if _, err := s.ReviewExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, invalid); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid conversion review: %v", err)
			}
		})
	}
	unchanged, err := s.GetExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID)
	if err != nil || unchanged.Status != "expected" || unchanged.PayableID != nil {
		t.Fatalf("failed conversion changed forecast: %+v %v", unchanged, err)
	}
	payables, err = s.ListPayables(ctx, actor, owner.WorkspaceID)
	if err != nil || len(payables) != 0 {
		t.Fatalf("failed conversion created payable: %+v %v", payables, err)
	}
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion); err == nil {
		t.Fatal("conversion without review succeeded")
	}
	token, err := s.ReviewExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion)
	if err != nil || token == "" {
		t.Fatalf("conversion review: %q %v", token, err)
	}
	conversion.ReviewToken = token
	var storedRaw int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND token=$2`, owner.WorkspaceID, token).Scan(&storedRaw); err != nil || storedRaw != 0 {
		t.Fatalf("raw review token persisted: count=%d err=%v", storedRaw, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE finance_expected_expense_reviews SET created_at=$1 WHERE workspace_id=$2 AND expected_expense_id=$3`, time.Now().UTC().Add(-16*time.Minute).Format(time.RFC3339Nano), owner.WorkspaceID, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion); !errors.Is(err, ErrConflict) {
		t.Fatalf("expired review accepted: %v", err)
	}
	token, err = s.ReviewExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion)
	if err != nil {
		t.Fatal(err)
	}
	conversion.ReviewToken = token
	var reviews int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND expected_expense_id=$2`, owner.WorkspaceID, created.ID).Scan(&reviews); err != nil || reviews != 1 {
		t.Fatalf("expired review not pruned: count=%d err=%v", reviews, err)
	}
	mismatched := conversion
	mismatched.Amount = "52.51"
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, mismatched); err == nil {
		t.Fatal("conversion with changed reviewed amount succeeded")
	}
	mismatched = conversion
	mismatched.ReviewToken = "invalid-review-token"
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, mismatched); err == nil {
		t.Fatal("conversion with invalid review token succeeded")
	}
	unchanged, err = s.GetExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID)
	if err != nil || unchanged.Status != "expected" || unchanged.PayableID != nil {
		t.Fatalf("rejected review changed forecast: %+v %v", unchanged, err)
	}
	payables, err = s.ListPayables(ctx, actor, owner.WorkspaceID)
	if err != nil || len(payables) != 0 {
		t.Fatalf("rejected review created payable: %+v %v", payables, err)
	}

	payable, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND expected_expense_id=$2`, owner.WorkspaceID, created.ID).Scan(&reviews); err != nil || reviews != 0 {
		t.Fatalf("completed review not pruned: count=%d err=%v", reviews, err)
	}
	if payable.ID == 0 || payable.SupplierID != supplier.ID || payable.CategoryID != category.ID || payable.AmountMinor != 5250 || payable.Currency != "USD" || payable.DueOn != conversion.DueOn || payable.EffectiveOn != conversion.EffectiveOn {
		t.Fatalf("converted payable: %+v", payable)
	}
	converted, err := s.GetExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID)
	if err != nil || converted.Status != "converted" || converted.PayableID == nil || *converted.PayableID != payable.ID {
		t.Fatalf("converted forecast: %+v %v", converted, err)
	}
	retry, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, conversion)
	if err != nil || retry.ID != payable.ID {
		t.Fatalf("conversion replay: %+v %v", retry, err)
	}
	changedConversion := conversion
	changedConversion.Amount = "52.51"
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, changedConversion); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed conversion replay: %v", err)
	}
	changedConversion = conversion
	changedConversion.OperationKey = "second-conversion"
	if _, err := s.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, created.ID, changedConversion); !errors.Is(err, ErrConflict) {
		t.Fatalf("second conversion: %v", err)
	}
	payables, err = s.ListPayables(ctx, actor, owner.WorkspaceID)
	if err != nil || len(payables) != 1 || payables[0].ID != payable.ID {
		t.Fatalf("payables after retries: %+v %v", payables, err)
	}
	var entries int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil || entries != 0 {
		t.Fatalf("forecast conversion recorded cash: %d %v", entries, err)
	}

	for _, tc := range []struct {
		name string
		edit func(*ExpectedExpenseInput)
	}{
		{"missing concept", func(v *ExpectedExpenseInput) { v.Concept = "" }},
		{"zero amount", func(v *ExpectedExpenseInput) { v.Amount = "0" }},
		{"invalid date", func(v *ExpectedExpenseInput) { v.DueOn = "not-a-date" }},
		{"missing operation key", func(v *ExpectedExpenseInput) { v.OperationKey = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := input
			invalid.OperationKey = "invalid-" + tc.name
			tc.edit(&invalid)
			if _, err := s.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid forecast: %v", err)
			}
		})
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email,created_at) VALUES ($1,$2) RETURNING id`, "expected-expense-denied@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES ($1,$2,$3,$4)`, owner.WorkspaceID, user, identity.Member, now); err != nil {
		t.Fatal(err)
	}
	denied := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := s.ListExpectedExpenses(ctx, denied, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized list: %v", err)
	}
	if _, err := s.GetExpectedExpense(ctx, denied, owner.WorkspaceID, created.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized detail: %v", err)
	}
	if _, err := s.CreateExpectedExpense(ctx, denied, owner.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized create: %v", err)
	}
	if _, err := s.ReviewExpectedExpense(ctx, denied, owner.WorkspaceID, created.ID, conversion); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized conversion review: %v", err)
	}
	if _, err := s.ConvertExpectedExpense(ctx, denied, owner.WorkspaceID, created.ID, conversion); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized conversion: %v", err)
	}

	pendingInput := input
	pendingInput.Concept = "Pending forecast"
	pendingInput.OperationKey = "forecast-pending"
	pending, err := s.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, pendingInput)
	if err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Expected []struct {
			ID          int64           `json:"id"`
			Status      string          `json:"status"`
			PayableID   *int64          `json:"payableId"`
			CreatedBy   identity.UserID `json:"createdBy"`
			Concept     string          `json:"concept"`
			AmountMinor int64           `json:"amountMinor,string"`
			SupplierID  string          `json:"supplierId"`
		} `json:"financeExpectedExpenses"`
		Payables []struct {
			ID             int64  `json:"id"`
			DocumentNumber string `json:"documentNumber"`
			Classification string `json:"classification"`
			SupplierID     string `json:"supplierId"`
		} `json:"financePayables"`
	}
	if err := json.Unmarshal(document, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Expected) != 2 {
		t.Fatalf("exported forecasts: %+v", exported.Expected)
	}
	first, second := exported.Expected[0], exported.Expected[1]
	if first.ID != created.ID || first.Status != "converted" || first.PayableID == nil || *first.PayableID != payable.ID || first.CreatedBy != owner.UserID || first.Concept != input.Concept || first.AmountMinor != 5001 {
		t.Fatalf("exported converted forecast: %+v", first)
	}
	if second.ID != pending.ID || second.Status != "expected" || second.PayableID != nil || second.CreatedBy != owner.UserID || second.Concept != pendingInput.Concept {
		t.Fatalf("exported pending forecast: %+v", second)
	}
	if len(exported.Payables) != 1 || exported.Payables[0].ID != payable.ID || exported.Payables[0].DocumentNumber != conversion.DocumentNumber || exported.Payables[0].Classification != conversion.Classification {
		t.Fatalf("exported payable: %+v", exported.Payables)
	}
	for _, secret := range []string{input.OperationKey, pendingInput.OperationKey, conversion.OperationKey, conversion.ReviewToken} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("export disclosed operation key or review token %q", secret)
		}
	}
	limited := portability.NewService(db, driver, auth, 1, 4<<20, nil)
	limited.AddSource(s)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("limited export: %d bytes %v", len(partial), err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := s.ExportSection(ctx, tx, denied, owner.WorkspaceID, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, ok := sections["financeExpectedExpenses"]; ok {
		t.Fatalf("unauthorized export exposed forecasts: %+v", sections["financeExpectedExpenses"])
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	limitedSections, count, err := s.exportExpectedExpenses(ctx, tx, actor, owner.WorkspaceID, map[string]any{}, 0, 2)
	if err != nil || count != 2 || limitedSections != nil {
		tx.Rollback()
		t.Fatalf("forecast export limit: %+v %d %v", limitedSections, count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	report, err := s.Report(ctx, actor, owner.WorkspaceID, "2021-02-01")
	if err != nil || len(report.Currencies) != 1 || len(report.Currencies[0].Payables.Sources) != 1 {
		t.Fatalf("position report: %+v %v", report, err)
	}
	source := report.Currencies[0].Payables.Sources[0]
	if source.ID != strconv.FormatInt(payable.ID, 10) || source.AmountMinor != 5250 || source.DocumentNumber != conversion.DocumentNumber || source.Classification != conversion.Classification {
		t.Fatalf("position payable source: %+v", source)
	}
}
