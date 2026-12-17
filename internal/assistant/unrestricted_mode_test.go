package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func configureModeGrants(t *testing.T, f *fixture, memberUserID int64, autoRoleMember, unrestrictedRoleMember, autoMember, unrestrictedMember bool) workspaceai.Settings {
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
		ConfirmAutoChange:           true, ConfirmUnrestrictedChange: true,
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
	input.AutoRoleGrants = []workspaceai.RoleGrantInput{
		{Role: identity.Admin, Granted: false},
		{Role: identity.Member, Granted: autoRoleMember},
		{Role: identity.Viewer, Granted: false},
	}
	input.UnrestrictedRoleGrants = []workspaceai.RoleGrantInput{
		{Role: identity.Admin, Granted: false},
		{Role: identity.Member, Granted: unrestrictedRoleMember},
		{Role: identity.Viewer, Granted: false},
	}
	input.AutoMemberGrants = []int64{}
	if autoMember {
		input.AutoMemberGrants = []int64{memberUserID}
	}
	input.UnrestrictedMemberGrants = []int64{}
	if unrestrictedMember {
		input.UnrestrictedMemberGrants = []int64{memberUserID}
	}
	saved, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{})
	if err != nil {
		t.Fatalf("configure mode grants: %v", err)
	}
	return saved
}

