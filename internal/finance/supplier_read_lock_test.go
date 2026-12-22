package finance

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestFinanceReadsDoNotWaitForFeatureAdmissionPostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "finance-read-lock@example.com", Password: "long-enough-password", WorkspaceName: "Finance read lock"}, identity.AuditContext{})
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
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Bill", CategoryID: category.ID.String(), OperationKey: "read-lock-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2021-01-01", OpeningReference: "Opening", OperationKey: "read-lock-account"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "10.00", Currency: "USD", Locale: "en", StartOn: "2021-01-01", Reason: "Loan", OperationKey: "read-lock-debt"}); err != nil {
		t.Fatal(err)
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := auth.FeatureAvailableInTx(ctx, tx, owner.WorkspaceID, "transactions"); err != nil {
		t.Fatal(err)
	}

	assertReadDoesNotWaitForAdmissionLock(t, tx, "ListSuppliers", func() error {
		values, err := service.ListSuppliers(ctx, actor, owner.WorkspaceID, false)
		if err == nil && len(values) != 1 {
			return fmt.Errorf("suppliers=%d", len(values))
		}
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "GetSupplier", func() error {
		_, _, err := service.GetSupplier(ctx, actor, owner.WorkspaceID, supplier.ID)
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "ListPayables", func() error {
		values, err := service.ListPayables(ctx, actor, owner.WorkspaceID)
		if err == nil && len(values) != 1 {
			return fmt.Errorf("payables=%d", len(values))
		}
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "GetPayable", func() error {
		_, _, err := service.GetPayable(ctx, actor, owner.WorkspaceID, bill.ID)
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "PayableHistory", func() error {
		values, err := service.PayableHistory(ctx, actor, owner.WorkspaceID, bill.ID)
		if err == nil && len(values) != 1 {
			return fmt.Errorf("history=%d", len(values))
		}
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "ListAccounts", func() error {
		values, err := service.List(ctx, actor, owner.WorkspaceID, false, 1)
		if err == nil && len(values) != 1 {
			return fmt.Errorf("accounts=%d", len(values))
		}
		return err
	})
	assertReadDoesNotWaitForAdmissionLock(t, tx, "ListDebts", func() error {
		values, err := service.ListDebts(ctx, actor, owner.WorkspaceID)
		if err == nil && len(values) != 1 {
			return fmt.Errorf("debts=%d", len(values))
		}
		return err
	})
}

func assertReadDoesNotWaitForAdmissionLock(t *testing.T, tx *sql.Tx, name string, call func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	case <-time.After(2 * time.Second):
		_ = tx.Rollback()
		<-done
		t.Fatalf("%s blocked behind the managed-feature admission lock", name)
	}
}
