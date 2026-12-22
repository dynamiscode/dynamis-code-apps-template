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
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func addAssistantMember(t *testing.T, f *fixture, email string, role identity.Role) (identity.Principal, identity.Session) {
	t.Helper()
	ctx := context.Background()
	var userID int64
	if err := f.service.queryRow(ctx, f.db, `INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "unused", stamp(f.now)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.exec(ctx, f.db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, f.boot.WorkspaceID, userID, role, stamp(f.now)); err != nil {
		t.Fatal(err)
	}
	assignReaderRole(t, f, userID)
	principal, err := f.auth.Authorize(ctx, identity.UserID(userID), f.boot.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	session, err := f.auth.CreateSession(ctx, identity.UserID(userID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return principal, session.Session
}

func updateWorkspacePolicy(t *testing.T, f *fixture, mutate func(*workspaceai.SaveInput)) workspaceai.Settings {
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
		UserRequestsPerMinute:       current.UserRequestsPerMinute,
		WorkspaceRequestsPerMinute:  current.WorkspaceRequestsPerMinute,
		MaxOutputTokens:             current.MaxOutputTokens,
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
	if mutate != nil {
		mutate(&input)
	}
	saved, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{})
	if err != nil {
		t.Fatalf("save policy: %v", err)
	}
	seedProviderPrivacy(t, f)
	return saved
}

func modelList(models ...workspaceai.ModelInput) []workspaceai.ModelInput {
	for i := range models {
		if models[i].MaxInputTokens == 0 && models[i].InputPriceMicrosPerMillion == 0 && models[i].OutputPriceMicrosPerMillion == 0 {
			models[i].MaxInputTokens = 1_000_000
			models[i].InputPriceMicrosPerMillion = 1000
			models[i].OutputPriceMicrosPerMillion = 1000
		}
	}
	return models
}

func TestMemberAccessModelChoicesAndNoSilentSubstitution(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := addAssistantMember(t, f, "member@example.com", identity.Member)

	if view, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID); !errors.Is(err, nil) || view.CanUse || view.Reason != "access_denied" || len(view.Models) != 0 || view.Model != "" {
		t.Fatalf("ungranted context = %+v, %v", view, err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Hi", ClientRequestID: "denied-1"}, identity.AuditContext{}); !errors.Is(err, ErrAccessNotGranted) {
		t.Fatalf("ungranted send error = %v", err)
	}
	if prefs, err := f.service.GetPreferences(ctx, member, f.boot.WorkspaceID); err != nil || prefs.AccessGranted || len(prefs.Models) != 0 || prefs.Model != "" {
		t.Fatalf("ungranted preferences = %+v, %v", prefs, err)
	}
	// Cross-workspace membership is required independently of grants.
	var otherWorkspace int64
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Beta", "en", stamp(f.now)).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Context(ctx, member, memberSession, identity.WorkspaceID(otherWorkspace)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace context error = %v", err)
	}

	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
		input.Models = modelList(
			workspaceai.ModelInput{Model: "gpt-a", ReasoningLevels: []string{workspaceai.ReasoningLow, workspaceai.ReasoningHigh}},
			workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}},
		)
		input.Model = "gpt-a"
	})
	view, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || !view.CanUse || view.Model != "gpt-a" || view.ReasoningLevel != workspaceai.ReasoningLow || len(view.Models) != 2 || view.ModelState != ModelStateAvailable {
		t.Fatalf("granted context = %+v, %v", view, err)
	}
	prefs, err := f.service.GetPreferences(ctx, member, f.boot.WorkspaceID)
	if err != nil || !prefs.AccessGranted || prefs.AccessSource != workspaceai.AccessSourceRole || prefs.SelectionState != PreferenceStateUnset || len(prefs.Models) != 2 {
		t.Fatalf("granted preferences = %+v, %v", prefs, err)
	}
	if _, err := f.service.SavePreferences(ctx, member, memberSession, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningMedium}, identity.AuditContext{}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("unsupported reasoning save error = %v", err)
	}
	if _, err := f.service.SavePreferences(ctx, member, memberSession, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-b", ReasoningLevel: workspaceai.ReasoningLow}, identity.AuditContext{}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("unsupported model reasoning save error = %v", err)
	}
	prefs, err = f.service.SavePreferences(ctx, member, memberSession, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-b", ReasoningLevel: ""}, identity.AuditContext{})
	if err != nil || prefs.SelectionState != PreferenceStateOK || prefs.Model != "gpt-b" {
		t.Fatalf("saved preferences = %+v, %v", prefs, err)
	}
	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Pref"})
	if err != nil || created.Model != "gpt-b" || created.ModelState != ModelStateAvailable {
		t.Fatalf("created conversation = %+v, %v", created, err)
	}
	// Explicit per-conversation override selects only an approved model and supported reasoning.
	convKey, _ := ParseConversationID(created.ID)
	overridden, err := f.service.SetConversationSelection(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningHigh}, identity.AuditContext{})
	if err != nil || overridden.Conversation.Model != "gpt-a" || overridden.Conversation.ReasoningLevel != workspaceai.ReasoningHigh || overridden.Conversation.ModelState != ModelStateAvailable {
		t.Fatalf("override conversation = %+v, %v", overridden, err)
	}
	if _, err := f.service.SetConversationSelection(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningMedium}, identity.AuditContext{}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("unsupported override error = %v", err)
	}
	// A run uses the conversation selection and the worker receives that exact model/reasoning.
	runView, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Use high", ClientRequestID: "high-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	runCtx, err := f.service.WorkerRunContext(ctx, delegationRequest(req, OperationRunContext))
	if err != nil || runCtx.Model != "gpt-a" || runCtx.ReasoningLevel != workspaceai.ReasoningHigh {
		t.Fatalf("worker run context = %+v, %v", runCtx, err)
	}
	providerCfg, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential))
	if err != nil || providerCfg.Model != "gpt-a" || providerCfg.ReasoningLevel != workspaceai.ReasoningHigh || providerCfg.APIKey != "sk-provider-secret-key" {
		t.Fatalf("worker provider config = %+v, %v", providerCfg, err)
	}
	if _, err := f.service.SetConversationSelection(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-b", ReasoningLevel: ""}, identity.AuditContext{}); !errors.Is(err, ErrRunModelLocked) {
		t.Fatalf("selection during active run error = %v", err)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}
	// Save an explicit preference on gpt-a, then remove it from the allowlist.
	if _, err := f.service.SavePreferences(ctx, member, memberSession, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningHigh}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		input.Models = modelList(workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}})
		input.Model = "gpt-b"
	})
	prefs, err = f.service.GetPreferences(ctx, member, f.boot.WorkspaceID)
	if err != nil || prefs.SelectionState != PreferenceStateNeeded || prefs.Model != "" || len(prefs.Models) != 1 || prefs.Models[0].Model != "gpt-b" {
		t.Fatalf("preferences after model removal = %+v, %v", prefs, err)
	}
	contextAfter, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || contextAfter.Model != "" || contextAfter.ModelState != ModelStateUnavailable || len(contextAfter.Models) != 1 || contextAfter.Models[0].Model != "gpt-b" {
		t.Fatalf("context after model removal = %+v, %v", contextAfter, err)
	}
	convAfter, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || convAfter.Conversation.Model != "" || convAfter.Conversation.ModelState != ModelStateUnavailable || strings.Contains(mustJSON(t, convAfter), "gpt-a") {
		t.Fatalf("conversation after model removal = %+v, %v", convAfter, err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "No silent swap", ClientRequestID: "removed-1"}, identity.AuditContext{}); !errors.Is(err, ErrModelSelectionRequired) {
		t.Fatalf("send with removed preference error = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Still removed", ClientRequestID: "removed-2", Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningHigh}, identity.AuditContext{}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("send explicit removed model error = %v", err)
	}
	if _, err := f.service.SetConversationSelection(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-a", ReasoningLevel: workspaceai.ReasoningHigh}, identity.AuditContext{}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("override removed model error = %v", err)
	}
	if _, err := f.service.SetConversationSelection(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-b", ReasoningLevel: ""}, identity.AuditContext{}); err != nil {
		t.Fatalf("explicit reselection error = %v", err)
	}
	if _, err := f.service.SavePreferences(ctx, member, memberSession, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-b", ReasoningLevel: ""}, identity.AuditContext{}); err != nil {
		t.Fatalf("explicit preference reselection error = %v", err)
	}
	resent, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Reselected", ClientRequestID: "reselected-1"}, identity.AuditContext{})
	if err != nil || resent.Conversation.Model != "gpt-b" {
		t.Fatalf("send after explicit reselection = %+v, %v", resent, err)
	}
	_ = view
	_ = runView
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRevocationCancelsActiveRunAndPendingApprovalWithoutResurrection(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := addAssistantMember(t, f, "member@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	view, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Do work", ClientRequestID: "revoke-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	approval, err := f.service.RecordPendingApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, runKey, "client.create", "hash-1")
	if err != nil || approval.State != ApprovalStatePending {
		t.Fatalf("pending approval = %+v, %v", approval, err)
	}
	// Another workspace member (including the owner) cannot decide this approval.
	if _, err := f.service.DecideActionApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, approval.ID, true, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("owner decide other approval error = %v", err)
	}

	// Unconfirmed revocation rejects and leaves active work untouched.
	current, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	revokeInput := workspaceai.SaveInput{
		Revision: current.Revision, Provider: current.Provider, Model: current.Model,
		WorkspaceMonthlyBudgetCents: current.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      current.UserMonthlyBudgetCents,
		RoleGrants: []workspaceai.RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
		},
		MemberGrants: []int64{},
	}
	for _, option := range current.Models {
		revokeInput.Models = append(revokeInput.Models, workspaceai.ModelInput{
			Model: option.Model, ReasoningLevels: option.ReasoningLevels,
			MaxInputTokens:              option.MaxInputTokens,
			InputPriceMicrosPerMillion:  option.InputPriceMicrosPerMillion,
			OutputPriceMicrosPerMillion: option.OutputPriceMicrosPerMillion,
		})
	}
	if _, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, revokeInput, identity.AuditContext{}); !errors.Is(err, workspaceai.ErrRevocationConfirmation) {
		t.Fatalf("unconfirmed revoke error = %v", err)
	}
	req := f.dispatcher.last()
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); err != nil {
		t.Fatalf("unconfirmed revocation stopped delegation: %v", err)
	}
	revokeInput.Revision = current.Revision
	revokeInput.ConfirmRevocation = true
	if _, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, revokeInput, identity.AuditContext{}); err != nil {
		t.Fatalf("confirmed revoke: %v", err)
	}
	if !containsInt64(f.dispatcher.cancels, runKey) {
		t.Fatalf("revocation did not cancel remote dispatch: %+v", f.dispatcher.cancels)
	}
	var runStatus, runError, approvalState, cancelReason string
	if err := f.db.QueryRow(`SELECT status, error_code FROM ai_runs WHERE id = ?`, runKey).Scan(&runStatus, &runError); err != nil {
		t.Fatal(err)
	}
	if runStatus != RunStatusStopped || runError != PolicyReasonAccessRevoked {
		t.Fatalf("run after revocation = %s/%s", runStatus, runError)
	}
	if err := f.db.QueryRow(`SELECT state, cancel_reason FROM ai_action_approvals WHERE id = ?`, approval.ID).Scan(&approvalState, &cancelReason); err != nil {
		t.Fatal(err)
	}
	if approvalState != ApprovalStateCanceled || cancelReason != PolicyReasonAccessRevoked {
		t.Fatalf("approval after revocation = %s/%s", approvalState, cancelReason)
	}
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); !errors.Is(err, ErrAccessNotGranted) {
		t.Fatalf("delegation after revocation error = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Blocked", ClientRequestID: "blocked-1"}, identity.AuditContext{}); !errors.Is(err, ErrAccessNotGranted) {
		t.Fatalf("send after revocation error = %v", err)
	}
	deniedContext, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || deniedContext.CanUse || deniedContext.Reason != "access_denied" || len(deniedContext.Models) != 0 || deniedContext.Model != "" {
		t.Fatalf("context after revocation = %+v, %v", deniedContext, err)
	}

	// Restoring access allows new work but never revives the canceled approval or stopped run.
	restore := revokeInput
	restore.Revision = current.Revision + 1
	restore.ConfirmRevocation = false
	restore.RoleGrants = []workspaceai.RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	if _, err := f.settings.Save(ctx, f.owner, f.boot.WorkspaceID, restore, identity.AuditContext{}); err != nil {
		t.Fatalf("restore access: %v", err)
	}
	if _, err := f.service.DecideActionApproval(ctx, member, memberSession, f.boot.WorkspaceID, approval.ID, true, identity.AuditContext{}); !errors.Is(err, ErrApprovalNotPending) {
		t.Fatalf("approve canceled approval error = %v", err)
	}
	freshSession, err := f.auth.CreateSession(ctx, member.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ResumeRun(ctx, member, freshSession.Session, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{}); !errors.Is(err, ErrRunNotResumable) {
		t.Fatalf("resume revoked run error = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "New work", ClientRequestID: "new-1"}, identity.AuditContext{}); err != nil {
		t.Fatalf("new work after restore: %v", err)
	}
}

func TestModelAndWorkspaceChangesWhileRunPendingAreConservative(t *testing.T) {
	ctx := context.Background()
	t.Run("model removal stops active run and cancels approval", func(t *testing.T) {
		f := newFixture(t)
		member, memberSession := addAssistantMember(t, f, "member@example.com", identity.Member)
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			for i := range input.RoleGrants {
				if input.RoleGrants[i].Role == identity.Member {
					input.RoleGrants[i].Granted = true
				}
			}
			input.Models = modelList(
				workspaceai.ModelInput{Model: "gpt-a", ReasoningLevels: []string{workspaceai.ReasoningLow}},
				workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}},
			)
			input.Model = "gpt-a"
		})
		view, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, 0, SendInput{Content: "Active", ClientRequestID: "model-1"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		runKey, _ := ParseRunID(view.Run.ID)
		approval, err := f.service.RecordPendingApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, runKey, "client.update", "hash-2")
		if err != nil {
			t.Fatal(err)
		}
		// Changing an unrelated role grant does not interrupt this run.
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			for i := range input.RoleGrants {
				if input.RoleGrants[i].Role == identity.Viewer {
					input.RoleGrants[i].Granted = true
				}
			}
		})
		var status, state string
		if err := f.db.QueryRow(`SELECT status FROM ai_runs WHERE id = ?`, runKey).Scan(&status); err != nil || status == RunStatusStopped {
			t.Fatalf("unrelated grant change stopped run: %s, %v", status, err)
		}
		if err := f.db.QueryRow(`SELECT state FROM ai_action_approvals WHERE id = ?`, approval.ID).Scan(&state); err != nil || state != ApprovalStatePending {
			t.Fatalf("unrelated grant change canceled approval: %s, %v", state, err)
		}
		// Removing the run's model stops it conservatively and cancels its approval.
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			input.Models = modelList(workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}})
			input.Model = "gpt-b"
		})
		var runError, cancelReason string
		if err := f.db.QueryRow(`SELECT status, error_code FROM ai_runs WHERE id = ?`, runKey).Scan(&status, &runError); err != nil || status != RunStatusStopped || runError != PolicyReasonModelChanged {
			t.Fatalf("run after model removal = %s/%s, %v", status, runError, err)
		}
		if err := f.db.QueryRow(`SELECT state, cancel_reason FROM ai_action_approvals WHERE id = ?`, approval.ID).Scan(&state, &cancelReason); err != nil || state != ApprovalStateCanceled || cancelReason != PolicyReasonModelChanged {
			t.Fatalf("approval after model removal = %s/%s, %v", state, cancelReason, err)
		}
		// Restoring the model does not revive the approval or run.
		updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
			input.Models = modelList(
				workspaceai.ModelInput{Model: "gpt-a", ReasoningLevels: []string{workspaceai.ReasoningLow}},
				workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}},
			)
			input.Model = "gpt-a"
		})
		if _, err := f.service.DecideActionApproval(ctx, member, memberSession, f.boot.WorkspaceID, approval.ID, true, identity.AuditContext{}); !errors.Is(err, ErrApprovalNotPending) {
			t.Fatalf("approve after model restore error = %v", err)
		}
		if err := f.db.QueryRow(`SELECT status, error_code FROM ai_runs WHERE id = ?`, runKey).Scan(&status, &runError); err != nil || status != RunStatusStopped || runError != PolicyReasonModelChanged {
			t.Fatalf("restored model revived run: %s/%s", status, runError)
		}
	})
	t.Run("ai disable cancels pending approval", func(t *testing.T) {
		f := newFixture(t)
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Owner run", ClientRequestID: "disable-approval"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		runKey, _ := ParseRunID(view.Run.ID)
		approval, err := f.service.RecordPendingApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, runKey, "client.delete", "hash-3")
		if err != nil {
			t.Fatal(err)
		}
		current, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.settings.Disable(ctx, f.owner, f.boot.WorkspaceID, current.Revision, true, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		var state, reason, runError string
		if err := f.db.QueryRow(`SELECT state, cancel_reason FROM ai_action_approvals WHERE id = ?`, approval.ID).Scan(&state, &reason); err != nil || state != ApprovalStateCanceled || reason != PolicyReasonAIDisabled {
			t.Fatalf("approval after disable = %s/%s, %v", state, reason, err)
		}
		if err := f.db.QueryRow(`SELECT error_code FROM ai_runs WHERE id = ?`, runKey).Scan(&runError); err != nil || runError != PolicyReasonAIDisabled {
			t.Fatalf("run after disable = %s, %v", runError, err)
		}
		if !containsInt64(f.dispatcher.cancels, runKey) {
			t.Fatalf("disable did not cancel dispatch: %+v", f.dispatcher.cancels)
		}
		// Re-enabling AI does not revive the canceled approval or stopped run.
		current, _ = f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
		if _, err := f.settings.Enable(ctx, f.owner, f.boot.WorkspaceID, current.Revision, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.DecideActionApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, approval.ID, true, identity.AuditContext{}); !errors.Is(err, ErrApprovalNotPending) {
			t.Fatalf("approve after re-enable error = %v", err)
		}
	})
}

func containsInt64(values []int64, want int64) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

var _ = sql.ErrNoRows
var _ = time.Second

func TestListConversationsReadsRowsAndActiveRunsWithoutBlocking(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	first, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "First list", ClientRequestID: "list-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateConversation(ctx, f.owner, f.session, f.boot.WorkspaceID, CreateConversationInput{Title: "Second list"}); err != nil {
		t.Fatal(err)
	}
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || len(list.Conversations) != 2 {
		t.Fatalf("list conversations = %+v, %v", list, err)
	}
	if list.Conversations[0].ModelState != ModelStateAvailable || list.Conversations[1].ModelState != ModelStateAvailable {
		t.Fatalf("list model states = %+v", list)
	}
	_ = first
}
