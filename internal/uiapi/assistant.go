package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

// assistantService is the app-database authority for durable assistant
// conversations and delegated worker operations. It is only reachable through
// the private UI API boundary.
type assistantService interface {
	Context(context.Context, identity.Principal, identity.Session, identity.WorkspaceID) (assistant.Context, error)
	ListConversations(context.Context, identity.Principal, identity.WorkspaceID, assistant.ListConversationsInput) (assistant.ConversationList, error)
	CreateConversation(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, assistant.CreateConversationInput) (assistant.ConversationSummary, error)
	GetConversation(context.Context, identity.Principal, identity.WorkspaceID, int64) (assistant.ConversationView, error)
	ResolveReferences(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, []assistant.ReferenceInput) ([]assistant.ReferenceView, error)
	RenameConversation(context.Context, identity.Principal, identity.WorkspaceID, int64, assistant.RenameConversationInput, identity.AuditContext) (assistant.ConversationSummary, error)
	DeleteConversation(context.Context, identity.Principal, identity.WorkspaceID, int64, identity.AuditContext) (assistant.ConversationDeletion, error)
	SendMessage(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, int64, assistant.SendInput, identity.AuditContext) (assistant.ConversationView, error)
	StopRun(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, identity.AuditContext) (assistant.ConversationView, error)
	ResumeRun(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, int64, int64, identity.AuditContext) (assistant.ConversationView, error)
	ListApprovals(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]assistant.Approval, error)
	DecideApproval(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, int64, int64, string, identity.AuditContext) (assistant.ConversationView, error)
	EventsAfter(context.Context, identity.Principal, identity.WorkspaceID, int64, int64) ([]assistant.RunEvent, error)
	GetPreferences(context.Context, identity.Principal, identity.WorkspaceID) (assistant.Preferences, error)
	SavePreferences(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, assistant.PreferencesInput, identity.AuditContext) (assistant.Preferences, error)
	SetConversationSelection(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, int64, assistant.ConversationSelectionInput, identity.AuditContext) (assistant.ConversationView, error)
	SetConversationMode(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, int64, assistant.ConversationModeInput, identity.AuditContext) (assistant.ConversationView, error)
	VerifyDelegation(context.Context, assistant.DelegationRequest) (assistant.Delegation, error)
	RenewDelegation(context.Context, assistant.DelegationRequest) (assistant.Renewal, error)
	WorkerRunContext(context.Context, assistant.DelegationRequest) (assistant.WorkerRunContext, error)
	WorkerProviderConfig(context.Context, assistant.DelegationRequest) (assistant.WorkerProviderConfig, error)
	WorkerAppendText(context.Context, assistant.DelegationRequest, string) error
	WorkerAppendThinking(context.Context, assistant.DelegationRequest, string, string) error
	WorkerCompleteThinking(context.Context, assistant.DelegationRequest, string) error
	WorkerSaveProviderState(context.Context, assistant.DelegationRequest, json.RawMessage) error
	WorkerComplete(context.Context, assistant.DelegationRequest, string) error
	WorkerFail(context.Context, assistant.DelegationRequest, string, bool) error
	WorkerRecordOperation(context.Context, assistant.DelegationRequest, assistant.OperationInput, string, bool) (assistant.OperationResult, error)
	WorkerBeginTool(context.Context, assistant.DelegationRequest, string, string, json.RawMessage) (assistant.ToolCallResult, error)
	WorkerExecuteTool(context.Context, assistant.DelegationRequest, string) (assistant.ToolCallResult, error)
	WorkerReserveModelRequest(context.Context, assistant.DelegationRequest, string, int64, identity.AuditContext) (assistant.WorkerProviderConfig, error)
	WorkerSettleModelRequest(context.Context, assistant.DelegationRequest, string, workspaceai.BudgetSettlement) error
	ReconcileBudget(context.Context, identity.Principal, identity.Session, identity.WorkspaceID, workspaceai.BudgetReconciliationInput, identity.AuditContext) (workspaceai.BudgetReservation, error)
	ToolDetails(context.Context, identity.Principal, identity.WorkspaceID, int64, string) (assistant.ToolCallDetail, error)
}

