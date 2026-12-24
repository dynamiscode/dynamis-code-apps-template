package engagement

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestListAssigneeRequiresMembersRead(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "assigned@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, boot.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "List reader", Grants: []identity.RoleGrant{
		{Permission: "clients:read"}, {Permission: "engagements:read"}, {Permission: "engagement_stages:read"},
	}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %v %v", roles, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}

	svc := NewService(db, config.SQLite, auth)
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	stage, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Assigned elsewhere", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAssignee(ctx, owner, boot.WorkspaceID, created.ID, boot.UserID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	other := boot.UserID
	for _, input := range []ListInput{
		{Page: 1, Limit: 10, Sort: "assignee", Direction: "asc"},
		{Page: 1, Limit: 10, AssigneeID: &other},
	} {
		if _, err := svc.List(ctx, actor, boot.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("List %+v = %v, want ErrForbidden", input, err)
		}
		if _, err := svc.ListView(ctx, actor, boot.WorkspaceID, input, false); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("ListView %+v = %v, want ErrForbidden", input, err)
		}
	}
	self := user
	if page, err := svc.List(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 10, AssigneeID: &self}); err != nil || page.Total != 0 {
		t.Fatalf("self assignee filter = %+v, %v", page, err)
	}
	if view, err := svc.ListView(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 10}, false); err != nil || view.Page.Total != 1 {
		t.Fatalf("list view = %+v, %v", view, err)
	}
}
