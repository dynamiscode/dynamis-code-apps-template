package identity

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresPresetApprovalAndInvitationLockOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := service.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "child@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, service, "child@example.com")
	if _, err := service.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, service, user, target, WorkspaceUpdate)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	preview, err := service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	holder, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if err := service.lockOwnershipWorkspace(ctx, holder, manager.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	invitationResult := make(chan error, 1)
	go func() {
		_, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "other@example.com", ManagementGrants{}, AuditContext{})
		invitationResult <- err
	}()
	waitBlockedWorkspaceLocks(t, ctx, db, 1)
	approvalResult := make(chan error, 1)
	go func() {
		approvalResult <- service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{})
	}()
	waitBlockedWorkspaceLocks(t, ctx, db, 2)
	var revision int
	if err := db.QueryRowContext(ctx, `SELECT revision FROM managed_workspace_capacity_revision WHERE id = 1 FOR UPDATE NOWAIT`).Scan(&revision); err != nil {
		t.Fatalf("approval held graph while waiting for manager workspace: %v", err)
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]<-chan error{"invitation": invitationResult, "approval": approvalResult} {
		select {
		case err := <-result:
			if err != nil && !isAdmissionSerializationFailure(err) {
				t.Fatalf("%s failed: %v", name, err)
			}
		case <-ctx.Done():
			t.Fatalf("%s did not finish: %v", name, ctx.Err())
		}
	}
	view, err := service.ManagedWorkspaceGrants(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if view.Pending != nil {
		if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	grants.Features.Exercise = true
	controls.Memberships.Value = 2
	preview, err = service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second proposal: %+v %v", proposal, err)
	}
	holder, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if err := service.lockOwnershipWorkspace(ctx, holder, manager.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	approvalResult = make(chan error, 1)
	go func() {
		approvalResult <- service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{})
	}()
	waitBlockedWorkspaceLocks(t, ctx, db, 1)
	demotion, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.lockOwnershipWorkspace(ctx, demotion, target); err != nil {
		demotion.Rollback()
		t.Fatal(err)
	}
	if _, err := service.exec(ctx, demotion, `UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + 1 WHERE workspace_id = ? AND user_id = ?`, Member, target, user); err != nil {
		demotion.Rollback()
		t.Fatal(err)
	}
	if err := demotion.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-approvalResult:
		if !errors.Is(err, ErrForbidden) && !isAdmissionSerializationFailure(err) {
			t.Fatalf("approval after owner lost authority: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("approval after owner demotion did not finish: %v", ctx.Err())
	}
	view, err = service.ManagedWorkspaceGrants(ctx, manager, target)
	if err != nil || view.Direct.Features.Exercise {
		t.Fatalf("former owner expanded grants: %+v %v", view.Direct, err)
	}
}

func waitBlockedWorkspaceLocks(t *testing.T, ctx context.Context, db *sql.DB, want int) {
	t.Helper()
	for {
		var count int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%workspace_role_revisions%'`).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		if count >= want {
			return
		}
		if ctx.Err() != nil {
			t.Fatalf("waiting for %d blocked workspace locks: %v", want, ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
