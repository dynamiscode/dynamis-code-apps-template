package scaffold

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

type settingsPage struct {
	ID     string `json:"id"`
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Hidden bool   `json:"hidden"`
}

type settingsScope struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

var (
	featureSettingsFiles = map[CapabilityID][]string{
		CapabilityClients: {
			"clients/index.tsx",
			"client-fields.tsx",
			"engagement-stages.tsx",
			"intake.tsx",
			"reply-sources.tsx",
		},
		CapabilityGroupSessions: {
			"client-followups.tsx",
		},
		CapabilityTransactions: {
			"transactions/index.tsx",
			"transactions/categories.tsx",
			"transactions/payment-methods.tsx",
		},
		CapabilityFinance: {
			"finance/index.tsx",
			"receivable-reminders.tsx",
			"stripe.tsx",
		},
		CapabilityFiles: {
			"files/export.tsx",
			"files/export_.$fileId.download.tsx",
		},
		CapabilityAI: {
			"ai.tsx",
			"ai.exceptions.test.mjs",
		},
	}
	featureSettingsServer = map[CapabilityID][]string{
		CapabilityClients: {
			"client-fields.ts",
			"intake-settings.ts",
			"reply-sources.ts",
		},
		CapabilityGroupSessions: {
			"follow-ups.ts",
		},
		CapabilityTransactions: {
			"expense-categories.ts",
			"payment-methods.ts",
			"transaction-settings.ts",
		},
		CapabilityFinance: {
			"receivable-reminders.ts",
			"stripe.ts",
		},
		CapabilityFiles: {
			"files-export.ts",
		},
		CapabilityAI: {
			"ai-settings.ts",
		},
	}
	featureSettingsPages = map[CapabilityID][]settingsPage{
		CapabilityClients: {
			{ID: "engagementStages", Scope: "clients", Path: "/workspaces/$workspaceId/settings/engagement-stages"},
			{ID: "clientFields", Scope: "clients", Path: "/workspaces/$workspaceId/settings/client-fields"},
			{ID: "intake", Scope: "clients", Path: "/workspaces/$workspaceId/settings/intake"},
			{ID: "replySources", Scope: "clients", Path: "/workspaces/$workspaceId/settings/reply-sources"},
		},
		CapabilityGroupSessions: {
			{ID: "clientFollowups", Scope: "clients", Path: "/workspaces/$workspaceId/settings/client-followups"},
		},
		CapabilityTransactions: {
			{ID: "transactions", Scope: "transactions", Path: "/workspaces/$workspaceId/settings/transactions"},
			{ID: "expenseCategories", Scope: "transactions", Path: "/workspaces/$workspaceId/settings/transactions/categories"},
			{ID: "paymentMethods", Scope: "transactions", Path: "/workspaces/$workspaceId/settings/transactions/payment-methods"},
		},
		CapabilityFinance: {
			{ID: "stripe", Scope: "finance", Path: "/workspaces/$workspaceId/settings/stripe"},
			{ID: "receivableReminders", Scope: "finance", Path: "/workspaces/$workspaceId/settings/receivable-reminders"},
		},
		CapabilityFiles: {
			{ID: "filesExport", Scope: "files", Path: "/workspaces/$workspaceId/settings/files/export"},
			{ID: "filesExportDownload", Scope: "files", Path: "/workspaces/$workspaceId/settings/files/export/$fileId/download", Hidden: true},
		},
		CapabilityAI: {
			{ID: "ai", Scope: "ai", Path: "/workspaces/$workspaceId/settings/ai"},
		},
	}
	featureSettingsScopes = map[CapabilityID]settingsScope{
		CapabilityClients:      {ID: "clients", Path: "/workspaces/$workspaceId/settings/clients"},
		CapabilityTransactions: {ID: "transactions", Path: "/workspaces/$workspaceId/settings/transactions"},
		CapabilityFinance:      {ID: "finance", Path: "/workspaces/$workspaceId/settings/finance"},
		CapabilityFiles:        {ID: "files", Path: "/workspaces/$workspaceId/settings/files/export"},
		CapabilityAI:           {ID: "ai", Path: "/workspaces/$workspaceId/settings/ai"},
	}
	capabilityConditional = regexp.MustCompile(`\{\{-?\s*if\b[^}]*\.(?:Clients|Transactions|Finance|AI|Files|GroupSessions)\b`)
)

