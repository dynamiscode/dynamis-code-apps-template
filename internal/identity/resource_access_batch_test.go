package identity

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
)

func assertBatchPlanParity(t *testing.T, service *Service, actor Principal, workspaceID WorkspaceID, permissions []Permission) {
	t.Helper()
	ctx := context.Background()
	plans, err := service.PlanResourceAccesses(ctx, actor, workspaceID, permissions)
	if err != nil {
		t.Fatalf("PlanResourceAccesses() error = %v", err)
	}
	tx, err := service.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	inTx, err := service.PlanResourceAccessesInTx(ctx, tx, actor, workspaceID, permissions)
	if err != nil {
		tx.Rollback()
		t.Fatalf("PlanResourceAccessesInTx() error = %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback transaction: %v", err)
	}
	if !reflect.DeepEqual(inTx, plans) {
		t.Fatalf("in-transaction batch = %+v, non-transaction batch = %+v", inTx, plans)
	}
	for _, permission := range permissions {
		individual, individualErr := service.PlanResourceAccess(ctx, actor, workspaceID, permission)
		batch, ok := plans[permission]
		if errors.Is(individualErr, ErrForbidden) {
			if ok {
				t.Fatalf("%s: batch granted a forbidden permission: %+v", permission, batch)
			}
			continue
		}
		if individualErr != nil {
			t.Fatalf("%s: individual error = %v", permission, individualErr)
		}
		if !ok || !reflect.DeepEqual(batch, individual) {
			t.Fatalf("%s: batch = %+v (present %v), individual = %+v", permission, batch, ok, individual)
		}
	}
}

func TestPlanResourceAccessesMatchesIndividualPlans(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, RolesCreate)
	clientsPermissions := []Permission{
		"clients:read", "clients:create", "clients:update",
		"clients:archive", "clients:restore", "clients:delete",
		"clients:not-a-permission",
	}
	assertBatchPlanParity(t, service, owner, boot.WorkspaceID, clientsPermissions)

	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: "Own clients", Grants: []RoleGrant{
		{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}},
		{Permission: "clients:create", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}},
		{Permission: WorkspaceRead},
	}}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %v, %v", roles, err)
	}
	user := insertUser(t, service, db, "conditional-batch@example.com")
	insertMembership(t, service, db, boot.WorkspaceID, user, Member)
	member := memberIDFor(t, service, owner, user)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor, err := service.authorize(ctx, db, user, boot.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertBatchPlanParity(t, service, actor, boot.WorkspaceID, clientsPermissions)

	outsider := insertUser(t, service, db, "outsider-batch@example.com")
	_, err = service.authorize(ctx, db, outsider, boot.WorkspaceID, "")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider authorize error = %v", err)
	}
	nonMember := Principal{UserID: outsider, WorkspaceID: boot.WorkspaceID, Role: Member, Permissions: map[Permission]bool{"clients:read": true}}
	assertBatchPlanParity(t, service, nonMember, boot.WorkspaceID, clientsPermissions)
}
