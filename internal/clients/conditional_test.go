package clients

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func conditionalFixture(t *testing.T, grants []identity.RoleGrant) (fixture, identity.Principal, identity.WorkspaceRole) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	owner.AuthMethod = "test"
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "member@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, bootstrap.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Test role", Grants: grants}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: bootstrap.WorkspaceID, AuthMethod: "test"}
	return fixture{ctx: ctx, db: db, auth: auth, service: NewService(db, config.SQLite, auth, 50), owner: owner, workspaceID: bootstrap.WorkspaceID}, actor, roles[0]
}

func TestConditionalClientVisibilityAndRevocation(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	f, actor, role := conditionalFixture(t, []identity.RoleGrant{{Permission: clientRead, Conditions: own}, {Permission: clientCreate}, {Permission: clientUpdate, Conditions: own}})
	audit := identity.AuditContext{}
	hidden, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "match hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	first, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "match first"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "match second"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range []ClientID{second.ID, first.ID} {
		got, err := f.service.List(f.ctx, actor, f.workspaceID, ListInput{Search: "match", Page: page + 1, Limit: 1})
		if err != nil || got.Total != 2 || len(got.Clients) != 1 || got.Clients[0].ID != want {
			t.Fatalf("page %d: %+v %v", page+1, got, err)
		}
	}
	if _, err := f.service.Get(f.ctx, actor, f.workspaceID, hidden.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden get = %v", err)
	}
	name := "denied"
	if _, err := f.service.Update(f.ctx, actor, f.workspaceID, hidden.ID, hidden.Version, UpdateInput{DisplayName: &name}, audit); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden update = %v", err)
	}
	role.Grants = nil
	change := identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	preview, err := f.auth.PreviewWorkspaceRoleChange(f.ctx, f.owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApplyWorkspaceRoleChange(f.ctx, f.owner, change, preview.PreviewToken, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.List(f.ctx, actor, f.workspaceID, ListInput{Limit: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked list = %v", err)
	}
	if _, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "revoked"}, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked create = %v", err)
	}
}

