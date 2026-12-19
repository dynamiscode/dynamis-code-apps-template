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
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func setAutoPolicy(t *testing.T, f *fixture, roles []workspaceai.RoleGrantInput, members []int64) workspaceai.Settings {
	t.Helper()
	ctx := context.Background()
	current, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	input := workspaceai.SaveInput{
		Revision: current.Revision, Provider: current.Provider, Model: current.Model,
		WorkspaceMonthlyBudgetCents: current.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      current.UserMonthlyBudgetCents,
		ConfirmAutoChange:           true,
		AutoRoleGrants:              roles,
		AutoMemberGrants:            members,
	}
	for _, option := range current.Models {
		input.Models = append(input.Models, workspaceai.ModelInput{
			Model: option.Model, ReasoningLevels: option.ReasoningLevels,
			MaxInputTokens:              option.MaxInputTokens,
			InputPriceMicrosPerMillion:  option.InputPriceMicrosPerMillion,
			OutputPriceMicrosPerMillion: option.OutputPriceMicrosPerMillion,
		})
	}
	for _, grant := range current.RoleGrants {
		input.RoleGrants = append(input.RoleGrants, workspaceai.RoleGrantInput{Role: grant.Role, Granted: grant.Granted})
	}
	input.MemberGrants = []int64{}
	for _, member := range current.Members {
		if member.ExplicitGrant {
			input.MemberGrants = append(input.MemberGrants, member.UserID)
		}
	}
	saved, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{})
	if err != nil {
		t.Fatalf("save Auto policy: %v", err)
	}
	return saved
}

func grantMemberAutoRole(t *testing.T, f *fixture) (identity.Principal, identity.Session) {
	t.Helper()
	member, session := addAssistantMember(t, f, "auto-member@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	setAutoPolicy(t, f, []workspaceai.RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}, nil)
	return member, session
}

func ordinaryTestWriteTool(name string, permission identity.Permission, state *string, executes *int32) workspacetools.Tool {
	return testWriteTool(name, permission, state, executes, func(tool *workspacetools.Tool) {
		tool.Classification = workspacetools.OrdinaryAction()
	})
}

func TestRequireApprovalDefaultAutoGrantAndModeSwitching(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := addAssistantMember(t, f, "member@example.com", identity.Member)
	view, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || view.CanUse || view.AutoAllowed || view.Reason != "access_denied" {
		t.Fatalf("ungranted context = %+v, %v", view, err)
	}
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Default"})
	if err != nil || created.Mode != ModeRequireApproval {
		t.Fatalf("default conversation = %+v, %v", created, err)
	}
	convKey, _ := ParseConversationID(created.ID)
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeAuto}, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("ungranted mode switch err = %v", err)
	}
	if _, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Denied", Mode: ModeAuto}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("ungranted create Auto err = %v", err)
	}
	ctxView, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || !ctxView.CanUse || ctxView.AutoAllowed || ctxView.Mode != ModeRequireApproval {
		t.Fatalf("member context before Auto grant = %+v, %v", ctxView, err)
	}

	setAutoPolicy(t, f, []workspaceai.RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}, nil)
	ctxView, err = f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || !ctxView.AutoAllowed || ctxView.AutoReason != "" {
		t.Fatalf("member context after Auto grant = %+v, %v", ctxView, err)
	}
	autoConv, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Auto", Mode: ModeAuto})
	if err != nil || autoConv.Mode != ModeAuto {
		t.Fatalf("create Auto conversation = %+v, %v", autoConv, err)
	}
	switched, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeAuto}, identity.AuditContext{RequestID: "mode-1"})
	if err != nil || switched.Conversation.Mode != ModeAuto || switched.Conversation.ModeReason != "" {
		t.Fatalf("switch to Auto = %+v, %v", switched, err)
	}
	var modeAudit string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.conversation.mode_updated' LIMIT 1`, f.boot.WorkspaceID).Scan(&modeAudit); err != nil || !strings.Contains(modeAudit, `"mode":"auto"`) {
		t.Fatalf("mode audit = %q, %v", modeAudit, err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted}, identity.AuditContext{}); !errors.Is(err, ErrModeConfirmationRequired) {
		t.Fatalf("unconfirmed Unrestricted mode error = %v", err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted, Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("ungranted Unrestricted mode error = %v", err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: "bogus"}, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown mode error = %v", err)
	}
	// Mode is locked while a run is active.
	active, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Run", ClientRequestID: "auto-run-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if active.Run == nil || active.Conversation.Mode != ModeAuto {
		t.Fatalf("active auto view = %+v", active)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeRequireApproval}, identity.AuditContext{}); !errors.Is(err, ErrModeLocked) {
		t.Fatalf("active mode switch err = %v", err)
	}
	runCtx, err := f.service.WorkerRunContext(ctx, delegationRequest(f.dispatcher.last(), OperationRunContext))
	if err != nil || runCtx.Mode != ModeAuto {
		t.Fatalf("worker auto context = %+v, %v", runCtx, err)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(f.dispatcher.last(), OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}
	back, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeRequireApproval}, identity.AuditContext{})
	if err != nil || back.Conversation.Mode != ModeRequireApproval {
		t.Fatalf("switch back = %+v, %v", back, err)
	}
	// Another workspace cannot change this conversation's mode.
	other, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SetConversationMode(ctx, f.owner, f.session, other, convKey, ConversationModeInput{Mode: ModeAuto}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace mode switch err = %v", err)
	}
}

