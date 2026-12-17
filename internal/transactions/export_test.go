package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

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
	if err != nil || limitedCount < 1 || len(limited["transactions"].([]Entry)) != 1 {
		t.Fatalf("bounded export: count=%d err=%v", limitedCount, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE transactions_entries SET refund_of_entry_id = $1 WHERE id = $2`, foreign.ID, refund.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ExportSection(ctx, tx, owner, workspace, 100); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace relation: %v", err)
	}
}
