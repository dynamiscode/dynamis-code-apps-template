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
	OperationProviderState      = "provider.state"
	OperationBudgetReserve      = "budget.reserve"
	OperationBudgetSettle       = "budget.settle"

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
	ApprovalDecisionAuto    = "auto"

	DispatchStateNone      = "none"
	DispatchStatePrepared  = "prepared"
	DispatchStateExecuting = "dispatching"
	DispatchStateRecorded  = "recorded"

	DeletionStateActive  = "active"
	DeletionStatePending = "deletion_pending"
	DeletionStateDeleted = "deleted"

	TombstoneStatePending = "pending"
	TombstoneStateDeleted = "deleted"

	DeletionReasonUser       = "user_requested"
	DeletionReasonInactivity = "inactivity_expiry"
	DeletionReasonMembership = "membership_removed"
	DeletionReasonWorkspace  = "workspace_deleted"
	DeletionReasonRestore    = "restore_replay"

	RecoveryReasonRestore = "restore_replay_required"

	DelegationMaxLifetime = 15 * time.Minute

	// ConversationInactivityRetention is the fixed conversation retention
	// window; it is not owner-configurable. Pending approval alone never
	// updates last_activity_at.
	ConversationInactivityRetention = 90 * 24 * time.Hour
)

var (
	ErrInvalidInput             = errors.New("assistant input is invalid")
	ErrConversationNotFound     = errors.New("conversation not found")
	ErrRunNotFound              = errors.New("run not found")
	ErrRunActive                = errors.New("a run is already active for this conversation")
	ErrRunNotActive             = errors.New("run is not active")
	ErrRunNotResumable          = errors.New("run cannot be resumed")
	ErrDelegationInvalid        = errors.New("run delegation is invalid")
	ErrDelegationExpired        = errors.New("run delegation expired; explicit resume required")
	ErrAuthorityRevoked         = errors.New("run authority is no longer valid")
	ErrOperationConflict        = errors.New("operation ID was reused with different arguments")
	ErrOperationNotAllowed      = errors.New("operation is not allowed by this delegation")
	ErrAIUnavailable            = errors.New("workspace AI is unavailable")
	ErrActivationBlocked        = errors.New("workspace AI activation is blocked")
	ErrProviderModelChanged     = errors.New("workspace AI model changed; explicit resume required")
	ErrProviderStateUnavailable = errors.New("provider continuation state is unavailable")
	ErrModeNotGranted           = errors.New("assistant action mode is not granted")
	ErrProviderOutcomeUnknown   = errors.New("provider outcome is unknown")
	ErrAccessNotGranted         = errors.New("workspace AI access is not granted")
	ErrModelSelectionRequired   = errors.New("explicit approved model selection is required")
	ErrModelUnavailable         = errors.New("the selected model is not approved or is unavailable")
	ErrApprovalNotPending       = errors.New("the approval is no longer pending")
	ErrRunModelLocked           = errors.New("the conversation model cannot change while a run is active")
	ErrModeLocked               = errors.New("the conversation mode cannot change while a run is active")
	ErrModeConfirmationRequired = errors.New("explicit confirmation is required to activate Unrestricted mode")
	ErrToolCallNotFound         = errors.New("tool call not found")
	ErrReferenceUnavailable     = errors.New("a referenced record or list is not available")
	ErrApprovalNotFound         = errors.New("approval not found")
	ErrRecoveryRequired         = errors.New("assistant restore deletion replay is required")
	ErrRecoveryToken            = errors.New("assistant restore replay token is invalid")
	ErrTombstoneConflict        = errors.New("conversation tombstone conflicts with an existing deletion identity")
)

const (
	ReferenceKindRecord = "record"
	ReferenceKindList   = "list"

	ReferenceTypeClient       = "client"
	ReferenceTypeEngagement   = "engagement"
	ReferenceTypeFile         = "file"
	ReferenceTypeClients      = "clients"
	ReferenceTypeEngagements  = "engagements"
	ReferenceTypeFiles        = "files"
	ReferenceTypeTransactions = "transactions"
)

// ReferenceInput is the compact browser-supplied reference descriptor stored
// with a message. It carries only a kind, type, and short ID or list query;
// labels and data are always resolved again against current authorization.
type ReferenceInput struct {
	Kind  string `json:"kind"`
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Query string `json:"query,omitempty"`
}

// ReferenceView is the safe browser-visible reference state. It never carries
// IDs, queries, or hidden data when the target is unavailable.
type ReferenceView struct {
	Kind      string `json:"kind"`
	Type      string `json:"type"`
	Available bool   `json:"available"`
	Label     string `json:"label,omitempty"`
	Summary   string `json:"summary,omitempty"`
}

// ResolvedReference is the backend resolution result for one reference.
// Context is untrusted workspace data for the model and is never returned to
// the browser.
type ResolvedReference struct {
	Kind      string
	Type      string
	Available bool
	Label     string
	Summary   string
	Query     string
	Context   json.RawMessage
}

// ReferenceResolveResponse is the response of the reference resolution
// operation.
type ReferenceResolveResponse struct {
	References []ReferenceView `json:"references"`
}