func TestAutoOrdinaryActionRunsAutomaticallyAuditsAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := grantMemberAutoRole(t, f)
	state := "1"
	var executes int32
	tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
	f.service.RegisterTools(tool)
	view, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0,
		SendInput{Content: "Update the record", ClientRequestID: "auto-ordinary-1", Mode: ModeAuto}, identity.AuditContext{RequestID: "start-auto"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Conversation.Mode != ModeAuto {
		t.Fatalf("conversation mode = %q", view.Conversation.Mode)
	}
	req := f.dispatcher.last()
	result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || result.Status != ToolStatusCompleted {
		t.Fatalf("automatic begin = %+v, %v", result, err)
	}
	if atomic.LoadInt32(&executes) != 1 || state != "2" {
		t.Fatalf("automatic execution executes=%d state=%q", executes, state)
	}
	loaded, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Approvals) != 1 || loaded.Approvals[0].Status != ApprovalStatusCompleted || loaded.Approvals[0].Decision != ApprovalDecisionAuto ||
		loaded.Approvals[0].Mode != ModeAuto || loaded.Approvals[0].RiskClass != workspacetools.ActionClassOrdinary || loaded.Approvals[0].OperationID == "" {
		t.Fatalf("automatic approval card = %+v", loaded.Approvals)
	}
	if len(loaded.ToolCalls) != 1 || loaded.ToolCalls[0].Status != ToolStatusCompleted {
		t.Fatalf("automatic tool call = %+v", loaded.ToolCalls)
	}
	if loaded.Run == nil || loaded.Run.Status != RunStatusConnecting {
		t.Fatalf("automatic action should keep run active for the next model turn: %+v", loaded.Run)
	}
	// Audit intent and outcome truthfully distinguish automatic execution.
	var metadata string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.approval.auto_approved'`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatalf("auto approved audit: %v", err)
	}
	if !strings.Contains(metadata, `"decision":"auto"`) || !strings.Contains(metadata, `"mode":"auto"`) || !strings.Contains(metadata, `"riskClass":"ordinary"`) {
		t.Fatalf("auto approved audit metadata = %s", metadata)
	}
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.approval.executed'`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatalf("auto executed audit: %v", err)
	}
	if !strings.Contains(metadata, `"decision":"auto"`) || !strings.Contains(metadata, `"automatic":true`) || !strings.Contains(metadata, `"outcome":"succeeded"`) {
		t.Fatalf("auto executed audit metadata = %s", metadata)
	}
	// Retrying the same call ID returns the recorded outcome without executing twice.
	replayed, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || replayed.Status != ToolStatusCompleted || atomic.LoadInt32(&executes) != 1 {
		t.Fatalf("automatic replay = %+v executes=%d err=%v", replayed, executes, err)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}
	finished, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
	if err != nil || finished.Run == nil || finished.Run.Status != RunStatusCompleted {
		t.Fatalf("finished run = %+v, %v", finished.Run, err)
	}
}

