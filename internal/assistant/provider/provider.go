// Package provider defines the assistant model-provider boundary and the
// deterministic fake used by tests. Provider credentials travel only as part
// of a server-side request and must never appear in URLs, logs, errors, or
// workflow history.
package provider

import (
	"context"
	"encoding/json"
	"errors"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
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
}

type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

type Request struct {
	Model           string    `json:"model"`
	ReasoningLevel  string    `json:"reasoningLevel,omitempty"`
	Messages        []Message `json:"messages"`
	Tools           []ToolDef `json:"tools,omitempty"`
	MaxOutputTokens int       `json:"maxOutputTokens,omitempty"`
	Credential      string    `json:"-"`
}

type Event struct {
	Type     string    `json:"type"`
	Delta    string    `json:"delta,omitempty"`
	ToolCall *ToolCall `json:"toolCall,omitempty"`
}

type Result struct {
	StopReason string `json:"stopReason"`
	Usage      Usage  `json:"usage"`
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
	var value any
	if err := json.Unmarshal([]byte(arguments), &value); err != nil {
		return ErrInvalidToolArguments
	}
	var parsed any
	if err := json.Unmarshal(schema, &parsed); err != nil {
		return ErrInvalidToolArguments
	}
	if !validateSchema(parsed, value) {
		return ErrInvalidToolArguments
	}
	return nil
}

func validateSchema(schema any, value any) bool {
	object, ok := schema.(map[string]any)
	if !ok {
		return false
	}
	if kind, _ := object["type"].(string); kind != "" {
		switch kind {
		case "object":
			valueObject, ok := value.(map[string]any)
			if !ok {
				return false
			}
			properties, _ := object["properties"].(map[string]any)
			if required, ok := object["required"].([]any); ok {
				for _, name := range required {
					key, _ := name.(string)
					if _, present := valueObject[key]; !present {
						return false
					}
				}
			}
			if additional, ok := object["additionalProperties"].(bool); ok && !additional {
				for key := range valueObject {
					if _, allowed := properties[key]; !allowed {
						return false
					}
				}
			}
			for key, propertySchema := range properties {
				if propertyValue, present := valueObject[key]; present && !validateSchema(propertySchema, propertyValue) {
					return false
				}
			}
		case "string":
			if _, ok := value.(string); !ok {
				return false
			}
		case "number":
			if _, ok := value.(float64); !ok {
				return false
			}
		case "integer":
			number, ok := value.(float64)
			if !ok || number != float64(int64(number)) {
				return false
			}
		case "boolean":
			if _, ok := value.(bool); !ok {
				return false
			}
		case "array":
			if _, ok := value.([]any); !ok {
				return false
			}
		case "null":
			if value != nil {
				return false
			}
		}
	}
	return true
}
