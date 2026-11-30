package identity

import (
	"context"
	"errors"
	"testing"
)

func TestLegacyCreationCannotCreateRolelessMembers(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	user := insertUser(t, service, db, "legacy-member@example.com")
	if err := service.AddMember(ctx, owner, user, Member, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless member creation = %v", err)
	}
	if _, err := service.CreateInvitation(ctx, owner, "legacy-invite@example.com", Member, 0, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless invitation = %v", err)
	}
	if _, err := service.CreateSCIMUser(ctx, owner, SCIMUserInput{UserName: "legacy-scim@example.com"}, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless SCIM creation = %v", err)
	}
	var members, invitations, users int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, bootstrap.WorkspaceID, user).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM invitations WHERE workspace_id = ? AND email = ?`, bootstrap.WorkspaceID, "legacy-invite@example.com").Scan(&invitations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, "legacy-scim@example.com").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if members != 0 || invitations != 0 || users != 0 {
		t.Fatalf("partial writes: members=%d invitations=%d users=%d", members, invitations, users)
	}
}
