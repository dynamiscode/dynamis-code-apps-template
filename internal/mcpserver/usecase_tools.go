package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registryCompatTools are the legacy MCP tool IDs now owned by registry
// descriptors. They keep the legacy workspaceId argument envelope and the
// client-host confirmation behavior while executing through the kernel.
var registryCompatTools = map[string]bool{
	"clients_timeline_list":         true,
	"clients_timeline_add":          true,
	"clients_list":                  true,
	"clients_get":                   true,
	"clients_create":                true,
	"clients_update":                true,
	"clients_archive":               true,
	"clients_unarchive":             true,
	"clients_delete":                true,
	"clients_values_list":           true,
	"clients_value_set":             true,
	"clients_value_clear":           true,
	"client_fields_list":            true,
	"client_fields_define":          true,
	"client_fields_archive":         true,
	"client_fields_restore":         true,
	"client_fields_delete":          true,
	"client_field_options_list":     true,
	"client_field_options_add":      true,
	"client_field_options_delete":   true,
	"transactions_list":             true,
	"transactions_totals":           true,
	"transactions_methods":          true,
	"transactions_method_list":      true,
	"transactions_method_create":    true,
	"transactions_method_update":    true,
	"transactions_create":           true,
	"transactions_categories":       true,
	"transactions_category_create":  true,
	"transactions_category_rename":  true,
	"transactions_category_archive": true,
	"transactions_void":             true,
	"managed_connection_review":     true,
	"managed_limits_revision":       true,
	"management_presets_save":       true,
	"management_presets_delete":     true,
	"managed_connection_apply":      true,
	"managed_connection_remove":     true,
	"managed_grants_get":            true,
	"managed_grants_update":         true,
	"management_grants_get":         true,
	"management_grants_resolve":     true,
	"managed_limits_get":            true,
	"managed_limits_update":         true,
	"management_limits_get":         true,
	"management_presets_list":       true,
	"management_preset_preview":     true,
	"management_preset_apply":       true,
	"workspace_deletion_preview":    true,
	"workspace_deletion_schedule":   true,
	"workspace_deletion_cancel":     true,
	"workspace_delete":              true,
	"recoverable_workspaces_list":   true,
	"workspace_restore":             true,
}

var registryApprovalTools = map[string]bool{
	"clients_delete":              true,
	"client_fields_delete":        true,
	"client_field_options_delete": true,
	"transactions_void":           true,
	"management_presets_save":     true,
	"management_presets_delete":   true,
	"managed_connection_apply":    true,
	"managed_connection_remove":   true,
	"managed_grants_update":       true,
	"management_grants_resolve":   true,
	"managed_limits_update":       true,
	"management_preset_apply":     true,
	"workspace_deletion_schedule": true,
	"workspace_delete":            true,
	"workspace_restore":           true,
}

