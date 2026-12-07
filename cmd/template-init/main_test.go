package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEngagementExportWithoutFilesOmitsFileColumn(t *testing.T) {
	input := "SELECT agreement_recorded, agreement_file_id FROM engagements"
	got := disableFilesSource("internal/portability/engagement.go", []byte(input))
	if string(got) != "SELECT agreement_recorded, NULL FROM engagements" {
		t.Fatalf("generated query = %q", got)
	}
}

func TestTemporaryPlanIsExcluded(t *testing.T) {
	if !ignored("PLAN.md") {
		t.Fatal("temporary plan must not be copied into generated applications")
	}
}

func TestGenerateApplicationAndLock(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "my-app")
	generatedAt := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	err := run([]string{
		"-template-dir", root,
		"-output", output,
		"-name", "My Application",
		"-module", "example.com/acme/my-app",
		"-repository", "https://github.com/acme/my-app",
		"-security-url", "https://github.com/acme/my-app/security/advisories/new",
		"-maintainer", "@acme/platform",
		"-source", "https://example.com/acme/template",
		"-commit", strings.Repeat("a", 40),
		"-profiles", "Agent,Core,Identity",
	}, func() time.Time { return generatedAt })
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	module, err := os.ReadFile(filepath.Join(output, "go.mod"))
	if err != nil || !strings.Contains(string(module), "module example.com/acme/my-app") ||
		strings.Contains(string(module), "example.com/dynamis-code/apps-template") ||
		strings.Contains(string(module), "aws-sdk-go-v2") || strings.Contains(string(module), "smithy-go") {
		t.Fatalf("generated go.mod = %q, error = %v", module, err)
	}
	readme, err := os.ReadFile(filepath.Join(output, "README.md"))
	if err != nil || !strings.Contains(string(readme), "# My Application") {
		t.Fatalf("generated README = %q, error = %v", readme, err)
	}
	for path, want := range map[string]string{
		"AGENTS.md":                                                   "docs/ux-review.md",
		"docs/README.md":                                              "ux-review.md",
		"docs/ux.md":                                                  "User experience standard",
		"docs/ux-review.md":                                           "Browser UX review",
		".agents/skills/verify/SKILL.md":                              "docs/ux-review.md",
		".github/pull_request_template.md":                            "Browser UX review",
		".agents/skills/ux-workflow/SKILL.md":                         "UX workflow",
		".agents/skills/ux-workflow/references/journeys.md":           "Journeys and structure",
		".agents/skills/ux-workflow/references/interactions.md":       "Interactions and states",
		".agents/skills/ux-workflow/references/evaluation.md":         "Evaluate a browser journey",
		".agents/skills/ux-workflow/references/patterns.md":           "Choose interaction patterns",
		".agents/skills/ux-workflow/references/data-workflows.md":     "Lists, search, filters, and bulk work",
		".agents/skills/ux-workflow/references/visual-design.md":      "Visual design review",
		".agents/skills/ux-workflow/references/overlays-and-forms.md": "Dialogs, menus, onboarding, and forms",
		".agents/skills/ux-workflow/references/review-example.md":     "Worked review: follow-up queue",
	} {
		content, err := os.ReadFile(filepath.Join(output, path))
		if err != nil || !strings.Contains(string(content), want) {
			t.Errorf("generated %s lacks UX guidance %q: %v", path, want, err)
		}
	}
	web, err := os.ReadFile(filepath.Join(output, "docs/web.md"))
	if err != nil || !strings.Contains(string(web), "capabilities.md#shared-navigation-migration-evidence-434-2026-11-16") {
		t.Fatalf("generated web contract lacks navigation evidence link: %v", err)
	}
	capabilities, err := os.ReadFile(filepath.Join(output, "docs/capabilities.md"))
	if err != nil || !strings.Contains(string(capabilities), "## Shared navigation migration evidence (#434, 2026-11-16)") {
		t.Fatalf("generated no-Files capabilities lacks navigation evidence: %v", err)
	}
	for _, path := range []string{"internal/mcpserver"} {
		if _, err := os.Stat(filepath.Join(output, path)); err != nil {
			t.Fatalf("generated Agent path %s missing: %v", path, err)
		}
	}
	license, err := os.ReadFile(filepath.Join(output, "LICENSE"))
	if err != nil || !strings.Contains(string(license), "MIT License") ||
		!strings.Contains(string(license), "Copyright (c) 2026 My Application contributors") ||
		strings.Contains(string(license), "David Londono") {
		t.Fatalf("generated LICENSE = %q, error = %v", license, err)
	}
	for _, want := range []string{
		"generated from a verified template release",
		"https://github.com/acme/my-app/security/advisories/new",
		"## Purpose",
		"## Configuration",
		"## Architecture",
		"## Interfaces",
		"## Operations and data",
		"## Security",
		"[SUPPORT.md](SUPPORT.md)",
		"## Contributing and release",
		"## Add a product feature",
		"## Template provenance",
		"`example.com/acme/my-app`",
		"`my-app`",
	} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("generated README lacks %q", want)
		}
	}
	if strings.Count(string(readme), "```") != 4 {
		t.Errorf("generated README has malformed code fences: %d", strings.Count(string(readme), "```"))
	}
	if strings.Contains(string(readme), "go run ./cmd/template-init") {
		t.Error("generated README still contains template-only generation instructions")
	}
	for path, want := range map[string]string{
		"package.json":                       `"name": "my-app-checks"`,
		"compose.yaml":                       "image: my-app:${VERSION:-dev}",
		"docs/configuration.md":              "`my-app`",
		"internal/i18n/locales/en.json":      `"common.product_name": "My Application"`,
		"internal/web/assets/tokens.css":     "--brand-accent:",
		"internal/mcpserver/server.go":       `Name: "my-app"`,
		"internal/platform/config/config.go": `"OTEL_SERVICE_NAME", "my-app"`,
		".github/workflows/ci.yml":           "image-ref: my-app:dev",
	} {
		content, readErr := os.ReadFile(filepath.Join(output, path))
		if readErr != nil || !strings.Contains(string(content), want) {
			t.Errorf("generated %s lacks %q: %v", path, want, readErr)
		}
	}
	packageJSON, err := os.ReadFile(filepath.Join(output, "package.json"))
	if err != nil || !strings.Contains(string(packageJSON), `"license": "MIT"`) {
		t.Errorf("generated package.json lacks MIT metadata: %q, error = %v", packageJSON, err)
	}
	var lock lockFile
	raw, err := os.ReadFile(filepath.Join(output, "template.lock"))
	if err != nil || json.Unmarshal(raw, &lock) != nil {
		t.Fatalf("template.lock = %q, error = %v", raw, err)
	}
	if lock.Template.Version != "0.1.0" || lock.Template.Source != "https://example.com/acme/template" ||
		lock.Template.Commit != strings.Repeat("a", 40) || !lock.GeneratedAt.Equal(generatedAt) ||
		strings.Join(lock.Profiles, ",") != "Core,Identity,Agent" {
		t.Fatalf("template.lock = %+v", lock)
	}
	for _, path := range []string{".github/CODEOWNERS", ".github/ISSUE_TEMPLATE/config.yml", "README.md", "SUPPORT.md", "SECURITY.md", "NOTICE", "docs/governance.md", "docs/accessibility.md", "docs/decisions/0001-go-modular-monolith.md"} {
		content, err := os.ReadFile(filepath.Join(output, path))
		if err != nil {
			t.Fatalf("read generated %s: %v", path, err)
		}
		if strings.Contains(string(content), templateRepositoryURL) || strings.Contains(string(content), templateSecurityURL) ||
			strings.Contains(string(content), "@davidlondono") || strings.Contains(string(content), "Dynamis Code") ||
			strings.Contains(string(content), "template maintainer") || strings.Contains(string(content), "pending project license") {
			t.Errorf("generated %s retains template metadata", path)
		}
	}
	support, err := os.ReadFile(filepath.Join(output, "SUPPORT.md"))
	if err != nil || !strings.Contains(string(support), "https://github.com/acme/my-app/issues") ||
		!strings.Contains(string(support), "https://github.com/acme/my-app/security/advisories/new") {
		t.Errorf("generated SUPPORT.md = %q, error = %v", support, err)
	}
	codeowners, err := os.ReadFile(filepath.Join(output, ".github/CODEOWNERS"))
	if err != nil || !strings.Contains(string(codeowners), "@acme/platform") {
		t.Errorf("generated CODEOWNERS = %q, error = %v", codeowners, err)
	}
	if err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Overwrite",
		"-module", "example.com/acme/overwrite", "-source", "https://example.com/template",
		"-repository", "https://github.com/acme/overwrite", "-security-url", "https://github.com/acme/overwrite/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity", "-commit", strings.Repeat("b", 40),
	}, time.Now); err == nil {
		t.Fatal("second generation overwrote existing output")
	}
	if err := run([]string{
		"-template-dir", root, "-output", filepath.Join(t.TempDir(), "missing-profile"),
		"-name", "Missing Profile", "-module", "example.com/acme/missing-profile",
		"-repository", "https://github.com/acme/missing-profile",
		"-security-url", "https://github.com/acme/missing-profile/security/advisories/new",
		"-maintainer", "@acme/platform", "-source", "https://example.com/template",
		"-commit", strings.Repeat("c", 40),
	}, time.Now); err == nil {
		t.Fatal("generation accepted missing profile selection")
	}
	if _, err := parseProfiles("Core,Agent"); err == nil {
		t.Fatal("profile selection accepted Agent without Identity")
	}
	if _, err := parseProfiles("Core,Files"); err == nil {
		t.Fatal("profile selection accepted Files without Identity")
	}
	if _, err := parseProfiles("Identity"); err == nil {
		t.Fatal("profile selection accepted Identity without Core")
	}
}

