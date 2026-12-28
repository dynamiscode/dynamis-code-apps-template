package transactions

import (
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const receiptRequestID = "740a726b-77a4-43ed-a7f1-fd6c94dd0e9a"

func postgresReceiptFixture(t *testing.T) (*Service, identity.Principal) {
	t.Helper()
	ctx := t.Context()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receipt@example.com", Password: "long-enough-password", WorkspaceName: "Transactions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspace := owner.WorkspaceID
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(db, auth), actor
}

func TestPostgresCreateReceiptConcurrentRetry(t *testing.T) {
	service, actor := postgresReceiptFixture(t)
	ctx, workspace, db := t.Context(), actor.WorkspaceID, service.db
	input := Input{RequestID: receiptRequestID, Description: "Sale", Direction: "in", AmountMinor: 10, Currency: "USD", PaymentMethod: "missing"}
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing payment method = %v", err)
	}
	if ok, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); err != nil || ok != (CreateReceipt{}) {
		t.Fatalf("rolled back receipt = %v, %v", ok, err)
	}

	input.PaymentMethod = "cash"
	start := make(chan struct{})
	results := make(chan EntryID, 2)
	for range 2 {
		go func() {
			<-start
			entry, err := service.Create(ctx, actor, workspace, input)
			if err != nil {
				t.Errorf("concurrent create = %v", err)
			}
			results <- entry.ID
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first == 0 || first != second {
		t.Fatalf("concurrent entry IDs = %v, %v", first, second)
	}
	input.AmountMinor++
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, usecases.ErrIdempotencyConflict) {
		t.Fatalf("changed amount = %v", err)
	}
	if ok, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); err != nil || ok != (CreateReceipt{Committed: true}) {
		t.Fatalf("committed receipt = %v, %v", ok, err)
	}
	var entries, audits int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM transactions_entries), (SELECT COUNT(*) FROM audit_events WHERE event_type = 'transactions.entry.created')`).Scan(&entries, &audits); err != nil || entries != 1 || audits != 1 {
		t.Fatalf("entries=%d audits=%d err=%v", entries, audits, err)
	}
}

func TestCreateReceiptRollbackAndScope(t *testing.T) {
	service, auth, actor, workspace := transactionUseCaseFixture(t)
	ctx := t.Context()
	input := Input{RequestID: receiptRequestID, Description: "Sale", Direction: "in", AmountMinor: 10, Currency: "USD", PaymentMethod: "missing"}
	status := func(want bool) {
		t.Helper()
		if ok, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); err != nil || ok != (CreateReceipt{Committed: want}) {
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
	input := Input{RequestID: receiptRequestID, Description: "expense", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"}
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
	if ok, err := service.CancelCreate(ctx, actor, workspace, receiptRequestID); err != nil || ok != (CreateReceipt{Committed: true}) {
		t.Fatalf("blind lookup = %v, %v", ok, err)
	}
	if ok, err := service.CheckCreate(ctx, owner, workspace, receiptRequestID); err != nil || ok != (CreateReceipt{}) {
		t.Fatalf("other user lookup = %v, %v", ok, err)
	}
	if got, err := service.CancelCreate(ctx, owner, workspace, receiptRequestID); err != nil || got != (CreateReceipt{Canceled: true}) {
		t.Fatalf("other user cancel = %v, %v", got, err)
	}
	if got, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); err != nil || got != (CreateReceipt{Committed: true}) {
		t.Fatalf("blind lookup = %v, %v", got, err)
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
	if _, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked lookup = %v", err)
	}
	if _, err := service.CancelCreate(ctx, actor, workspace, "revoked"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked cancel = %v", err)
	}
	var count int
	if err := service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_create_receipts WHERE request_id = 'revoked'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("revoked receipts = %d, %v", count, err)
	}
	if _, err := service.Create(ctx, actor, workspace, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked replay = %v", err)
	}
}

func TestCreateReceiptCancelRace(t *testing.T) {
	service, _, actor, workspace := transactionUseCaseFixture(t)
	testCreateReceiptCancelRace(t, service, actor, workspace)
}

func TestPostgresCreateReceiptCancelRace(t *testing.T) {
	service, actor := postgresReceiptFixture(t)
	testCreateReceiptCancelRace(t, service, actor, actor.WorkspaceID)
}

func testCreateReceiptCancelRace(t *testing.T, service *Service, actor identity.Principal, workspace identity.WorkspaceID) {
	ctx := t.Context()
	input := Input{RequestID: receiptRequestID, Description: "Sale", Direction: "in", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"}
	created := make(chan error, 1)
	go func() {
		_, err := service.Create(ctx, actor, workspace, input)
		created <- err
	}()
	got, err := service.CancelCreate(ctx, actor, workspace, receiptRequestID)
	createErr := <-created
	want := CreateReceipt{Committed: true}
	entries := 1
	if errors.Is(createErr, usecases.ErrIdempotencyConflict) {
		want = CreateReceipt{Canceled: true}
		entries = 0
	} else if createErr != nil {
		t.Fatal(createErr)
	}
	if err != nil || got != want {
		t.Fatalf("cancel = %+v, %v, want %+v", got, err, want)
	}
	if status, err := service.CheckCreate(ctx, actor, workspace, receiptRequestID); err != nil || status != want {
		t.Fatalf("status = %+v, %v, want %+v", status, err, want)
	}
	var count int
	if err := service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries`).Scan(&count); err != nil || count != entries {
		t.Fatalf("entries = %d, %v, want %d", count, err, entries)
	}
}
