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

func TestStageMoveConfirmationAndClassification(t *testing.T) {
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, config.SQLite, auth)
	lost, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Lost", Kind: "lost"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	open, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	won, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Won", Kind: "won"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Work", ClientID: client.ID, StageID: open.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetNextAction(ctx, owner, boot.WorkspaceID, e.ID, NextAction{Text: "Call", DueDate: time.Now().UTC().Format("2006-01-02"), OwnerID: boot.UserID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil || len(snapshot) != 3 || snapshot[0].ID != open.ID || snapshot[1].ID != won.ID || snapshot[2].ID != lost.ID {
		t.Fatalf("group order: %+v %v", snapshot, err)
	}
	ids := []StageID{won.ID, open.ID, lost.ID}
	count, err := svc.StageEngagementCount(ctx, owner, boot.WorkspaceID, open.ID)
	if err != nil || count != 1 {
		t.Fatalf("count: %d %v", count, err)
	}
	other, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherOwner, err := auth.Authorize(ctx, boot.UserID, other, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StageEngagementCount(ctx, otherOwner, other, open.ID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign count: %v", err)
	}
	if err := svc.MoveStages(ctx, otherOwner, other, snapshot, ids, open.ID, "won", count, true, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("foreign move: %v", err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", count, false, identity.AuditContext{}); !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("unconfirmed: %v", err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", 0, true, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("changed count: %v", err)
	}
	second, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Later", ClientID: client.ID, StageID: open.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", count, true, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("new engagement: %v", err)
	}
	if second.ID == e.ID {
		t.Fatal("engagement IDs must differ")
	}
	count = 2
	if err := svc.MoveStages(ctx, identity.Principal{}, boot.WorkspaceID, snapshot, ids, open.ID, "won", count, true, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized: %v", err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", count, true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", count, true, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("stale snapshot: %v", err)
	}
	got, err := svc.Get(ctx, owner, boot.WorkspaceID, e.ID)
	if err != nil || got.StageID != open.ID || len(got.History) != 0 || got.NextAction.Text != "Call" {
		t.Fatalf("engagement changed: %+v %v", got, err)
	}
	dashboard, err := svc.Dashboard(ctx, owner, boot.WorkspaceID, 1, 10)
	if err != nil || dashboard.Today != 0 || len(dashboard.Stages) != 0 {
		t.Fatalf("dashboard: %+v %v", dashboard, err)
	}
	queue, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Filter: ActionQueueToday, Page: 1, Limit: 10})
	if err != nil || len(queue.Entries) != 0 {
		t.Fatalf("queue: %+v %v", queue, err)
	}
	if err := svc.ArchiveStage(ctx, owner, boot.WorkspaceID, open.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	snapshot, err = svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, ids, open.ID, "won", 0, false, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("archived move: %v", err)
	}
}

func TestStageMoveWithinGroupPreservesArchived(t *testing.T) {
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, config.SQLite, auth)
	first, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "First", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Archived", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	last, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Last", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveStage(ctx, owner, boot.WorkspaceID, archived.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, []StageID{last.ID, last.ID, archived.ID}, last.ID, "open", 0, false, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, []StageID{last.ID, first.ID}, last.ID, "open", 0, false, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("incomplete: %v", err)
	}
	order := []StageID{last.ID, first.ID, archived.ID}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, order, last.ID, "open", 0, false, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, owner, boot.WorkspaceID, snapshot, order, last.ID, "open", 0, false, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("stale order: %v", err)
	}
	stages, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil || len(stages) != 3 || stages[0].ID != last.ID || stages[1].ID != first.ID || stages[2].ID != archived.ID || !stages[2].Archived {
		t.Fatalf("stages: %+v %v", stages, err)
	}
	results := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			results <- svc.MoveStages(ctx, owner, boot.WorkspaceID, stages, []StageID{first.ID, last.ID, archived.ID}, first.ID, "open", 0, false, identity.AuditContext{})
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrStaleStages)) || (b == nil && errors.Is(a, ErrStaleStages))) {
		t.Fatalf("concurrent moves: %v, %v", a, b)
	}
}

func TestStagePermissionsAndConditionalCounts(t *testing.T) {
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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "member@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, boot.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Stage manager", Grants: []identity.RoleGrant{
		{Permission: "engagement_stages:read"},
		{Permission: "engagement_stages:create"},
		{Permission: "engagement_stages:update"},
		{Permission: "engagement_stages:archive"},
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
	stage, err := svc.CreateStage(ctx, actor, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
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
	count, err := svc.StageEngagementCount(ctx, actor, boot.WorkspaceID, stage.ID)
	if err != nil || count != 1 {
		t.Fatalf("visible count: %d %v", count, err)
	}
	snapshot, err := svc.ListStages(ctx, actor, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveStages(ctx, actor, boot.WorkspaceID, snapshot, []StageID{stage.ID}, stage.ID, "won", count, true, identity.AuditContext{}); err != nil {
		t.Fatalf("move with visible count: %v", err)
	}
	if err := svc.ArchiveStage(ctx, actor, boot.WorkspaceID, stage.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	role := roles[0]
	role.Grants = []identity.RoleGrant{{Permission: "engagement_stages:create"}, {Permission: "engagement_stages:update"}, {Permission: "engagement_stages:read"}}
	change = identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StageEngagementCount(ctx, actor, boot.WorkspaceID, stage.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("count without engagement read: %v", err)
	}
	role.Grants = []identity.RoleGrant{{Permission: "engagement_stages:create"}}
	roles, err = auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %v %v", roles, err)
	}
	change.ExpectedVersion = roles[0].Version
	change.Draft = role.WorkspaceRoleDraft
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateStage(ctx, actor, boot.WorkspaceID, StageInput{Name: "Write only", Kind: "open"}, identity.AuditContext{})
	if err != nil || created.ID != 0 {
		t.Fatalf("write-only create: %+v %v", created, err)
	}
	stages, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil || len(stages) != 2 || stages[0].Name != "Write only" {
		t.Fatalf("owner stages: %+v %v", stages, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListStages(ctx, actor, boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked list: %v", err)
	}
	if _, err := svc.CreateStage(ctx, actor, boot.WorkspaceID, StageInput{Name: "Denied", Kind: "open"}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked create: %v", err)
	}
	if err := svc.ArchiveStage(ctx, actor, boot.WorkspaceID, stage.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked archive: %v", err)
	}
	if err := svc.MoveStages(ctx, actor, boot.WorkspaceID, snapshot, []StageID{stage.ID}, stage.ID, "won", count, true, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked move: %v", err)
	}
}