// WithAssistant enables the durable assistant conversation operations and the
// private worker delegation endpoints. Without it routes stay unavailable (404).
func WithAssistant(service assistantService, workerSecret string) Option {
	return func(h *Handler) {
		h.assistant = service
		h.workerSecret = strings.TrimSpace(workerSecret)
	}
}

func (h *Handler) authorizeAssistantSession(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	principal.AuthMethod = session.AuthMethod
	principal.AuthLevel = session.AuthLevel
	return principal, true
}

func parseAssistantConversationID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.PathValue("conversationId"))
	if raw == "" {
		writeProblem(w, http.StatusBadRequest, "invalid-conversation", "The conversation is invalid.", requestID(r))
		return 0, false
	}
	key, err := assistant.ParseConversationID(raw)
	if err != nil {
		if parsed, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && parsed > 0 {
			return parsed, true
		}
		writeProblem(w, http.StatusNotFound, "not-found", "The conversation was not found.", requestID(r))
		return 0, false
	}
	return key, true
}

func parseAssistantRunID(raw string) (int64, error) {
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && parsed > 0 {
		return parsed, nil
	}
	return assistant.ParseRunID(raw)
}

func (h *Handler) assistantContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	view, err := h.assistant.Context(r.Context(), principal, session, workspaceID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func parseConversationsListQuery(w http.ResponseWriter, r *http.Request) (assistant.ListConversationsInput, bool) {
	fail := func() (assistant.ListConversationsInput, bool) {
		writeProblem(w, http.StatusBadRequest, "invalid-conversations-query", "The conversation list selection is invalid.", requestID(r))
		return assistant.ListConversationsInput{}, false
	}
	query := r.URL.Query()
	for key, entries := range query {
		if key != "q" && key != "page" && key != "limit" {
			return fail()
		}
		if len(entries) > 1 {
			return fail()
		}
	}
	input := assistant.ListConversationsInput{}
	search := strings.TrimSpace(query.Get("q"))
	if len([]rune(search)) > 200 {
		return fail()
	}
	input.Search = search
	if raw := query.Get("page"); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil || page < 1 || page > 10000 {
			return fail()
		}
		input.Page = page
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			return fail()
		}
		input.Limit = limit
	}
	return input, true
}

func (h *Handler) assistantConversations(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	input, ok := parseConversationsListQuery(w, r)
	if !ok {
		return
	}
	list, err := h.assistant.ListConversations(r.Context(), principal, workspaceID, input)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) createAssistantConversation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistant.CreateConversationInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	conversation, err := h.assistant.CreateConversation(r.Context(), principal, session, workspaceID, input)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, conversation)
}

type assistantRenameConversationRequest struct {
	Title string `json:"title"`
}

func (h *Handler) renameAssistantConversation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantRenameConversationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	summary, err := h.assistant.RenameConversation(r.Context(), principal, workspaceID, conversationID,
		assistant.RenameConversationInput{Title: input.Title},
		identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) deleteAssistantConversation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	deletion, err := h.assistant.DeleteConversation(r.Context(), principal, workspaceID, conversationID,
		identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deletion)
}

type assistantResolveReferencesRequest struct {
	References []assistant.ReferenceInput `json:"references"`
}

func (h *Handler) resolveAssistantReferences(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantResolveReferencesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	views, err := h.assistant.ResolveReferences(r.Context(), principal, session, workspaceID, input.References)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	if views == nil {
		views = []assistant.ReferenceView{}
	}
	writeJSON(w, http.StatusOK, assistant.ReferenceResolveResponse{References: views})
}

