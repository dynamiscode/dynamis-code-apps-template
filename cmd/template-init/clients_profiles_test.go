package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestClientsOmissionPreservesWorkspaceCurrencyBackfill(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "internal", "platform", "database", "migrate.go"))
	if err != nil {
		t.Fatal(err)
	}
	pruned := string(disableClientsSource("internal/platform/database/migrate.go", raw))
	if strings.Contains(pruned, "fe3aa7cf-8c2e-4c3a-a717-71ca34327861") || !strings.Contains(pruned, "2a1c66a9-5f36-442c-8849-387cf5ca964b") || !strings.Contains(pruned, "backfillWorkspaceCurrencies(ctx, tx,") || !strings.Contains(pruned, "SELECT id, 'USD', 2, TRUE FROM workspaces") {
		t.Fatal("Clients omission must retain workspace currency migration and USD backfill")
	}
}

func TestGenerateAgentWithoutClientsStages(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "app")
	if err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Stage Application",
		"-module", "example.com/acme/stage-app",
		"-repository", "https://github.com/acme/stage-app",
		"-security-url", "https://github.com/acme/stage-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
	}, time.Now); err != nil {
		t.Fatal(err)
	}
	test := `package engagement

import (
	"context"
	"errors"
	"testing"

	"example.com/acme/stage-app/internal/identity"
	"example.com/acme/stage-app/internal/platform/config"
	"example.com/acme/stage-app/internal/platform/database"
)

func TestNoClientsStageLifecycle(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil { t.Fatal(err) }
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil { t.Fatal(err) }
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil { t.Fatal(err) }
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil { t.Fatal(err) }
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil { t.Fatal(err) }
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Stages", Grants: []identity.RoleGrant{
		{Permission: "engagement_stages:read"}, {Permission: "engagement_stages:create"},
		{Permission: "engagement_stages:update"}, {Permission: "engagement_stages:archive"},
	}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil { t.Fatal(err) }
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil { t.Fatal(err) }
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 { t.Fatalf("roles: %v %v", roles, err) }
	var user identity.UserID
	if err := db.QueryRowContext(ctx, "INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id", "stages@example.com", "2026-01-01T00:00:00Z").Scan(&user); err != nil { t.Fatal(err) }
	if err := auth.AddMember(ctx, owner, user, identity.Member, identity.AuditContext{}, roles[0].ID); err != nil { t.Fatal(err) }
	actor := identity.Principal{UserID: user, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}
	svc := NewService(db, config.SQLite, auth)
	stage, err := svc.CreateStage(ctx, actor, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil { t.Fatal(err) }
	stages, err := svc.ListStages(ctx, actor, boot.WorkspaceID)
	if err != nil || len(stages) != 1 { t.Fatalf("list: %+v %v", stages, err) }
	count, err := svc.StageEngagementCount(ctx, actor, boot.WorkspaceID, stage.ID)
	if err != nil || count != 0 { t.Fatalf("count: %d %v", count, err) }
	if _, err := svc.StageEngagementCount(ctx, actor, boot.WorkspaceID, stage.ID+1); !errors.Is(err, ErrInvalidInput) { t.Fatalf("missing stage: %v", err) }
	ids := []StageID{stage.ID}
	if err := svc.MoveStages(ctx, actor, boot.WorkspaceID, stages, ids, stage.ID, "won", 0, false, identity.AuditContext{}); !errors.Is(err, ErrConfirmationRequired) { t.Fatalf("confirmation: %v", err) }
	if err := svc.MoveStages(ctx, actor, boot.WorkspaceID, stages, ids, stage.ID, "won", 1, true, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) { t.Fatalf("stale count: %v", err) }
	if err := svc.MoveStages(ctx, actor, boot.WorkspaceID, stages, ids, stage.ID, "won", 0, true, identity.AuditContext{}); err != nil { t.Fatal(err) }
	if err := svc.ArchiveStage(ctx, actor, boot.WorkspaceID, stage.ID, identity.AuditContext{}); err != nil { t.Fatal(err) }
}
`
	if err := os.WriteFile(filepath.Join(output, "internal", "engagement", "no_clients_stage_test.go"), []byte(test), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(output, "go", "test", "./internal/engagement", "-run", "^TestNoClientsStageLifecycle$"); err != nil {
		t.Fatalf("generated stages: %v", err)
	}
}

