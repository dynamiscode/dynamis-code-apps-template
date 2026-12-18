package scaffold

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGenerateReplySourceProfiles(t *testing.T) {
	for _, withCatalog := range []bool{false, true} {
		name := "clients"
		if withCatalog {
			name = "clients-catalog"
		}
		t.Run(name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}
			if withCatalog {
				input.Capabilities = append(input.Capabilities, CapabilityCatalog)
			}
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(destination, "internal", "replysources", "reply_sources.go")); err != nil {
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(destination, "internal", "appmodules", "catalog", "clients", "reply_facts.go"))
			if withCatalog && err != nil || !withCatalog && !os.IsNotExist(err) {
				t.Fatalf("catalog fact adapter: %v", err)
			}
			catalogImport, catalogSource := "", ""
			if withCatalog {
				catalogImport = fmt.Sprintf("catalogmigrations %q", input.Module+"/internal/appmodules/catalog/migrations")
				catalogSource = ", catalogmigrations.Migrations()"
			}
			testSource := fmt.Sprintf(`package generated
import (
	"context"
	"testing"
	%q
	coremigrations %q
	clientmigrations %q
	%[4]s
	%q
	%q
	%q
)
func TestCuratedReplySourceInProfile(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil { t.Fatal(err) }
	defer db.Close()
	if err := database.MigrateFrom(ctx, db, config.SQLite, coremigrations.Migrations(), clientmigrations.Migrations()%s); err != nil { t.Fatal(err) }
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil { t.Fatal(err) }
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email:"profile@example.invalid", Password:"long-enough-password", WorkspaceName:"Profile"}, identity.AuditContext{})
	if err != nil { t.Fatal(err) }
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil { t.Fatal(err) }
	service := replysources.NewService(db, auth)
	id, err := service.SaveReplySource(ctx, actor, owner.WorkspaceID, 0, 0, replysources.ReplySourceInput{Kind:"answer",Question:"Question?",Answer:"Answer."})
	if err != nil { t.Fatal(err) }
	preview, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || preview.Status != "Draft" { t.Fatalf("draft: %%+v %%v", preview, err) }
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, preview); err != nil { t.Fatal(err) }
	current, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || current.Status != "Approved" { t.Fatalf("approved: %%+v %%v", current, err) }
}
`, input.Module+"/internal/identity", input.Module+"/internal/appmodules/core/migrations", input.Module+"/internal/appmodules/clients/migrations", catalogImport, input.Module+"/internal/platform/config", input.Module+"/internal/platform/database", input.Module+"/internal/replysources", catalogSource)
			if err := os.WriteFile(filepath.Join(destination, "internal/appmodules/generated/profile_reply_sources_test.go"), []byte(testSource), 0o600); err != nil {
				t.Fatal(err)
			}
			command := exec.Command("go", "test", "./internal/appmodules/generated", "-run", "^TestCuratedReplySourceInProfile$")
			command.Dir = destination
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("run generated profile: %v\n%s", err, output)
			}
		})
	}
}
