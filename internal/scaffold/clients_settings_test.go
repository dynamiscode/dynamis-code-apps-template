package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientsSettingsFollowCapabilityTrees(t *testing.T) {
	clientRoutes := []string{
		"frontend/src/routes/workspaces/$workspaceId/settings/clients/index.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/client-fields.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/intake.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/reply-sources.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/engagement-stages.tsx",
	}
	clientServer := []string{
		"frontend/src/server/client-fields.ts",
		"frontend/src/server/intake-settings.ts",
		"frontend/src/server/reply-sources.ts",
	}
	followUpsRoute := "frontend/src/routes/workspaces/$workspaceId/settings/client-followups.tsx"

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
		clients      bool
		groupSession bool
	}{
		{"without clients", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityCatalog}, false, false},
		{"clients only", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}, true, false},
		{"clients group sessions", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog, CapabilityGroupSessions}, true, true},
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
			for _, path := range clientRoutes {
				assertPathPresence(t, destination, path, test.clients)
			}
			for _, path := range clientServer {
				assertPathPresence(t, destination, path, test.clients)
			}
			assertPathPresence(t, destination, "frontend/src/server/engagement-stages.ts", true)
			assertPathPresence(t, destination, followUpsRoute, test.groupSession)

			coreScopes, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings/core-scopes.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(coreScopes), "id: 'clients'") {
				t.Fatal("core-scopes still declares the clients scope placeholder")
			}
			if test.clients {
				hub, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings/clients/index.tsx"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(hub), "id: 'clients'") || !strings.Contains(string(hub), "defineSettingsScope") {
					t.Fatal("clients hub does not declare the clients settings scope")
				}
			}

			email, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings/email.tsx"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(email), "ClientFollowUpSettings") {
				t.Fatal("email settings page still renders ClientFollowUpSettings")
			}

			if test.clients {
				clientFields, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings/client-fields.tsx"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(clientFields), "export const settings = defineSettingsPage({ id: 'clientFields'") {
					t.Fatal("client-fields route lost its settings metadata")
				}
			}
		})
	}
}
