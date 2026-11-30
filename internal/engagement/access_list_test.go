package engagement

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestListConditionalVisibilityBeforePagination(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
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
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "member@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, boot.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Assigned", Grants: []identity.RoleGrant{
		{Permission: "clients:read"}, {Permission: "engagement_stages:read"},
		{Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
		{Permission: "engagements:create", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
		{Permission: "engagements:update", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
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
	input := Input{Name: "Created", ClientID: client.ID, StageID: stage.ID}
	token, err := auth.CreateAPIToken(ctx, actor, "conditional create", []identity.Permission{"engagements:create", "engagement_stages:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	credential, err := auth.AuthenticateAPIToken(ctx, token.Secret, "engagements:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, principal := range []identity.Principal{actor, credential} {
		if _, err := svc.Create(ctx, principal, boot.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("conditional unassigned create: %v", err)
		}
	}
	var createdCount, auditCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM engagements WHERE workspace_id = ?`, boot.WorkspaceID).Scan(&createdCount); err != nil || createdCount != 0 {
		t.Fatalf("denied create rows: %d %v", createdCount, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'engagement.created'`, boot.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 0 {
		t.Fatalf("denied create audit: %d %v", auditCount, err)
	}
	unconditional := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Create all", Grants: []identity.RoleGrant{{Permission: "engagements:create"}}}}
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, owner, unconditional, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, unconditional, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	allRoles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(allRoles) != 2 {
		t.Fatalf("roles: %v %v", allRoles, err)
	}
	roleIDs := []identity.WorkspaceRoleID{allRoles[0].ID, allRoles[1].ID}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, roleIDs, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	limited, err := auth.CreateAPIToken(ctx, actor, "no create scope", []identity.Permission{"engagement_stages:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limitedPrincipal, err := auth.AuthenticateAPIToken(ctx, limited.Secret, "clients:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, limitedPrincipal, boot.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create without token scope: %v", err)
	}
	if _, err := svc.Create(ctx, credential, boot.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatalf("unconditional alternative: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM engagements WHERE workspace_id = ? AND assignee_id IS NULL`, boot.WorkspaceID).Scan(&createdCount); err != nil || createdCount != 1 {
		t.Fatalf("unconditional create rows: %d %v", createdCount, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	visible, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Visible", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Hidden", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET assignee_id = ? WHERE id = ?`, user, visible.ID); err != nil {
		t.Fatal(err)
	}
	page, err := svc.List(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 1})
	if err != nil || page.Total != 1 || len(page.Engagements) != 1 || page.Engagements[0].ID != visible.ID {
		t.Fatalf("page: %+v %v", page, err)
	}
	dashboard, err := svc.Dashboard(ctx, actor, boot.WorkspaceID, 1, 10)
	if err != nil || len(dashboard.Stages) != 1 || dashboard.Stages[0].Count != 1 {
		t.Fatalf("dashboard: %+v %v", dashboard, err)
	}
	if err := svc.SetName(ctx, actor, boot.WorkspaceID, visible.ID, "Updated", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET assignee_id = NULL WHERE id = ?`, visible.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetName(ctx, actor, boot.WorkspaceID, visible.ID, "Denied", identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("lost assignment: %v", err)
	}
	page, err = svc.List(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 1})
	if err != nil || page.Total != 0 {
		t.Fatalf("after reassignment: %+v %v", page, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.List(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked: %v", err)
	}
}