func grantMemberUnrestrictedRole(t *testing.T, f *fixture) (identity.Principal, identity.Session) {
	t.Helper()
	member, session := addAssistantMember(t, f, "unrestricted-member@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	configureModeGrants(t, f, int64(member.UserID), true, true, false, false)
	return member, session
}

func activateUnrestrictedConversation(t *testing.T, f *fixture, actor identity.Principal, session identity.Session, conversationKey int64) ConversationView {
	t.Helper()
	view, err := f.service.SetConversationMode(context.Background(), actor, session, f.boot.WorkspaceID, conversationKey, ConversationModeInput{
		Mode: ModeUnrestricted, Confirmed: true,
	}, identity.AuditContext{RequestID: "activate-unrestricted"})
	if err != nil {
		t.Fatalf("activate Unrestricted: %v", err)
	}
	if view.Conversation.Mode != ModeUnrestricted {
		t.Fatalf("activated conversation mode = %q", view.Conversation.Mode)
	}
	return view
}

func unrestrictedWriteTool(name string, classification workspacetools.ActionClassification, state *string, executes *int32) workspacetools.Tool {
	return testWriteTool(name, identity.WorkspaceRead, state, executes, func(tool *workspacetools.Tool) {
		tool.Classification = classification
		tool.AuditAction = "record.update"
		tool.Recovery = "Restore the previous value from audit history."
	})
}

func TestUnrestrictedRequiresBothGrantsConfirmationAndCrossWorkspace(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := addAssistantMember(t, f, "unrestricted@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	configureModeGrants(t, f, int64(member.UserID), true, false, false, false)
	view, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || !view.AutoAllowed || view.UnrestrictedAllowed || view.UnrestrictedReason != "unrestricted_not_granted" {
		t.Fatalf("auto-only context = %+v, %v", view, err)
	}
	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Work"})
	if err != nil || created.Mode != ModeRequireApproval {
		t.Fatalf("default conversation = %+v, %v", created, err)
	}
	convKey, _ := ParseConversationID(created.ID)
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted}, identity.AuditContext{}); !errors.Is(err, ErrModeConfirmationRequired) {
		t.Fatalf("unconfirmed activation error = %v", err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted, Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("missing Unrestricted grant activation error = %v", err)
	}
	if _, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "New", Mode: ModeUnrestricted}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("create Unrestricted conversation error = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "New work", ClientRequestID: "new-unrestricted", Mode: ModeUnrestricted}, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("new conversation Unrestricted send error = %v", err)
	}

	configureModeGrants(t, f, int64(member.UserID), true, true, false, false)
	view, err = f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || !view.AutoAllowed || !view.UnrestrictedAllowed || view.UnrestrictedReason != "" {
		t.Fatalf("eligible context = %+v, %v", view, err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted}, identity.AuditContext{}); !errors.Is(err, ErrModeConfirmationRequired) {
		t.Fatalf("unconfirmed activation after grant error = %v", err)
	}
	activated := activateUnrestrictedConversation(t, f, member, memberSession, convKey)
	if activated.Conversation.ModeReason != "" {
		t.Fatalf("activated mode reason = %q", activated.Conversation.ModeReason)
	}
	var metadata string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.conversation.mode_updated' ORDER BY id DESC LIMIT 1`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(metadata, `"mode":"unrestricted"`) || !strings.Contains(metadata, `"confirmed":true`) || !strings.Contains(metadata, `"conversationTitle":"Work"`) {
		t.Fatalf("Unrestricted activation audit = %s", metadata)
	}

	other, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := f.settings.UnrestrictedFor(ctx, other, member.UserID, identity.Member); err != nil || decision.Allowed {
		t.Fatalf("cross-workspace UnrestrictedFor = %+v, %v", decision, err)
	}
	if _, err := f.service.SetConversationMode(ctx, f.owner, f.session, other, convKey, ConversationModeInput{Mode: ModeUnrestricted, Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace mode activation error = %v", err)
	}

	// Revoking Auto also removes effective Unrestricted eligibility and returns
	// the conversation to Require approval.
	configureModeGrants(t, f, int64(member.UserID), false, true, false, false)
	reloaded, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || reloaded.Conversation.Mode != ModeRequireApproval || reloaded.Conversation.ModeReason != PolicyReasonAutoRevoked {
		t.Fatalf("conversation after Auto revoke = %+v, %v", reloaded.Conversation, err)
	}
	view, err = f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || view.UnrestrictedAllowed || view.UnrestrictedReason != "auto_not_granted" {
		t.Fatalf("context after Auto revoke = %+v, %v", view, err)
	}
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{Mode: ModeUnrestricted, Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
		t.Fatalf("activation after Auto revoke error = %v", err)
	}
	// Restored Auto does not silently reactivate the old conversation.
	configureModeGrants(t, f, int64(member.UserID), true, true, false, false)
	restored, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || restored.Conversation.Mode != ModeRequireApproval {
		t.Fatalf("conversation after restoring grants = %+v, %v", restored.Conversation, err)
	}

	// Revoking only the Unrestricted grant also returns to Require approval.
	activateUnrestrictedConversation(t, f, member, memberSession, convKey)
	configureModeGrants(t, f, int64(member.UserID), true, false, false, false)
	revoked, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || revoked.Conversation.Mode != ModeRequireApproval || revoked.Conversation.ModeReason != PolicyReasonUnrestrictedRevoked {
		t.Fatalf("conversation after Unrestricted revoke = %+v, %v", revoked.Conversation, err)
	}
}

