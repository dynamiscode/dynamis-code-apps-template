package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func createRunConversation(t *testing.T, f *fixture, content, requestID string) (int64, int64, DispatchRequest) {
	t.Helper()
	ctx := context.Background()
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: content, ClientRequestID: requestID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	return convKey, runKey, f.dispatcher.last()
}

func settleRunBudget(t *testing.T, f *fixture, req DispatchRequest) {
	t.Helper()
	err := f.service.WorkerSettleModelRequest(context.Background(), delegationRequest(req, OperationBudgetSettle),
		ModelRequestKey(req.RunID, 1), workspaceai.BudgetSettlement{
			Outcome: workspaceai.BudgetOutcomeFailedNoCharge, Reason: "test settlement",
		})
	if err != nil && !errors.Is(err, workspaceai.ErrBudgetClosed) && !errors.Is(err, workspaceai.ErrBudgetNotFound) {
		t.Fatalf("settle run budget: %v", err)
	}
}

func completeRun(t *testing.T, f *fixture, req DispatchRequest) {
	t.Helper()
	settleRunBudget(t, f, req)
	if err := f.service.WorkerComplete(context.Background(), delegationRequest(req, OperationRunComplete), "finished"); err != nil {
		t.Fatal(err)
	}
}

func tombstoneFor(t *testing.T, f *fixture, convKey int64) (string, string, string) {
	t.Helper()
	var deletionID, reason, state string
	if err := f.db.QueryRow(`SELECT deletion_id, reason, state FROM ai_conversation_tombstones WHERE workspace_id = ? AND conversation_id = ?`, f.boot.WorkspaceID, convKey).Scan(&deletionID, &reason, &state); err != nil {
		t.Fatal(err)
	}
	return deletionID, reason, state
}

func advanceRetentionClock(t *testing.T, f *fixture, delta time.Duration) {
	t.Helper()
	f.now = f.now.Add(delta)
	expires := f.now.Add(24 * time.Hour)
	if _, err := f.db.Exec(`UPDATE sessions SET expires_at = ? WHERE id = ?`, stamp(expires), f.session.ID); err != nil {
		t.Fatal(err)
	}
	f.session.ExpiresAt = expires
	if _, err := f.db.Exec(`UPDATE ai_run_delegations SET expires_at = ? WHERE revoked_at IS NULL`, stamp(f.now.Add(DelegationMaxLifetime))); err != nil {
		t.Fatal(err)
	}
}

