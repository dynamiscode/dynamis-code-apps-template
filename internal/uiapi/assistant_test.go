package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type fakeAssistant struct {
	contextView        assistant.Context
	conversations      assistant.ConversationList
	listInput          assistant.ListConversationsInput
	renamedTitle       string
	renamedID          int64
	deletedID          int64
	deletion           assistant.ConversationDeletion
	view               assistant.ConversationView
	events             []assistant.RunEvent
	sendInput          assistant.SendInput
	sendConversation   int64
	resolvedReferences []assistant.ReferenceView
	stopCalled         bool
	resumeCalled       bool
	approvals          []assistant.Approval
	decideCalled       bool
	decideApprovalID   int64
	decideDecision     string
	verifyReq          assistant.DelegationRequest
	renewal            assistant.Renewal
	workerContext      assistant.WorkerRunContext
	providerConfig     assistant.WorkerProviderConfig
	appendText         string
	completeText       string
	failCode           string
	failAmbiguous      bool
	opResult           assistant.OperationResult
	preferences        assistant.Preferences
	preferencesInput   assistant.PreferencesInput
	selectionInput     assistant.ConversationSelectionInput
	selectionCalled    bool
	modeInput          assistant.ConversationModeInput
	modeCalled         bool
	toolDetail         assistant.ToolCallDetail
	toolBeginResult    assistant.ToolCallResult
	toolExecResult     assistant.ToolCallResult
	toolCallID         string
	toolName           string
	toolArguments      json.RawMessage
	budgetRequestKey   string
	budgetPromptBytes  int64
	budgetSettlement   workspaceai.BudgetSettlement
	reconcileInput     workspaceai.BudgetReconciliationInput
	reconcileResult    workspaceai.BudgetReservation
	err                error
}