func TestAutoRechecksRecordStateAndAutoGrantBeforeAutomaticExecution(t *testing.T) {
	ctx := context.Background()
	t.Run("record changed before dispatch", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		proposeCalls := 0
		tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
		original := tool.Propose
		tool.Propose = func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args json.RawMessage) (workspacetools.Proposal, error) {
			proposeCalls++
			proposal, err := original(ctx, actor, workspaceID, args)
			if proposeCalls == 2 {
				proposal.PreconditionHash = "state:changed"
			}
			return proposal, err
		}
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-stale", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-stale", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		if err != nil || result.Status != ToolStatusFailed || result.ErrorCode != "record_changed" {
			t.Fatalf("stale automatic result = %+v, %v", result, err)
		}
		if atomic.LoadInt32(&executes) != 0 || state != "1" || proposeCalls < 2 {
			t.Fatalf("stale automatic action ran: executes=%d state=%q proposeCalls=%d", executes, state, proposeCalls)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusFailed || view.Approvals[0].ErrorCode != "record_changed" {
			t.Fatalf("stale approval = %+v, %v", view.Approvals, err)
		}
		if view.Run == nil || view.Run.Status != RunStatusConnecting {
			t.Fatalf("stale action run = %+v", view.Run)
		}
	})
	t.Run("auto grant revoked before dispatch", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		proposeCalls := 0
		tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
		original := tool.Propose
		tool.Propose = func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args json.RawMessage) (workspacetools.Proposal, error) {
			proposeCalls++
			if proposeCalls == 2 {
				_, _ = f.db.Exec(`DELETE FROM ai_auto_member_grants WHERE workspace_id = ?`, f.boot.WorkspaceID)
				_, _ = f.db.Exec(`UPDATE ai_auto_role_grants SET granted = 0 WHERE workspace_id = ? AND role = 'member'`, f.boot.WorkspaceID)
			}
			return original(ctx, actor, workspaceID, args)
		}
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-revoked-race", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-revoked", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		if err != nil || result.Status != ToolStatusFailed || result.ErrorCode != PolicyReasonAutoRevoked {
			t.Fatalf("revoked automatic result = %+v, %v", result, err)
		}
		if atomic.LoadInt32(&executes) != 0 || state != "1" {
			t.Fatalf("revoked automatic action executed: executes=%d state=%q", executes, state)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil {
			t.Fatal(err)
		}
		if view.Conversation.Mode != ModeRequireApproval || view.Conversation.ModeReason != PolicyReasonAutoRevoked {
			t.Fatalf("conversation after automatic revocation = %+v", view.Conversation)
		}
		if view.Run == nil || view.Run.Status != RunStatusStopped || view.Run.ErrorCode != PolicyReasonAutoRevoked {
			t.Fatalf("run after automatic revocation = %+v", view.Run)
		}
		if len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusCanceled || view.Approvals[0].ErrorCode != PolicyReasonAutoRevoked {
			t.Fatalf("approval after automatic revocation = %+v", view.Approvals)
		}
	})
}

