package listcolumns

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestRegistryCoversRolloutListKeys(t *testing.T) {
	keys := []string{
		ListClients, ListFiles, ListMembers, ListTransactions, ListItems,
		ListEngagements, ListConversations,
		ListFinanceAccounts, ListFinanceAccountMovements, ListFinanceClosing,
		ListFinanceComparison, ListFinanceExpectedExpenses, ListFinanceObligations,
		ListFinancePayables, ListFinanceReceivables,
		ListFinancePositionAccounts, ListFinancePositionReceivables,
		ListFinancePositionPayables, ListFinancePositionCards,
		ListFinancePositionDebts, ListFinancePositionExpenses,
		ListFinancePositionCardExpenses,
		ListSettingsAudit, ListSettingsInvitations, ListSettingsManagedWorkspaces,
		ListSettingsWebhookDeliveries,
		ListAIModels, ListAIAccess, ListAIMemberUsage, ListAISkills,
		ListAIEligibleActions, ListAIGrants,
		ListAIProviderPrivacy, ListAIProviderModels, ListAIProviderCatalog,
	}
	for _, key := range keys {
		spec, ok := Resolve(key)
		if !ok {
			t.Fatalf("Resolve(%q) not found", key)
		}
		if len(spec.Columns) == 0 {
			t.Fatalf("Resolve(%q) has no columns", key)
		}
		defaults := spec.Defaults()
		fixed := 0
		for _, column := range spec.Columns {
			if column.Key == "" {
				t.Fatalf("%q has an empty column key", key)
			}
			if !defaults[column.Key] && !column.Visible {
				continue
			}
			if column.Fixed {
				fixed++
				if !defaults[column.Key] {
					t.Fatalf("%q fixed column %q is not visible by default", key, column.Key)
				}
				if ValidColumnKey(key, column.Key) && !IsFixed(key, column.Key) {
					t.Fatalf("%q fixed column %q is not reported fixed", key, column.Key)
				}
			}
		}
		if fixed == 0 {
			t.Fatalf("%q has no fixed column", key)
		}
		if permissions, ok := Permissions(key); !ok || len(permissions) == 0 {
			t.Fatalf("%q permissions = %v, %v", key, permissions, ok)
		}
	}
}

func TestRegistryRejectsUnknownKeysAndAccountSessions(t *testing.T) {
	for _, key := range []string{
		"", "unknown", "finance.reports", "finance.reports.",
		"finance.reports.missing", "finance.reports.payments.extra",
		"account.sessions", "account_sessions", "settings.unknown",
	} {
		if ValidListKey(key) {
			t.Fatalf("ValidListKey(%q) = true", key)
		}
		if _, ok := Resolve(key); ok {
			t.Fatalf("Resolve(%q) found a spec", key)
		}
	}
}

func TestRegistryDynamicReportColumnsAndPermissions(t *testing.T) {
	reports := map[string]string{
		"payments":             "sourceId",
		"expenses":             "sourceId",
		"upcoming-obligations": "sourceId",
		"supplier-bills":       "sourceId",
		"ledger-movements":     "movementId",
		"cash-closing":         "accountId",
		"current-inventory":    "entryId",
	}
	for report, fixedKey := range reports {
		key := ListFinanceReportsPrefix + report
		spec, ok := Resolve(key)
		if !ok {
			t.Fatalf("Resolve(%q) not found", key)
		}
		if spec.Key != key {
			t.Fatalf("Resolve(%q).Key = %q", key, spec.Key)
		}
		defaults := spec.Defaults()
		if !defaults[fixedKey] || !IsFixed(key, fixedKey) || !ValidColumnKey(key, fixedKey) {
			t.Fatalf("%q fixed open column %q missing", key, fixedKey)
		}
		dateKey := "date"
		if report == "supplier-bills" || report == "ledger-movements" {
			dateKey = "effectiveOn"
		}
		if !ValidColumnKey(key, dateKey) && report != "current-inventory" && report != "cash-closing" && report != "upcoming-obligations" {
			t.Fatalf("%q missing %s column", key, dateKey)
		}
		if perms, ok := Permissions(key); !ok || len(perms) == 0 {
			t.Fatalf("%q permissions = %v, %v", key, perms, ok)
		}
	}
	if perms, _ := Permissions(ListFinanceReportsPrefix + "current-inventory"); len(perms) != 4 || perms[0] != identity.Permission("inventory:read") {
		t.Fatalf("current-inventory permissions = %v", perms)
	}
}

func TestRegistryDynamicClientFieldsAndStaleKeys(t *testing.T) {
	spec, ok := Resolve(ListClients)
	if !ok || spec.Dynamic != DynamicClientFields {
		t.Fatalf("clients spec = %+v, %v", spec, ok)
	}
	defaults := spec.Defaults("client-field-short-id")
	if visible, exists := defaults["client-field-short-id"]; !exists || visible {
		t.Fatalf("dynamic custom field default = %v, exists=%v; want hidden", visible, exists)
	}
	if IsFixed(ListClients, "client-field-short-id") {
		t.Fatal("dynamic custom field must not be fixed")
	}
	if !ValidColumnKey(ListClients, "client-field-short-id") {
		t.Fatal("dynamic custom field should be a valid client column key")
	}
	if ValidColumnKey(ListItems, "stale-column") {
		t.Fatal("unknown item column accepted")
	}
	// Dynamic client keys are validated against the caller's live field list
	// by the preference service, which supplies the defaults map.
	if !ValidColumnKey(ListClients, "client-field-short-id") {
		t.Fatal("client dynamic key rejected")
	}
	// Dynamic columns are only accepted for the dynamic list.
	if ValidColumnKey(ListFiles, "client-field-short-id") {
		t.Fatal("client dynamic key accepted for files")
	}
}