func (f *fakeAssistant) Context(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID) (assistant.Context, error) {
	return f.contextView, f.err
}
func (f *fakeAssistant) ListConversations(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, input assistant.ListConversationsInput) (assistant.ConversationList, error) {
	f.listInput = input
	return f.conversations, f.err
}
func (f *fakeAssistant) CreateConversation(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, _ assistant.CreateConversationInput) (assistant.ConversationSummary, error) {
	return assistant.ConversationSummary{ID: "conv"}, f.err
}
func (f *fakeAssistant) GetConversation(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ int64) (assistant.ConversationView, error) {
	return f.view, f.err
}
func (f *fakeAssistant) ResolveReferences(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, refs []assistant.ReferenceInput) ([]assistant.ReferenceView, error) {
	return f.resolvedReferences, f.err
}
func (f *fakeAssistant) RenameConversation(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, conversationID int64, input assistant.RenameConversationInput, _ identity.AuditContext) (assistant.ConversationSummary, error) {
	f.renamedID = conversationID
	f.renamedTitle = input.Title
	if f.err != nil {
		return assistant.ConversationSummary{}, f.err
	}
	return assistant.ConversationSummary{ID: assistant.ConversationIDString(conversationID), Title: input.Title, DeletionState: assistant.DeletionStateActive}, nil
}
func (f *fakeAssistant) DeleteConversation(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, conversationID int64, _ identity.AuditContext) (assistant.ConversationDeletion, error) {
	f.deletedID = conversationID
	if f.err != nil {
		return assistant.ConversationDeletion{}, f.err
	}
	if f.deletion.ID != "" {
		return f.deletion, nil
	}
	return assistant.ConversationDeletion{ID: assistant.ConversationIDString(conversationID), DeletionState: assistant.DeletionStateDeleted}, nil
}
func (f *fakeAssistant) SendMessage(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, conversationID int64, input assistant.SendInput, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.sendConversation = conversationID
	f.sendInput = input
	return f.view, f.err
}
func (f *fakeAssistant) StopRun(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _, _ int64, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.stopCalled = true
	return f.view, f.err
}
func (f *fakeAssistant) ResumeRun(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, _, _ int64, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.resumeCalled = true
	return f.view, f.err
}
func (f *fakeAssistant) ListApprovals(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ int64) ([]assistant.Approval, error) {
	return f.approvals, f.err
}
func (f *fakeAssistant) DecideApproval(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, _ int64, approvalID int64, decision string, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.decideCalled = true
	f.decideApprovalID = approvalID
	f.decideDecision = decision
	return f.view, f.err
}
func (f *fakeAssistant) EventsAfter(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _, after int64) ([]assistant.RunEvent, error) {
	var result []assistant.RunEvent
	for _, event := range f.events {
		if event.ID > after {
			result = append(result, event)
		}
	}
	return result, f.err
}
func (f *fakeAssistant) GetPreferences(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) (assistant.Preferences, error) {
	return f.preferences, f.err
}
func (f *fakeAssistant) SavePreferences(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, input assistant.PreferencesInput, _ identity.AuditContext) (assistant.Preferences, error) {
	f.preferencesInput = input
	return f.preferences, f.err
}
func (f *fakeAssistant) SetConversationSelection(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, _ int64, input assistant.ConversationSelectionInput, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.selectionCalled = true
	f.selectionInput = input
	return f.view, f.err
}
func (f *fakeAssistant) SetConversationMode(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, _ int64, input assistant.ConversationModeInput, _ identity.AuditContext) (assistant.ConversationView, error) {
	f.modeCalled = true
	f.modeInput = input
	return f.view, f.err
}
func (f *fakeAssistant) VerifyDelegation(_ context.Context, req assistant.DelegationRequest) (assistant.Delegation, error) {
	f.verifyReq = req
	return assistant.Delegation{}, f.err
}
func (f *fakeAssistant) RenewDelegation(_ context.Context, _ assistant.DelegationRequest) (assistant.Renewal, error) {
	return f.renewal, f.err
}
func (f *fakeAssistant) WorkerRunContext(_ context.Context, req assistant.DelegationRequest) (assistant.WorkerRunContext, error) {
	f.verifyReq = req
	return f.workerContext, f.err
}
func (f *fakeAssistant) WorkerProviderConfig(_ context.Context, req assistant.DelegationRequest) (assistant.WorkerProviderConfig, error) {
	f.verifyReq = req
	return f.providerConfig, f.err
}
func (f *fakeAssistant) WorkerAppendText(_ context.Context, req assistant.DelegationRequest, text string) error {
	f.verifyReq = req
	f.appendText = text
	return f.err
}
func (f *fakeAssistant) WorkerAppendThinking(_ context.Context, req assistant.DelegationRequest, requestKey, text string) error {
	f.verifyReq = req
	_ = requestKey
	_ = text
	return f.err
}
func (f *fakeAssistant) WorkerCompleteThinking(_ context.Context, req assistant.DelegationRequest, requestKey string) error {
	f.verifyReq = req
	_ = requestKey
	return f.err
}
func (f *fakeAssistant) WorkerSaveProviderState(_ context.Context, req assistant.DelegationRequest, state json.RawMessage) error {
	f.verifyReq = req
	_ = state
	return f.err
}
func (f *fakeAssistant) WorkerComplete(_ context.Context, req assistant.DelegationRequest, text string) error {
	f.verifyReq = req
	f.completeText = text
	return f.err
}
func (f *fakeAssistant) WorkerFail(_ context.Context, req assistant.DelegationRequest, code string, ambiguous bool) error {
	f.verifyReq = req
	f.failCode = code
	f.failAmbiguous = ambiguous
	return f.err
}
func (f *fakeAssistant) WorkerRecordOperation(_ context.Context, req assistant.DelegationRequest, _ assistant.OperationInput, _ string, _ bool) (assistant.OperationResult, error) {
	f.verifyReq = req
	return f.opResult, f.err
}
func (f *fakeAssistant) WorkerBeginTool(_ context.Context, req assistant.DelegationRequest, callID, toolName string, arguments json.RawMessage) (assistant.ToolCallResult, error) {
	f.verifyReq = req
	f.toolCallID, f.toolName, f.toolArguments = callID, toolName, arguments
	return f.toolBeginResult, f.err
}
func (f *fakeAssistant) WorkerExecuteTool(_ context.Context, req assistant.DelegationRequest, callID string) (assistant.ToolCallResult, error) {
	f.verifyReq = req
	f.toolCallID = callID
	return f.toolExecResult, f.err
}
func (f *fakeAssistant) ToolDetails(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ int64, callID string) (assistant.ToolCallDetail, error) {
	f.toolCallID = callID
	return f.toolDetail, f.err
}
func (f *fakeAssistant) WorkerReserveModelRequest(_ context.Context, req assistant.DelegationRequest, requestKey string, promptBytes int64, _ identity.AuditContext) (assistant.WorkerProviderConfig, error) {
	f.verifyReq = req
	f.budgetRequestKey, f.budgetPromptBytes = requestKey, promptBytes
	return f.providerConfig, f.err
}
func (f *fakeAssistant) WorkerSettleModelRequest(_ context.Context, req assistant.DelegationRequest, requestKey string, settlement workspaceai.BudgetSettlement) error {
	f.verifyReq = req
	f.budgetRequestKey = requestKey
	f.budgetSettlement = settlement
	return f.err
}
func (f *fakeAssistant) ReconcileBudget(_ context.Context, _ identity.Principal, _ identity.Session, _ identity.WorkspaceID, input workspaceai.BudgetReconciliationInput, _ identity.AuditContext) (workspaceai.BudgetReservation, error) {
	f.reconcileInput = input
	return f.reconcileResult, f.err
}

