package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func testWriteTool(name string, permission identity.Permission, state *string, executes *int32, options ...func(*workspacetools.Tool)) workspacetools.Tool {
	var mu sync.Mutex
	tool := workspacetools.Tool{
		Name: name, Title: "Update record", Description: "Propose an exact field update on one record.",
		Permission: permission, Risk: workspacetools.RiskWrite,
		Schema: workspacetools.ObjectSchema(map[string]any{
			"recordId": map[string]any{"type": "string", "minLength": 1},
			"version":  map[string]any{"type": "integer", "minimum": 1},
			"value":    map[string]any{"type": "string", "minLength": 1},
		}, "recordId", "version", "value"),
		Propose: func(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, arguments json.RawMessage) (workspacetools.Proposal, error) {
			var args struct {
				RecordID string `json:"recordId"`
				Version  int64  `json:"version"`
				Value    string `json:"value"`
			}
			if err := json.Unmarshal(arguments, &args); err != nil {
				return workspacetools.Proposal{}, workspacetools.ErrInvalidArguments
			}
			mu.Lock()
			current := *state
			mu.Unlock()
			return workspacetools.Proposal{
				TargetType: "record", TargetKey: 7,
				TargetSummary:       "Record " + args.RecordID + " (version " + current + ")",
				Consequences:        "Sets " + args.RecordID + " value to " + args.Value + ". The record must still be at version " + current + ".",
				PreconditionHash:    "state:" + current,
				PreconditionSummary: "Record state " + current + ".",
			}, nil
		},
		Execute: func(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, arguments json.RawMessage) (workspacetools.Result, error) {
			atomic.AddInt32(executes, 1)
			var args struct {
				Value string `json:"value"`
			}
			_ = json.Unmarshal(arguments, &args)
			mu.Lock()
			*state = "2"
			mu.Unlock()
			return workspacetools.Result{
				Output: map[string]any{"recordId": "r1", "value": args.Value}, Summary: "Updated record r1.", TargetType: "record", TargetKey: 7,
			}, nil
		},
	}
	for _, option := range options {
		option(&tool)
	}
	return tool
}

func beginWriteProposal(t *testing.T, f *fixture, tool workspacetools.Tool, requestID string) (int64, int64, []Approval) {
	t.Helper()
	f.service.RegisterTools(tool)
	req := sendRunForTool(t, f, requestID)
	begin, err := f.service.WorkerBeginTool(context.Background(), delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin write tool = %+v, %v", begin, err)
	}
	view, err := f.service.GetConversation(context.Background(), f.owner, f.boot.WorkspaceID, req.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusPending {
		t.Fatalf("approvals = %+v", view.Approvals)
	}
	if view.Run == nil || view.Run.Status != RunStatusAwaitingApproval {
		t.Fatalf("run = %+v", view.Run)
	}
	return req.ConversationID, req.RunID, view.Approvals
}

func approvalKey(t *testing.T, approval Approval) int64 {
	t.Helper()
	key, err := ParseApprovalID(approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestApprovalProposalShowsExactBindingAndApproveExecutesOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	f.service.RegisterTools(tool)
	req := sendRunForTool(t, f, "approval-details")
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin = %+v, %v", begin, err)
	}
	view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, req.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 {
		t.Fatalf("approvals = %+v", view.Approvals)
	}
	approval := view.Approvals[0]
	if approval.Title != "Update record" || approval.ToolName != tool.Name || approval.Operation != tool.Name ||
		approval.TargetSummary == "" || !strings.Contains(approval.Consequences, "recordId") && !strings.Contains(approval.Consequences, "r1") ||
		approval.PreconditionSummary != "Record state 1." || approval.OutcomeState != OutcomeKnown ||
		!strings.Contains(string(approval.Arguments), `"recordId":"r1"`) {
		t.Fatalf("pending approval missing exact binding: %+v args=%s", approval, approval.Arguments)
	}
	if strings.Contains(string(approval.Arguments), "secret") {
		t.Fatalf("unexpected sensitive argument: %s", approval.Arguments)
	}
	key := approvalKey(t, approval)
	// An unapproved proposal never executed.
	if atomic.LoadInt32(&executes) != 0 || state != "1" {
		t.Fatalf("proposal executed before approval: executes=%d state=%q", executes, state)
	}
	approved, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(approved.Approvals) != 1 || approved.Approvals[0].Status != ApprovalStatusCompleted || approved.Approvals[0].Outcome != "succeeded" {
		t.Fatalf("approved view = %+v", approved.Approvals)
	}
	if atomic.LoadInt32(&executes) != 1 || state != "2" {
		t.Fatalf("executes=%d state=%q", executes, state)
	}
	if approved.Run == nil || approved.Run.Status != RunStatusCompleted {
		t.Fatalf("run after approval = %+v", approved.Run)
	}
	// Retrying the same decision returns the recorded outcome without executing twice.
	replayed, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-2"})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 || len(replayed.Approvals) != 1 || replayed.Approvals[0].Status != ApprovalStatusCompleted {
		t.Fatalf("replay executed again: executes=%d approvals=%+v", executes, replayed.Approvals)
	}
}