func TestNavigationEvidenceLinkWithoutFiles(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	web, err := os.ReadFile(filepath.Join(root, "docs/web.md"))
	if err != nil {
		t.Fatal(err)
	}
	capabilities, err := os.ReadFile(filepath.Join(root, "docs/capabilities.md"))
	if err != nil {
		t.Fatal(err)
	}
	generatedWeb := string(disableFilesSource("docs/web.md", web))
	generatedCapabilities := string(disableFilesSource("docs/capabilities.md", capabilities))
	if !strings.Contains(generatedWeb, "capabilities.md#shared-navigation-migration-evidence-434-2026-11-16") ||
		!strings.Contains(generatedCapabilities, "## Shared navigation migration evidence (#434, 2026-11-16)") {
		t.Fatal("generated no-Files profile has a broken navigation evidence link")
	}
	if strings.Contains(generatedCapabilities, "## Files evidence") {
		t.Fatal("generated no-Files profile retains Files evidence")
	}
}

func TestGenerateWithoutFilesPrunesFilesTemplAndBuilds(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "without-files-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Without Files Application",
		"-module", "example.com/acme/without-files-app",
		"-repository", "https://github.com/acme/without-files-app",
		"-security-url", "https://github.com/acme/without-files-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
	}, time.Now)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, path := range []string{
		"internal/web/files.templ", "internal/web/files_templ.go", "internal/web/templates/files.html", "docs/files-417-evidence.md", "internal/browsertest/files_test.go",
		"internal/platform/database/migrations/template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql", "internal/platform/database/migrations/template_20200101000020_7017e6e0-1c12-4869-b1bf-b87fc9224029_file_short_ids.sql",
		"internal/platform/database/migrations/template_20200101000126_28b43d8b-9bcd-47f9-b3b3-d91861047fc6_file_operation_outcomes.sql", "internal/platform/database/migrations/template_20200101000127_731abc74-1ed6-404d-8482-16cdf0c35155_file_operation_identity.sql",
		"internal/platform/database/migrations/template_20200101000128_ca6dc7e6-b5c2-425d-9f1c-1ed63653d94b_file_copy_digest.sql", "internal/platform/database/migrations/template_20200101000129_01f58361-75c9-473d-9fa1-d6f87eeda6da_file_lineage.sql",
		"internal/platform/database/migrations/template_20200101000134_27b97298-1f9e-4dd1-84f1-5e78fc83ac14_file_accounting_evidence.sql", "internal/platform/database/migrations/template_20200101000135_e60ef807-40d6-4781-b0ca-2cd4d7f73ea7_file_reconciliation_cursor.sql", "internal/platform/database/migrations/template_20200101000137_8fcabd7b-b5ac-4b19-bbaa-ed6c8506ccd3_workspace_writer_fence.sql",
	} {
		if _, err := os.Stat(filepath.Join(output, path)); !os.IsNotExist(err) {
			t.Errorf("generated application without Files still has %s: %v", path, err)
		}
	}
	if err := runCommand(output, "go", "build", "./..."); err != nil {
		t.Fatalf("generated application without Files does not build: %v", err)
	}
	smoke := `package bootstrap

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"

	"example.com/acme/without-files-app/internal/identity"
	"example.com/acme/without-files-app/internal/platform/config"
	"example.com/acme/without-files-app/internal/platform/testdb"
)

func TestGeneratedNoFilesStartup(t *testing.T) {
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			ctx := context.Background()
			cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
			if err != nil { t.Fatal(err) }
			cfg.WorkspaceMode = config.WorkspaceModeMulti
			if driver == config.Postgres {
				db := testdb.Postgres(t)
				var name string
				if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil { t.Fatal(err) }
				parsed, err := url.Parse(os.Getenv("POSTGRES_TEST_URL"))
				if err != nil { t.Fatal(err) }
				parsed.Path = "/" + name
				cfg.Database.Driver, cfg.Database.URL = driver, parsed.String()
			} else {
				cfg.Database.SQLitePath = ":memory:"
				cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
			}
			app, err := New(ctx, cfg)
			if err != nil { t.Fatal(err) }
			t.Cleanup(func() { app.Close() })
			rows, err := app.DB.QueryContext(ctx, "SELECT retained_file_bytes_limit FROM managed_workspace_limits LIMIT 0")
			if err != nil { t.Fatalf("shared limit schema missing: %v", err) }
			rows.Close()
			owner, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email:"owner@example.com", Password:"long-enough-password", WorkspaceName:"Root"}, identity.AuditContext{})
			if err != nil { t.Fatal(err) }
			actor, err := app.Identity.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
			if err != nil { t.Fatal(err) }
			grants := identity.ManagementGrants{Limits: identity.ManagementRight{Exercise:true}}
			_, err = app.Identity.PreviewManagementPresetInvitation(ctx, actor, "new@example.com", identity.ManagementPresetControls{Grants:&grants, RetainedBytes:&identity.PresetLimit{Action:identity.PresetSet, Value:1}})
			if !errors.Is(err, identity.ErrManagementPresetUnavailable) { t.Fatalf("unavailable file control: %v", err) }
		})
	}
}
`
	if err := os.WriteFile(filepath.Join(output, "internal/bootstrap/no_files_startup_test.go"), []byte(smoke), 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "test", "./internal/bootstrap", "-run", "^TestGeneratedNoFilesStartup$", "-count=1", "-v")
	command.Dir = output
	command.Env = os.Environ()
	result, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("generated application without Files failed to start: %v\n%s", err, result)
	}
	t.Logf("generated application startup:\n%s", result)
	if err := runCommand(output, "go", "test", "./internal/identity", "./internal/httpapi", "./internal/mcpserver", "./internal/web", "-run", "^TestManagementPreset|^TestWorkspaceDeletion|^TestWorkspaceRecovery|^TestWorkspaceCleanupEmptyWorkspace$", "-count=1"); err != nil {
		t.Fatalf("generated no-Files preset tests: %v", err)
	}
	if err := runCommand(output, "go", "test", "-tags", "browser", "./internal/browsertest", "-run", "^TestManagementPresetKeyboardAndResponsive$", "-count=1"); err != nil {
		t.Fatalf("generated no-Files browser journey: %v", err)
	}
}

