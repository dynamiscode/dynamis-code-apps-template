package database_test

import (
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	aimigrations "example.com/dynamis-code/apps-template/internal/appmodules/ai/migrations"
	catalogclientmigrations "example.com/dynamis-code/apps-template/internal/appmodules/catalog/clients/migrations"
	catalogmigrations "example.com/dynamis-code/apps-template/internal/appmodules/catalog/migrations"
	clientmigrations "example.com/dynamis-code/apps-template/internal/appmodules/clients/migrations"
	coremigrations "example.com/dynamis-code/apps-template/internal/appmodules/core/migrations"
	filemigrations "example.com/dynamis-code/apps-template/internal/appmodules/files/migrations"
	financemigrations "example.com/dynamis-code/apps-template/internal/appmodules/finance/migrations"
	groupsessionsmigrations "example.com/dynamis-code/apps-template/internal/appmodules/groupsessions/migrations"
	inventorymigrations "example.com/dynamis-code/apps-template/internal/appmodules/inventory/migrations"
	approot "example.com/dynamis-code/apps-template/internal/appmodules/root"
	transactionmigrations "example.com/dynamis-code/apps-template/internal/appmodules/transactions/migrations"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/scaffold"
)

func TestCapabilityMigrationSourcesOwnOnlySelectedAssets(t *testing.T) {
	files := filemigrations.Migrations()
	assertHasMigration(t, files, "template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql")
	assertLacksMigration(t, files, "template_20200101000022_7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2_clients.sql")
	if len(files.Hooks) != 0 {
		t.Fatalf("files migration hooks = %d, want 0", len(files.Hooks))
	}

	clients := clientmigrations.Migrations()
	assertHasMigration(t, clients, "template_20200101000022_7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2_clients.sql")
	assertLacksMigration(t, clients, "template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql")
	assertHasHook(t, clients, "fe3aa7cf-8c2e-4c3a-a717-71ca34327861")
	core := coremigrations.Migrations()

	const (
		schedulingResources  = "template_20200101000046_825e65d9-6939-43f5-b011-70a04d365885_scheduling_resources.sql"
		schedulingHours      = "template_20200101000047_f0aa8d03-3401-4879-8a79-b300fee0ead8_scheduling_working_hours.sql"
		schedulingBookings   = "template_20200101000048_f5a88447-4fb1-44b4-8382-1b0387e42a0c_scheduling_bookings.sql"
		schedulingEngagement = "template_20200101000049_81721c80-1b3b-4ad3-82cf-48e987085853_scheduling_engagement.sql"
		schedulingMoves      = "template_20200101000050_a14703fe-ec4a-4072-b164-e150e0b76382_scheduling_booking_moves.sql"
	)
	assertHasMigration(t, core, schedulingResources)
	assertHasMigration(t, core, schedulingHours)
	assertLacksMigration(t, core, schedulingBookings)
	assertLacksMigration(t, core, schedulingMoves)
	assertLacksMigration(t, clientmigrations.Migrations(), schedulingResources)
	assertLacksMigration(t, clientmigrations.Migrations(), schedulingHours)
	assertLacksMigration(t, clientmigrations.Migrations(), schedulingBookings)
	assertLacksMigration(t, clientmigrations.Migrations(), schedulingMoves)

	catalog := catalogmigrations.Migrations()
	assertHasMigration(t, catalog, schedulingBookings)
	assertHasMigration(t, catalog, schedulingMoves)
	assertLacksMigration(t, catalog, schedulingResources)
	assertLacksMigration(t, catalog, schedulingHours)
	assertLacksMigration(t, catalog, schedulingEngagement)
	assertHasMigration(t, catalogclientmigrations.Migrations(), schedulingEngagement)

	assertLacksMigration(t, clientmigrations.Migrations(), schedulingEngagement)
	assertLacksMigration(t, core, "template_20200101000022_7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2_clients.sql")
	assertHasHook(t, core, "2a1c66a9-5f36-442c-8849-387cf5ca964b")
	assertHasHook(t, core, "c3589860-2255-4320-95c4-2b5e55435596")
	assertLacksHook(t, core, "fe3aa7cf-8c2e-4c3a-a717-71ca34327861")

	assertHasMigration(t, catalogmigrations.Migrations(), "template_20200101000040_90700a5c-1541-42b5-b18d-7be054e90bb7_catalog.sql")
	assertHasMigration(t, transactionmigrations.Migrations(), "template_20200101000057_cb3f0c0c-154c-45a7-8e85-ba634ef71ba9_transactions.sql")
	assertHasMigration(t, aimigrations.Migrations(), "template_20200101000147_05af0280-b7a4-4eb1-a052-dabe972b70e3_workspace_ai_settings.sql")
	assertLacksMigration(t, aimigrations.Migrations(), "template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql")
	assertLacksMigration(t, core, "template_20200101000147_05af0280-b7a4-4eb1-a052-dabe972b70e3_workspace_ai_settings.sql")
}