func TestApprovalRejectNeverExecutesOrRevives(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-reject")
	key := approvalKey(t, approvals[0])
	rejected, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionReject, identity.AuditContext{RequestID: "reject-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected.Approvals) != 1 || rejected.Approvals[0].Status != ApprovalStatusRejected || atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("rejected approvals=%+v executes=%d", rejected.Approvals, executes)
	}
	retried, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-after-reject"})
	if err != nil {
		t.Fatal(err)
	}
	if len(retried.Approvals) != 1 || retried.Approvals[0].Status != ApprovalStatusRejected || atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("rejected approval revived: approvals=%+v executes=%d", retried.Approvals, executes)
	}
}

func TestApprovalChangedRecordReplacesWithFreshPendingProposal(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-stale")
	oldKey := approvalKey(t, approvals[0])
	state = "changed"
	view, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, oldKey, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-stale"})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("stale approval executed: %d", executes)
	}
	if len(view.Approvals) != 2 {
		t.Fatalf("stale approvals = %+v", view.Approvals)
	}
	if view.Approvals[0].Status != ApprovalStatusSuperseded || view.Approvals[0].ErrorCode != "record_changed" {
		t.Fatalf("old approval = %+v", view.Approvals[0])
	}
	fresh := view.Approvals[1]
	if fresh.Status != ApprovalStatusPending || fresh.ID == approvalKeyString(oldKey) || !strings.Contains(fresh.TargetSummary, "changed") {
		t.Fatalf("fresh approval = %+v", fresh)
	}
	// Old approval ID cannot authorize execution after replacement.
	oldRetry, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, oldKey, ApprovalDecisionApprove, identity.AuditContext{})
	if err != nil || atomic.LoadInt32(&executes) != 0 || len(oldRetry.Approvals) != 2 {
		t.Fatalf("old approval revived: err=%v executes=%d approvals=%+v", err, executes, oldRetry.Approvals)
	}
	freshKey := approvalKey(t, fresh)
	executed, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, freshKey, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-fresh"})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 || len(executed.Approvals) != 2 || executed.Approvals[1].Status != ApprovalStatusCompleted {
		t.Fatalf("fresh approval result = %+v executes=%d err=%v", executed.Approvals, executes, err)
	}
}

func approvalKeyString(key int64) string { return ApprovalIDString(key) }

