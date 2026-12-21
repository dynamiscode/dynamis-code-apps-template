package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestAccountsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "finance@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	input := CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "12.34", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement 1", OperationKey: "create-bank"}
	invalid := input
	invalid.OpeningAmount = "12.345"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("extra precision: %v", err)
	}
	invalid.OpeningAmount = "-1.00"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("negative opening: %v", err)
	}
	invalid = input
	invalid.OpeningOn = "2023-02-29"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date: %v", err)
	}
	invalid = input
	invalid.Currency = "EUR"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("disabled currency: %v", err)
	}
	if accounts, err := service.List(ctx, actor, owner.WorkspaceID, false, 1); err != nil || len(accounts) != 0 {
		t.Fatalf("invalid inputs changed accounts: %+v %v", accounts, err)
	}
	future := input
	future.Name, future.OpeningOn, future.OperationKey = "Future", "9999-01-01", "future-bank"
	futureAccount, err := service.Create(ctx, actor, owner.WorkspaceID, future)
	if err != nil || futureAccount.BalanceMinor != 0 {
		t.Fatalf("future opening: %+v %v", futureAccount, err)
	}
	account, err := service.Create(ctx, actor, owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	if account.OpeningAmountMinor != 1234 || account.BalanceMinor != 1234 || account.OpeningReference != "Statement 1" {
		t.Fatalf("account: %+v", account)
	}
	detail, movements, err := service.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil || detail.BalanceMinor != 1234 || len(movements) != 1 || movements[0].SourceType != "opening" || movements[0].AmountMinor != 1234 || movements[0].EffectiveOn != "2020-01-01" {
		t.Fatalf("opening history: %+v %+v %v", detail, movements, err)
	}
	if _, _, err := service.Get(ctx, otherActor, other, account.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace account: %v", err)
	}
	foreignInput := input
	foreignInput.OperationKey = "foreign"
	if _, err := service.Create(ctx, otherActor, other, foreignInput); err != nil {
		t.Fatal(err)
	}
	deleteTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deleteTx.ExecContext(ctx, `DELETE FROM workspaces WHERE id = $1`, other); err != nil {
		deleteTx.Rollback()
		t.Fatalf("workspace deletion: %v", err)
	}
	var remaining int
	if err := deleteTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id = $1`, other).Scan(&remaining); err != nil || remaining != 0 {
		deleteTx.Rollback()
		t.Fatalf("workspace movement cleanup: %d %v", remaining, err)
	}
	if err := deleteTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, "Renamed", true, "archive-bank"); err != nil {
		t.Fatal(err)
	}
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, "Renamed", true, "archive-bank"); err != nil {
		t.Fatalf("identical retry: %v", err)
	}
	retried, err := service.Create(ctx, actor, owner.WorkspaceID, input)
	if err != nil || retried.ID != account.ID {
		t.Fatalf("create retry: %+v %v", retried, err)
	}
	mismatch := input
	mismatch.OpeningAmount = "12.35"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	archived, err := service.List(ctx, actor, owner.WorkspaceID, true, 1)
	if err != nil || len(archived) != 1 || archived[0].Name != "Renamed" || archived[0].ID != account.ID {
		t.Fatalf("archived: %+v %v", archived, err)
	}
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, "Stale", false, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 100)
	if err != nil || count != 7 {
		t.Fatalf("finance export: %#v count %d error %v", section, count, err)
	}
	data, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Accounts []struct {
			ID                     string  `json:"id"`
			BalanceMinor           *string `json:"balanceMinor"`
			ReconciliationRequired bool    `json:"reconciliationRequired"`
		} `json:"financeAccounts"`
		Movements []struct {
			AmountMinor            *string `json:"amountMinor"`
			ReconciliationRequired bool    `json:"reconciliationRequired"`
		} `json:"financeAccountMovements"`
		Revisions []json.RawMessage `json:"financeAccountRevisions"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Accounts) != 2 || len(decoded.Movements) != 2 || len(decoded.Revisions) != 3 {
		t.Fatalf("finance export sections: %s", data)
	}
	balances := map[string]string{account.ID.String(): "1234", futureAccount.ID.String(): "0"}
	for _, exported := range decoded.Accounts {
		want, ok := balances[exported.ID]
		if !ok || exported.BalanceMinor == nil || *exported.BalanceMinor != want || exported.ReconciliationRequired {
			t.Fatalf("finance account export: %+v", exported)
		}
		delete(balances, exported.ID)
	}
	if len(balances) != 0 {
		t.Fatalf("finance export missing accounts: %v", balances)
	}
	for _, movement := range decoded.Movements {
		if movement.AmountMinor == nil || *movement.AmountMinor != "1234" || movement.ReconciliationRequired {
			t.Fatalf("finance movement export: %+v", movement)
		}
	}
	_, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 3)
	if err != nil || count != 3 {
		t.Fatalf("bounded finance export: count %d error %v", count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, config.SQLite, auth, 1000, 4<<20, nil)
	exporter.AddSource(service)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("workspace export: %v", err)
	}
	var exported map[string]json.RawMessage
	if err := json.Unmarshal(document, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported["financeAccounts"]) == 0 || len(exported["financeAccountMovements"]) == 0 || len(exported["financeAccountRevisions"]) == 0 {
		t.Fatalf("finance sections missing: %s", document)
	}
	limited := portability.NewService(db, config.SQLite, auth, 1, 4<<20, nil)
	limited.AddSource(service)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("bounded workspace export returned %d bytes, %v", len(partial), err)
	}
	byteLimited := portability.NewService(db, config.SQLite, auth, 1000, 10, nil)
	byteLimited.AddSource(service)
	if partial, err := byteLimited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("byte-limited workspace export returned %d bytes, %v", len(partial), err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_account_movements (workspace_id, account_id, amount_minor, effective_on, source_type, source_id, created_by, created_at, operation_key) VALUES ($1,$2,1,'2020-01-02','transaction','unverified',$3,'2020-01-02T00:00:00Z','future-source')`, owner.WorkspaceID, account.ID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Get(ctx, actor, owner.WorkspaceID, account.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unknown source: %v", err)
	}
	if _, err := service.List(ctx, actor, owner.WorkspaceID, true, 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unknown source balance: %v", err)
	}
}

func TestConcurrentAccountCreateSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "race@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Count", OperationKey: "same-request"}
	var wg sync.WaitGroup
	var accounts [2]Account
	var errs [2]error
	for i := range accounts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			accounts[i], errs[i] = service.Create(ctx, actor, owner.WorkspaceID, input)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || accounts[0].ID == 0 || accounts[0].ID != accounts[1].ID {
		t.Fatalf("concurrent creates: %+v %v", accounts, errs)
	}
	account, movements, err := service.Get(ctx, actor, owner.WorkspaceID, accounts[0].ID)
	if err != nil || len(movements) != 1 || movements[0].AmountMinor != 0 || account.BalanceMinor != 0 {
		t.Fatalf("zero opening history: %+v %+v %v", account, movements, err)
	}
	currencies := currency.NewService(db, auth)
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	euro := input
	euro.Currency, euro.OperationKey = "EUR", "euro"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, euro); err != nil {
		t.Fatal(err)
	}
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); !errors.Is(err, currency.ErrInUse) {
		t.Fatalf("removing account currency: %v", err)
	}
	for i := range 50 {
		item := input
		item.Name, item.OperationKey = fmt.Sprintf("Page %02d", i), fmt.Sprintf("page-%02d", i)
		if _, err := service.Create(ctx, actor, owner.WorkspaceID, item); err != nil {
			t.Fatal(err)
		}
	}
	first, err := service.List(ctx, actor, owner.WorkspaceID, false, 1)
	if err != nil || len(first) != 51 {
		t.Fatalf("first page: %d %v", len(first), err)
	}
	second, err := service.List(ctx, actor, owner.WorkspaceID, false, 2)
	if err != nil || len(second) != 2 || first[50].ID != second[0].ID || first[49].ID == second[0].ID {
		t.Fatalf("second page: %+v %v", second, err)
	}
}
