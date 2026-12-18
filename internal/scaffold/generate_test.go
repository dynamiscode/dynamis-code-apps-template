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
  async waitForFunction() {},
  async fill() {},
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
		data := templateData{
			Input:          Input{Module: "example.com/test"},
			Agent:          slices.Contains(selected, CapabilityAgent),
			Files:          slices.Contains(selected, CapabilityFiles),
			Clients:        slices.Contains(selected, CapabilityClients),
			CustomerGrants: slices.Contains(selected, CapabilityCustomerGrants),
			Catalog:        hasCatalog,
			GroupSessions:  slices.Contains(selected, CapabilityGroupSessions),
			Transactions:   slices.Contains(selected, CapabilityTransactions),
			Onboarding:     slices.Contains(selected, CapabilityOnboarding),
			Finance:        slices.Contains(selected, CapabilityFinance),
			Inventory:      slices.Contains(selected, CapabilityInventory),
		}

		data.AI = slices.Contains(selected, CapabilityAI)
		t.Run(selected.String(), func(t *testing.T) {
			destination := t.TempDir()
			if err := writeAsset(destination, "modules.go.tmpl", content, data); err != nil {
				t.Fatal(err)
			}
			source, err := os.ReadFile(filepath.Join(destination, "modules.go"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), "modules.go", source, parser.AllErrors); err != nil {
				t.Fatalf("rendered composition is not valid Go: %v\n%s", err, source)
			}

			composition := string(source)
			wantRegistrations := 0
			if hasCatalog {
				wantRegistrations = 1
			}
			if got := strings.Count(composition, "catalog.Register(baseServices, catalogServices, scheduleList)"); got != wantRegistrations {
				t.Errorf("Catalog registration count = %d, want %d", got, wantRegistrations)
			}

			wantAdapter := ""
			switch {
			case hasClientsCatalog:
				wantAdapter = "catalogclients.NewScheduleListAdapter(clientCatalogScheduling)"
			case hasCatalog:
				wantAdapter = "catalog.NewScheduleListAdapter(catalogServices.Scheduling)"
			}
			for _, adapter := range []string{
				"catalog.NewScheduleListAdapter(catalogServices.Scheduling)",
				"catalogclients.NewScheduleListAdapter(clientCatalogScheduling)",
			} {
				want := 0
				if adapter == wantAdapter {
					want = 1
				}
				if got := strings.Count(composition, adapter); got != want {
					t.Errorf("%s count = %d, want %d", adapter, got, want)
				}
			}
			if wantAdapter != "" {
				adapter := strings.Index(composition, wantAdapter)
				register := strings.Index(composition, "catalog.Register(")
				if adapter > register {
					t.Error("Catalog adapter is selected after Catalog registration")
				}
				if hasClientsCatalog && strings.Index(composition, "catalogclients.Compose(") > adapter {
					t.Error("Clients+Catalog adapter is selected before its service is composed")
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
		"Dockerfile.backend", "Dockerfile.frontend", "Dockerfile.edge", ".dockerignore", ".gitignore", "Caddyfile", "compose.yaml",
		"capabilities/manifest.json", "template.lock",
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
}
func TestGenerateComposesOnlySelectedBackendModules(t *testing.T) {
	for _, selected := range supportedSelections() {
		destination := filepath.Join(t.TempDir(), selected.String())
		input := validInput(destination)
		input.Capabilities = selected
		if err := Generate(context.Background(), input); err != nil {
			t.Fatalf("Generate(%s): %v", selected, err)
		}

		composition, err := os.ReadFile(filepath.Join(destination, "internal/appmodules/generated/modules.go"))
		if err != nil {
			t.Fatalf("composition for %s: %v", selected, err)
		}

		startup, err := os.ReadFile(filepath.Join(destination, "cmd/server/main.go"))
		if err != nil {
			t.Fatalf("startup for %s: %v", selected, err)
		}
		if !strings.Contains(string(startup), "config.LoadSharedFrom(os.LookupEnv)") {
			t.Errorf("%s does not load shared configuration", selected)
		}
		for _, loader := range []struct {
			id   CapabilityID
			call string
		}{
			{CapabilityAgent, "config.LoadAgentFrom"},
			{CapabilityFiles, "config.LoadFilesFrom"},
			{CapabilityClients, "config.LoadClientsFrom"},
		} {
			got := strings.Contains(string(startup), loader.call)
			want := slices.Contains(selected, loader.id)
			if got != want {
				t.Errorf("%s startup includes %s = %t, want %t", selected, loader.call, got, want)
			}
		}
		if strings.Contains(string(startup), "config.LoadRootFrom") ||
			strings.Contains(string(startup), "config.LoadFrom(") ||
			strings.Contains(string(startup), "config.Load()") {
			t.Errorf("%s startup references root-only configuration loading", selected)
		}
		if slices.Contains(selected, CapabilityAgent) && !strings.Contains(string(startup), "config.LoadAgentFrom(os.LookupEnv, cfg.PublicURL)") {
			t.Errorf("%s Agent loader does not receive shared PublicURL", selected)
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
			_, err := os.Stat(filepath.Join(destination, configAsset.path))
			want := configAsset.base || slices.Contains(selected, configAsset.id)
			if want && err != nil {
				t.Errorf("%s missing selected config asset %s: %v", selected, configAsset.path, err)
			}
			if !want && !os.IsNotExist(err) {
				t.Errorf("%s includes omitted config asset %s: %v", selected, configAsset.path, err)
			}
		}
		if _, err := os.Stat(filepath.Join(destination, "internal/platform/config/root_config.go")); !os.IsNotExist(err) {
			t.Errorf("%s includes root-only configuration aggregate: %v", selected, err)
		}
		for _, id := range []CapabilityID{
			CapabilityAgent, CapabilityFiles, CapabilityClients, CapabilityCatalog, CapabilityTransactions, CapabilityFinance, CapabilityInventory,
		} {
			modulePath := "appmodules/" + strings.ToLower(string(id))
			included := strings.Contains(string(composition), modulePath)
			expected := slices.Contains(selected, id)
			if included != expected {
				t.Errorf("%s composition includes %s = %t, want %t", selected, modulePath, included, expected)
			}
		}
		hasEngagementFiles := slices.Contains(selected, CapabilityClients) && slices.Contains(selected, CapabilityFiles)
		if hasEngagementFiles != strings.Contains(string(composition), "files.AttachEngagement") {
			t.Errorf("%s composition Files/Engagement integration = %t, want %t", selected, strings.Contains(string(composition), "files.AttachEngagement"), hasEngagementFiles)
		}
		_, attachmentErr := os.Stat(filepath.Join(destination, "internal/appmodules/files/clients_engagement.go"))
		if hasEngagementFiles && attachmentErr != nil {
			t.Errorf("%s missing Files/Engagement adapter: %v", selected, attachmentErr)
		}
		if !hasEngagementFiles && !os.IsNotExist(attachmentErr) {
			t.Errorf("%s has Files/Engagement adapter without both capabilities: %v", selected, attachmentErr)
		}
		for _, adapter := range []struct {
			id   CapabilityID
			call string
			path string
		}{
			{CapabilityClients, "agent.ComposeClients", "internal/appmodules/agent/clients.go"},
			{CapabilityTransactions, "agent.ComposeTransactions", "internal/appmodules/agent/transactions.go"},
		} {
			want := slices.Contains(selected, adapter.id)
			if got := strings.Contains(string(composition), adapter.call); got != want {
				t.Errorf("%s composition includes %s = %t, want %t", selected, adapter.call, got, want)
			}
			_, err := os.Stat(filepath.Join(destination, adapter.path))
			if want && err != nil {
				t.Errorf("%s missing selected adapter %s: %v", selected, adapter.path, err)
			}
			if !want && !os.IsNotExist(err) {
				t.Errorf("%s includes omitted adapter %s: %v", selected, adapter.path, err)
			}
		}
		for _, adapter := range []struct {
			id   CapabilityID
			path string
		}{
			{CapabilityClients, "internal/mcpserver/clients.go"},
			{CapabilityTransactions, "internal/mcpserver/transactions.go"},
		} {
			want := slices.Contains(selected, adapter.id)
			_, err := os.Stat(filepath.Join(destination, adapter.path))
			if want && err != nil {
				t.Errorf("%s missing selected adapter %s: %v", selected, adapter.path, err)
			}
			if !want && !os.IsNotExist(err) {
				t.Errorf("%s includes omitted adapter %s: %v", selected, adapter.path, err)
			}
		}
		agentSelected := slices.Contains(selected, CapabilityAgent)
		wantAgentRegistrations := 0
		if agentSelected {
			wantAgentRegistrations = 1
		}
		if got := strings.Count(string(composition), "agent.Register(baseServices, agentServices)"); got != wantAgentRegistrations {
			t.Errorf("%s Agent registration count = %d, want %d", selected, got, wantAgentRegistrations)
		}
		if agentSelected {
			agentStart := strings.Index(string(composition), "agent.Compose(baseServices, coreServices, agentConfig)")
			agentEnd := strings.Index(string(composition), "agent.Register(baseServices, agentServices)")
			if agentStart < 0 || agentEnd < agentStart {
				t.Errorf("%s composition does not register Agent after its base service", selected)
			} else {
				cursor := agentStart
				for _, adapter := range []struct {
					id   CapabilityID
					call string
				}{
					{CapabilityClients, "agent.ComposeClients"},
					{CapabilityTransactions, "agent.ComposeTransactions"},
				} {
					if !slices.Contains(selected, adapter.id) {
						continue
					}
					index := strings.Index(string(composition), adapter.call)
					if index <= cursor || index >= agentEnd {
						t.Errorf("%s composes %s outside the Agent adapter order", selected, adapter.call)
					}
					cursor = index
				}
			}
		}
		hasClientsCatalog := slices.Contains(selected, CapabilityClients) && slices.Contains(selected, CapabilityCatalog)
		hasAI := slices.Contains(selected, CapabilityAI)
		if got := strings.Contains(string(composition), "ai.Compose(baseServices, aiConfig)"); got != hasAI {
			t.Errorf("%s composition includes AI = %t, want %t", selected, got, hasAI)
		}
		if got := strings.Contains(string(composition), "aimigrations.Migrations()"); got != hasAI {
			t.Errorf("%s migration plan includes AI source = %t, want %t", selected, got, hasAI)
		}
		if got := strings.Contains(string(composition), "uiapi.WithAI(aiServices.Settings)"); got != hasAI {
			t.Errorf("%s UI API includes AI option = %t, want %t", selected, got, hasAI)
		}
		if got := strings.Contains(string(startup), "config.LoadAIFrom"); got != hasAI {
			t.Errorf("%s startup includes AI config loader = %t, want %t", selected, got, hasAI)
		}
		if got := strings.Contains(string(composition), "catalogclients.Compose"); got != hasClientsCatalog {
			t.Errorf("%s composition includes Clients/Catalog adapter = %t, want %t", selected, got, hasClientsCatalog)
		}
		if got := strings.Contains(string(composition), "catalogclientmigrations.Migrations()"); got != hasClientsCatalog {
			t.Errorf("%s migration plan includes Clients/Catalog source = %t, want %t", selected, got, hasClientsCatalog)
		}
		hasCatalog := slices.Contains(selected, CapabilityCatalog)
		wantRegistrations := 0
		if hasCatalog {
			wantRegistrations = 1
		}
		if got := strings.Count(string(composition), "catalog.Register("); got != wantRegistrations {
			t.Errorf("%s Catalog registration count = %d, want %d", selected, got, wantRegistrations)
		}
		if got := strings.Contains(string(composition), "catalog.NewScheduleListAdapter(catalogServices.Scheduling)"); got != (hasCatalog && !hasClientsCatalog) {
			t.Errorf("%s Catalog-only adapter selected = %t, want %t", selected, got, hasCatalog && !hasClientsCatalog)
		}
		if got := strings.Contains(string(composition), "catalogclients.NewScheduleListAdapter(clientCatalogScheduling)"); got != hasClientsCatalog {
			t.Errorf("%s Clients/Catalog adapter selected = %t, want %t", selected, got, hasClientsCatalog)
		}
		for _, path := range []string{
			"api/modules/clients_catalog.json",
			"internal/appmodules/catalog/clients",
			"internal/appmodules/catalog/clients/migrations",
			"internal/httpapi/catalog/clients",
			"internal/scheduling/catalog/clients",
		} {
			_, err := os.Stat(filepath.Join(destination, path))
			if hasClientsCatalog && err != nil {
				t.Errorf("%s missing Clients/Catalog asset %s: %v", selected, path, err)
			}
			if !hasClientsCatalog && !os.IsNotExist(err) {
				t.Errorf("%s includes Clients/Catalog asset %s without both capabilities: %v", selected, path, err)
			}
		}
		for _, asset := range []struct {
			id     CapabilityID
			path   string
			always bool
		}{
			{CapabilityCore, "internal/appmodules/base", true},
			{CapabilityIdentity, "internal/identity", true},
			{CapabilityCore, "internal/appmodules/core", true},
			{CapabilityCore, "internal/bootstrap", true},
			{CapabilityCore, "internal/platform/database", true},
			{CapabilityCore, "internal/httpapi", true},
			{CapabilityAgent, "internal/appmodules/agent", false},
			{CapabilityFiles, "internal/appmodules/files", false},
			{CapabilityClients, "internal/appmodules/clients", false},
			{CapabilityCatalog, "internal/appmodules/catalog", false},
			{CapabilityCatalog, "internal/scheduling/catalog", false},
			{CapabilityTransactions, "internal/appmodules/transactions", false},
			{CapabilityFinance, "internal/appmodules/finance", false},
			{CapabilityFinance, "internal/finance", false},
			{CapabilityInventory, "internal/inventory", false},
			{CapabilityFinance, "internal/uiapi/finance_accounts.go", false},
			{CapabilityFinance, "frontend/src/routes/workspaces/$workspaceId/finance/accounts/index.tsx", false},
			{CapabilityAgent, "internal/mcpserver", false},
			{CapabilityFiles, "internal/files", false},
			{CapabilityClients, "internal/clients", false},
			{CapabilityClients, "internal/engagement", false},
			{CapabilityAgent, "internal/appctl", false},
			{CapabilityAgent, "cmd/appctl/main.go", false},
			{CapabilityCatalog, "internal/catalog", false},
			{CapabilityTransactions, "internal/transactions", false},
			{CapabilityCore, "internal/scheduling", true},
			{CapabilityCore, "internal/jobs", true},
			{CapabilityCore, "internal/webhooks", true},
			{CapabilityCore, "internal/portability", true},
			{CapabilityCore, "internal/workspaceemail", true},
			{CapabilityCore, "api/modules/core.json", true},
			{CapabilityFiles, "api/modules/files.json", false},
			{CapabilityClients, "api/modules/clients.json", false},
			{CapabilityCatalog, "api/modules/catalog.json", false},
			{CapabilityTransactions, "api/modules/transactions.json", false},
			{CapabilityAI, "internal/workspaceai", false},
			{CapabilityAI, "internal/appmodules/ai", false},
			{CapabilityAI, "internal/appmodules/ai/migrations", false},
			{CapabilityAI, "internal/uiapi/ai_settings.go", false},
			{CapabilityAI, "internal/platform/config/ai_config.go", false},
			{CapabilityAI, "internal/assistant/provider/fake.go", false},
			{CapabilityAI, "internal/assistant/worker/workflow.go", false},
			{CapabilityAI, "internal/assistant/verify/verify.go", false},
			{CapabilityAI, "cmd/assistant-verify/main.go", false},
			{CapabilityFiles, "internal/httpapi/files", false},
			{CapabilityClients, "internal/httpapi/clients", false},
			{CapabilityCatalog, "internal/httpapi/catalog", false},
			{CapabilityTransactions, "internal/httpapi/transactions", false},
			{CapabilityCore, "internal/appmodules/core/migrations", true},
			{CapabilityFiles, "internal/appmodules/files/migrations", false},
			{CapabilityClients, "internal/appmodules/clients/migrations", false},
			{CapabilityCatalog, "internal/appmodules/catalog/migrations", false},
			{CapabilityTransactions, "internal/appmodules/transactions/migrations", false},
		} {
			_, err := os.Stat(filepath.Join(destination, asset.path))
			want := asset.always || slices.Contains(selected, asset.id)
			if want && err != nil {
				t.Errorf("%s missing selected asset %s: %v", selected, asset.path, err)
			}
			if !want && !os.IsNotExist(err) {
				t.Errorf("%s includes omitted asset %s: %v", selected, asset.path, err)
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
