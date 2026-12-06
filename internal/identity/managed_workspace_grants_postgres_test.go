package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagedGrantApprovalRevocationRace(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, a, root.UserID, root.WorkspaceID, InvitationsManage)
	invite, err := a.CreateManagedWorkspaceInvitation(ctx, manager, "child@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, a, "child@example.com")
	if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, a, user)
	handoff, err := a.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	child, err := a.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, a, user, child, WorkspaceRead)
	view, err := a.ManagedWorkspaceGrants(ctx, manager, child)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := a.UpdateManagedWorkspaceGrants(ctx, manager, child, view.Revision, ManagementGrants{Limits: ManagementRight{Exercise: true}}, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	view, err = a.ManagedWorkspaceGrants(ctx, manager, child)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var approvalErr, revokeErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		approvalErr = a.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, revokeErr = b.UpdateManagedWorkspaceGrants(ctx, manager, child, view.Revision, ManagementGrants{}, AuditContext{})
	}()
	close(start)
	wg.Wait()
	if revokeErr != nil {
		current, err := b.ManagedWorkspaceGrants(ctx, manager, child)
		if err != nil {
			t.Fatalf("read after race: %v", err)
		}
		if _, err := b.UpdateManagedWorkspaceGrants(ctx, manager, child, current.Revision, ManagementGrants{}, AuditContext{}); err != nil {
			t.Fatalf("retry revocation after %v: %v", revokeErr, err)
		}
	}
	final, err := a.ManagedWorkspaceGrants(ctx, owner, child)
	if err != nil || final.Direct != (ManagementGrants{}) || final.Pending != nil {
		t.Fatalf("grant survived revocation: %+v, approval %v, revoke %v, read %v", final, approvalErr, revokeErr, err)
	}
}

func TestPostgresManagedGrantPreviewStaleAfterDescendantChange(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, a, root.UserID, root.WorkspaceID, InvitationsManage)
	var middle, leaf, other WorkspaceID
	for _, workspace := range []*WorkspaceID{&middle, &leaf, &other} {
		if err := a.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Managed", "en", timestamp(a.now())).Scan(workspace); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.exec(ctx, db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, middle, root.UserID, Owner, timestamp(a.now())); err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}}
	for _, edge := range []struct{ child, parent WorkspaceID }{{middle, root.WorkspaceID}, {leaf, middle}, {other, middle}} {
		if _, err := a.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, timestamp(a.now()), encodeManagementGrants(grants)); err != nil {
			t.Fatal(err)
		}
	}
	narrow := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	preview, err := a.PreviewManagedWorkspaceGrants(ctx, manager, middle, 0, narrow)
	if err != nil || !preview.Impact.Limits.Exercise {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	childManager := mustAuthorize(t, b, root.UserID, middle, InvitationsManage)
	if _, err := b.UpdateManagedWorkspaceGrants(ctx, childManager, leaf, 0, ManagementGrants{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateReviewedManagedWorkspaceGrants(ctx, manager, middle, 0, narrow, preview, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed graph accepted old review: %v", err)
	}
}
