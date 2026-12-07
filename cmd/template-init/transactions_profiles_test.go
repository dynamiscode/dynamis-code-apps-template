package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseProfilesTransactionsRequiresIdentityAndClients(t *testing.T) {
	for _, value := range []string{"Core,Identity,Agent,Transactions", "Core,Agent,Clients,Transactions"} {
		_, err := parseProfiles(value)
		if err == nil || !strings.Contains(err.Error(), "Transactions profile requires Identity and Clients") {
			t.Fatalf("parseProfiles(%q) error = %v", value, err)
		}
	}
	got, err := parseProfiles("Transactions,Clients,Agent,Identity,Core")
	if err != nil || strings.Join(got, ",") != "Core,Identity,Agent,Clients,Transactions" {
		t.Fatalf("parseProfiles() = %v, %v", got, err)
	}
}
func TestTransactionsPathsIncludeBrowserAndMigrations(t *testing.T) {
	for _, path := range []string{
		"internal/browsertest/transactions_test.go",
		"internal/web/transaction_create_fields.templ",
		"internal/web/transaction_create_fields_templ.go",
		"internal/web/transaction_create_fields_test.go",
		"internal/portability/transactions_test.go",
		"internal/platform/database/transactions_migrate_test.go",
		"internal/platform/database/migrations/template_20200101000057_cb3f0c0c-154c-45a7-8e85-ba634ef71ba9_transactions.sql",
		"internal/platform/database/migrations/template_20200101000058_82436e24-5333-403b-9b86-dbf9456630c5_transactions_client_erasure.sql",
		"internal/platform/database/migrations/template_20200101000059_21224dd5-dacc-4e4d-96c4-099132ae2f75_transactions_corrections.sql",
		"internal/platform/database/migrations/template_20200101000100_12ee5478-28c4-4795-826c-e2df6db345c8_transactions_method_names.sql",
		"internal/platform/database/migrations/template_20200101000101_538c01e6-16bf-47e2-8269-5ac94a72731c_transactions_categories.sql",
		"internal/platform/database/migrations/template_20200101000102_b12886ac-9145-43f3-9b75-35689bb931ec_transaction_description.sql",
		"internal/platform/database/migrations/template_20200101000104_df5d035d-91f7-4017-ab36-8c78b6383a13_transactions_revision.sql",
		"internal/platform/database/migrations/template_20200101000105_37cc4a83-776a-4c67-bc89-069bda35e08e_transactions_client_revision.sql",
	} {
		if !transactionsPath(path) {
			t.Errorf("%s must be omitted when Transactions is disabled", path)
		}
	}
}

func TestTransactionsPruningRejectsHistoricalViews(t *testing.T) {
	source := "const (\n\tListClients = \"clients\"\n\tListTransactions = \"transactions\"\n)\n" +
		"func canReadList(principal identity.Principal, listKey string) bool {\n\treturn listKey != ListTransactions || identity.CanReadTransactions(principal)\n}\n" +
		"case ListClients, ListItems, ListFiles, ListMembers, ListTransactions:\n"
	pruned := string(disableTransactionsSource("internal/listviews/service.go", []byte(source)))
	if strings.Contains(pruned, "ListTransactions") || strings.Contains(pruned, "CanReadTransactions") ||
		!strings.Contains(pruned, `return listKey != "transactions"`) {
		t.Fatalf("unexpected list view pruning: %s", pruned)
	}
}
func TestTransactionsOmissionKeepsOtherListTests(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, tc := range []struct{ path, kept string }{
		{"internal/listprefs/service_test.go", "TestPreferencesMergeIndependentlyAndResetByUserWorkspaceAndList"},
		{"internal/listviews/service_test.go", "TestSharedViewsAreSharedAndRefusedOutsideTheRules"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(root, tc.path))
			if err != nil {
				t.Fatal(err)
			}
			output := string(disableTransactionsSource(tc.path, source))
			if strings.Contains(output, "ListTransactions") || strings.Contains(output, `"transactions:read"`) || !strings.Contains(output, tc.kept) {
				t.Fatal("transaction pruning removed unrelated tests or retained transaction tests")
			}
			if _, err := parser.ParseFile(token.NewFileSet(), tc.path, output, 0); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTransactionsOmissionPrunesCapabilityEvidence(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "docs", "capabilities.md"))
	if err != nil {
		t.Fatal(err)
	}
	pruned := string(disableTransactionsSource("docs/capabilities.md", raw))
	if strings.Contains(pruned, "../internal/transactions/") || strings.Contains(pruned, "../internal/web/transactions_") || !strings.Contains(pruned, "## Scheduling resources (#579)") {
		t.Fatal("Transactions omission must remove its evidence and retain unrelated capability documentation")
	}
}

