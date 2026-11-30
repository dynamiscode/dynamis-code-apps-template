package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestRefundRequiresUnconditionalReadWithinTokenScope(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "refund-auth@example.com", Password: "long-enough-password", WorkspaceName: "Transactions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	receipt, err := s.Create(ctx, actor, owner.WorkspaceID, Input{Description: "Receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	refund := Input{Description: "Refund", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash", RefundOfEntryID: receipt.ID}
	existing, err := s.Create(ctx, actor, owner.WorkspaceID, refund)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "write only", []identity.Permission{"transactions:create", "transactions:update", "transactions:void", "currencies:read", "payment_methods:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, token.Secret, "transactions:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, receiptID := range []EntryID{receipt.ID, receipt.ID + 1000} {
		refund.RefundOfEntryID = receiptID
		if _, err := s.Create(ctx, limited, owner.WorkspaceID, refund); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("refund creation without read scope: %v", err)
		}
	}
	for _, target := range []EntryID{existing.ID, existing.ID + 1000} {
		if _, err := s.Update(ctx, limited, owner.WorkspaceID, target, UpdateInput{ExpectedRevision: existing.Revision, Field: "amount_minor", Value: "20", Kind: "refund"}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("refund correction without read scope: %v", err)
		}
		if _, err := s.Void(ctx, limited, owner.WorkspaceID, target, "", "refund"); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("refund void without read scope: %v", err)
		}
	}
	if result, err := s.Update(ctx, limited, owner.WorkspaceID, existing.ID, UpdateInput{ExpectedRevision: existing.Revision, Field: "note", Value: "mismatch", Kind: "non_refund"}); err != nil || result.ID != 0 {
		t.Fatalf("blind cross-kind update: %+v %v", result, err)
	}
	if result, err := s.Void(ctx, limited, owner.WorkspaceID, existing.ID, "", "non_refund"); err != nil || result.ID != 0 {
		t.Fatalf("blind cross-kind void: %+v %v", result, err)
	}
	entries, err := s.EntriesByID(ctx, actor, owner.WorkspaceID, []EntryID{existing.ID})
	if err != nil || entries[existing.ID].Note != "" || entries[existing.ID].VoidedAt != "" {
		t.Fatalf("cross-kind mutation: %+v %v", entries, err)
	}
}

func TestRefundRejectsConditionalReadRegardlessOfRelatedRows(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:create"}, {Permission: "transactions:update", Conditions: own},
		{Permission: "transactions:read", Conditions: own}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"},
	})
	ctx, workspace := context.Background(), actor.WorkspaceID
	receipt, err := service.Create(ctx, actor, workspace, Input{Description: "receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	refund := Input{Description: "refund", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash", RefundOfEntryID: receipt.ID}
	if _, err := service.Create(ctx, actor, workspace, refund); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("refund without related rows: %v", err)
	}
	hidden, err := service.Create(ctx, owner, workspace, refund)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, actor, workspace, refund); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("refund with hidden related row: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `UPDATE transactions_entries SET created_by = $1 WHERE workspace_id = $2 AND id = $3`, actor.UserID, workspace, hidden.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(ctx, actor, workspace, hidden.ID, UpdateInput{ExpectedRevision: hidden.Revision, Field: "amount_minor", Value: "20", Kind: "refund"}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("refund correction with conditional read: %v", err)
	}
}
