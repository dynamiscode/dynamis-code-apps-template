package identity

import (
	"context"
	"errors"
	"testing"
)

func TestSchedulingResourcePermissionsAreCoreOwned(t *testing.T) {
	for _, permission := range []Permission{"scheduling_resources:read", "scheduling_resources:create", "scheduling_resources:update", "working_hours:read", "working_hours:update"} {
		if feature := featureForPermission(permission); feature != "" {
			t.Errorf("featureForPermission(%q) = %q, want no optional feature gate", permission, feature)
		}
	}
	for _, permission := range []Permission{"bookings:read", "bookings:create", "bookings:update"} {
		if feature := featureForPermission(permission); feature != "catalog" {
			t.Errorf("featureForPermission(%q) = %q, want catalog", permission, feature)
		}
	}
}

func TestManagedFeatureRestrictions(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	manager := mustAuthorize(t, s, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	middle := insertWorkspace(t, s, db, "Middle")
	leaf := insertWorkspace(t, s, db, "Leaf")
	insertMembership(t, s, db, middle, root.UserID, Owner)
	insertMembership(t, s, db, leaf, root.UserID, Owner)
	adminUser := insertUser(t, s, db, "feature-admin@example.com")
	insertMembership(t, s, db, leaf, adminUser, Admin)
	admin := mustAuthorize(t, s, adminUser, leaf, WorkspaceRead)
	leafOwner := mustAuthorize(t, s, root.UserID, leaf, "clients:read")
	token, err := s.CreateAPIToken(ctx, leafOwner, "client reader", []Permission{"clients:read"}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := encodeManagementGrants(ManagementGrants{Features: ManagementRight{Exercise: true, Delegate: true}})
	for _, pair := range [][2]WorkspaceID{{middle, root.WorkspaceID}, {leaf, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, pair[0], pair[1], timestamp(s.now()), grants); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetManagedFeatureRestriction(ctx, manager, leaf, "clients", true, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("indirect update: %v", err)
	}
	if err := s.SetManagedFeatureRestriction(ctx, manager, middle, "clients", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AuthenticateAPIToken(ctx, token.Secret, "clients:read", AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("existing token retained restricted read: %v", err)
	}
	tokenPrincipal, err := s.AuthenticateAPIToken(ctx, token.Secret, "", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PlanOwnerRecoveryAccessInTx(ctx, tx, leafOwner, leaf, "clients:read"); err != nil {
		t.Fatalf("owner recovery denied: %v", err)
	}
	if _, err := s.PlanOwnerRecoveryAccessInTx(ctx, tx, leafOwner, leaf, "clients:create"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("recovery allowed create: %v", err)
	}
	if _, err := s.PlanOwnerRecoveryAccessInTx(ctx, tx, tokenPrincipal, leaf, "clients:delete"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("recovery ignored token scope: %v", err)
	}
	if _, err := s.PlanOwnerRecoveryAccessInTx(ctx, tx, admin, leaf, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin obtained owner recovery: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if allowed, err := s.FeatureAvailable(ctx, leaf, "clients"); err != nil || allowed {
		t.Fatalf("inherited feature: allowed=%v error=%v", allowed, err)
	}
	if allowed, err := s.FeatureAvailable(ctx, leaf, "files"); err != nil || !allowed {
		t.Fatalf("unrestricted feature: allowed=%v error=%v", allowed, err)
	}
	middleManager := mustAuthorize(t, s, root.UserID, middle, WorkspaceUpdate)
	if err := s.SetManagedFeatureRestriction(ctx, middleManager, leaf, "clients", false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := s.FeatureAvailable(ctx, leaf, "clients"); err != nil || allowed {
		t.Fatalf("child reset bypassed ancestor: allowed=%v error=%v", allowed, err)
	}
	if err := s.SetManagedFeatureRestriction(ctx, manager, middle, "clients", false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := s.FeatureAvailable(ctx, leaf, "clients"); err != nil || !allowed {
		t.Fatalf("reset feature: allowed=%v error=%v", allowed, err)
	}
	if err := s.SetManagedFeatureRestriction(ctx, manager, middle, "clients", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateManagedWorkspaceGrants(ctx, manager, middle, 0, ManagementGrants{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := s.FeatureAvailable(ctx, leaf, "clients"); err != nil || allowed {
		t.Fatalf("revoked grant removed applied restriction: allowed=%v error=%v", allowed, err)
	}
}
