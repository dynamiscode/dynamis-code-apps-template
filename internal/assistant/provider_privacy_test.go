package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func TestPrivacyReviewBlocksUnreviewedModelWithoutSilentSwitchAndPreservesUnsentDraft(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		input.Models = modelList(
			workspaceai.ModelInput{Model: "gpt-a", ReasoningLevels: []string{}},
			workspaceai.ModelInput{Model: "gpt-b", ReasoningLevels: []string{}},
		)
		input.Model = "gpt-a"
	})
	if _, err := f.db.Exec(`UPDATE ai_provider_privacy_reviews SET snapshot = '' WHERE workspace_id = ? AND provider = 'openai' AND model = 'gpt-a'`, f.boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	contextView, err := f.service.Context(ctx, f.owner, f.session, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var statuses = map[string]string{}
	for _, model := range contextView.Models {
		statuses[model.Model] = model.PrivacyStatus
	}
	if statuses["gpt-a"] != workspaceai.ProviderPrivacyInvalid || statuses["gpt-b"] != workspaceai.ProviderPrivacyOwnerReviewed {
		t.Fatalf("context privacy statuses = %+v", statuses)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Keep my draft", ClientRequestID: "privacy-1"}, identity.AuditContext{}); !errors.Is(err, workspaceai.ErrProviderPrivacyReview) {
		t.Fatalf("blocked default send error = %v", err)
	}
	var runs, messages int
	if err := f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM ai_runs WHERE workspace_id = ?), (SELECT COUNT(*) FROM ai_messages WHERE workspace_id = ?)`, f.boot.WorkspaceID, f.boot.WorkspaceID).Scan(&runs, &messages); err != nil {
		t.Fatal(err)
	}
	if runs != 0 || messages != 0 {
		t.Fatalf("blocked send persisted run=%d messages=%d", runs, messages)
	}
	if f.dispatcher.count() != 0 {
		t.Fatalf("blocked send dispatched %d", f.dispatcher.count())
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Keep my draft", ClientRequestID: "privacy-2", Model: "gpt-a", ReasoningLevel: ""}, identity.AuditContext{}); !errors.Is(err, workspaceai.ErrProviderPrivacyReview) {
		t.Fatalf("explicit blocked send error = %v", err)
	}
	sent, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Keep my draft", ClientRequestID: "privacy-3", Model: "gpt-b", ReasoningLevel: ""}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("explicit eligible model send: %v", err)
	}
	if sent.Conversation.Model != "gpt-b" || len(sent.Messages) != 2 || sent.Messages[0].Content != "Keep my draft" {
		t.Fatalf("explicit switch send = %+v", sent)
	}
	convKey, _ := ParseConversationID(sent.Conversation.ID)
	if _, err := f.service.SetConversationSelection(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, ConversationSelectionInput{Model: "gpt-a", ReasoningLevel: ""}, identity.AuditContext{}); !errors.Is(err, workspaceai.ErrProviderPrivacyReview) {
		t.Fatalf("blocked reselection error = %v", err)
	}
	if _, err := f.service.SavePreferences(ctx, f.owner, f.session, f.boot.WorkspaceID, PreferencesInput{Model: "gpt-a", ReasoningLevel: ""}, identity.AuditContext{}); !errors.Is(err, workspaceai.ErrProviderPrivacyReview) {
		t.Fatalf("blocked preference error = %v", err)
	}
}

func TestPrivacyInvalidationOfInFlightRunReportsUnknownAndBlocksFurtherDispatch(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "In flight", ClientRequestID: "privacy-flight-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	if _, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err != nil {
		t.Fatalf("initial dispatch gate: %v", err)
	}
	if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "partial"); err != nil {
		t.Fatalf("in-flight stream chunk before revocation: %v", err)
	}
	if err := f.settings.SetWorkspaceModelEnabled(ctx, f.owner, f.boot.WorkspaceID, "openai", "gpt-approved", false); err != nil {
		t.Fatal(err)
	}
	runKey, _ := ParseRunID(view.Run.ID)
	var status, errorCode, outcomeState, budgetState string
	if err := f.db.QueryRow(`SELECT status, error_code, outcome_state, budget_state FROM ai_runs WHERE id = ?`, runKey).Scan(&status, &errorCode, &outcomeState, &budgetState); err != nil {
		t.Fatal(err)
	}
	if status != RunStatusStopped || errorCode != PolicyReasonPrivacyReview || outcomeState != OutcomeUnknown || budgetState != BudgetHeld {
		t.Fatalf("revoked run = status %q code %q outcome %q budget %q", status, errorCode, outcomeState, budgetState)
	}
	key := ModelRequestKey(runKey, 1)
	reservation, found, err := f.settings.ReservationByRequest(ctx, f.boot.WorkspaceID, key)
	if err != nil || !found || reservation.Status != workspaceai.BudgetStatusUnknown || reservation.HeldCents != reservation.ReservedCents {
		t.Fatalf("revoked reservation = %+v found=%v err=%v", reservation, found, err)
	}
	if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "more"); err == nil || !strings.Contains(err.Error(), "run") && !errors.Is(err, workspaceai.ErrProviderPrivacyReview) {
		t.Fatalf("append after revocation error = %v", err)
	}
	if _, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err == nil {
		t.Fatal("provider config succeeded after review invalidation")
	}
	if _, err := f.service.WorkerReserveModelRequest(ctx, delegationRequest(req, OperationBudgetReserve), ModelRequestKey(runKey, 2), 64, identity.AuditContext{}); err == nil {
		t.Fatal("next model request reserved after review invalidation")
	}
}
