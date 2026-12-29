package scaffold

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestGeneratedAccessibilitySmokeRejectsUnsafeConfiguration(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	destination := filepath.Join(t.TempDir(), "app")
	input := validInput(destination)
	input.Capabilities = append(input.Capabilities, CapabilityAI)
	if err := Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	runner := filepath.Join(destination, "frontend", "accessibility-smoke.mjs")
	for _, tc := range []struct {
		name string
		env  []string
		want string
	}{
		{"missing credentials", []string{}, "A11Y_BASE_URL, A11Y_EMAIL, and A11Y_PASSWORD are required"},
		{"insecure origin", []string{"A11Y_BASE_URL=http://example.com", "A11Y_EMAIL=user@example.com", "A11Y_PASSWORD=secret"}, "A11Y_BASE_URL must be an HTTPS origin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(node, runner)
			cmd.Env = tc.env
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tc.want) {
				t.Fatalf("runner output = %q, error = %v; want rejection containing %q", output, err, tc.want)
			}
		})
	}
}

func TestGeneratedAccessibilitySmokeRequiresWorkspaceHome(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	for _, variant := range []struct {
		name         string
		capabilities []CapabilityID
	}{
		{"minimal", []CapabilityID{CapabilityCore, CapabilityIdentity}},
		{"clients", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}},
	} {
		t.Run(variant.name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = variant.capabilities
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			frontend := filepath.Join(destination, "frontend")
			modules := map[string]string{
				"playwright": `
let currentURL = 'http://localhost/login'
const page = {
  setDefaultTimeout() {},
  async goto(url) { currentURL = url },
  url() { return currentURL },
  locator(selector) {
    return {
      first() { return this },
      async waitFor() {
        if (selector === '#email') return
        const heading = process.env.SMOKE_HEADING
        if (selector === 'h1' || (selector === 'h1[data-workspace-home]' && heading === 'success')) return
        console.error('workspace heading not found')
        throw new Error('workspace heading not found')
      },
    }
  },
  async addScriptTag() {},
  async evaluate(fn) { return fn.toString().includes('axe.run') ? [] : false },
  async setViewportSize() {},
  async waitForSelector(selector) {
    if (selector !== 'form:has(#email) button[type="submit"]:enabled') throw new Error('unexpected readiness check')
    this.ready = true
  },
  async fill() { if (!this.ready) throw new Error('login not ready') },
  async click() { currentURL = 'http://localhost/workspaces/test' },
  async waitForURL(predicate) {
    if (!predicate(new URL(currentURL))) throw new Error('unexpected workspace URL')
  },
}
export const chromium = {
  async launch() {
    return {
      async newContext() {
        return {
          async newPage() { return page },
          on() {},
          async route() {},
          async routeWebSocket() {},
          async newCDPSession() { return { async send() {}, on() {} } },
        }
      },
      async close() {},
    }
  },
}
`,
				"axe-core": `export default { source: '' }`,
			}
			for name, source := range modules {
				dir := filepath.Join(frontend, "node_modules", name)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module","main":"index.js"}`), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			for _, tc := range []struct {
				heading string
				success bool
			}{
				{"success", true},
				{"signed-out", false},
				{"forbidden", false},
			} {
				t.Run(tc.heading, func(t *testing.T) {
					cmd := exec.Command(node, filepath.Join(frontend, "accessibility-smoke.mjs"))
					cmd.Env = append(os.Environ(), "A11Y_BASE_URL=http://localhost", "A11Y_EMAIL=user@example.com", "A11Y_"+"PASS"+"WORD=fixture-value-123", "SMOKE_HEADING="+tc.heading)
					output, err := cmd.CombinedOutput()
					passed := strings.Contains(string(output), "Login and workspace accessibility smoke passed")
					missingHeading := strings.Contains(string(output), "workspace heading not found")
					if (err == nil) != tc.success || passed != tc.success || missingHeading == tc.success ||
						!strings.Contains(string(output), "login: 0 critical/serious violations") {
						t.Fatalf("runner output = %q, error = %v; want success = %v", output, err, tc.success)
					}
				})
			}
		})
	}
}

