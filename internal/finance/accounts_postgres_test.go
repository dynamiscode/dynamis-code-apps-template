package finance

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestPostgresConcurrentAccountCreation(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "finance-pg@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "123.45", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "opening"}
	var wg sync.WaitGroup
	var accounts [2]Account
	var errs [2]error
	start := make(chan struct{})
	for i := range accounts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			accounts[i], errs[i] = service.Create(ctx, actor, owner.WorkspaceID, input)
		}(i)
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || accounts[0].ID == 0 || accounts[0].ID != accounts[1].ID {
		t.Fatalf("concurrent creates: %+v %v", accounts, errs)
	}
	account, movements, err := service.Get(ctx, actor, owner.WorkspaceID, accounts[0].ID)
	if err != nil || account.BalanceMinor != 12345 || len(movements) != 1 || movements[0].AmountMinor != 12345 || movements[0].SourceType != "opening" {
		t.Fatalf("opening history: %+v %+v %v", account, movements, err)
	}
	input.OpeningAmount = "123.456"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("precision: %v", err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Get(ctx, otherActor, other, account.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("foreign account: %v", err)
	}
	foreignInput := input
	foreignInput.OpeningAmount, foreignInput.OperationKey = "1.00", "foreign"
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
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, "Renamed bank", true, "archive"); err != nil {
		t.Fatal(err)
	}
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, "Renamed bank", true, "archive"); err != nil {
		t.Fatalf("update retry: %v", err)
	}
	archived, err := service.List(ctx, actor, owner.WorkspaceID, true, 1)
	if err != nil || len(archived) != 1 || archived[0].ID != account.ID || archived[0].Name != "Renamed bank" {
		t.Fatalf("archived history: %+v %v", archived, err)
	}
	exporter := portability.NewService(db, config.Postgres, auth, 1000, 4<<20, nil)
	exporter.AddSource(service)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil || len(document) == 0 {
		t.Fatalf("workspace export: %d bytes, %v", len(document), err)
	}
	limited := portability.NewService(db, config.Postgres, auth, 1, 4<<20, nil)
	limited.AddSource(service)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("bounded export: %d bytes, %v", len(partial), err)
	}
	byteLimited := portability.NewService(db, config.Postgres, auth, 1000, 10, nil)
	byteLimited.AddSource(service)
	if partial, err := byteLimited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("byte-limited export: %d bytes, %v", len(partial), err)
	}
	makeActor := func(email, roleID, grants string) identity.Principal {
		t.Helper()
		now := time.Now().UTC().Format(time.RFC3339Nano)
		var user identity.UserID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1,$2) RETURNING id`, email, now).Scan(&user); err != nil {
			t.Fatal(err)
		}
		var member identity.MemberID
		if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1,$2,1,$2,'[]',$3)`, owner.WorkspaceID, roleID, grants); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES ($1,$2,$3)`, owner.WorkspaceID, member, roleID); err != nil {
			t.Fatal(err)
		}
		return identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	}
	reader := makeActor("pg-reader@example.com", "pg-reader", `[{"Permission":"finance_accounts:read"}]`)
	writer := makeActor("pg-writer@example.com", "pg-writer", `[{"Permission":"finance_accounts:create"},{"Permission":"currencies:read"}]`)
	currencyEditor := makeActor("pg-currency@example.com", "pg-currency", `[{"Permission":"currencies:read"},{"Permission":"currencies:update"}]`)
	valid := CreateInput{Name: "Petty cash", Currency: "USD", OpeningAmount: "1.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Count", OperationKey: "writer"}
	if _, err := service.Create(ctx, reader, owner.WorkspaceID, valid); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader create: %v", err)
	}
	if created, err := service.Create(ctx, writer, owner.WorkspaceID, valid); err != nil || created.ID != 0 {
		t.Fatalf("write-only create: %+v %v", created, err)
	}
	if _, err := service.List(ctx, writer, owner.WorkspaceID, false, 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("writer read: %v", err)
	}
	if entries, err := service.List(ctx, reader, owner.WorkspaceID, false, 1); err != nil || len(entries) != 1 {
		t.Fatalf("reader list: %+v %v", entries, err)
	}
	if err := service.Update(ctx, reader, owner.WorkspaceID, account.ID, account.Revision+1, "denied", false, "reader-update"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader update: %v", err)
	}
	currencies := currency.NewService(db, auth)
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := currencies.SetCurrencies(ctx, currencyEditor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("currency removal without finance read: %v", err)
	}
	euro := valid
	euro.Currency, euro.OperationKey = "EUR", "euro"
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, euro); err != nil {
		t.Fatal(err)
	}
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); !errors.Is(err, currency.ErrInUse) {
		t.Fatalf("removing account currency: %v", err)
	}
}
