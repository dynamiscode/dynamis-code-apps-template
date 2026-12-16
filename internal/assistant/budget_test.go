package assistant

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func TestBudgetReservationDispatchReconcilesUsageAndRetries(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Count usage", ClientRequestID: "budget-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	runKey, _ := ParseRunID(view.Run.ID)
	key := ModelRequestKey(runKey, 1)
	res, found, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || !found || res.Status != workspaceai.BudgetStatusHeld || res.ReservedCents <= 0 {
		t.Fatalf("reservation = %+v found=%v err=%v", res, found, err)
	}
	// The same client request retry returns the same run and does not reserve twice.
	retry, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Count usage", ClientRequestID: "budget-1"}, identity.AuditContext{})
	if err != nil || retry.Run.ID != view.Run.ID {
		t.Fatalf("retry = %+v, %v", retry.Run, err)
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_budget_reservations WHERE workspace_id = ?`, f.boot.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("reservation count = %d err=%v", count, err)
	}
	// A provider request requires a held reservation: remove it and provider config fails closed.
	if _, err := f.db.Exec(`UPDATE ai_budget_reservations SET status = 'unknown' WHERE id = ?`, res.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err == nil {
		t.Fatal("provider config succeeded without a held reservation")
	}
	if _, err := f.db.Exec(`UPDATE ai_budget_reservations SET status = 'held' WHERE id = ?`, res.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err != nil {
		t.Fatalf("provider config with held reservation: %v", err)
	}
	// Authoritative usage settles the estimate and releases the unused reservation.
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeSuccess, InputTokens: 100, OutputTokens: 20,
	}); err != nil {
		t.Fatal(err)
	}
	settled, found, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || !found || settled.Status != workspaceai.BudgetStatusSettled || settled.HeldCents != 0 || settled.EstimatedCents <= 0 {
		t.Fatalf("settled = %+v found=%v err=%v", settled, found, err)
	}
	usage, err := f.settings.BudgetUsageFor(ctx, f.boot.WorkspaceID, f.boot.UserID, f.now)
	if err != nil || usage.EstimatedCents != settled.EstimatedCents || usage.ActualCents != 0 || usage.ReservedCents != 0 {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	// A duplicate settlement is idempotent and does not double charge.
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeSuccess, InputTokens: 100, OutputTokens: 20,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBudgetUnknownOutcomeHeldAcrossRestartRolloverAndStopDoesNotFreeQuota(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.now = time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	if _, err := f.db.Exec(`UPDATE sessions SET expires_at = '2027-01-05T00:00:00Z' WHERE id = ?`, f.session.ID); err != nil {
		t.Fatal(err)
	}
	f.session.ExpiresAt = time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		input.WorkspaceMonthlyBudgetCents = 2
		input.UserMonthlyBudgetCents = 2
	})
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "In flight", ClientRequestID: "unknown-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	key := ModelRequestKey(runKey, 1)
	// UI stop must not free the quota; the outcome becomes unknown and stays held.
	if _, err := f.service.StopRun(ctx, f.owner, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	res, _, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || res.Status != workspaceai.BudgetStatusUnknown || res.HeldCents != res.ReservedCents {
		t.Fatalf("stopped reservation = %+v, %v", res, err)
	}
	// A worker restart has no in-memory delegation secret and fails safe; the held charge remains.
	f.now = time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC)
	restarted := NewService(f.db, config.SQLite, f.auth, f.settings, WithDispatcher(f.dispatcher), WithClock(func() time.Time { return f.now }))
	if _, err := restarted.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "New month", ClientRequestID: "unknown-2"}, identity.AuditContext{}); err == nil {
		t.Fatal("new request succeeded while rollover unknown charge held quota")
	} else {
		var budgetErr *workspaceai.BudgetError
		if !errors.As(err, &budgetErr) {
			t.Fatalf("new request error = %v", err)
		}
	}
	usage, err := f.settings.BudgetUsageFor(ctx, f.boot.WorkspaceID, f.boot.UserID, f.now)
	if err != nil || usage.UnknownCents != res.ReservedCents || !usage.Blocked {
		t.Fatalf("rollover usage = %+v, %v", usage, err)
	}
	// Delayed authoritative usage settlement from the original delegation reconciles the held charge.
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeFailedNoCharge, Reason: "provider rejected before billing",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Now allowed", ClientRequestID: "unknown-3"}, identity.AuditContext{}); err != nil {
		t.Fatalf("send after reconciliation: %v", err)
	}
}

func TestBudgetAmbiguousProviderOutcomeHeldAcrossRolloverAndDefiniteFailureReleases(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.now = time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	if _, err := f.db.Exec(`UPDATE sessions SET expires_at = '2027-01-05T00:00:00Z' WHERE id = ?`, f.session.ID); err != nil {
		t.Fatal(err)
	}
	f.session.ExpiresAt = time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		input.WorkspaceMonthlyBudgetCents = 2
		input.UserMonthlyBudgetCents = 2
	})
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "In flight", ClientRequestID: "ambiguous-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	runKey, _ := ParseRunID(view.Run.ID)
	key := ModelRequestKey(runKey, 1)
	res, found, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || !found || res.Status != workspaceai.BudgetStatusHeld {
		t.Fatalf("reservation = %+v found=%v err=%v", res, found, err)
	}
	// A transport failure after provider dispatch settles unknown and keeps the
	// whole reservation held.
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeUnknown, Reason: "provider_outcome_unknown",
	}); err != nil {
		t.Fatal(err)
	}
	unknown, _, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || unknown.Status != workspaceai.BudgetStatusUnknown || unknown.HeldCents != res.ReservedCents {
		t.Fatalf("unknown reservation = %+v, %v", unknown, err)
	}
	// A restarted service in the next month still cannot start work while the
	// unknown charge is held.
	f.now = time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC)
	restarted := NewService(f.db, config.SQLite, f.auth, f.settings, WithDispatcher(f.dispatcher), WithClock(func() time.Time { return f.now }))
	if _, err := restarted.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "New month", ClientRequestID: "ambiguous-2"}, identity.AuditContext{}); err == nil {
		t.Fatal("new request succeeded while unknown transport charge held quota")
	} else {
		var budgetErr *workspaceai.BudgetError
		if !errors.As(err, &budgetErr) {
			t.Fatalf("new request error = %v", err)
		}
	}
	usage, err := f.settings.BudgetUsageFor(ctx, f.boot.WorkspaceID, f.boot.UserID, f.now)
	if err != nil || usage.UnknownCents != res.ReservedCents || !usage.Blocked {
		t.Fatalf("rollover usage = %+v, %v", usage, err)
	}
	// A definitive pre-generation rejection later proves no charge and releases it.
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeFailedNoCharge, Reason: "provider_request_rejected",
	}); err != nil {
		t.Fatal(err)
	}
	released, _, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || released.Status != workspaceai.BudgetStatusReleased || released.HeldCents != 0 {
		t.Fatalf("released reservation = %+v, %v", released, err)
	}
	if _, err := restarted.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Now allowed", ClientRequestID: "ambiguous-3"}, identity.AuditContext{}); err != nil {
		t.Fatalf("send after definitive release: %v", err)
	}
}

func TestBudgetOverageBlocksOwnerCapChangeAndExecutingActionNotInterrupted(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Run action", ClientRequestID: "over-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	runKey, _ := ParseRunID(view.Run.ID)
	key := ModelRequestKey(runKey, 1)
	if err := f.service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle), key, workspaceai.BudgetSettlement{
		Outcome: workspaceai.BudgetOutcomeSuccess, InputTokens: 10, OutputTokens: 10,
	}); err != nil {
		t.Fatal(err)
	}
	res, _, _ := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	// An authoritative billing correction over the reserved bound is recorded as an overage.
	if _, err := f.settings.ReconcileBudget(ctx, f.owner, f.boot.WorkspaceID, workspaceai.BudgetReconciliationInput{
		ReservationID: res.ID, Outcome: workspaceai.BudgetOutcomeCorrection, ActualCents: 20, ActualKnown: true, Reason: "provider invoice was higher",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	settings, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil || !settings.Usage.Blocked || settings.Usage.OverageCents == 0 || settings.Usage.ActualCents != 20 {
		t.Fatalf("owner usage = %+v, %v", settings.Usage, err)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Blocked", ClientRequestID: "over-2"}, identity.AuditContext{}); err == nil {
		t.Fatal("new request succeeded while overage unresolved")
	} else {
		var budgetErr *workspaceai.BudgetError
		if !errors.As(err, &budgetErr) || budgetErr.Code != "budget_overage_unresolved" {
			t.Fatalf("blocked send error = %v", err)
		}
	}
	// A member running an already-started tool/action is not interrupted solely by the cap.
	member, memberSession := addAssistantMember(t, f, "tool-member@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
		input.WorkspaceMonthlyBudgetCents = 6000
		input.UserMonthlyBudgetCents = 1000
	})
	memberView, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Member work", ClientRequestID: "over-3"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	memberReq := f.dispatcher.last()
	memberConv, _ := ParseConversationID(memberView.Conversation.ID)
	memberRun, _ := ParseRunID(memberView.Run.ID)
	// Lower the user cap to what is already committed so new work is blocked.
	current, _ := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
	var models []workspaceai.ModelInput
	for _, option := range current.Models {
		models = append(models, workspaceai.ModelInput{
			Model: option.Model, ReasoningLevels: option.ReasoningLevels,
			MaxInputTokens:              option.MaxInputTokens,
			InputPriceMicrosPerMillion:  option.InputPriceMicrosPerMillion,
			OutputPriceMicrosPerMillion: option.OutputPriceMicrosPerMillion,
		})
	}
	if _, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, workspaceai.SaveInput{
		Revision: current.Revision, Provider: current.Provider, Model: current.Model, Models: models,
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 2, APIKey: "",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`CREATE TABLE test_budget_tool_effect (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	result, err := f.service.PerformOperation(ctx, delegationRequest(memberReq, OperationRunOperation), OperationInput{
		OperationID: "tool-op-1", Operation: "client.note", Arguments: []byte(`{"note":"still running"}`),
	}, func(ctx context.Context, tx *sql.Tx, _ identity.Principal) (AppliedOperation, error) {
		_, err := tx.ExecContext(ctx, `INSERT INTO test_budget_tool_effect DEFAULT VALUES`)
		return AppliedOperation{Outcome: "recorded"}, err
	})
	if err != nil || result.Outcome != "recorded" {
		t.Fatalf("executing action interrupted by cap: %+v, %v", result, err)
	}
	if _, err := f.service.PerformOperation(ctx, delegationRequest(memberReq, OperationRunOperation), OperationInput{
		OperationID: "tool-op-2", Operation: "client.note", Arguments: []byte(`{"note":"still running"}`),
	}, func(ctx context.Context, tx *sql.Tx, _ identity.Principal) (AppliedOperation, error) {
		return AppliedOperation{Outcome: "recorded"}, nil
	}); err != nil {
		t.Fatalf("second already-authorized operation interrupted: %v", err)
	}
	// Non-owner owner-only reconciliation is denied.
	nonOwner := identity.Principal{UserID: member.UserID, WorkspaceID: f.boot.WorkspaceID, Role: identity.Member}
	if _, err := f.settings.ReconcileBudget(ctx, nonOwner, f.boot.WorkspaceID, workspaceai.BudgetReconciliationInput{
		ReservationID: res.ID, Outcome: workspaceai.BudgetOutcomeFailedNoCharge, Reason: "trying",
	}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("non-owner reconcile error = %v", err)
	}
	_ = memberConv
	_ = memberRun
}
