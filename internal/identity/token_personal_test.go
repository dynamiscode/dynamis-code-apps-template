package identity

import (
	"context"
	"testing"
)

func TestRolelessMemberCanManageOwnTokens(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	user := insertUser(t, service, db, "token-owner@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, user, "token-authority", Permission("clients:read"))
	actor := mustAuthorize(t, service, user, bootstrap.WorkspaceID, Permission("clients:read"))
	token, err := service.CreateAPIToken(ctx, actor, "personal", []Permission{"clients:read"}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?)`, bootstrap.WorkspaceID, bootstrap.WorkspaceID, user); err != nil {
		t.Fatal(err)
	}
	actor, err = service.authorize(ctx, db, user, bootstrap.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := service.ListAPITokens(ctx, actor)
	if err != nil || len(tokens) != 1 {
		t.Fatalf("roleless personal token list = %v, %v", tokens, err)
	}
	if err := service.RevokeAPIToken(ctx, actor, token.ID, AuditContext{}); err != nil {
		t.Fatalf("roleless personal token revoke = %v", err)
	}
}