func TestAutoHighRiskAndUnclassifiedRequireApprovalExactBinding(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name     string
		class    workspacetools.ActionClassification
		want     string
		category string
	}{
		{name: "high-risk financial", class: workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), want: workspacetools.ActionClassHighRisk, category: workspacetools.ActionCategoryFinancial},
		{name: "unclassified", class: workspacetools.ActionClassification{}, want: workspacetools.ActionClassUnclassified},
		{name: "stale classification version", class: workspacetools.ActionClassification{Class: workspacetools.ActionClassOrdinary, Version: "old"}, want: workspacetools.ActionClassUnclassified},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			member, memberSession := grantMemberAutoRole(t, f)
			state := "1"
			var executes int32
			tool := testWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes, func(tool *workspacetools.Tool) {
				tool.Classification = tc.class
			})
			f.service.RegisterTools(tool)
			if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-high-" + strings.ReplaceAll(tc.name, " ", "-"), Mode: ModeAuto}, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			req := f.dispatcher.last()
			begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
			if err != nil || begin.Status != ToolStatusAwaitingApproval {
				t.Fatalf("begin high-risk/unclassified = %+v, %v", begin, err)
			}
			if atomic.LoadInt32(&executes) != 0 || state != "1" {
				t.Fatalf("paused automatic action executed: %d", executes)
			}
			view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
			if err != nil || len(view.Approvals) != 1 {
				t.Fatalf("approvals = %+v, %v", view.Approvals, err)
			}
			approval := view.Approvals[0]
			if approval.Status != ApprovalStatusPending || approval.Mode != ModeAuto || approval.RiskClass != tc.want || approval.RiskCategory != tc.category {
				t.Fatalf("approval classification = %+v", approval)
			}
			if !strings.Contains(string(approval.Arguments), `"recordId":"r1"`) || !strings.Contains(string(approval.Arguments), `"value":"new"`) {
				t.Fatalf("approval arguments not exact: %s", approval.Arguments)
			}
			key := approvalKey(t, approval)
			if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{RequestID: "approve-auto-high"}); err != nil {
				t.Fatalf("approve in Auto mode: %v", err)
			}
			if atomic.LoadInt32(&executes) != 1 || state != "2" {
				t.Fatalf("approved Auto high-risk action executes=%d state=%q", executes, state)
			}
			finished, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
			if err != nil || finished.Approvals[0].Status != ApprovalStatusCompleted || finished.Approvals[0].Decision != ApprovalDecisionApprove || finished.Approvals[0].Mode != ModeAuto {
				t.Fatalf("finished approval = %+v, %v", finished.Approvals, err)
			}
			var metadata string
			if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.approval.executed' ORDER BY id DESC LIMIT 1`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(metadata, `"decision":"approve"`) || !strings.Contains(metadata, `"mode":"auto"`) {
				t.Fatalf("human approval audit metadata = %s", metadata)
			}
		})
	}
}

