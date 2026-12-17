package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func jsonInput(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func executeAssistant(
	t *testing.T, kernel *usecases.Kernel, ctx context.Context, id string, actor identity.Principal,
	workspaceID identity.WorkspaceID, input json.RawMessage,
) (usecases.Response, error) {
	t.Helper()
	return kernel.Execute(ctx, usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: workspaceID,
		Input: input, RequestID: "req-assistant",
	})
}

func TestAssistantUseCasesExecuteThroughKernel(t *testing.T) {
	f := newFixture(t)
	ctx := WithSession(context.Background(), f.session)
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("assistant control use case %s must never be exposed to the assistant tool catalog", descriptor.ID)
		}
	}
	for _, id := range []string{
		"assistant_context_get_v1", "assistant_preferences_get_v1", "assistant_preferences_save_v1",
		"assistant_conversations_list_v1", "assistant_conversation_create_v1", "assistant_conversation_get_v1",
		"assistant_conversation_rename_v1", "assistant_conversation_delete_v1", "assistant_message_send_v1",
		"assistant_conversation_model_set_v1", "assistant_conversation_mode_set_v1", "assistant_run_stop_v1",
		"assistant_run_resume_v1", "assistant_tool_detail_get_v1", "assistant_approvals_list_v1",
		"assistant_approval_decide_v1", "assistant_references_resolve_v1", "assistant_budget_reconcile_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing use case %s", id)
		}
	}

	if _, err := executeAssistant(t, kernel, context.Background(), "assistant_context_get_v1", f.owner, f.boot.WorkspaceID, jsonInput(t, map[string]any{})); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing session context error = %v, want forbidden", err)
	}
	contextResult, err := executeAssistant(t, kernel, ctx, "assistant_context_get_v1", f.owner, f.boot.WorkspaceID, jsonInput(t, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if view := contextResult.Data.(Context); !view.CanUse || view.Model != "gpt-approved" {
		t.Fatalf("assistant context = %+v", view)
	}

	if _, err := executeAssistant(t, kernel, ctx, "assistant_preferences_save_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"model": "gpt-approved", "reasoningLevel": ""})); err != nil {
		t.Fatal(err)
	}
	preferences, err := executeAssistant(t, kernel, ctx, "assistant_preferences_get_v1", f.owner, f.boot.WorkspaceID, jsonInput(t, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if preferences.Data.(Preferences).Model != "gpt-approved" {
		t.Fatalf("preferences = %+v", preferences.Data)
	}

	created, err := executeAssistant(t, kernel, ctx, "assistant_conversation_create_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"title": "Help", "model": "gpt-approved", "reasoningLevel": "", "mode": ModeRequireApproval}))
	if err != nil {
		t.Fatal(err)
	}
	conversation := created.Data.(ConversationSummary)
	if conversation.Title != "Help" || conversation.ID == "" {
		t.Fatalf("created conversation = %+v", conversation)
	}

	listed, err := executeAssistant(t, kernel, ctx, "assistant_conversations_list_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"search": "Help"}))
	if err != nil {
		t.Fatal(err)
	}
	if list := listed.Data.(ConversationList); list.Total != 1 || len(list.Conversations) != 1 {
		t.Fatalf("conversation list = %+v", list)
	}

	if _, err := executeAssistant(t, kernel, ctx, "assistant_conversation_get_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID})); err != nil {
		t.Fatal(err)
	}
	renamed, err := executeAssistant(t, kernel, ctx, "assistant_conversation_rename_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "title": "Renamed"}))
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Data.(ConversationSummary).Title != "Renamed" {
		t.Fatalf("renamed conversation = %+v", renamed.Data)
	}
	if _, err := executeAssistant(t, kernel, ctx, "assistant_conversation_model_set_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "model": "gpt-approved", "reasoningLevel": ""})); err != nil {
		t.Fatal(err)
	}
	if _, err := executeAssistant(t, kernel, ctx, "assistant_conversation_mode_set_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "mode": ModeRequireApproval})); err != nil {
		t.Fatal(err)
	}

	sent, err := executeAssistant(t, kernel, ctx, "assistant_message_send_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "content": "Hello", "clientRequestId": "req-1"}))
	if err != nil {
		t.Fatal(err)
	}
	view := sent.Data.(ConversationView)
	if view.Run == nil || view.Run.ID == "" {
		t.Fatalf("send view = %+v", view)
	}

	approvals, err := executeAssistant(t, kernel, ctx, "assistant_approvals_list_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID}))
	if err != nil {
		t.Fatal(err)
	}
	if len(approvals.Data.(assistantApprovalsResult).Approvals) != 0 {
		t.Fatalf("approvals = %+v", approvals.Data)
	}
	if _, err := executeAssistant(t, kernel, ctx, "assistant_tool_detail_get_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "callId": "missing"})); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing tool detail error = %v, want forbidden", err)
	}
	references, err := executeAssistant(t, kernel, ctx, "assistant_references_resolve_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"references": []any{}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(references.Data.(ReferenceResolveResponse).References) != 0 {
		t.Fatalf("references = %+v", references.Data)
	}

	stopped, err := executeAssistant(t, kernel, ctx, "assistant_run_stop_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "runId": view.Run.ID}))
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Data.(ConversationView).Run == nil {
		t.Fatalf("stop view = %+v", stopped.Data)
	}

	secondSession, err := f.auth.CreateSession(context.Background(), f.boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	resumeCtx := WithSession(context.Background(), secondSession.Session)
	if _, err := executeAssistant(t, kernel, resumeCtx, "assistant_run_resume_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "runId": view.Run.ID})); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("resume stopped-by-user error = %v, want invalid input", err)
	}
	if _, err := executeAssistant(t, kernel, resumeCtx, "assistant_approval_decide_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID, "approvalId": "1", "decision": "reject"})); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing approval error = %v, want forbidden", err)
	}
	if _, err := executeAssistant(t, kernel, resumeCtx, "assistant_budget_reconcile_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"reservationId": 999, "outcome": "correction", "reason": ""})); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid budget reconcile error = %v, want invalid input", err)
	}

	deleted, err := executeAssistant(t, kernel, resumeCtx, "assistant_conversation_delete_v1", f.owner, f.boot.WorkspaceID,
		jsonInput(t, map[string]any{"conversationId": conversation.ID}))
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Data.(ConversationDeletion).ID != conversation.ID {
		t.Fatalf("deletion = %+v", deleted.Data)
	}
}
