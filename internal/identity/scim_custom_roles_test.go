package identity

import (
	"context"
	"errors"
	"testing"
)

func TestSCIMCustomRoleProvisioning(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, SCIMManage)
	input := SCIMUserInput{ExternalID: "directory-user", UserName: "provisioned@example.com"}
	if _, err := service.CreateSCIMUser(ctx, owner, input, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("create without default role: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, input.UserName).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial user: count=%d err=%v", count, err)
	}
	for _, id := range []string{"custom-a", "custom-b"} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', '[]')`, boot.WorkspaceID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.SetSCIMDefaultRole(ctx, owner, "custom-a", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateSCIMToken(ctx, owner, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.AuthenticateSCIMToken(ctx, token.Secret, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	user, err := service.CreateSCIMUser(ctx, principal, input, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	groupA, err := service.GetSCIMGroup(ctx, principal, "custom-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(groupA.Members) != 1 || groupA.Members[0] != user.ID {
		t.Fatalf("default group: %+v", groupA)
	}
	groupB, err := service.GetSCIMGroup(ctx, principal, "custom-b")
	if err != nil {
		t.Fatal(err)
	}
	groupB, err = service.PatchSCIMGroup(ctx, principal, groupB.ID, []SCIMGroupOperation{{Operation: "add", Members: []string{user.ID}}}, groupB.Version, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(groupB.Members) != 1 {
		t.Fatalf("second group: %+v", groupB)
	}
	if _, err := service.PatchSCIMGroup(ctx, principal, groupA.ID, []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, groupA.Version, AuditContext{}); !errors.Is(err, ErrSCIMPrecondition) {
		t.Fatalf("stale group version: %v", err)
	}
	groupA, err = service.GetSCIMGroup(ctx, principal, "custom-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PatchSCIMGroup(ctx, principal, groupA.ID, []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, groupA.Version, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	groupB, err = service.GetSCIMGroup(ctx, principal, "custom-b")
	if err != nil || len(groupB.Members) != 1 {
		t.Fatalf("other role removed: %+v, %v", groupB, err)
	}
	if _, err := service.PatchSCIMGroup(ctx, principal, groupB.ID, []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, groupB.Version, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	got, err := service.GetSCIMUser(ctx, principal, user.ID)
	if err != nil || !got.Active {
		t.Fatalf("roleless user: %+v, %v", got, err)
	}
}

func TestSCIMDeletedDefaultRejectsWithoutPartialUser(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, SCIMManage)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'deleted', 1, 'Deleted', '[]', '[]')`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSCIMDefaultRole(ctx, owner, "deleted", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_roles WHERE workspace_id = ? AND id = 'deleted'`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateSCIMUser(ctx, owner, SCIMUserInput{UserName: "deleted-role@example.com"}, AuditContext{}); err == nil {
		t.Fatal("created user with deleted role")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = 'deleted-role@example.com'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial user: count=%d err=%v", count, err)
	}
}

func TestSCIMCredentialCannotDelegateOutsideIssuedScope(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, SCIMManage)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'readers', 1, 'Readers', '[]', '[{"Permission":"resources:read"}]')`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSCIMDefaultRole(ctx, owner, "readers", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	api, err := service.CreateAPIToken(ctx, owner, "limited", []Permission{SCIMManage}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := service.AuthenticateAPIToken(ctx, api.Secret, SCIMManage, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateSCIMToken(ctx, limited, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.AuthenticateSCIMToken(ctx, token.Secret, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateSCIMUser(ctx, principal, SCIMUserInput{UserName: "outside-scope@example.com"}, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delegated outside scope: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = 'outside-scope@example.com'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial user: count=%d err=%v", count, err)
	}
}

func TestSCIMAdminDemotionBeforeRemoval(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, SCIMManage)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'basic', 1, 'Basic', '[]', '[]')`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSCIMDefaultRole(ctx, owner, "basic", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	user, err := service.CreateSCIMUser(ctx, owner, SCIMUserInput{UserName: "admin-demotion@example.com"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	group, err := service.GetSCIMGroup(ctx, owner, "admin")
	if err != nil {
		t.Fatal(err)
	}
	group, err = service.PatchSCIMGroup(ctx, owner, "admin", []SCIMGroupOperation{{Operation: "add", Members: []string{user.ID}}}, group.Version, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user, err = service.GetSCIMUser(ctx, owner, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PatchSCIMUser(ctx, owner, user.ID, SCIMUserPatch{Active: boolPtr(false)}, user.Version, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin removal: %v", err)
	}
	admin := mustAuthorize(t, service, user.UserID, boot.WorkspaceID, SCIMManage)
	if _, err := service.PatchSCIMGroup(ctx, admin, "admin", []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, group.Version, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin self-demotion: %v", err)
	}
	if _, err := service.PatchSCIMGroup(ctx, owner, "admin", []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, group.Version, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	user, err = service.GetSCIMUser(ctx, owner, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PatchSCIMUser(ctx, owner, user.ID, SCIMUserPatch{Active: boolPtr(false)}, user.Version, AuditContext{}); err != nil {
		t.Fatal(err)
	}
}