func auditOutcomes(t *testing.T, f *fixture, eventType string) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT outcome FROM audit_events WHERE workspace_id = ? AND event_type = ? ORDER BY id`, f.boot.WorkspaceID, eventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	outcomes := []string{}
	for rows.Next() {
		var outcome string
		if err := rows.Scan(&outcome); err != nil {
			t.Fatal(err)
		}
		outcomes = append(outcomes, outcome)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func TestInactivityExpiryUsesActivityClockAndPendingApprovalDoesNotReset(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, _, req := createRunConversation(t, f, "Plan the work", "expiry-activity-1")
	completeRun(t, f, req)
	var before string
	if err := f.db.QueryRow(`SELECT last_activity_at FROM ai_conversations WHERE id = ?`, convKey).Scan(&before); err != nil {
		t.Fatal(err)
	}
	// User activity extends the window.
	advanceRetentionClock(t, f, 50*24*time.Hour)
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, SendInput{Content: "Follow up", ClientRequestID: "expiry-activity-2"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	completeRun(t, f, f.dispatcher.last())
	advanceRetentionClock(t, f, 50*24*time.Hour)
	result, err := f.service.ReconcileRetention(ctx)
	if err != nil || result.Expired != 0 {
		t.Fatalf("conversation expired too early: %+v, %v", result, err)
	}
	if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); err != nil {
		t.Fatalf("active conversation inaccessible: %v", err)
	}

	// Pending approval alone does not update last_activity_at.
	approvalConv, _, proposalReq := createRunConversation(t, f, "Update a record", "expiry-activity-3")
	var approvalLastBefore string
	if err := f.db.QueryRow(`SELECT last_activity_at FROM ai_conversations WHERE id = ?`, approvalConv).Scan(&approvalLastBefore); err != nil {
		t.Fatal(err)
	}
	state := "1"
	var executes int32
	tool := testWriteTool("records_update", identity.WorkspaceExport, &state, &executes)
	f.service.RegisterTools(tool)
	advanceRetentionClock(t, f, 70*24*time.Hour)
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(proposalReq, OperationRunTool), "call-expiry", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin proposal = %+v, %v", begin, err)
	}
	var approvalLastAfter string
	if err := f.db.QueryRow(`SELECT last_activity_at FROM ai_conversations WHERE id = ?`, approvalConv).Scan(&approvalLastAfter); err != nil {
		t.Fatal(err)
	}
	if approvalLastAfter != approvalLastBefore {
		t.Fatalf("pending approval reset inactivity clock: before=%s after=%s", approvalLastBefore, approvalLastAfter)
	}
	_ = before
	// Advance past 90 days from creation; the paused approval must not protect it.
	advanceRetentionClock(t, f, 25*24*time.Hour)
	result, err = f.service.ReconcileRetention(ctx)
	if err != nil || result.Expired < 1 {
		t.Fatalf("expired conversations = %+v, %v", result, err)
	}
	settleRunBudget(t, f, proposalReq)
	result, err = f.service.ReconcileRetention(ctx)
	if err != nil || result.Deleted < 1 || result.Pending != 0 {
		t.Fatalf("reconciled expiry = %+v, %v", result, err)
	}
	var deletionState string
	if err := f.db.QueryRow(`SELECT deletion_state FROM ai_conversations WHERE id = ?`, approvalConv).Scan(&deletionState); err != nil || deletionState != DeletionStateDeleted {
		t.Fatalf("approval conversation state = %q, %v", deletionState, err)
	}
	deletionID, reason, tombstoneState := tombstoneFor(t, f, approvalConv)
	if deletionID == "" || reason != DeletionReasonInactivity || tombstoneState != TombstoneStateDeleted {
		t.Fatalf("expiry tombstone = %q %q %q", deletionID, reason, tombstoneState)
	}
	var messages, runs, approvals int
	if err := f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?), (SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?), (SELECT COUNT(*) FROM ai_approvals WHERE conversation_id = ?)`, approvalConv, approvalConv, approvalConv).Scan(&messages, &runs, &approvals); err != nil || messages != 0 || runs != 0 || approvals != 0 {
		t.Fatalf("expired content remained messages=%d runs=%d approvals=%d err=%v", messages, runs, approvals, err)
	}
	if outcomes := auditOutcomes(t, f, "assistant.approval.canceled"); len(outcomes) == 0 {
		t.Fatal("approval cancellation audit was deleted or missing")
	}
	outcomes := auditOutcomes(t, f, "assistant.conversation.deleted")
	if len(outcomes) < 2 || outcomes[len(outcomes)-2] != "pending" || outcomes[len(outcomes)-1] != "success" {
		t.Fatalf("deletion audit outcomes = %v", outcomes)
	}
}

func TestAssistantActivityResetsInactivityClock(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, _, req := createRunConversation(t, f, "Long answer", "activity-assistant-1")
	advanceRetentionClock(t, f, 80*24*time.Hour)
	if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "more"); err != nil {
		t.Fatal(err)
	}
	advanceRetentionClock(t, f, 15*24*time.Hour)
	result, err := f.service.ReconcileRetention(ctx)
	if err != nil || result.Expired != 0 {
		t.Fatalf("assistant activity did not reset clock: %+v, %v", result, err)
	}
	var state string
	if err := f.db.QueryRow(`SELECT deletion_state FROM ai_conversations WHERE id = ?`, convKey).Scan(&state); err != nil || state != DeletionStateActive {
		t.Fatalf("conversation state = %q, %v", state, err)
	}
}