func TestGenerateFileProfileHandlerAndGrantTests(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	for _, profiles := range []string{"Core,Identity,Agent,Clients", "Core,Identity,Agent,Files,Clients"} {
		t.Run(profiles, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "app")
			if err := run([]string{
				"-template-dir", root, "-output", output, "-name", "Profile Application",
				"-module", "example.com/acme/profile-app",
				"-repository", "https://github.com/acme/profile-app",
				"-security-url", "https://github.com/acme/profile-app/security/advisories/new",
				"-maintainer", "@acme/platform", "-profiles", profiles,
				"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
			}, time.Now); err != nil {
				t.Fatal(err)
			}
			if err := runCommand(output, "go", "test", "./internal/httpapi", "./internal/mcpserver",
				"-run", "^(TestHTTPContracts|TestManagedGrantMCPConsent)$", "-count=1"); err != nil {
				t.Fatalf("generated handler and grant tests: %v", err)
			}
		})
	}
}

func TestGenerateClientsWithoutFilesPresetTests(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "clients-without-files")
	if err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Clients Without Files",
		"-module", "example.com/acme/clients-without-files",
		"-repository", "https://github.com/acme/clients-without-files",
		"-security-url", "https://github.com/acme/clients-without-files/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent,Clients",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
	}, time.Now); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(output, "go", "test", "./internal/identity", "./internal/httpapi", "./internal/mcpserver", "./internal/web",
		"-run", "^TestManagementPreset|^TestManagedGrantMCPConsent$|^TestWorkspaceDeletion|^TestWorkspaceRecovery|^TestWorkspaceCleanup", "-count=1"); err != nil {
		t.Fatalf("generated Clients without Files preset tests: %v", err)
	}
}