func TestGenerateFilesProfileCombinations(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	commit := strings.Repeat("a", 40)
	for _, profiles := range []string{
		"Core,Identity,Files",
		"Core,Identity,Files,Catalog",
		"Core,Identity,Agent,Files",
		"Core,Identity,Agent,Files,Catalog",
		"Core,Identity,Agent,Files,Clients",
	} {
		t.Run(profiles, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "app")
			if err := run([]string{
				"-template-dir", root, "-output", output, "-name", "Files Application",
				"-module", "example.com/acme/files-app",
				"-repository", "https://github.com/acme/files-app",
				"-security-url", "https://github.com/acme/files-app/security/advisories/new",
				"-maintainer", "@acme/platform", "-profiles", profiles,
				"-source", "https://example.com/acme/template", "-commit", commit,
			}, time.Now); err != nil {
				t.Fatalf("generate application: %v", err)
			}
			raw, err := os.ReadFile(filepath.Join(output, "template.lock"))
			if err != nil {
				t.Fatal(err)
			}
			var lock lockFile
			if err := json.Unmarshal(raw, &lock); err != nil {
				t.Fatal(err)
			}
			if strings.Join(lock.Profiles, ",") != profiles || lock.Template.Commit != commit {
				t.Fatalf("generated lock = %+v", lock)
			}
			if _, err := os.Stat(filepath.Join(output, "internal/files")); err != nil {
				t.Fatalf("generated Files feature: %v", err)
			}
			if err := runCommand(output, "go", "test", "./internal/web", "-run", "^$"); err != nil {
				t.Fatalf("generated web package: %v", err)
			}
		})
	}
}

func TestGenerateWithClientsAndFilesProfilesBuilds(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	output := filepath.Join(t.TempDir(), "clients-files-app")
	err := run([]string{
		"-template-dir", root, "-output", output, "-name", "Clients and Files Application",
		"-module", "example.com/acme/clients-files-app",
		"-repository", "https://github.com/acme/clients-files-app",
		"-security-url", "https://github.com/acme/clients-files-app/security/advisories/new",
		"-maintainer", "@acme/platform", "-profiles", "Core,Identity,Agent,Files,Clients",
		"-source", "https://example.com/acme/template", "-commit", strings.Repeat("a", 40),
	}, time.Now)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, path := range []string{
		"internal/files", "internal/web/files.go",
		"internal/platform/database/migrations/template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql",
	} {
		if _, err := os.Stat(filepath.Join(output, path)); err != nil {
			t.Errorf("generated Clients+Files application is missing %s: %v", path, err)
		}
	}
	filesTempl := filepath.Join(output, "internal/web/files.templ")
	legacyFilesTemplate := filepath.Join(output, "internal/web/templates/files.html")
	if _, templErr := os.Stat(filesTempl); templErr != nil {
		if _, legacyErr := os.Stat(legacyFilesTemplate); legacyErr != nil {
			t.Fatalf("generated Clients+Files application has no Files view: templ error = %v; legacy template error = %v", templErr, legacyErr)
		}
	}
	assertClientProfileFeatures(t, output, true)
	if err := runCommand(output, "go", "test", "./..."); err != nil {
		t.Fatalf("generated Clients+Files application tests: %v", err)
	}
}

func assertClientProfileFeatures(t *testing.T, output string, withFiles bool) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(output, "internal/web/engagement_dashboard_test.go")); err != nil {
		t.Errorf("generated Clients application is missing engagement dashboard test: %v", err)
	}
	clientsRenderer, err := os.ReadFile(filepath.Join(output, "internal/web/clients.go"))
	if err != nil {
		t.Fatalf("read generated Clients renderer: %v", err)
	}
	renderer := string(clientsRenderer)
	for _, required := range []string{
		"data.FilesEnabled = h.filesEnabled",
		"data.ClientsEnabled = h.clientsEnabled",
	} {
		if !strings.Contains(renderer, required) {
			t.Errorf("generated Clients renderer lacks stable feature flag %q", required)
		}
	}
	for _, forbidden := range []string{
		"h.template.Lookup(", "data.FilesEnabled = h.files != nil", "data.ClientsEnabled = h.clients != nil",
	} {
		if strings.Contains(renderer, forbidden) {
			t.Errorf("generated Clients renderer depends on optional feature signal %q", forbidden)
		}
	}
	bootstrap, err := os.ReadFile(filepath.Join(output, "internal/bootstrap/app.go"))
	if err != nil {
		t.Fatalf("read generated bootstrap registration: %v", err)
	}
	registration := string(bootstrap)
	if !strings.Contains(registration, "webHandler.EnableClients(") {
		t.Error("generated Clients profile lacks EnableClients registration")
	}
	hasFilesRegistration := strings.Contains(registration, "webHandler.EnableFilesPreferences(")
	if hasFilesRegistration != withFiles {
		t.Errorf("generated Files registration = %t, want %t", hasFilesRegistration, withFiles)
	}
}