func TestExpiryWithUnavailableWorkerStaysDeletionPendingAndRetriesIdempotently(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, runKey, req := createRunConversation(t, f, "Active expired work", "expiry-pending-1")
	advanceRetentionClock(t, f, 91*24*time.Hour)
	f.dispatcher.cancelErr = errors.New("worker unavailable")
	result, err := f.service.ReconcileRetention(ctx)
	if err != nil || result.Expired != 1 || result.Pending != 1 {
		t.Fatalf("pending expiry = %+v, %v", result, err)
	}
	deletionID, reason, tombstoneState := tombstoneFor(t, f, convKey)
	if reason != DeletionReasonInactivity || tombstoneState != TombstoneStatePending || deletionID == "" {
		t.Fatalf("pending tombstone = %q %q %q", deletionID, reason, tombstoneState)
	}
	var cancelRequired, cancelConfirmed any
	var reserved int64
	if err := f.db.QueryRow(`SELECT cancel_required, cancel_confirmed_at FROM ai_runs WHERE id = ?`, runKey).Scan(&cancelRequired, &cancelConfirmed); err != nil {
		t.Fatal(err)
	}
	if cancelConfirmed != nil {
		t.Fatalf("cancellation confirmed while worker unavailable: %v", cancelConfirmed)
	}
	_ = reserved
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || list.Total != 1 || list.Conversations[0].DeletionState != DeletionStatePending || list.Conversations[0].Title != "" {
		t.Fatalf("pending list = %+v, %v", list, err)
	}
	if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("pending get err = %v", err)
	}
	var messages int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages == 0 {
		t.Fatalf("content was removed before cancellation known: %d, %v", messages, err)
	}
	beforeOutcomes := auditOutcomes(t, f, "assistant.conversation.deleted")
	if len(beforeOutcomes) != 1 || beforeOutcomes[0] != "pending" {
		t.Fatalf("pending audit outcomes = %v", beforeOutcomes)
	}
	f.dispatcher.cancelErr = nil
	settleRunBudget(t, f, req)
	result, err = f.service.ReconcileRetention(ctx)
	if err != nil || result.Deleted != 1 || result.Pending != 0 {
		t.Fatalf("reconcile expiry = %+v, %v", result, err)
	}
	equalID, _, state := tombstoneFor(t, f, convKey)
	if equalID != deletionID || state != TombstoneStateDeleted {
		t.Fatalf("deletion identity changed: %q -> %q state=%q", deletionID, equalID, state)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages != 0 {
		t.Fatalf("messages after finalize = %d, %v", messages, err)
	}
	if outcomes := auditOutcomes(t, f, "assistant.conversation.deleted"); len(outcomes) != 2 || outcomes[1] != "success" {
		t.Fatalf("final audit outcomes = %v", outcomes)
	}
}