func TestUnrestrictedConversationSwitchResetsMode(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := grantMemberUnrestrictedRole(t, f)
	first, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	firstKey, _ := ParseConversationID(first.ID)
	secondKey, _ := ParseConversationID(second.ID)
	activateUnrestrictedConversation(t, f, member, memberSession, firstKey)

	state := "1"
	var executes int32
	tool := unrestrictedWriteTool("transactions_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &executes)
	f.service.RegisterTools(tool)
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, firstKey, SendInput{Content: "Change transaction", ClientRequestID: "switch-run"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-switch", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin before switch = %+v, %v", begin, err)
	}
	// Opening another conversation switches away and restores Require approval.
	fromSecond, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, secondKey)
	if err != nil || fromSecond.Conversation.Mode != ModeRequireApproval {
		t.Fatalf("second conversation = %+v, %v", fromSecond.Conversation, err)
	}
	reopened, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, firstKey)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Conversation.Mode != ModeRequireApproval || reopened.Conversation.ModeReason != PolicyReasonUnrestrictedSwitched {
		t.Fatalf("reopened first conversation = %+v", reopened.Conversation)
	}
	if reopened.Run == nil || reopened.Run.Status != RunStatusStopped || reopened.Run.ErrorCode != PolicyReasonUnrestrictedSwitched {
		t.Fatalf("run after switch = %+v", reopened.Run)
	}
	if len(reopened.Approvals) != 1 || reopened.Approvals[0].Status != ApprovalStatusCanceled || reopened.Approvals[0].ErrorCode != PolicyReasonUnrestrictedSwitched {
		t.Fatalf("approval after switch = %+v", reopened.Approvals)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("conversation switch executed action: %d", executes)
	}
	if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, firstKey, approvalKey(t, reopened.Approvals[0]), ApprovalDecisionApprove, identity.AuditContext{}); err != nil && !errors.Is(err, ErrRunNotActive) && !errors.Is(err, ErrApprovalNotPending) {
		t.Fatalf("approving canceled switch proposal error = %v", err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("canceled switch approval executed: %d", executes)
	}

	// A newly created conversation resets the prior Unrestricted conversation.
	activateUnrestrictedConversation(t, f, member, memberSession, firstKey)
	third, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Third"})
	if err != nil || third.Mode != ModeRequireApproval {
		t.Fatalf("new conversation = %+v, %v", third, err)
	}
	afterCreate, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, firstKey)
	if err != nil || afterCreate.Conversation.Mode != ModeRequireApproval || afterCreate.Conversation.ModeReason != PolicyReasonUnrestrictedSwitched {
		t.Fatalf("first conversation after new conversation = %+v, %v", afterCreate.Conversation, err)
	}
}

func TestUnrestrictedAutomaticOrdinaryAndApprovalGatedActions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := grantMemberUnrestrictedRole(t, f)
	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Unrestricted work"})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(created.ID)
	activateUnrestrictedConversation(t, f, member, memberSession, convKey)

	state := "1"
	var ordinaryExecutes, highRiskExecutes, destructiveExecutes, unclassifiedExecutes int32
	ordinary := unrestrictedWriteTool("ordinary_update_v1", workspacetools.OrdinaryAction(), &state, &ordinaryExecutes)
	highRisk := unrestrictedWriteTool("high_risk_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &highRiskExecutes)
	destructive := unrestrictedWriteTool("destructive_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryDestructive), &state, &destructiveExecutes)
	unclassified := testWriteTool("unclassified_update_v1", identity.WorkspaceRead, &state, &unclassifiedExecutes)
	f.service.RegisterTools(ordinary, highRisk, destructive, unclassified)
	f.settings.SetUnrestrictedCatalog(func() []workspacetools.Tool {
		return []workspacetools.Tool{ordinary, highRisk, destructive, unclassified}
	})
	f.settings.SetUnrestrictedCatalogFixture(true)
	enableExceptionForMember(t, f, member, ordinary.Name, true)
	args := json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)

	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Ordinary", ClientRequestID: "unrestricted-ordinary"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-ordinary", ordinary.Name, args)
	if err != nil || begin.Status != ToolStatusCompleted {
		t.Fatalf("ordinary automatic begin = %+v, %v", begin, err)
	}
	if atomic.LoadInt32(&ordinaryExecutes) != 1 || state != "2" {
		t.Fatalf("ordinary automatic executes=%d state=%q", ordinaryExecutes, state)
	}
	replay, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-ordinary", ordinary.Name, args)
	if err != nil || replay.Status != ToolStatusCompleted || atomic.LoadInt32(&ordinaryExecutes) != 1 {
		t.Fatalf("ordinary automatic replay = %+v executes=%d err=%v", replay, ordinaryExecutes, err)
	}
	view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Approvals) != 1 || view.Approvals[0].Mode != ModeUnrestricted || view.Approvals[0].Decision != ApprovalDecisionAuto ||
		view.Approvals[0].Status != ApprovalStatusCompleted || view.Approvals[0].RiskClass != workspacetools.ActionClassOrdinary {
		t.Fatalf("ordinary automatic approval = %+v", view.Approvals)
	}
	var metadata string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.approval.executed' ORDER BY id DESC LIMIT 1`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(metadata, `"mode":"unrestricted"`) || !strings.Contains(metadata, `"decision":"auto"`) || !strings.Contains(metadata, `"automatic":true`) || !strings.Contains(metadata, `"outcome":"succeeded"`) {
		t.Fatalf("ordinary automatic audit = %s", metadata)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}

	// High-risk, destructive and unclassified actions still require explicit approval.
	cases := []struct {
		name     string
		tool     workspacetools.Tool
		executes *int32
		class    string
		category string
	}{
		{name: "high-risk financial", tool: highRisk, executes: &highRiskExecutes, class: workspacetools.ActionClassHighRisk, category: workspacetools.ActionCategoryFinancial},
		{name: "mandatory destructive approval", tool: destructive, executes: &destructiveExecutes, class: workspacetools.ActionClassHighRisk, category: workspacetools.ActionCategoryDestructive},
		{name: "unclassified", tool: unclassified, executes: &unclassifiedExecutes, class: workspacetools.ActionClassUnclassified},
	}
	for index, tc := range cases {
		requestID := "unrestricted-gated-" + strings.ReplaceAll(tc.name, " ", "-")
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: tc.name, ClientRequestID: requestID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		callID := "call-gated-" + string(rune('a'+index))
		begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), callID, tc.tool.Name, args)
		if err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("%s begin = %+v, %v", tc.name, begin, err)
		}
		if atomic.LoadInt32(tc.executes) != 0 {
			t.Fatalf("%s executed automatically: %d", tc.name, tc.executes)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || len(view.Approvals) < 1 {
			t.Fatalf("%s approvals = %+v, %v", tc.name, view.Approvals, err)
		}
		approval := view.Approvals[len(view.Approvals)-1]
		if approval.Status != ApprovalStatusPending || approval.Mode != ModeUnrestricted || approval.RiskClass != tc.class || approval.RiskCategory != tc.category {
			t.Fatalf("%s approval = %+v", tc.name, approval)
		}
		if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, approval), ApprovalDecisionReject, identity.AuditContext{}); err != nil {
			t.Fatalf("%s reject: %v", tc.name, err)
		}
		if atomic.LoadInt32(tc.executes) != 0 {
			t.Fatalf("%s executed after rejection: %d", tc.name, tc.executes)
		}
	}
}

