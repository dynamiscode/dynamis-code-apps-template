package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCollectionScheduleSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCollectionSchedule(t, newReceiptFixture(t, db, config.SQLite))
}
func TestCollectionSchedulePostgres(t *testing.T) {
	testCollectionSchedule(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}
func testCollectionSchedule(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	id := f.receivable.ID
	before, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, id, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, date := range []string{"2019-12-31", "2020-02-30", ""} {
		if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, date, 0, "invalid"); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("date %q: %v", date, err)
		}
	}
	denied := identity.Principal{UserID: 99999999, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, err := f.service.GetCollectionSchedule(ctx, denied, f.workspace, id); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied read: %v", err)
	}
	if err := f.service.ScheduleCollection(ctx, denied, f.workspace, id, "2020-01-01", 0, "denied"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied write: %v", err)
	}
	if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, "2020-01-01", 0, "schedule-1"); err != nil {
		t.Fatal(err)
	}
	if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, "2020-01-01", 0, "schedule-1"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, "2020-01-02", 0, "schedule-1"); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, "2020-01-02", 0, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale: %v", err)
	}
	if err := f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, "2020-01-03", 1, "schedule-2"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, candidate := range []struct{ date, key string }{{"2020-01-04", "concurrent-1"}, {"2020-01-05", "concurrent-2"}} {
		candidate := candidate
		go func() {
			<-start
			results <- f.service.ScheduleCollection(ctx, f.actor, f.workspace, id, candidate.date, 2, candidate.key)
		}()
	}
	close(start)
	successes, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent write: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent writes: %d successful, %d conflicts", successes, conflicts)
	}
	correction := ReceivableCorrection{Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-06", CorrectionOn: "2020-01-06", Reason: "Correct issue date", OperationKey: "late-issue", ExpectedRevision: 1}
	if _, err := f.service.CorrectReceivable(ctx, f.actor, f.workspace, id, correction); !errors.Is(err, ErrConflict) {
		t.Fatalf("issue date after expected collection: %v", err)
	}
	after, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, id, "")
	if err != nil || after.OutstandingMinor != before.OutstandingMinor || after.Status != before.Status {
		t.Fatalf("schedule changed balance: %+v %v", after, err)
	}
	account, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 10000 || len(movements) != 1 {
		t.Fatalf("schedule changed account: %+v %+v %v", account, movements, err)
	}
	receipts, err := f.service.ListReceipts(ctx, f.actor, f.workspace, id)
	if err != nil || len(receipts) != 0 {
		t.Fatalf("schedule created a receipt: %+v %v", receipts, err)
	}
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input()); err != nil {
		t.Fatal(err)
	}
	paid, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, id, "")
	if err != nil || paid.OutstandingMinor != 6000 || paid.Status != "partial" {
		t.Fatalf("payment: %+v %v", paid, err)
	}
	schedule, err := f.service.GetCollectionSchedule(ctx, f.actor, f.workspace, id)
	if err != nil || (schedule.ExpectedOn != "2020-01-04" && schedule.ExpectedOn != "2020-01-05") || schedule.Revision != 3 || len(schedule.History) != 3 || schedule.History[0].ExpectedOn != "2020-01-01" {
		t.Fatalf("history: %+v %v", schedule, err)
	}
}
