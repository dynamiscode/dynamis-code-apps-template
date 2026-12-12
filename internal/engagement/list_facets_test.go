package engagement

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func facetSum(entries []FacetCount) int {
	total := 0
	for _, entry := range entries {
		total += entry.Count
	}
	return total
}

func facetCount(t *testing.T, page Page, dimension, value string) int {
	t.Helper()
	for _, entry := range page.Facets[dimension] {
		if entry.Value == value {
			return entry.Count
		}
	}
	return 0
}

func TestListFacetsExcludeSelfAndConditionalReader(t *testing.T) {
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
	// Assignee-conditional reader without members:read.
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Assigned", Grants: []identity.RoleGrant{
		{Permission: "clients:read"}, {Permission: "engagement_stages:read"},
		{Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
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
	stage1, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	stage2, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Won", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	create := func(name string, stage StageID, assignee identity.UserID) {
		t.Helper()
		e, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: name, ClientID: client.ID, StageID: stage}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if assignee != 0 {
			if err := svc.SetAssignee(ctx, owner, boot.WorkspaceID, e.ID, assignee, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	create("A", stage1.ID, boot.UserID)
	create("B", stage1.ID, 0)
	create("C", stage2.ID, user)
	create("D", stage2.ID, user)

	// Full reader with a stage filter: stage facets exclude the stage filter
	// (sum to the unfiltered total), assignee facets keep it (sum to Total).
	page, err := svc.List(ctx, owner, boot.WorkspaceID, ListInput{Page: 1, Limit: 10, StageID: stage1.ID})
	if err != nil || page.Total != 2 {
		t.Fatalf("owner stage-filtered: %+v %v", page, err)
	}
	if got := facetSum(page.Facets["stage"]); got != 4 {
		t.Fatalf("stage facet sum = %d, want 4: %+v", got, page.Facets)
	}
	if facetCount(t, page, "stage", stage1.ID.String()) != 2 || facetCount(t, page, "stage", stage2.ID.String()) != 2 {
		t.Fatalf("stage facets = %+v", page.Facets["stage"])
	}
	if got := facetSum(page.Facets["assignee"]); got != page.Total {
		t.Fatalf("assignee facet sum = %d, want total %d: %+v", got, page.Total, page.Facets["assignee"])
	}
	if facetCount(t, page, "assignee", boot.UserID.String()) != 1 || facetCount(t, page, "assignee", "unassigned") != 1 {
		t.Fatalf("assignee facets = %+v", page.Facets["assignee"])
	}

	// Full reader with an assignee filter: assignee facets exclude it, stage
	// facets keep it.
	page, err = svc.List(ctx, owner, boot.WorkspaceID, ListInput{Page: 1, Limit: 10, AssigneeID: &boot.UserID})
	if err != nil || page.Total != 1 {
		t.Fatalf("owner assignee-filtered: %+v %v", page, err)
	}
	if got := facetSum(page.Facets["assignee"]); got != 4 {
		t.Fatalf("assignee facet sum = %d, want 4: %+v", got, page.Facets["assignee"])
	}
	if facetCount(t, page, "assignee", user.String()) != 2 || facetCount(t, page, "assignee", "unassigned") != 1 {
		t.Fatalf("assignee facets = %+v", page.Facets["assignee"])
	}
	if got := facetSum(page.Facets["stage"]); got != page.Total {
		t.Fatalf("stage facet sum = %d, want total %d: %+v", got, page.Total, page.Facets["stage"])
	}

	// Conditional reader sees only own-assigned rows: facet counts exclude
	// the non-owned rows, and the assignee dimension is degraded-empty
	// (absent) because the reader cannot read members.
	page, err = svc.List(ctx, actor, boot.WorkspaceID, ListInput{Page: 1, Limit: 10, StageID: stage1.ID})
	if err != nil || page.Total != 0 {
		t.Fatalf("conditional stage-filtered: %+v %v", page, err)
	}
	if got := facetSum(page.Facets["stage"]); got != 2 {
		t.Fatalf("conditional stage facet sum = %d, want 2 (own-assigned only): %+v", got, page.Facets["stage"])
	}
	if facetCount(t, page, "stage", stage1.ID.String()) != 0 || facetCount(t, page, "stage", stage2.ID.String()) != 2 {
		t.Fatalf("conditional stage facets = %+v", page.Facets["stage"])
	}
	if _, ok := page.Facets["assignee"]; ok {
		t.Fatalf("assignee facets leaked to non-member reader: %+v", page.Facets["assignee"])
	}
}