func TestGenerateCoreWithoutFilesMigrationGap(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "core-without-files")
	if err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Core Without Files",
		"-module", "example.com/acme/core-without-files",
		"-repository", "https://github.com/acme/core-without-files",
		"-security-url", "https://github.com/acme/core-without-files/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
	}, time.Now); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(output, "go", "test", "./internal/platform/database", "-run", "^TestCreatorBackfillUsesOnlyUnambiguousCreationAudit$", "-count=1"); err != nil {
		t.Fatalf("generated Core without Files migration gap: %v", err)
	}
}

func TestGenerateWithoutAgentPrunesAgentSurfaceAndBuilds(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "core-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Core Application",
		"-module", "example.com/acme/core-app",
		"-repository", "https://github.com/acme/core-app",
		"-security-url", "https://github.com/acme/core-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("d", 40),
	}, time.Now)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, path := range []string{"cmd/appctl", "internal/appctl", "internal/mcpserver", "internal/bootstrap/agent_smoke_test.go"} {
		if _, err := os.Stat(filepath.Join(output, path)); !os.IsNotExist(err) {
			t.Errorf("generated Agent path %s still exists: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(output, "internal/identity")); err != nil {
		t.Fatalf("generated Identity package missing: %v", err)
	}
	settingsPages, err := os.ReadFile(filepath.Join(output, "internal/web/settings_pages.go"))
	if err != nil || !strings.Contains(string(settingsPages), "h.filesEnabled") ||
		!strings.Contains(string(settingsPages), "h.clientsEnabled") ||
		strings.Contains(string(settingsPages), "h.template.Lookup") ||
		strings.Contains(string(settingsPages), "h.files ") || strings.Contains(string(settingsPages), "h.files.") ||
		strings.Contains(string(settingsPages), "h.clients ") || strings.Contains(string(settingsPages), "h.clients.") {
		t.Fatalf("generated settings renderer must use stable optional-feature flags without optional handler fields: error = %v", err)
	}
	readme, err := os.ReadFile(filepath.Join(output, "README.md"))
	if err != nil || strings.Contains(string(readme), "MCP:") || strings.Contains(string(readme), "cmd/appctl") {
		t.Fatalf("generated README retains Agent interface: %q, error = %v", readme, err)
	}
	capabilities, err := os.ReadFile(filepath.Join(output, "docs/capabilities.md"))
	if err != nil || strings.Contains(string(capabilities), "| Files |") || strings.Contains(string(capabilities), "| Files shared list view |") || strings.Contains(string(capabilities), "Object storage") || strings.Contains(string(capabilities), "Files evidence") {
		t.Fatalf("generated capabilities retains Files evidence: %q, error = %v", capabilities, err)
	}
	for _, path := range []string{"go.mod", "go.sum", "NOTICE"} {
		content, err := os.ReadFile(filepath.Join(output, path))
		if err != nil || strings.Contains(string(content), "modelcontextprotocol") {
			t.Fatalf("generated %s retains Agent dependency: %q, error = %v", path, content, err)
		}
	}
	if err := runCommand(output, "go", "test", "./..."); err != nil {
		t.Fatalf("generated application tests: %v", err)
	}
}

func TestRunCommandEnvironmentIsolation(t *testing.T) {
	urls := []string{
		"POSTGRES_TEST_URL",
		"POSTGRES_ENGAGEMENT_ACTION_UPGRADE_TEST_URL",
		"POSTGRES_ENGAGEMENT_NAMES_UPGRADE_TEST_URL",
		"POSTGRES_WORKSPACE_CURRENCIES_UPGRADE_TEST_URL",
		"POSTGRES_ITEMS_UPGRADE_TEST_URL",
	}
	if os.Getenv("TEMPLATE_INIT_ENV_TEST_CHILD") == "1" {
		for _, name := range urls {
			if _, ok := os.LookupEnv(name); ok {
				t.Errorf("%s reached child process", name)
			}
		}
		if got := os.Getenv("TEMPLATE_INIT_ENV_TEST_RETAINED"); got != "retained" {
			t.Errorf("unrelated environment variable = %q, want retained", got)
		}
		return
	}

	for _, name := range urls {
		t.Setenv(name, "must-not-reach-child")
	}
	t.Setenv("TEMPLATE_INIT_ENV_TEST_CHILD", "1")
	t.Setenv("TEMPLATE_INIT_ENV_TEST_RETAINED", "retained")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := runCommand(t.TempDir(), executable, "-test.run=^TestRunCommandEnvironmentIsolation$"); err != nil {
		t.Fatalf("child environment: %v", err)
	}
}

// Child commands inherit GOFLAGS; the parent go test's -race flag is not inherited.
func runCommand(directory, name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Dir = directory
	command.Env = make([]string, 0, len(os.Environ()))
	for _, value := range os.Environ() {
		if strings.HasPrefix(value, "POSTGRES_TEST_URL=") ||
			strings.HasPrefix(value, "POSTGRES_ENGAGEMENT_ACTION_UPGRADE_TEST_URL=") ||
			strings.HasPrefix(value, "POSTGRES_ENGAGEMENT_NAMES_UPGRADE_TEST_URL=") ||
			strings.HasPrefix(value, "POSTGRES_WORKSPACE_CURRENCIES_UPGRADE_TEST_URL=") ||
			strings.HasPrefix(value, "POSTGRES_ITEMS_UPGRADE_TEST_URL=") {
			continue
		}
		command.Env = append(command.Env, value)
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func TestParseProfilesClientsRequiresIdentityAndAgent(t *testing.T) {
	for _, value := range []string{"Core,Identity,Clients", "Core,Agent,Clients"} {
		_, err := parseProfiles(value)
		if err == nil || !strings.Contains(err.Error(), "Clients profile requires Identity and Agent") {
			t.Fatalf("parseProfiles(%q) error = %v, want Clients requirement refusal", value, err)
		}
	}
	for value, want := range map[string]string{
		"Core,Identity,Agent,Clients":       "Core,Identity,Agent,Clients",
		"Clients,Agent,Identity,Core":       "Core,Identity,Agent,Clients",
		"Core,Identity,Agent,Files,Clients": "Core,Identity,Agent,Files,Clients",
	} {
		got, err := parseProfiles(value)
		if err != nil || strings.Join(got, ",") != want {
			t.Fatalf("parseProfiles(%q) = %v, %v; want %s", value, got, err, want)
		}
	}
}

func TestGenerateWithClientsProfileRecordsLockAndBuilds(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "clients-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Clients Application",
		"-module", "example.com/acme/clients-app",
		"-repository", "https://github.com/acme/clients-app",
		"-security-url", "https://github.com/acme/clients-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent,Clients",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("e", 40),
	}, time.Now)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	var lock lockFile
	raw, err := os.ReadFile(filepath.Join(output, "template.lock"))
	if err != nil || json.Unmarshal(raw, &lock) != nil || strings.Join(lock.Profiles, ",") != "Core,Identity,Agent,Clients" {
		t.Fatalf("template.lock = %q, error = %v", raw, err)
	}
	for _, path := range []string{
		"internal/files", "internal/web/files.go", "internal/web/files.templ", "internal/web/files_templ.go",
		"internal/web/templates/files.html", "internal/platform/database/migrations/template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql", "internal/web/agreement_files_test.go",
	} {
		if _, err := os.Stat(filepath.Join(output, path)); !os.IsNotExist(err) {
			t.Errorf("generated Clients-only application still has Files path %s: %v", path, err)
		}
	}
	assertClientProfileFeatures(t, output, false)
	if err := runCommand(output, "go", "test", "./..."); err != nil {
		t.Fatalf("generated Clients application tests: %v", err)
	}
}

func TestGenerateWithoutClientsAuthorizationCatalog(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "agent-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Agent Application",
		"-module", "example.com/acme/agent-app",
		"-repository", "https://github.com/acme/agent-app",
		"-security-url", "https://github.com/acme/agent-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("f", 40),
	}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := runCommand(output, "go", "test", "./internal/identity", "-run", "^TestWorkspaceRoleCatalogVisibilityAndConditions$"); err != nil {
		t.Fatalf("generated authorization catalog: %v", err)
	}
	if err := runCommand(output, "go", "build", "./internal/web", "./internal/portability"); err != nil {
		t.Fatalf("generated client-free application: %v", err)
	}
}

