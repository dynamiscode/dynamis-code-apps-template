package webhooks

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWebhookActionsRespectTokenCeilingAndCurrentMembership(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	token, err := auth.CreateAPIToken(ctx, owner, "webhook creator", []identity.Permission{"webhooks:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.AuthenticateAPIToken(ctx, token.Secret, "webhooks:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	broadTokenID := webhookTestToken(t, auth, owner)
	input := CreateInput{Name: "test", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: broadTokenID}
	if created, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || created.Secret != "" {
		t.Fatalf("narrow token designated another token: %v", err)
	}
	input.TokenID = token.ID
	if created, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || created.Secret != "" {
		t.Fatalf("token without clients:read created webhook: %v", err)
	}
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"webhooks:create", "clients:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if created, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || created.Secret != "" {
		t.Fatalf("new scope exceeded authenticated snapshot: %v", err)
	}
	actor, err = auth.AuthenticateAPIToken(ctx, token.Secret, "webhooks:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var deniedCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM webhooks`).Scan(&deniedCount); err != nil || deniedCount != 0 {
		t.Fatalf("denied requests created %d webhooks: %v", deniedCount, err)
	}
	unsupported := actor
	unsupported.TokenKind = "unsupported"
	if value, err := service.Create(ctx, unsupported, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || value.Secret != "" {
		t.Fatalf("unsupported credential created webhook: %v", err)
	}
	created, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
	if err != nil || created.Secret == "" {
		t.Fatalf("same credential create: %v", err)
	}
	if _, err := service.List(ctx, actor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("list without read scope = %v", err)
	}
	if _, err := service.RotateSecret(ctx, actor, owner.WorkspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("rotate without rotate scope = %v", err)
	}
	if err := service.Delete(ctx, actor, owner.WorkspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("delete without delete scope = %v", err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?", owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "revoked", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create after membership removal = %v", err)
	}
}

func TestWebhookRoleGrantsAreIndependentAndCurrent(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name: "Webhook reader", Grants: []identity.RoleGrant{{Permission: identity.WebhooksRead}},
	}}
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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRowContext(ctx, "INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id", "webhook-reader@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, "INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id", owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := service.List(ctx, actor, owner.WorkspaceID); err != nil {
		t.Fatalf("read with role grant = %v", err)
	}
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "denied", URL: "https://example.com/hook", Events: []string{"client.created"}}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create without role grant = %v", err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.List(ctx, actor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("read after role removal = %v", err)
	}
}
