// Package assistant owns durable assistant conversations, messages, runs,
// events, worker delegation, and idempotent operation records. The application
// database is authoritative; Temporal workflow history carries only opaque IDs.
package assistant

import (
	"encoding/json"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

const (
	ModeRequireApproval = "require_approval"
	ModeAuto            = "auto"
	ModeUnrestricted    = "unrestricted"

	RunStatusConnecting       = "connecting"
	RunStatusGenerating       = "generating"
	RunStatusReconnecting     = "reconnecting"
	RunStatusAwaitingApproval = "awaiting_approval"
	RunStatusStopped          = "stopped"
	RunStatusFailed           = "failed"
	RunStatusOutcomeUnknown   = "outcome_unknown"
	RunStatusCompleted        = "completed"

	DispatchPending    = "pending"
	DispatchDispatched = "dispatched"
	DispatchUnknown    = "unknown"

	OutcomeKnown   = "known"
	OutcomeUnknown = "unknown"

	BudgetNone   = "none"
	BudgetHeld   = "held"
	BudgetClosed = "reconciled"

	OperationStateRecorded = "recorded"
	OperationStateUnknown  = "outcome_unknown"

	OperationRunContext         = "run.context"
	OperationRunEmit            = "run.emit"
	OperationRunComplete        = "run.complete"
	OperationRunFail            = "run.fail"
	OperationRunRenew           = "run.renew"
	OperationRunOperation       = "run.operation"
	OperationRunTool            = "run.tool"
	OperationProviderCredential = "provider.credential"

	ToolStatusPending          = "pending"
	ToolStatusAwaitingApproval = "awaiting_approval"
	ToolStatusCompleted        = "completed"
	ToolStatusFailed           = "failed"
	ToolStatusUnknown          = "unknown"

	ApprovalStatusPending     = "pending"
	ApprovalStatusApproved    = "approved"
	ApprovalStatusRejected    = "rejected"
	ApprovalStatusCanceled    = "canceled"
	ApprovalStatusSuperseded  = "superseded"
	ApprovalStatusDispatching = "dispatching"
	ApprovalStatusCompleted   = "completed"
	ApprovalStatusFailed      = "failed"
	ApprovalStatusUnknown     = "unknown"

	ApprovalDecisionApprove = "approve"
	ApprovalDecisionReject  = "reject"

	DispatchStateNone      = "none"
	DispatchStatePrepared  = "prepared"
	DispatchStateExecuting = "dispatching"
	DispatchStateRecorded  = "recorded"

	DelegationMaxLifetime = 15 * time.Minute
)

var (
	ErrInvalidInput           = errors.New("assistant input is invalid")
	ErrConversationNotFound   = errors.New("conversation not found")
	ErrRunNotFound            = errors.New("run not found")
	ErrRunActive              = errors.New("a run is already active for this conversation")
	ErrRunNotActive           = errors.New("run is not active")
	ErrRunNotResumable        = errors.New("run cannot be resumed")
	ErrDelegationInvalid      = errors.New("run delegation is invalid")
	ErrDelegationExpired      = errors.New("run delegation expired; explicit resume required")
	ErrAuthorityRevoked       = errors.New("run authority is no longer valid")
	ErrOperationConflict      = errors.New("operation ID was reused with different arguments")
	ErrOperationNotAllowed    = errors.New("operation is not allowed by this delegation")
	ErrAIUnavailable          = errors.New("workspace AI is unavailable")
	ErrActivationBlocked      = errors.New("workspace AI activation is blocked")
	ErrProviderModelChanged   = errors.New("workspace AI model changed; explicit resume required")
	ErrModeNotGranted         = errors.New("assistant action mode is not granted")
	ErrProviderOutcomeUnknown = errors.New("provider outcome is unknown")
	ErrToolCallNotFound       = errors.New("tool call not found")
	ErrApprovalNotFound       = errors.New("approval not found")
)

type InvalidError struct {
	Fields map[string]string
}

func (e *InvalidError) Error() string { return ErrInvalidInput.Error() }
func (e *InvalidError) Unwrap() error { return ErrInvalidInput }

// DispatchError describes a dispatch failure. Ambiguous marks outcomes that
// must remain unknown rather than being retried automatically.
type DispatchError struct {
	Code      string
	Ambiguous bool
	Err       error
}

func (e *DispatchError) Error() string {
	if e.Code != "" {
		return "assistant dispatch failed: " + e.Code
	}
	return "assistant dispatch failed"
}
func (e *DispatchError) Unwrap() error { return e.Err }

// Context is the browser-visible assistant availability for one workspace.
type Context struct {
	Available          bool               `json:"available"`
	CanUse             bool               `json:"canUse"`
	Provider           string             `json:"provider"`
	Model              string             `json:"model"`
	Mode               string             `json:"mode"`
	Status             workspaceai.Status `json:"status"`
	ActivationGateOpen bool               `json:"activationGateOpen"`
	Reason             string             `json:"reason,omitempty"`
}

type ConversationSummary struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Mode           string `json:"mode"`
	Model          string `json:"model"`
	ActiveRunID    string `json:"activeRunId,omitempty"`
	ActiveStatus   string `json:"activeStatus,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	LastActivityAt string `json:"lastActivityAt"`
}

type Message struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

type Run struct {
	ID                  string  `json:"id"`
	Status              string  `json:"status"`
	DispatchState       string  `json:"dispatchState"`
	ErrorCode           string  `json:"errorCode,omitempty"`
	OutcomeState        string  `json:"outcomeState"`
	BudgetState         string  `json:"budgetState"`
	ReservedBudgetCents int64   `json:"reservedBudgetCents"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
	FinishedAt          *string `json:"finishedAt,omitempty"`
}