func TestSettingsScaffoldAssetsAreCapabilityClean(t *testing.T) {
	for _, root := range []string{"starter/capabilities", "starter/compositions"} {
		err := fs.WalkDir(starter, root, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() && entry.Name() == "settings-catalog.ts" {
				t.Errorf("capability asset tree contains legacy catalog %s", filePath)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	const baseSettings = "starter/base/frontend/src/routes/workspaces/$workspaceId/settings"
	baseFiles := map[string]bool{}
	err := fs.WalkDir(starter, baseSettings, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		content, err := fs.ReadFile(starter, filePath)
		if err != nil {
			return err
		}
		if capabilityConditional.Match(content) {
			t.Errorf("base settings template %s contains a capability conditional", filePath)
		}
		if strings.Contains(string(content), "settings-catalog") {
			t.Errorf("base settings template %s references the legacy settings catalog", filePath)
		}
		relative := strings.TrimPrefix(filePath, baseSettings+"/")
		relative = strings.TrimSuffix(relative, ".tmpl")
		baseFiles[relative] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, root := range []string{"starter/base/frontend/src/settings", "starter/base/frontend/src/components"} {
		err := fs.WalkDir(starter, root, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			if root == "starter/base/frontend/src/components" &&
				entry.Name() != "SettingsNav.tsx" && entry.Name() != "HubTabs.tsx" {
				return nil
			}
			content, err := fs.ReadFile(starter, filePath)
			if err != nil {
				return err
			}
			if capabilityConditional.Match(content) {
				t.Errorf("base settings file %s contains a capability conditional", filePath)
			}
			if strings.Contains(string(content), "settings-catalog") {
				t.Errorf("base settings file %s references the legacy settings catalog", filePath)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for capability, files := range featureSettingsFiles {
		for _, relative := range files {
			if baseFiles[relative] {
				t.Errorf("base settings routes still contain %s owned by %s", relative, capability)
			}
		}
	}
	for capability, files := range featureSettingsServer {
		for _, relative := range files {
			target := path.Join("starter/base/frontend/src/server", relative)
			if _, err := fs.Stat(starter, target); !os.IsNotExist(err) {
				t.Errorf("base server tree contains %s owned by %s", relative, capability)
			}
		}
	}
}

func TestSettingsCapabilityMatrix(t *testing.T) {
	const baseSettings = "starter/base/frontend/src/routes/workspaces/$workspaceId/settings"
	baseFiles := map[string]bool{}
	basePageCount := 0
	err := fs.WalkDir(starter, baseSettings, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative := strings.TrimPrefix(filePath, baseSettings+"/")
		relative = strings.TrimSuffix(relative, ".tmpl")
		baseFiles[relative] = true
		if relative != "index.tsx" && relative != "route.tsx" && !strings.HasSuffix(relative, "/route.tsx") {
			basePageCount++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	node, nodeErr := exec.LookPath("node")
	if nodeErr != nil {
		t.Log("node not found; skipping generated settings manifest checks")
	}

	for _, test := range []struct {
		name         string
		capabilities []CapabilityID
	}{
		{"base", []CapabilityID{CapabilityCore, CapabilityIdentity}},
		{"files", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityFiles}},
		{"ai", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAI}},
		{"clients", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}},
		{"clients-group-sessions", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog, CapabilityGroupSessions}},
		{"transactions", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions}},
		{"finance", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions, CapabilityFinance}},
		{"full", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityFiles, CapabilityClients, CapabilityCustomerGrants, CapabilityCatalog, CapabilityGroupSessions, CapabilityTransactions, CapabilityOnboarding, CapabilityFinance, CapabilityInventory, CapabilityAI}},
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

			expectedSettingsFiles := map[string]bool{}
			for relative := range baseFiles {
				expectedSettingsFiles[relative] = true
			}
			expectedFeaturePages := map[string]settingsPage{}
			expectedFeatureScopes := map[string]settingsScope{}
			for capability, files := range featureSettingsFiles {
				if !slices.Contains(selected, capability) {
					continue
				}
				for _, relative := range files {
					expectedSettingsFiles[relative] = true
				}
				for _, page := range featureSettingsPages[capability] {
					expectedFeaturePages[page.ID] = page
				}
				if scope, ok := featureSettingsScopes[capability]; ok {
					expectedFeatureScopes[scope.ID] = scope
				}
			}
			for capability, files := range featureSettingsServer {
				enabled := slices.Contains(selected, capability)
				for _, relative := range files {
					assertPathPresence(t, destination, "frontend/src/server/"+relative, enabled)
				}
			}
			assertPathPresence(t, destination, "frontend/src/server/engagement-stages.ts", true)
			assertPathPresence(t, destination, "internal/uiapi/clients_catalog_settings_routes.go", slices.Contains(selected, CapabilityClients) && slices.Contains(selected, CapabilityCatalog))

			settingsRoot := filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings")
			actualSettingsFiles := map[string]bool{}
			err = filepath.WalkDir(settingsRoot, func(filePath string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if entry.IsDir() {
					return nil
				}
				relative, err := filepath.Rel(settingsRoot, filePath)
				if err != nil {
					return err
				}
				actualSettingsFiles[filepath.ToSlash(relative)] = true
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !mapsEqual(expectedSettingsFiles, actualSettingsFiles) {
				t.Errorf("generated settings files = %v, want %v", sortedKeys(actualSettingsFiles), sortedKeys(expectedSettingsFiles))
			}

			if slices.Contains(selected, CapabilityClients) {
				// The finance overlay used to replace the catalog and drop reply sources.
				assertPathPresence(t, destination, "frontend/src/routes/workspaces/$workspaceId/settings/reply-sources.tsx", true)
			}

			err = filepath.WalkDir(filepath.Join(destination, "frontend/src"), func(filePath string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() && entry.Name() == "settings-catalog.ts" {
					t.Errorf("generated app contains legacy catalog %s", filePath)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			modules, err := os.ReadFile(filepath.Join(destination, "internal/appmodules/generated/modules.go"))
			if err != nil {
				t.Fatal(err)
			}
			for _, mount := range []struct {
				routeSet string
				enabled  bool
			}{
				{"ClientsSettingsRoutes", slices.Contains(selected, CapabilityClients)},
				{"GroupSessionsSettingsRoutes", slices.Contains(selected, CapabilityGroupSessions)},
				{"TransactionsSettingsRoutes", slices.Contains(selected, CapabilityTransactions)},
				{"FinanceSettingsRoutes", slices.Contains(selected, CapabilityFinance)},
				{"FilesSettingsRoutes", slices.Contains(selected, CapabilityFiles)},
				{"AISettingsRoutes", slices.Contains(selected, CapabilityAI)},
				{"ClientsCatalogSettingsRoutes", slices.Contains(selected, CapabilityClients) && slices.Contains(selected, CapabilityCatalog)},
			} {
				wired := strings.Contains(string(modules), "uiapi.WithSettingsRoutes(uiapi."+mount.routeSet+")")
				if wired != mount.enabled {
					t.Errorf("generated root wires %s = %t, want %t", mount.routeSet, wired, mount.enabled)
				}
			}

			if nodeErr != nil {
				return
			}
			manifestPath := filepath.Join(destination, "frontend/src/settings-manifest.gen.ts")
			staleManifest := "// stale settings manifest\n"
			if err := os.WriteFile(manifestPath, []byte(staleManifest), 0o644); err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(destination, "frontend", "scripts", "generate-settings-manifest.mjs")
			if output, err := exec.Command(node, script, "--root", destination, "--quiet").CombinedOutput(); err != nil {
				t.Fatalf("generate settings manifest: %v\n%s", err, output)
			}
			manifestSource, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(manifestSource) == staleManifest {
				t.Fatal("settings manifest generator did not replace the stale manifest")
			}
			pages, scopes := parseSettingsManifest(t, string(manifestSource))
			if got, want := len(pages), basePageCount+len(expectedFeaturePages); got != want {
				t.Errorf("manifest page count = %d, want %d (%d base + %d feature)", got, want, basePageCount, len(expectedFeaturePages))
			}
			actualFeaturePages := map[string]settingsPage{}
			for _, page := range pages {
				if _, ok := featureSettingsScopes[scopeCapability(page.Scope)]; ok {
					actualFeaturePages[page.ID] = page
				}
			}
			if !mapsEqual(expectedFeaturePages, actualFeaturePages) {
				t.Errorf("manifest feature pages = %v, want %v", actualFeaturePages, expectedFeaturePages)
			}
			actualFeatureScopes := map[string]settingsScope{}
			for _, scope := range scopes {
				for _, featureScope := range featureSettingsScopes {
					if scope.ID == featureScope.ID {
						actualFeatureScopes[scope.ID] = scope
					}
				}
			}
			if !mapsEqual(expectedFeatureScopes, actualFeatureScopes) {
				t.Errorf("manifest feature scopes = %v, want %v", actualFeatureScopes, expectedFeatureScopes)
			}

			routeTree := routeTreeForSettingsFiles(t, destination)
			if err := os.WriteFile(filepath.Join(destination, "frontend/src/routeTree.gen.ts"), []byte(routeTree), 0o644); err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command(node, script, "--root", destination, "--check", "--quiet").CombinedOutput(); err != nil {
				t.Fatalf("generated app settings manifest check failed: %v\n%s", err, output)
			}
		})
	}
}

func scopeCapability(scope string) CapabilityID {
	for capability, featureScope := range featureSettingsScopes {
		if featureScope.ID == scope {
			return capability
		}
	}
	return ""
}

func parseSettingsManifest(t *testing.T, source string) ([]settingsPage, []settingsScope) {
	t.Helper()
	pattern := regexp.MustCompile(`(?s)export const settingsPages: readonly SettingsPageMeta\[\] = (\[.*?\])\n\nexport const settingsScopes: readonly SettingsScopeMeta\[\] = (\[.*?\])\n\nexport const settingsPageById`)
	match := pattern.FindStringSubmatch(source)
	if match == nil {
		t.Fatalf("settings manifest missing page/scope arrays:\n%s", source)
	}
	var pages []settingsPage
	if err := json.Unmarshal([]byte(match[1]), &pages); err != nil {
		t.Fatalf("parse settings pages: %v", err)
	}
	var scopes []settingsScope
	if err := json.Unmarshal([]byte(match[2]), &scopes); err != nil {
		t.Fatalf("parse settings scopes: %v", err)
	}
	return pages, scopes
}

func routeTreeForSettingsFiles(t *testing.T, destination string) string {
	t.Helper()
	settingsRoot := filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/settings")
	var paths []string
	err := filepath.WalkDir(settingsRoot, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tsx") {
			return nil
		}
		relative, err := filepath.Rel(settingsRoot, filePath)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		relative = strings.TrimSuffix(relative, ".tsx")
		parts := []string{}
		for _, segment := range strings.Split(relative, "/") {
			for _, piece := range strings.Split(segment, ".") {
				if piece == "index" || piece == "" {
					continue
				}
				piece = strings.TrimSuffix(piece, "_")
				if piece != "" {
					parts = append(parts, piece)
				}
			}
		}
		paths = append(paths, "/workspaces/$workspaceId/settings/"+strings.Join(parts, "/"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	var builder strings.Builder
	builder.WriteString("export interface FileRoutesByTo {\n")
	for _, routePath := range paths {
		builder.WriteString("  '" + routePath + "': typeof XRoute\n")
	}
	builder.WriteString("}\n")
	return builder.String()
}

func mapsEqual[V comparable](left, right map[string]V) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if other, ok := right[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
