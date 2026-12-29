package scaffold

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesSettingsFollowCapabilityTree(t *testing.T) {
	routes := []string{
		"frontend/src/routes/workspaces/$workspaceId/settings/files/export.tsx",
		"frontend/src/routes/workspaces/$workspaceId/settings/files/export_.$fileId.download.tsx",
	}
	server := "frontend/src/server/files-export.ts"
	node, nodeErr := exec.LookPath("node")

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
		files        bool
	}{
		{"without files", []CapabilityID{CapabilityCore, CapabilityIdentity}, false},
		{"with files", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityFiles}, true},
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
				assertPathPresence(t, destination, path, test.files)
			}
			assertPathPresence(t, destination, server, test.files)

			coreScopes, err := os.ReadFile(filepath.Join(destination, "frontend/src/settings/core-scopes.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(coreScopes), "id: 'files'") {
				t.Fatal("core-scopes still declares the files scope placeholder")
			}

			if test.files {
				exportRoute, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(routes[0])))
				if err != nil {
					t.Fatal(err)
				}
				source := string(exportRoute)
				for _, want := range []string{
					"import { defineSettingsScope, defineSettingsPage } from '../../../../../settings/types'",
					"export const settingsScope = defineSettingsScope",
					"export const settings = defineSettingsPage",
					"id: 'files'",
					"id: 'filesExport'",
					"feature: 'files'",
					"exports:create",
				} {
					if !strings.Contains(source, want) {
						t.Errorf("files export route missing %q", want)
					}
				}
				downloadRoute, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(routes[1])))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(downloadRoute), "hidden: true") ||
					!strings.Contains(string(downloadRoute), "exports:create") {
					t.Error("files export download route lost hidden or gate metadata")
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
				hasFilesScope := strings.Contains(string(manifest), `"id": "files"`)
				if hasFilesScope != test.files {
					t.Errorf("generated manifest has files scope = %t, want %t", hasFilesScope, test.files)
				}
				hasFilesPage := strings.Contains(string(manifest), `"id": "filesExport"`)
				if hasFilesPage != test.files {
					t.Errorf("generated manifest has files export page = %t, want %t", hasFilesPage, test.files)
				}
			}
		})
	}
}
