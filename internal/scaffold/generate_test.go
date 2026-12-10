package scaffold

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGeneratedCatalogRegistrationSelectsOneScheduleListAdapter(t *testing.T) {
	content, err := starter.ReadFile("starter/base/internal/appmodules/generated/modules.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}

	for _, selected := range supportedSelections() {
		hasCatalog := slices.Contains(selected, CapabilityCatalog)
		hasClientsCatalog := hasCatalog && slices.Contains(selected, CapabilityClients)
		data := templateData{
			Input:        Input{Module: "example.com/test"},
			Agent:        slices.Contains(selected, CapabilityAgent),
			Files:        slices.Contains(selected, CapabilityFiles),
			Clients:      slices.Contains(selected, CapabilityClients),
			Catalog:      hasCatalog,
			Transactions: slices.Contains(selected, CapabilityTransactions),
		}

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
		for _, id := range []CapabilityID{
			CapabilityAgent, CapabilityFiles, CapabilityClients, CapabilityCatalog, CapabilityTransactions,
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
		if slices.Contains(selected, CapabilityAgent) {
			agentStart := strings.Index(string(composition), "agent.Compose(baseServices, coreServices)")
			agentEnd := strings.Index(string(composition), "agent.Register(baseServices, agentServices)")
			if agentStart < 0 || agentEnd < agentStart {
				t.Errorf("%s composition does not register Agent after its base service", selected)
			}
			for _, adapter := range []struct {
				id   CapabilityID
				call string
			}{
				{CapabilityClients, "agent.ComposeClients"},
				{CapabilityTransactions, "agent.ComposeTransactions"},
			} {
				index := strings.Index(string(composition), adapter.call)
				if slices.Contains(selected, adapter.id) && (index < agentStart || index > agentEnd) {
					t.Errorf("%s composes %s outside Agent registration", selected, adapter.call)
				}
			}
		}
		hasClientsCatalog := slices.Contains(selected, CapabilityClients) && slices.Contains(selected, CapabilityCatalog)
		if got := strings.Contains(string(composition), "catalogclients.Compose"); got != hasClientsCatalog {
			t.Errorf("%s composition includes Clients/Catalog adapter = %t, want %t", selected, got, hasClientsCatalog)
		}
		if got := strings.Contains(string(composition), "catalogclients.Migrations()"); got != hasClientsCatalog {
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
			{CapabilityAgent, "internal/mcpserver", false},
			{CapabilityFiles, "internal/files", false},
			{CapabilityClients, "internal/clients", false},
			{CapabilityClients, "internal/engagement", false},
			{CapabilityClients, "internal/appctl", false},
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
	omitted := []string{"agent", "files", "clients", "catalog", "transactions"}
	err := filepath.WalkDir(destination, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		coreCurrencyMigration := strings.Contains(
			filepath.ToSlash(path),
			"/internal/appmodules/core/migrations/",
		)
		if filepath.Base(path) == "package-lock.json" {
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".json", ".mod", ".ts", ".tsx":
		default:
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		contentText := strings.ToLower(string(content))
		for _, name := range omitted {
			if name == "catalog" && coreCurrencyMigration {
				continue
			}
			if strings.Contains(contentText, name) {
				t.Errorf("omitted capability %s remains referenced in %s", name, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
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
