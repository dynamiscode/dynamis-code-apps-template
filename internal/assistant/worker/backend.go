// Package worker contains the optional separately deployed assistant worker:
// Temporal workflow/activity execution and provider calls. Workflow history
// receives only opaque IDs and status codes, never prompts, completions,
// credentials, tokens, or sensitive tool arguments.
package worker

import (
	"context"
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

type RunRef struct {
	WorkspaceID    int64 `json:"workspaceId"`
	ConversationID int64 `json:"conversationId"`
	RunID          int64 `json:"runId"`
}

type ConversationContext struct {
	Provider      string
	Model         string
	Messages      []provider.Message
	Mode          string
	Policy        string
	Guidance      []string
	Tools         []provider.ToolDef
	References    []string
	ProviderState json.RawMessage
}

// ToolCallState is the safe, serializable result of beginning or executing one
// tool call. It never carries provider credentials or delegated secrets.
type ToolCallState struct {
	CallID    string          `json:"callId"`
	ToolName  string          `json:"toolName"`
	Status    string          `json:"status"`
	Summary   string          `json:"summary"`
	ErrorCode string          `json:"errorCode,omitempty"`
	Output    json.RawMessage `json:"output,omitempty"`
}

// ToolBackend is the optional tool extension implemented by HTTPBackend. It
// stays separate from Backend so simple test backends without tools still work.
type ToolBackend interface {
	BeginTool(ctx context.Context, ref RunRef, delegation string, call provider.ToolCall) (ToolCallState, error)
	ExecuteTool(ctx context.Context, ref RunRef, delegation, callID string) (ToolCallState, error)
}

type ProviderConfig struct {
	Provider         string
	Model            string
	ReasoningLevel   string
	APIKey           string
	BaseURL          string
	Endpoint         string
	Region           string
	Deployment       string
	AccessKeyID      string
	SecretAccessKey  string
	TraitsKnown      bool
	Tools            bool
	Vision           bool
	StructuredOutput bool
	MaxOutputTokens  int
	RequestKey       string
}

// UsageBackend is the optional budget-aware extension implemented by the
// HTTP backend. When present, each model request obtains its own held budget
// reservation before provider credentials are returned and reports the
// authoritative provider outcome afterwards.
// ThinkingBackend is the optional streaming-reasoning extension implemented by
// HTTPBackend. Failures are handled conservatively by the caller.
type ThinkingBackend interface {
	AppendThinking(ctx context.Context, ref RunRef, delegation, requestKey, text string) error
	CompleteThinking(ctx context.Context, ref RunRef, delegation, requestKey string) error
}

// ReasoningStateBackend persists encrypted provider-native continuation state.
type ReasoningStateBackend interface {
	SaveReasoningState(ctx context.Context, ref RunRef, delegation string, state json.RawMessage) error
}

type UsageBackend interface {
	ReserveModelRequest(ctx context.Context, ref RunRef, delegation, requestKey string, promptBytes int64) (ProviderConfig, error)
	SettleModelRequest(ctx context.Context, ref RunRef, delegation, requestKey, outcome string, usage provider.Usage, actualCents *int64, reason string) error
}

// Backend is the authenticated private-boundary client used by activities.
// Delegation secrets stay in activity memory and never enter workflow input or
// result.
type Backend interface {
	RunContext(ctx context.Context, ref RunRef, delegation string) (ConversationContext, error)
	ProviderConfig(ctx context.Context, ref RunRef, delegation string) (ProviderConfig, error)
	AppendText(ctx context.Context, ref RunRef, delegation, text string) error
	Complete(ctx context.Context, ref RunRef, delegation, text string) error
	Fail(ctx context.Context, ref RunRef, delegation, code string, ambiguous bool) error
	RecordOperation(ctx context.Context, ref RunRef, delegation, operationID, operation string, arguments json.RawMessage, outcome string, unknown bool) (bool, error)
}

type RemoteError struct {
	StatusCode int
	Code       string
}

func (e *RemoteError) Error() string {
	if e.Code != "" {
		return "assistant backend rejected the request: " + e.Code
	}
	return "assistant backend request failed"
}

func ErrorCode(err error) string {
	var remote *RemoteError
	if errors.As(err, &remote) && remote.Code != "" {
		return safeCode(remote.Code)
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "backend_unavailable"
}

func safeCode(value string) string {
	if len(value) > 64 {
		value = value[:64]
	}
	if value == "" {
		return "unknown"
	}
	for _, r := range value {
		if !(r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return "unknown"
		}
	}
	return value
}