func TestApprovalLostPermissionAndDisableCancelWithoutRevival(t *testing.T) {
	ctx := context.Background()
	t.Run("demotion cancels pending permission", func(t *testing.T) {
		f := newFixture(t)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
		convID, _, approvals := beginWriteProposal(t, f, tool, "approval-demote")
		key := approvalKey(t, approvals[0])
		if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'workspace-reader', 1, 'Workspace reader', '[]', ?)`,
			f.boot.WorkspaceID, `[{"Permission":"workspace:read"}]`); err != nil {
			t.Fatal(err)
		}
		var memberID int64
		if err := f.db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, f.boot.UserID).Scan(&memberID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'workspace-reader')`, f.boot.WorkspaceID, memberID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Member, f.boot.WorkspaceID, f.boot.UserID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("demoted approval err = %v", err)
		}
		if atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("demoted approval executed: %d", executes)
		}
		view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convID)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusCanceled || view.Approvals[0].ErrorCode != "permission_revoked" {
			t.Fatalf("canceled approvals = %+v", view.Approvals)
		}
		// Restoring the role does not revive the canceled approval.
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Owner, f.boot.WorkspaceID, f.boot.UserID); err != nil {
			t.Fatal(err)
		}
		restored, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if atomic.LoadInt32(&executes) != 0 || restored.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("restored access revived approval: executes=%d approvals=%+v", executes, restored.Approvals)
		}
	})
	t.Run("owner disable cancels pending approval", func(t *testing.T) {
		f := newFixture(t)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
		convID, _, approvals := beginWriteProposal(t, f, tool, "approval-disable")
		key := approvalKey(t, approvals[0])
		settings, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.settings.Disable(ctx, f.owner, f.boot.WorkspaceID, settings.Revision, true, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convID)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusCanceled || view.Approvals[0].ErrorCode != "ai_disabled" {
			t.Fatalf("approvals after disable = %+v", view.Approvals)
		}
		// Re-enable and retry: canceled approval never revives.
		if _, err := f.settings.Enable(ctx, f.owner, f.boot.WorkspaceID, settings.Revision+1, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		retried, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if atomic.LoadInt32(&executes) != 0 || retried.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("disabled approval revived: executes=%d approvals=%+v", executes, retried.Approvals)
		}
	})
	t.Run("membership removal cancels pending approval", func(t *testing.T) {
		f := newFixture(t)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
		convID, _, approvals := beginWriteProposal(t, f, tool, "approval-removed")
		// Add another member to remove the owner's pending approval membership.
		// Use the service hook directly through RemoveMember requires a second owner,
		// so simulate the atomic membership removal hook transaction.
		tx, err := f.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, f.boot.UserID); err != nil {
			t.Fatal(err)
		}
		if err := f.service.cancelPendingForUserTx(ctx, tx, f.boot.WorkspaceID, f.boot.UserID, f.now); err != nil {
			f.db.Exec(`ROLLBACK`)
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var status, code string
		if err := f.db.QueryRow(`SELECT status, error_code FROM ai_approvals WHERE workspace_id = ? AND conversation_id = ?`, f.boot.WorkspaceID, convID).Scan(&status, &code); err != nil {
			t.Fatal(err)
		}
		if status != ApprovalStatusCanceled || code != "membership_removed" || atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("membership removal approval status=%q code=%q executes=%d", status, code, executes)
		}
		_ = approvals
	})
}

func TestApprovalConcurrentDecisionsExecuteOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-concurrent")
	key := approvalKey(t, approvals[0])
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			decision := ApprovalDecisionApprove
			if index%2 == 1 {
				decision = ApprovalDecisionReject
			}
			_, errs[index] = f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, decision, identity.AuditContext{})
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("concurrent decision err = %v", err)
		}
	}
	if atomic.LoadInt32(&executes) > 1 {
		t.Fatalf("concurrent decisions executed %d times", executes)
	}
	view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 {
		t.Fatalf("approvals = %+v", view.Approvals)
	}
	status := view.Approvals[0].Status
	if status != ApprovalStatusCompleted && status != ApprovalStatusRejected && status != ApprovalStatusFailed && status != ApprovalStatusCanceled {
		t.Fatalf("terminal approval status = %q", status)
	}
}

func TestApprovalStopCancelsPendingWithoutUndoingExecutedAction(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, runID, approvals := beginWriteProposal(t, f, tool, "approval-stop")
	stopped, err := f.service.StopRun(ctx, f.owner, f.boot.WorkspaceID, convID, runID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(stopped.Approvals) != 1 || stopped.Approvals[0].Status != ApprovalStatusCanceled || stopped.Approvals[0].ErrorCode != "stopped_by_user" {
		t.Fatalf("stopped approvals = %+v", stopped.Approvals)
	}
	key := approvalKey(t, approvals[0])
	if _, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("stop did not prevent pending approval execution: %d", executes)
	}
	// An already completed action is not undone by Stop.
	g := newFixture(t)
	state2 := "1"
	var executes2 int32
	tool2 := testWriteTool("records_update_v1", identity.WorkspaceExport, &state2, &executes2)
	conv2, _, approvals2 := beginWriteProposal(t, g, tool2, "approval-stop-done")
	if _, err := g.service.DecideApproval(ctx, g.owner, g.session, g.boot.WorkspaceID, conv2, approvalKey(t, approvals2[0]), ApprovalDecisionApprove, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err := g.service.StopRun(ctx, g.owner, g.boot.WorkspaceID, conv2, func() int64 {
		v, _ := g.service.GetConversation(ctx, g.owner, g.boot.WorkspaceID, conv2)
		key, _ := ParseRunID(v.Run.ID)
		return key
	}(), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes2) != 1 || state2 != "2" || view.Approvals[0].Status != ApprovalStatusCompleted {
		t.Fatalf("completed action was undone or duplicated: executes=%d state=%q approvals=%+v", executes2, state2, view.Approvals)
	}
}

func TestApprovalUnknownOutcomeRemainsUnknownAndNeverRetries(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes, func(tool *workspacetools.Tool) {
		tool.Execute = func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Result, error) {
			atomic.AddInt32(&executes, 1)
			return workspacetools.Result{}, workspacetools.ErrOutcomeUnknown
		}
	})
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-unknown")
	key := approvalKey(t, approvals[0])
	view, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusUnknown || view.Approvals[0].OutcomeState != OutcomeUnknown || view.Approvals[0].ErrorCode != "tool_outcome_unknown" {
		t.Fatalf("unknown approval = %+v", view.Approvals)
	}
	if view.Run == nil || view.Run.Status != RunStatusOutcomeUnknown || view.Run.OutcomeState != OutcomeUnknown {
		t.Fatalf("unknown run = %+v", view.Run)
	}
	retried, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-unknown-retry"})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 || retried.Approvals[0].Status != ApprovalStatusUnknown {
		t.Fatalf("unknown outcome retried: executes=%d approvals=%+v", executes, retried.Approvals)
	}
}

