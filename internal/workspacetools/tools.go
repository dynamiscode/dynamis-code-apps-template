// Package workspacetools defines the shared, capability-neutral descriptor for
// assistant tools. Each descriptor names a workspace-scoped Go use case that
// owns authorization, masking, and audit. Tools never run SQL, shell commands,
// or unrestricted network requests, and the assistant catalog is independent of
// the optional Agent/MCP profile.
package workspacetools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const RiskRead = "read"

var (
	ErrInvalidArguments = errors.New("tool arguments are invalid")
	ErrOutcomeUnknown   = errors.New("tool outcome is unknown")
	ErrNotFound         = errors.New("tool record not found")
)

// Result is the bounded output of one tool call plus a member-readable summary.
type Result struct {
	Output     any    `json:"-"`
	Summary    string `json:"-"`
	TargetType string `json:"-"`
	TargetKey  int64  `json:"-"`
}

// Tool describes one named workspace use case exposed to the assistant.
// Execute must only read authorized workspace data through an existing service.
type Tool struct {
	Name        string
	Title       string
	Description string
	Permission  identity.Permission
	Risk        string
	Schema      json.RawMessage
	Execute     func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, arguments json.RawMessage) (Result, error)
}

// ReadOnly reports whether a tool may be exposed as a read tool.
func (t Tool) ReadOnly() bool { return t.Risk == RiskRead }

// ValidateArguments checks complete JSON arguments against the tool schema.
// Partial or truncated JSON, wrong types, missing required fields, unknown
// fields, enum violations, and out-of-range values are rejected.
func ValidateArguments(tool Tool, arguments json.RawMessage) error {
	if len(tool.Schema) == 0 || len(arguments) == 0 {
		return ErrInvalidArguments
	}
	var value any
	if err := json.Unmarshal(arguments, &value); err != nil {
		return ErrInvalidArguments
	}
	var schema any
	if err := json.Unmarshal(tool.Schema, &schema); err != nil {
		return ErrInvalidArguments
	}
	if !validateSchema(schema, value) {
		return ErrInvalidArguments
	}
	return nil
}

func validateSchema(schema any, value any) bool {
	object, ok := schema.(map[string]any)
	if !ok {
		return false
	}
	if alternatives, ok := object["anyOf"].([]any); ok {
		matched := false
		for _, alternative := range alternatives {
			if validateSchema(alternative, value) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if kind, _ := object["type"].(string); kind != "" {
		if !matchesType(kind, value) {
			return false
		}
	}
	if enum, ok := object["enum"].([]any); ok {
		matched := false
		for _, candidate := range enum {
			if valuesEqual(candidate, value) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	switch typed := value.(type) {
	case map[string]any:
		properties, _ := object["properties"].(map[string]any)
		if required, ok := object["required"].([]any); ok {
			for _, name := range required {
				key, _ := name.(string)
				if _, present := typed[key]; !present {
					return false
				}
			}
		}
		if additional, ok := object["additionalProperties"].(bool); ok && !additional {
			for key := range typed {
				if _, allowed := properties[key]; !allowed {
					return false
				}
			}
		}
		for key, propertySchema := range properties {
			if propertyValue, present := typed[key]; present && !validateSchema(propertySchema, propertyValue) {
				return false
			}
		}
	case []any:
		if minimum, ok := numberKeyword(object["minItems"]); ok && float64(len(typed)) < minimum {
			return false
		}
		if maximum, ok := numberKeyword(object["maxItems"]); ok && float64(len(typed)) > maximum {
			return false
		}
		if items, ok := object["items"]; ok {
			for _, item := range typed {
				if !validateSchema(items, item) {
					return false
				}
			}
		}
	case string:
		length := runeCount(typed)
		if minLength, ok := numberKeyword(object["minLength"]); ok && float64(length) < minLength {
			return false
		}
		if maxLength, ok := numberKeyword(object["maxLength"]); ok && float64(length) > maxLength {
			return false
		}
		if pattern, ok := object["pattern"].(string); ok && pattern != "" {
			compiled, err := regexp.Compile(pattern)
			if err != nil || !compiled.MatchString(typed) {
				return false
			}
		}
	case float64:
		if minimum, ok := numberKeyword(object["minimum"]); ok && typed < minimum {
			return false
		}
		if maximum, ok := numberKeyword(object["maximum"]); ok && typed > maximum {
			return false
		}
	}
	return true
}

func matchesType(kind string, value any) bool {
	switch kind {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "number":
		_, ok := value.(float64)
		return ok
	case "integer":
		number, ok := value.(float64)
		return ok && number == float64(int64(number))
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "null":
		return value == nil
	}
	return false
}

func valuesEqual(left, right any) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftJSON) == string(rightJSON)
}

func numberKeyword(raw any) (float64, bool) {
	switch typed := raw.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case json.Number:
		value, err := typed.Float64()
		return value, err == nil
	case string:
		value, err := strconv.ParseFloat(typed, 64)
		return value, err == nil
	}
	return 0, false
}

func runeCount(value string) int { return utf8.RuneCountInString(value) }

// ObjectSchema builds a JSON schema object for a tool's complete arguments.
func ObjectSchema(properties map[string]any, required ...string) json.RawMessage {
	if properties == nil {
		properties = map[string]any{}
	}
	if required == nil {
		required = []string{}
	}
	encoded, err := json.Marshal(map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties":           properties,
		"required":             required,
	})
	if err != nil {
		panic(fmt.Sprintf("workspacetools: encode schema: %v", err))
	}
	return encoded
}