func TestUnrestrictedRevocationDemotionMembershipAndAIDisable(t *testing.T) {
	ctx := context.Background()
	t.Run("owner revokes Unrestricted and restores without reviving", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberUnrestrictedRole(t, f)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Revocation"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("transactions_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Pending", ClientRequestID: "unrestricted-revoke"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-revoke", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || len(view.Approvals) != 1 {
			t.Fatalf("approvals = %+v, %v", view.Approvals, err)
		}
		approval := view.Approvals[0]
		configureModeGrants(t, f, int64(member.UserID), true, false, false, false)
		after, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || after.Conversation.Mode != ModeRequireApproval || after.Conversation.ModeReason != PolicyReasonUnrestrictedRevoked {
			t.Fatalf("after revoke conversation = %+v, %v", after.Conversation, err)
		}
		if after.Run == nil || after.Run.Status != RunStatusStopped || after.Run.ErrorCode != PolicyReasonUnrestrictedRevoked {
			t.Fatalf("after revoke run = %+v", after.Run)
		}
		if len(after.Approvals) != 1 || after.Approvals[0].Status != ApprovalStatusCanceled || after.Approvals[0].ErrorCode != PolicyReasonUnrestrictedRevoked {
			t.Fatalf("after revoke approval = %+v", after.Approvals)
		}
		configureModeGrants(t, f, int64(member.UserID), true, true, false, false)
		retried, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, approval), ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if atomic.LoadInt32(&executes) != 0 || len(retried.Approvals) != 1 || retried.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("restored Unrestricted revived approval: executes=%d approvals=%+v", executes, retried.Approvals)
		}
		stillSafe, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || stillSafe.Conversation.Mode != ModeRequireApproval {
			t.Fatalf("restored grants changed conversation mode: %+v, %v", stillSafe.Conversation, err)
		}
	})
	t.Run("role demotion loses effective Unrestricted", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := addAssistantMember(t, f, "demote-unrestricted@example.com", identity.Member)
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			for i := range input.RoleGrants {
				if input.RoleGrants[i].Role == identity.Member || input.RoleGrants[i].Role == identity.Admin {
					input.RoleGrants[i].Granted = true
				}
			}
		})
		configureModeGrants(t, f, int64(member.UserID), true, true, false, false)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Demotion"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("transactions_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Pending", ClientRequestID: "unrestricted-demote"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-demote", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || len(view.Approvals) != 1 {
			t.Fatalf("approvals = %+v, %v", view.Approvals, err)
		}
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Admin, f.boot.WorkspaceID, member.UserID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, view.Approvals[0]), ApprovalDecisionApprove, identity.AuditContext{}); !errors.Is(err, ErrModeNotGranted) {
			t.Fatalf("demoted Unrestricted approval error = %v", err)
		}
		if atomic.LoadInt32(&executes) != 0 || state != "1" {
			t.Fatalf("demoted Unrestricted approval executed: executes=%d state=%q", executes, state)
		}
		after, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || after.Conversation.Mode != ModeRequireApproval || after.Conversation.ModeReason != PolicyReasonAutoRevoked || after.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("after demotion = %+v, %+v, %v", after.Conversation, after.Approvals, err)
		}
		if _, err := f.db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Member, f.boot.WorkspaceID, member.UserID); err != nil {
			t.Fatal(err)
		}
		retried, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, view.Approvals[0]), ApprovalDecisionApprove, identity.AuditContext{})
		if err != nil || atomic.LoadInt32(&executes) != 0 || retried.Approvals[0].Status != ApprovalStatusCanceled {
			t.Fatalf("restored role revived approval: executes=%d approvals=%+v err=%v", executes, retried.Approvals, err)
		}
	})
	t.Run("membership removal cancels pending Unrestricted approval", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberUnrestrictedRole(t, f)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Membership"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("transactions_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Pending", ClientRequestID: "unrestricted-membership"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-membership", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		var memberRowID int64
		if err := f.db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, member.UserID).Scan(&memberRowID); err != nil {
			t.Fatal(err)
		}
		f.dispatcher.cancelErr = errors.New("worker unavailable")
		if err := f.auth.RemoveMember(ctx, f.owner, identity.MemberID(memberRowID), identity.AuditContext{}); err != nil {
			t.Fatalf("remove member: %v", err)
		}
		var mode, modeReason, approvalStatus, approvalReason string
		if err := f.db.QueryRow(`SELECT mode, mode_reason FROM ai_conversations WHERE id = ? AND workspace_id = ?`, convKey, f.boot.WorkspaceID).Scan(&mode, &modeReason); err != nil {
			t.Fatal(err)
		}
		if mode != ModeRequireApproval || modeReason != PolicyReasonAccessRevoked {
			t.Fatalf("conversation after membership removal = %q/%q", mode, modeReason)
		}
		if err := f.db.QueryRow(`SELECT status, error_code FROM ai_approvals WHERE conversation_id = ? AND workspace_id = ?`, convKey, f.boot.WorkspaceID).Scan(&approvalStatus, &approvalReason); err != nil {
			t.Fatal(err)
		}
		if approvalStatus != ApprovalStatusCanceled || approvalReason != "membership_removed" || atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("approval after membership removal = %q/%q executes=%d", approvalStatus, approvalReason, executes)
		}
	})
	t.Run("AI disable stops Unrestricted work and cancels pending approval", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberUnrestrictedRole(t, f)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Disable"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("transactions_update_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial), &state, &executes)
		f.service.RegisterTools(tool)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Pending", ClientRequestID: "unrestricted-disable"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-disable", tool.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)); err != nil || begin.Status != ToolStatusAwaitingApproval {
			t.Fatalf("begin = %+v, %v", begin, err)
		}
		settings, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.settings.Disable(ctx, f.owner, f.boot.WorkspaceID, settings.Revision, true, identity.AuditContext{}); err != nil {
			t.Fatalf("disable AI: %v", err)
		}
		after, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil {
			t.Fatal(err)
		}
		if after.Conversation.Mode != ModeRequireApproval || after.Conversation.ModeReason != PolicyReasonAIDisabled {
			t.Fatalf("conversation after AI disable = %+v", after.Conversation)
		}
		if after.Run == nil || after.Run.Status != RunStatusStopped || after.Run.ErrorCode != PolicyReasonAIDisabled {
			t.Fatalf("run after AI disable = %+v", after.Run)
		}
		if len(after.Approvals) != 1 || after.Approvals[0].Status != ApprovalStatusCanceled || after.Approvals[0].ErrorCode != PolicyReasonAIDisabled {
			t.Fatalf("approval after AI disable = %+v", after.Approvals)
		}
		if atomic.LoadInt32(&executes) != 0 {
			t.Fatalf("AI disable executed action: %d", executes)
		}
	})
}