func TestWriteOnlyClientMutationsCommitWithoutDisclosure(t *testing.T) {
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientCreate}, {Permission: clientUpdate}, {Permission: clientArchive}, {Permission: clientDelete}, {Permission: "engagements:delete"}})
	audit := identity.AuditContext{}
	created, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "write only"}, audit)
	if err != nil || created.ID != 0 {
		t.Fatalf("create = %+v, %v", created, err)
	}
	page, err := f.service.List(f.ctx, f.owner, f.workspaceID, ListInput{Limit: 10})
	if err != nil || len(page.Clients) != 1 || page.Clients[0].CreatedByUserID == nil || *page.Clients[0].CreatedByUserID != actor.UserID {
		t.Fatalf("owner list = %+v, %v", page, err)
	}
	client := page.Clients[0]
	name := "updated"
	updated, err := f.service.Update(f.ctx, actor, f.workspaceID, client.ID, client.Version, UpdateInput{DisplayName: &name}, audit)
	if err != nil || updated.ID != 0 {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	client, err = f.service.Get(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || client.DisplayName != name {
		t.Fatalf("owner get = %+v, %v", client, err)
	}
	archived, err := f.service.Archive(f.ctx, actor, f.workspaceID, client.ID, audit)
	if err != nil || archived.ID != 0 {
		t.Fatalf("archive = %+v, %v", archived, err)
	}
	if err := f.service.BulkDelete(f.ctx, actor, f.workspaceID, []ClientID{client.ID}, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Get(f.ctx, f.owner, f.workspaceID, client.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted get = %v", err)
	}
}

func TestConditionalDeletionFeedAndCreatorRemoval(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientRead, Conditions: own}, {Permission: clientCreate}})
	audit := identity.AuditContext{}
	visible, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.Delete(f.ctx, f.owner, f.workspaceID, visible.ID, audit); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Delete(f.ctx, f.owner, f.workspaceID, hidden.ID, audit); err != nil {
		t.Fatal(err)
	}
	feed, err := f.service.Changes(f.ctx, actor, f.workspaceID, changeOrigin, 1)
	if err != nil || len(feed.Changes) != 1 || feed.Changes[0].ClientID != visible.ID || feed.Changes[0].Action != "created" {
		t.Fatalf("visible creation feed = %+v, %v", feed, err)
	}
	next, err := f.service.Changes(f.ctx, actor, f.workspaceID, feed.Next, 1)
	if err != nil || len(next.Changes) != 1 || next.Changes[0].ClientID != visible.ID || next.Changes[0].Action != "deleted" {
		t.Fatalf("visible deletion feed = %+v, %v", next, err)
	}
	last, err := f.service.Changes(f.ctx, actor, f.workspaceID, next.Next, 1)
	if err != nil || len(last.Changes) != 0 {
		t.Fatalf("hidden deletion feed = %+v, %v", last, err)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM users WHERE id = ?`, actor.UserID); err != nil {
		t.Fatal(err)
	}
	var creator any
	if err := f.db.QueryRowContext(f.ctx, `SELECT created_by_user_id FROM client_events WHERE client_id = ? AND event_type = 'deleted'`, visible.ID).Scan(&creator); err != nil || creator != nil {
		t.Fatalf("deleted creator = %v, %v", creator, err)
	}
}

func TestClientPredicateGrantUnionAndFailClosed(t *testing.T) {
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientCreate}})
	audit := identity.AuditContext{}
	own, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "own"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	_ = own
	if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "other"}, audit); err != nil {
		t.Fatal(err)
	}
	created := identity.RoleConditionCreatedByCurrentMember
	unsupported := identity.RoleConditionAssignedToCurrentMember
	cases := []struct {
		grants [][]identity.RoleCondition
		want   int
	}{
		{[][]identity.RoleCondition{{created}}, 1},
		{[][]identity.RoleCondition{{created, unsupported}}, 0},
		{[][]identity.RoleCondition{{created, unsupported}, {created}}, 1},
		{[][]identity.RoleCondition{{created}, {}}, 2},
		{nil, 0},
	}
	for _, tc := range cases {
		predicate, args := clientPredicate(identity.ResourceAccessPlan{UserID: actor.UserID, Grants: tc.grants})
		var count int
		if err := f.db.QueryRowContext(f.ctx, "SELECT COUNT(*) FROM clients WHERE "+predicate, args...).Scan(&count); err != nil || count != tc.want {
			t.Fatalf("grants %v: count %d, error %v; want %d", tc.grants, count, err, tc.want)
		}
	}
}

func TestExportFiltersConditionalAccessWithoutLeakingData(t *testing.T) {
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{
		{Permission: "exports:create"},
		{Permission: "members:read"},
		{Permission: "audit:read"},
		{Permission: "engagement_stages:read"},
		{Permission: "engagements:read"},
		{Permission: clientFieldsRead},
		{Permission: clientRead, Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	})
	if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "hidden"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(f.db, config.SQLite, f.auth, 100, 1<<20, f.service)
	data, err := exporter.Export(f.ctx, actor, f.workspaceID, identity.AuditContext{})
	if err != nil || strings.Contains(string(data), "hidden") {
		t.Fatalf("conditional export returned %q, %v", data, err)
	}
	if _, err := exporter.Export(f.ctx, f.owner, f.workspaceID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	token, err := f.auth.CreateAPIToken(f.ctx, f.owner, "limited export", []identity.Permission{"exports:create", identity.RolesRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := f.auth.AuthenticateAPIToken(f.ctx, token.Secret, "exports:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	data, err = exporter.Export(f.ctx, scoped, f.workspaceID, identity.AuditContext{})
	if err != nil || strings.Contains(string(data), "hidden") {
		t.Fatalf("scoped export returned %q, %v", data, err)
	}
}

func TestClientResponsesConcealRelatedData(t *testing.T) {
	t.Run("creator", func(t *testing.T) {
		f, actor, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientRead}})
		client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "visible"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.service.Get(f.ctx, actor, f.workspaceID, client.ID)
		if err != nil || got.CreatedByUserID != nil {
			t.Fatalf("creator = %v, %v", got.CreatedByUserID, err)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		f, actor, _ := conditionalFixture(t, []identity.RoleGrant{
			{Permission: clientCreate},
			{Permission: clientRead, Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
		})
		client, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "own"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(f.ctx, `UPDATE clients SET possible_duplicate = ? WHERE id = ?`, true, client.ID); err != nil {
			t.Fatal(err)
		}
		got, err := f.service.Get(f.ctx, actor, f.workspaceID, client.ID)
		if err != nil || got.PossibleDuplicate {
			t.Fatalf("duplicate flag = %v, %v", got.PossibleDuplicate, err)
		}
	})
}

func TestConditionalBulkAndArchivedCount(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{
		{Permission: clientRead, Conditions: own},
		{Permission: clientCreate},
		{Permission: clientArchive, Conditions: own},
	})
	audit := identity.AuditContext{}
	visible, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Archive(f.ctx, f.owner, f.workspaceID, hidden.ID, audit); err != nil {
		t.Fatal(err)
	}
	if err := f.service.BulkArchive(f.ctx, actor, f.workspaceID, []ClientID{visible.ID, hidden.ID, 999999}, audit, true); err != nil {
		t.Fatal(err)
	}
	count, err := f.service.CountArchived(f.ctx, actor, f.workspaceID)
	if err != nil || count != 1 {
		t.Fatalf("visible archived count = %d, %v", count, err)
	}
	got, err := f.service.Get(f.ctx, f.owner, f.workspaceID, visible.ID)
	if err != nil || got.ArchivedAt == nil {
		t.Fatalf("authorized client = %+v, %v", got, err)
	}
}
