package identity

import (
	"context"
	"errors"
	"testing"
)

func TestSCIMAdminStatusChangesRequireOwner(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, SCIMManage)
	adminID := insertUser(t, service, db, "provisioning-admin@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	admin := mustAuthorize(t, service, adminID, bootstrap.WorkspaceID, SCIMManage)
	userID := insertUser(t, service, db, "provisioned@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, userID, Member)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ensureSCIMMembership(ctx, tx, bootstrap.WorkspaceID, userID, Member, true, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	user, err := service.GetSCIMUser(ctx, owner, userID.String())
	if err != nil {
		t.Fatal(err)
	}
	groups, err := service.ListSCIMGroups(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var adminVersion int64
	for _, group := range groups {
		if group.Role == Admin {
			adminVersion = group.Version
		}
	}
	promote := []SCIMGroupOperation{{Operation: "add", Members: []string{user.ID}}}
	if _, err := service.PatchSCIMGroup(ctx, admin, "admin", promote, adminVersion, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin promotion = %v, want forbidden", err)
	}
	if _, err := service.PatchSCIMGroup(ctx, owner, "admin", promote, adminVersion, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	current, err := service.GetSCIMUser(ctx, owner, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PatchSCIMUser(ctx, admin, user.ID, SCIMUserPatch{Active: boolPtr(false)}, current.Version, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin deactivating admin = %v, want forbidden", err)
	}
	groups, err = service.ListSCIMGroups(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var memberVersion int64
	for _, group := range groups {
		if group.Role == Member {
			memberVersion = group.Version
		}
	}
	if _, err := service.PatchSCIMGroup(ctx, admin, "member", promote, memberVersion, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin demotion = %v, want forbidden", err)
	}
	if _, err := service.PatchSCIMGroup(ctx, owner, "member", promote, memberVersion, AuditContext{}); err != nil {
		t.Fatalf("owner demotion: %v", err)
	}
}
