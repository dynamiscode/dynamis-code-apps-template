package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type sessionContextKey struct{}

// WithSession attaches the authenticated private UI session to a context so
// assistant use-case handlers can reuse the session-bound service methods.
func WithSession(ctx context.Context, session identity.Session) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, session)
}

func sessionFromContext(ctx context.Context) (identity.Session, error) {
	session, ok := ctx.Value(sessionContextKey{}).(identity.Session)
	if !ok || session.ID == "" {
		return identity.Session{}, identity.ErrInvalidSession
	}
	return session, nil
}

type assistantNoInput struct{}

type assistantConversationInput struct {
	ConversationID string `json:"conversationId"`
}

type assistantConversationRenameInput struct {
	ConversationID string `json:"conversationId"`
	Title          string `json:"title"`
}

type assistantConversationsListInput struct {
	Search string `json:"search,omitempty"`
	Page   int    `json:"page,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type assistantConversationCreateInput struct {
	Title          string `json:"title,omitempty"`
	Model          string `json:"model,omitempty"`
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
	Mode           string `json:"mode,omitempty"`
}

type assistantPreferencesInput struct {
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

type assistantConversationModelInput struct {
	ConversationID string `json:"conversationId"`
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

type assistantConversationModeInput struct {
	ConversationID string `json:"conversationId"`
	Mode           string `json:"mode"`
	Confirmed      bool   `json:"confirmed,omitempty"`
}

type assistantSendUseCaseInput struct {
	ConversationID  string           `json:"conversationId,omitempty"`
	Content         string           `json:"content"`
	ClientRequestID string           `json:"clientRequestId,omitempty"`
	Model           string           `json:"model,omitempty"`
	ReasoningLevel  string           `json:"reasoningLevel,omitempty"`
	Mode            string           `json:"mode,omitempty"`
	References      []ReferenceInput `json:"references,omitempty"`
}

type assistantRunActionInput struct {
	ConversationID string `json:"conversationId"`
	RunID          string `json:"runId"`
}

type assistantToolDetailInput struct {
	ConversationID string `json:"conversationId"`
	CallID         string `json:"callId"`
}

type assistantApprovalDecisionInput struct {
	ConversationID string `json:"conversationId"`
	ApprovalID     string `json:"approvalId"`
	Decision       string `json:"decision"`
}

type assistantReferencesResolveInput struct {
	References []ReferenceInput `json:"references"`
}

type assistantApprovalsResult struct {
	Approvals []Approval `json:"approvals"`
}

type assistantBudgetReconcileInput struct {
	ReservationID   int64  `json:"reservationId"`
	Outcome         string `json:"outcome"`
	InputTokens     int64  `json:"inputTokens,omitempty"`
	OutputTokens    int64  `json:"outputTokens,omitempty"`
	ReasoningTokens int64  `json:"reasoningTokens,omitempty"`
	ActualCents     int64  `json:"actualCents,omitempty"`
	ActualKnown     bool   `json:"actualKnown,omitempty"`
	Reason          string `json:"reason"`
}

type assistantBudgetReconcileResult struct {
	ReservationID  int64  `json:"reservationId"`
	Status         string `json:"status"`
	Outcome        string `json:"outcome"`
	ReservedCents  int64  `json:"reservedCents"`
	EstimatedCents int64  `json:"estimatedCents"`
	ActualCents    int64  `json:"actualCents"`
	ReleasedCents  int64  `json:"releasedCents"`
	OverageCents   int64  `json:"overageCents"`
}

func assistantUseCaseError(err error) error {
	var invalid *InvalidError
	var workspaceInvalid *workspaceai.InvalidError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, workspaceai.ErrProviderPrivacyReview):
		return err
	case errors.As(err, &invalid), errors.As(err, &workspaceInvalid), errors.Is(err, ErrInvalidInput), errors.Is(err, ErrReferenceUnavailable),
		errors.Is(err, ErrModeConfirmationRequired), errors.Is(err, ErrModelSelectionRequired),
		errors.Is(err, ErrRunActive), errors.Is(err, ErrRunNotActive), errors.Is(err, ErrRunNotResumable), errors.Is(err, ErrApprovalNotPending),
		errors.Is(err, ErrRunModelLocked), errors.Is(err, ErrModeLocked), errors.Is(err, ErrModelUnavailable),
		errors.Is(err, ErrProviderModelChanged), errors.Is(err, ErrOperationConflict):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrInvalidSession),
		errors.Is(err, ErrAccessNotGranted), errors.Is(err, ErrModeNotGranted), errors.Is(err, ErrActivationBlocked),
		errors.Is(err, ErrConversationNotFound), errors.Is(err, ErrRunNotFound), errors.Is(err, ErrToolCallNotFound),
		errors.Is(err, ErrApprovalNotFound), errors.Is(err, ErrRecoveryRequired):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	default:
		return err
	}
}

func assistantReadMeta(id, title, description string) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions:    []identity.Permission{identity.WorkspaceRead},
		PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalUser},
		Risk:           usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
}

func assistantWriteMeta(id, title, description string, classification usecases.ActionClassification) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions:    []identity.Permission{identity.WorkspaceRead},
		PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalUser},
		Risk:           usecases.RiskWrite, Classification: classification,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
}

func useCaseConversationID(raw string, allowNew bool) (int64, error) {
	raw = strings.TrimSpace(raw)
	if allowNew && (raw == "" || raw == "new") {
		return 0, nil
	}
	key, err := ParseConversationID(raw)
	if err == nil {
		return key, nil
	}
	if parsed, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && parsed > 0 {
		return parsed, nil
	}
	return 0, ErrConversationNotFound
}

func useCaseRunID(raw string) (int64, error) {
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && parsed > 0 {
		return parsed, nil
	}
	return ParseRunID(strings.TrimSpace(raw))
}

func useCaseApprovalID(raw string) (int64, error) {
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && parsed > 0 {
		return parsed, nil
	}
	return ParseApprovalID(strings.TrimSpace(raw))
}

// UseCases registers the user-facing assistant conversation, preferences,
// approvals, references, and budget actions on the shared use-case registry.
// Worker orchestration and SSE streaming stay outside the registry.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("assistant use cases require the assistant service")
	}
	descriptors := make([]*usecases.Descriptor, 0, 18)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}

	contextGet, err := usecases.Define(
		assistantReadMeta("assistant_context_get_v1", "Read assistant context",
			"Read the member's assistant availability, models, modes, and budget context."),
		func(ctx context.Context, ex usecases.Execution, _ assistantNoInput) (usecases.Reply[Context], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[Context]{}, assistantUseCaseError(err)
			}
			view, err := s.Context(ctx, ex.Actor, session, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[Context]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[Context]{Data: view, Summary: "Read assistant context."}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix, http.StatusOK, usecases.DefaultJSONRoute),
	)
	if err := add(contextGet, err); err != nil {
		return nil, err
	}

	preferencesGet, err := usecases.Define(
		assistantReadMeta("assistant_preferences_get_v1", "Read assistant preferences",
			"Read the member's default assistant model and reasoning preference."),
		func(ctx context.Context, ex usecases.Execution, _ assistantNoInput) (usecases.Reply[Preferences], error) {
			view, err := s.GetPreferences(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[Preferences]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[Preferences]{Data: view, Summary: "Read assistant preferences."}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix+"/preferences", http.StatusOK, usecases.DefaultJSONRoute),
	)
	if err := add(preferencesGet, err); err != nil {
		return nil, err
	}

	preferencesSave, err := usecases.Define(
		assistantWriteMeta("assistant_preferences_save_v1", "Save assistant preferences",
			"Save the member's explicit default assistant model and supported reasoning choice.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantPreferencesInput) (usecases.Reply[Preferences], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[Preferences]{}, assistantUseCaseError(err)
			}
			view, err := s.SavePreferences(ctx, ex.Actor, session, ex.WorkspaceID, PreferencesInput{
				Model: input.Model, ReasoningLevel: input.ReasoningLevel,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[Preferences]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[Preferences]{Data: view, Summary: "Saved assistant preferences."}, nil
		},
		privateUIRoute(http.MethodPatch, privateUIAssistantPrefix+"/preferences", http.StatusOK, usecases.DefaultJSONRoute),
	)
	if err := add(preferencesSave, err); err != nil {
		return nil, err
	}

	conversationsList, err := usecases.Define(
		assistantReadMeta("assistant_conversations_list_v1", "List assistant conversations",
			"List the member's own assistant conversations with optional search and pagination."),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationsListInput) (usecases.Reply[ConversationList], error) {
			list, err := s.ListConversations(ctx, ex.Actor, ex.WorkspaceID, ListConversationsInput{
				Search: input.Search, Page: input.Page, Limit: input.Limit,
			})
			if err != nil {
				return usecases.Reply[ConversationList]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationList]{Data: list, Summary: "Listed assistant conversations."}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix+"/conversations", http.StatusOK, conversationsListRouteInput),
	)
	if err := add(conversationsList, err); err != nil {
		return nil, err
	}

	conversationCreate, err := usecases.Define(
		assistantWriteMeta("assistant_conversation_create_v1", "Create assistant conversation",
			"Create one private assistant conversation with an optional title, model, and mode.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationCreateInput) (usecases.Reply[ConversationSummary], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationSummary]{}, assistantUseCaseError(err)
			}
			summary, err := s.CreateConversation(ctx, ex.Actor, session, ex.WorkspaceID, CreateConversationInput{
				Title: input.Title, Model: input.Model, ReasoningLevel: input.ReasoningLevel, Mode: input.Mode,
			})
			if err != nil {
				return usecases.Reply[ConversationSummary]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationSummary]{
				Data: summary, Summary: "Created assistant conversation.",
				Reference: &usecases.Reference{Type: "assistant_conversation", ID: summary.ID},
			}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations", http.StatusCreated, usecases.DefaultJSONRoute),
	)
	if err := add(conversationCreate, err); err != nil {
		return nil, err
	}

	conversationGet, err := usecases.Define(
		assistantReadMeta("assistant_conversation_get_v1", "Read assistant conversation",
			"Read one own assistant conversation with messages, tool calls, approvals, and active run state."),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationInput) (usecases.Reply[ConversationView], error) {
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.GetConversation(ctx, ex.Actor, ex.WorkspaceID, key)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Read assistant conversation."}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix+"/conversations/{conversationId}", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(conversationGet, err); err != nil {
		return nil, err
	}

	conversationRename, err := usecases.Define(
		assistantWriteMeta("assistant_conversation_rename_v1", "Rename assistant conversation",
			"Rename one own assistant conversation.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationRenameInput) (usecases.Reply[ConversationSummary], error) {
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationSummary]{}, assistantUseCaseError(err)
			}
			summary, err := s.RenameConversation(ctx, ex.Actor, ex.WorkspaceID, key, RenameConversationInput{Title: input.Title},
				identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationSummary]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationSummary]{
				Data: summary, Summary: "Renamed assistant conversation.",
				Reference: &usecases.Reference{Type: "assistant_conversation", ID: summary.ID},
			}, nil
		},
		privateUIRoute(http.MethodPatch, privateUIAssistantPrefix+"/conversations/{conversationId}", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(conversationRename, err); err != nil {
		return nil, err
	}

	conversationDelete, err := usecases.Define(
		assistantWriteMeta("assistant_conversation_delete_v1", "Delete assistant conversation",
			"Request deletion of one own assistant conversation, canceling active work first.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationInput) (usecases.Reply[ConversationDeletion], error) {
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationDeletion]{}, assistantUseCaseError(err)
			}
			deletion, err := s.DeleteConversation(ctx, ex.Actor, ex.WorkspaceID, key, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationDeletion]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationDeletion]{
				Data: deletion, Summary: "Deleted assistant conversation.",
				Reference: &usecases.Reference{Type: "assistant_conversation", ID: deletion.ID},
			}, nil
		},
		privateUIRoute(http.MethodDelete, privateUIAssistantPrefix+"/conversations/{conversationId}", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(conversationDelete, err); err != nil {
		return nil, err
	}

	messageSend, err := usecases.Define(
		assistantWriteMeta("assistant_message_send_v1", "Send assistant message",
			"Send a message in a new or existing own conversation and start a durable run.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantSendUseCaseInput) (usecases.Reply[ConversationView], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			key, err := useCaseConversationID(input.ConversationID, true)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.SendMessage(ctx, ex.Actor, session, ex.WorkspaceID, key, SendInput{
				Content: input.Content, ClientRequestID: input.ClientRequestID,
				Model: input.Model, ReasoningLevel: input.ReasoningLevel, Mode: input.Mode, References: input.References,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{
				Data: view, Summary: "Sent assistant message.",
				Reference: &usecases.Reference{Type: "assistant_conversation", ID: view.Conversation.ID},
			}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/messages", http.StatusOK, sendMessageRouteInput),
	)
	if err := add(messageSend, err); err != nil {
		return nil, err
	}

	modelSet, err := usecases.Define(
		assistantWriteMeta("assistant_conversation_model_set_v1", "Set conversation model",
			"Set the approved model and reasoning level for one own conversation.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationModelInput) (usecases.Reply[ConversationView], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.SetConversationSelection(ctx, ex.Actor, session, ex.WorkspaceID, key, ConversationSelectionInput{
				Model: input.Model, ReasoningLevel: input.ReasoningLevel,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Set assistant conversation model."}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/model", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(modelSet, err); err != nil {
		return nil, err
	}

	modeSet, err := usecases.Define(
		assistantWriteMeta("assistant_conversation_mode_set_v1", "Set conversation mode",
			"Set the action mode for one own conversation, requiring explicit confirmation for Unrestricted.", usecases.HighRiskAction(usecases.ActionCategorySecurityControls)),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationModeInput) (usecases.Reply[ConversationView], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.SetConversationMode(ctx, ex.Actor, session, ex.WorkspaceID, key, ConversationModeInput{
				Mode: input.Mode, Confirmed: input.Confirmed,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Set assistant conversation mode."}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/mode", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(modeSet, err); err != nil {
		return nil, err
	}

	runStop, err := usecases.Define(
		assistantWriteMeta("assistant_run_stop_v1", "Stop assistant run",
			"Stop one active own run without undoing actions already recorded.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantRunActionInput) (usecases.Reply[ConversationView], error) {
			conversationKey, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			runKey, err := useCaseRunID(input.RunID)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.StopRun(ctx, ex.Actor, ex.WorkspaceID, conversationKey, runKey, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Stopped assistant run."}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/stop", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(runStop, err); err != nil {
		return nil, err
	}

	runResume, err := usecases.Define(
		assistantWriteMeta("assistant_run_resume_v1", "Resume assistant run",
			"Resume one own paused or interrupted run from a fresh authenticated session.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantRunActionInput) (usecases.Reply[ConversationView], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			conversationKey, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			runKey, err := useCaseRunID(input.RunID)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.ResumeRun(ctx, ex.Actor, session, ex.WorkspaceID, conversationKey, runKey, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Resumed assistant run."}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/resume", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(runResume, err); err != nil {
		return nil, err
	}

	toolDetail, err := usecases.Define(
		assistantReadMeta("assistant_tool_detail_get_v1", "Read assistant tool detail",
			"Read authorized, credential-redacted arguments and results for one tool call in an own conversation."),
		func(ctx context.Context, ex usecases.Execution, input assistantToolDetailInput) (usecases.Reply[ToolCallDetail], error) {
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ToolCallDetail]{}, assistantUseCaseError(err)
			}
			detail, err := s.ToolDetails(ctx, ex.Actor, ex.WorkspaceID, key, input.CallID)
			if err != nil {
				return usecases.Reply[ToolCallDetail]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ToolCallDetail]{Data: detail, Summary: "Read assistant tool call detail."}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix+"/conversations/{conversationId}/tools/{callId}", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) {
				return routeInputWithPath(r, "conversationId", "callId")
			}),
	)
	if err := add(toolDetail, err); err != nil {
		return nil, err
	}

	approvalsList, err := usecases.Define(
		assistantReadMeta("assistant_approvals_list_v1", "List assistant approvals",
			"List pending and decided approvals for one own assistant conversation."),
		func(ctx context.Context, ex usecases.Execution, input assistantConversationInput) (usecases.Reply[assistantApprovalsResult], error) {
			key, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[assistantApprovalsResult]{}, assistantUseCaseError(err)
			}
			approvals, err := s.ListApprovals(ctx, ex.Actor, ex.WorkspaceID, key)
			if err != nil {
				return usecases.Reply[assistantApprovalsResult]{}, assistantUseCaseError(err)
			}
			if approvals == nil {
				approvals = []Approval{}
			}
			return usecases.Reply[assistantApprovalsResult]{
				Data: assistantApprovalsResult{Approvals: approvals}, Summary: "Listed assistant approvals.",
			}, nil
		},
		privateUIRoute(http.MethodGet, privateUIAssistantPrefix+"/conversations/{conversationId}/approvals", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) { return routeInputWithPath(r, "conversationId") }),
	)
	if err := add(approvalsList, err); err != nil {
		return nil, err
	}

	approvalDecide, err := usecases.Define(
		assistantWriteMeta("assistant_approval_decide_v1", "Decide assistant approval",
			"Approve or reject one pending approval in an own conversation after rechecking authority.", usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input assistantApprovalDecisionInput) (usecases.Reply[ConversationView], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			conversationKey, err := useCaseConversationID(input.ConversationID, false)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			approvalKey, err := useCaseApprovalID(input.ApprovalID)
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			view, err := s.DecideApproval(ctx, ex.Actor, session, ex.WorkspaceID, conversationKey, approvalKey, input.Decision,
				identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ConversationView]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[ConversationView]{Data: view, Summary: "Recorded assistant approval decision."}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/conversations/{conversationId}/approvals/{approvalId}/decision", http.StatusOK,
			func(r *http.Request) (json.RawMessage, error) {
				return routeInputWithPath(r, "conversationId", "approvalId")
			}),
	)
	if err := add(approvalDecide, err); err != nil {
		return nil, err
	}

	referencesResolve, err := usecases.Define(
		assistantReadMeta("assistant_references_resolve_v1", "Resolve assistant references",
			"Resolve unsent composer references against current authorization without storing or sending them."),
		func(ctx context.Context, ex usecases.Execution, input assistantReferencesResolveInput) (usecases.Reply[ReferenceResolveResponse], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[ReferenceResolveResponse]{}, assistantUseCaseError(err)
			}
			views, err := s.ResolveReferences(ctx, ex.Actor, session, ex.WorkspaceID, input.References)
			if err != nil {
				return usecases.Reply[ReferenceResolveResponse]{}, assistantUseCaseError(err)
			}
			if views == nil {
				views = []ReferenceView{}
			}
			return usecases.Reply[ReferenceResolveResponse]{
				Data: ReferenceResolveResponse{References: views}, Summary: "Resolved assistant references.",
			}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/references/resolve", http.StatusOK, usecases.DefaultJSONRoute),
	)
	if err := add(referencesResolve, err); err != nil {
		return nil, err
	}

	budgetReconcile, err := usecases.Define(
		assistantWriteMeta("assistant_budget_reconcile_v1", "Reconcile assistant budget",
			"Reconcile one held or unknown assistant budget reservation with a documented owner reason.", usecases.HighRiskAction(usecases.ActionCategoryFinancial)),
		func(ctx context.Context, ex usecases.Execution, input assistantBudgetReconcileInput) (usecases.Reply[assistantBudgetReconcileResult], error) {
			session, err := sessionFromContext(ctx)
			if err != nil {
				return usecases.Reply[assistantBudgetReconcileResult]{}, assistantUseCaseError(err)
			}
			reservation, err := s.ReconcileBudget(ctx, ex.Actor, session, ex.WorkspaceID, workspaceai.BudgetReconciliationInput{
				ReservationID: input.ReservationID, Outcome: input.Outcome,
				InputTokens: input.InputTokens, OutputTokens: input.OutputTokens, ReasoningTokens: input.ReasoningTokens,
				ActualCents: input.ActualCents, ActualKnown: input.ActualKnown, Reason: input.Reason,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[assistantBudgetReconcileResult]{}, assistantUseCaseError(err)
			}
			return usecases.Reply[assistantBudgetReconcileResult]{
				Data: assistantBudgetReconcileResult{
					ReservationID: reservation.ID, Status: reservation.Status, Outcome: reservation.Outcome,
					ReservedCents: reservation.ReservedCents, EstimatedCents: reservation.EstimatedCents,
					ActualCents: reservation.ActualCents, ReleasedCents: reservation.ReleasedCents, OverageCents: reservation.OverageCents,
				},
				Summary: "Reconciled the assistant budget reservation.",
			}, nil
		},
		privateUIRoute(http.MethodPost, privateUIAssistantPrefix+"/budget/reconcile", http.StatusOK, usecases.DefaultJSONRoute),
	)
	if err := add(budgetReconcile, err); err != nil {
		return nil, err
	}
	return descriptors, nil
}