// legacyAnnotations preserves the exact legacy annotation classes for migrated
// tools: reads are read-only/idempotent, writes are non-destructive unless
// noted, deletes and preset saves are destructive, and nothing is open-world.
var legacyAnnotations = map[string]mcp.ToolAnnotations{
	"clients_timeline_list":         {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_list":                  {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_get":                   {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_values_list":           {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_fields_list":            {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_field_options_list":     {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_list":             {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_totals":           {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_methods":          {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_method_list":      {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_categories":       {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"managed_connection_review":     {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"managed_limits_revision":       {ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_timeline_add":          {DestructiveHint: &falseValue, OpenWorldHint: &falseValue},
	"transactions_method_create":    {DestructiveHint: &falseValue, OpenWorldHint: &falseValue},
	"transactions_create":           {DestructiveHint: &falseValue, OpenWorldHint: &falseValue},
	"transactions_category_create":  {DestructiveHint: &falseValue, OpenWorldHint: &falseValue},
	"transactions_category_rename":  {DestructiveHint: &falseValue, OpenWorldHint: &falseValue},
	"transactions_category_archive": {OpenWorldHint: &falseValue},
	"transactions_void":             {DestructiveHint: &trueValue, OpenWorldHint: &falseValue},
	"clients_create":                {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_update":                {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_archive":               {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_unarchive":             {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_value_set":             {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_value_clear":           {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_fields_define":          {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_fields_archive":         {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_fields_restore":         {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_field_options_add":      {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"transactions_method_update":    {DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"clients_delete":                {DestructiveHint: &trueValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_fields_delete":          {DestructiveHint: &trueValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"client_field_options_delete":   {DestructiveHint: &trueValue, IdempotentHint: true, OpenWorldHint: &falseValue},
	"management_presets_save":       {DestructiveHint: &trueValue, OpenWorldHint: &falseValue},
	"management_presets_delete":     {DestructiveHint: &trueValue, OpenWorldHint: &falseValue},
}

func (h *handler) useCaseTool(descriptor *usecases.Descriptor, tool *mcp.Tool, next mcp.ToolHandler) mcp.ToolHandler {
	if legacy, ok := legacyAnnotations[tool.Name]; ok && tool.Annotations != nil {
		title := tool.Annotations.Title
		tool.Annotations = &mcp.ToolAnnotations{
			Title: title, ReadOnlyHint: legacy.ReadOnlyHint,
			DestructiveHint: legacy.DestructiveHint, IdempotentHint: legacy.IdempotentHint,
			OpenWorldHint: legacy.OpenWorldHint,
		}
	}
	validator := toolValidator(descriptor.InputSchema())
	return func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		record := recordFor(ctx)
		record.handled, record.toolName, record.annotations = true, tool.Name, tool.Annotations
		if request == nil || request.Params == nil {
			record.err = invalidParameters()
			return toolResultError(record.err), nil
		}
		actor := principal(request)
		args, err := prepareUseCaseArguments(tool.Name, request.Params.Arguments, actor)
		if err != nil {
			record.err = err
			return toolResultError(err), nil
		}
		if validator != nil {
			var value any
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			if json.Unmarshal(args, &value) != nil || validator.Validate(value) != nil {
				record.err = invalidParameters()
				return toolResultError(record.err), nil
			}
		}
		record.workspaceID = actor.WorkspaceID

		pending, err := h.useCaseApproval(ctx, request, descriptor, actor, args)
		if err != nil {
			record.err = err
			return toolResultError(err), nil
		}
		if pending != nil {
			record.prompted = true
			return pending, nil
		}
		if registryApprovalTools[tool.Name] {
			args, err = useCaseApprovedArguments(tool.Name, args, request)
			if err != nil {
				record.err = err
				return toolResultError(err), nil
			}
		}
		request.Params.Arguments = args
		result, err := next(ctx, request)
		if tool.Name != "transactions_create" || err == nil {
			setRecordTarget(record, tool.Name, args, result)
		}
		if concealed, ok := h.concealedWrite(ctx, tool.Name, actor, result, err); ok {
			record.err = nil
			return concealed, nil
		}
		if err != nil {
			mapped, public := useCaseToolError(tool.Name, err)
			record.err = public
			if registryCompatTools[tool.Name] {
				return toolResultError(mapped), nil
			}
			return toolResultError(err), nil
		}
		if result != nil && result.GetError() != nil {
			mapped, public := useCaseToolError(tool.Name, result.GetError())
			record.err = public
			if registryCompatTools[tool.Name] {
				return toolResultError(mapped), nil
			}
		}
		return result, nil
	}
}

// concealedWrite preserves the legacy write-only concealment: a caller with
// write permission but no read permission on the target family sees
// {"processed":true} instead of the record or a not-found error. Void errors
// stay visible because their kind-mismatch refusal is part of the contract.
func (h *handler) concealedWrite(ctx context.Context, tool string, actor identity.Principal, result *mcp.CallToolResult, runErr error) (*mcp.CallToolResult, bool) {
	permission, concealError := concealedWritePermission(tool)
	if permission == "" || h.identity == nil {
		return nil, false
	}
	failed := runErr != nil || (result != nil && result.GetError() != nil)
	if failed && !concealError {
		return nil, false
	}
	if tool == "client_fields_delete" || tool == "client_field_options_delete" {
		if _, err := h.identity.PlanResourceAccess(ctx, actor, actor.WorkspaceID, "clients:update"); err != nil {
			return nil, false
		}
	}
	plan, err := h.identity.PlanResourceAccess(ctx, actor, actor.WorkspaceID, permission)
	if err == nil && plan.Allows(identity.ResourceAttributes{}) {
		return nil, false
	}
	if !failed && err == nil {
		// A conditional plan that does not allow empty attributes still
		// allows the caller's own records; the service already enforced
		// it, so a successful result is visible — except deletes, whose
		// legacy form conceals the outcome whenever the pre-read fails.
		switch tool {
		case "clients_delete", "client_fields_delete", "client_field_options_delete":
		default:
			return nil, false
		}
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: `{"processed":true}`}},
		StructuredContent: map[string]any{"processed": true},
	}, true
}

var totalsCursorPattern = regexp.MustCompile(`^([A-Z]{3}:[012]:[a-z0-9_-]{0,64})?$`)

// setRecordTarget derives the audit target the legacy handlers recorded from
// the tool arguments or the result ID, so mcp.tool.called audit rows keep
// their target_type/target_key attribution after migration.
func setRecordTarget(record *callRecord, tool string, args json.RawMessage, result *mcp.CallToolResult) {
	var targetType string
	switch {
	case tool == "client_field_options_add" || tool == "client_field_options_delete":
		targetType = "client_field_option"
	case strings.HasPrefix(tool, "client_field"):
		targetType = "client_field"
	case strings.HasPrefix(tool, "clients_"):
		targetType = "client"
	case tool == "transactions_void" || tool == "transactions_create":
		targetType = "transactions_entry"
	case strings.HasPrefix(tool, "transactions_category"):
		targetType = "transactions_category"
	default:
		return
	}
	idString := func(source map[string]any, fields ...string) string {
		for _, field := range fields {
			if value, ok := source[field].(string); ok && value != "" {
				return value
			}
		}
		return ""
	}
	var argMap map[string]any
	_ = json.Unmarshal(args, &argMap)
	var candidate string
	switch tool {
	case "client_field_options_delete":
		candidate = idString(argMap, "optionId")
	case "transactions_create":
		if result == nil || result.IsError {
			return
		}
	default:
		candidate = idString(argMap, "clientId", "entryId", "categoryId", "fieldId", "id")
	}
	if tool != "client_field_options_delete" && candidate == "" && result != nil && result.StructuredContent != nil {
		raw, _ := json.Marshal(result.StructuredContent)
		var outMap map[string]any
		if json.Unmarshal(raw, &outMap) == nil {
			if tool == "transactions_create" {
				candidate = idString(outMap, "id")
			} else {
				candidate = idString(outMap, "id", "clientId", "fieldId", "entryId", "categoryId", "optionId")
			}
		}
	}
	if candidate == "" {
		return
	}
	var key int64
	switch targetType {
	case "client":
		key = int64(clients.ParseClientIDOrZero(candidate))
	case "client_field":
		key = int64(clients.ParseFieldIDOrZero(candidate))
	case "client_field_option":
		// Option deletes target the option; adds target the field in legacy audit.
		if tool == "client_field_options_delete" {
			key = int64(clients.ParseOptionIDOrZero(candidate))
		} else {
			key = int64(clients.ParseFieldIDOrZero(candidate))
		}
	case "transactions_entry":
		if parsed, err := transactions.ParseEntryID(candidate); err == nil {
			key = int64(parsed)
		}
	case "transactions_category":
		if parsed, err := transactions.ParseCategoryID(candidate); err == nil {
			key = int64(parsed)
		}
	}
	if key != 0 {
		record.targetType, record.targetKey = targetType, key
	}
}

// clientsMissingSentinel is the legacy per-tool missing-record sentinel a
// foreign-workspace envelope masks as.
func clientsMissingSentinel(tool string) error {
	switch tool {
	case "clients_list", "clients_create", "client_fields_list", "client_fields_define":
		return errWorkspaceNotFound
	case "clients_value_set", "clients_value_clear",
		"client_fields_archive", "client_fields_restore", "client_fields_delete",
		"client_field_options_list", "client_field_options_add", "client_field_options_delete":
		return clients.ErrFieldNotFound
	default:
		return clients.ErrNotFound
	}
}

func concealedWritePermission(tool string) (identity.Permission, bool) {
	switch tool {
	// Creates have no target record: success is concealed from write-only
	// callers, but errors (e.g. feature restriction) stay visible denials.
	case "clients_create":
		return "clients:read", false
	case "client_fields_define":
		return "client_fields:read", false
	case "clients_update", "clients_archive", "clients_unarchive", "clients_delete",
		"clients_value_set", "clients_value_clear", "clients_timeline_add":
		return "clients:read", true
	case "client_fields_archive", "client_fields_restore", "client_fields_delete",
		"client_field_options_add", "client_field_options_delete":
		return "client_fields:read", true
	case "transactions_category_create", "transactions_category_rename", "transactions_category_archive":
		return "expense_categories:read", true
	case "transactions_method_create", "transactions_method_update":
		return "payment_methods:read", true
	case "transactions_create":
		return "transactions:read", true
	case "transactions_void":
		return "transactions:read", false
	}
	return "", false
}

func toolResultError(err error) *mcp.CallToolResult {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result
}

func toolValidator(raw json.RawMessage) *jsonschema.Resolved {
	if len(raw) == 0 {
		return nil
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil
	}
	return resolved
}

// prepareUseCaseArguments preserves the legacy workspaceId envelope for the
// migrated tools. Descriptor schemas do not carry workspaceId because the
// kernel derives workspace scope from the authenticated principal.
func prepareUseCaseArguments(tool string, raw json.RawMessage, actor identity.Principal) (json.RawMessage, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return raw, nil
	}
	if tool == "workspace_restore" || !registryCompatTools[tool] {
		return json.Marshal(object)
	}
	workspaceRaw, present := object["workspaceId"]
	if !present {
		translateLegacyArguments(tool, object)
		if !validateLegacyPageBounds(tool, object) {
			return nil, invalidParameters()
		}
		return json.Marshal(object)
	}
	var supplied string
	if json.Unmarshal(workspaceRaw, &supplied) != nil {
		return nil, invalidParameters()
	}
	workspace := identity.ParseWorkspaceIDOrZero(supplied)
	if workspace == 0 || actor.WorkspaceID == 0 || workspace != actor.WorkspaceID {
		if strings.HasPrefix(tool, "workspace_") || tool == "recoverable_workspaces_list" {
			return nil, lifecycleToolError(identity.ErrNotFound)
		}
		// Legacy client/transaction refusals mask a foreign workspace as
		// not-found (clientRefusal with the per-tool missing sentinel), so
		// a caller cannot distinguish it from a missing record.
		if strings.HasPrefix(tool, "clients_") || strings.HasPrefix(tool, "client_") {
			return nil, publicClientError(clientsMissingSentinel(tool))
		}
		if strings.HasPrefix(tool, "transactions_") {
			return nil, publicClientError(errWorkspaceNotFound)
		}
		return nil, managementToolError(identity.ErrForbidden)
	}
	delete(object, "workspaceId")
	translateLegacyArguments(tool, object)
	if !validateLegacyPageBounds(tool, object) {
		return nil, invalidParameters()
	}
	return json.Marshal(object)
}

// validateLegacyPageBounds keeps the legacy pageLimit/pageNumber bounds the
// descriptor schemas do not carry: explicit limit must be 1..100 and page
// 1..1000000. Omitted values pass and get handler defaults.
func validateLegacyPageBounds(tool string, object map[string]json.RawMessage) bool {
	bounded := func(field string, min, max float64) bool {
		raw, ok := object[field]
		if !ok {
			return true
		}
		var value float64
		if json.Unmarshal(raw, &value) != nil || value < min || value > max {
			return false
		}
		return true
	}
	switch tool {
	case "clients_list", "clients_timeline_list", "transactions_totals":
		if !bounded("limit", 1, 100) {
			return false
		}
	}
	if tool == "transactions_methods" || tool == "transactions_method_list" {
		if raw, ok := object["cursor"]; ok {
			var cursor string
			if json.Unmarshal(raw, &cursor) != nil || len(cursor) > 64 {
				return false
			}
		}
	}
	if tool == "transactions_totals" {
		if raw, ok := object["cursor"]; ok {
			var cursor string
			if json.Unmarshal(raw, &cursor) != nil || !totalsCursorPattern.MatchString(cursor) {
				return false
			}
		}
		if raw, ok := object["period"]; ok {
			var period string
			if json.Unmarshal(raw, &period) != nil {
				return false
			}
			switch period {
			case "", "this_month", "last_month", "custom":
			default:
				return false
			}
		}
	}
	switch tool {
	case "clients_list", "clients_timeline_list", "transactions_list", "transactions_categories":
		if !bounded("page", 1, 1000000) {
			return false
		}
	}
	return true
}

// translateLegacyArguments maps legacy envelope fields onto descriptor
// inputs: version becomes expectedVersion, and fields required by descriptor
// schemas but optional in legacy envelopes get their legacy defaults.
func translateLegacyArguments(tool string, object map[string]json.RawMessage) {
	switch tool {
	case "clients_update", "clients_value_set", "clients_value_clear":
		if version, ok := object["version"]; ok {
			if _, present := object["expectedVersion"]; !present {
				object["expectedVersion"] = version
			}
			delete(object, "version")
		}
	case "transactions_method_create":
		if _, ok := object["enabled"]; !ok {
			object["enabled"] = json.RawMessage("true")
		}
	case "transactions_void":
		if _, ok := object["reason"]; !ok {
			object["reason"] = json.RawMessage(`""`)
		}
	case "transactions_create":
		if _, ok := object["occurredOn"]; !ok {
			object["occurredOn"] = json.RawMessage(`""`)
		}
	}
}

func (h *handler) useCaseApproval(ctx context.Context, request *mcp.CallToolRequest, descriptor *usecases.Descriptor, actor identity.Principal, args json.RawMessage) (*mcp.CallToolResult, error) {
	if !registryApprovalTools[descriptor.ID] {
		return nil, nil
	}
	if descriptor.ID == "workspace_deletion_schedule" || descriptor.ID == "workspace_delete" {
		return h.lifecycleDeletionApproval(ctx, request, descriptor.ID, actor, args)
	}
	if descriptor.ID == "managed_grants_update" {
		return h.managedGrantsApproval(ctx, request, actor, args)
	}
	var input any
	if err := json.Unmarshal(args, &input); err != nil {
		return nil, invalidParameters()
	}
	pending, err := approvalGate(request, descriptor.ID, input, approvalMessageFor(descriptor.ID, input))
	if err != nil {
		return nil, err
	}
	return pending, nil
}

// approvalMessageFor builds the legacy approval prompt, naming the target the
// way the legacy handlers did.
func approvalMessageFor(tool string, input any) string {
	fields, _ := input.(map[string]any)
	str := func(key string) string {
		value, _ := fields[key].(string)
		return value
	}
	switch tool {
	case "clients_delete":
		return fmt.Sprintf("Confirm permanent deletion of client %s and its custom values.", str("clientId"))
	case "client_fields_delete":
		return fmt.Sprintf("Confirm permanent deletion of custom field %s and its values.", str("fieldId"))
	case "client_field_options_delete":
		return fmt.Sprintf("Confirm deletion of choice option %s and its values.", str("optionId"))
	case "transactions_void":
		return "Confirm voiding transactions entry " + str("entryId") + "."
	case "management_presets_save":
		controls, _ := json.Marshal(fields["controls"])
		return fmt.Sprintf("Save preset %q with controls %s? Existing targets, proposals and invitations will not change.", str("name"), controls)
	}
	return registryApprovalMessage(tool)
}

func registryApprovalMessage(tool string) string {
	switch tool {
	case "clients_delete":
		return "Confirm permanent deletion of this client and its custom values."
	case "client_fields_delete":
		return "Confirm permanent deletion of this archived custom field and its values."
	case "client_field_options_delete":
		return "Confirm deleting this custom-field option and clearing its values."
	case "transactions_void":
		return "Confirm this void declaration."
	case "management_presets_save":
		return "Save this preset? Existing targets, proposals and invitations will not change."
	case "management_presets_delete":
		return "Delete this saved preset? Existing targets, proposals and invitations will not change."
	case "managed_limits_update":
		return "Save limits? Existing resources remain if a limit is below current usage, but further growth is blocked."
	case "management_preset_apply":
		return "Apply the reviewed preset controls? Grant expansions hold the whole update pending owner approval."
	case "workspace_restore":
		return "Confirm restoring this workspace. Promoted children remain in place. Restoration can exceed limits and block future growth."
	case "managed_connection_apply", "managed_connection_remove":
		return "Confirm this reviewed managed email connection change."
	case "management_grants_resolve":
		return "Confirm resolving this management grant request."
	default:
		return "Confirm this change."
	}
}

func (h *handler) lifecycleDeletionApproval(ctx context.Context, request *mcp.CallToolRequest, tool string, actor identity.Principal, args json.RawMessage) (*mcp.CallToolResult, error) {
	var input any
	if err := json.Unmarshal(args, &input); err != nil {
		return nil, invalidParameters()
	}
	token, pending, err := h.deletionApproval(ctx, request, actor, tool, input, func(preview identity.WorkspaceDeletionPreview) string {
		if tool == "workspace_deletion_schedule" {
			at := ""
			if fields, ok := input.(map[string]any); ok {
				at, _ = fields["at"].(string)
			}
			return fmt.Sprintf("Schedule deletion of %s at %s. Direct children: %v. New manager: %s. Affected controls and connections: %+v. Children do not return on restoration. Authority and consequences will be rechecked.", preview.WorkspaceName, at, deletionChildNames(preview.DirectChildren), preview.ManagerName, preview.ControlDetails)
		}
		return fmt.Sprintf("Delete %s. Direct children: %v. New manager: %s. Affected controls and connections: %+v. Children do not return on restoration. Recovery deadline: %s.", preview.WorkspaceName, deletionChildNames(preview.DirectChildren), preview.ManagerName, preview.ControlDetails, preview.RecoveryDeadline.Format(time.RFC3339))
	})
	if err != nil {
		return nil, err
	}
	if pending != nil {
		return pending, nil
	}
	// The reviewed token was verified by deletionApproval; bind it to the
	// descriptor input consumed by the kernel.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(args, &fields); err != nil || fields == nil {
		return nil, invalidParameters()
	}
	encodedToken, _ := json.Marshal(token)
	fields["consequenceToken"] = encodedToken
	updated, err := json.Marshal(fields)
	if err != nil {
		return nil, invalidParameters()
	}
	// Store the augmented arguments on the request so approval completion can
	// attach them without re-parsing the request twice.
	request.Params.Arguments = updated
	return nil, nil
}

func useCaseApprovedArguments(tool string, args json.RawMessage, request *mcp.CallToolRequest) (json.RawMessage, error) {
	if tool == "workspace_deletion_schedule" || tool == "workspace_delete" {
		if updated := request.Params.Arguments; len(updated) != 0 {
			return updated, nil
		}
	}
	return args, nil
}

type legacyManagedGrantUpdateInput struct {
	TargetID string                    `json:"targetId"`
	Revision int64                     `json:"revision"`
	Grants   identity.ManagementGrants `json:"grants"`
}

func (h *handler) managedGrantsApproval(ctx context.Context, request *mcp.CallToolRequest, actor identity.Principal, args json.RawMessage) (*mcp.CallToolResult, error) {
	var input legacyManagedGrantUpdateInput
	if err := json.Unmarshal(args, &input); err != nil {
		return nil, invalidParameters()
	}
	target := identity.ParseWorkspaceIDOrZero(input.TargetID)
	if target == 0 || input.Revision < 0 {
		return nil, invalidParameters()
	}
	view, err := h.identity.ManagedWorkspaceGrants(ctx, actor, target)
	if err != nil {
		return nil, managementToolError(err)
	}
	if view.Revision != input.Revision || view.ManagingWorkspaceID != actor.WorkspaceID {
		return nil, managementToolError(identity.ErrManagedGrantStale)
	}
	response, answered := request.Params.InputResponses[approvalInputID]
	if !answered {
		preview, err := h.identity.PreviewManagedWorkspaceGrants(ctx, actor, target, input.Revision, input.Grants)
		if err != nil {
			return nil, managementToolError(err)
		}
		before, _ := json.Marshal(view.Direct)
		after, _ := json.Marshal(input.Grants)
		consequence := "Changes take effect immediately. Applied settings remain."
		if input.Grants.Expands(view.Direct) {
			consequence = "Nothing changes until the owner approves the entire request. Applied settings remain. If downstream authority impact changes, the request must be reviewed again."
		}
		impactText := "No downstream delegated authority is currently affected."
		if preview.Impact != (identity.ManagementGrants{}) {
			affected, _ := json.Marshal(preview.Impact)
			impactText = fmt.Sprintf("Affected downstream authority by category: %s.", affected)
		}
		message := fmt.Sprintf("Current grants: %s. Proposed grants: %s. %s %s", before, after, consequence, impactText)
		return &mcp.CallToolResult{
			InputRequests: mcp.InputRequestMap{approvalInputID: &mcp.ElicitParams{Mode: "form", Message: message, RequestedSchema: approvalSchema}},
			RequestState:  preview.Token + "." + approvalState("managed_grants_update", input),
		}, nil
	}
	_, state, ok := strings.Cut(request.Params.RequestState, ".")
	if !ok || state != approvalState("managed_grants_update", input) {
		return nil, managementToolError(identity.ErrManagedGrantStale)
	}
	if confirmed, ok := response.(*mcp.ElicitResult); !ok || confirmed.Action != "accept" || confirmed.Content["confirm"] != true {
		return nil, &toolError{category: "approval_declined", message: "human approval was declined"}
	}
	return nil, nil
}

func publicTransactionCompatError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, transactions.ErrLastMethod):
		return &toolError{category: "conflict", message: "cannot disable the last enabled payment method"}
	case errors.Is(err, transactions.ErrInvalidInput):
		return invalidParameters()
	case errors.Is(err, identity.ErrNotFound):
		return &toolError{category: "not_found", message: "resource not found"}
	default:
		return publicError(err)
	}
}

// useCaseToolError maps kernel errors to the legacy safe tool error and the
// audit error category. public is always non-nil for a non-nil input.
func useCaseToolError(tool string, err error) (mapped, public error) {
	if typed, ok := err.(*toolError); ok {
		return typed, typed
	}
	if errors.Is(err, usecases.ErrInvalidInput) {
		value := invalidParameters()
		return value, value
	}
	switch {
	case strings.HasPrefix(tool, "workspace_") || tool == "recoverable_workspaces_list":
		value := lifecycleToolError(err)
		return value, value
	case strings.HasPrefix(tool, "clients_") || strings.HasPrefix(tool, "client_"):
		value := publicClientError(err)
		if value == nil {
			value = &toolError{category: "internal", message: "internal failure"}
		}
		return value, value
	case strings.HasPrefix(tool, "transactions_"):
		value := publicTransactionCompatError(err)
		return value, value
	case tool == "managed_connection_review" || tool == "managed_connection_apply" || tool == "managed_connection_remove":
		value := managedConnectionError(err)
		return value, value
	case tool == "managed_limits_update" && errors.Is(err, identity.ErrManagedLimitsStale):
		value := &toolError{category: "conflict", message: "the limits changed; review current limits"}
		return value, value
	case registryCompatTools[tool]:
		value := managementToolError(err)
		return value, value
	default:
		value := publicError(err)
		if value == nil {
			value = &toolError{category: "internal", message: "internal failure"}
		}
		return err, value
	}
}