func TestUnknownOutcomeAndHeldBudgetKeepDeletionPendingWithoutFreeingBudget(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, runKey, req := createRunConversation(t, f, "Ambiguous work", "unknown-delete-1")
	if err := f.service.WorkerFail(ctx, delegationRequest(req, OperationRunFail), "provider_outcome_unknown", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE ai_runs SET budget_state = ?, reserved_budget_cents = 25 WHERE id = ?`, BudgetHeld, runKey); err != nil {
		t.Fatal(err)
	}
	deletion, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || deletion.DeletionState != DeletionStatePending || !deletion.ReconciliationRequired {
		t.Fatalf("unknown delete = %+v, %v", deletion, err)
	}
	deletionID, _, _ := tombstoneFor(t, f, convKey)
	var budgetState string
	var reserved int64
	if err := f.db.QueryRow(`SELECT budget_state, reserved_budget_cents FROM ai_runs WHERE id = ?`, runKey).Scan(&budgetState, &reserved); err != nil || budgetState != BudgetHeld || reserved != 25 {
		t.Fatalf("budget was freed before known outcome: %q %d, %v", budgetState, reserved, err)
	}
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || list.Total != 1 || list.Conversations[0].Title != "" || list.Conversations[0].DeletionState != DeletionStatePending {
		t.Fatalf("hidden pending summary = %+v, %v", list, err)
	}
	again, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || again.DeletionState != DeletionStatePending {
		t.Fatalf("pending retry = %+v, %v", again, err)
	}
	if sameID, _, _ := tombstoneFor(t, f, convKey); sameID != deletionID {
		t.Fatalf("retry changed deletion identity: %q -> %q", deletionID, sameID)
	}
	// Once the billable/outcome state is known, retry finalizes.
	if _, err := f.db.Exec(`UPDATE ai_runs SET status = ?, outcome_state = ?, budget_state = ?, reserved_budget_cents = 0, error_code = ? WHERE id = ?`,
		RunStatusFailed, OutcomeKnown, BudgetClosed, "provider_outcome_known", runKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE ai_messages SET status = ? WHERE conversation_id = ?`, "failed", convKey); err != nil {
		t.Fatal(err)
	}
	finalized, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || finalized.DeletionState != DeletionStateDeleted {
		t.Fatalf("known retry = %+v, %v", finalized, err)
	}
	if _, _, state := tombstoneFor(t, f, convKey); state != TombstoneStateDeleted {
		t.Fatalf("tombstone state after known retry = %q", state)
	}
	var runs int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?`, convKey).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("runs after finalize = %d, %v", runs, err)
	}
}

func TestUnknownExternalOperationBlocksDeletionPendingUntilKnown(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, _, req := createRunConversation(t, f, "External call", "unknown-op-delete-1")
	result, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-unknown-delete", Operation: "erp.sync", Arguments: json.RawMessage(`{"id":1}`),
	}, func(context.Context, *sql.Tx, identity.Principal) (AppliedOperation, error) {
		return AppliedOperation{Outcome: "unconfirmed", State: OperationStateUnknown}, nil
	})
	if err != nil || result.State != OperationStateUnknown {
		t.Fatalf("unknown operation = %+v, %v", result, err)
	}
	deletion, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || deletion.DeletionState != DeletionStatePending || !deletion.ReconciliationRequired {
		t.Fatalf("unknown op delete = %+v, %v", deletion, err)
	}
	var state string
	var messages int
	if err := f.db.QueryRow(`SELECT state FROM ai_operations WHERE operation_id = ?`, "op-unknown-delete").Scan(&state); err != nil || state != OperationStateUnknown {
		t.Fatalf("operation state = %q, %v", state, err)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages == 0 {
		t.Fatalf("content removed while operation unknown: %d, %v", messages, err)
	}
	if _, err := f.db.Exec(`UPDATE ai_operations SET state = ?, outcome = ? WHERE operation_id = ?`, OperationStateRecorded, "known", "op-unknown-delete"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE ai_runs SET outcome_state = ?, budget_state = ? WHERE conversation_id = ?`, OutcomeKnown, BudgetClosed, convKey); err != nil {
		t.Fatal(err)
	}
	settleRunBudget(t, f, req)
	finalized, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || finalized.DeletionState != DeletionStateDeleted {
		t.Fatalf("known operation delete = %+v, %v", finalized, err)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages != 0 {
		t.Fatalf("content after operation known = %d, %v", messages, err)
	}
}

