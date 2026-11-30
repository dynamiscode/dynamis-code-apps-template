package intake

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestLinkManagementRequiresCurrentIntakeGrant(t *testing.T) {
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
	owner := identity.Principal{UserID: boot.UserID, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}
	var user identity.UserID
	var member identity.MemberID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "manager@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, boot.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Manager", Grants: []identity.RoleGrant{{Permission: "workspace:update"}}}}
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
	role := roles[0]
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{role.ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}
	svc := NewService(db, config.SQLite, auth)
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	if _, err := svc.Create(ctx, actor, boot.WorkspaceID, "Consent", identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("workspace-only create = %v", err)
	}
	role.Grants = []identity.RoleGrant{{Permission: "public_intake:manage"}}
	change = identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	token, err := svc.Create(ctx, actor, boot.WorkspaceID, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetToken(ctx, actor, boot.WorkspaceID); err != nil || got != token {
		t.Fatalf("get token = %q, %v", got, err)
	}
	settings, err := svc.GetSettings(ctx, actor, boot.WorkspaceID)
	if err != nil || !settings.Active || settings.StageAvailabilityKnown {
		t.Fatalf("intake-only settings = %+v, %v", settings, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Disable(ctx, actor, boot.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked disable = %v", err)
	}
	if _, _, err := svc.Resolve(ctx, token); err != nil {
		t.Fatalf("public capability after revocation = %v", err)
	}
}
