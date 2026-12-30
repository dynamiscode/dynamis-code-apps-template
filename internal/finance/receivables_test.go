package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestReceivablesSQLite(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable@example.com", Password: "long-enough-password", WorkspaceName: "Receivables"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01T00:00:00Z','2020-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	input := ReceivableInput{ClientID: client, Amount: "123.45", Currency: "USD", Locale: "en", IssueOn: "2024-02-28", DueOn: "2024-02-29", Reason: "Historical agreement", OperationKey: "create"}
	noReason := input
	noReason.Reason = ""
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, noReason); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("backdate without reason: %v", err)
	}
	bad := input
	bad.Amount = "1.001"
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("precision: %v", err)
	}
	bad = input
	bad.DueOn = "2024-02-27"
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("due before issue: %v", err)
	}
	bad = input
	bad.IssueOn = "2023-02-29"
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date: %v", err)
	}
	if _, err := s.CreateReceivable(ctx, otherActor, other, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign client: %v", err)
	}
	foreign := int64(999999)
	bad = input
	bad.EngagementID = &foreign
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign engagement: %v", err)
	}
	var stranger identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('stranger@example.com','2024-01-01') RETURNING id`).Scan(&stranger); err != nil {
		t.Fatal(err)
	}
	denied := identity.Principal{UserID: stranger, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := s.ListReceivables(ctx, denied, owner.WorkspaceID, "", 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied read: %v", err)
	}
	if _, err := s.CreateReceivable(ctx, denied, owner.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied create: %v", err)
	}
	r, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
	if err != nil || r.AmountMinor != 12345 {
		t.Fatalf("create: %+v %v", r, err)
	}
	for _, age := range []string{"", "30"} {
		rows, err := s.ListReceivablesByAge(ctx, actor, owner.WorkspaceID, "2024-02-27", 1, client, 0, "", age)
		if err != nil || len(rows) != 0 {
			t.Fatalf("before issue with age %q: %+v %v", age, rows, err)
		}
	}
	again, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
	if err != nil || again.ID != r.ID {
		t.Fatalf("retry: %+v %v", again, err)
	}
	bad = input
	bad.Amount = "123.46"
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	bad = input
	bad.Reason = "Different reason"
	if _, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched reason retry: %v", err)
	}
	for _, v := range []struct{ date, status string }{{"2024-02-28", "open"}, {"2024-02-29", "due"}, {"2024-03-01", "overdue"}} {
		got, _, err := s.GetReceivable(ctx, actor, owner.WorkspaceID, r.ID, v.date)
		if err != nil || got.Status != v.status || got.ClientName != "Client" {
			t.Fatalf("date %s: %+v %v", v.date, got, err)
		}
	}
	if _, _, err := s.GetReceivable(ctx, otherActor, other, r.ID, ""); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("foreign read: %v", err)
	}
	var movements, entries int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if movements != 0 || entries != 0 {
		t.Fatalf("receivable created cash: %d %d", movements, entries)
	}
	currencies := currency.NewService(db, auth)
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	correction := ReceivableCorrection{Amount: "100.00", Currency: "EUR", Locale: "en", IssueOn: input.IssueOn, DueOn: input.DueOn, CorrectionOn: "2024-03-01", Reason: "Correct amount", OperationKey: "correct", ExpectedRevision: 1}
	missingDate := correction
	missingDate.CorrectionOn = ""
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, missingDate); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing correction date: %v", err)
	}
	changed, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, correction)
	if err != nil || changed.Revision != 2 || changed.AmountMinor != 10000 {
		t.Fatalf("correction: %+v %v", changed, err)
	}
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, correction); err != nil {
		t.Fatalf("correction retry: %v", err)
	}
	differentDate := correction
	differentDate.CorrectionOn = "2024-03-02"
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, differentDate); !errors.Is(err, ErrConflict) {
		t.Fatalf("retry with different date: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE finance_receivable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND receivable_id=$2 AND revision=2`, owner.WorkspaceID, r.ID); err != nil {
		t.Fatal(err)
	}
	pending := correction
	pending.OperationKey = "pending"
	pending.ExpectedRevision = 2
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, pending); !errors.Is(err, ErrConflict) {
		t.Fatalf("correction with unresolved history: %v", err)
	}
	if err := s.ResolveReceivableCorrectionDate(ctx, denied, owner.WorkspaceID, r.ID, 2, "2024-03-01", "Verified agreement"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized resolution: %v", err)
	}
	if err := s.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2024-02-27", "Verified agreement"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("resolution before issue: %v", err)
	}
	if err := s.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2024-03-01", "Verified agreement"); err != nil {
		t.Fatalf("resolution: %v", err)
	}
	if err := s.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2024-03-02", "Another date"); !errors.Is(err, ErrConflict) {
		t.Fatalf("replacing resolved date: %v", err)
	}
	var audits int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND event_type='finance.receivable.correction_date_resolved' AND metadata LIKE '%Verified agreement%'`, owner.WorkspaceID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("resolution audit: %d %v", audits, err)
	}
	correction.OperationKey = "stale"
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, correction); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale correction: %v", err)
	}
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "EUR", Decimals: 2, Default: true}}); !errors.Is(err, currency.ErrInUse) {
		t.Fatalf("removing historic currency: %v", err)
	}
	correction.OperationKey = "cancel"
	correction.ExpectedRevision = 2
	correction.Cancel = true
	if _, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, correction); err != nil {
		t.Fatal(err)
	}
	got, history, err := s.GetReceivable(ctx, actor, owner.WorkspaceID, r.ID, "2024-03-01")
	if err != nil || got.Status != "canceled" || len(history) != 3 || history[0].AmountMinor != 12345 || history[0].Reason != "Historical agreement" || history[0].Currency != "USD" || history[1].Currency != "EUR" {
		t.Fatalf("history: %+v %+v %v", got, history, err)
	}
	original, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
	if err != nil || original.Revision != 1 || original.AmountMinor != 12345 || original.Status == "canceled" {
		t.Fatalf("original retry after correction: %+v %v", original, err)
	}
	previous := correction
	previous.OperationKey = "correct"
	previous.ExpectedRevision = 1
	previous.Cancel = false
	replay, err := s.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, previous)
	if err != nil || replay.Revision != 2 || replay.Status == "canceled" {
		t.Fatalf("correction retry after cancel: %+v %v", replay, err)
	}
	var adjustmentCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_receivable_adjustments WHERE workspace_id=$1 AND receivable_id=$2`, owner.WorkspaceID, r.ID).Scan(&adjustmentCount); err != nil || adjustmentCount != 3 {
		t.Fatalf("compensating entries: %d %v", adjustmentCount, err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	if err := clientService.Delete(ctx, actor, owner.WorkspaceID, clients.ClientID(client), identity.AuditContext{}); !errors.Is(err, clients.ErrHasFinancialRecords) {
		t.Fatalf("client delete with canceled receivable = %v, want ErrHasFinancialRecords", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM clients WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, client); err == nil {
		t.Fatal("deleted client with canceled receivable")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspaces WHERE id=$1`, owner.WorkspaceID); err != nil {
		t.Fatalf("workspace deletion: %v", err)
	}
}