func TestGeneratedCatalogRegistrationSelectsOneScheduleListAdapter(t *testing.T) {
	content, err := starter.ReadFile("starter/base/internal/appmodules/generated/modules.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}

	for _, selected := range supportedSelections() {
		hasCatalog := slices.Contains(selected, CapabilityCatalog)
		hasClientsCatalog := hasCatalog && slices.Contains(selected, CapabilityClients)
		data := templateDataFor(Input{Module: "example.com/test"}, selected)
		t.Run(selected.String(), func(t *testing.T) {
			destination := t.TempDir()
			if err := writeAsset(destination, "modules.go.tmpl", content, data, 0o640); err != nil {
				t.Fatal(err)
			}
			file := parseGeneratedGo(t, destination, "modules.go")

			wantCatalog := 0
			if hasCatalog {
				wantCatalog = 1
			}
			register := assertSelectorCalls(t, file, "catalog", "Register", wantCatalog)
			wantCatalogOnly, wantClientsCatalog := 0, 0
			if hasClientsCatalog {
				wantClientsCatalog = 1
			} else if hasCatalog {
				wantCatalogOnly = 1
			}
			catalogAdapter := assertSelectorCalls(t, file, "catalog", "NewScheduleListAdapter", wantCatalogOnly)
			clientsAdapter := assertSelectorCalls(t, file, "catalogclients", "NewScheduleListAdapter", wantClientsCatalog)
			if len(register) == 1 {
				adapter := catalogAdapter
				if len(clientsAdapter) == 1 {
					adapter = clientsAdapter
					compose := selectorCalls(file, "catalogclients", "Compose")
					if len(compose) == 1 && compose[0].Pos() > clientsAdapter[0].Pos() {
						t.Error("Clients+Catalog adapter is selected before its service is composed")
					}
				}
				if len(adapter) == 1 && adapter[0].Pos() > register[0].Pos() {
					t.Error("Catalog adapter is selected after Catalog registration")
				}
			}
		})
	}
}

func TestGenerateOnboardingCapability(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		selected := []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions}
		if enabled {
			selected = append(selected, CapabilityOnboarding)
		}
		destination := filepath.Join(t.TempDir(), "app")
		input := Input{Destination: destination, Name: "Test", Module: "example.com/test/app", RepositoryURL: "https://example.com/app", SecurityURL: "https://example.com/security", Maintainer: "@example", SourceURL: "https://example.com/template", Version: "0.1.0", Commit: strings.Repeat("a", 40), Capabilities: selected}
		if err := Generate(context.Background(), input); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"internal/clients/onboarding.go", "internal/transactions/onboarding.go", "frontend/src/components/ClientOnboardingChecklist.tsx", "internal/appmodules/clients/migrations/migrations/template_20200101000254_69eb01a2-29b6-46b2-8c12-2b7f1e3b0231_onboarding.sql"} {
			_, err := os.Stat(filepath.Join(destination, path))
			if enabled && err != nil {
				t.Fatalf("enabled: %s: %v", path, err)
			}
			if !enabled && !os.IsNotExist(err) {
				t.Fatalf("disabled: %s: %v", path, err)
			}
		}
	}
}