func TestMembershipRemovalDeletesPrivateConversationsAndCancelsActiveWork(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := addAssistantMember(t, f, "departing@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	view, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Private member work", ClientRequestID: "member-remove-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	_, _ = ParseRunID(view.Run.ID)
	req := f.dispatcher.last()
	runBefore := auditOutcomes(t, f, "assistant.run.started")
	f.dispatcher.cancelErr = errors.New("worker unavailable")
	var memberID identity.MemberID
	if err := f.db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, member.UserID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.RemoveMember(ctx, f.owner, memberID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var deletionState string
	if err := f.db.QueryRow(`SELECT deletion_state FROM ai_conversations WHERE id = ?`, convKey).Scan(&deletionState); err != nil || deletionState != DeletionStatePending {
		t.Fatalf("membership removal state = %q, %v", deletionState, err)
	}
	deletionID, reason, tombstoneState := tombstoneFor(t, f, convKey)
	if reason != DeletionReasonMembership || tombstoneState != TombstoneStatePending || deletionID == "" {
		t.Fatalf("membership tombstone = %q %q %q", deletionID, reason, tombstoneState)
	}
	if len(f.dispatcher.cancels) == 0 {
		t.Fatal("membership removal did not request active run cancellation")
	}
	if _, err := f.auth.Authorize(ctx, member.UserID, f.boot.WorkspaceID, identity.WorkspaceRead); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("removed member still authorized: %v", err)
	}
	if _, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey); err == nil {
		t.Fatal("removed member could read conversation")
	}
	f.dispatcher.cancelErr = nil
	settleRunBudget(t, f, req)
	result, err := f.service.ReconcileRetention(ctx)
	if err != nil || result.Deleted != 1 || result.Pending != 0 {
		t.Fatalf("membership reconcile = %+v, %v", result, err)
	}
	if sameID, _, state := tombstoneFor(t, f, convKey); sameID != deletionID || state != TombstoneStateDeleted {
		t.Fatalf("membership tombstone after reconcile = %q %q", sameID, state)
	}
	var messages, runs int
	if err := f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?), (SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?)`, convKey, convKey).Scan(&messages, &runs); err != nil || messages != 0 || runs != 0 {
		t.Fatalf("membership content remained messages=%d runs=%d err=%v", messages, runs, err)
	}
	if after := auditOutcomes(t, f, "assistant.run.started"); len(after) != len(runBefore) {
		t.Fatalf("run audit changed: before=%v after=%v", runBefore, after)
	}
	var delegationCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_run_delegations WHERE run_id = ?`, req.RunID).Scan(&delegationCount); err != nil || delegationCount != 0 {
		t.Fatalf("delegation after removal finalize = %d, %v", delegationCount, err)
	}
}

func TestWorkspaceDeletionHookMarksConversationsPendingAndBlocksCleanupUntilReconciled(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, runKey, req := createRunConversation(t, f, "Workspace work", "workspace-delete-1")
	f.dispatcher.cancelErr = errors.New("worker unavailable")
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.workspaceDeletedTx(ctx, tx, f.boot.WorkspaceID, f.now); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	deletionID, reason, tombstoneState := tombstoneFor(t, f, convKey)
	if reason != DeletionReasonWorkspace || tombstoneState != TombstoneStatePending {
		t.Fatalf("workspace tombstone = %q %q %q", deletionID, reason, tombstoneState)
	}
	var status, errorCode string
	if err := f.db.QueryRow(`SELECT status, error_code FROM ai_runs WHERE id = ?`, runKey).Scan(&status, &errorCode); err != nil || status != RunStatusStopped || errorCode != "workspace_deleted" {
		t.Fatalf("workspace run = %q %q, %v", status, errorCode, err)
	}
	cleanupTx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.workspaceCleanupCheckTx(ctx, cleanupTx, f.boot.WorkspaceID, f.now); !errors.Is(err, identity.ErrWorkspaceCleanupPending) {
		_ = cleanupTx.Rollback()
		t.Fatalf("cleanup check pending err = %v", err)
	}
	_ = cleanupTx.Rollback()
	f.dispatcher.cancelErr = nil
	settleRunBudget(t, f, req)
	f.service.reconcileWorkspaceAfterCommit(ctx, f.boot.WorkspaceID)
	if _, _, state := tombstoneFor(t, f, convKey); state != TombstoneStateDeleted {
		t.Fatalf("workspace tombstone state = %q", state)
	}
	cleanupTx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.workspaceCleanupCheckTx(ctx, cleanupTx, f.boot.WorkspaceID, f.now); err != nil {
		_ = cleanupTx.Rollback()
		t.Fatalf("cleanup check resolved err = %v", err)
	}
	_ = cleanupTx.Rollback()
}

