package finance

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresReceivableCorrectionDateResolution(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable-date-pg@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	r, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "date-create"})
	if err != nil {
		t.Fatal(err)
	}
	correction := ReceivableCorrection{Amount: "80.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", CorrectionOn: "2020-02-01", Reason: "Correction", OperationKey: "date-correction", ExpectedRevision: 1}
	missing := correction
	missing.CorrectionOn = ""
	if _, err := service.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, missing); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing date: %v", err)
	}
	if _, err := service.CorrectReceivable(ctx, actor, owner.WorkspaceID, r.ID, correction); err != nil {
		t.Fatalf("correction: %v", err)
	}
	_, history, err := service.GetReceivable(ctx, actor, owner.WorkspaceID, r.ID, "")
	if err != nil || len(history) != 2 || history[0].CorrectionOn != nil || history[0].AmountMinor != 10000 || history[1].CorrectionOn == nil || *history[1].CorrectionOn != correction.CorrectionOn {
		t.Fatalf("correction history: %+v %v", history, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE finance_receivable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND receivable_id=$2 AND revision=2`, owner.WorkspaceID, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Report(ctx, actor, owner.WorkspaceID, "2020-01-31"); !errors.Is(err, ErrPositionUnresolved) {
		t.Fatalf("unresolved report: %v", err)
	}
	denied := identity.Principal{WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if err := service.ResolveReceivableCorrectionDate(ctx, denied, owner.WorkspaceID, r.ID, 2, "2020-02-01", "Verified agreement"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized resolution: %v", err)
	}
	if err := service.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2019-12-31", "Verified agreement"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("resolution before issue: %v", err)
	}
	if err := service.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2020-02-01", "Verified agreement"); err != nil {
		t.Fatalf("resolution: %v", err)
	}
	if err := service.ResolveReceivableCorrectionDate(ctx, actor, owner.WorkspaceID, r.ID, 2, "2020-02-02", "Replacement"); !errors.Is(err, ErrConflict) {
		t.Fatalf("replacing date: %v", err)
	}
	for _, tc := range []struct {
		date   string
		amount int64
	}{{"2020-01-31", 10000}, {"2020-02-01", 8000}} {
		report, err := service.Report(ctx, actor, owner.WorkspaceID, tc.date)
		if err != nil || len(report.Currencies) != 1 || report.Currencies[0].Receivables.AmountMinor != tc.amount {
			t.Fatalf("report %s: %+v %v", tc.date, report, err)
		}
	}
	var auditActor identity.UserID
	var metadata string
	if err := db.QueryRowContext(ctx, `SELECT actor_user_id,metadata FROM audit_events WHERE workspace_id=$1 AND event_type='finance.receivable.correction_date_resolved' AND target_key=$2`, owner.WorkspaceID, r.ID).Scan(&auditActor, &metadata); err != nil {
		t.Fatal(err)
	}
	var audit struct {
		Revision     int64  `json:"revision"`
		CorrectionOn string `json:"correctionOn"`
		Reason       string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(metadata), &audit); err != nil || auditActor != owner.UserID || audit.Revision != 2 || audit.CorrectionOn != "2020-02-01" || audit.Reason != "Verified agreement" {
		t.Fatalf("resolution audit: actor=%v metadata=%s error=%v", auditActor, metadata, err)
	}
	account, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "timeline-account"})
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "timeline-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := service.RecordReceipt(ctx, actor, owner.WorkspaceID, ReceiptInput{ReceivableID: timeline.ID, AccountID: account.ID, Amount: "40.00", Locale: "en", EffectiveOn: "2021-01-01", PaymentMethod: "cash", Reference: "timeline receipt", Reason: "Historical receipt", OperationKey: "timeline-receipt", ExpectedOutstandingMinor: "10000", ExpectedBalanceMinor: "10000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.CorrectReceipt(ctx, actor, owner.WorkspaceID, ReceiptCorrection{ReceiptID: receipt.ID, EffectiveOn: "2022-01-01", Reason: "Reversed", OperationKey: "timeline-reversal", ExpectedOutstandingMinor: "6000", ExpectedBalanceMinor: "14000", ExpectedRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	backdated := ReceivableCorrection{Amount: "30.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", CorrectionOn: "2020-12-01", Reason: "Correction", OperationKey: "timeline-correction", ExpectedRevision: 1}
	if _, err := service.CorrectReceivable(ctx, actor, owner.WorkspaceID, timeline.ID, backdated); !errors.Is(err, ErrConflict) {
		t.Fatalf("backdated amount below historical allocation: %v", err)
	}
	backdated.CorrectionOn = "2022-01-01"
	if _, err := service.CorrectReceivable(ctx, actor, owner.WorkspaceID, timeline.ID, backdated); err != nil {
		t.Fatalf("correction after receipt reversal: %v", err)
	}
}

func TestPostgresConcurrentReceivableCreate(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable-pg@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2024-01-01','2024-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := ReceivableInput{ClientID: client, Amount: "12.34", Currency: "USD", Locale: "en", IssueOn: "2024-01-01", Reason: "Historical agreement", OperationKey: "same"}
	var results [2]Receivable
	var errs [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = service.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
		}(i)
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].ID == 0 || results[0].ID != results[1].ID {
		t.Fatalf("concurrent create: %+v %v", results, errs)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_receivables WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("receivables: %d %v", count, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cash entries: %d %v", count, err)
	}
}