func TestGenerateCreatesIndependentServicesAndRecordsSelection(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	input := Input{
		Destination:   destination,
		Name:          "Ledger",
		Module:        "example.com/acme/ledger",
		RepositoryURL: "https://github.com/acme/ledger",
		SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
		Maintainer:    "@acme/platform",
		SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
		Version:       "0.1.0",
		Commit:        strings.Repeat("a", 40),
		Capabilities:  []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions},
	}
	if err := Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"go.mod", "cmd/server/main.go", "frontend/package.json", "frontend/package-lock.json",
		"frontend/.gitignore", "frontend/src/routes/__root.tsx", "frontend/src/routes/index.tsx",
		"Dockerfile.backend", "Dockerfile.frontend", "Dockerfile.edge", ".dockerignore", ".gitignore", "Caddyfile", "compose.yaml", "compose.egress.yaml",
		"capabilities/manifest.json", "template.lock", "VERSION", "CHANGELOG.md",
		".github/workflows/ci.yml", ".github/workflows/propose-release.yml", ".github/workflows/publish-release.yml",
		".release/authorize.py", ".release/dependency_update.py", ".release/proposal.py", ".release/publish.py", ".release/registry.sh", ".release/smoke.sh",
	} {
		if _, err := os.Stat(filepath.Join(destination, path)); err != nil {
			t.Errorf("generated file %s: %v", path, err)
		}
	}
	for _, path := range []string{
		"internal/web",
		"templates",
		"cmd/template-init",
		"cmd/bootstrap-admin",
		"cmd/dbtool",
		"cmd/demo",
		"cmd/maintain",
		"Dockerfile.assistant-worker",
		"compose.ai.yaml",
		"compose.ai-services.yaml",
		"go.work",
		"internal/appmodules/root",
		"internal/appmodules/rootweb",
		"internal/platform/database/migrate_embedded.go",
		"internal/platform/database/migrations",
		"internal/platform/database/migration_reviews.json",
	} {
		if _, err := os.Stat(filepath.Join(destination, path)); !os.IsNotExist(err) {
			t.Errorf("legacy or cross-service path %s exists", path)
		}
	}

	manifest, err := os.ReadFile(filepath.Join(destination, "capabilities/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var selected []string
	if err := json.Unmarshal(manifest, &selected); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(selected, ","), "Core,Identity,Agent,Clients,Transactions"; got != want {
		t.Fatalf("capabilities = %s, want %s", got, want)
	}
	lock, err := os.ReadFile(filepath.Join(destination, "template.lock"))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{input.SourceURL, input.Version, input.Commit} {
		if !strings.Contains(string(lock), value) {
			t.Errorf("template.lock missing provenance %q", value)
		}
	}
	for path, want := range map[string]string{
		"internal/mcpserver/server.go":       `Name: "ledger"`,
		"internal/platform/config/config.go": `valueOrDefault(lookup, "OTEL_SERVICE_NAME", "ledger")`,
		"frontend/src/routes/__root.tsx":     `title: "Ledger"`,
	} {
		content, err := os.ReadFile(filepath.Join(destination, path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !strings.Contains(string(content), want) {
			t.Errorf("%s does not contain generated identity %q", path, want)
		}
		if strings.Contains(string(content), "dynamis-code-apps-template") || strings.Contains(string(content), "Cue Ledger") {
			t.Errorf("%s retains template identity", path)
		}
	}
}

func TestGenerateAIIncludesWorkerDeployment(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	input := validInput(destination)
	input.Capabilities = append(input.Capabilities, CapabilityAI)
	if err := Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"Dockerfile.assistant-worker", "compose.ai.yaml", "compose.ai-services.yaml", "cmd/assistant-worker/main.go",
		"deploy/ai/temporal-schema.sh", "deploy/ai/temporal-namespace.sh", "deploy/ai/temporal-dynamicconfig.yaml",
	} {
		if _, err := os.Stat(filepath.Join(destination, path)); err != nil {
			t.Errorf("AI deployment file %s: %v", path, err)
		}
	}
	replay, err := os.ReadFile(filepath.Join(destination, "internal/assistant/auto_replay_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(replay), "SaveProviderPrivacy") {
		t.Error("generated AI replay test does not seed provider privacy")
	}
}

func TestGenerateComposesOnlySelectedBackendModules(t *testing.T) {
	capabilityTrees := []struct {
		id   CapabilityID
		tree string
	}{
		{CapabilityAgent, "starter/capabilities/agent/app"},
		{CapabilityFiles, "starter/capabilities/files/app"},
		{CapabilityClients, "starter/capabilities/clients/app"},
		{CapabilityCustomerGrants, "starter/capabilities/customer-grants/app"},
		{CapabilityCatalog, "starter/capabilities/catalog/app"},
		{CapabilityGroupSessions, "starter/capabilities/group-sessions/app"},
		{CapabilityTransactions, "starter/capabilities/transactions/app"},
		{CapabilityOnboarding, "starter/capabilities/onboarding/app"},
		{CapabilityFinance, "starter/capabilities/finance/app"},
		{CapabilityInventory, "starter/capabilities/inventory/app"},
		{CapabilityAI, "starter/capabilities/ai/app"},
	}
	compositionTrees := []struct {
		requires []CapabilityID
		tree     string
	}{
		{[]CapabilityID{CapabilityCustomerGrants, CapabilityGroupSessions}, "starter/compositions/customer-grants-group-sessions/app"},
		{[]CapabilityID{CapabilityOnboarding, CapabilityTransactions}, "starter/compositions/onboarding-transactions/app"},
		{[]CapabilityID{CapabilityClients, CapabilityFiles}, "starter/compositions/clients-files/app"},
		{[]CapabilityID{CapabilityClients, CapabilityCatalog}, "starter/compositions/clients-catalog/app"},
		{[]CapabilityID{CapabilityAgent, CapabilityClients}, "starter/compositions/agent-clients/app"},
		{[]CapabilityID{CapabilityAgent, CapabilityTransactions}, "starter/compositions/agent-transactions/app"},
	}
	flags := []struct {
		id      CapabilityID
		enabled func(templateData) bool
	}{
		{CapabilityAgent, func(data templateData) bool { return data.Agent }},
		{CapabilityFiles, func(data templateData) bool { return data.Files }},
		{CapabilityClients, func(data templateData) bool { return data.Clients }},
		{CapabilityCustomerGrants, func(data templateData) bool { return data.CustomerGrants }},
		{CapabilityCatalog, func(data templateData) bool { return data.Catalog }},
		{CapabilityGroupSessions, func(data templateData) bool { return data.GroupSessions }},
		{CapabilityTransactions, func(data templateData) bool { return data.Transactions }},
		{CapabilityOnboarding, func(data templateData) bool { return data.Onboarding }},
		{CapabilityFinance, func(data templateData) bool { return data.Finance }},
		{CapabilityInventory, func(data templateData) bool { return data.Inventory }},
		{CapabilityAI, func(data templateData) bool { return data.AI }},
	}

	t.Run("composition model", func(t *testing.T) {
		for _, selected := range supportedSelections() {
			t.Run(selected.String(), func(t *testing.T) {
				data := templateDataFor(Input{}, selected)
				for _, flag := range flags {
					if got, want := flag.enabled(data), slices.Contains(selected, flag.id); got != want {
						t.Errorf("template flag %s = %t, want %t", flag.id, got, want)
					}
				}

				trees := assetTreesFor(selected)
				wantCount := 0
				for _, capability := range capabilityTrees {
					want := slices.Contains(selected, capability.id)
					if got := slices.Contains(trees, capability.tree); got != want {
						t.Errorf("asset tree %s present = %t, want %t", capability.tree, got, want)
					}
					if want {
						wantCount++
					}
				}
				for _, composition := range compositionTrees {
					want := true
					for _, id := range composition.requires {
						want = want && slices.Contains(selected, id)
					}
					if got := slices.Contains(trees, composition.tree); got != want {
						t.Errorf("composition tree %s present = %t, want %t", composition.tree, got, want)
					}
					if want {
						wantCount++
					}
				}
				if len(trees) != wantCount {
					t.Errorf("asset trees = %v, want %d selected trees", trees, wantCount)
				}
			})
		}
	})

	t.Run("representative profiles", func(t *testing.T) {
		profiles := []struct {
			name         string
			capabilities []CapabilityID
		}{
			{"minimal", []CapabilityID{CapabilityCore, CapabilityIdentity}},
			{"clients", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}},
			{"catalog", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityCatalog}},
			{"clients-catalog", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog}},
			{"files-clients", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityFiles, CapabilityClients}},
			{"full", []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityFiles, CapabilityClients, CapabilityCustomerGrants, CapabilityCatalog, CapabilityGroupSessions, CapabilityTransactions, CapabilityOnboarding, CapabilityFinance, CapabilityInventory, CapabilityAI}},
		}
		for _, profile := range profiles {
			t.Run(profile.name, func(t *testing.T) {
				selected, err := resolve(profile.capabilities)
				if err != nil {
					t.Fatal(err)
				}
				destination := filepath.Join(t.TempDir(), profile.name)
				input := validInput(destination)
				input.Capabilities = selected
				if err := Generate(context.Background(), input); err != nil {
					t.Fatal(err)
				}
				assertProfileComposition(t, destination, input.Module, selected)
				if slices.Contains(selected, CapabilityFinance) {
					for _, path := range []string{"frontend/src/components/ResponsiveTable.tsx", "frontend/src/components/responsive-table.css"} {
						want, err := os.ReadFile(filepath.Join("..", "..", path))
						if err != nil {
							t.Fatal(err)
						}
						got, err := os.ReadFile(filepath.Join(destination, path))
						if err != nil {
							t.Fatal(err)
						}
						if !slices.Equal(got, want) {
							t.Errorf("generated %s differs from the main app", path)
						}
					}
				}

				for _, configAsset := range []struct {
					id   CapabilityID
					path string
					base bool
				}{
					{CapabilityCore, "internal/platform/config/config.go", true},
					{CapabilityAgent, "internal/platform/config/agent_config.go", false},
					{CapabilityFiles, "internal/platform/config/files_config.go", false},
					{CapabilityClients, "internal/platform/config/clients_config.go", false},
				} {
					assertPathPresence(t, destination, configAsset.path, configAsset.base || slices.Contains(selected, configAsset.id))
				}
				assertPathPresence(t, destination, "internal/platform/config/root_config.go", false)

				for _, asset := range []struct {
					requires []CapabilityID
					path     string
					always   bool
				}{
					{path: "internal/appmodules/base", always: true},
					{requires: []CapabilityID{CapabilityIdentity}, path: "internal/identity", always: true},
					{path: "internal/appmodules/core", always: true},
					{path: "internal/bootstrap", always: true},
					{path: "internal/platform/database", always: true},
					{path: "internal/httpapi", always: true},
					{requires: []CapabilityID{CapabilityAgent}, path: "internal/appmodules/agent"},
					{requires: []CapabilityID{CapabilityFiles}, path: "internal/appmodules/files"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/appmodules/clients"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "internal/appmodules/catalog"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "internal/scheduling/catalog"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/appmodules/transactions"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/appmodules/finance"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/finance"},
					{requires: []CapabilityID{CapabilityInventory}, path: "internal/inventory"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/uiapi/finance_accounts.go"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/uiapi/finance_position.go"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/uiapi/finance_closing.go"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/uiapi/finance_comparison.go"},
					{requires: []CapabilityID{CapabilityFinance}, path: "internal/uiapi/finance_obligations.go"},
					{requires: []CapabilityID{CapabilityFinance}, path: "frontend/src/routes/workspaces/$workspaceId/finance/accounts/index.tsx"},
					{requires: []CapabilityID{CapabilityFinance}, path: "frontend/src/routes/workspaces/$workspaceId/finance/position.tsx"},
					{requires: []CapabilityID{CapabilityFinance}, path: "frontend/src/routes/workspaces/$workspaceId/finance/closing.tsx"},
					{requires: []CapabilityID{CapabilityFinance}, path: "frontend/src/routes/workspaces/$workspaceId/finance/comparison.tsx"},
					{requires: []CapabilityID{CapabilityFinance}, path: "frontend/src/routes/workspaces/$workspaceId/finance/obligations.tsx"},
					{requires: []CapabilityID{CapabilityAgent}, path: "internal/mcpserver"},
					{requires: []CapabilityID{CapabilityFiles}, path: "internal/files"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/clients"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/engagement"},
					{requires: []CapabilityID{CapabilityAgent}, path: "internal/appctl"},
					{requires: []CapabilityID{CapabilityAgent}, path: "cmd/appctl/main.go"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "internal/catalog"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/transactions"},
					{path: "internal/scheduling", always: true},
					{path: "internal/jobs", always: true},
					{path: "internal/webhooks", always: true},
					{path: "internal/portability", always: true},
					{path: "internal/workspaceemail", always: true},
					{path: "api/modules/core.json", always: true},
					{requires: []CapabilityID{CapabilityFiles}, path: "api/modules/files.json"},
					{requires: []CapabilityID{CapabilityClients}, path: "api/modules/clients.json"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "api/modules/catalog.json"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "api/modules/transactions.json"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/workspaceai"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/appmodules/ai"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/appmodules/ai/migrations"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/uiapi/ai_settings.go"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/platform/config/ai_config.go"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/assistant/provider/fake.go"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/assistant/worker/workflow.go"},
					{requires: []CapabilityID{CapabilityAI}, path: "internal/assistant/verify/verify.go"},
					{requires: []CapabilityID{CapabilityAI}, path: "cmd/assistant-verify/main.go"},
					{requires: []CapabilityID{CapabilityFiles}, path: "internal/httpapi/files"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/httpapi/clients"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "internal/httpapi/catalog"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/httpapi/transactions"},
					{path: "internal/appmodules/core/migrations", always: true},
					{requires: []CapabilityID{CapabilityFiles}, path: "internal/appmodules/files/migrations"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/appmodules/clients/migrations"},
					{requires: []CapabilityID{CapabilityCatalog}, path: "internal/appmodules/catalog/migrations"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/appmodules/transactions/migrations"},
					{requires: []CapabilityID{CapabilityClients, CapabilityFiles}, path: "internal/appmodules/files/clients_engagement.go"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/appmodules/agent/clients.go"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/appmodules/agent/transactions.go"},
					{requires: []CapabilityID{CapabilityClients}, path: "internal/mcpserver/clients.go"},
					{requires: []CapabilityID{CapabilityTransactions}, path: "internal/mcpserver/transactions.go"},
					{requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, path: "api/modules/clients_catalog.json"},
					{requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, path: "internal/appmodules/catalog/clients"},
					{requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, path: "internal/appmodules/catalog/clients/migrations"},
					{requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, path: "internal/httpapi/catalog/clients"},
					{requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, path: "internal/scheduling/catalog/clients"},
				} {
					want := asset.always
					if !want {
						want = true
						for _, id := range asset.requires {
							want = want && slices.Contains(selected, id)
						}
					}
					assertPathPresence(t, destination, asset.path, want)
				}
			})
		}
	})
}

func assertPathPresence(t *testing.T, destination, relative string, want bool) {
	t.Helper()
	_, err := os.Stat(filepath.Join(destination, filepath.FromSlash(relative)))
	if want && err != nil {
		t.Errorf("missing generated path %s: %v", relative, err)
	}
	if !want && !os.IsNotExist(err) {
		t.Errorf("unexpected generated path %s: %v", relative, err)
	}
}

func parseGeneratedGo(t *testing.T, destination, relative string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(destination, filepath.FromSlash(relative)), nil, parser.AllErrors)
	if err != nil {
		t.Fatalf("parse generated %s: %v", relative, err)
	}
	return file
}

func selectorCalls(file *ast.File, pkg, name string) []*ast.CallExpr {
	var calls []*ast.CallExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok || ident.Name != pkg || selector.Sel.Name != name {
			return true
		}
		calls = append(calls, call)
		return true
	})
	return calls
}