func TestAutoGrantRevocationAndDemotionReturnSafeModeWithoutRevival(t *testing.T) {
	ctx := context.Background()
	t.Run("owner revokes Auto grant", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes, func(tool *workspacetools.Tool) {
			tool.Classification = workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial)
		})
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-revoke-pending", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || len(view.Approvals) != 1 {
			t.Fatal(err)
		}
		approval := view.Approvals[0]
		setAutoPolicy(t, f, []workspaceai.RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
		}, nil)
		after, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil {
			t.Fatal(err)
		}
		if after.Conversation.Mode != ModeRequireApproval || after.Conversation.ModeReason != PolicyReasonAutoRevoked {
			t.Fatalf("conversation after Auto revoke = %+v", after.Conversation)
		}
		if after.Run == nil || after.Run.Status != RunStatusStopped || after.Run.ErrorCode != PolicyReasonAutoRevoked {
			t.Fatalf("run after Auto revoke = %+v", after.Run)
		}
		if len(after.Approvals) != 1 || after.Approvals[0].Status != ApprovalStatusCanceled || after.Approvals[0].ErrorCode != PolicyReasonAutoRevoked {
			t.Fatalf("approval after Auto revoke = %+v", after.Approvals)
		}
		ctxAfter, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
		if err != nil || ctxAfter.AutoAllowed {
			t.Fatalf("context after revoke = %+v, %v", ctxAfter, err)
		}
		// Restoring the grant and retrying does not revive the canceled approval.
		setAutoPolicy(t, f, []workspaceai.RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
		}, nil)
		key := approvalKey(t, approval)
		retried, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if atomic.LoadInt32(&executes) != 0 || len(retried.Approvals) != 1 || retried.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("restored Auto revived approval: executes=%d approvals=%+v", executes, retried.Approvals)
		}
		reloaded, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || reloaded.Conversation.Mode != ModeRequireApproval {
			t.Fatalf("restored Auto did not keep safe conversation mode: %+v, %v", reloaded.Conversation, err)
		}
	})
	t.Run("role demotion loses role-based Auto", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := addAssistantMember(t, f, "demote@example.com", identity.Member)
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			for i := range input.RoleGrants {
				if input.RoleGrants[i].Role == identity.Member || input.RoleGrants[i].Role == identity.Admin {
					input.RoleGrants[i].Granted = true
				}
			}
		})
		setAutoPolicy(t, f, []workspaceai.RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
		}, nil)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes, func(tool *workspacetools.Tool) {
			tool.Classification = workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial)
		})
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-demote", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || len(view.Approvals) != 1 {
			t.Fatal(err)
		}
		approval := view.Approvals[0]
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Admin, f.boot.WorkspaceID, member.UserID); err != nil {
			t.Fatal(err)
		}
		key := approvalKey(t, approval)
		if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
			t.Fatalf("demoted approval err = %v", err)
		}
		if atomic.LoadInt32(&executes) != 0 || state != "1" {
			t.Fatalf("demoted approval executed: executes=%d state=%q", executes, state)
		}
		after, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || after.Conversation.Mode != ModeRequireApproval || after.Conversation.ModeReason != PolicyReasonAutoRevoked || after.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("after demoted approval = %+v, %+v, %v", after.Conversation, after.Approvals, err)
		}
		// Another read view also shows the safe available mode and reason.
		demoted, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || demoted.Conversation.Mode != ModeRequireApproval || demoted.Conversation.ModeReason != PolicyReasonAutoRevoked {
			t.Fatalf("demoted conversation = %+v, %v", demoted.Conversation, err)
		}
		// Restoring the role does not revive the canceled approval.
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Member, f.boot.WorkspaceID, member.UserID); err != nil {
			t.Fatal(err)
		}
		retried, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil || atomic.LoadInt32(&executes) != 0 || retried.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("restored role revived approval: executes=%d approvals=%+v err=%v", executes, retried.Approvals, err)
		}
	})
}