func TestRestoreReplayDeletesRevivedBackupContentWithoutRevival(t *testing.T) {
	ctx := context.Background()
	// Live database deletion produces the authoritative tombstone journal.
	live := newFixture(t)
	liveConv, _, liveReq := createRunConversation(t, live, "Live secret", "live-delete-1")
	completeRun(t, live, liveReq)
	liveDeletion, err := live.service.DeleteConversation(ctx, live.owner, live.boot.WorkspaceID, liveConv, identity.AuditContext{})
	if err != nil || liveDeletion.DeletionState != DeletionStateDeleted {
		t.Fatalf("live delete = %+v, %v", liveDeletion, err)
	}
	export, err := live.service.ExportTombstones(ctx)
	if err != nil || len(export.Tombstones) != 1 {
		t.Fatalf("export = %+v, %v", export, err)
	}
	liveDeletionID := export.Tombstones[0].DeletionID

	// Simulate an older backup: same workspace and conversation IDs, active
	// conversation content and an old worker delegation still present.
	restored := newFixtureWithOptions(t)
	seedView, err := restored.service.SendMessage(ctx, restored.owner, restored.session, restored.boot.WorkspaceID, 0, SendInput{Content: "Pre-deletion secret", ClientRequestID: "backup-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedConv, _ := ParseConversationID(seedView.Conversation.ID)
	if seedConv != liveConv {
		t.Fatalf("fixture ids differ live=%d restored=%d", liveConv, seedConv)
	}
	seedReq := restored.dispatcher.last()
	settleRunBudget(t, restored, seedReq)
	runAuditBefore := auditOutcomes(t, restored, "assistant.run.started")
	gated := NewService(restored.db, config.SQLite, restored.auth, restored.settings,
		WithDispatcher(restored.dispatcher), WithClock(func() time.Time { return restored.now }),
		WithRestoreReplay(true, "restore-token-1"),
	)
	restored.settings.SetPolicyEffects(gated)

	recovery, err := gated.RecoveryState(ctx)
	if err != nil || !recovery.Unresolved || recovery.ReplayProven || !recovery.RestoreReplayRequired {
		t.Fatalf("initial recovery = %+v, %v", recovery, err)
	}
	contextView, err := gated.Context(ctx, restored.owner, restored.session, restored.boot.WorkspaceID)
	if err != nil || contextView.CanUse || contextView.Reason != RecoveryReasonRestore {
		t.Fatalf("gated context = %+v, %v", contextView, err)
	}
	if _, err := gated.ListConversations(ctx, restored.owner, restored.boot.WorkspaceID, ListConversationsInput{}); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("gated list err = %v", err)
	}
	if _, err := gated.GetConversation(ctx, restored.owner, restored.boot.WorkspaceID, seedConv); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("gated get err = %v", err)
	}
	if _, err := gated.SendMessage(ctx, restored.owner, restored.session, restored.boot.WorkspaceID, 0, SendInput{Content: "Blocked", ClientRequestID: "blocked-1"}, identity.AuditContext{}); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("gated send err = %v", err)
	}
	if _, err := gated.VerifyDelegation(ctx, delegationRequest(seedReq, OperationRunContext)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("gated worker verification err = %v", err)
	}
	var messagesBefore int
	if err := restored.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, seedConv).Scan(&messagesBefore); err != nil || messagesBefore == 0 {
		t.Fatalf("backup content missing before replay = %d, %v", messagesBefore, err)
	}
	if _, err := gated.ReplayTombstones(ctx, "wrong-token", export.Tombstones); !errors.Is(err, ErrRecoveryToken) {
		t.Fatalf("wrong replay token err = %v", err)
	}
	if state, err := gated.RecoveryState(ctx); err != nil || !state.Unresolved {
		t.Fatalf("wrong token changed recovery = %+v, %v", state, err)
	}
	replayed, err := gated.ReplayTombstones(ctx, "restore-token-1", export.Tombstones)
	if err != nil || replayed.Applied != 1 || replayed.Deleted != 1 || !replayed.ReplayProven {
		t.Fatalf("replay = %+v, %v", replayed, err)
	}
	if state, err := gated.RecoveryState(ctx); err != nil || state.Unresolved || !state.ReplayProven || state.PendingDeletions != 0 {
		t.Fatalf("recovery after replay = %+v, %v", state, err)
	}
	deletionID, reason, state := tombstoneFor(t, restored, seedConv)
	if deletionID != liveDeletionID || reason != DeletionReasonUser || state != TombstoneStateDeleted {
		t.Fatalf("replayed tombstone = %q %q %q", deletionID, reason, state)
	}
	var messages, runs int
	if err := restored.db.QueryRow(`SELECT (SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?), (SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?)`, seedConv, seedConv).Scan(&messages, &runs); err != nil || messages != 0 || runs != 0 {
		t.Fatalf("replay left content messages=%d runs=%d err=%v", messages, runs, err)
	}
	if _, err := gated.GetConversation(ctx, restored.owner, restored.boot.WorkspaceID, seedConv); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("replayed get err = %v", err)
	}
	if _, err := gated.SendMessage(ctx, restored.owner, restored.session, restored.boot.WorkspaceID, seedConv, SendInput{Content: "Revive", ClientRequestID: "revive-1"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("replayed send err = %v", err)
	}
	if _, err := gated.VerifyDelegation(ctx, delegationRequest(seedReq, OperationRunContext)); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("old worker delegation survived replay: %v", err)
	}
	if after := auditOutcomes(t, restored, "assistant.run.started"); len(after) != len(runAuditBefore) {
		t.Fatalf("audit not preserved: before=%v after=%v", runAuditBefore, after)
	}
	auditCountAfterFirst := len(auditOutcomes(t, restored, "assistant.conversation.deleted"))
	replayedAgain, err := gated.ReplayTombstones(ctx, "restore-token-1", export.Tombstones)
	if err != nil || replayedAgain.Deleted != 1 || !replayedAgain.ReplayProven {
		t.Fatalf("idempotent replay = %+v, %v", replayedAgain, err)
	}
	if count := len(auditOutcomes(t, restored, "assistant.conversation.deleted")); count != auditCountAfterFirst {
		t.Fatalf("replay duplicated deletion audit: %d -> %d", auditCountAfterFirst, count)
	}
	// A new service instance with the same configured restore token sees the proof.
	gatedAgain := NewService(restored.db, config.SQLite, restored.auth, restored.settings,
		WithDispatcher(restored.dispatcher), WithClock(func() time.Time { return restored.now }),
		WithRestoreReplay(true, "restore-token-1"),
	)
	contextAfter, err := gatedAgain.Context(ctx, restored.owner, restored.session, restored.boot.WorkspaceID)
	if err != nil || !contextAfter.CanUse || contextAfter.Reason == RecoveryReasonRestore {
		t.Fatalf("context after replay = %+v, %v", contextAfter, err)
	}
	list, err := gatedAgain.ListConversations(ctx, restored.owner, restored.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || list.Total != 0 {
		t.Fatalf("list after replay = %+v, %v", list, err)
	}
	if strings.Contains(export.Tombstones[0].Reason, "secret") {
		t.Fatal("unexpected content in tombstone journal")
	}
}