func assertSelectorCalls(t *testing.T, file *ast.File, pkg, name string, want int) []*ast.CallExpr {
	t.Helper()
	calls := selectorCalls(file, pkg, name)
	if len(calls) != want {
		t.Errorf("calls to %s.%s = %d, want %d", pkg, name, len(calls), want)
	}
	return calls
}

func assertProfileComposition(t *testing.T, destination, module string, selected selection) {
	t.Helper()
	has := func(id CapabilityID) bool { return slices.Contains(selected, id) }
	wantCount := func(enabled bool) int {
		if enabled {
			return 1
		}
		return 0
	}

	mainFile := parseGeneratedGo(t, destination, "cmd/server/main.go")
	assertSelectorCalls(t, mainFile, "config", "LoadSharedFrom", 1)
	for _, loader := range []struct {
		id   CapabilityID
		name string
	}{
		{CapabilityAgent, "LoadAgentFrom"},
		{CapabilityFiles, "LoadFilesFrom"},
		{CapabilityClients, "LoadClientsFrom"},
		{CapabilityAI, "LoadAIFrom"},
	} {
		calls := assertSelectorCalls(t, mainFile, "config", loader.name, wantCount(has(loader.id)))
		if loader.id == CapabilityAgent && len(calls) == 1 {
			if len(calls[0].Args) != 2 {
				t.Errorf("config.LoadAgentFrom arguments = %d, want 2", len(calls[0].Args))
			} else if selector, ok := calls[0].Args[1].(*ast.SelectorExpr); !ok || selector.Sel.Name != "PublicURL" {
				t.Errorf("config.LoadAgentFrom does not receive shared PublicURL")
			}
		}
	}
	for _, name := range []string{"LoadRootFrom", "LoadFrom", "Load"} {
		assertSelectorCalls(t, mainFile, "config", name, 0)
	}

	modulesFile := parseGeneratedGo(t, destination, "internal/appmodules/generated/modules.go")
	imports := make(map[string]bool, len(modulesFile.Imports))
	for _, spec := range modulesFile.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("generated import path %s: %v", spec.Path.Value, err)
		}
		imports[path] = true
	}
	for _, dependency := range []struct {
		id   CapabilityID
		path string
	}{
		{CapabilityAgent, "/internal/appmodules/agent"},
		{CapabilityFiles, "/internal/appmodules/files"},
		{CapabilityClients, "/internal/appmodules/clients"},
		{CapabilityCatalog, "/internal/appmodules/catalog"},
		{CapabilityTransactions, "/internal/appmodules/transactions"},
		{CapabilityFinance, "/internal/appmodules/finance"},
		{CapabilityInventory, "/internal/appmodules/inventory/migrations"},
		{CapabilityInventory, "/internal/inventory"},
		{CapabilityAI, "/internal/appmodules/ai"},
	} {
		if got, want := imports[module+dependency.path], has(dependency.id); got != want {
			t.Errorf("import %s present = %t, want %t", dependency.path, got, want)
		}
	}
	hasClientsCatalog := has(CapabilityClients) && has(CapabilityCatalog)
	if got, want := imports[module+"/internal/appmodules/catalog/clients"], hasClientsCatalog; got != want {
		t.Errorf("Clients/Catalog import present = %t, want %t", got, want)
	}

	assertSelectorCalls(t, modulesFile, "agent", "Compose", wantCount(has(CapabilityAgent)))
	assertSelectorCalls(t, modulesFile, "agent", "Register", wantCount(has(CapabilityAgent)))
	assertSelectorCalls(t, modulesFile, "agent", "ComposeClients", wantCount(has(CapabilityClients)))
	assertSelectorCalls(t, modulesFile, "agent", "ComposeTransactions", wantCount(has(CapabilityTransactions)))
	assertSelectorCalls(t, modulesFile, "files", "Compose", wantCount(has(CapabilityFiles)))
	assertSelectorCalls(t, modulesFile, "files", "AttachEngagement", wantCount(has(CapabilityClients) && has(CapabilityFiles)))
	assertSelectorCalls(t, modulesFile, "clients", "Compose", wantCount(has(CapabilityClients)))
	assertSelectorCalls(t, modulesFile, "catalog", "Register", wantCount(has(CapabilityCatalog)))
	assertSelectorCalls(t, modulesFile, "catalog", "NewScheduleListAdapter", wantCount(has(CapabilityCatalog) && !has(CapabilityClients)))
	assertSelectorCalls(t, modulesFile, "catalogclients", "Compose", wantCount(hasClientsCatalog))
	assertSelectorCalls(t, modulesFile, "catalogclients", "NewScheduleListAdapter", wantCount(hasClientsCatalog))
	assertSelectorCalls(t, modulesFile, "catalogclientmigrations", "Migrations", wantCount(hasClientsCatalog))
	assertSelectorCalls(t, modulesFile, "ai", "Compose", wantCount(has(CapabilityAI)))
	assertSelectorCalls(t, modulesFile, "aimigrations", "Migrations", wantCount(has(CapabilityAI)))
	assertSelectorCalls(t, modulesFile, "uiapi", "WithAI", wantCount(has(CapabilityAI)))

	if has(CapabilityAgent) {
		compose := selectorCalls(modulesFile, "agent", "Compose")
		register := selectorCalls(modulesFile, "agent", "Register")
		if len(compose) == 1 && len(register) == 1 {
			if register[0].Pos() <= compose[0].Pos() {
				t.Error("Agent registration occurs before its base service")
			}
			cursor := compose[0].Pos()
			for _, adapter := range []struct {
				id   CapabilityID
				name string
			}{
				{CapabilityClients, "ComposeClients"},
				{CapabilityTransactions, "ComposeTransactions"},
			} {
				if !has(adapter.id) {
					continue
				}
				calls := selectorCalls(modulesFile, "agent", adapter.name)
				if len(calls) == 1 {
					if calls[0].Pos() <= cursor || calls[0].Pos() >= register[0].Pos() {
						t.Errorf("agent.%s is outside the Agent composition/registration order", adapter.name)
					}
					cursor = calls[0].Pos()
				}
			}
		}
	}
	if has(CapabilityCatalog) {
		register := selectorCalls(modulesFile, "catalog", "Register")
		adapterPkg, adapterName := "catalog", "NewScheduleListAdapter"
		if hasClientsCatalog {
			adapterPkg = "catalogclients"
		}
		adapter := selectorCalls(modulesFile, adapterPkg, adapterName)
		if len(register) == 1 && len(adapter) == 1 {
			if adapter[0].Pos() > register[0].Pos() {
				t.Error("Catalog schedule adapter is selected after Catalog registration")
			}
			if hasClientsCatalog {
				compose := selectorCalls(modulesFile, "catalogclients", "Compose")
				if len(compose) == 1 && compose[0].Pos() > adapter[0].Pos() {
					t.Error("Clients/Catalog adapter is selected before its service is composed")
				}
			}
		}
	}
}