func TestGenerateWithoutClientsPrunesClientsSurfaceAndBuilds(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "agent-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Agent Application",
		"-module", "example.com/acme/agent-app",
		"-repository", "https://github.com/acme/agent-app",
		"-security-url", "https://github.com/acme/agent-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("f", 40),
	}, time.Now)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, path := range []string{
		"internal/clients", "internal/httpapi/clients.go", "internal/httpapi/client_timeline.go", "internal/httpapi/client_timeline_test.go", "internal/web/clients.go",
		"internal/intake", "internal/httpapi/intake.go", "internal/httpapi/intake_test.go",
		"internal/web/intake.go", "internal/web/intake.templ", "internal/web/intake_templ.go", "internal/web/intake_test.go",
		"internal/web/public_intake.go", "internal/web/public_intake.templ", "internal/web/public_intake_templ.go",
		"internal/platform/database/migrations/template_20200101000042_c98e956a-3a25-4d1c-8b17-2d4a78200bc7_public_intake.sql", "internal/platform/database/migrations/template_20200101000055_66c62e7b-57d2-4736-812d-480534f0384e_public_intake_encrypted_token.sql",
		"internal/web/clients_intake_menu_test.go",
		"internal/engagement/engagement.go", "internal/engagement/assignee.go", "internal/engagement/next_action.go", "internal/engagement/quote.go",
		"internal/engagement/list.go", "internal/engagement/list_test.go", "internal/engagement/dashboard.go",
		"internal/web/engagement_dashboard_test.go",
		"internal/web/engagement_notes.go", "internal/web/engagement_notes_test.go",
		"internal/web/engagement_new.go", "internal/web/engagement_new.templ", "internal/web/engagement_new_templ.go", "internal/web/engagement_new_search_test.go",
		"internal/web/engagement_list.go", "internal/web/engagement_list.templ", "internal/web/engagement_list_templ.go",
		"internal/web/engagement_board.go", "internal/web/engagement_board.templ", "internal/web/engagement_board_templ.go",
		"internal/web/client_timeline.go", "internal/web/client_timeline_test.go",
		"internal/web/clients.templ", "internal/web/clients_templ.go",
		"internal/web/client_details.templ", "internal/web/client_details_templ.go",
		"internal/web/client_fields.templ", "internal/web/client_fields_templ.go",
		"internal/web/templates/clients.html", "internal/web/templates/client.html",
		"internal/platform/database/migrations/template_20200101000022_7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2_clients.sql",
		"internal/platform/database/migrations/template_20200101000043_508de9f9-fccb-4912-953a-eec9bbea3671_client_intake_consent.sql",
		"internal/platform/database/migrations/template_20200101000044_3d976532-5c29-42c5-91b2-d9cf3f458080_client_possible_duplicate.sql",
		"internal/platform/database/migrations/template_20200101000024_b238c449-e451-4c97-80d7-d3be3742327e_client_events.sql",
		"internal/platform/database/migrations/template_20200101000110_598b050e-1f63-459e-8735-3966d8438350_client_event_creator.sql",
		"internal/platform/database/migrations/template_20200101000031_77d68b4e-d486-41e9-a387-6689ac79d5aa_client_timeline.sql",
		"internal/platform/database/migrations/template_20200101000033_ef7c24bb-2bad-424a-9f67-5b378fc2b5f8_engagements.sql", "internal/platform/database/migrations/template_20200101000034_2ac2e3b0-d7a4-4829-8282-f49b3f718d60_engagement_next_action.sql", "internal/platform/database/migrations/template_20200101000035_10daec56-aa37-4132-a841-37688e3e644f_engagement_quote.sql", "internal/platform/database/migrations/template_20200101000036_97292086-17a6-4a55-8a8b-e320225c0c0f_engagement_assignee.sql",
		"internal/platform/database/migrations/template_20200101000051_fe3aa7cf-8c2e-4c3a-a717-71ca34327861_engagement_names.sql", "internal/platform/database/migrations/template_20200101000052_3ed87ff6-a8a6-4416-b020-f3fb5eb1b794_engagement_action_history.sql", "internal/platform/database/migrate_engagement_names_test.go",
		"internal/platform/database/migrate_engagement_names_postgres_test.go", "internal/platform/database/migrations/template_20200101000053_16bfff8b-cbc3-45f2-9358-80d6b911f700_engagement_action_completion.sql", "internal/platform/database/migrations/template_20200101000054_c5ba5563-63bc-4c83-9c8e-3da1d44947af_engagement_action_version.sql", "internal/platform/database/migrate_engagement_action_test.go",
		"internal/web/clients_events.go", "internal/web/clients_no_javascript_test.go",
		"internal/mcpserver/clients.go", "internal/mcpserver/clients_test.go",
		"internal/appctl/clients_test.go",
	} {
		if _, err := os.Stat(filepath.Join(output, path)); !os.IsNotExist(err) {
			t.Errorf("generated application without Clients still has %s: %v", path, err)
		}
	}
	// No migration left in the generated app creates the client event table.
	migrations, err := filepath.Glob(filepath.Join(output, "internal/platform/database/migrations/*.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("generated migrations = %v, error = %v", migrations, err)
	}
	for _, migration := range migrations {
		content, err := os.ReadFile(migration)
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"client_events", "client_timeline_entries", "public_intake_links"} {
			if strings.Contains(string(content), table) {
				t.Errorf("generated application without Clients keeps %s in %s", table, filepath.Base(migration))
			}
		}
	}
	// No CLI commands remain without the Clients profile.
	if _, err := os.Stat(filepath.Join(output, "internal/appctl")); !os.IsNotExist(err) {
		t.Fatalf("generated application without Clients retains appctl: %v", err)
	}
	for _, path := range []string{"internal/bootstrap/agent.go", "internal/mcpserver/server_test.go"} {
		content, err := os.ReadFile(filepath.Join(output, path))
		if err != nil || strings.Contains(string(content), "clients") {
			t.Fatalf("generated %s retains Clients wiring: error = %v", path, err)
		}
	}
	openAPI, err := os.ReadFile(filepath.Join(output, "api/openapi.json"))
	if err != nil || strings.Contains(string(openAPI), "/clients") || strings.Contains(string(openAPI), "/intake/") {
		t.Fatalf("generated OpenAPI retains Clients paths: error = %v", err)
	}
	for _, key := range []string{`"engagementNextActions"`, `"engagementActionHistory"`, `"engagementStageHistory"`} {
		if strings.Contains(string(openAPI), key) {
			t.Fatalf("generated OpenAPI retains Clients export key %s", key)
		}
	}
	for path, retained := range map[string]string{
		"docs/api.md": "/clients", "docs/web.md": "/clients", "docs/capabilities.md": "| Clients |",
		"docs/mcp.md": "clients_",
	} {
		content, err := os.ReadFile(filepath.Join(output, path))
		if err != nil || strings.Contains(string(content), retained) {
			t.Fatalf("generated %s retains Clients documentation %q: error = %v", path, retained, err)
		}
	}
	capabilities, err := os.ReadFile(filepath.Join(output, "docs/capabilities.md"))
	if err != nil || strings.Contains(string(capabilities), "Client timeline") {
		t.Fatalf("generated capabilities retain Client timeline documentation: error = %v", err)
	}
	if err := runCommand(output, "go", "build", "./..."); err != nil {
		t.Fatalf("generated application without Clients does not build: %v", err)
	}
	// go build skips test files; vet compiles the MCP tests that the generation rewrote.
	if err := runCommand(output, "go", "vet", "./internal/mcpserver/", "./internal/bootstrap/"); err != nil {
		t.Fatalf("generated MCP tests without Clients do not compile: %v", err)
	}
	// The export ships in every app, so a Clients-off app must not query client tables
	// or wire a client exporter.
	for _, dir := range []string{"internal/portability", "internal/bootstrap"} {
		files, err := filepath.Glob(filepath.Join(output, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, retained := range []string{"client_fields", "client_field_options", "FROM clients", "WithClients(clientService)"} {
				if strings.Contains(string(raw), retained) {
					t.Errorf("generated application without Clients retains %q in %s", retained, file)
				}
			}
		}
	}
	if err := runCommand(output, "go", "test", "./..."); err != nil {
		t.Fatalf("generated application without Clients does not pass its tests: %v", err)
	}
}

