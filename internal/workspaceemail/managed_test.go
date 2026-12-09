package workspaceemail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

func TestManagedConnectionReviewRotationAndRevocation(t *testing.T) {
	ctx := context.Background()
	service, db, manager, _ := testService(t, &recordingSender{})
	var target identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&target); err != nil {
		t.Fatal(err)
	}
	grants := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":true,"delegate":true}}`
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, manager.WorkspaceID, time.Now().UTC().Format(time.RFC3339Nano), grants); err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("first-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err := service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Source.SenderAddress != "mailer@example.com" || !preview.AfterApply.Locked || !preview.AfterRemoval.InstanceDefault {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); !errors.Is(err, ErrManagedReviewStale) {
		t.Fatalf("stale review: %v", err)
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Effective.Locked || preview.Effective.ManagerID != manager.WorkspaceID {
		t.Fatalf("effective connection: %+v", preview.Effective)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("later-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.AppliedOutdated {
		t.Fatal("rotation did not warn that the snapshot needs reapplication")
	}
	login := service.login
	service.login = func(context.Context, config.Mail, string) error { return errors.New("later-secret") }
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err == nil || strings.Contains(err.Error(), "later-secret") {
		t.Fatalf("validation failure leaked credentials: %v", err)
	}
	service.login = login
	afterFailure, err := service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !afterFailure.AppliedOutdated || afterFailure.Effective != preview.Effective {
		t.Fatal("failed validation changed the effective snapshot")
	}
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if preview.AppliedOutdated {
		t.Fatal("reapplied snapshot is still outdated")
	}
	fallback := service.fallback
	service.fallback = nil
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RemoveManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("removal without fallback: %v", err)
	}
	service.fallback = fallback
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.AfterRemoval.Configured || !preview.AfterRemoval.InstanceDefault {
		t.Fatalf("instance fallback missing from removal preview: %+v", preview.AfterRemoval)
	}
	if err := service.RemoveManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	afterRemoval, err := service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if afterRemoval.Applied != nil || afterRemoval.Effective != preview.AfterRemoval {
		t.Fatalf("removal did not restore previewed fallback: %+v", afterRemoval)
	}
	if _, err := service.SenderFor(ctx, target.String()); err != nil {
		t.Fatalf("instance fallback unavailable after removal: %v", err)
	}
	if err := service.ApplyManaged(ctx, manager, target, afterRemoval.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.auth.UpdateManagedWorkspaceGrants(ctx, manager, target, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_email_connections WHERE workspace_id = ?`, target).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("revoked authority retained snapshot")
	}
}