func TestRestoreReplayPendingCancellationStaysHiddenAndReconciles(t *testing.T) {
	ctx := context.Background()
	live := newFixture(t)
	liveConv, _, _ := createRunConversation(t, live, "Pending live", "live-pending-1")
	live.dispatcher.cancelErr = errors.New("worker unavailable")
	if pending, err := live.service.DeleteConversation(ctx, live.owner, live.boot.WorkspaceID, liveConv, identity.AuditContext{}); err != nil || pending.DeletionState != DeletionStatePending {
		t.Fatalf("live pending delete = %+v, %v", pending, err)
	}
	export, err := live.service.ExportTombstones(ctx)
	if err != nil || len(export.Tombstones) != 1 || export.Tombstones[0].State != TombstoneStatePending {
		t.Fatalf("pending export = %+v, %v", export, err)
	}

	restored := newFixtureWithOptions(t)
	seedView, err := restored.service.SendMessage(ctx, restored.owner, restored.session, restored.boot.WorkspaceID, 0, SendInput{Content: "Old active secret", ClientRequestID: "backup-pending-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedConv, _ := ParseConversationID(seedView.Conversation.ID)
	seedReq := restored.dispatcher.last()
	settleRunBudget(t, restored, seedReq)
	restored.dispatcher.cancelErr = errors.New("worker still unavailable")
	gated := NewService(restored.db, config.SQLite, restored.auth, restored.settings,
		WithDispatcher(restored.dispatcher), WithClock(func() time.Time { return restored.now }),
		WithRestoreReplay(true, "restore-token-2"),
	)
	restored.settings.SetPolicyEffects(gated)
	var requestedAt sql.NullString
	if err := restored.db.QueryRow(`SELECT deletion_requested_at FROM ai_conversations WHERE id = ?`, seedConv).Scan(&requestedAt); err != nil || requestedAt.Valid {
		t.Fatalf("before replay deletion_requested_at = %+v, %v", requestedAt, err)
	}
	replayed, err := gated.ReplayTombstones(ctx, "restore-token-2", export.Tombstones)
	if err != nil || replayed.Applied != 1 || replayed.Pending != 1 || replayed.Deleted != 0 || !replayed.ReplayProven {
		t.Fatalf("pending replay = %+v, %v", replayed, err)
	}
	var state string
	if err := restored.db.QueryRow(`SELECT deletion_state, deletion_requested_at FROM ai_conversations WHERE id = ?`, seedConv).Scan(&state, &requestedAt); err != nil || state != DeletionStatePending {
		t.Fatalf("restored pending state = %q, %v", state, err)
	}
	if !requestedAt.Valid || requestedAt.String != export.Tombstones[0].RequestedAt {
		t.Fatalf("replayed deletion_requested_at = %+v, want %q", requestedAt, export.Tombstones[0].RequestedAt)
	}
	exportedID := export.Tombstones[0].DeletionID
	if id, reason, tombstoneState := tombstoneFor(t, restored, seedConv); id != exportedID || reason != DeletionReasonUser || tombstoneState != TombstoneStatePending {
		t.Fatalf("restored pending tombstone = %q %q %q", id, reason, tombstoneState)
	}
	if _, err := gated.GetConversation(ctx, restored.owner, restored.boot.WorkspaceID, seedConv); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("pending restored get err = %v", err)
	}
	list, err := gated.ListConversations(ctx, restored.owner, restored.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || list.Total != 1 || list.Conversations[0].Title != "" || list.Conversations[0].DeletionState != DeletionStatePending {
		t.Fatalf("pending restored list = %+v, %v", list, err)
	}
	restored.dispatcher.cancelErr = nil
	result, err := gated.ReconcileRetention(ctx)
	if err != nil || result.Deleted != 1 || result.Pending != 0 {
		t.Fatalf("restored reconcile = %+v, %v", result, err)
	}
	if id, _, tombstoneState := tombstoneFor(t, restored, seedConv); id != exportedID || tombstoneState != TombstoneStateDeleted {
		t.Fatalf("restored tombstone after reconcile = %q %q", id, tombstoneState)
	}
}
