// Package provider defines the assistant model-provider boundary and the
// deterministic fake used by tests. Provider credentials travel only as part
// of a server-side request and must never appear in URLs, logs, errors, or
// workflow history.
package provider

import (
	"context"
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type ThinkingBlock struct {
	Text       string `json:"text,omitempty"`
	Signature  string `json:"signature,omitempty"`
	Redacted   string `json:"redacted,omitempty"`
	ProviderID string `json:"providerId,omitempty"`
	Encrypted  string `json:"encrypted,omitempty"`
}

type Message struct {
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	Name       string          `json:"name,omitempty"`
	ToolCalls  []ToolCall      `json:"toolCalls,omitempty"`
	Thinking   []ThinkingBlock `json:"thinking,omitempty"`
}

type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"inputSchema"`
}

// ToolCall carries complete, schema-validated arguments only. Partial
// streamed arguments are never represented as an executable ToolCall.
type ToolCall struct {
	CallID    string `json:"callId"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Signature string `json:"signature,omitempty"`
}

type Usage struct {
	InputTokens     int `json:"inputTokens"`
	OutputTokens    int `json:"outputTokens"`
	ReasoningTokens int `json:"reasoningTokens,omitempty"`
}

type Request struct {
	Provider        string    `json:"provider,omitempty"`
	Model           string    `json:"model"`
	ReasoningLevel  string    `json:"reasoningLevel,omitempty"`
	Messages        []Message `json:"messages"`
	Tools           []ToolDef `json:"tools,omitempty"`
	MaxOutputTokens int       `json:"maxOutputTokens,omitempty"`
	Credential      string    `json:"-"`
	BaseURL         string    `json:"-"`
	Endpoint        string    `json:"-"`
	Region          string    `json:"-"`
	Deployment      string    `json:"-"`
	AccessKeyID     string    `json:"-"`
	SecretAccessKey string    `json:"-"`
}

type Event struct {
	Type     string    `json:"type"`
	Delta    string    `json:"delta,omitempty"`
	ToolCall *ToolCall `json:"toolCall,omitempty"`
}

type Result struct {
	StopReason string          `json:"stopReason"`
	Usage      Usage           `json:"usage"`
	Thinking   []ThinkingBlock `json:"thinking,omitempty"`
}

type Provider interface {
	// Stream runs one foreground model request. Text deltas and complete tool
	// calls are delivered to emit. Returning an error reports an honest
	// provider/outage failure; callers must not assume an unknown provider
	// outcome was billed or safe to retry.
	Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error)
}

var (
	ErrInvalidToolArguments = errors.New("provider tool arguments failed schema validation")
	ErrInvalidRequest       = errors.New("provider request is invalid")
	ErrProviderRejected     = errors.New("provider rejected the request")
	ErrProviderUnavailable  = errors.New("provider is unavailable")
	ErrAmbiguousOutcome     = errors.New("provider outcome is unknown")
)

// ValidateToolArguments checks that complete, syntactically valid JSON matches
// the tool's declared object schema. It rejects partial/truncated arguments and
// unknown fields when the schema forbids them.
func ValidateToolArguments(toolName, arguments string, tools []ToolDef) error {
	var schema json.RawMessage
	for _, tool := range tools {
		if tool.Name == toolName {
			schema = tool.Schema
			break
		}
	}
	if len(schema) == 0 {
		return ErrInvalidToolArguments
	}
	if err := workspacetools.ValidateArguments(workspacetools.Tool{Schema: schema}, json.RawMessage(arguments)); err != nil {
		return ErrInvalidToolArguments
	}
	return nil
}
