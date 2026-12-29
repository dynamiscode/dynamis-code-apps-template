package scaffold

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAISettingsFollowCapabilityTree(t *testing.T) {
	route := "frontend/src/routes/workspaces/$workspaceId/settings/ai.tsx"
	server := "frontend/src/server/ai-settings.ts"
	routeTest := "frontend/src/routes/workspaces/$workspaceId/settings/ai.exceptions.test.mjs"
	node, nodeErr := exec.LookPath("node")

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
		ai           bool
	}{
		{"without ai", []CapabilityID{CapabilityCore, CapabilityIdentity}, false},
		{"with ai", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAI}, true},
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
			for _, path := range []string{route, server, routeTest} {
				assertPathPresence(t, destination, path, test.ai)
			}

			coreScopes, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings/core-scopes.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(coreScopes), "id: 'ai'") {
				t.Fatal("core-scopes still declares the ai scope placeholder")
			}

			if test.ai {
				routeSource, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(route)))
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{
					"import { defineSettingsScope, defineSettingsPage } from '../../../../settings/types'",
					"export const settingsScope = defineSettingsScope",
					"export const settings = defineSettingsPage",
					"id: 'ai'",
					"feature: 'ai'",
					"roles: ['owner']",
					"gate: { feature: 'ai', roles: ['owner'] }",
				} {
					if !strings.Contains(string(routeSource), want) {
						t.Errorf("ai settings route missing %q", want)
					}
				}
				serverSource, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(server)))
				if err != nil {
					t.Fatal(err)
				}
				if len(serverSource) == 0 {
					t.Fatal("ai settings server module is empty")
				}
			}

			if nodeErr == nil {
				script := filepath.Join(destination, "frontend", "scripts", "generate-settings-manifest.mjs")
				cmd := exec.Command(node, script, "--root", destination, "--quiet")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("generate settings manifest: %v\n%s", err, output)
				}
				manifest, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings-manifest.gen.ts"))
				if err != nil {
					t.Fatal(err)
				}
				hasAIScope := strings.Contains(string(manifest), `"id": "ai"`)
				if hasAIScope != test.ai {
					t.Errorf("generated manifest has ai scope = %t, want %t", hasAIScope, test.ai)
				}
				hasAIPage := strings.Contains(string(manifest), `"path": "/workspaces/$workspaceId/settings/ai"`)
				if hasAIPage != test.ai {
					t.Errorf("generated manifest has ai page = %t, want %t", hasAIPage, test.ai)
				}
			}
		})
	}
}