func TestAutoUnknownOutcomeAuditFailureAndCrossWorkspace(t *testing.T) {
	ctx := context.Background()
	t.Run("audit failure before automatic execution rolls back", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-audit-before", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if _, err := f.db.Exec(`CREATE TRIGGER fail_auto_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.approval.auto_approved' BEGIN SELECT RAISE(ABORT, 'audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err == nil {
			t.Fatal("automatic begin succeeded despite audit failure")
		}
		if atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("audit failure executed action: %d", executes)
		}
		var toolCalls int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_tool_calls WHERE workspace_id = ? AND run_id = ?`, f.boot.WorkspaceID, req.RunID).Scan(&toolCalls); err != nil || toolCalls != 0 {
			t.Fatalf("audit failure left tool call rows: %d, %v", toolCalls, err)
		}
	})
	t.Run("unknown outcome is honest and not retried", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
		tool.Execute = func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Result, error) {
			atomic.AddInt32(&executes, 1)
			return workspacetools.Result{}, workspacetools.ErrOutcomeUnknown
		}
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-unknown", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-unknown", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		if err != nil || result.Status != ToolStatusUnknown || result.ErrorCode != "outcome_unknown" {
			t.Fatalf("unknown automatic result = %+v, %v", result, err)
		}
		retry, retryErr := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-unknown", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		if retryErr == nil && retry.Status != ToolStatusUnknown || atomic.LoadInt32(&executes) != 1 {
			t.Fatalf("unknown automatic retry = %+v executes=%d err=%v", retry, executes, retryErr)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil {
			t.Fatal(err)
		}
		if view.Approvals[0].Status != ApprovalStatusUnknown || view.Approvals[0].OutcomeState != OutcomeUnknown || view.Run == nil || view.Run.Status != RunStatusOutcomeUnknown {
			t.Fatalf("unknown automatic view = %+v run=%+v", view.Approvals, view.Run)
		}
	})
	t.Run("audit failure recording outcome leaves unknown and never retries", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-audit-outcome", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if _, err := f.db.Exec(`CREATE TRIGGER fail_auto_outcome_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.approval.executed' BEGIN SELECT RAISE(ABORT, 'audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-audit", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err == nil {
			t.Fatal("automatic begin succeeded despite outcome audit failure")
		}
		if atomic.LoadInt32(&executes) != 1 || state != "2" {
			t.Fatalf("outcome audit failure executes=%d state=%q", executes, state)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || len(view.Approvals) != 1 || view.Approvals[0].Status != ApprovalStatusUnknown || view.Approvals[0].OutcomeState != OutcomeUnknown {
			t.Fatalf("audit failure approval = %+v, %v", view.Approvals, err)
		}
		retry, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-audit", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		if err != nil || atomic.LoadInt32(&executes) != 1 || retry.Status != ToolStatusUnknown {
			t.Fatalf("audit failure retry = %+v executes=%d err=%v", retry, executes, err)
		}
	})
	t.Run("cross-workspace auto conversation cannot be addressed", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberAutoRole(t, f)
		state := "1"
		var executes int32
		tool := testWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes, func(tool *workspacetools.Tool) {
			tool.Classification = workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial)
		})
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-cross", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, req.ConversationID)
		if err != nil || len(view.Approvals) != 1 {
			t.Fatal(err)
		}
		other, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		key := approvalKey(t, view.Approvals[0])
		if _, err := f.service.DecideApproval(ctx, f.owner, f.session, other, req.ConversationID, key, ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) && !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("cross-workspace auto approval err = %v", err)
		}
		wrongWorkspace := delegationRequest(req, OperationRunTool)
		wrongWorkspace.WorkspaceID = other
		if _, err := f.service.WorkerBeginTool(ctx, wrongWorkspace, "call-x", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); !errors.Is(err, ErrDelegationInvalid) && !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("cross-workspace worker begin err = %v", err)
		}
		if atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("cross-workspace auto executed: %d", executes)
		}
	})
}

func TestAutoConcurrentBeginExecutesAtMostOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := grantMemberAutoRole(t, f)
	state := "1"
	var executes int32
	tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)
	f.service.RegisterTools(tool)
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-concurrent", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	var wg sync.WaitGroup
	results := make([]ToolCallResult, 3)
	errs := make([]error, 3)
	for i := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], errs[index] = f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
		}(i)
	}
	wg.Wait()
	if got := atomic.LoadInt32(&executes); got != 1 {
		t.Fatalf("concurrent automatic actions executed %d times, errors=%v", got, errs)
	}
	if state != "2" {
		t.Fatalf("state after concurrent automatic action = %q", state)
	}
	for i, result := range results {
		if errs[i] != nil {
			t.Fatalf("concurrent begin %d error = %v", i, errs[i])
		}
		if result.Status != ToolStatusCompleted && !(result.Status == ToolStatusUnknown && result.ErrorCode == "outcome_unknown") {
			t.Fatalf("concurrent begin %d result = %+v", i, result)
		}
	}
}

func TestAutoConcurrentBeginReportsUnknownWhileDispatching(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		testAutoConcurrentBeginReportsUnknownWhileDispatching(t, newFixture(t))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		testAutoConcurrentBeginReportsUnknownWhileDispatching(t, newFixtureOnDB(t, testdb.Postgres(t), config.Postgres))
	})
}