func TestCombiningCapabilityMigrationSourcesRetainsFullSource(t *testing.T) {
	source, err := database.CombineMigrationSources(
		coremigrations.Migrations(),
		filemigrations.Migrations(),
		clientmigrations.Migrations(),
		catalogmigrations.Migrations(),
		catalogclientmigrations.Migrations(),
		transactionmigrations.Migrations(),
		aimigrations.Migrations(),
		financemigrations.Migrations(),
		groupsessionsmigrations.Migrations(),
		inventorymigrations.Migrations(),
	)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := fs.ReadDir(source.FS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	var schedulingOrder []string
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "_scheduling_") {
			schedulingOrder = append(schedulingOrder, entry.Name())
		}
	}
	wantSchedulingOrder := []string{
		"template_20200101000046_825e65d9-6939-43f5-b011-70a04d365885_scheduling_resources.sql",
		"template_20200101000047_f0aa8d03-3401-4879-8a79-b300fee0ead8_scheduling_working_hours.sql",
		"template_20200101000048_f5a88447-4fb1-44b4-8382-1b0387e42a0c_scheduling_bookings.sql",
		"template_20200101000049_81721c80-1b3b-4ad3-82cf-48e987085853_scheduling_engagement.sql",
		"template_20200101000050_a14703fe-ec4a-4072-b164-e150e0b76382_scheduling_booking_moves.sql",
		"template_20200101000145_3eab0883-2b40-40d2-b003-e9934795bf0f_scheduling_next_booking.sql",
	}
	if !reflect.DeepEqual(schedulingOrder, wantSchedulingOrder) {
		t.Fatalf("scheduling migration order = %v, want %v", schedulingOrder, wantSchedulingOrder)
	}
	for _, id := range []string{
		"fe3aa7cf-8c2e-4c3a-a717-71ca34327861",
		"2a1c66a9-5f36-442c-8849-387cf5ca964b",
		"c3589860-2255-4320-95c4-2b5e55435596",
	} {
		assertHasHook(t, source, id)
	}
	for _, migration := range capabilityMigrationMarkers {
		assertHasMigration(t, source, migration.file)
	}
}

// capabilityMigrationMarkers are one distinctive migration per capability
// package. A source list that drops a capability omits its marker.
var capabilityMigrationMarkers = []struct {
	name string
	dir  string
	file string
}{
	{"ai", "internal/appmodules/ai/migrations/migrations", "template_20200101000147_05af0280-b7a4-4eb1-a052-dabe972b70e3_workspace_ai_settings.sql"},
	{"catalog", "internal/appmodules/catalog/migrations/migrations", "template_20200101000040_90700a5c-1541-42b5-b18d-7be054e90bb7_catalog.sql"},
	{"clients", "internal/appmodules/clients/migrations/migrations", "template_20200101000255_85169df7-9d1a-43cb-a052-dfb9316d6f5e_review_cases.sql"},
	{"finance", "internal/appmodules/finance/migrations/migrations", "template_20200101000235_38348a35-2142-4377-9a7e-82ed0288a950_finance_accounts.sql"},
	{"files", "internal/appmodules/files/migrations/migrations", "template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql"},
	{"group-sessions", "internal/appmodules/groupsessions/migrations/migrations", "template_20200101000302_23d12c3a-20c2-4e6e-a94a-8f9b006913ea_group_sessions.sql"},
	{"inventory", "internal/appmodules/inventory/migrations/migrations", "template_20200101000310_7d15de45-0427-4449-8000-000000000310_inventory.sql"},
	{"transactions", "internal/appmodules/transactions/migrations/migrations", "template_20200101000057_cb3f0c0c-154c-45a7-8e85-ba634ef71ba9_transactions.sql"},
}