// WorkerReference is the resolved reference context exposed to the worker
// run context. Unavailable references carry no query, label, or data.
type WorkerReference struct {
	Kind      string          `json:"kind"`
	Type      string          `json:"type"`
	Available bool            `json:"available"`
	Label     string          `json:"label,omitempty"`
	Summary   string          `json:"summary,omitempty"`
	Query     string          `json:"query,omitempty"`
	Context   json.RawMessage `json:"context,omitempty"`
}

const (
	ModelStateAvailable   = "available"
	ModelStateUnavailable = "unavailable"
	PreferenceStateUnset  = "unset"
	PreferenceStateOK     = "ok"
	PreferenceStateNeeded = "selection_required"

	ApprovalStatePending  = "pending"
	ApprovalStateApproved = "approved"
	ApprovalStateRejected = "rejected"
	ApprovalStateCanceled = "canceled"

	PolicyReasonAccessRevoked        = "access_revoked"
	PolicyReasonAIDisabled           = "ai_disabled"
	PolicyReasonModelChanged         = "model_changed"
	PolicyReasonAutoRevoked          = "auto_revoked"
	PolicyReasonUnrestrictedRevoked  = "unrestricted_revoked"
	PolicyReasonUnrestrictedSwitched = "unrestricted_switched"
	PolicyReasonPrivacyReview        = "provider_privacy_review_required"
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
	Available           bool                      `json:"available"`
	CanUse              bool                      `json:"canUse"`
	Provider            string                    `json:"provider"`
	Model               string                    `json:"model"`
	ReasoningLevel      string                    `json:"reasoningLevel"`
	ModelState          string                    `json:"modelState"`
	Models              []workspaceai.ModelOption `json:"models"`
	Mode                string                    `json:"mode"`
	AutoAllowed         bool                      `json:"autoAllowed"`
	AutoReason          string                    `json:"autoReason,omitempty"`
	UnrestrictedAllowed bool                      `json:"unrestrictedAllowed"`
	UnrestrictedReason  string                    `json:"unrestrictedReason,omitempty"`
	Status              workspaceai.Status        `json:"status"`
	ActivationGateOpen  bool                      `json:"activationGateOpen"`
	Reason              string                    `json:"reason,omitempty"`
	Budget              *workspaceai.BudgetUsage  `json:"budget,omitempty"`
	ExceptionScope      []ExceptionScopeEntry     `json:"exceptionScope,omitempty"`
}

// ExceptionScopeEntry is one security-approved, workspace-enabled,
// member-granted action that may skip confirmation in Unrestricted mode.
type ExceptionScopeEntry struct {
	Action       string `json:"action"`
	Title        string `json:"title"`
	RiskClass    string `json:"riskClass"`
	RiskCategory string `json:"riskCategory,omitempty"`
}

type ConversationSummary struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Mode           string `json:"mode"`
	ModeReason     string `json:"modeReason,omitempty"`
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
	ModelState     string `json:"modelState"`
	ActiveRunID    string `json:"activeRunId,omitempty"`
	ActiveStatus   string `json:"activeStatus,omitempty"`
	RunStatus      string `json:"runStatus,omitempty"`
	DeletionState  string `json:"deletionState"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	LastActivityAt string `json:"lastActivityAt"`
}

type ListConversationsInput struct {
	Search string `json:"search,omitempty"`
	Page   int    `json:"page,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type ConversationList struct {
	Conversations []ConversationSummary `json:"conversations"`
	Total         int                   `json:"total"`
	Page          int                   `json:"page"`
	Limit         int                   `json:"limit"`
}

type RenameConversationInput struct {
	Title string `json:"title"`
}

type ConversationDeletion struct {
	ID                     string `json:"id"`
	DeletionState          string `json:"deletionState"`
	ActiveRunID            string `json:"activeRunId,omitempty"`
	ReconciliationRequired bool   `json:"reconciliationRequired"`
}

// Tombstone is the durable workspace+conversation deletion identity kept
// after content removal and replayed before data is served after a restore.
type Tombstone struct {
	WorkspaceID    identity.WorkspaceID `json:"workspaceId"`
	ConversationID int64                `json:"conversationId"`
	DeletionID     string               `json:"deletionId"`
	Reason         string               `json:"reason"`
	State          string               `json:"state"`
	RequestedAt    string               `json:"requestedAt"`
	CompletedAt    *string              `json:"completedAt,omitempty"`
}

// TombstoneExport is the portable deletion journal format used by the
// restore-time replay command. It contains no conversation content.
type TombstoneExport struct {
	FormatVersion string      `json:"formatVersion"`
	ExportedAt    string      `json:"exportedAt"`
	Tombstones    []Tombstone `json:"tombstones"`
}

// RecoveryState reports whether restore replay is proven and whether any
// deletion is still pending reconciliation.
type RecoveryState struct {
	RestoreReplayRequired bool    `json:"restoreReplayRequired"`
	ReplayProven          bool    `json:"replayProven"`
	Unresolved            bool    `json:"unresolved"`
	PendingDeletions      int     `json:"pendingDeletions"`
	Tombstones            int     `json:"tombstones"`
	LastReplayedAt        *string `json:"lastReplayedAt,omitempty"`
}