type assistantHTTPFixture struct {
	handler     http.Handler
	fake        *fakeAssistant
	workspaceID identity.WorkspaceID
	convID      string
	secret      string
	csrf        string
}

func newAssistantHTTPFixture(t *testing.T, withAssistant bool) assistantHTTPFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	_ = db
	convID := assistant.ConversationIDString(1)
	runID := assistant.RunIDString(1)
	fake := &fakeAssistant{
		contextView: assistant.Context{Available: true, CanUse: true, Provider: "openai", Model: "gpt-approved", Mode: "require_approval", ActivationGateOpen: true},
		view: assistant.ConversationView{
			Conversation: assistant.ConversationSummary{ID: convID, Title: "Test", Mode: "require_approval", Model: "gpt-approved"},
			Messages:     []assistant.Message{{ID: "m1", Role: "user", Content: "Hi", Status: "complete"}},
			Run:          &assistant.Run{ID: runID, Status: assistant.RunStatusConnecting},
			LastEventID:  5, StopDoesNotUndo: true,
		},
		renewal:        assistant.Renewal{ExpiresAt: time.Now().UTC().Add(10 * time.Minute)},
		workerContext:  assistant.WorkerRunContext{WorkspaceID: int64(owner.WorkspaceID), Model: "gpt-approved", Mode: "require_approval"},
		providerConfig: assistant.WorkerProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "sk-worker-only-secret", MaxOutputTokens: 128},
		events:         []assistant.RunEvent{{ID: 6, Type: "message.delta", Payload: json.RawMessage(`{"text":"Hello"}`)}},
	}
	var opts []Option
	if withAssistant {
		opts = append(opts, WithAssistant(fake, "worker-secret"))
	}
	return assistantHTTPFixture{
		handler: New(service, "service-secret", "https://app.example", opts...),
		fake:    fake, workspaceID: owner.WorkspaceID, convID: convID, secret: session.Secret, csrf: session.CSRFSecret,
	}
}

