package workspaceemail

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedConnectionPrecedenceAndLocalRestoration(t *testing.T) {
	ctx := context.Background()
	service, db, root, _ := testService(t, &recordingSender{})
	now := time.Now().UTC().Format(time.RFC3339Nano)
	makeWorkspace := func(name string) (identity.WorkspaceID, identity.Principal) {
		t.Helper()
		var id identity.WorkspaceID
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, id, root.UserID, identity.Owner, now); err != nil {
			t.Fatal(err)
		}
		actor, err := service.auth.Authorize(ctx, root.UserID, id, identity.WorkspaceUpdate)
		if err != nil {
			t.Fatal(err)
		}
		return id, actor
	}
	middle, middleActor := makeWorkspace("Middle")
	leaf, leafActor := makeWorkspace("Leaf")
	for _, entry := range []struct {
		actor   identity.Principal
		address string
	}{{root, "root@example.com"}, {middleActor, "middle@example.com"}, {leafActor, "local@example.com"}} {
		input := validInput("password")
		input.SenderAddress = entry.address
		if err := service.Save(ctx, entry.actor, entry.actor.WorkspaceID, input, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	grants := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":true,"delegate":true}}`
	for _, edge := range []struct{ child, parent identity.WorkspaceID }{{middle, root.WorkspaceID}, {leaf, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, now, grants); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(actor identity.Principal) {
		t.Helper()
		view, err := service.Managed(ctx, actor, leaf)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ApplyManaged(ctx, actor, leaf, view.ReviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	apply(middleActor)
	apply(root)
	settings, err := service.Get(ctx, leafActor, leaf)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Effective.SenderAddress != "root@example.com" || settings.SenderAddress != "local@example.com" {
		t.Fatalf("wrong highest control or lost local settings: %+v", settings)
	}
	view, err := service.Managed(ctx, root, leaf)
	if err != nil {
		t.Fatal(err)
	}
	if view.AfterRemoval.SenderAddress != "middle@example.com" {
		t.Fatalf("wrong fallback: %+v", view.AfterRemoval)
	}
	if err := service.RemoveManaged(ctx, root, leaf, view.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err = service.Managed(ctx, middleActor, leaf)
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.SenderAddress != "middle@example.com" || view.AfterRemoval.SenderAddress != "local@example.com" {
		t.Fatalf("wrong lower control: %+v", view)
	}
	if err := service.RemoveManaged(ctx, middleActor, leaf, view.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	settings, err = service.Get(ctx, leafActor, leaf)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Effective.Locked || settings.Effective.SenderAddress != "local@example.com" {
		t.Fatalf("local settings not restored: %+v", settings.Effective)
	}
}
