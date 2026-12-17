package usecases_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type storeInput struct {
	ID string `json:"id"`
}

func openUseCaseDB(t *testing.T, driver config.DatabaseDriver) *sql.DB {
	t.Helper()
	ctx := context.Background()
	if driver == config.Postgres {
		return testdb.Postgres(t)
	}
	db, err := database.Open(ctx, config.Database{
		Driver: driver, SQLitePath: filepath.Join(t.TempDir(), "usecases.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	return db
}

func registerIdempotentUseCase(t *testing.T, registry *usecases.Registry, id string, auditAction string, calls *int, handle func(string) error) {
	t.Helper()
	descriptor, err := usecases.Define[storeInput, string](usecases.Meta{
		ID: id, Title: "Create record", Description: "Create a record.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		Idempotent: true, RequiresKey: true, AuditAction: auditAction,
	}, func(_ context.Context, _ usecases.Execution, in storeInput) (usecases.Reply[string], error) {
		*calls = *calls + 1
		if handle != nil {
			if err := handle(in.ID); err != nil {
				return usecases.Reply[string]{}, err
			}
		}
		return usecases.Reply[string]{
			Data: "created-" + in.ID, Summary: "Created " + in.ID,
			Reference: &usecases.Reference{Type: "record", ID: in.ID},
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
}

func principalForWorkspace(base testActor, workspace identity.WorkspaceID) testActor {
	base.principal.WorkspaceID = workspace
	base.workspace = workspace
	return base
}

func TestKernelSQLIdempotencyAndAudit(t *testing.T) {
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			ctx := context.Background()
			db := openUseCaseDB(t, driver)
			now := time.Now().UTC()
			store, err := usecases.NewSQLIdempotencyStore(db, driver, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			audit, err := usecases.NewSQLAuditSink(db, driver, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			registry := usecases.NewRegistry()
			calls, otherCalls := 0, 0
			failOnce := true
			registerIdempotentUseCase(t, registry, "records_create_v1", "records.record.created", &calls, func(id string) error {
				if id == "fail-once" && failOnce {
					failOnce = false
					return errors.New("injected handler failure")
				}
				return nil
			})
			registerIdempotentUseCase(t, registry, "records_other_v1", "records.other.created", &otherCalls, nil)
			kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:update": true}},
				usecases.WithIdempotencyStore(store, time.Hour), usecases.WithAuditSink(audit))
			if err != nil {
				t.Fatal(err)
			}
			actor := actorFixture()
			request := usecases.Request{
				UseCase: "records_create_v1", Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
				Actor: actor.principal, WorkspaceID: actor.workspace,
				Input: json.RawMessage(`{"id":"r1"}`), RequestID: "req-1", IdempotencyKey: "same-key",
			}
			first, err := kernel.Execute(ctx, request)
			if err != nil {
				t.Fatalf("first execute: %v", err)
			}
			replay, err := kernel.Execute(ctx, request)
			if err != nil {
				t.Fatalf("replay: %v", err)
			}
			if calls != 1 || first.Summary != "Created r1" || replay.Summary != first.Summary || replay.Reference == nil || replay.Reference.ID != "r1" {
				t.Fatalf("replay mismatch: calls=%d first=%#v replay=%#v", calls, first, replay)
			}
			if countAuditEvents(t, db) != 1 {
				t.Fatalf("replay wrote an audit event")
			}

			mismatch := request
			mismatch.Input = json.RawMessage(`{"id":"r2"}`)
			if _, err := kernel.Execute(ctx, mismatch); !errors.Is(err, usecases.ErrIdempotencyConflict) {
				t.Fatalf("different input error = %v, want ErrIdempotencyConflict", err)
			}
			if calls != 1 {
				t.Fatalf("conflicting input executed handler: calls=%d", calls)
			}

			// Isolation across key, actor, workspace, and use case.
			otherKey := request
			otherKey.IdempotencyKey = "other-key"
			if _, err := kernel.Execute(ctx, otherKey); err != nil || calls != 2 {
				t.Fatalf("different key: calls=%d err=%v", calls, err)
			}
			otherActor := actorFixture()
			otherActor.principal.UserID = 8
			otherActorRequest := request
			otherActorRequest.Actor = otherActor.principal
			if _, err := kernel.Execute(ctx, otherActorRequest); err != nil || calls != 3 {
				t.Fatalf("different actor: calls=%d err=%v", calls, err)
			}
			otherWorkspace := principalForWorkspace(actorFixture(), 4)
			otherWorkspaceRequest := request
			otherWorkspaceRequest.Actor = otherWorkspace.principal
			otherWorkspaceRequest.WorkspaceID = otherWorkspace.workspace
			if _, err := kernel.Execute(ctx, otherWorkspaceRequest); err != nil || calls != 4 {
				t.Fatalf("different workspace: calls=%d err=%v", calls, err)
			}
			otherUseCase := request
			otherUseCase.UseCase = "records_other_v1"
			if _, err := kernel.Execute(ctx, otherUseCase); err != nil || otherCalls != 1 {
				t.Fatalf("different use case: calls=%d err=%v", otherCalls, err)
			}

			// Expired records do not replay and are replaced by the new result.
			now = now.Add(2 * time.Hour)
			afterExpiry, err := kernel.Execute(ctx, request)
			if err != nil || calls != 5 || afterExpiry.Summary != "Created r1" {
				t.Fatalf("expired execute: calls=%d response=%#v err=%v", calls, afterExpiry, err)
			}
			// Kernel expiry uses the wall clock; keep the store clock aligned to
			// the newly written record so the next call replays.
			now = time.Now().UTC()
			if _, err := kernel.Execute(ctx, request); err != nil || calls != 5 {
				t.Fatalf("post-expiry replay: calls=%d err=%v", calls, err)
			}

			// A failed execution is audited but not stored for replay.
			failed := request
			failed.IdempotencyKey = "fail-key"
			failed.Input = json.RawMessage(`{"id":"fail-once"}`)
			failed.RequestID = "req-fail"
			if _, err := kernel.Execute(ctx, failed); err == nil || !strings.Contains(err.Error(), "injected handler failure") {
				t.Fatalf("expected handler failure, got %v", err)
			}
			if countAuditEvents(t, db) != 7 {
				t.Fatalf("failure audit missing")
			}
			if _, err := kernel.Execute(ctx, failed); err != nil || calls != 7 {
				t.Fatalf("failed execution was stored: calls=%d err=%v", calls, err)
			}

			verifyAuditRows(t, db)
			verifyIdempotencyTable(t, db)
		})
	}
}

func countAuditEvents(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func verifyIdempotencyTable(t *testing.T, db *sql.DB) {
	t.Helper()
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM use_case_idempotency_records`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	// Original scope replayed after expiry plus other key, actor, workspace, use case, and fail-once retry.
	if rows != 6 {
		t.Fatalf("idempotency records = %d, want 6", rows)
	}
}

func verifyAuditRows(t *testing.T, db *sql.DB) {
	t.Helper()
	var actorUserID int64
	var authMethod, targetType, action, outcome, requestID, metadata, createdAt string
	var agentWorkspaceID int64
	var targetKey sql.NullInt64
	err := db.QueryRow(`SELECT actor_user_id, auth_method, workspace_id, target_type, target_key, action, outcome, request_id, metadata, created_at
		FROM audit_events WHERE event_type = 'records_create_v1' AND outcome = 'success' AND request_id = 'req-1' LIMIT 1`).
		Scan(&actorUserID, &authMethod, &agentWorkspaceID, &targetType, &targetKey, &action, &outcome, &requestID, &metadata, &createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if actorUserID != 7 || authMethod != "user" || agentWorkspaceID != 3 || targetType != "record" ||
		targetKey.Valid || action != "records.record.created" || outcome != "success" || requestID != "req-1" {
		t.Fatalf("unexpected audit row: actor=%d auth=%q ws=%d target=%q/%v action=%q outcome=%q request=%q",
			actorUserID, authMethod, agentWorkspaceID, targetType, targetKey, action, outcome, requestID)
	}
	if _, err := time.Parse(time.RFC3339Nano, createdAt); err != nil {
		t.Fatalf("audit created_at = %q: %v", createdAt, err)
	}
	var detail struct {
		UseCaseVersion string `json:"useCaseVersion"`
		Surface        string `json:"surface"`
		PrincipalKind  string `json:"principalKind"`
		Reference      *struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"reference"`
	}
	if err := json.Unmarshal([]byte(metadata), &detail); err != nil {
		t.Fatalf("audit metadata = %q: %v", metadata, err)
	}
	if detail.UseCaseVersion != "v1" || detail.Surface != "api" || detail.PrincipalKind != "user" ||
		detail.Reference == nil || detail.Reference.Type != "record" || detail.Reference.ID != "r1" {
		t.Fatalf("unexpected audit metadata: %#v", detail)
	}

	var failureMetadata string
	if err := db.QueryRow(`SELECT metadata FROM audit_events WHERE event_type = 'records_create_v1' AND outcome = 'failure' AND request_id = 'req-fail' LIMIT 1`).Scan(&failureMetadata); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(failureMetadata, "injected handler failure") {
		t.Fatalf("failure metadata = %q", failureMetadata)
	}
}

func TestMemoryIdempotencyConflictAndExpiry(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	store := usecases.NewMemoryIdempotencyStore(func() time.Time { return now })
	registry := usecases.NewRegistry()
	calls := 0
	registerIdempotentUseCase(t, registry, "records_create_v1", "records.record.created", &calls, nil)
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:update": true}},
		usecases.WithIdempotencyStore(store, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	request := usecases.Request{
		UseCase: "records_create_v1", Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{ "id" : "r1" }`), IdempotencyKey: "key",
	}
	if _, err := kernel.Execute(ctx, request); err != nil {
		t.Fatal(err)
	}
	// Whitespace-equivalent input replays; different input conflicts.
	equivalent := request
	equivalent.Input = json.RawMessage(`{"id":"r1"}`)
	if _, err := kernel.Execute(ctx, equivalent); err != nil || calls != 1 {
		t.Fatalf("equivalent replay: calls=%d err=%v", calls, err)
	}
	different := request
	different.Input = json.RawMessage(`{"id":"r2"}`)
	if _, err := kernel.Execute(ctx, different); !errors.Is(err, usecases.ErrIdempotencyConflict) || calls != 1 {
		t.Fatalf("conflict: calls=%d err=%v", calls, err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := kernel.Execute(ctx, request); err != nil || calls != 2 {
		t.Fatalf("expired replay: calls=%d err=%v", calls, err)
	}
}

func TestSQLStoresValidateConstructorsAndReportFailures(t *testing.T) {
	if _, err := usecases.NewSQLIdempotencyStore(nil, config.SQLite, nil); err == nil {
		t.Fatal("expected nil database failure")
	}
	if _, err := usecases.NewSQLAuditSink(nil, config.SQLite, nil); err == nil {
		t.Fatal("expected nil database failure")
	}
	db := openUseCaseDB(t, config.SQLite)
	if _, err := usecases.NewSQLIdempotencyStore(db, config.DatabaseDriver("other"), nil); err == nil {
		t.Fatal("expected unsupported driver failure")
	}
	if _, err := usecases.NewSQLAuditSink(db, config.DatabaseDriver("other"), nil); err == nil {
		t.Fatal("expected unsupported driver failure")
	}

	// Audit insert failures surface to the kernel.
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	sink, err := usecases.NewSQLAuditSink(db, config.SQLite, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.RecordUseCase(ctx, usecases.AuditEvent{UseCaseID: "records_create_v1", ActorUserID: 1, WorkspaceID: 1, Success: true}); err == nil {
		t.Fatal("expected audit insert error")
	}

	// Store read failures prevent execution.
	store, err := usecases.NewSQLIdempotencyStore(db, config.SQLite, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE use_case_idempotency_records`); err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	calls := 0
	registerIdempotentUseCase(t, registry, "records_create_v1", "records.record.created", &calls, nil)
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:update": true}},
		usecases.WithIdempotencyStore(store, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "records_create_v1", Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"id":"r1"}`), IdempotencyKey: "key",
	}); err == nil || calls != 0 {
		t.Fatalf("store read failure: calls=%d err=%v", calls, err)
	}
}

func TestSQLIdempotencyStoreFirstWinsAndExpiredReuse(t *testing.T) {
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			ctx := context.Background()
			db := openUseCaseDB(t, driver)
			now := time.Now().UTC()
			store, err := usecases.NewSQLIdempotencyStore(db, driver, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			scope := usecases.IdempotencyScope{
				PrincipalKind: "token", PrincipalKey: 11, WorkspaceID: 3,
				Operation: "records_create_v1", Key: "key",
			}
			first := usecases.StoredResponse{
				Response: json.RawMessage(`{"data":"first"}`), RequestHash: "hash-1",
				ExpiresAt: now.Add(time.Hour),
			}
			if err := store.PutScoped(ctx, scope, first); err != nil {
				t.Fatal(err)
			}
			// A second writer cannot overwrite an unexpired record.
			if err := store.PutScoped(ctx, scope, usecases.StoredResponse{
				Response: json.RawMessage(`{"data":"second"}`), RequestHash: "hash-2",
				ExpiresAt: now.Add(2 * time.Hour),
			}); err != nil {
				t.Fatal(err)
			}
			stored, found, err := store.GetScoped(ctx, scope)
			if err != nil || !found || string(stored.Response) != `{"data":"first"}` || stored.RequestHash != "hash-1" {
				t.Fatalf("unexpired store = %#v found=%v err=%v", stored, found, err)
			}
			// Advancing past expiry returns not found and removes the row so the
			// key can be written again.
			now = now.Add(2 * time.Hour)
			if _, found, err := store.GetScoped(ctx, scope); err != nil || found {
				t.Fatalf("expired get: found=%v err=%v", found, err)
			}
			if err := store.PutScoped(ctx, scope, usecases.StoredResponse{
				Response: json.RawMessage(`{"data":"third"}`), RequestHash: "hash-3",
				ExpiresAt: now.Add(time.Hour),
			}); err != nil {
				t.Fatal(err)
			}
			stored, found, err = store.GetScoped(ctx, scope)
			if err != nil || !found || string(stored.Response) != `{"data":"third"}` || stored.RequestHash != "hash-3" {
				t.Fatalf("reused store = %#v found=%v err=%v", stored, found, err)
			}
		})
	}
}
