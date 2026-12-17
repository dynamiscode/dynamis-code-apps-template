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

const (
	RiskRead  = "read"
	RiskWrite = "write"

	// ActionCatalogVersion pins server-defined classifications. A tool whose
	// classification does not match this version is treated as unclassified and
	// therefore requires explicit approval in every mode.
	ActionCatalogVersion = "2026-12-16"

	ActionClassOrdinary     = "ordinary"
	ActionClassHighRisk     = "high_risk"
	ActionClassUnclassified = "unclassified"

	ActionCategoryDestructive      = "destructive"
	ActionCategoryIrreversible     = "irreversible"
	ActionCategoryFinancial        = "financial"
	ActionCategoryExternalDelivery = "external_delivery"
	ActionCategoryCredentials      = "credentials"
	ActionCategoryAccessPolicy     = "access_policy"
	ActionCategorySecurityControls = "security_controls"
)

// ActionClassification is server-owned metadata about the risk of a tool. The
// model never supplies or overrides it, and unknown or stale metadata fails
// closed as unclassified.
type ActionClassification struct {
	Class    string `json:"class"`
	Category string `json:"category,omitempty"`
	Version  string `json:"version,omitempty"`
}

func OrdinaryAction() ActionClassification {
	return ActionClassification{Class: ActionClassOrdinary, Version: ActionCatalogVersion}
}

func HighRiskAction(category string) ActionClassification {
	return ActionClassification{Class: ActionClassHighRisk, Category: category, Version: ActionCatalogVersion}
}

func validHighRiskCategory(category string) bool {
	switch category {
	case ActionCategoryDestructive, ActionCategoryIrreversible, ActionCategoryFinancial,
		ActionCategoryExternalDelivery, ActionCategoryCredentials, ActionCategoryAccessPolicy,
		ActionCategorySecurityControls:
		return true
	default:
		return false
	}
}

var (
	ErrInvalidArguments   = errors.New("tool arguments are invalid")
	ErrOutcomeUnknown     = errors.New("tool outcome is unknown")
	ErrNotFound           = errors.New("tool record not found")
	ErrPreconditionFailed = errors.New("record precondition no longer matches")
)

// Result is the bounded output of one tool call plus a member-readable summary.
type Result struct {
	Output     any    `json:"-"`
	Summary    string `json:"-"`
	TargetType string `json:"-"`
	TargetKey  int64  `json:"-"`
}

// Proposal describes the exact effect and current record preconditions for one
// proposed write. The server computes and renders it; the model cannot change
// the approval binding.
type Proposal struct {
	TargetType          string
	TargetKey           int64
	TargetSummary       string
	Consequences        string
	PreconditionHash    string
	PreconditionSummary string
	// Arguments carries the exact canonical arguments for this proposal when
	// the server normalizes record preconditions such as expectedVersion.
	Arguments json.RawMessage
}

// Tool describes one named workspace use case exposed to the assistant.
// Execute must call an existing authorized workspace service, never SQL, shell,
// or unrestricted network access.
type Tool struct {
	Name        string
	Title       string
	Description string
	Permission  identity.Permission
	// Permissions lists every permission the underlying use case requires.
	// Permission is the first entry, kept for existing single-permission
	// callers; authorization checks must use RequiredPermissions.
	Permissions    []identity.Permission
	Risk           string
	Classification ActionClassification
	Schema         json.RawMessage
	// AuditAction names the durable product audit action recorded when the use
	// case runs. Exception catalog entries require non-empty audit metadata.
	AuditAction string
	// Recovery states the recovery limit for a write. Exception catalog entries
	// require non-empty recovery metadata.
	Recovery string
	// ExceptionCandidate marks an ADR 0030 candidate action. Activation is still
	// server-owned and disabled until separately accepted.
	ExceptionCandidate bool
	// NonDelegable marks an ADR 0030 control that an exception can never bypass.
	NonDelegable bool
	Execute      func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, arguments json.RawMessage) (Result, error)
	Propose      func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, arguments json.RawMessage) (Proposal, error)
}

// ReadOnly reports whether a tool may be executed as a read tool.
func (t Tool) ReadOnly() bool { return t.Risk == RiskRead }

// RequiredPermissions returns every permission a caller must hold for this
// tool, falling back to the legacy single Permission for tools that do not
// set Permissions.
func (t Tool) RequiredPermissions() []identity.Permission {
	if len(t.Permissions) > 0 {
		return append([]identity.Permission(nil), t.Permissions...)
	}
	return []identity.Permission{t.Permission}
}

// Classify returns the effective server classification. Missing, stale, or
// unexpected metadata fails closed as unclassified. Only an explicitly
// ordinary writable tool is eligible for automatic dispatch in Auto mode.
func (t Tool) Classify() ActionClassification {
	classification := t.Classification
	if classification.Version != ActionCatalogVersion {
		return ActionClassification{Class: ActionClassUnclassified}
	}
	switch classification.Class {
	case ActionClassOrdinary:
		if classification.Category != "" || !t.Writable() {
			return ActionClassification{Class: ActionClassUnclassified}
		}
		return classification
	case ActionClassHighRisk:
		if !validHighRiskCategory(classification.Category) {
			return ActionClassification{Class: ActionClassUnclassified}
		}
		return classification
	default:
		return ActionClassification{Class: ActionClassUnclassified}
	}
}

// Writable reports whether a tool is a supported write action that requires a
// server-side proposal and explicit human approval before execution.
func (t Tool) Writable() bool {
	return t.Risk == RiskWrite && t.Execute != nil && t.Propose != nil && t.Name != "" && len(t.Schema) > 0
}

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
