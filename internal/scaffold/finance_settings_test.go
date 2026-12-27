package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFinanceSettingsFollowCapabilityTree(t *testing.T) {
	financeRoutes := []string{
		"frontend/src/routes/workspaces/$workspaceId/settings/finance/index.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/stripe.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/receivable-reminders.tsx",
	}
	financeServer := []string{
		"frontend/src/server/stripe.ts",
		"frontend/src/server/receivable-reminders.ts",
	}
	replySourcesRoute := "frontend/src/routes/workspaces/$workspaceId/settings/reply-sources.tsx"
	replySourcesServer := "frontend/src/server/reply-sources.ts"

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
		finance      bool
	}{
		{"without finance", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions}, false},
		{"with finance", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions, CapabilityFinance}, true},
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
			for _, path := range financeRoutes {
				assertPathPresence(t, destination, path, test.finance)
			}
			for _, path := range financeServer {
				assertPathPresence(t, destination, path, test.finance)
			}
			assertPathPresence(t, destination, replySourcesRoute, true)
			assertPathPresence(t, destination, replySourcesServer, true)
			replySources, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(replySourcesRoute)))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(replySources), "id: 'replySources'") {
				t.Fatal("reply-sources route lost its settings metadata")
			}

			coreScopes, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings/core-scopes.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(coreScopes), "id: 'finance'") {
				t.Fatal("core-scopes still declares the finance scope placeholder")
			}
			if test.finance {
				hub, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings/finance/index.tsx"))
				if err != nil {
					t.Fatal(err)
				}
				hubSource := string(hub)
				if !strings.Contains(hubSource, "defineSettingsScope") || !strings.Contains(hubSource, "id: 'finance'") {
					t.Fatal("finance hub does not declare the finance settings scope")
				}
				if !strings.Contains(hubSource, "SettingsScopeHub") {
					t.Fatal("finance hub does not render scope tabs")
				}
				financeServerSource, err := os.ReadFile(filepath.Join(destination, "frontend/src/server/stripe.ts"))
				if err != nil {
					t.Fatal(err)
				}
				if len(financeServerSource) == 0 {
					t.Fatal("finance stripe server module is empty")
				}
			}
		})
	}
}
