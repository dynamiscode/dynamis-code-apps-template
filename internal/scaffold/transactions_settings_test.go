package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransactionsSettingsFollowCapabilityTree(t *testing.T) {
	routes := []string{
		"frontend/src/routes/workspaces/$workspaceId/settings/transactions/index.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/transactions/categories.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/transactions/payment-methods.tsx",
	}
	server := []string{
		"frontend/src/server/transaction-settings.ts",
		"frontend/src/server/expense-categories.ts",
		"frontend/src/server/payment-methods.ts",
	}

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
		transactions bool
	}{
		{"without transactions", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityCatalog}, false},
		{"transactions", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			selected, err := resolve(test.capabilities)
			if err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = selected
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			for _, path := range routes {
				assertPathPresence(t, destination, path, test.transactions)
			}
			for _, path := range server {
				assertPathPresence(t, destination, path, test.transactions)
			}

			coreScopes, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings/core-scopes.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(coreScopes), "id: 'transactions'") {
				t.Fatal("core-scopes still declares the transactions scope placeholder")
			}
			if test.transactions {
				hub, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings/transactions/index.tsx"))
				if err != nil {
					t.Fatal(err)
				}
				hubSource := string(hub)
				if !strings.Contains(hubSource, "defineSettingsScope") || !strings.Contains(hubSource, "id: 'transactions'") {
					t.Fatal("transactions hub does not declare the transactions settings scope")
				}
				if !strings.Contains(hubSource, "SettingsTabs") {
					t.Fatal("transactions hub does not render scope tabs")
				}
			}
		})
	}
}