func TestGeneratedApplicationCompanyMigration(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "agent-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Agent Application",
		"-module", "example.com/acme/agent-app",
		"-repository", "https://github.com/acme/agent-app",
		"-security-url", "https://github.com/acme/agent-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("f", 40),
	}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	migrationPath := filepath.Join(output, "internal/platform/database/migrations/company_20250101000000_11111111-1111-4111-8111-111111111111_application.sql")
	if err := os.WriteFile(migrationPath, []byte("CREATE TABLE application_feature (id INTEGER PRIMARY KEY);\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	regression := `package database

import (
 "context"
 "path/filepath"
 "testing"
 "example.com/acme/agent-app/internal/platform/config"
)

func TestApplicationMigration42(t *testing.T) {
 ctx := context.Background()
 db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db")})
 if err != nil { t.Fatal(err) }
 defer db.Close()
 for i := 0; i < 2; i++ {
  if err := Migrate(ctx, db, config.SQLite); err != nil { t.Fatal(err) }
 }
 var count int
 if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM application_feature").Scan(&count); err != nil { t.Fatal(err) }
 if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed WHERE stream = 'company' AND migration_id = '11111111-1111-4111-8111-111111111111'").Scan(&count); err != nil || count != 1 { t.Fatalf("migration record count = %d, error = %v", count, err) }
}
`
	if err := os.WriteFile(filepath.Join(output, "internal/platform/database/application_migration_test.go"), []byte(regression), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(output, "go", "test", "./internal/platform/database", "-run", "^TestApplicationMigration42$"); err != nil {
		t.Fatalf("generated application migration 42: %v", err)
	}
}
