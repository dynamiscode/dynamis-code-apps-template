package clients

import (
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestClientDeleteRequiresUnconditionalEngagementDelete(t *testing.T) {
	f, actor, role := conditionalFixture(t, []identity.RoleGrant{
		{Permission: clientRead},
		{Permission: clientDelete},
		{Permission: "engagements:delete", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
	})
	audit := identity.AuditContext{}
	empty, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "empty"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	linked, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "linked"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	var stage int64
	if err := f.db.QueryRowContext(f.ctx, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, f.workspaceID).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO engagements (workspace_id, client_id, stage_id, notes, name) VALUES (?, ?, ?, '', 'Hidden')`, f.workspaceID, linked.ID, stage); err != nil {
		t.Fatal(err)
	}
	for _, id := range []ClientID{empty.ID, linked.ID, 999999} {
		if err := f.service.Delete(f.ctx, actor, f.workspaceID, id, audit); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("conditional delete = %v", err)
		}
	}
	if err := f.service.BulkDelete(f.ctx, actor, f.workspaceID, []ClientID{empty.ID, linked.ID}, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("conditional bulk delete = %v", err)
	}
	token, err := f.auth.CreateAPIToken(f.ctx, f.owner, "client only", []identity.Permission{clientDelete}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := f.auth.AuthenticateAPIToken(f.ctx, token.Secret, clientDelete, audit)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.Delete(f.ctx, scoped, f.workspaceID, linked.ID, audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("token without engagement scope = %v", err)
	}
	role.Grants = []identity.RoleGrant{{Permission: clientRead}, {Permission: clientDelete}, {Permission: "engagements:delete"}}
	change := identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	preview, err := f.auth.PreviewWorkspaceRoleChange(f.ctx, f.owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApplyWorkspaceRoleChange(f.ctx, f.owner, change, preview.PreviewToken, audit); err != nil {
		t.Fatal(err)
	}
	if err := f.service.BulkDelete(f.ctx, actor, f.workspaceID, []ClientID{empty.ID, linked.ID}, audit); err != nil {
		t.Fatal(err)
	}
	for _, id := range []ClientID{empty.ID, linked.ID} {
		if _, err := f.service.Get(f.ctx, f.owner, f.workspaceID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleted client = %v", err)
		}
	}
	var count int
	if err := f.db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM engagements WHERE workspace_id = ? AND client_id = ?`, f.workspaceID, linked.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining engagements = %d, %v", count, err)
	}
}
