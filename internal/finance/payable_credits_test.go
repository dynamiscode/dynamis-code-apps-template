package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPayableCreditsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testPayableCredits(t, db, config.SQLite)
}
func TestPayableCreditsPostgres(t *testing.T) {
	testPayableCredits(t, testdb.Postgres(t), config.Postgres)
}
func testPayableCredits(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "credit@example.com", Password: "long-enough-password", WorkspaceName: "Credits"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, auth)
	supplier, err := svc.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := svc.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-02-01", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "bill"})
	if err != nil {
		t.Fatal(err)
	}
	credit := PayableCreditInput{Reference: "C1", Amount: "20.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-10", Reason: "Backdated", Attested: true, OperationKey: "credit", ExpectedOutstandingMinor: "5000", ExpectedRevision: bill.Revision}
	outsider := identity.Principal{WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = svc.CreditPayable(ctx, outsider, owner.WorkspaceID, bill.ID, credit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized credit: %v", err)
	}
	result, err := svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, credit)
	if err != nil || result.OutstandingMinor != 3000 {
		t.Fatalf("partial: %+v %v", result, err)
	}
	replay, err := svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, credit)
	if err != nil || replay != result {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	mismatch := credit
	mismatch.Amount = "21.00"
	if _, err = svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatch: %v", err)
	}
	over := credit
	over.Reference = "C2"
	over.Amount = "31.00"
	over.OperationKey = "over"
	over.ExpectedOutstandingMinor = "3000"
	over.ExpectedRevision = result.Revision
	held, err := svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, over)
	if err != nil || held.OutstandingMinor != 3000 {
		t.Fatalf("pending: %+v %v", held, err)
	}
	credits, err := svc.PayableCredits(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(credits) != 2 || credits[0].Status != "applied" || credits[1].Status != "pending_review" {
		t.Fatalf("credits: %+v %v", credits, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := svc.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Credits []struct {
			PayableID   int64  `json:"payableId"`
			SupplierID  string `json:"supplierId"`
			Reference   string `json:"reference"`
			Currency    string `json:"currency"`
			AmountMinor string `json:"amountMinor"`
			Status      string `json:"status"`
		} `json:"financePayableCredits"`
	}
	if err = json.Unmarshal(body, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Credits) != 2 || exported.Credits[1].PayableID != bill.ID || exported.Credits[1].SupplierID != supplier.ID.String() || exported.Credits[1].Reference != "C2" || exported.Credits[1].Currency != "USD" || exported.Credits[1].AmountMinor != "3100" || exported.Credits[1].Status != "pending_review" {
		t.Fatalf("exported credit: %+v", exported.Credits)
	}
	correction := PayableCreditCorrection{EffectiveOn: "2021-01-20", Reason: "Correct evidence", OperationKey: "correction", ExpectedOutstandingMinor: "3000", ExpectedRevision: held.Revision}
	if _, err = svc.CorrectPayableCredit(ctx, outsider, owner.WorkspaceID, bill.ID, credits[0].ID, correction); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized correction: %v", err)
	}
	corrected, err := svc.CorrectPayableCredit(ctx, actor, owner.WorkspaceID, bill.ID, credits[0].ID, correction)
	if err != nil || corrected.OutstandingMinor != 5000 {
		t.Fatalf("correction: %+v %v", corrected, err)
	}
	history, err := svc.PayableCredits(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(history) != 2 || !history[0].Corrected || history[0].CorrectionOn != "2021-01-20" || history[0].CorrectionReason != "Correct evidence" || history[1].Corrected {
		t.Fatalf("credit correction history: %+v %v", history, err)
	}
	if _, err = svc.PayableCredits(ctx, outsider, owner.WorkspaceID, bill.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized credit history: %v", err)
	}
	for _, tc := range []struct {
		date string
		want int64
	}{{"2021-01-09", 5000}, {"2021-01-15", 3000}, {"2021-01-25", 5000}} {
		report, e := svc.Report(ctx, actor, owner.WorkspaceID, tc.date)
		if e != nil || len(report.Currencies) != 1 || report.Currencies[0].Payables.AmountMinor != tc.want {
			t.Fatalf("historical %s: %+v %v", tc.date, report, e)
		}
	}
	full := credit
	full.Reference, full.OperationKey, full.Amount, full.EffectiveOn = "C3", "full", "50.00", "2021-01-21"
	full.ExpectedOutstandingMinor, full.ExpectedRevision = "5000", corrected.Revision
	finished, err := svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, full)
	if err != nil || finished.OutstandingMinor != 0 {
		t.Fatalf("full: %+v %v", finished, err)
	}
	after := full
	after.Reference, after.OperationKey, after.Amount, after.ExpectedOutstandingMinor, after.ExpectedRevision = "C4", "after", "1.00", "0", finished.Revision
	pending, err := svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, after)
	if err != nil || pending.OutstandingMinor != 0 {
		t.Fatalf("post-payment: %+v %v", pending, err)
	}
	duplicate := after
	duplicate.OperationKey, duplicate.ExpectedRevision = "duplicate", pending.Revision
	if _, err = svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate reference: %v", err)
	}
	missing := after
	missing.Reference, missing.OperationKey, missing.Attested, missing.ExpectedRevision = "C5", "unverified", false, pending.Revision
	if _, err = svc.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, missing); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing attestation: %v", err)
	}
	raceBill, err := svc.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-02-01", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "race-bill"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, ref := range []string{"race-1", "race-2"} {
		wg.Add(1)
		go func(ref string) {
			defer wg.Done()
			in := credit
			in.Reference, in.OperationKey, in.Amount, in.ExpectedRevision = ref, ref, "40.00", raceBill.Revision
			_, e := svc.CreditPayable(ctx, actor, owner.WorkspaceID, raceBill.ID, in)
			results <- e
		}(ref)
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		} else if !errors.Is(e, ErrConflict) {
			t.Fatalf("concurrent credit: %v", e)
		}
	}
	if success != 1 {
		t.Fatalf("concurrent successes: %d", success)
	}
	var movements int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&movements); err != nil || movements != 0 {
		t.Fatalf("invented cash: %d %v", movements, err)
	}
}