func TestGenerateOmitsOptionalCapabilityFilesAndReferences(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "core")
	if err := Generate(context.Background(), validInput(destination)); err != nil {
		t.Fatal(err)
	}

	omittedPaths := []string{
		"cmd/appctl",
		"internal/appctl",
		"internal/appmodules/agent",
		"internal/appmodules/files",
		"internal/appmodules/clients",
		"internal/appmodules/catalog",
		"internal/appmodules/transactions",
		"internal/appmodules/finance",
		"internal/finance",
		"internal/uiapi/finance_accounts.go",
		"frontend/src/routes/workspaces/$workspaceId/finance/accounts",
		"internal/appmodules/ai",
		"internal/workspaceai",
		"internal/mcpserver",
		"internal/files",
		"internal/clients",
		"internal/catalog",
		"internal/engagement",
		"internal/intake",
		"internal/transactions",
		"internal/scheduling/catalog",
		"internal/httpapi/files",
		"internal/httpapi/clients",
		"internal/httpapi/catalog",
		"internal/httpapi/transactions",
		"internal/notifications",
		"internal/platform/config/agent_config.go",
		"internal/platform/config/files_config.go",
		"internal/platform/config/clients_config.go",
		"internal/platform/config/ai_config.go",
		"internal/platform/config/root_config.go",
		"internal/platform/database/migrate_embedded.go",
		"internal/platform/database/migrations",
		"internal/appmodules/root",
		"internal/appmodules/rootweb",
		"internal/web",
	}
	for _, relative := range omittedPaths {
		path := filepath.Join(destination, filepath.FromSlash(relative))
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("omitted asset %s exists: %v", relative, err)
		}
	}

	configPath := filepath.Join(destination, "internal", "platform", "config", "config.go")
	configAST, configErr := parser.ParseFile(token.NewFileSet(), configPath, nil, 0)
	if configErr != nil {
		t.Fatal(configErr)
	}
	foundSharedConfig := false
	for _, declaration := range configAST.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			continue
		}
		for _, spec := range group.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok || typeSpec.Name.Name != "Config" {
				continue
			}
			shared, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			foundSharedConfig = true
			for _, field := range shared.Fields.List {
				for _, name := range field.Names {
					if slices.Contains([]string{"MCP", "Storage", "ClientFieldsMaxPerWorkspace"}, name.Name) {
						t.Errorf("shared Config retains optional field %s", name.Name)
					}
				}
			}
		}
	}
	if !foundSharedConfig {
		t.Fatal("shared config asset has no Config struct")
	}
	sharedConfig, configErr := os.ReadFile(configPath)
	if configErr != nil {
		t.Fatal(configErr)
	}
	for _, optionalEnv := range []string{"MCP_OAUTH_ENABLED", "STORAGE_DRIVER", "CLIENT_FIELDS_MAX_PER_WORKSPACE", "AI_ACTIVATION_VERIFIED"} {
		if strings.Contains(string(sharedConfig), optionalEnv) {
			t.Errorf("shared config retains optional environment reference %s", optionalEnv)
		}
	}

	for _, schema := range []string{"files", "clients", "catalog", "transactions", "clients_catalog"} {
		path := filepath.Join(destination, "api", "modules", schema+".json")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("omitted API schema %s exists: %v", schema, err)
		}
	}

	optionalImports := []string{
		"/internal/appmodules/agent",
		"/internal/appmodules/files",
		"/internal/appmodules/clients",
		"/internal/appmodules/catalog",
		"/internal/appmodules/transactions",
		"/internal/appmodules/ai",
		"/internal/workspaceai",
		"/internal/mcpserver",
		"/internal/files",
		"/internal/clients",
		"/internal/catalog",
		"/internal/engagement",
		"/internal/intake",
		"/internal/transactions",
		"/internal/scheduling/catalog",
		"/internal/httpapi/files",
		"/internal/httpapi/clients",
		"/internal/httpapi/catalog",
		"/internal/httpapi/transactions",
		"/internal/notifications",
	}
	err := filepath.WalkDir(destination, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			for _, prefix := range optionalImports {
				if strings.Contains(importPath, prefix) {
					t.Errorf("omitted import %q remains in %s", importPath, path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var coreSchema struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	content, err := os.ReadFile(filepath.Join(destination, "api", "modules", "core.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, &coreSchema); err != nil {
		t.Fatal(err)
	}
	optionalRoutes := []string{
		"/api/v1/workspaces/{workspaceId}/files",
		"/api/v1/workspaces/{workspaceId}/clients",
		"/api/v1/workspaces/{workspaceId}/catalog",
		"/api/v1/workspaces/{workspaceId}/transactions",
		"/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings",
	}
	for path := range coreSchema.Paths {
		for _, prefix := range optionalRoutes {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				t.Errorf("omitted route %s remains in Core schema", path)
			}
		}
	}
}

func TestGenerateRejectsInvalidSelectionBeforeCreatingOutput(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	input := validInput(destination)
	input.Capabilities = []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityClients}
	if err := Generate(context.Background(), input); err == nil {
		t.Fatal("Generate accepted Clients without Agent")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("invalid generation created output: %v", err)
	}
}

func TestGenerateNeverOverwritesExistingOutput(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	if err := os.Mkdir(destination, 0o750); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(destination, "customized")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Generate(context.Background(), validInput(destination)); err == nil {
		t.Fatal("Generate accepted an existing destination")
	}
	got, err := os.ReadFile(marker)
	if err != nil || string(got) != "keep" {
		t.Fatalf("existing file changed: %q, %v", got, err)
	}
}

func validInput(destination string) Input {
	return Input{
		Destination:   destination,
		Name:          "Ledger",
		Module:        "example.com/acme/ledger",
		RepositoryURL: "https://github.com/acme/ledger",
		SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
		Maintainer:    "@acme/platform",
		SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
		Version:       "0.1.0",
		Commit:        strings.Repeat("a", 40),
		Capabilities:  []CapabilityID{CapabilityCore, CapabilityIdentity},
	}
}
