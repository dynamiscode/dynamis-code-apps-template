package workspaceemail

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagedConnectionLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := NewService(db, config.Postgres, auth, keys, nil, slog.Default())
	service.login = func(context.Context, config.Mail, string) error { return nil }
	input := validInput("")
	input.Username = ""
	if err := service.Save(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var middle, target identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Middle", now).Scan(&middle); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)`, middle, owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	middleActor, err := auth.Authorize(ctx, owner.UserID, middle, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	lower := input
	lower.SenderAddress = "lower@example.com"
	if err := service.Save(ctx, middleActor, middle, lower, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Child", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []struct{ child, parent identity.WorkspaceID }{{middle, owner.WorkspaceID}, {target, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES ($1, $2, $3, $4)`, edge.child, edge.parent, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
			t.Fatal(err)
		}
	}
	lowerView, err := service.Managed(ctx, middleActor, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyManaged(ctx, middleActor, target, lowerView.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err := service.Managed(ctx, actor, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyManaged(ctx, actor, target, view.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SenderFor(ctx, target.String()); err != nil {
		t.Fatal(err)
	}
	view, err = service.Managed(ctx, actor, target)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Effective.Locked || view.Effective.SenderAddress != input.SenderAddress {
		t.Fatalf("wrong effective connection: %+v", view.Effective)
	}
	if view.AfterRemoval.SenderAddress != lower.SenderAddress {
		t.Fatalf("wrong inherited fallback: %+v", view.AfterRemoval)
	}
	if err := service.RemoveManaged(ctx, actor, target, view.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	lowerView, err = service.Managed(ctx, middleActor, target)
	if err != nil {
		t.Fatal(err)
	}
	if lowerView.Effective.SenderAddress != lower.SenderAddress {
		t.Fatalf("lower connection not restored: %+v", lowerView.Effective)
	}
	if err := service.RemoveManaged(ctx, middleActor, target, lowerView.ReviewToken, identity.AuditContext{}); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("missing fallback: %v", err)
	}
	if _, err := auth.UpdateManagedWorkspaceGrants(ctx, actor, middle, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Managed(ctx, actor, target); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked authority: %v", err)
	}
	if _, err := service.SenderFor(ctx, target.String()); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("sender survived revocation: %v", err)
	}
}
