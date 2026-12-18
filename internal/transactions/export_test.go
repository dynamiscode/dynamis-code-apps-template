package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestExportSectionRecoveryAndTokenScopes(t *testing.T) {
	ctx := context.Background()
	service, auth, parent, _, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{{Permission: "transactions:read"}})
	child, err := auth.CreateWorkspace(ctx, parent, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, parent.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, owner, child, Input{Description: "Receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, owner, "export", []identity.Permission{"transactions:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tokenActor, err := auth.AuthenticateAPIToken(ctx, token.Secret, "", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, parent.WorkspaceID, "2026-01-01T00:00:00Z", `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, parent, child, "transactions", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, _, err := service.ExportSection(ctx, tx, owner, child, 100)
	if err != nil || len(section["transactions"].([]Entry)) != 1 {
		t.Fatalf("owner recovery: section=%v err=%v", section, err)
	}
	if _, _, err := service.ExportSection(ctx, tx, tokenActor, child, 100); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("token missing related scopes: %v", err)
	}
}

func TestExportSectionOmitsInaccessibleDefinitions(t *testing.T) {
	ctx := context.Background()
	service, _, owner, member, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read"}, {Permission: "payment_methods:read"},
		{Permission: "currencies:read"}, {Permission: "members:read"},
	})
	_, err := service.Create(ctx, owner, owner.WorkspaceID, Input{Description: "Receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, _, err := service.ExportSection(ctx, tx, member, owner.WorkspaceID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(section["transactions"].([]Entry)) != 1 {
		t.Fatalf("missing transaction: %v", section)
	}
	if _, ok := section["transactionCategories"]; ok {
		t.Fatalf("inaccessible categories exported: %v", section)
	}
}

func TestExportSectionPreservesRelationsAndRequiresCompleteAccess(t *testing.T) {
	ctx := context.Background()
	service, auth, owner, member, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
		{Permission: "clients:read"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"},
		{Permission: "expense_categories:read"}, {Permission: "members:read"},
	})
	workspace := owner.WorkspaceID
	category, err := service.ChangeCategory(ctx, owner, workspace, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	original, err := service.Create(ctx, owner, workspace, Input{Description: "Receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	refund, err := service.Create(ctx, owner, workspace, Input{Description: "Refund", Direction: "out", AmountMinor: 50, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-02", CategoryID: &category.ID, RefundOfEntryID: original.ID})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := service.Create(ctx, otherActor, other, Input{Description: "Other receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, owner, workspace, 100)
	if err != nil {
		t.Fatal(err)
	}
	entries := section["transactions"].([]Entry)
	categories := section["transactionCategories"].([]Category)
	methods := section["transactionPaymentMethods"].([]Method)
	if len(entries) != 2 || entries[1].ID != refund.ID || entries[1].RefundOfEntryID != original.ID || entries[1].CategoryID == nil || *entries[1].CategoryID != category.ID || len(categories) != 1 || categories[0].ID != category.ID || count != len(entries)+len(categories)+len(methods) {
		t.Fatalf("incomplete export: %#v", section)
	}
	if _, _, err := service.ExportSection(ctx, tx, member, workspace, 100); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("conditional transaction access: %v", err)
	}
	limited, limitedCount, err := service.ExportSection(ctx, tx, owner, workspace, 1)
	if err != nil || limitedCount != 1 || limited != nil {
		t.Fatalf("bounded export: section=%v count=%d err=%v", limited, limitedCount, err)
	}
	limited, limitedCount, err = service.ExportSection(ctx, tx, owner, workspace, count)
	if err != nil || limitedCount != count {
		t.Fatalf("exact limit: section=%v count=%d err=%v", limited, limitedCount, err)
	}
	if section, count, err := service.ExportSection(ctx, tx, member, workspace+1, 100); err != nil || count != 0 || section != nil {
		t.Fatalf("inaccessible source: section=%v count=%d err=%v", section, count, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE transactions_entries SET refund_of_entry_id = $1 WHERE id = $2`, foreign.ID, refund.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ExportSection(ctx, tx, owner, workspace, 100); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace relation: %v", err)
	}
}
