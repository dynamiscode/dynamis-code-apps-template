package transactions

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestOnboardingTransactionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	exerciseOnboardingTransaction(t, db, config.SQLite)
}

func TestOnboardingTransactionPostgres(t *testing.T) {
	exerciseOnboardingTransaction(t, testdb.Postgres(t), config.Postgres)
}

func exerciseOnboardingTransaction(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "onboarding@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, driver, auth, 50)
	transactionService := NewService(db, auth)
	clientService.SetOnboardingPaymentSource(transactionService)
	client, err := clientService.Create(ctx, actor, boot.WorkspaceID, clients.Input{DisplayName: "Evidence client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := transactionService.Create(ctx, actor, boot.WorkspaceID, Input{Description: "Receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", ClientID: &client.ID})
	if err != nil {
		t.Fatal(err)
	}
	other, err := clientService.Create(ctx, actor, boot.WorkspaceID, clients.Input{DisplayName: "Other client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := clientService.ChangeOnboarding(ctx, actor, boot.WorkspaceID, other.ID, clients.OnboardingInput{Action: "payment", EvidenceType: "transaction", EvidenceReference: receipt.ID.String()}, identity.AuditContext{}); !errors.Is(err, clients.ErrOnboardingBlocked) {
		t.Fatalf("another client's receipt: %v", err)
	}
	for _, input := range []clients.OnboardingInput{
		{Action: "agreement", EvidenceType: "external", EvidenceReference: "agreement"},
		{Action: "payment", EvidenceType: "transaction", EvidenceReference: receipt.ID.String()},
		{Action: "activate"},
	} {
		if err := clientService.ChangeOnboarding(ctx, actor, boot.WorkspaceID, client.ID, input, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := transactionService.Void(ctx, actor, boot.WorkspaceID, receipt.ID, "Entered twice", "non_refund"); err != nil {
		t.Fatal(err)
	}
	state, err := clientService.Onboarding(ctx, actor, boot.WorkspaceID, client.ID)
	if err != nil || state.Status != "needs_review" || state.Payment {
		t.Fatalf("voided receipt: %+v %v", state, err)
	}
	if err := clientService.ChangeOnboarding(ctx, actor, boot.WorkspaceID, client.ID, clients.OnboardingInput{Action: "welcome"}, identity.AuditContext{}); err == nil {
		t.Fatal("step allowed after receipt void")
	}
}