// ReplayResult summarizes one tombstone replay pass.
type ReplayResult struct {
	Applied      int  `json:"applied"`
	Deleted      int  `json:"deleted"`
	Pending      int  `json:"pending"`
	ReplayProven bool `json:"replayProven"`
}

// RetentionResult summarizes one expiry and deletion reconciliation pass.
type RetentionResult struct {
	Expired    int `json:"expired"`
	Reconciled int `json:"reconciled"`
	Deleted    int `json:"deleted"`
	Pending    int `json:"pending"`
}

type Message struct {
	ID         string          `json:"id"`
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	Status     string          `json:"status"`
	CreatedAt  string          `json:"createdAt"`
	References []ReferenceView `json:"references,omitempty"`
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
	ID                      string          `json:"id"`
	Operation               string          `json:"operation"`
	ToolName                string          `json:"toolName"`
	Title                   string          `json:"title"`
	Mode                    string          `json:"mode"`
	RiskClass               string          `json:"riskClass"`
	RiskCategory            string          `json:"riskCategory,omitempty"`
	ExceptionUsed           bool            `json:"exceptionUsed,omitempty"`
	ExceptionCatalogVersion string          `json:"exceptionCatalogVersion,omitempty"`
	Arguments               json.RawMessage `json:"arguments"`
	TargetType              string          `json:"targetType,omitempty"`
	TargetKey               int64           `json:"targetKey,omitempty"`
	TargetSummary           string          `json:"targetSummary"`
	Consequences            string          `json:"consequences"`
	PreconditionSummary     string          `json:"preconditionSummary"`
	Status                  string          `json:"status"`
	Decision                string          `json:"decision,omitempty"`
	Outcome                 string          `json:"outcome,omitempty"`
	OutcomeState            string          `json:"outcomeState"`
	ErrorCode               string          `json:"errorCode,omitempty"`
	OperationID             string          `json:"operationId"`
	CreatedAt               string          `json:"createdAt"`
	UpdatedAt               string          `json:"updatedAt"`
	DecidedAt               *string         `json:"decidedAt,omitempty"`
	FinishedAt              *string         `json:"finishedAt,omitempty"`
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
	Content         string           `json:"content"`
	ClientRequestID string           `json:"clientRequestId,omitempty"`
	Model           string           `json:"model,omitempty"`
	ReasoningLevel  string           `json:"reasoningLevel,omitempty"`
	Mode            string           `json:"mode,omitempty"`
	References      []ReferenceInput `json:"references,omitempty"`
}

type CreateConversationInput struct {
	Title          string `json:"title,omitempty"`
	Model          string `json:"model,omitempty"`
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
	Mode           string `json:"mode,omitempty"`
}

type ConversationModeInput struct {
	Mode      string `json:"mode"`
	Confirmed bool   `json:"confirmed,omitempty"`
}

type ConversationSelectionInput struct {
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

// Preferences is a member's own default model and reasoning selection for one
// workspace. It never includes models the member is not authorized to use.
type Preferences struct {
	WorkspaceID           int64                     `json:"workspaceId"`
	AccessGranted         bool                      `json:"accessGranted"`
	AccessSource          string                    `json:"accessSource"`
	CanUse                bool                      `json:"canUse"`
	Reason                string                    `json:"reason,omitempty"`
	Models                []workspaceai.ModelOption `json:"models"`
	DefaultModel          string                    `json:"defaultModel"`
	DefaultReasoningLevel string                    `json:"defaultReasoningLevel"`
	Model                 string                    `json:"model"`
	ReasoningLevel        string                    `json:"reasoningLevel"`
	SelectionState        string                    `json:"selectionState"`
}

type PreferencesInput struct {
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoningLevel"`
}

// ActionApproval is the policy-level pending action record used by access and
// model revocation reconciliation. Rich user-facing approval cards are Approval.
type ActionApproval struct {
	ID             int64   `json:"id"`
	ConversationID string  `json:"conversationId"`
	RunID          string  `json:"runId"`
	Operation      string  `json:"operation"`
	State          string  `json:"state"`
	CancelReason   string  `json:"cancelReason,omitempty"`
	CreatedAt      string  `json:"createdAt"`
	DecidedAt      *string `json:"decidedAt,omitempty"`
}

type WorkerRunContext struct {
	WorkspaceID    int64              `json:"workspaceId"`
	ConversationID string             `json:"conversationId"`
	RunID          string             `json:"runId"`
	Provider       string             `json:"provider,omitempty"`
	Model          string             `json:"model"`
	ReasoningLevel string             `json:"reasoningLevel"`
	Messages       []Message          `json:"messages"`
	Mode           string             `json:"mode"`
	Policy         string             `json:"policy,omitempty"`
	Guidance       []string           `json:"guidance,omitempty"`
	Tools          []provider.ToolDef `json:"tools,omitempty"`
	References     []WorkerReference  `json:"references,omitempty"`
	ProviderState  json.RawMessage    `json:"providerState,omitempty"`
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