func (f assistantHTTPFixture) request(method, target, bearer, sessionSecret, csrf, delegation, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+target, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+bearer)
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if delegation != "" {
		request.Header.Set("X-Assistant-Delegation", delegation)
	}
	if sessionSecret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: sessionSecret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func TestAssistantConversationManagementEndpoints(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	f.fake.conversations = assistant.ConversationList{
		Conversations: []assistant.ConversationSummary{{ID: f.convID, Title: "Private", DeletionState: assistant.DeletionStateActive}},
		Total:         1, Page: 2, Limit: 1,
	}
	base := fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID)
	response := f.request(http.MethodGet, base+"/conversations?q=plan&page=2&limit=1", "service-secret", f.secret, "", "", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"total":1`) || !strings.Contains(response.Body.String(), `"page":2`) {
		t.Fatalf("list = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.listInput.Search != "plan" || f.fake.listInput.Page != 2 || f.fake.listInput.Limit != 1 {
		t.Fatalf("list input = %+v", f.fake.listInput)
	}
	for _, bad := range []string{"?unknown=1", "?page=1&page=2", "?page=0", "?limit=101", "?q=" + strings.Repeat("a", 201)} {
		if resp := f.request(http.MethodGet, base+"/conversations"+bad, "service-secret", f.secret, "", "", ""); resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "invalid-conversations-query") {
			t.Fatalf("bad query %q = %d: %s", bad, resp.Code, resp.Body.String())
		}
	}
	renamePath := base + "/conversations/" + f.convID
	if resp := f.request(http.MethodPatch, renamePath, "service-secret", f.secret, "", "", `{"title":"Renamed"}`); resp.Code != http.StatusForbidden || f.fake.renamedTitle != "" {
		t.Fatalf("rename without csrf = %d, title=%q", resp.Code, f.fake.renamedTitle)
	}
	if resp := f.request(http.MethodPatch, renamePath, "service-secret", f.secret, f.csrf, "", `{"title":"Renamed"}`); resp.Code != http.StatusOK || f.fake.renamedTitle != "Renamed" || !strings.Contains(resp.Body.String(), `"title":"Renamed"`) {
		t.Fatalf("rename = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.conversations.Total = 0
	f.fake.deletion = assistant.ConversationDeletion{ID: f.convID, DeletionState: assistant.DeletionStatePending, ReconciliationRequired: true}
	if resp := f.request(http.MethodDelete, renamePath, "service-secret", f.secret, "", "", ""); resp.Code != http.StatusForbidden || f.fake.deletedID != 0 {
		t.Fatalf("delete without csrf = %d", resp.Code)
	}
	if resp := f.request(http.MethodDelete, renamePath, "service-secret", f.secret, f.csrf, "", ""); resp.Code != http.StatusOK || f.fake.deletedID == 0 || !strings.Contains(resp.Body.String(), "deletion_pending") {
		t.Fatalf("delete = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = &assistant.InvalidError{Fields: map[string]string{"title": "bad"}}
	if resp := f.request(http.MethodPatch, renamePath, "service-secret", f.secret, f.csrf, "", `{"title":""}`); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), `"title":"bad"`) {
		t.Fatalf("invalid rename = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = assistant.ErrConversationNotFound
	if resp := f.request(http.MethodDelete, renamePath, "service-secret", f.secret, f.csrf, "", ""); resp.Code != http.StatusNotFound {
		t.Fatalf("missing delete = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = assistant.ErrRecoveryRequired
	if resp := f.request(http.MethodDelete, renamePath, "service-secret", f.secret, f.csrf, "", ""); resp.Code != http.StatusServiceUnavailable || !strings.Contains(resp.Body.String(), "assistant-recovery-required") {
		t.Fatalf("recovery-gated delete = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodGet, base+"/conversations/"+f.convID, "service-secret", f.secret, "", "", ""); resp.Code != http.StatusServiceUnavailable || !strings.Contains(resp.Body.String(), "assistant-recovery-required") {
		t.Fatalf("recovery-gated get = %d: %s", resp.Code, resp.Body.String())
	}
}

func TestAssistantEndpointsRequireSessionCSRFAndExposeNoSecrets(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	base := fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID)
	if resp := f.request(http.MethodGet, base, "service-secret", f.secret, "", "", ""); resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"canUse":true`) {
		t.Fatalf("context = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodGet, base, "wrong", f.secret, "", "", ""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("wrong service credential = %d", resp.Code)
	}
	if resp := f.request(http.MethodGet, base, "service-secret", "", "", "", ""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("signed out = %d", resp.Code)
	}
	sendBody := `{"content":"Hello","clientRequestId":"req-1"}`
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/messages", "service-secret", f.secret, "", "", sendBody); resp.Code != http.StatusForbidden {
		t.Fatalf("send without CSRF = %d", resp.Code)
	}
	response := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/messages", "service-secret", f.secret, f.csrf, "", sendBody)
	if response.Code != http.StatusOK {
		t.Fatalf("send = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.sendInput.Content != "Hello" || f.fake.sendInput.ClientRequestID != "req-1" {
		t.Fatalf("send input = %+v", f.fake.sendInput)
	}
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/messages", "service-secret", f.secret, f.csrf, "", `{"content":"Hi","userId":99}`); resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "actor-identity-rejected") {
		t.Fatalf("supplied actor ID = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/stop", "service-secret", f.secret, f.csrf, "", `{"runId":"`+f.fake.view.Run.ID+`"}`); resp.Code != http.StatusOK || !f.fake.stopCalled {
		t.Fatalf("stop = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/resume", "service-secret", f.secret, f.csrf, "", `{"runId":"`+f.fake.view.Run.ID+`"}`); resp.Code != http.StatusOK || !f.fake.resumeCalled {
		t.Fatalf("resume = %d: %s", resp.Code, resp.Body.String())
	}
	response = f.request(http.MethodGet, base+"/conversations/"+f.convID, "service-secret", f.secret, "", "", "")
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "sk-worker") {
		t.Fatalf("conversation = %d: %s", response.Code, response.Body.String())
	}
}