type ToolCallView struct {
	CallID     string  `json:"callId"`
	ToolName   string  `json:"toolName"`
	Title      string  `json:"title"`
	Status     string  `json:"status"`
	Summary    string  `json:"summary"`
	ErrorCode  string  `json:"errorCode,omitempty"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
	FinishedAt *string `json:"finishedAt,omitempty"`
}

type ToolCallDetail struct {
	CallID     string          `json:"callId"`
	ToolName   string          `json:"toolName"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Summary    string          `json:"summary"`
	ErrorCode  string          `json:"errorCode,omitempty"`
	Arguments  json.RawMessage `json:"arguments"`
	Detail     json.RawMessage `json:"detail,omitempty"`
	CreatedAt  string          `json:"createdAt"`
	UpdatedAt  string          `json:"updatedAt"`
	FinishedAt *string         `json:"finishedAt,omitempty"`
}

type ToolCallResult struct {
	CallID    string          `json:"callId"`
	ToolName  string          `json:"toolName"`
	Status    string          `json:"status"`
	Summary   string          `json:"summary"`
	ErrorCode string          `json:"errorCode,omitempty"`
	Output    json.RawMessage `json:"output,omitempty"`
}

type Approval struct {
	ID                  string          `json:"id"`
	Operation           string          `json:"operation"`
	ToolName            string          `json:"toolName"`
	Title               string          `json:"title"`
	Arguments           json.RawMessage `json:"arguments"`
	TargetType          string          `json:"targetType,omitempty"`
	TargetKey           int64           `json:"targetKey,omitempty"`
	TargetSummary       string          `json:"targetSummary"`
	Consequences        string          `json:"consequences"`
	PreconditionSummary string          `json:"preconditionSummary"`
	Status              string          `json:"status"`
	Decision            string          `json:"decision,omitempty"`
	Outcome             string          `json:"outcome,omitempty"`
	OutcomeState        string          `json:"outcomeState"`
	ErrorCode           string          `json:"errorCode,omitempty"`
	OperationID         string          `json:"operationId"`
	CreatedAt           string          `json:"createdAt"`
	UpdatedAt           string          `json:"updatedAt"`
	DecidedAt           *string         `json:"decidedAt,omitempty"`
	FinishedAt          *string         `json:"finishedAt,omitempty"`
}

type ConversationView struct {
	Conversation    ConversationSummary `json:"conversation"`
	Messages        []Message           `json:"messages"`
	ToolCalls       []ToolCallView      `json:"toolCalls"`
	Approvals       []Approval          `json:"approvals"`
	Run             *Run                `json:"run,omitempty"`
	LastEventID     int64               `json:"lastEventId"`
	StopDoesNotUndo bool                `json:"stopDoesNotUndo"`
}

type RunEvent struct {
	ID        int64           `json:"id"`
	RunID     string          `json:"runId,omitempty"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt string          `json:"createdAt"`
}

type SendInput struct {
	Content         string `json:"content"`
	ClientRequestID string `json:"clientRequestId,omitempty"`
}

type CreateConversationInput struct {
	Title string `json:"title,omitempty"`
}

type WorkerRunContext struct {
	WorkspaceID    int64              `json:"workspaceId"`
	ConversationID string             `json:"conversationId"`
	RunID          string             `json:"runId"`
	Model          string             `json:"model"`
	Messages       []Message          `json:"messages"`
	Mode           string             `json:"mode"`
	Policy         string             `json:"policy,omitempty"`
	Guidance       []string           `json:"guidance,omitempty"`
	Tools          []provider.ToolDef `json:"tools,omitempty"`
}

type DelegationRequest struct {
	Secret         string
	WorkspaceID    identity.WorkspaceID
	ConversationID int64
	RunID          int64
	Operation      string
}

type Delegation struct {
	ID             int64
	WorkspaceID    identity.WorkspaceID
	ConversationID int64
	RunID          int64
	UserID         identity.UserID
	SessionID      string
	Allowed        []string
	ExpiresAt      time.Time
	CreatedAt      time.Time
}

type OperationInput struct {
	OperationID string          `json:"operationId"`
	Operation   string          `json:"operation"`
	Arguments   json.RawMessage `json:"arguments"`
}

type AppliedOperation struct {
	Outcome string
	State   string
}

type OperationResult struct {
	OperationID string `json:"operationId"`
	State       string `json:"state"`
	Outcome     string `json:"outcome,omitempty"`
	Replayed    bool   `json:"replayed"`
}

func ConversationIDString(key int64) string { return id.EncodeKey(id.TypeAIConversation, key) }
func RunIDString(key int64) string          { return id.EncodeKey(id.TypeAIRun, key) }
func MessageIDString(key int64) string      { return id.EncodeKey(id.TypeAIMessage, key) }
func ApprovalIDString(key int64) string     { return id.EncodeKey(id.TypeAIApproval, key) }

func ParseConversationID(raw string) (int64, error) {
	key, err := id.DecodeKey(id.TypeAIConversation, raw)
	if err != nil {
		return 0, ErrConversationNotFound
	}
	return key, nil
}

func ParseRunID(raw string) (int64, error) {
	key, err := id.DecodeKey(id.TypeAIRun, raw)
	if err != nil {
		return 0, ErrRunNotFound
	}
	return key, nil
}

func ParseApprovalID(raw string) (int64, error) {
	key, err := id.DecodeKey(id.TypeAIApproval, raw)
	if err != nil {
		return 0, ErrApprovalNotFound
	}
	return key, nil
}

// ResolveConversation accepts either a short conversation ID or its numeric
// database key (used only by tests and internal callers that already hold it).
func ResolveConversation(raw string) (int64, error) { return ParseConversationID(raw) }