func testAutoConcurrentBeginReportsUnknownWhileDispatching(t *testing.T, f *fixture) {
	t.Helper()
	member, memberSession := grantMemberAutoRole(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()

	state := "1"
	var executes int32
	tool := ordinaryTestWriteTool("records_update_v1", identity.WorkspaceRead, &state, &executes)

	type gate struct {
		entered chan struct{}
		release chan struct{}
	}
	wait := func(ch chan struct{}, phase string) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatalf("waiting for %s: %v", phase, ctx.Err())
		}
	}
	pause := func(g gate) error {
		close(g.entered)
		select {
		case <-g.release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	first := gate{make(chan struct{}), make(chan struct{})}
	duplicate := gate{make(chan struct{}), make(chan struct{})}
	running := gate{make(chan struct{}), make(chan struct{})}
	var proposals atomic.Int32
	propose := tool.Propose
	tool.Propose = func(callCtx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args json.RawMessage) (workspacetools.Proposal, error) {
		// Each start proposes before recording intent, then rechecks immediately before claiming execution.
		switch proposals.Add(1) {
		case 2:
			if err := pause(first); err != nil {
				return workspacetools.Proposal{}, err
			}
		case 4:
			if err := pause(duplicate); err != nil {
				return workspacetools.Proposal{}, err
			}
		}
		return propose(callCtx, actor, workspaceID, args)
	}
	execute := tool.Execute
	var started atomic.Bool
	tool.Execute = func(callCtx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args json.RawMessage) (workspacetools.Result, error) {
		if started.CompareAndSwap(false, true) {
			if err := pause(running); err != nil {
				return workspacetools.Result{}, err
			}
		}
		return execute(callCtx, actor, workspaceID, args)
	}
	f.service.RegisterTools(tool)
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Update", ClientRequestID: "auto-dispatch-race", Mode: ModeAuto}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := delegationRequest(f.dispatcher.last(), OperationRunTool)
	begin := func() (ToolCallResult, error) {
		return f.service.WorkerBeginTool(ctx, req, "call-1", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	}
	type reply struct {
		result ToolCallResult
		err    error
	}
	start := func() <-chan reply {
		done := make(chan reply, 1)
		wg.Go(func() {
			result, err := begin()
			done <- reply{result, err}
		})
		return done
	}

	winner := start()
	wait(first.entered, "first dispatch recheck")
	loser := start()
	wait(duplicate.entered, "duplicate dispatch recheck")
	close(first.release)
	wait(running.entered, "tool execution")
	close(duplicate.release)

	checkInFlight := func(label string, result ToolCallResult, err error) {
		t.Helper()
		if err != nil || result.CallID != "call-1" || result.ToolName != tool.Name ||
			result.Status != ToolStatusUnknown || result.ErrorCode != "outcome_unknown" {
			t.Errorf("%s = %+v, %v; want unknown (outcome_unknown)", label, result, err)
		}
	}
	select {
	case response := <-loser:
		checkInFlight("duplicate that already started dispatch", response.result, response.err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	result, err := begin()
	checkInFlight("duplicate arriving during execution", result, err)
	close(running.release)

	select {
	case response := <-winner:
		if response.err != nil || response.result.Status != ToolStatusCompleted {
			t.Fatalf("winning begin = %+v, %v", response.result, response.err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	replayed, err := begin()
	var output map[string]string
	if err != nil || replayed.Status != ToolStatusCompleted || json.Unmarshal(replayed.Output, &output) != nil ||
		output["recordId"] != "r1" || output["value"] != "new" {
		t.Fatalf("replay after dispatch = %+v, %v", replayed, err)
	}
	if got := atomic.LoadInt32(&executes); got != 1 || state != "2" {
		t.Fatalf("automatic execution executes=%d state=%q", got, state)
	}
}
