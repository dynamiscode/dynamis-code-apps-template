package transactions

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func transactionAuthorizationFixture(t *testing.T, grants []identity.RoleGrant) (*Service, *identity.Service, identity.Principal, identity.Principal, identity.WorkspaceRole) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "transaction-owner@example.com", Password: "long-enough-password", WorkspaceName: "Transactions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "transaction-member@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, bootstrap.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Transaction role", Grants: grants}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %+v, %v", roles, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: bootstrap.WorkspaceID, AuthMethod: "test"}
	return NewService(db, auth), auth, owner, actor, roles[0]
}

func TestTransactionConditionalVisibilityAndRevocation(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	service, auth, owner, actor, role := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read", Conditions: own},
		{Permission: "transactions:create"},
		{Permission: "transactions:update", Conditions: own},
		{Permission: "transactions:void", Conditions: own},
		{Permission: "transaction_totals:read"},
		{Permission: "currencies:read"},
		{Permission: "payment_methods:read"},
	})
	ctx, workspace := context.Background(), actor.WorkspaceID
	input := Input{Description: "expense", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}
	hidden, err := service.Create(ctx, owner, workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.Create(ctx, actor, workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	input.AmountMinor = 20
	second, err := service.Create(ctx, actor, workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[EntryID]bool{}
	for page := 1; page <= 2; page++ {
		entries, total, err := service.ListPage(ctx, actor, workspace, ListFilter{Page: page, Limit: 1})
		if err != nil || total != 2 || len(entries) != 1 {
			t.Fatalf("page %d: %+v, total %d, %v", page, entries, total, err)
		}
		seen[entries[0].ID] = true
	}
	if !seen[first.ID] || !seen[second.ID] || seen[hidden.ID] {
		t.Fatalf("visible entries: %v", seen)
	}
	totals, err := service.Totals(ctx, actor, workspace, "custom", "2024-01-01", "2024-01-01")
	if err != nil || len(totals.Currencies) != 1 || totals.Currencies[0].MoneyOut != "30" {
		t.Fatalf("filtered totals: %+v, %v", totals, err)
	}
	if result, err := service.Update(ctx, actor, workspace, hidden.ID, UpdateInput{ExpectedRevision: hidden.Revision, Field: "description", Value: "denied", Kind: "non_refund"}); err != nil || result.ID != 0 {
		t.Fatalf("hidden update: %+v %v", result, err)
	}
	if result, err := service.Void(ctx, actor, workspace, hidden.ID, "denied", "non_refund"); err != nil || result.ID != 0 {
		t.Fatalf("hidden void: %v", err)
	}
	updated, err := service.Update(ctx, actor, workspace, first.ID, UpdateInput{ExpectedRevision: first.Revision, Field: "description", Value: "updated", Kind: "non_refund"})
	if err != nil || updated.Description != "updated" {
		t.Fatalf("own update: %+v, %v", updated, err)
	}
	if _, err := service.Void(ctx, actor, workspace, second.ID, "correction", "non_refund"); err != nil {
		t.Fatalf("own void: %v", err)
	}
	role.Grants = nil
	change := identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.List(ctx, actor, workspace, ListFilter{Page: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked list: %v", err)
	}
	if _, err := service.Totals(ctx, actor, workspace, "custom", "2024-01-01", "2024-01-01"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked totals: %v", err)
	}
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked create: %v", err)
	}
}

func TestTransactionWriteOnlyCreate(t *testing.T) {
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:create"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"},
	})
	ctx, workspace := context.Background(), actor.WorkspaceID
	entry, err := service.Create(ctx, actor, workspace, Input{Description: "write only", Direction: "out", AmountMinor: 50, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"})
	if err != nil || entry.ID != 0 || entry.Description != "" {
		t.Fatalf("write-only create: %+v, %v", entry, err)
	}
	entries, err := service.List(ctx, owner, workspace, ListFilter{Page: 1})
	if err != nil || len(entries) != 1 || entries[0].Description != "write only" || entries[0].CreatedBy != actor.UserID {
		t.Fatalf("owner list: %+v, %v", entries, err)
	}
	if _, err := service.List(ctx, actor, workspace, ListFilter{Page: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("write-only list: %v", err)
	}
}

func TestTransactionHiddenRelatedResources(t *testing.T) {
	service, auth, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{{Permission: "transactions:read"}, {Permission: "transactions:update"}})
	ctx, workspace := context.Background(), actor.WorkspaceID
	clientService := clients.NewService(service.db, config.SQLite, auth, 10)
	client, err := clientService.Create(ctx, owner, workspace, clients.Input{DisplayName: "Hidden company"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	category, err := service.ChangeCategory(ctx, owner, workspace, 0, "Hidden category", false)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := service.Create(ctx, owner, workspace, Input{Description: "Visible", Direction: "out", AmountMinor: 42, Currency: "USD", PaymentMethod: "cash", ClientID: &client.ID, CategoryID: &category.ID})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := service.List(ctx, actor, workspace, ListFilter{Page: 1})
	if err != nil || len(rows) != 1 {
		t.Fatalf("visible transaction: %+v, %v", rows, err)
	}
	got := rows[0]
	if got.ID != entry.ID || got.ClientID != nil || got.CategoryID != nil || got.CategoryName != "" || got.PaymentMethod != "" || got.PaymentMethodName != "" || got.Currency != "" || got.CreatedBy != 0 {
		t.Fatalf("related data leaked: %+v", got)
	}
	for _, filter := range []ListFilter{
		{Page: 1, Search: "Hidden company"}, {Page: 1, Search: "Hidden category"},
		{Page: 1, ClientID: client.ID}, {Page: 1, CategoryID: category.ID}, {Page: 1, PaymentMethod: "cash"},
	} {
		rows, err := service.List(ctx, actor, workspace, filter)
		if err != nil || len(rows) != 0 {
			t.Fatalf("hidden filter %+v: %+v, %v", filter, rows, err)
		}
	}
	for _, field := range []string{"client_id", "category_id", "currency", "payment_method"} {
		if _, err := service.Update(ctx, actor, workspace, entry.ID, UpdateInput{ExpectedRevision: entry.Revision, Field: field, Kind: "non_refund"}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("updating hidden %s: %v", field, err)
		}
	}
}

func TestTransactionBlindUpdateAndVoid(t *testing.T) {
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{{Permission: "transactions:update"}, {Permission: "transactions:void"}})
	ctx, workspace := context.Background(), actor.WorkspaceID
	entry, err := service.Create(ctx, owner, workspace, Input{Description: "expense", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	invalid := UpdateInput{ExpectedRevision: entry.Revision, Field: "amount_minor", Value: "invalid", Kind: "non_refund"}
	for _, id := range []EntryID{entry.ID, entry.ID + 1000} {
		if result, err := service.Update(ctx, actor, workspace, id, invalid); err != nil || result.ID != 0 {
			t.Fatalf("blind invalid update: %v", err)
		}
	}
	updated, err := service.Update(ctx, actor, workspace, entry.ID, UpdateInput{ExpectedRevision: entry.Revision, Field: "note", Value: "corrected", Kind: "non_refund"})
	if err != nil || updated.ID != 0 {
		t.Fatalf("blind update: %+v, %v", updated, err)
	}
	voided, err := service.Void(ctx, actor, workspace, entry.ID, "correction", "non_refund")
	if err != nil || voided.ID != 0 {
		t.Fatalf("blind void: %+v, %v", voided, err)
	}
	rows, err := service.List(ctx, owner, workspace, ListFilter{Page: 1})
	if err != nil || len(rows) != 1 || rows[0].Note != "corrected" || rows[0].VoidedAt == "" {
		t.Fatalf("committed effects: %+v, %v", rows, err)
	}
}

func TestBlindReceiptCorrectionPreservesRefundInvariant(t *testing.T) {
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{{Permission: "transactions:update"}, {Permission: "transactions:void"}})
	ctx, workspace := context.Background(), actor.WorkspaceID
	input := Input{Description: "receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"}
	without, err := service.Create(ctx, owner, workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	with, err := service.Create(ctx, owner, workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Create(ctx, owner, workspace, Input{Description: "refund", Direction: "out", AmountMinor: 80, Currency: "USD", PaymentMethod: "cash", RefundOfEntryID: with.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, receipt := range []Entry{without, with} {
		updated, err := service.Update(ctx, actor, workspace, receipt.ID, UpdateInput{ExpectedRevision: receipt.Revision, Field: "amount_minor", Value: "10", Kind: "non_refund"})
		if err != nil || updated.ID != 0 {
			t.Fatalf("blind receipt update: %+v %v", updated, err)
		}
		voided, err := service.Void(ctx, actor, workspace, receipt.ID, "", "non_refund")
		if err != nil || voided.ID != 0 {
			t.Fatalf("blind receipt void: %+v %v", voided, err)
		}
	}
	entries, err := service.EntriesByID(ctx, owner, workspace, []EntryID{without.ID, with.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, receipt := range []Entry{without, with} {
		got := entries[receipt.ID]
		if got.AmountMinor != 100 || got.Revision != receipt.Revision || got.VoidedAt != "" {
			t.Fatalf("receipt changed: %+v", got)
		}
	}
}