func TestRootPlanIncludesEveryCapabilityMigrationSource(t *testing.T) {
	plan := approot.Plan(config.RootConfig{})
	if len(plan.Migrations) == 0 {
		t.Fatal("root plan has no migration sources")
	}
	combined, err := database.CombineMigrationSources(plan.Migrations...)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range capabilityMigrationMarkers {
		t.Run(marker.name, func(t *testing.T) {
			assertHasMigration(t, combined, marker.file)
		})
	}
}

func TestScaffoldGeneratedMigrationsIncludeEveryCapabilitySource(t *testing.T) {
	const module = "example.com/acme/ledger"
	destination := filepath.Join(t.TempDir(), "app")
	if err := scaffold.Generate(context.Background(), scaffold.Input{
		Destination:   destination,
		Name:          "Ledger",
		Module:        module,
		RepositoryURL: "https://github.com/acme/ledger",
		SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
		Maintainer:    "@acme/platform",
		SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
		Version:       "0.1.0",
		Commit:        strings.Repeat("a", 40),
		Capabilities: []scaffold.CapabilityID{
			scaffold.CapabilityCore, scaffold.CapabilityIdentity, scaffold.CapabilityAgent,
			scaffold.CapabilityFiles, scaffold.CapabilityClients, scaffold.CapabilityCustomerGrants,
			scaffold.CapabilityCatalog, scaffold.CapabilityGroupSessions, scaffold.CapabilityTransactions,
			scaffold.CapabilityOnboarding, scaffold.CapabilityFinance, scaffold.CapabilityInventory,
			scaffold.CapabilityAI,
		},
	}); err != nil {
		t.Fatal(err)
	}

	markers := append([]struct {
		name string
		dir  string
		file string
	}{{"clients-catalog", "internal/appmodules/catalog/clients/migrations/migrations", "template_20200101000049_81721c80-1b3b-4ad3-82cf-48e987085853_scheduling_engagement.sql"}}, capabilityMigrationMarkers...)
	composed := generatedMigrationPackages(t, filepath.Join(destination, "internal", "appmodules", "generated", "modules.go"))
	for _, marker := range markers {
		t.Run(marker.name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(destination, filepath.FromSlash(marker.dir), marker.file)); err != nil {
				t.Fatalf("scaffold generated migrations omit %s: %v", marker.file, err)
			}
			packagePath := module + "/" + strings.TrimSuffix(marker.dir, "/migrations")
			if !composed[packagePath] {
				t.Fatalf("scaffold generated Migrations() omits %s", packagePath)
			}
			packageDir := filepath.Join(destination, filepath.FromSlash(strings.TrimSuffix(marker.dir, "/migrations")))
			assertGeneratedMigrationEmbedded(t, packageDir, path.Join("migrations", marker.file))
		})
	}
}

func assertGeneratedMigrationEmbedded(t *testing.T, packageDir, relative string) {
	t.Helper()
	entries, err := os.ReadDir(packageDir)
	if err != nil {
		t.Fatal(err)
	}
	var patterns []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(packageDir, entry.Name()), nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, group := range parsed.Comments {
			for _, comment := range group.List {
				text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//go:embed"))
				if text == comment.Text || text == "" {
					continue
				}
				patterns = append(patterns, strings.Fields(text)...)
			}
		}
	}
	if len(patterns) == 0 {
		t.Fatalf("generated migrations package %s has no //go:embed directive", packageDir)
	}
	for _, pattern := range patterns {
		if matched, err := path.Match(pattern, relative); err == nil && matched {
			return
		}
		if !strings.ContainsAny(pattern, "*?[") && strings.HasPrefix(relative, pattern+"/") {
			return
		}
	}
	t.Fatalf("generated migrations //go:embed %q omits %s", patterns, relative)
}

func generatedMigrationPackages(t *testing.T, file string) map[string]bool {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	imports := map[string]string{}
	for _, spec := range parsed.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		name := importPath
		if index := strings.LastIndex(importPath, "/"); index >= 0 {
			name = importPath[index+1:]
		}
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = importPath
	}
	packages := map[string]bool{}
	found := false
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "Migrations" {
			continue
		}
		found = true
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Migrations" {
				return true
			}
			if ident, ok := selector.X.(*ast.Ident); ok {
				if importPath, exists := imports[ident.Name]; exists {
					packages[importPath] = true
				}
			}
			return true
		})
	}
	if !found {
		t.Fatalf("%s has no Migrations function", file)
	}
	return packages
}