func TestApprovalCrossWorkspaceAndOtherUserCannotDecide(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-isolation")
	key := approvalKey(t, approvals[0])
	var otherID int64
	if err := f.db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`,
		"other-approval@example.com", "unused", stamp(f.now)).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
		f.boot.WorkspaceID, otherID, identity.Member, stamp(f.now)); err != nil {
		t.Fatal(err)
	}
	assignReaderRole(t, f, otherID)
	other, err := f.auth.Authorize(ctx, identity.UserID(otherID), f.boot.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	otherSession, err := f.auth.CreateSession(ctx, identity.UserID(otherID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.DecideApproval(ctx, other, otherSession.Session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) && !errors.Is(err, ErrApprovalNotFound) {
		t.Fatalf("other user decision err = %v", err)
	}
	// Another workspace cannot address this conversation or approval.
	otherWorkspace, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.DecideApproval(ctx, f.owner, f.session, otherWorkspace, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) && !errors.Is(err, ErrApprovalNotFound) && !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("cross-workspace decision err = %v", err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("cross-user/workspace decision executed: %d", executes)
	}
}

func TestApprovalAuditFailureRollsBackDecisionAndExecution(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	convID, _, approvals := beginWriteProposal(t, f, tool, "approval-audit")
	key := approvalKey(t, approvals[0])
	if _, err := f.db.Exec(`CREATE TRIGGER fail_approval_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.approval.decided' BEGIN SELECT RAISE(ABORT, 'audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); err == nil {
		t.Fatal("decision succeeded despite audit failure")
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("decision executed despite audit failure: %d", executes)
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM ai_approvals WHERE workspace_id = ? AND conversation_id = ?`, f.boot.WorkspaceID, convID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != ApprovalStatusPending {
		t.Fatalf("approval status after audit rollback = %q", status)
	}
	// Executed outcome audit failure rolls back the outcome record after the
	// side effect. The claim remains dispatching -> visible unknown and never retried.
	if _, err := f.db.Exec(`DROP TRIGGER fail_approval_audit`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`CREATE TRIGGER fail_execution_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.approval.executed' BEGIN SELECT RAISE(ABORT, 'execution audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{}); err == nil {
		t.Fatal("execution succeeded despite outcome audit failure")
	}
	if atomic.LoadInt32(&executes) != 1 || state != "2" {
		t.Fatalf("executes=%d state=%q", executes, state)
	}
	view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusUnknown || view.Approvals[0].OutcomeState != OutcomeUnknown {
		t.Fatalf("audit-failed outcome not visible unknown: %+v", view.Approvals)
	}
	retried, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convID, key, ApprovalDecisionApprove, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 || retried.Approvals[0].Status != ApprovalStatusUnknown {
		t.Fatalf("ambiguous outcome retried: executes=%d approvals=%+v", executes, retried.Approvals)
	}
}

func TestWorkerWriteToolPausesRunWithoutExecutingAndRevokesDelegation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	f.service.RegisterTools(tool)
	req := sendRunForTool(t, f, "approval-worker-pause")
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin = %+v, %v", begin, err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("write tool executed at proposal: %d", executes)
	}
	if _, err := f.service.WorkerExecuteTool(ctx, delegationRequest(req, OperationRunTool), "call-1"); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("paused delegation still executes write: %v", err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("worker executed unapproved write: %d", executes)
	}
}
