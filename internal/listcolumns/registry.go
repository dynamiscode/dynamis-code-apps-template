// Package listcolumns is the single source of truth for workspace list column
// keys: which lists exist, their selectable/fixed columns, default visibility,
// and the read permission each list requires.
//
// Account sessions is intentionally absent: it is user-scoped and has no
// workspace list key.
package listcolumns

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrUnknownList = errors.New("unknown list key")

// List keys shared by list preferences, saved views, and the UI API.
const (
	ListClients       = "clients"
	ListFiles         = "files"
	ListMembers       = "members"
	ListTransactions  = "transactions"
	ListItems         = "items"
	ListEngagements   = "engagements"
	ListConversations = "conversations"

	ListFinanceAccounts                 = "finance.accounts"
	ListFinanceAccountMovements         = "finance.account_movements"
	ListFinanceClosing                  = "finance.closing"
	ListFinanceComparison               = "finance.comparison"
	ListFinanceExpectedExpenses         = "finance.expected_expenses"
	ListFinanceObligations              = "finance.obligations"
	ListFinancePayables                 = "finance.payables"
	ListFinanceReceivables              = "finance.receivables"
	ListFinancePositionAccounts         = "finance.position.accounts"
	ListFinancePositionReceivables      = "finance.position.receivables"
	ListFinancePositionPayables         = "finance.position.payables"
	ListFinancePositionCards            = "finance.position.cards"
	ListFinancePositionDebts            = "finance.position.debts"
	ListFinancePositionExpenses         = "finance.position.expenses"
	ListFinancePositionCardExpenses     = "finance.position.card_expenses"
	ListFinanceObligationsSupplierBills = "finance.obligations.supplier_bills"
	ListFinanceObligationsCardDebt      = "finance.obligations.card_debt"
	ListFinanceObligationsLoans         = "finance.obligations.loans"
	ListFinanceObligationsUpcoming      = "finance.obligations.upcoming"

	ListFinanceReportsPrefix = "finance.reports."

	ListSettingsAudit             = "settings.audit"
	ListSettingsInvitations       = "settings.invitations"
	ListSettingsManagedWorkspaces = "settings.managed_workspaces"
	ListSettingsWebhookDeliveries = "settings.webhook_deliveries"

	ListAIModels          = "ai.models"
	ListAIAccess          = "ai.access"
	ListAIMemberUsage     = "ai.member_usage"
	ListAISkills          = "ai.skills"
	ListAIEligibleActions = "ai.eligible_actions"
	ListAIGrants          = "ai.grants"
	ListAIProviderPrivacy = "ai.provider_privacy"
	ListAIProviderModels  = "ai.provider_models"
	ListAIProviderCatalog = "ai.provider_catalog"

	// DynamicClientFields marks a list whose columns include custom client fields.
	DynamicClientFields = "client_fields"
)

type Column struct {
	Key     string
	Visible bool
	Fixed   bool
}

type permissionRule struct {
	permission   identity.Permission
	planResource bool
}

type Spec struct {
	Key         string
	Columns     []Column
	Dynamic     string
	permissions []permissionRule
}

func col(key string, visible bool, fixed ...bool) Column {
	return Column{Key: key, Visible: visible, Fixed: len(fixed) > 0 && fixed[0]}
}

func fixed(key string) Column { return col(key, true, true) }

func perm(value identity.Permission) permissionRule { return permissionRule{permission: value} }
func planPerm(value identity.Permission) permissionRule {
	return permissionRule{permission: value, planResource: true}
}

func readPerm(value identity.Permission) []permissionRule { return []permissionRule{perm(value)} }
func readPlanPerm(value identity.Permission) []permissionRule {
	return []permissionRule{planPerm(value)}
}