func TestFullAndCapabilityMigrationsShareDatabase(t *testing.T) {
	ctx := context.Background()
	sources := []database.MigrationSource{
		coremigrations.Migrations(), filemigrations.Migrations(), clientmigrations.Migrations(),
		catalogmigrations.Migrations(), catalogclientmigrations.Migrations(), transactionmigrations.Migrations(), aimigrations.Migrations(),
		financemigrations.Migrations(), groupsessionsmigrations.Migrations(), inventorymigrations.Migrations(),
	}
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			for _, fullFirst := range []bool{true, false} {
				name := "capabilities-first"
				if fullFirst {
					name = "full-first"
				}
				t.Run(name, func(t *testing.T) {
					var db *sql.DB
					if driver == config.Postgres {
						db = testdb.Postgres(t)
						db.SetMaxOpenConns(1)
						db.SetMaxIdleConns(1)
						if _, err := db.ExecContext(ctx, "CREATE SCHEMA mixed_order"); err != nil {
							t.Fatal(err)
						}
						if _, err := db.ExecContext(ctx, "SET search_path TO mixed_order"); err != nil {
							t.Fatal(err)
						}
					} else {
						var err error
						db, err = database.Open(ctx, config.Database{
							Driver: driver, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
							MaxOpenConns: 1, MaxIdleConns: 1,
						})
						if err != nil {
							t.Fatal(err)
						}
						defer db.Close()
					}
					full := func() error { return database.Migrate(ctx, db, driver) }
					capabilities := func() error { return database.MigrateFrom(ctx, db, driver, sources...) }
					first, second := full, capabilities
					if !fullFirst {
						first, second = second, first
					}
					if err := first(); err != nil {
						t.Fatalf("first migration: %v", err)
					}
					if _, err := db.ExecContext(ctx, "CREATE TABLE migration_data_guard (value TEXT NOT NULL)"); err != nil {
						t.Fatal(err)
					}
					if _, err := db.ExecContext(ctx, "INSERT INTO migration_data_guard VALUES ('preserved')"); err != nil {
						t.Fatal(err)
					}
					if err := second(); err != nil {
						t.Fatalf("second migration: %v", err)
					}
					var value string
					if err := db.QueryRowContext(ctx, "SELECT value FROM migration_data_guard").Scan(&value); err != nil || value != "preserved" {
						t.Fatalf("preserved data = %q, error = %v", value, err)
					}
				})
			}
		})
	}
}

func TestCombiningDuplicateMigrationSourcesFailsPreflight(t *testing.T) {
	source := filemigrations.Migrations()
	duplicate := database.MigrationSource{FS: source.FS}
	_, err := database.CombineMigrationSources(source, duplicate)
	if err == nil || !strings.Contains(err.Error(), "duplicate migration path") {
		t.Fatalf("duplicate source error = %v, want duplicate migration path", err)
	}
}

func assertHasMigration(t *testing.T, source database.MigrationSource, name string) {
	t.Helper()
	if _, err := fs.Stat(source.FS, "migrations/"+name); err != nil {
		files, _ := fs.Glob(source.FS, "migrations/*.sql")
		t.Fatalf("migration %q missing: %v; included: %v", name, err, files)
	}
}

func assertLacksMigration(t *testing.T, source database.MigrationSource, name string) {
	t.Helper()
	if _, err := fs.Stat(source.FS, "migrations/"+name); err == nil {
		t.Fatalf("migration %q unexpectedly included", name)
	}
}

func assertHasHook(t *testing.T, source database.MigrationSource, id string) {
	t.Helper()
	for _, hook := range source.Hooks {
		if hook.ID == id {
			return
		}
	}
	t.Fatalf("hook %q missing", id)
}

func assertLacksHook(t *testing.T, source database.MigrationSource, id string) {
	t.Helper()
	for _, hook := range source.Hooks {
		if hook.ID == id {
			t.Fatalf("hook %q unexpectedly included", id)
		}
	}
}
