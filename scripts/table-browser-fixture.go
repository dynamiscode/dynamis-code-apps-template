// Command table-browser-fixture seeds only the disposable database created by table-browser-fixture.mjs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func main() {
	if err := seed(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func seed() error {
	ctx := context.Background()
	if os.Getenv("SQLITE_PATH") == "" || os.Getenv("STORAGE_LOCAL_PATH") == "" {
		return fmt.Errorf("fixture database and storage paths are required")
	}
	if !filepath.IsAbs(os.Getenv("SQLITE_PATH")) {
		return fmt.Errorf("fixture database must use an absolute filesystem path")
	}
	if !filepath.IsAbs(os.Getenv("STORAGE_LOCAL_PATH")) {
		return fmt.Errorf("fixture storage must use an absolute filesystem path")
	}
	if _, err := os.Lstat(os.Getenv("SQLITE_PATH")); !os.IsNotExist(err) {
		return fmt.Errorf("fixture database must not exist")
	}
	if err := os.Mkdir(os.Getenv("STORAGE_LOCAL_PATH"), 0o700); err != nil {
		return fmt.Errorf("fixture storage must not exist: %w", err)
	}
	file, err := os.OpenFile(os.Getenv("SQLITE_PATH"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("fixture database must not exist: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close fixture database: %w", err)
	}
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: os.Getenv("SQLITE_PATH"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		return err
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		return err
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@table.invalid", Password: "table-fixture-password", WorkspaceName: "Table fixture"}, identity.AuditContext{})
	if err != nil {
		return err
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		return err
	}
	actor.AuthMethod = "local"
	var member identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO ai_conversations (workspace_id, author_user_id, title, created_at, updated_at, last_activity_at) VALUES (?, ?, 'Fixture conversation', ?, ?, ?)`, owner.WorkspaceID, owner.UserID, now, now, now); err != nil {
		return err
	}
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, email_verified_at, ? FROM users WHERE id = ? RETURNING id`, "member@table.invalid", now, owner.UserID).Scan(&member); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, owner.WorkspaceID, member, now); err != nil {
		return err
	}
	grants := `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"engagement_stages:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"engagements:update","Conditions":["assigned_to_current_member"]},{"Permission":"currencies:read"},{"Permission":"transactions:read","Conditions":["created_by_current_member"]},{"Permission":"files:read"},{"Permission":"catalog_entries:read"},{"Permission":"prices:read"}]`
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'table-restricted', 1, 'Table restricted', '[]', ?)`, owner.WorkspaceID, grants); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'table-restricted' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, member); err != nil {
		return err
	}
	cs := clients.NewService(db, config.SQLite, auth, 10)
	es := engagement.NewService(db, config.SQLite, auth)
	ts := transactions.NewService(db, auth)
	cat := catalog.NewService(db, auth, nil)
	stages := make([]engagement.Stage, 0, 2)
	for _, name := range []string{"Open visible", "Open hidden"} {
		s, e := es.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: name, Kind: "open"}, identity.AuditContext{})
		if e != nil {
			return e
		}
		stages = append(stages, s)
	}
	var closingClient int64
	for i := 1; i <= 26; i++ {
		c, e := cs.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: fmt.Sprintf("Fixture client %02d", i)}, identity.AuditContext{})
		if e != nil {
			return e
		}
		if i == 1 {
			closingClient = int64(c.ID)
		}
		visible := i <= 13
		stage := stages[1]
		if visible {
			stage = stages[0]
			if _, e = db.Exec(`UPDATE clients SET created_by_user_id = ? WHERE id = ?`, member, c.ID); e != nil {
				return e
			}
		}
		item, e := es.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: fmt.Sprintf("Fixture engagement %02d", i), ClientID: c.ID, StageID: stage.ID}, identity.AuditContext{})
		if e != nil {
			return e
		}
		if visible {
			if e = es.SetAssignee(ctx, actor, owner.WorkspaceID, item.ID, member, identity.AuditContext{}); e != nil {
				return e
			}
		}
		direction, method := "out", "transfer"
		if visible {
			direction, method = "in", "cash"
		}
		tx, e := ts.Create(ctx, actor, owner.WorkspaceID, transactions.Input{Description: fmt.Sprintf("Fixture transaction %02d", i), Direction: direction, AmountMinor: int64(i * 100), Currency: "USD", PaymentMethod: method})
		if e != nil {
			return e
		}
		if visible {
			if _, e = db.Exec(`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, member, tx.ID); e != nil {
				return e
			}
		}
		duration := 30
		if _, e = cat.Create(ctx, actor, owner.WorkspaceID, fmt.Sprintf("Fixture service %02d", i), &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}}); e != nil {
			return e
		}
	}
	if os.Getenv("MONEY_FIXTURE") == "1" {
		if err := currency.NewService(db, auth).SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
			return fmt.Errorf("fixture currencies: %w", err)
		}
	}
	if err := seedClosing(ctx, finance.NewService(db, auth), ts, actor, owner.WorkspaceID, closingClient); err != nil {
		return fmt.Errorf("closing fixture: %w", err)
	}
	store, err := files.NewStore(ctx, config.Storage{LocalPath: os.Getenv("STORAGE_LOCAL_PATH")}, nil)
	if err != nil {
		return err
	}
	fileService := files.NewService(db, config.SQLite, auth, store, 16777216, 1073741824, 5*time.Minute, "")
	for _, file := range []struct{ name, content string }{{"fixture-report.txt", "Synthetic report"}, {"fixture-notes.txt", "Synthetic table fixture"}} {
		if _, err := fileService.Upload(ctx, actor, owner.WorkspaceID, file.name, strings.NewReader(file.content), identity.AuditContext{}); err != nil {
			return fmt.Errorf("upload fixture: %w", err)
		}
	}
	if _, err := auth.CreateInvitation(ctx, actor, "invited@table.invalid", identity.Admin, time.Hour, identity.AuditContext{}); err != nil {
		return fmt.Errorf("invite fixture: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]int64{"workspaceId": int64(owner.WorkspaceID)})
}

func seedClosing(ctx context.Context, s *finance.Service, ts *transactions.Service, actor identity.Principal, workspace identity.WorkspaceID, client int64) error {
	bank, err := s.Create(ctx, actor, workspace, finance.CreateInput{Name: "Fixture bank", Currency: "USD", OpeningAmount: "5150.00", Locale: "en", OpeningOn: "2021-01-01", OpeningReference: "Opening statement", OperationKey: "closing-bank"})
	if err != nil {
		return err
	}
	cash, err := s.Create(ctx, actor, workspace, finance.CreateInput{Name: "Fixture cash", Currency: "USD", OpeningAmount: "0.00", Locale: "en", OpeningOn: "2021-01-01", OpeningReference: "Opening count", OperationKey: "closing-cash"})
	if err != nil {
		return err
	}
	receivable, err := s.CreateReceivable(ctx, actor, workspace, finance.ReceivableInput{ClientID: client, Amount: "80.00", Currency: "USD", Locale: "en", IssueOn: "2021-11-01", Reason: "Synthetic agreement", OperationKey: "closing-receivable"})
	if err != nil {
		return err
	}
	collection, err := s.IdentifyProviderCollection(ctx, actor, workspace, finance.ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "80.00", Currency: "USD", Locale: "en", CollectedOn: "2021-11-29", Provider: "manual", ProviderReference: "synthetic-collection", Reason: "Synthetic collection", OperationKey: "closing-collection"})
	if err != nil {
		return err
	}
	if _, err = s.SettleProviderCollections(ctx, actor, workspace, finance.ProviderSettlementInput{AccountID: bank.ID, ExpectedRevision: bank.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-11-30", Amount: "80.00", Currency: "USD", Locale: "en", Reference: "Synthetic deposit", Reason: "Synthetic settlement", OperationKey: "closing-settlement"}); err != nil {
		return err
	}
	supplier, err := s.CreateSupplier(ctx, actor, workspace, finance.SupplierInput{Name: "Fixture supplier"})
	if err != nil {
		return err
	}
	category, err := ts.ChangeCategory(ctx, actor, workspace, 0, "Fixture supplies", false)
	if err != nil {
		return err
	}
	bill, err := s.CreatePayable(ctx, actor, workspace, finance.PayableInput{SupplierID: supplier.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-11-30", DueOn: "2021-12-01", Reason: "Synthetic bill", CategoryID: category.ID.String(), OperationKey: "closing-bill"})
	if err != nil {
		return err
	}
	bank, _, err = s.Get(ctx, actor, workspace, bank.ID)
	if err != nil {
		return err
	}
	if _, err = s.PayPayable(ctx, actor, workspace, finance.PayablePaymentInput{PayableID: bill.ID, AccountID: bank.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-12-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Synthetic payment", OperationKey: "closing-payment", ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: fmt.Sprint(bank.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(bank.Revision)}); err != nil {
		return err
	}
	bank, _, err = s.Get(ctx, actor, workspace, bank.ID)
	if err != nil {
		return err
	}
	_, err = s.Transfer(ctx, actor, workspace, finance.TransferInput{AccountID: bank.ID, DestinationAccountID: cash.ID, Amount: "200.00", Locale: "en", EffectiveOn: "2021-12-01", Reason: "Synthetic transfer", OperationKey: "closing-transfer", ExpectedBalanceMinor: fmt.Sprint(bank.BalanceMinor), ExpectedRevision: fmt.Sprint(bank.Revision), ExpectedDestinationBalanceMinor: fmt.Sprint(cash.BalanceMinor), ExpectedDestinationRevision: fmt.Sprint(cash.Revision)})
	if err != nil || os.Getenv("MONEY_FIXTURE") != "1" {
		return err
	}
	return seedMoney(ctx, s, actor, workspace, client, supplier.ID, category.ID.String(), bank.ID)
}

func seedMoney(ctx context.Context, s *finance.Service, actor identity.Principal, workspace identity.WorkspaceID, client int64, supplier finance.SupplierID, category string, account finance.AccountID) error {
	const start = "2024-01-01"
	const due = "2024-02-01"
	_, err := s.CreateReceivable(ctx, actor, workspace, finance.ReceivableInput{
		ClientID: client, Amount: "125.00", Currency: "USD", Locale: "en", IssueOn: start, DueOn: due, Reason: "Overdue invoice", OperationKey: "fixture-overdue",
	})
	if err != nil {
		return fmt.Errorf("overdue invoice: %w", err)
	}
	bill, err := s.CreatePayable(ctx, actor, workspace, finance.PayableInput{
		SupplierID: supplier, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: start, DueOn: due, Reason: "Supplier invoice", CategoryID: category, DocumentNumber: "PARTIAL-1", OperationKey: "fixture-partial",
	})
	if err != nil {
		return fmt.Errorf("supplier bill: %w", err)
	}
	bank, _, err := s.Get(ctx, actor, workspace, account)
	if err != nil {
		return err
	}
	_, err = s.PayPayable(ctx, actor, workspace, finance.PayablePaymentInput{
		PayableID: bill.ID, AccountID: account, Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: due, CategoryID: category, MethodID: "cash", Reason: "First payment", OperationKey: "fixture-first-payment",
		ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: fmt.Sprint(bank.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(bank.Revision),
	})
	if err != nil {
		return fmt.Errorf("partial payment: %w", err)
	}
	debt, err := s.CreateDebt(ctx, actor, workspace, finance.DebtInput{
		Counterparty: "Fixture lender", Direction: "owe", Principal: "500.00", Currency: "USD", Locale: "en", StartOn: start, Reason: "Existing loan", OperationKey: "fixture-loan",
	})
	if err != nil {
		return fmt.Errorf("loan: %w", err)
	}
	_, err = s.SaveDebtInstallment(ctx, actor, workspace, debt.ID, 0, finance.DebtInstallmentInput{
		DueOn: due, Principal: "100.00", Locale: "en", OperationKey: "fixture-installment", ExpectedRevision: debt.Revision,
	})
	if err != nil {
		return fmt.Errorf("installment: %w", err)
	}
	_, err = s.CreateCard(ctx, actor, workspace, finance.CardCreateInput{
		Name: "Fixture euro card", Currency: "EUR", Amount: "60.00", Locale: "en", OpeningOn: start, Reference: "Synthetic statement", Reason: "Opening balance", Attested: true, OperationKey: "fixture-card",
	})
	return err
}
