package scaffold

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsRoutesAreCapabilityOwned(t *testing.T) {
	moved := []string{
		"/settings/engagement-stages",
		"/settings/authorities/intake-email",
		"/settings/intake",
		"/settings/client-fields",
		"/settings/general/terminology",
		"/settings/client-followups",
		"/settings/transactions",
		"/settings/receivable-reminders",
		"/workspaces/{workspaceId}/stripe",
		"/settings/files/export",
		"/settings/ai",
		"/settings/reminder-authority",
	}
	baseHandler, err := fs.ReadFile(starter, "starter/base/internal/uiapi/handler.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range moved {
		if strings.Contains(string(baseHandler), path) {
			t.Errorf("base handler template still registers %s", path)
		}
	}

	routeOwners := []struct {
		selected []CapabilityID
		present  map[string]bool
	}{
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity},
			map[string]bool{},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients},
			map[string]bool{"clients": true},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog, CapabilityGroupSessions},
			map[string]bool{"clients": true, "group-sessions": true, "clients-catalog": true},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions},
			map[string]bool{"clients": true, "transactions": true},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions, CapabilityFinance},
			map[string]bool{"clients": true, "transactions": true, "finance": true},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityFiles},
			map[string]bool{"files": true},
		},
		{
			[]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAI},
			map[string]bool{"ai": true},
		},
	}
	routeFiles := map[string]string{
		"clients":         "internal/uiapi/clients_settings_routes.go",
		"group-sessions":  "internal/uiapi/group_sessions_settings_routes.go",
		"transactions":    "internal/uiapi/transactions_settings_routes.go",
		"finance":         "internal/uiapi/finance_settings_routes.go",
		"files":           "internal/uiapi/files_settings_routes.go",
		"ai":              "internal/uiapi/ai_settings_routes.go",
		"clients-catalog": "internal/uiapi/clients_catalog_settings_routes.go",
	}
	routeSets := map[string]string{
		"clients":         "ClientsSettingsRoutes",
		"group-sessions":  "GroupSessionsSettingsRoutes",
		"transactions":    "TransactionsSettingsRoutes",
		"finance":         "FinanceSettingsRoutes",
		"files":           "FilesSettingsRoutes",
		"ai":              "AISettingsRoutes",
		"clients-catalog": "ClientsCatalogSettingsRoutes",
	}

	for _, test := range routeOwners {
		selected, err := resolve(test.selected)
		if err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(t.TempDir(), "app")
		input := validInput(destination)
		input.Capabilities = selected
		if err := Generate(context.Background(), input); err != nil {
			t.Fatal(err)
		}
		handler, err := os.ReadFile(filepath.Join(destination, "internal/uiapi/handler.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range moved {
			if strings.Contains(string(handler), path) {
				t.Errorf("%v generated handler still registers %s", test.selected, path)
			}
		}
		root, err := os.ReadFile(filepath.Join(destination, "internal/appmodules/generated/modules.go"))
		if err != nil {
			t.Fatal(err)
		}
		for id, file := range routeFiles {
			assertPathPresence(t, destination, file, test.present[id])
			wired := strings.Contains(string(root), "uiapi.WithSettingsRoutes(uiapi."+routeSets[id]+")")
			if wired != test.present[id] {
				t.Errorf("%v root wires %s = %t, want %t", test.selected, routeSets[id], wired, test.present[id])
			}
			if test.present[id] {
				routeSource, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(file)))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(routeSource), "SettingsRouteSet") {
					t.Errorf("%s does not publish a settings route set", file)
				}
			}
		}
	}
}
