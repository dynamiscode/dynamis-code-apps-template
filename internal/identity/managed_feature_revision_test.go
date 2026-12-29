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

func TestManagedFeatureRevisionSQLite(t *testing.T) {
	s, db := newTestService(t)
	db.SetMaxOpenConns(4)
	testManagedFeatureRevision(t, s, db)
}

func TestManagedFeatureRevisionPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testManagedFeatureRevision(t, s, db)
}

func testManagedFeatureRevision(t *testing.T, s *Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	features, err := s.InstalledManagedFeatures(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(features) < 2 {
		t.Fatalf("fixture requires at least two managed features, got %v", features)
	}
	firstFeature := features[0]
	concurrentFeature := firstFeature
	if len(features) >= 3 {
		concurrentFeature = features[2]
	} else if len(features) >= 2 {
		concurrentFeature = features[1]
	}
	actor := mustAuthorize(t, s, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	var child WorkspaceID
	if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Feature child", timestamp(s.now())).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{Features: ManagementRight{Exercise: true}})); err != nil {
		t.Fatal(err)
	}
	revision := func(feature string) int64 {
		t.Helper()
		_, revisions, err := s.ManagedFeatureSnapshot(ctx, actor, child)
		if err != nil {
			t.Fatal(err)
		}
		return revisions[feature]
	}
	set := func(feature string, restricted bool, rev int64) error {
		return s.SetManagedFeatureRestrictionIfRevision(ctx, actor, child, feature, restricted, rev, AuditContext{})
	}

	first := revision(firstFeature)
	if err := set(firstFeature, true, first); err != nil {
		t.Fatal(err)
	}
	if got := revision(firstFeature); got != first+1 {
		t.Fatalf("CAS revision = %d, want %d", got, first+1)
	}
	if err := set(firstFeature, false, first); !errors.Is(err, ErrManagedFeatureStale) {
		t.Fatalf("stale browser write: %v", err)
	}
	old := revision(firstFeature)
	if err := s.SetManagedFeatureRestriction(ctx, actor, child, firstFeature, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got := revision(firstFeature); got != old+1 {
		t.Fatalf("unchanged direct restriction revision = %d, want %d", got, old+1)
	}
	if err := s.SetManagedFeatureRestriction(ctx, actor, child, firstFeature, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetManagedFeatureRestriction(ctx, actor, child, firstFeature, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := set(firstFeature, false, old); !errors.Is(err, ErrManagedFeatureStale) {
		t.Fatalf("legacy ABA accepted: %v", err)
	}
	if got := revision(firstFeature); got != old+3 {
		t.Fatalf("changed direct restrictions revision = %d, want %d", got, old+3)
	}

	for _, action := range []PresetAction{PresetReset, PresetReset, PresetSet} {
		before := revision(firstFeature)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		controls := ManagementPresetControls{Features: map[string]PresetAction{firstFeature: action}}
		if err := s.applyPresetControlsInTx(ctx, tx, actor, child, controls, nil, AuditContext{}); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if got := revision(firstFeature); got != before+1 {
			t.Fatalf("preset %s revision = %d, want %d", action, got, before+1)
		}
		if err := set(firstFeature, false, before); !errors.Is(err, ErrManagedFeatureStale) {
			t.Fatalf("preset %s left old revision writable: %v", action, err)
		}
	}

	sameRevision := revision(concurrentFeature)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- set(concurrentFeature, true, sameRevision)
		}()
	}
	close(start)
	successes := 0
	for range 2 {
		if <-results == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent saves: %d succeeded, want one", successes)
	}
	if err := set(concurrentFeature, false, sameRevision); !errors.Is(err, ErrManagedFeatureStale) {
		t.Fatalf("concurrent stale snapshot accepted: %v", err)
	}
	t.Run("feature key change", func(t *testing.T) {
		otherFeature := features[1]
		if otherFeature == concurrentFeature {
			if err := s.SetManagedFeatureRestriction(ctx, actor, child, otherFeature, false, AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
		firstRev, otherRev := revision(firstFeature), revision(otherFeature)
		if _, err := s.exec(ctx, db, `UPDATE managed_feature_restrictions SET feature = ? WHERE workspace_id = ? AND feature = ?`, otherFeature, child, firstFeature); err != nil {
			t.Fatal(err)
		}
		if err := set(firstFeature, true, firstRev); !errors.Is(err, ErrManagedFeatureStale) {
			t.Fatalf("old key update accepted: %v", err)
		}
		if err := set(otherFeature, false, otherRev); !errors.Is(err, ErrManagedFeatureStale) {
			t.Fatalf("new key update accepted: %v", err)
		}
	})

	// A legacy transaction holds the revision key before the conditional save starts.
	legacyFeatures := []string{features[len(features)-1]}
	if len(features) > 1 {
		legacyFeatures = append(legacyFeatures, firstFeature)
	}
	for _, feature := range legacyFeatures {
		if _, err := s.exec(ctx, db, `DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = ?`, child, feature); err != nil {
			t.Fatal(err)
		}
		rev := revision(feature)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, tx, `INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?)`, child, feature); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		started := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			close(started)
			done <- set(feature, false, rev)
		}()
		<-started
		var saveErr error
		finished := false
		select {
		case saveErr = <-done:
			finished = true
		case <-time.After(100 * time.Millisecond):
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if !finished {
			saveErr = <-done
		}
		if saveErr == nil {
			t.Fatalf("%s: stale concurrent write succeeded", feature)
		}
		var present bool
		if err := s.queryRow(ctx, db, `SELECT EXISTS (SELECT 1 FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = ?)`, child, feature).Scan(&present); err != nil || !present {
			t.Fatalf("%s: legacy restriction lost: present=%v err=%v", feature, present, err)
		}
	}
}