var staticSpecs = map[string]Spec{
	ListClients: {
		Columns: []Column{
			fixed("displayName"),
			col("id", false), col("email", true), col("phone", false), col("notes", false),
			col("createdAt", false), col("updatedAt", false),
		},
		Dynamic:     DynamicClientFields,
		permissions: readPlanPerm("clients:read"),
	},
	ListFiles: {
		Columns: []Column{
			fixed("original_name"), col("id", false), col("detected_mime", true),
			col("size", false), col("created_at", false),
		},
		permissions: readPerm("files:read"),
	},
	ListMembers: {
		Columns: []Column{
			fixed("email"), col("id", false), col("role", true), col("created_at", false),
		},
		permissions: readPerm(identity.MembersRead),
	},
	ListTransactions: {
		Columns: []Column{
			fixed("description"), col("date", true), col("direction", true), col("amount", true),
			col("method", true), col("category", true), col("client", true), col("note", true),
			col("status", true),
		},
		permissions: readPlanPerm("transactions:read"),
	},
	ListItems: {
		Columns:     []Column{fixed("name"), col("duration", true), col("prices", true)},
		permissions: readPerm("catalog_entries:read"),
	},
	ListEngagements: {
		Columns:     []Column{fixed("name"), col("client", true), col("stage", true), col("assignee", true)},
		permissions: readPerm("engagements:read"),
	},
	ListConversations: {
		Columns:     []Column{fixed("title"), col("lastActivity", true), col("status", true)},
		permissions: readPerm(identity.WorkspaceRead),
	},
	ListFinanceAccounts: {
		Columns:     []Column{fixed("name"), col("currency", true), col("balance", true), col("status", true)},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceAccountMovements: {
		Columns: []Column{
			col("date", true), col("source", true), fixed("concept"), col("category", true), col("amount", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceClosing: {
		Columns:     []Column{fixed("label"), col("amount", true), col("sources", true)},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceComparison: {
		Columns:     []Column{fixed("label"), col("amount", true), col("sources", true)},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceExpectedExpenses: {
		Columns: []Column{
			fixed("concept"), col("supplier", true), col("dueOn", true), col("amount", true),
			col("currency", true), col("status", true),
		},
		permissions: readPerm("payables:read"),
	},
	ListFinanceObligations: {
		Columns: []Column{
			fixed("currency"), col("bills", true), col("cards", true), col("loans", true), col("total", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceObligationsSupplierBills: {
		Columns: []Column{
			fixed("source"), col("effectiveOn", true), col("dueOn", true), col("amount", true), col("status", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceObligationsCardDebt: {
		Columns: []Column{
			fixed("source"), col("effectiveOn", true), col("amount", true), col("status", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceObligationsLoans: {
		Columns: []Column{
			fixed("source"), col("effectiveOn", true), col("principal", true), col("status", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinanceObligationsUpcoming: {
		Columns: []Column{
			fixed("source"), col("dueOn", true), col("kind", true), col("scheduled", true), col("principal", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinancePayables: {
		Columns: []Column{
			fixed("supplier"), col("dueOn", true), col("outstanding", true), col("status", true),
		},
		permissions: readPerm("payables:read"),
	},
	ListFinanceReceivables: {
		Columns: []Column{
			fixed("client"), col("amount", true), col("dueOn", true), col("status", true), col("asOf", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinancePositionAccounts:    positionCategorySpec(),
	ListFinancePositionReceivables: positionCategorySpec(),
	ListFinancePositionPayables:    positionCategorySpec(),
	ListFinancePositionCards:       positionCategorySpec(),
	ListFinancePositionDebts:       positionCategorySpec(),
	ListFinancePositionExpenses: {
		Columns: []Column{
			fixed("source"), col("registered", true), col("paid", true), col("outstanding", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListFinancePositionCardExpenses: {
		Columns: []Column{
			fixed("date"), col("card", true), col("category", true), col("classification", true),
			col("type", true), col("amount", true),
		},
		permissions: readPerm("finance_accounts:read"),
	},
	ListSettingsAudit: {
		Columns: []Column{
			fixed("time"), col("event", true), col("actor", true), col("authMethod", true),
			col("action", true), col("outcome", true), col("target", true),
		},
		permissions: readPerm(identity.AuditRead),
	},
	ListSettingsInvitations: {
		Columns:     []Column{fixed("email"), col("role", true), col("status", true), col("expires", true)},
		permissions: readPerm("invitations:read"),
	},
	ListSettingsManagedWorkspaces: {
		Columns:     []Column{fixed("email"), col("status", true), col("expires", true)},
		permissions: readPerm("invitations:read"),
	},
	ListSettingsWebhookDeliveries: {
		Columns: []Column{
			fixed("event"), col("status", true), col("attempts", true), col("httpStatus", true),
			col("created", true), col("delivered", true), col("error", true),
		},
		permissions: readPerm(identity.WebhooksRead),
	},
	ListAIModels: {
		Columns: []Column{
			fixed("model"), col("inputLimit", true), col("inputPrice", true),
			col("outputPrice", true), col("default", true),
		},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIAccess: {
		Columns: []Column{
			fixed("principal"), col("aiAccess", true), col("auto", true), col("unrestricted", true),
		},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIMemberUsage: {
		Columns: []Column{
			fixed("member"), col("actual", true), col("remaining", true), col("cap", true), col("reset", true),
		},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAISkills: {
		Columns:     []Column{fixed("skill"), col("purpose", true), col("status", true)},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIEligibleActions: {
		Columns:     []Column{fixed("action"), col("risk", true), col("enabled", true)},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIGrants: {
		Columns:     []Column{fixed("member"), col("action", true), col("status", true)},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIProviderPrivacy: {
		Columns:     []Column{fixed("model"), col("connection", true), col("status", true), col("expiry", true)},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIProviderModels: {
		Columns:     []Column{fixed("modelId"), col("provider", true), col("inputPrice", true), col("enable", true)},
		permissions: readPerm(identity.AIConfigure),
	},
	ListAIProviderCatalog: {
		Columns:     []Column{fixed("modelId"), col("provider", true), col("context", true), col("price", true)},
		permissions: readPerm(identity.AIConfigure),
	},
}

func positionCategorySpec() Spec {
	return Spec{
		Columns:     []Column{fixed("source"), col("currency", true), col("amount", true)},
		permissions: readPerm("finance_accounts:read"),
	}
}

// The finance report columns mirror the reporting.Table column keys in
// internal/finance/report.go and internal/inventory/report.go.
var reportColumns = map[string][]Column{
	"payments": {
		col("date", true), col("kind", true), fixed("sourceId"), col("accountId", true),
		col("currency", true), col("amount", true), col("status", true), col("reference", true),
		col("method", true), col("createdAt", true),
	},
	"expenses": {
		col("date", true), col("sourceType", true), fixed("sourceId"), col("recordId", true),
		col("name", true), col("category", true), col("classification", true), col("support", true),
		col("currency", true), col("amount", true), col("status", true), col("documentNumber", true),
		col("reason", true), col("createdAt", true),
	},
	"upcoming-obligations": {
		col("dueOn", true), col("kind", true), fixed("sourceId"), col("name", true),
		col("documentNumber", true), col("reference", true), col("installmentId", true),
		col("currency", true), col("scheduled", true), col("principal", true), col("status", true),
	},
	"supplier-bills": {
		col("effectiveOn", true), col("dueOn", true), col("supplier", true), col("documentNumber", true),
		col("category", true), col("classification", true), col("support", true), col("currency", true),
		col("amount", true), col("outstanding", true), col("status", true), col("origin", true),
		fixed("sourceId"), col("createdAt", true),
	},
	"ledger-movements": {
		fixed("movementId"), col("effectiveOn", true), col("accountId", true), col("account", true),
		col("direction", true), col("currency", true), col("amount", true), col("sourceType", true),
		col("sourceId", true), col("description", true), col("counterparty", true), col("reference", true),
		col("category", true), col("corrected", true), col("reason", true), col("createdAt", true),
	},
	"cash-closing": {
		fixed("accountId"), col("account", true), col("period", true), col("start", true),
		col("end", true), col("group", true), col("currency", true), col("amount", true),
		col("sourceCount", true),
	},
	"current-inventory": {
		fixed("entryId"), col("name", true), col("unit", true), col("quantity", true),
		col("threshold", true), col("lowStock", true), col("currency", true), col("unitCost", true),
		col("totalCost", true), col("costStatus", true), col("price", true), col("priceMode", true),
		col("priceCurrency", true), col("priceVariant", true),
	},
}

var reportPermissions = map[string][]permissionRule{
	"payments":             {perm("finance_accounts:read"), perm("currencies:read")},
	"expenses":             {perm("payables:read"), perm("suppliers:read"), perm("currencies:read"), perm("expense_categories:read")},
	"upcoming-obligations": {perm("finance_accounts:read"), perm("payables:read"), perm("suppliers:read"), perm("currencies:read"), perm("expense_categories:read")},
	"supplier-bills":       {perm("payables:read"), perm("suppliers:read"), perm("currencies:read"), perm("expense_categories:read")},
	"ledger-movements":     {perm("finance_accounts:read")},
	"cash-closing":         {perm("finance_accounts:read")},
	"current-inventory":    {perm("inventory:read"), perm("catalog_entries:read"), perm("prices:read"), perm("currencies:read")},
}

// Resolve returns the column specification for a workspace list key. Finance
// report keys follow finance.reports.<reportKey> and share the same storage.
func Resolve(listKey string) (Spec, bool) {
	if listKey == "" || len(listKey) > 128 {
		return Spec{}, false
	}
	if spec, ok := staticSpecs[listKey]; ok {
		spec.Key = listKey
		return spec, true
	}
	if strings.HasPrefix(listKey, ListFinanceReportsPrefix) {
		reportKey := strings.TrimPrefix(listKey, ListFinanceReportsPrefix)
		columns, ok := reportColumns[reportKey]
		if !ok || strings.Contains(reportKey, ".") {
			return Spec{}, false
		}
		permissions := reportPermissions[reportKey]
		return Spec{Key: listKey, Columns: columns, permissions: permissions}, true
	}
	return Spec{}, false
}

func ValidListKey(listKey string) bool {
	_, ok := Resolve(listKey)
	return ok
}

func ValidColumnKey(listKey, columnKey string) bool {
	spec, ok := Resolve(listKey)
	if !ok || columnKey == "" || len(columnKey) > 128 {
		return false
	}
	if spec.Dynamic != "" && strings.EqualFold(spec.Dynamic, DynamicClientFields) && !strings.Contains(columnKey, ":") {
		return true
	}
	for _, column := range spec.Columns {
		if column.Key == columnKey {
			return true
		}
	}
	return false
}

func IsFixed(listKey, columnKey string) bool {
	spec, ok := Resolve(listKey)
	if !ok {
		return false
	}
	for _, column := range spec.Columns {
		if column.Key == columnKey {
			return column.Fixed
		}
	}
	return false
}

// FixedKeys returns the declared fixed column keys in declared order.
func FixedKeys(listKey string) []string {
	spec, ok := Resolve(listKey)
	if !ok {
		return nil
	}
	var keys []string
	for _, column := range spec.Columns {
		if column.Fixed {
			keys = append(keys, column.Key)
		}
	}
	return keys
}

// Defaults returns the full default visibility map, including fixed columns and
// any dynamic columns (which default to hidden).
func (spec Spec) Defaults(dynamicKeys ...string) map[string]bool {
	result := make(map[string]bool, len(spec.Columns)+len(dynamicKeys))
	for _, column := range spec.Columns {
		result[column.Key] = column.Visible
	}
	for _, key := range dynamicKeys {
		if strings.TrimSpace(key) == "" || len(key) > 128 {
			continue
		}
		if _, exists := result[key]; !exists {
			result[key] = false
		}
	}
	return result
}

// Permissions returns the read permissions a caller needs for a list. The
// values are plain permissions; plan-gated resources are represented with
// PlanResource.
func Permissions(listKey string) ([]identity.Permission, bool) {
	spec, ok := Resolve(listKey)
	if !ok {
		return nil, false
	}
	result := make([]identity.Permission, 0, len(spec.permissions))
	for _, rule := range spec.permissions {
		result = append(result, rule.permission)
	}
	return result, true
}

// ProbePermission returns the first read permission for a list, or
// resources:read for an unknown list so the service can report invalid input.
func ProbePermission(listKey string) identity.Permission {
	spec, ok := Resolve(listKey)
	if !ok || len(spec.permissions) == 0 {
		return identity.ResourcesRead
	}
	return spec.permissions[0].permission
}

// AuthorizeRead checks every read permission for a list.
func AuthorizeRead(ctx context.Context, auth *identity.Service, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string) error {
	spec, ok := Resolve(listKey)
	if !ok {
		return ErrUnknownList
	}
	for _, rule := range spec.permissions {
		if rule.planResource {
			if _, err := auth.PlanResourceAccess(ctx, actor, workspaceID, rule.permission); err != nil {
				return err
			}
			continue
		}
		if _, err := auth.AuthorizePrincipal(ctx, actor, workspaceID, rule.permission); err != nil {
			return err
		}
	}
	return nil
}

// AuthorizeReadInTx checks every read permission for a list inside a transaction.
func AuthorizeReadInTx(ctx context.Context, auth *identity.Service, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string) error {
	spec, ok := Resolve(listKey)
	if !ok {
		return ErrUnknownList
	}
	for _, rule := range spec.permissions {
		if rule.planResource {
			if _, err := auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, rule.permission); err != nil {
				return err
			}
			continue
		}
		if _, err := auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, rule.permission); err != nil {
			return err
		}
	}
	return nil
}