func (h *Handler) assistantConversation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	view, err := h.assistant.GetConversation(r.Context(), principal, workspaceID, conversationID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type assistantSendRequest struct {
	Content         string                     `json:"content"`
	ClientRequestID string                     `json:"clientRequestId"`
	Model           string                     `json:"model"`
	ReasoningLevel  string                     `json:"reasoningLevel"`
	Mode            string                     `json:"mode"`
	References      []assistant.ReferenceInput `json:"references"`
	UserID          *int64                     `json:"userId"`
	ActorUserID     *int64                     `json:"actorUserId"`
	ActorID         *int64                     `json:"actorId"`
}

func (h *Handler) sendAssistantMessage(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantSendRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if input.UserID != nil || input.ActorUserID != nil || input.ActorID != nil {
		writeProblem(w, http.StatusBadRequest, "actor-identity-rejected", "The request cannot supply a user identity.", requestID(r))
		return
	}
	conversationID := int64(0)
	if raw := strings.TrimSpace(r.PathValue("conversationId")); raw != "" && raw != "new" {
		parsed, err := assistant.ParseConversationID(raw)
		if err != nil {
			if numeric, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && numeric > 0 {
				parsed = numeric
			} else {
				writeProblem(w, http.StatusNotFound, "not-found", "The conversation was not found.", requestID(r))
				return
			}
		}
		conversationID = parsed
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	view, err := h.assistant.SendMessage(r.Context(), principal, session, workspaceID, conversationID, assistant.SendInput{
		Content: input.Content, ClientRequestID: input.ClientRequestID,
		Model: input.Model, ReasoningLevel: input.ReasoningLevel, Mode: input.Mode, References: input.References,
	}, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) assistantPreferences(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	preferences, err := h.assistant.GetPreferences(r.Context(), principal, workspaceID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preferences)
}

type assistantPreferencesRequest struct {
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

func (h *Handler) saveAssistantPreferences(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantPreferencesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	preferences, err := h.assistant.SavePreferences(r.Context(), principal, session, workspaceID, assistant.PreferencesInput{
		Model: input.Model, ReasoningLevel: input.ReasoningLevel,
	}, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preferences)
}

type assistantConversationModelRequest struct {
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

func (h *Handler) setAssistantConversationModel(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantConversationModelRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	view, err := h.assistant.SetConversationSelection(r.Context(), principal, session, workspaceID, conversationID, assistant.ConversationSelectionInput{
		Model: input.Model, ReasoningLevel: input.ReasoningLevel,
	}, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type assistantConversationModeRequest struct {
	Mode      string `json:"mode"`
	Confirmed bool   `json:"confirmed"`
}

func (h *Handler) setAssistantConversationMode(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantConversationModeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	view, err := h.assistant.SetConversationMode(r.Context(), principal, session, workspaceID, conversationID, assistant.ConversationModeInput{
		Mode: input.Mode, Confirmed: input.Confirmed,
	}, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type assistantRunActionRequest struct {
	RunID string `json:"runId"`
}

func (h *Handler) stopAssistantRun(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantRunActionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	runID, err := parseAssistantRunID(input.RunID)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-run", "The run is invalid.", requestID(r))
		return
	}
	view, err := h.assistant.StopRun(r.Context(), principal, workspaceID, conversationID, runID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) resumeAssistantRun(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input assistantRunActionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	runID, err := parseAssistantRunID(input.RunID)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-run", "The run is invalid.", requestID(r))
		return
	}
	view, err := h.assistant.ResumeRun(r.Context(), principal, session, workspaceID, conversationID, runID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// streamAssistantConversation sends an initial persisted snapshot and then
// persisted run events with SSE flushing. Reconnect reads the same snapshot
// without starting or replaying a run; each poll rechecks current authority.
func (h *Handler) streamAssistantConversation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	view, err := h.assistant.GetConversation(r.Context(), principal, workspaceID, conversationID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	// The snapshot already contains the authoritative persisted state. Start
	// new events after it so a reconnect never replays old deltas on top of the
	// restored transcript.
	cursor := view.LastEventID
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeProblem(w, http.StatusInternalServerError, "stream-failed", "Streaming is not available.", requestID(r))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	snapshot, _ := json.Marshal(view)
	_, _ = fmt.Fprintf(w, "id: %d\nevent: snapshot\ndata: %s\n\n", view.LastEventID, snapshot)
	flusher.Flush()
	poll := time.NewTicker(300 * time.Millisecond)
	heartbeat := time.NewTicker(10 * time.Second)
	lifetime := time.NewTimer(15 * time.Minute)
	defer poll.Stop()
	defer heartbeat.Stop()
	defer lifetime.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-lifetime.C:
			_, _ = fmt.Fprint(w, "event: close\ndata: {\"reason\":\"lifetime\"}\n\n")
			flusher.Flush()
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-poll.C:
			current, err := h.identity.AuthenticateSession(r.Context(), sessionSecretValue(r))
			if err != nil || current.ID != session.ID {
				_, _ = fmt.Fprint(w, "event: close\ndata: {\"reason\":\"session\"}\n\n")
				flusher.Flush()
				return
			}
			events, err := h.assistant.EventsAfter(r.Context(), principal, workspaceID, conversationID, cursor)
			if err != nil {
				_, _ = fmt.Fprint(w, "event: close\ndata: {\"reason\":\"authority\"}\n\n")
				flusher.Flush()
				return
			}
			for _, event := range events {
				payload := event.Payload
				if len(payload) == 0 {
					payload = json.RawMessage(`{}`)
				}
				_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.ID, event.Type, payload)
				cursor = event.ID
			}
			if len(events) > 0 {
				flusher.Flush()
			}
		}
	}
}

func parseAssistantApprovalID(raw string) (int64, error) {
	if key, err := assistant.ParseApprovalID(strings.TrimSpace(raw)); err == nil {
		return key, nil
	}
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && parsed > 0 {
		return parsed, nil
	}
	return 0, assistant.ErrApprovalNotFound
}

func (h *Handler) assistantApprovals(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	approvals, err := h.assistant.ListApprovals(r.Context(), principal, workspaceID, conversationID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": approvals})
}

type assistantApprovalDecisionRequest struct {
	Decision string `json:"decision"`
}

func (h *Handler) decideAssistantApproval(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	approvalID, err := parseAssistantApprovalID(r.PathValue("approvalId"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The approval was not found.", requestID(r))
		return
	}
	var input assistantApprovalDecisionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	view, err := h.assistant.DecideApproval(r.Context(), principal, session, workspaceID, conversationID, approvalID, input.Decision,
		identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) assistantToolDetail(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	conversationID, ok := parseAssistantConversationID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	callID := strings.TrimSpace(r.PathValue("callId"))
	detail, err := h.assistant.ToolDetails(r.Context(), principal, workspaceID, conversationID, callID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func sessionSecretValue(r *http.Request) string {
	if cookie, err := r.Cookie("session"); err == nil {
		return cookie.Value
	}
	return ""
}

type workerRunRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) decodeWorkerRequest(w http.ResponseWriter, r *http.Request, dest any) (assistant.DelegationRequest, bool) {
	if h.workerSecret == "" {
		writeProblem(w, http.StatusUnauthorized, "worker-authentication-required", "The worker service credential is invalid.", requestID(r))
		return assistant.DelegationRequest{}, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024)).Decode(dest); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return assistant.DelegationRequest{}, false
	}
	body, _ := json.Marshal(dest)
	var probe struct {
		WorkspaceID    int64  `json:"workspaceId"`
		ConversationID int64  `json:"conversationId"`
		RunID          int64  `json:"runId"`
		UserID         *int64 `json:"userId"`
		ActorUserID    *int64 `json:"actorUserId"`
		ActorID        *int64 `json:"actorId"`
	}
	_ = json.Unmarshal(body, &probe)
	if probe.UserID != nil || probe.ActorUserID != nil || probe.ActorID != nil {
		writeProblem(w, http.StatusForbidden, "actor-identity-rejected", "Worker requests cannot supply a user identity.", requestID(r))
		return assistant.DelegationRequest{}, false
	}
	pathRunID, err := parseAssistantRunID(r.PathValue("runId"))
	if err != nil || (probe.RunID != 0 && probe.RunID != pathRunID) || probe.WorkspaceID <= 0 || probe.ConversationID <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The run reference is invalid.", requestID(r))
		return assistant.DelegationRequest{}, false
	}
	return assistant.DelegationRequest{
		Secret:         r.Header.Get("X-Assistant-Delegation"),
		WorkspaceID:    identity.WorkspaceID(probe.WorkspaceID),
		ConversationID: probe.ConversationID,
		RunID:          pathRunID,
	}, true
}

func (h *Handler) workerRunContext(w http.ResponseWriter, r *http.Request) {
	var input workerRunRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationRunContext
	result, err := h.assistant.WorkerRunContext(r.Context(), req)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) workerProviderConfig(w http.ResponseWriter, r *http.Request) {
	var input workerRunRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationProviderCredential
	result, err := h.assistant.WorkerProviderConfig(r.Context(), req)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, result)
}

type workerBudgetReserveRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	RequestKey     string `json:"requestKey"`
	PromptBytes    int64  `json:"promptBytes"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) workerBudgetReserve(w http.ResponseWriter, r *http.Request) {
	var input workerBudgetReserveRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationBudgetReserve
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	result, err := h.assistant.WorkerReserveModelRequest(r.Context(), req, input.RequestKey, input.PromptBytes, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, result)
}

type workerBudgetSettleRequest struct {
	WorkspaceID     int64  `json:"workspaceId"`
	ConversationID  int64  `json:"conversationId"`
	RunID           int64  `json:"runId"`
	RequestKey      string `json:"requestKey"`
	Outcome         string `json:"outcome"`
	InputTokens     int64  `json:"inputTokens"`
	OutputTokens    int64  `json:"outputTokens"`
	ReasoningTokens int64  `json:"reasoningTokens"`
	ActualCents     int64  `json:"actualCents"`
	ActualKnown     bool   `json:"actualKnown"`
	Reason          string `json:"reason"`
	UserID          *int64 `json:"userId"`
	ActorUserID     *int64 `json:"actorUserId"`
	ActorID         *int64 `json:"actorId"`
}

func (h *Handler) workerBudgetSettle(w http.ResponseWriter, r *http.Request) {
	var input workerBudgetSettleRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationBudgetSettle
	err := h.assistant.WorkerSettleModelRequest(r.Context(), req, input.RequestKey, workspaceai.BudgetSettlement{
		Outcome: input.Outcome, InputTokens: input.InputTokens, OutputTokens: input.OutputTokens,
		ReasoningTokens: input.ReasoningTokens, ActualCents: input.ActualCents, ActualKnown: input.ActualKnown, Reason: input.Reason,
	})
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type reconcileAssistantBudgetRequest struct {
	ReservationID   int64  `json:"reservationId"`
	Outcome         string `json:"outcome"`
	InputTokens     int64  `json:"inputTokens"`
	OutputTokens    int64  `json:"outputTokens"`
	ReasoningTokens int64  `json:"reasoningTokens"`
	ActualCents     int64  `json:"actualCents"`
	ActualKnown     bool   `json:"actualKnown"`
	Reason          string `json:"reason"`
}

func (h *Handler) reconcileAssistantBudget(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAssistantSession(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input reconcileAssistantBudgetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	reservation, err := h.assistant.ReconcileBudget(r.Context(), principal, session, workspaceID, workspaceai.BudgetReconciliationInput{
		ReservationID: input.ReservationID, Outcome: input.Outcome,
		InputTokens: input.InputTokens, OutputTokens: input.OutputTokens,
		ReasoningTokens: input.ReasoningTokens,
		ActualCents:     input.ActualCents, ActualKnown: input.ActualKnown, Reason: input.Reason,
	}, audit)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reservationId": reservation.ID, "status": reservation.Status, "outcome": reservation.Outcome,
		"reservedCents": reservation.ReservedCents, "estimatedCents": reservation.EstimatedCents,
		"actualCents": reservation.ActualCents, "releasedCents": reservation.ReleasedCents, "overageCents": reservation.OverageCents,
	})
}

func (h *Handler) workerRenew(w http.ResponseWriter, r *http.Request) {
	var input workerRunRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationRunRenew
	result, err := h.assistant.RenewDelegation(r.Context(), req)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type workerTextRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	Text           string `json:"text"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) workerAppendText(w http.ResponseWriter, r *http.Request) {
	var input workerTextRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerAppendText(r.Context(), req, input.Text); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workerThinkingRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	RequestKey     string `json:"requestKey"`
	Text           string `json:"text"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) workerAppendThinking(w http.ResponseWriter, r *http.Request) {
	var input workerThinkingRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerAppendThinking(r.Context(), req, input.RequestKey, input.Text); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) workerCompleteThinking(w http.ResponseWriter, r *http.Request) {
	var input workerThinkingRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerCompleteThinking(r.Context(), req, input.RequestKey); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workerProviderStateRequest struct {
	WorkspaceID    int64           `json:"workspaceId"`
	ConversationID int64           `json:"conversationId"`
	RunID          int64           `json:"runId"`
	State          json.RawMessage `json:"state"`
	UserID         *int64          `json:"userId"`
	ActorUserID    *int64          `json:"actorUserId"`
	ActorID        *int64          `json:"actorId"`
}

func (h *Handler) workerSaveProviderState(w http.ResponseWriter, r *http.Request) {
	var input workerProviderStateRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerSaveProviderState(r.Context(), req, input.State); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) workerComplete(w http.ResponseWriter, r *http.Request) {
	var input workerTextRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerComplete(r.Context(), req, input.Text); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workerFailRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	Code           string `json:"code"`
	Ambiguous      bool   `json:"ambiguous"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) workerFail(w http.ResponseWriter, r *http.Request) {
	var input workerFailRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	if err := h.assistant.WorkerFail(r.Context(), req, input.Code, input.Ambiguous); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workerOperationRequest struct {
	WorkspaceID    int64           `json:"workspaceId"`
	ConversationID int64           `json:"conversationId"`
	RunID          int64           `json:"runId"`
	OperationID    string          `json:"operationId"`
	Operation      string          `json:"operation"`
	Arguments      json.RawMessage `json:"arguments"`
	Outcome        string          `json:"outcome"`
	Unknown        bool            `json:"unknown"`
	UserID         *int64          `json:"userId"`
	ActorUserID    *int64          `json:"actorUserId"`
	ActorID        *int64          `json:"actorId"`
}

func (h *Handler) workerOperation(w http.ResponseWriter, r *http.Request) {
	var input workerOperationRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	req.Operation = assistant.OperationRunOperation
	result, err := h.assistant.WorkerRecordOperation(r.Context(), req, assistant.OperationInput{
		OperationID: input.OperationID, Operation: input.Operation, Arguments: input.Arguments,
	}, input.Outcome, input.Unknown)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type workerToolBeginRequest struct {
	WorkspaceID    int64           `json:"workspaceId"`
	ConversationID int64           `json:"conversationId"`
	RunID          int64           `json:"runId"`
	CallID         string          `json:"callId"`
	ToolName       string          `json:"toolName"`
	Arguments      json.RawMessage `json:"arguments"`
	UserID         *int64          `json:"userId"`
	ActorUserID    *int64          `json:"actorUserId"`
	ActorID        *int64          `json:"actorId"`
}

func (h *Handler) workerToolBegin(w http.ResponseWriter, r *http.Request) {
	var input workerToolBeginRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	result, err := h.assistant.WorkerBeginTool(r.Context(), req, input.CallID, input.ToolName, input.Arguments)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type workerToolExecuteRequest struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	CallID         string `json:"callId"`
	UserID         *int64 `json:"userId"`
	ActorUserID    *int64 `json:"actorUserId"`
	ActorID        *int64 `json:"actorId"`
}

func (h *Handler) workerToolExecute(w http.ResponseWriter, r *http.Request) {
	var input workerToolExecuteRequest
	req, ok := h.decodeWorkerRequest(w, r, &input)
	if !ok {
		return
	}
	result, err := h.assistant.WorkerExecuteTool(r.Context(), req, input.CallID)
	if err != nil {
		writeAssistantError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeAssistantError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *assistant.InvalidError
	var budget *workspaceai.BudgetError
	switch {
	case errors.Is(err, workspaceai.ErrProviderPrivacyReview):
		writeProblem(w, http.StatusConflict, "ai-provider-privacy-review", "The selected model needs a current provider privacy review. Ask a workspace owner or select another eligible model.", requestID(r))
	case errors.As(err, &budget):
		status := http.StatusConflict
		code := "assistant-" + strings.ReplaceAll(budget.Code, "_", "-")
		detail := "The assistant budget does not allow this request right now."
		switch {
		case strings.Contains(budget.Code, "rate_limited"):
			status = http.StatusTooManyRequests
			detail = "Too many assistant requests. Wait a moment and try again."
		case budget.Code == "budget_user_exceeded":
			detail = "Your monthly AI allowance is used or reserved. Wait for the UTC monthly reset or ask a workspace owner to increase your cap."
		case budget.Code == "budget_workspace_exceeded":
			detail = "The workspace monthly AI budget is used or reserved. Wait for the UTC monthly reset or ask a workspace owner to increase the cap."
		case budget.Code == "budget_overage_unresolved":
			detail = "An AI charge exceeded its approved bound and must be reconciled or the cap increased before new requests."
		case budget.Code == "budget_context_exceeded":
			detail = "The message is too large for the approved model input limit."
		case budget.Code == "budget_price_unknown" || budget.Code == "budget_input_limit_unknown" || budget.Code == "budget_output_bound_unknown":
			detail = "The approved model pricing or input bound is not configured. Requests fail closed until an owner completes it."
		case budget.Code == "budget_unavailable" || budget.Code == "budget_cap_unknown" || budget.Code == "budget_rate_bound_unknown":
			detail = "The AI budget or bounds are unavailable. Requests fail closed until the workspace configuration is complete."
		}
		writeProblem(w, status, code, detail, requestID(r))
	case errors.Is(err, workspaceai.ErrBudgetConflict):
		writeProblem(w, http.StatusConflict, "assistant-budget-conflict", "The request identity was reused with different arguments.", requestID(r))
	case errors.Is(err, workspaceai.ErrBudgetClosed):
		writeProblem(w, http.StatusConflict, "assistant-budget-closed", "The budget reservation is no longer open.", requestID(r))
	case errors.Is(err, workspaceai.ErrBudgetNotFound):
		writeProblem(w, http.StatusNotFound, "not-found", "The budget reservation was not found.", requestID(r))
	case errors.Is(err, workspaceai.ErrInvalidInput):
	case errors.As(err, &invalid):
		fields := make(map[string]string, len(invalid.Fields))
		for key, value := range invalid.Fields {
			fields[key] = value
		}
		writeAssistantProblem(w, r, http.StatusUnprocessableEntity, "assistant-invalid", "Check the highlighted fields, then try again.", fields)
	case errors.Is(err, identity.ErrInvalidSession):
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "assistant-denied", "The assistant is not available for this workspace.", requestID(r))
	case errors.Is(err, assistant.ErrConversationNotFound), errors.Is(err, assistant.ErrRunNotFound), errors.Is(err, assistant.ErrToolCallNotFound), errors.Is(err, assistant.ErrApprovalNotFound):
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
	case errors.Is(err, assistant.ErrReferenceUnavailable):
		writeProblem(w, http.StatusConflict, "assistant-reference-unavailable", "A referenced record or list is not available. Remove it or update the reference before sending.", requestID(r))
	case errors.Is(err, assistant.ErrRunActive):
		writeProblem(w, http.StatusConflict, "assistant-run-active", "A response is already in progress for this conversation.", requestID(r))
	case errors.Is(err, assistant.ErrRunNotActive):
		writeProblem(w, http.StatusConflict, "assistant-run-inactive", "The run is not active.", requestID(r))
	case errors.Is(err, assistant.ErrRunNotResumable):
		writeProblem(w, http.StatusConflict, "assistant-run-not-resumable", "The run cannot be resumed from this session.", requestID(r))
	case errors.Is(err, assistant.ErrProviderModelChanged):
		writeProblem(w, http.StatusConflict, "assistant-model-changed", "The conversation model is no longer approved. Start a new conversation.", requestID(r))
	case errors.Is(err, assistant.ErrAccessNotGranted):
		writeProblem(w, http.StatusForbidden, "assistant-access-denied", "AI access is not granted for this workspace.", requestID(r))
	case errors.Is(err, assistant.ErrModelSelectionRequired):
		writeProblem(w, http.StatusConflict, "assistant-model-selection-required", "Select an approved model and supported reasoning level.", requestID(r))
	case errors.Is(err, assistant.ErrModelUnavailable):
		writeProblem(w, http.StatusConflict, "assistant-model-unavailable", "The selected model is not approved or is unavailable.", requestID(r))
	case errors.Is(err, assistant.ErrRunModelLocked):
		writeProblem(w, http.StatusConflict, "assistant-model-locked", "The conversation model cannot change while a run is active.", requestID(r))
	case errors.Is(err, assistant.ErrModeLocked):
		writeProblem(w, http.StatusConflict, "assistant-mode-locked", "The conversation mode cannot change while a run is active.", requestID(r))
	case errors.Is(err, assistant.ErrApprovalNotPending):
		writeProblem(w, http.StatusConflict, "assistant-approval-not-pending", "The approval is no longer pending.", requestID(r))
	case errors.Is(err, assistant.ErrModeNotGranted):
		writeProblem(w, http.StatusForbidden, "assistant-mode-not-granted", "This assistant mode is not granted.", requestID(r))
	case errors.Is(err, assistant.ErrModeConfirmationRequired):
		writeProblem(w, http.StatusUnprocessableEntity, "assistant-mode-confirmation-required", "Confirm the warning before activating Unrestricted mode.", requestID(r))
	case errors.Is(err, assistant.ErrActivationBlocked):
		writeProblem(w, http.StatusForbidden, "assistant-activation-blocked", "AI is not activated for this installation yet.", requestID(r))
	case errors.Is(err, assistant.ErrAIUnavailable):
		writeProblem(w, http.StatusConflict, "assistant-unavailable", "AI is not available for this workspace.", requestID(r))
	case errors.Is(err, assistant.ErrRecoveryRequired):
		writeProblem(w, http.StatusServiceUnavailable, "assistant-recovery-required", "Private conversations are unavailable until restore deletion replay completes.", requestID(r))
	case errors.Is(err, assistant.ErrRecoveryToken), errors.Is(err, assistant.ErrTombstoneConflict):
		writeProblem(w, http.StatusConflict, "assistant-recovery-conflict", "The deletion replay could not be applied.", requestID(r))
	case errors.Is(err, assistant.ErrDelegationInvalid):
		writeProblem(w, http.StatusUnauthorized, "delegation-invalid", "The run delegation is invalid.", requestID(r))
	case errors.Is(err, assistant.ErrDelegationExpired):
		writeProblem(w, http.StatusUnauthorized, "delegation-expired", "The run delegation expired and requires explicit resume.", requestID(r))
	case errors.Is(err, assistant.ErrAuthorityRevoked):
		writeProblem(w, http.StatusForbidden, "authority-revoked", "The run authority is no longer valid.", requestID(r))
	case errors.Is(err, assistant.ErrOperationNotAllowed):
		writeProblem(w, http.StatusForbidden, "operation-not-allowed", "The operation is not allowed by this delegation.", requestID(r))
	case errors.Is(err, assistant.ErrOperationConflict):
		writeProblem(w, http.StatusConflict, "operation-conflict", "The operation ID was reused with different arguments.", requestID(r))
	case errors.Is(err, assistant.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "assistant-invalid", "The assistant request is invalid.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "assistant-failed", "Unable to complete the assistant operation.", requestID(r))
	}
}

func writeAssistantProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status),
		"status": status, "detail": detail, "instance": "urn:request:" + requestID(r),
		"code": code, "requestId": requestID(r),
	}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	_ = json.NewEncoder(w).Encode(body)
}