func TestUnrestrictedUnknownOutcomeAndAuditRollback(t *testing.T) {
	ctx := context.Background()
	t.Run("unknown outcome is honest and never retried", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberUnrestrictedRole(t, f)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Unknown"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("ordinary_update_v1", workspacetools.OrdinaryAction(), &state, &executes)
		tool.Execute = func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Result, error) {
			atomic.AddInt32(&executes, 1)
			return workspacetools.Result{}, workspacetools.ErrOutcomeUnknown
		}
		f.service.RegisterTools(tool)
		f.settings.SetUnrestrictedCatalog(func() []workspacetools.Tool { return []workspacetools.Tool{tool} })
		f.settings.SetUnrestrictedCatalogFixture(true)
		enableExceptionForMember(t, f, member, tool.Name, true)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Unknown", ClientRequestID: "unrestricted-unknown"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		args := json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)
		result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-unknown", tool.Name, args)
		if err != nil || result.Status != ToolStatusUnknown || result.ErrorCode != "outcome_unknown" {
			t.Fatalf("unknown automatic result = %+v, %v", result, err)
		}
		retry, retryErr := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-unknown", tool.Name, args)
		if retryErr == nil && retry.Status != ToolStatusUnknown || atomic.LoadInt32(&executes) != 1 {
			t.Fatalf("unknown automatic retry = %+v executes=%d err=%v", retry, executes, retryErr)
		}
		view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
		if err != nil || view.Approvals[0].Status != ApprovalStatusUnknown || view.Approvals[0].OutcomeState != OutcomeUnknown || view.Run == nil || view.Run.Status != RunStatusOutcomeUnknown {
			t.Fatalf("unknown automatic view = %+v run=%+v err=%v", view.Approvals, view.Run, err)
		}
	})
	t.Run("audit failure rolls back before automatic execution", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := grantMemberUnrestrictedRole(t, f)
		created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Audit"})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(created.ID)
		activateUnrestrictedConversation(t, f, member, memberSession, convKey)
		state := "1"
		var executes int32
		tool := unrestrictedWriteTool("ordinary_update_v1", workspacetools.OrdinaryAction(), &state, &executes)
		f.service.RegisterTools(tool)
		f.settings.SetUnrestrictedCatalog(func() []workspacetools.Tool { return []workspacetools.Tool{tool} })
		f.settings.SetUnrestrictedCatalogFixture(true)
		enableExceptionForMember(t, f, member, tool.Name, true)
		if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Audit", ClientRequestID: "unrestricted-audit"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if _, err := f.db.Exec(`CREATE TRIGGER fail_unrestricted_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.approval.auto_approved' BEGIN SELECT RAISE(ABORT, 'audit failure'); END`); err != nil {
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
}
