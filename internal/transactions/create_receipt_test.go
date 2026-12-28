package transactions

import (
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const receiptKey = "740a726b-77a4-43ed-a7f1-fd6c94dd0e9a"

func TestCreateReceiptRollbackAndScope(t *testing.T) {
	service, auth, actor, workspace := transactionUseCaseFixture(t)
	ctx := t.Context()
	input := Input{RequestID: receiptKey, Description: "Sale", Direction: "in", AmountMinor: 10, Currency: "USD", PaymentMethod: "missing"}
	status := func(want bool) {
		t.Helper()
		if ok, err := service.CreateCommitted(ctx, actor, workspace, receiptKey); err != nil || ok != want {
			t.Fatalf("receipt = %v, %v", ok, err)
		}
	}
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing payment method = %v", err)
	}
	status(false)
	input.PaymentMethod = "cash"
	if _, err := service.Create(ctx, actor, workspace, input); err != nil {
		t.Fatal(err)
	}
	status(true)
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor.WorkspaceID = other
	workspace = other
	status(false)
}

func TestCreateReceiptBlindConcurrentRetry(t *testing.T) {
	service, auth, owner, actor, role := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:create"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"},
	})
	ctx, workspace := t.Context(), actor.WorkspaceID
	input := Input{RequestID: receiptKey, Description: "expense", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			entry, err := service.Create(ctx, actor, workspace, input)
			if entry.ID != 0 {
				err = errors.New("blind create exposed entry")
			}
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	var entries, audits int
	if err := service.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM transactions_entries), (SELECT COUNT(*) FROM audit_events WHERE event_type = 'transactions.entry.created')`).Scan(&entries, &audits); err != nil || entries != 1 || audits != 1 {
		t.Fatalf("entries=%d audits=%d err=%v", entries, audits, err)
	}
	if ok, err := service.CreateCommitted(ctx, actor, workspace, receiptKey); err != nil || !ok {
		t.Fatalf("blind lookup = %v, %v", ok, err)
	}
	if ok, err := service.CreateCommitted(ctx, owner, workspace, receiptKey); err != nil || ok {
		t.Fatalf("other user lookup = %v, %v", ok, err)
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
	if _, err := service.CreateCommitted(ctx, actor, workspace, receiptKey); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked lookup = %v", err)
	}
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked replay = %v", err)
	}
}
