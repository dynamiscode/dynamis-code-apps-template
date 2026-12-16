package workspaceai

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	testMaxInputTokens = int64(1_000_000)
	testPriceMicros    = int64(100)
)

func pricedModel(model string) ModelInput {
	return ModelInput{Model: model, MaxInputTokens: testMaxInputTokens, InputPriceMicrosPerMillion: testPriceMicros, OutputPriceMicrosPerMillion: testPriceMicros}
}

func enablePricedFixture(t *testing.T, f fixture, now time.Time) {
	t.Helper()
	f.service.SetClock(func() time.Time { return now })
	ctx := context.Background()
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: DefaultWorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      DefaultUserMonthlyBudgetCents,
		APIKey:                      "sk-provider-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Enable(ctx, f.owner, f.boot.WorkspaceID, saved.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
}

func reserveInTx(t *testing.T, f fixture, txUser identity.UserID, runID int64, key, model string, promptBytes int64, now time.Time) (BudgetReservation, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	actor := identity.Principal{UserID: txUser, AuthMethod: "session"}
	res, err := f.service.ReserveBudgetTx(ctx, tx, f.boot.WorkspaceID, txUser, runID, key, model, promptBytes, actor, identity.AuditContext{}, now)
	if err != nil {
		return BudgetReservation{}, err
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

func settleInTx(t *testing.T, f fixture, key string, runID int64, settlement BudgetSettlement, now time.Time) BudgetReservation {
	t.Helper()
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	actor := identity.Principal{UserID: f.boot.UserID, AuthMethod: "assistant_worker"}
	res, err := f.service.SettleBudgetTx(ctx, tx, f.boot.WorkspaceID, key, runID, settlement, actor, identity.AuditContext{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestBudgetDefaultsLimitsAndOwnerConfiguration(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	initial, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if initial.WorkspaceMonthlyBudgetCents != DefaultWorkspaceMonthlyBudgetCents || initial.UserMonthlyBudgetCents != DefaultUserMonthlyBudgetCents ||
		initial.UserRequestsPerMinute != DefaultUserRequestsPerMinute || initial.WorkspaceRequestsPerMinute != DefaultWorkspaceRequestsPerMinute ||
		initial.MaxOutputTokens != DefaultMaxOutputTokens {
		t.Fatalf("default settings = %+v", initial)
	}
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 0, UserMonthlyBudgetCents: 0,
		UserRequestsPerMinute: 0, WorkspaceRequestsPerMinute: 0, MaxOutputTokens: 0,
		APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if saved.WorkspaceMonthlyBudgetCents != 5000 || saved.UserMonthlyBudgetCents != 1000 || saved.UserRequestsPerMinute != 20 ||
		saved.WorkspaceRequestsPerMinute != 100 || saved.MaxOutputTokens != 4096 {
		t.Fatalf("defaulted save = %+v", saved)
	}
	lowered, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: saved.Revision, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 250, UserMonthlyBudgetCents: 125,
		UserRequestsPerMinute: 5, WorkspaceRequestsPerMinute: 50, MaxOutputTokens: 1024,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if lowered.WorkspaceMonthlyBudgetCents != 250 || lowered.UserMonthlyBudgetCents != 125 || lowered.UserRequestsPerMinute != 5 ||
		lowered.WorkspaceRequestsPerMinute != 50 || lowered.MaxOutputTokens != 1024 {
		t.Fatalf("lowered settings = %+v", lowered)
	}
	for name, mutate := range map[string]func(*SaveInput){
		"user rate above default":      func(in *SaveInput) { in.UserRequestsPerMinute = 21 },
		"workspace rate above default": func(in *SaveInput) { in.WorkspaceRequestsPerMinute = 101 },
		"output above default":         func(in *SaveInput) { in.MaxOutputTokens = 4097 },
		"zero user rate":               func(in *SaveInput) { in.UserRequestsPerMinute = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			input := SaveInput{
				Revision: lowered.Revision, Provider: ProviderOpenAI, Model: "gpt-priced",
				Models:                      []ModelInput{pricedModel("gpt-priced")},
				WorkspaceMonthlyBudgetCents: 250, UserMonthlyBudgetCents: 125,
				UserRequestsPerMinute: 5, WorkspaceRequestsPerMinute: 50, MaxOutputTokens: 1024,
			}
			mutate(&input)
			var invalid *InvalidError
			if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{}); !errors.As(err, &invalid) {
				t.Fatalf("invalid save error = %v", err)
			}
		})
	}
	// Non-owners cannot change caps or limits.
	member := insertMemberPrincipal(t, f, "budget-member@example.com", identity.Member)
	if _, err := f.service.Save(ctx, member, f.boot.WorkspaceID, SaveInput{
		Revision: lowered.Revision, Provider: ProviderOpenAI, Model: "gpt-priced",
		WorkspaceMonthlyBudgetCents: 100_000, UserMonthlyBudgetCents: 100_000,
	}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member cap edit error = %v", err)
	}
}

func TestBudgetPeriodUTCResetAndModelBounds(t *testing.T) {
	f := newSQLiteFixture(t, true)
	now := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	enablePricedFixture(t, f, now)
	ctx := context.Background()
	// Reserve at the end of December and settle with actual known cost.
	if _, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now); err != nil {
		t.Fatal(err)
	}
	settled := settleInTx(t, f, "run:1:request:1", 1, BudgetSettlement{
		Outcome: BudgetOutcomeSuccess, InputTokens: 1000, OutputTokens: 100, ActualCents: 1, ActualKnown: true,
	}, now)
	if settled.Status != BudgetStatusSettled || settled.ActualCents != 1 || settled.EstimatedCents <= 0 {
		t.Fatalf("settled = %+v", settled)
	}
	december, err := f.service.BudgetUsageFor(ctx, f.boot.WorkspaceID, f.boot.UserID, now)
	if err != nil || december.ActualCents != 1 || december.PeriodStart != "2026-12-01T00:00:00Z" || december.ResetsAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("december usage = %+v, %v", december, err)
	}
	// Exactly at UTC 00:00 on the first of the next month reset the period.
	reset := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	january, err := f.service.BudgetUsageFor(ctx, f.boot.WorkspaceID, f.boot.UserID, reset)
	if err != nil || january.ActualCents != 0 || january.CommittedCents != 0 || january.PeriodStart != "2027-01-01T00:00:00Z" || january.ResetsAt != "2027-02-01T00:00:00Z" {
		t.Fatalf("january usage = %+v, %v", january, err)
	}
	if _, err := reserveInTx(t, f, f.boot.UserID, 2, "run:2:request:1", "gpt-priced", 100, reset); err != nil {
		t.Fatalf("reserve after reset: %v", err)
	}
	// Unknown/missing price or input limit fails closed.
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 2, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{{Model: "gpt-priced", ReasoningLevels: []string{}}},
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cctx := context.Background()
	tx, _ := f.db.BeginTx(cctx, nil)
	defer tx.Rollback()
	_, err = f.service.ReserveBudgetTx(cctx, tx, f.boot.WorkspaceID, f.boot.UserID, 3, "run:3:request:1", "gpt-priced", 10, f.owner, identity.AuditContext{}, reset)
	var budgetErr *BudgetError
	tx.Rollback()
	if !errors.As(err, &budgetErr) || budgetErr.Code != "budget_input_limit_unknown" {
		t.Fatalf("unpriced reserve error = %v", err)
	}
	// Prompt upper bound over the model input limit fails closed.
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 3, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{{Model: "gpt-priced", MaxInputTokens: 100, InputPriceMicrosPerMillion: 100, OutputPriceMicrosPerMillion: 100}},
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	tx2, _ := f.db.BeginTx(cctx, nil)
	_, err = f.service.ReserveBudgetTx(cctx, tx2, f.boot.WorkspaceID, f.boot.UserID, 4, "run:4:request:1", "gpt-priced", 101, f.owner, identity.AuditContext{}, reset)
	tx2.Rollback()
	if !errors.As(err, &budgetErr) || budgetErr.Code != "budget_context_exceeded" {
		t.Fatalf("context over limit error = %v", err)
	}
}

func TestBudgetConcurrentReservationsRespectBothCapsAndRate(t *testing.T) {
	f := newSQLiteFixture(t, true)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	f.service.SetClock(func() time.Time { return now })
	ctx := context.Background()
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 4, UserMonthlyBudgetCents: 100,
		APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Enable(ctx, f.owner, f.boot.WorkspaceID, saved.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded, denied := 0, 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cctx := context.Background()
			tx, beginErr := f.db.BeginTx(cctx, nil)
			var err error
			if beginErr != nil {
				err = beginErr
			} else {
				actor := identity.Principal{UserID: f.boot.UserID, AuthMethod: "session"}
				_, err = f.service.ReserveBudgetTx(cctx, tx, f.boot.WorkspaceID, f.boot.UserID, int64(i+1), "run:"+string(rune('a'+i))+":request:1", "gpt-priced", 10, actor, identity.AuditContext{}, now)
				if err == nil {
					err = tx.Commit()
				}
				if err != nil {
					tx.Rollback()
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				succeeded++
			} else {
				denied++
				var budgetErr *BudgetError
				if !errors.As(err, &budgetErr) {
					t.Errorf("unexpected error: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
	if succeeded != 2 || denied != 6 {
		t.Fatalf("workspace cap concurrency: succeeded=%d denied=%d", succeeded, denied)
	}
	// Per-user cap with a larger workspace cap.
	f2 := newSQLiteFixture(t, true)
	f2.service.SetClock(func() time.Time { return now })
	userA := insertMemberPrincipal(t, f2, "a@example.com", identity.Member)
	userB := insertMemberPrincipal(t, f2, "b@example.com", identity.Member)
	saved2, err := f2.service.Save(ctx, f2.owner, f2.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 100, UserMonthlyBudgetCents: 4,
		APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f2.service.Enable(ctx, f2.owner, f2.boot.WorkspaceID, saved2.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		_, errA := reserveInTx(t, f2, userA.UserID, int64(10+i), "run:"+string(rune('a'+i))+":request:1", "gpt-priced", 10, now)
		if i < 2 && errA != nil {
			t.Fatalf("user A reserve %d: %v", i, errA)
		}
		if i >= 2 {
			var budgetErr *BudgetError
			if !errors.As(errA, &budgetErr) || budgetErr.Scope != BudgetScopeUser {
				t.Fatalf("user A cap reserve %d error = %v", i, errA)
			}
		}
	}
	if _, err := reserveInTx(t, f2, userB.UserID, 20, "run:30:request:1", "gpt-priced", 10, now); err != nil {
		t.Fatalf("user B independent cap: %v", err)
	}
	// Rate limit counts recent requests before the cap is reached.
	f3 := newSQLiteFixture(t, true)
	f3.service.SetClock(func() time.Time { return now })
	saved3, err := f3.service.Save(ctx, f3.owner, f3.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000,
		UserRequestsPerMinute: 2, WorkspaceRequestsPerMinute: 2,
		APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f3.service.Enable(ctx, f3.owner, f3.boot.WorkspaceID, saved3.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := reserveInTx(t, f3, f3.boot.UserID, int64(i+1), "run:"+string(rune('a'+i))+":request:1", "gpt-priced", 10, now); err != nil {
			t.Fatal(err)
		}
	}
	_, err = reserveInTx(t, f3, f3.boot.UserID, 3, "run:c:request:1", "gpt-priced", 10, now)
	var rateErr *BudgetError
	if !errors.As(err, &rateErr) || rateErr.Code != "budget_workspace_rate_limited" {
		t.Fatalf("rate limit error = %v", err)
	}
	if _, err := reserveInTx(t, f3, f3.boot.UserID, 4, "run:d:request:1", "gpt-priced", 10, now.Add(time.Minute)); err != nil {
		t.Fatalf("reserve after rate window: %v", err)
	}
}

func TestBudgetIdempotencyRollbackUnknownRolloverOverageAndReconciliation(t *testing.T) {
	f := newSQLiteFixture(t, true)
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	enablePricedFixture(t, f, now)
	first, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now)
	if err != nil || !replay.Replayed || replay.ID != first.ID {
		t.Fatalf("idempotent reserve = %+v, %v", replay, err)
	}
	if _, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 101, now); !errors.Is(err, ErrBudgetConflict) {
		t.Fatalf("changed retry error = %v", err)
	}
	if _, err := reserveInTx(t, f, f.boot.UserID, 2, "run:2:request:1", "gpt-priced", 100, now); err != nil {
		t.Fatal(err)
	}
	// Unknown outcome holds across month rollover and keeps new requests blocked.
	unknown := settleInTx(t, f, "run:2:request:1", 2, BudgetSettlement{Outcome: BudgetOutcomeUnknown, Reason: "provider_timeout"}, now)
	if unknown.Status != BudgetStatusUnknown || unknown.HeldCents != first.ReservedCents {
		t.Fatalf("unknown = %+v", unknown)
	}
	nextMonth := time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC)
	// A second workspace with cap equal to the held unknown proves rollover blocking.
	f2 := newSQLiteFixture(t, true)
	f2.service.SetClock(func() time.Time { return now })
	saved2, err := f2.service.Save(context.Background(), f2.owner, f2.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-priced",
		Models:                      []ModelInput{pricedModel("gpt-priced")},
		WorkspaceMonthlyBudgetCents: 2, UserMonthlyBudgetCents: 2,
		APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f2.service.Enable(context.Background(), f2.owner, f2.boot.WorkspaceID, saved2.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	heldFirst, err := reserveInTx(t, f2, f2.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now)
	if err != nil {
		t.Fatal(err)
	}
	heldUnknown := settleInTx(t, f2, "run:1:request:1", 1, BudgetSettlement{Outcome: BudgetOutcomeUnknown, Reason: "provider_timeout"}, now)
	if heldUnknown.Status != BudgetStatusUnknown || heldUnknown.HeldCents != heldFirst.ReservedCents {
		t.Fatalf("held unknown = %+v", heldUnknown)
	}
	usage, err := f2.service.BudgetUsageFor(context.Background(), f2.boot.WorkspaceID, f2.boot.UserID, nextMonth)
	if err != nil || usage.UnknownCents != heldFirst.ReservedCents || !usage.Blocked || usage.BlockReason != "unknown_charges_held" {
		t.Fatalf("rollover usage = %+v, %v", usage, err)
	}
	tx, _ := f2.db.BeginTx(context.Background(), nil)
	_, err = f2.service.ReserveBudgetTx(context.Background(), tx, f2.boot.WorkspaceID, f2.boot.UserID, 3, "run:3:request:1", "gpt-priced", 100, f2.owner, identity.AuditContext{}, nextMonth)
	tx.Rollback()
	var budgetErr *BudgetError
	if !errors.As(err, &budgetErr) || budgetErr.Code != "budget_workspace_exceeded" {
		t.Fatalf("expected held unknown to block, got %v", err)
	}
	// Owner reconciliation establishes no charge and releases the hold.
	f2.service.SetClock(func() time.Time { return nextMonth })
	if _, err := f2.service.ReconcileBudget(context.Background(), f2.owner, f2.boot.WorkspaceID, BudgetReconciliationInput{
		ReservationID: heldUnknown.ID, Outcome: BudgetOutcomeFailedNoCharge, Reason: "provider confirmed no bill",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	released, err := f2.service.BudgetUsageFor(context.Background(), f2.boot.WorkspaceID, f2.boot.UserID, nextMonth)
	if err != nil || released.UnknownCents != 0 || released.Blocked {
		t.Fatalf("after reconcile usage = %+v, %v", released, err)
	}
	if _, err := reserveInTx(t, f2, f2.boot.UserID, 4, "run:4:request:1", "gpt-priced", 100, nextMonth); err != nil {
		t.Fatalf("reserve after reconciliation: %v", err)
	}
	// Settle first reservation with a known actual billing correction and record overage.
	settleInTx(t, f, "run:1:request:1", 1, BudgetSettlement{Outcome: BudgetOutcomeSuccess, InputTokens: 10, OutputTokens: 10}, now)
	actual := int64(100)
	if _, err := f.service.ReconcileBudget(context.Background(), f.owner, f.boot.WorkspaceID, BudgetReconciliationInput{
		ReservationID: first.ID, Outcome: BudgetOutcomeCorrection, ActualCents: actual, ActualKnown: true, Reason: "provider invoice correction",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	over, err := f.service.BudgetUsageFor(context.Background(), f.boot.WorkspaceID, f.boot.UserID, now)
	if err != nil || over.ActualCents != actual || over.OverageCents == 0 || !over.Blocked || !over.UnresolvedOverage {
		t.Fatalf("overage usage = %+v, %v", over, err)
	}
	// Owner increases the cap, resolving the recorded overage and unblocking.
	models := []ModelInput{pricedModel("gpt-priced")}
	current, _ := f.service.Get(context.Background(), f.owner, f.boot.WorkspaceID)
	raised, err := f.service.Save(context.Background(), f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: current.Revision, Provider: ProviderOpenAI, Model: "gpt-priced", Models: models,
		WorkspaceMonthlyBudgetCents: 5001, UserMonthlyBudgetCents: 1000, APIKey: "",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if raised.WorkspaceMonthlyBudgetCents != 5001 {
		t.Fatalf("raised = %+v", raised)
	}
	afterRaise, err := f.service.BudgetUsageFor(context.Background(), f.boot.WorkspaceID, f.boot.UserID, now)
	if err != nil || afterRaise.Blocked {
		t.Fatalf("after raise usage = %+v, %v", afterRaise, err)
	}
	// Audit failure rolls back a reservation instead of silently keeping quota.
	if _, err := f.db.Exec(`CREATE TRIGGER fail_budget_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := reserveInTx(t, f, f.boot.UserID, 99, "run:99:request:1", "gpt-priced", 100, now); err == nil {
		t.Fatal("reserve succeeded despite audit failure")
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_budget_reservations WHERE request_key = 'run:99:request:1'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed audit left reservation count=%d err=%v", count, err)
	}
}

func TestBudgetPostgresLifecycle(t *testing.T) {
	f := newPostgresFixture(t, true)
	exerciseBudgetPostgres(t, f)
}

func exerciseBudgetPostgres(t *testing.T, f fixture) {
	t.Helper()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	enablePricedFixture(t, f, now)
	first, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := reserveInTx(t, f, f.boot.UserID, 1, "run:1:request:1", "gpt-priced", 100, now)
	if err != nil || !replay.Replayed || replay.ID != first.ID {
		t.Fatalf("postgres replay = %+v, %v", replay, err)
	}
	settled := settleInTx(t, f, "run:1:request:1", 1, BudgetSettlement{Outcome: BudgetOutcomeSuccess, InputTokens: 10, OutputTokens: 10}, now)
	if settled.Status != BudgetStatusSettled || settled.EstimatedCents == 0 {
		t.Fatalf("postgres settled = %+v", settled)
	}
	usage, err := f.service.BudgetUsageFor(context.Background(), f.boot.WorkspaceID, f.boot.UserID, now)
	if err != nil || usage.EstimatedCents == 0 || usage.ReservedCents != 0 {
		t.Fatalf("postgres usage = %+v, %v", usage, err)
	}
}