func TestTransactionsProfileGeneration(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, enabled := range []bool{false, true} {
		name := "without-transactions"
		profiles := "Core,Identity,Agent,Clients"
		if enabled {
			name = "with-transactions"
			profiles += ",Transactions"
		}
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "app")
			err := run([]string{
				"-template-dir", root, "-output", output, "-name", "Transactions Application",
				"-module", "example.com/acme/transactions-app",
				"-repository", "https://github.com/acme/transactions-app",
				"-security-url", "https://github.com/acme/transactions-app/security/advisories/new",
				"-maintainer", "@acme/platform", "-profiles", profiles,
				"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
			}, time.Now)
			if err != nil {
				t.Fatal(err)
			}
			lock, err := os.ReadFile(filepath.Join(output, "template.lock"))
			if err != nil || strings.Contains(string(lock), `"Transactions"`) != enabled {
				t.Fatalf("template.lock transactions selection: %s, %v", lock, err)
			}
			for _, path := range []string{"internal/transactions", "internal/httpapi/transactions.go", "internal/web/transactions.go", "internal/mcpserver/transactions.go", "internal/appctl/transactions.go", "internal/browsertest/transactions_test.go", "internal/platform/database/transactions_migrate_test.go", "internal/platform/database/migrations/template_20200101000057_cb3f0c0c-154c-45a7-8e85-ba634ef71ba9_transactions.sql", "internal/platform/database/migrations/template_20200101000058_82436e24-5333-403b-9b86-dbf9456630c5_transactions_client_erasure.sql", "internal/platform/database/migrations/template_20200101000059_21224dd5-dacc-4e4d-96c4-099132ae2f75_transactions_corrections.sql", "internal/platform/database/migrations/template_20200101000100_12ee5478-28c4-4795-826c-e2df6db345c8_transactions_method_names.sql", "internal/platform/database/migrations/template_20200101000101_538c01e6-16bf-47e2-8269-5ac94a72731c_transactions_categories.sql", "internal/platform/database/migrations/template_20200101000102_b12886ac-9145-43f3-9b75-35689bb931ec_transaction_description.sql", "internal/platform/database/migrations/template_20200101000104_df5d035d-91f7-4017-ab36-8c78b6383a13_transactions_revision.sql", "internal/platform/database/migrations/template_20200101000105_37cc4a83-776a-4c67-bc89-069bda35e08e_transactions_client_revision.sql"} {
				_, err := os.Stat(filepath.Join(output, path))
				if enabled && err != nil || !enabled && !os.IsNotExist(err) {
					t.Errorf("%s: enabled=%v, error=%v", path, enabled, err)
				}
			}
			for _, path := range []string{"internal/portability/transactions_test.go", "internal/web/transaction_create_fields.templ", "internal/web/transaction_create_fields_templ.go", "internal/web/transaction_create_fields_test.go"} {
				if _, err := os.Stat(filepath.Join(output, path)); enabled && err != nil || !enabled && !os.IsNotExist(err) {
					t.Errorf("%s: enabled=%v, error=%v", path, enabled, err)
				}
			}
			if !enabled {
				page, err := os.ReadFile(filepath.Join(output, "internal/web/clients.templ"))
				if err != nil || !strings.Contains(string(page), "@clientDetail(data)") || strings.Contains(string(page), "client-transactions-heading") {
					t.Fatalf("client page without Transactions: %v", err)
				}
			}
			packages := []string{"./internal/bootstrap", "./internal/httpapi", "./internal/web", "./internal/mcpserver", "./internal/appctl", "./scripts/actioncheck"}
			if enabled {
				packages = append(packages, "./internal/transactions")
			}
			if err := runCommand(output, "go", append([]string{"test"}, packages...)...); err != nil {
				t.Fatalf("generated application tests: %v", err)
			}
		})
	}
}

func TestTransactionsOmissionPrunesOAuthScopes(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, path := range []string{"internal/identity/mcp_oauth.go", "internal/mcpserver/oauth.go", "internal/mcpserver/server.go", "internal/web/mcp_consent.go", "internal/web/public_pages_templ.go"} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, withoutClients := range []bool{false, true} {
			source := raw
			if withoutClients {
				source = disableClientsSource(path, source)
			}
			source = disableTransactionsSource(path, source)
			if strings.Contains(string(source), `"transactions:`) || strings.Contains(string(source), `"payment_methods:`) || strings.Contains(string(source), `"expense_categories:`) || strings.Contains(string(source), `"transactions_`) {
				t.Errorf("%s retains transaction actions", path)
			}
			if path != "internal/mcpserver/server.go" && !strings.Contains(string(source), `"currencies:read"`) {
				t.Errorf("%s removed shared currency scope", path)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), path, source, parser.AllErrors); err != nil {
				t.Errorf("%s withoutClients=%v: %v", path, withoutClients, err)
			}
		}
	}
}

func TestCurrencyOAuthScopeProfileMatrix(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, path := range []string{"internal/identity/mcp_oauth.go", "internal/mcpserver/oauth.go", "internal/web/mcp_consent.go", "internal/web/public_pages_templ.go"} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name                           string
			clients, catalog, transactions bool
		}{
			{"neither", true, false, false},
			{"neither-without-clients", false, false, false},
			{"catalog-only", true, true, false},
			{"transactions-only", true, false, true},
			{"both", true, true, true},
		} {
			source := raw
			if !tc.clients {
				source = disableClientsSource(path, source)
			}
			if !tc.catalog {
				source = disableCatalogSource(path, source)
			}
			if !tc.transactions {
				source = disableTransactionsSource(path, source)
			}
			if !tc.catalog && !tc.transactions {
				source = disableCurrencyOAuthSource(path, source)
			}
			if got := strings.Contains(string(source), `"currencies:read"`); got != (tc.catalog || tc.transactions) {
				t.Errorf("%s %s: currency scope present = %v", path, tc.name, got)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), path, source, parser.AllErrors); err != nil {
				t.Errorf("%s %s: %v", path, tc.name, err)
			}
		}
	}
}

func TestClientCascadeOAuthScopeProfile(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, path := range []string{"internal/identity/mcp_oauth.go", "internal/mcpserver/oauth.go", "internal/web/mcp_consent.go", "internal/web/public_pages_templ.go"} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"engagements:delete"`) {
			t.Errorf("%s lacks cascade scope", path)
		}
		pruned := disableClientsSource(path, raw)
		if strings.Contains(string(pruned), `"engagements:delete"`) {
			t.Errorf("%s retains cascade scope without Clients", path)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), path, pruned, parser.AllErrors); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}
