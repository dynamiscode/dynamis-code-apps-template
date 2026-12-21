package finance

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestExpectedExpensesConcurrentSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "concurrent.db"), MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testExpectedExpenseConcurrentConversions(t, db, config.SQLite)
}

func TestExpectedExpensesConcurrentPostgres(t *testing.T) {
	testExpectedExpenseConcurrentConversions(t, testdb.Postgres(t), config.Postgres)
}

func testExpectedExpenseConcurrentConversions(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "forecast-race@example.com", Password: "long-enough-password", WorkspaceName: "Forecast race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expenses", false)
	if err != nil {
		t.Fatal(err)
	}

	for _, competing := range []bool{false, true} {
		name := "duplicate"
		if competing {
			name = "competing"
		}
		t.Run(name, func(t *testing.T) {
			forecast, err := service.CreateExpectedExpense(ctx, actor, owner.WorkspaceID, ExpectedExpenseInput{SupplierID: supplier.ID, Concept: "Concurrent bill", Amount: "10.00", Currency: "USD", Locale: "en", DueOn: "2021-01-31", OperationKey: name + "-forecast"})
			if err != nil {
				t.Fatal(err)
			}
			first := ExpectedExpenseConversion{Amount: "10.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", DocumentNumber: name + "-document", CategoryID: category.ID.String(), Classification: "fixed", Reason: "Historical bill", OperationKey: name + "-conversion-a"}
			first.ReviewToken, err = service.ReviewExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID, first)
			if err != nil {
				t.Fatal(err)
			}
			second := first
			if competing {
				second.OperationKey = name + "-conversion-b"
				second.Amount = "12.00"
				second.ReviewToken, err = service.ReviewExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID, second)
				if err != nil {
					t.Fatal(err)
				}
			}
			inputs := [2]ExpectedExpenseConversion{first, second}
			var results [2]Payable
			var errs [2]error
			var wg sync.WaitGroup
			ready := make(chan struct{}, 2)
			start := make(chan struct{})
			for i := range inputs {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					ready <- struct{}{}
					<-start
					results[i], errs[i] = service.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID, inputs[i])
				}(i)
			}
			<-ready
			<-ready
			close(start)
			wg.Wait()
			winner := 0
			if competing {
				if errs[0] != nil && errs[1] == nil {
					winner = 1
				}
				if errs[winner] != nil || !errors.Is(errs[1-winner], ErrConflict) {
					t.Fatalf("competing conversions: %+v, %v", results, errs)
				}
			} else if errs[0] != nil || errs[1] != nil || results[0].ID == 0 || results[0].ID != results[1].ID {
				t.Fatalf("duplicate conversions: %+v, %v", results, errs)
			}
			retry, err := service.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID, inputs[winner])
			if err != nil || retry.ID != results[winner].ID {
				t.Fatalf("winner retry: %+v, %v", retry, err)
			}
			if competing {
				if _, err = service.ConvertExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID, inputs[1-winner]); !errors.Is(err, ErrConflict) {
					t.Fatalf("loser retry: %v", err)
				}
			}
			stored, err := service.GetExpectedExpense(ctx, actor, owner.WorkspaceID, forecast.ID)
			if err != nil || stored.PayableID == nil || *stored.PayableID != results[winner].ID || stored.Status != "converted" {
				t.Fatalf("forecast link: %+v, %v", stored, err)
			}
			var bills, revisions, operations int
			if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM finance_payables WHERE workspace_id=$1 AND document_number=$2),(SELECT COUNT(*) FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$3),(SELECT COUNT(*) FROM finance_expected_expense_operations WHERE workspace_id=$1 AND expected_expense_id=$4 AND payable_id IS NOT NULL)`, owner.WorkspaceID, first.DocumentNumber, results[winner].ID, forecast.ID).Scan(&bills, &revisions, &operations); err != nil {
				t.Fatal(err)
			}
			if bills != 1 || revisions != 1 || operations != 1 {
				t.Fatalf("partial or duplicate conversion: bills=%d revisions=%d operations=%d", bills, revisions, operations)
			}
		})
	}
}
