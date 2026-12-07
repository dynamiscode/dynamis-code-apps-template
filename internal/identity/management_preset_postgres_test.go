package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagementPresetApproval(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := service.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, InvitationsManage)
	var filesInstalled bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613')`).Scan(&filesInstalled); err != nil {
		t.Fatal(err)
	}
	inviteGrants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	inviteControls := ManagementPresetControls{Grants: &inviteGrants}
	if filesInstalled {
		inviteControls.RetainedBytes = &PresetLimit{Action: PresetSet, Value: 20}
	}
	invitePreview, err := service.PreviewManagementPresetInvitation(ctx, manager, "other@example.com", inviteControls)
	if err != nil {
		t.Fatal(err)
	}
	retainedInvitation, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "other@example.com", inviteControls, invitePreview.Token, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "other@example.com", inviteControls, invitePreview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("review replay accepted: %v", err)
	}
	otherUser := postgresInsertUser(t, service, "other@example.com")
	if _, err := service.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), otherUser); err != nil {
		t.Fatal(err)
	}
	otherSession := ownershipTestSession(t, service, otherUser)
	otherHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, retainedInvitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	retainedTarget, err := service.AcceptManagedWorkspaceInvitation(ctx, otherSession, otherHandoff.Token, otherHandoff.Binding, WorkspaceCreateInput{Name: "Retained offer"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	retainedView, err := service.ManagedLimits(ctx, manager, retainedTarget)
	if err != nil || filesInstalled && (retainedView.Direct.RetainedBytes == nil || *retainedView.Direct.RetainedBytes != 20) {
		t.Fatalf("accepted retained-byte offer: %+v %v", retainedView.Direct, err)
	}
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
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	if filesInstalled {
		controls.RetainedBytes = &PresetLimit{Action: PresetSet, Value: 16}
	}
	preview, err := service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	owner := mustAuthorize(t, service, user, target, WorkspaceRead)
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err := service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 4 || filesInstalled && (view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != 16) {
		t.Fatalf("approved limit: %+v %v", view.Direct, err)
	}
	other, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	grants.Features.Exercise = true
	controls.Memberships.Value = 0
	preview, err = service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second proposal: %+v %v", proposal, err)
	}
	reviewView, err := service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || reviewView.Pending == nil {
		t.Fatalf("owner review: %+v %v", reviewView.Pending, err)
	}
	review, err := json.Marshal(reviewView.Pending.Controls)
	if err != nil || !strings.Contains(string(review), `"memberships":{"action":"set","value":0}`) {
		t.Fatalf("owner review omitted zero ceiling: %s %v", review, err)
	}
	changed, retained := int64(7), (*int64)(nil)
	if filesInstalled {
		value := int64(16)
		retained = &value
	}
	if err := other.SetManagedLimits(ctx, manager, target, ManagedWorkspaceLimits{Memberships: &changed, RetainedBytes: retained}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approved stale proposal: %v", err)
	}
	view, err = service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 7 || filesInstalled && (view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != 16) {
		t.Fatalf("stale proposal changed limit: %+v %v", view.Direct, err)
	}
	service.now = func() time.Time { return proposal.ExpiresAt }
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantExpired) {
		t.Fatalf("approved expired proposal: %v", err)
	}
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	grantView, err := service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || grantView.Pending != nil || len(grantView.Changes) == 0 || grantView.Changes[0].Action != "managed_workspace.grants_expired" {
		t.Fatalf("expiry history: %+v %v", grantView, err)
	}
}

func TestPostgresPresetInvitationReviewCannotBeUsedTwice(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	first, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := first.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, first, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	controls := ManagementPresetControls{}
	preview, err := first.PreviewManagementPresetInvitation(ctx, actor, "recipient@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, service := range []*Service{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{})
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful concurrent sends: %d", successes)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM managed_workspace_invitations`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("concurrent sends created %d invitations: %v", count, err)
	}
}