func TestAssistantStreamSendsPersistedSnapshotAndEventsWithoutBuffering(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	server := httptest.NewServer(f.handler)
	defer server.Close()
	target := server.URL + prefix + fmt.Sprintf("/workspaces/%d/assistant/conversations/%s/stream", f.workspaceID, f.convID)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") || response.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("stream headers = %d %v", response.StatusCode, response.Header)
	}
	body := make([]byte, 4096)
	var collected strings.Builder
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		read, err := response.Body.Read(body)
		if read > 0 {
			collected.Write(body[:read])
			if strings.Contains(collected.String(), "event: message.delta") {
				break
			}
		}
		if err != nil && err != io.EOF {
			break
		}
	}
	text := collected.String()
	if !strings.Contains(text, "event: snapshot") || !strings.Contains(text, `"id":"`+f.convID+`"`) || !strings.Contains(text, "event: message.delta") {
		t.Fatalf("stream body = %q", text)
	}
	cancel()
}

func TestAssistantWorkerEndpointsRequireWorkerCredentialAndRejectActorIDs(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	body := `{"workspaceId":1,"conversationId":2,"runId":3}`
	// Browser private UI service credential cannot call worker operations.
	if resp := f.request(http.MethodPost, "/worker/runs/3/context", "service-secret", "", "", "delegation", body); resp.Code != http.StatusUnauthorized {
		t.Fatalf("main credential worker call = %d", resp.Code)
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/context", "worker-secret", "", "", "delegation", `{"workspaceId":1,"conversationId":2,"runId":3,"userId":99}`); resp.Code != http.StatusForbidden || !strings.Contains(resp.Body.String(), "actor-identity-rejected") {
		t.Fatalf("worker supplied actor = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/context", "worker-secret", "", "", "delegation", body); resp.Code != http.StatusOK {
		t.Fatalf("worker context = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.verifyReq.Secret != "delegation" || f.fake.verifyReq.WorkspaceID != 1 || f.fake.verifyReq.ConversationID != 2 || f.fake.verifyReq.RunID != 3 {
		t.Fatalf("delegation request = %+v", f.fake.verifyReq)
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/provider-config", "worker-secret", "", "", "delegation", body); resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "apiKey") {
		t.Fatalf("worker provider config = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/events", "worker-secret", "", "", "delegation", `{"workspaceId":1,"conversationId":2,"runId":3,"text":"Hi"}`); resp.Code != http.StatusNoContent || f.fake.appendText != "Hi" {
		t.Fatalf("worker append = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/fail", "worker-secret", "", "", "delegation", `{"workspaceId":1,"conversationId":2,"runId":3,"code":"provider_outcome_unknown","ambiguous":true}`); resp.Code != http.StatusNoContent || !f.fake.failAmbiguous || f.fake.failCode != "provider_outcome_unknown" {
		t.Fatalf("worker fail = %d: %s", resp.Code, resp.Body.String())
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/operations", "worker-secret", "", "", "delegation", `{"workspaceId":1,"conversationId":2,"runId":3,"operationId":"op-1","operation":"thing.create","arguments":{"a":1},"outcome":"done"}`); resp.Code != http.StatusOK {
		t.Fatalf("worker operation = %d: %s", resp.Code, resp.Body.String())
	}
}

func TestAssistantApprovalEndpointsRequireSessionCSRFAndBindDecision(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	approvalKey := int64(1)
	approvalID := assistant.ApprovalIDString(approvalKey)
	f.fake.approvals = []assistant.Approval{{
		ID: approvalID, Operation: "clients_update_v1", ToolName: "clients_update_v1", Title: "Update client",
		Arguments:     json.RawMessage(`{"clientId":"client","expectedVersion":1,"displayName":"New"}`),
		TargetSummary: "Client Acme", Consequences: "Updates displayName", PreconditionSummary: "Version 1.",
		Status: assistant.ApprovalStatusPending, OutcomeState: assistant.OutcomeKnown, OperationID: "op-1",
		CreatedAt: "2026-12-16T00:00:00Z", UpdatedAt: "2026-12-16T00:00:00Z",
	}}
	base := fmt.Sprintf("/workspaces/%d/assistant/conversations/%s/approvals", f.workspaceID, f.convID)
	if resp := f.request(http.MethodGet, base, "service-secret", "", "", "", ""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("approvals without session = %d", resp.Code)
	}
	list := f.request(http.MethodGet, base, "service-secret", f.secret, "", "", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"targetSummary":"Client Acme"`) || strings.Contains(list.Body.String(), "expectedVersion") == false {
		t.Fatalf("approval list = %d: %s", list.Code, list.Body.String())
	}
	decisionPath := base + "/" + approvalID + "/decision"
	if resp := f.request(http.MethodPost, decisionPath, "service-secret", f.secret, "", "", `{"decision":"approve"}`); resp.Code != http.StatusForbidden {
		t.Fatalf("decision without CSRF = %d", resp.Code)
	}
	ok := f.request(http.MethodPost, decisionPath, "service-secret", f.secret, f.csrf, "", `{"decision":"approve"}`)
	if ok.Code != http.StatusOK || !f.fake.decideCalled || f.fake.decideApprovalID != approvalKey || f.fake.decideDecision != "approve" {
		t.Fatalf("decision = %d: %s called=%v id=%d decision=%q", ok.Code, ok.Body.String(), f.fake.decideCalled, f.fake.decideApprovalID, f.fake.decideDecision)
	}
}

func TestAssistantRoutesAbsentWithoutComposition(t *testing.T) {
	f := newAssistantHTTPFixture(t, false)
	response := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID), "service-secret", f.secret, "", "", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("absent assistant route = %d", response.Code)
	}
	_ = url.Values{}
}

func TestAssistantPreferencesAndConversationModelRequireCSRFAndForwardSelection(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	f.fake.preferences = assistant.Preferences{
		WorkspaceID: int64(f.workspaceID), AccessGranted: true, AccessSource: "role", CanUse: true,
		Models:       []workspaceai.ModelOption{{Model: "gpt-a", ReasoningLevels: []string{"high"}}},
		DefaultModel: "gpt-a", DefaultReasoningLevel: "high", SelectionState: assistant.PreferenceStateUnset,
	}
	base := fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID)
	if resp := f.request(http.MethodGet, base+"/preferences", "service-secret", f.secret, "", "", ""); resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"accessGranted":true`) {
		t.Fatalf("preferences read = %d: %s", resp.Code, resp.Body.String())
	}
	body := `{"model":"gpt-a","reasoningLevel":"high"}`
	if resp := f.request(http.MethodPatch, base+"/preferences", "service-secret", f.secret, "", "", body); resp.Code != http.StatusForbidden {
		t.Fatalf("preferences save without CSRF = %d, want 403", resp.Code)
	}
	if f.fake.preferencesInput.Model != "" {
		t.Fatal("preferences save without CSRF reached the service")
	}
	if resp := f.request(http.MethodPatch, base+"/preferences", "service-secret", f.secret, f.csrf, "", body); resp.Code != http.StatusOK {
		t.Fatalf("preferences save = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.preferencesInput.Model != "gpt-a" || f.fake.preferencesInput.ReasoningLevel != "high" {
		t.Fatalf("preferences input = %+v", f.fake.preferencesInput)
	}
	modelBody := `{"model":"gpt-a","reasoningLevel":"high"}`
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/model", "service-secret", f.secret, f.csrf, "", modelBody); resp.Code != http.StatusOK || !f.fake.selectionCalled {
		t.Fatalf("conversation model override = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.selectionInput.Model != "gpt-a" || f.fake.selectionInput.ReasoningLevel != "high" {
		t.Fatalf("selection input = %+v", f.fake.selectionInput)
	}
	f.fake.err = assistant.ErrModelUnavailable
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/model", "service-secret", f.secret, f.csrf, "", modelBody); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "assistant-model-unavailable") {
		t.Fatalf("unavailable model error = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = nil
	noAI := newAssistantHTTPFixture(t, false)
	if resp := noAI.request(http.MethodGet, base+"/preferences", "service-secret", noAI.secret, "", "", ""); resp.Code != http.StatusNotFound {
		t.Fatalf("preferences route without assistant = %d, want 404", resp.Code)

	}
}

func TestAssistantToolDetailAndWorkerToolEndpoints(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	f.fake.toolDetail = assistant.ToolCallDetail{
		CallID: "call-1", ToolName: "clients_list_v1", Title: "List clients", Status: assistant.ToolStatusCompleted,
		Summary: "Found 1 matching client.", Arguments: json.RawMessage(`{"search":"acme"}`), Detail: json.RawMessage(`{"clients":[]}`),
		CreatedAt: "2026-12-16T00:00:00Z", UpdatedAt: "2026-12-16T00:00:00Z",
	}
	base := fmt.Sprintf("/workspaces/%d/assistant/conversations/%s/tools/call-1", f.workspaceID, f.convID)
	if resp := f.request(http.MethodGet, base, "service-secret", "", "", "", ""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("tool detail without session = %d", resp.Code)
	}
	response := f.request(http.MethodGet, base, "service-secret", f.secret, "", "", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"summary":"Found 1 matching client."`) || f.fake.toolCallID != "call-1" {
		t.Fatalf("tool detail = %d: %s", response.Code, response.Body.String())
	}

	beginBody := fmt.Sprintf(`{"workspaceId":%d,"conversationId":1,"runId":3,"callId":"call-1","toolName":"clients_list_v1","arguments":{"search":"acme"}}`, f.workspaceID)
	if resp := f.request(http.MethodPost, "/worker/runs/3/tools/begin", "worker-secret", "", "", "delegation", beginBody); resp.Code != http.StatusOK {
		t.Fatalf("worker tool begin = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.toolCallID != "call-1" || f.fake.toolName != "clients_list_v1" || f.fake.verifyReq.Secret != "delegation" {
		t.Fatalf("worker tool begin capture = call=%q tool=%q req=%+v", f.fake.toolCallID, f.fake.toolName, f.fake.verifyReq)
	}
	if resp := f.request(http.MethodPost, "/worker/runs/3/tools/begin", "worker-secret", "", "", "delegation", `{"workspaceId":1,"conversationId":2,"runId":3,"callId":"call-1","toolName":"clients_list_v1","arguments":{},"userId":99}`); resp.Code != http.StatusForbidden || !strings.Contains(resp.Body.String(), "actor-identity-rejected") {
		t.Fatalf("worker tool actor ID = %d: %s", resp.Code, resp.Body.String())
	}
	executeBody := fmt.Sprintf(`{"workspaceId":%d,"conversationId":1,"runId":3,"callId":"call-1"}`, f.workspaceID)
	if resp := f.request(http.MethodPost, "/worker/runs/3/tools/execute", "worker-secret", "", "", "delegation", executeBody); resp.Code != http.StatusOK {
		t.Fatalf("worker tool execute = %d: %s", resp.Code, resp.Body.String())
	}
}

func TestAssistantWorkerBudgetEndpointsAndOwnerReconciliation(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	reserveBody := `{"workspaceId":1,"conversationId":2,"runId":3,"requestKey":"run:3:request:2","promptBytes":120}`
	if resp := f.request(http.MethodPost, "/worker/runs/3/budget/reserve", "wrong-worker-secret", "", "", "delegation", reserveBody); resp.Code != http.StatusUnauthorized {
		t.Fatalf("budget reserve with wrong worker secret = %d, want 401", resp.Code)
	}
	resp := f.request(http.MethodPost, "/worker/runs/3/budget/reserve", "worker-secret", "", "", "delegation", reserveBody)
	if resp.Code != http.StatusOK || f.fake.budgetRequestKey != "run:3:request:2" || f.fake.budgetPromptBytes != 120 || f.fake.verifyReq.Operation != assistant.OperationBudgetReserve {
		t.Fatalf("budget reserve = %d key=%q bytes=%d req=%+v body=%s", resp.Code, f.fake.budgetRequestKey, f.fake.budgetPromptBytes, f.fake.verifyReq, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "sk-worker-only-secret") {
		// The worker boundary is allowed to receive the provider key for the model call; browser never reaches this route.
		t.Fatal("worker reserve response did not include expected provider config shape")
	}
	settleBody := `{"workspaceId":1,"conversationId":2,"runId":3,"requestKey":"run:3:request:2","outcome":"success","inputTokens":10,"outputTokens":5}`
	if resp := f.request(http.MethodPost, "/worker/runs/3/budget/settle", "worker-secret", "", "", "delegation", settleBody); resp.Code != http.StatusNoContent {
		t.Fatalf("budget settle = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.budgetSettlement.Outcome != workspaceai.BudgetOutcomeSuccess || f.fake.budgetSettlement.InputTokens != 10 || f.fake.budgetSettlement.OutputTokens != 5 {
		t.Fatalf("settlement = %+v", f.fake.budgetSettlement)
	}
	reconcileBody := `{"reservationId":9,"outcome":"correction","actualCents":12,"actualKnown":true,"reason":"invoice correction"}`
	if resp := f.request(http.MethodPost, "/workspaces/1/assistant/budget/reconcile", "service-secret", "", "", "", reconcileBody); resp.Code == http.StatusOK {
		t.Fatal("budget reconcile succeeded without session or CSRF")
	}
	resp = f.request(http.MethodPost, "/workspaces/1/assistant/budget/reconcile", "service-secret", f.secret, f.csrf, "", reconcileBody)
	if resp.Code != http.StatusOK || f.fake.reconcileInput.ReservationID != 9 || f.fake.reconcileInput.ActualCents != 12 || f.fake.reconcileInput.Outcome != workspaceai.BudgetOutcomeCorrection {
		t.Fatalf("budget reconcile = %d input=%+v body=%s", resp.Code, f.fake.reconcileInput, resp.Body.String())
	}
}

func TestAssistantConversationModeAndAutoContextEndpoints(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	f.fake.contextView = assistant.Context{
		Available: true, CanUse: true, Provider: "openai", Model: "gpt-approved",
		Mode: assistant.ModeRequireApproval, AutoAllowed: false, AutoReason: "auto_not_granted",
		Status: workspaceai.StatusEnabled, ActivationGateOpen: true, ModelState: assistant.ModelStateAvailable,
	}
	base := fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID)
	contextResp := f.request(http.MethodGet, base, "service-secret", f.secret, "", "", "")
	if contextResp.Code != http.StatusOK || !strings.Contains(contextResp.Body.String(), `"autoAllowed":false`) || !strings.Contains(contextResp.Body.String(), `"autoReason":"auto_not_granted"`) {
		t.Fatalf("auto context = %d: %s", contextResp.Code, contextResp.Body.String())
	}
	f.fake.contextView.AutoAllowed = true
	f.fake.contextView.AutoReason = ""
	f.fake.view = assistant.ConversationView{
		Conversation: assistant.ConversationSummary{ID: f.convID, Title: "Work", Mode: assistant.ModeAuto, Model: "gpt-approved"},
		Messages:     []assistant.Message{}, ToolCalls: []assistant.ToolCallView{}, Approvals: []assistant.Approval{}, StopDoesNotUndo: true,
	}
	modePath := base + "/conversations/" + f.convID + "/mode"
	modeBody := `{"mode":"auto"}`
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, "", "", modeBody); resp.Code != http.StatusForbidden {
		t.Fatalf("mode change without CSRF = %d, want 403", resp.Code)
	}
	if f.fake.modeCalled {
		t.Fatal("mode change without CSRF reached the service")
	}
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, f.csrf, "", modeBody); resp.Code != http.StatusOK || !f.fake.modeCalled || f.fake.modeInput.Mode != assistant.ModeAuto {
		t.Fatalf("mode change = %d input=%+v: %s", resp.Code, f.fake.modeInput, resp.Body.String())
	}
	unrestrictedBody := `{"mode":"unrestricted","confirmed":true}`
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, f.csrf, "", unrestrictedBody); resp.Code != http.StatusOK || f.fake.modeInput.Mode != assistant.ModeUnrestricted || !f.fake.modeInput.Confirmed {
		t.Fatalf("Unrestricted mode change = %d input=%+v: %s", resp.Code, f.fake.modeInput, resp.Body.String())
	}
	f.fake.err = assistant.ErrModeConfirmationRequired
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, f.csrf, "", `{"mode":"unrestricted","confirmed":false}`); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "assistant-mode-confirmation-required") {
		t.Fatalf("unconfirmed Unrestricted mode error = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = nil
	if !strings.Contains(respBody(f, http.MethodGet, base+"/conversations/"+f.convID, f.secret), `"mode":"auto"`) {
		t.Fatal("conversation read did not return Auto mode")
	}
	f.fake.err = assistant.ErrModeLocked
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, f.csrf, "", modeBody); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "assistant-mode-locked") {
		t.Fatalf("locked mode error = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = assistant.ErrModeNotGranted
	if resp := f.request(http.MethodPost, modePath, "service-secret", f.secret, f.csrf, "", modeBody); resp.Code != http.StatusForbidden || !strings.Contains(resp.Body.String(), "assistant-mode-not-granted") {
		t.Fatalf("ungranted mode error = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = nil
	sendBody := fmt.Sprintf(`{"content":"Run it","clientRequestId":"req-1","mode":"auto"}`)
	if resp := f.request(http.MethodPost, base+"/conversations/new/messages", "service-secret", f.secret, f.csrf, "", sendBody); resp.Code != http.StatusOK || f.fake.sendInput.Mode != assistant.ModeAuto {
		t.Fatalf("send with mode = %d input=%+v: %s", resp.Code, f.fake.sendInput, resp.Body.String())
	}
}

func respBody(f assistantHTTPFixture, method, target, _ string) string {
	response := f.request(method, target, "service-secret", f.secret, "", "", "")
	return response.Body.String()
}
