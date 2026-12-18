package portability

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type sourceFunc func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int) (map[string]any, int, error)

func (source sourceFunc) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	return source(ctx, tx, actor, workspace, limit)
}

type clientSourceFunc func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int) (ClientExport, error)

func (source clientSourceFunc) ExportClients(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (ClientExport, error) {
	return source(ctx, tx, actor, workspace, limit)
}

func TestClientSourceCanBeAttachedAfterCoreComposition(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "export@example.com", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Portable", "en", now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspaceID, userID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, userID, workspaceID, identity.WorkspaceExport)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, 100, 1<<20, nil)
	service.SetClientSource(clientSourceFunc(func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int) (ClientExport, error) {
		return ClientExport{Clients: []ClientRecord{{ID: "client_export", DisplayName: "Ada"}}}, nil
	}))
	encoded, err := service.Export(ctx, actor, workspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var result Export
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if result.ClientExport == nil || len(result.Clients) != 1 || result.Clients[0].DisplayName != "Ada" {
		t.Fatalf("export client section = %+v", result.ClientExport)
	}

	// Reset the synthetic audit history so each boundary sees the same snapshot.
	clearAudit := func() {
		t.Helper()
		if _, err := db.ExecContext(ctx, `DELETE FROM audit_events WHERE event_type = 'workspace.exported'`); err != nil {
			t.Fatal(err)
		}
	}
	clearAudit()
	service.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	service.maxRecords = 1000
	service.maxBytes = 4 << 20
	payload := ""
	sourceCount := 997 // workspace, member and client occupy three records.
	service.AddSource(sourceFunc(func(_ context.Context, _ *sql.Tx, _ identity.Principal, _ identity.WorkspaceID, limit int) (map[string]any, int, error) {
		if limit < sourceCount {
			return nil, sourceCount, nil
		}
		return map[string]any{"futureRecords": payload}, sourceCount, nil
	}))
	baseline, err := service.Export(ctx, actor, workspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clearAudit()
	payload = strings.Repeat("x", (4<<20)-len(baseline))
	exact, err := service.Export(ctx, actor, workspaceID, identity.AuditContext{})
	if err != nil || len(exact) != 4<<20 {
		t.Fatalf("exact 1000-record, 4 MiB export: bytes=%d err=%v", len(exact), err)
	}
	clearAudit()
	payload += "x"
	if partial, err := service.Export(ctx, actor, workspaceID, identity.AuditContext{}); !errors.Is(err, ErrLimit) || partial != nil {
		t.Fatalf("one byte over limit: bytes=%d err=%v", len(partial), err)
	}
	clearAudit()
	payload = ""
	sourceCount++
	if partial, err := service.Export(ctx, actor, workspaceID, identity.AuditContext{}); !errors.Is(err, ErrLimit) || partial != nil {
		t.Fatalf("1001 records: bytes=%d err=%v", len(partial), err)
	}
}

func TestSQLiteWorkspaceExport(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	runExportContract(t, db, config.SQLite)
}

func runExportContract(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	var userID, viewerID identity.UserID
	var workspaceID identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, database.Rebind(driver, query), args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, seed := range []struct {
		key   *identity.UserID
		email string
	}{{&userID, "portability-owner@example.com"}, {&viewerID, "portability-viewer@example.com"}} {
		if err := db.QueryRowContext(ctx, database.Rebind(driver, "INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id"), seed.email, now).Scan(seed.key); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id"), "Portable", "es", now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)", workspaceID, userID, identity.Owner, now)
	exec("INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)", workspaceID, viewerID, identity.Viewer, now)
	exec("INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)", workspaceID)
	actor, err := auth.Authorize(ctx, userID, workspaceID, identity.WorkspaceExport)
	if err != nil {
		t.Fatal(err)
	}
	actor.AuthMethod = "test"
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name: "Workspace reader", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}},
	}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, actor)
	if err != nil || len(roles) != 1 {
		t.Fatalf("workspace roles: %v, %v", roles, err)
	}
	var viewerMemberID identity.MemberID
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?"), workspaceID, viewerID).Scan(&viewerMemberID); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, actor, viewerMemberID, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	// workspace:export is non-grantable and cannot be minted; seed it directly.
	token, err := auth.CreateAPIToken(ctx, actor, "export test",
		[]identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, database.Rebind(driver, `UPDATE api_tokens SET scopes = ? WHERE id = ?`), string(identity.WorkspaceExport), token.ID); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, driver, auth, 100, 1024*1024, nil)
	service.now = func() time.Time { return time.Date(2026, 8, 25, 20, 0, 0, 0, time.UTC) }
	for _, targetType := range []string{"transactions_entry", "transactions_category", "user"} {
		if err := auth.RecordAudit(ctx, identity.AuditEvent{
			EventType: "test.target." + targetType, ActorUserID: userID, AuthMethod: "test",
			WorkspaceID: workspaceID, TargetType: targetType, TargetKey: 42,
			Action: "test.target", Outcome: "success", Metadata: "{}", CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	var privateConversationID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `
		INSERT INTO ai_conversations (workspace_id, author_user_id, title, mode, model, created_at, updated_at, last_activity_at)
		VALUES (?, ?, ?, 'require_approval', 'gpt-approved', ?, ?, ?) RETURNING id
	`), workspaceID, userID, "PRIVATE_CONVERSATION_SENTINEL", now, now, now).Scan(&privateConversationID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO ai_messages (workspace_id, conversation_id, author_user_id, role, content, status, created_at, updated_at)
		VALUES (?, ?, ?, 'user', ?, 'complete', ?, ?)`, workspaceID, privateConversationID, userID, "PRIVATE_MESSAGE_SENTINEL", now, now)
	encoded, err := service.Export(ctx, actor, workspaceID,
		identity.AuditContext{RequestID: "export-request", SourceAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	var result Export
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	// Without a client source the export has no client keys, so a Clients-off app keeps the v1 shape it had.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &keys); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"clients", "clientFields", "clientFieldOptions", "engagements", "engagementNextActions", "engagementActionHistory", "engagementStageHistory"} {
		if _, ok := keys[key]; ok {
			t.Fatalf("export without a client source has key %q", key)
		}
	}
	for _, key := range []string{"formatVersion", "exportedAt", "workspace", "members", "auditEvents", "excluded"} {
		if _, ok := keys[key]; !ok {
			t.Fatalf("export missing key %q", key)
		}
	}
	if result.FormatVersion != FormatVersion || result.Workspace.ID != workspaceID.String() ||
		result.Workspace.Locale != "es" ||
		len(result.Members) != 2 || len(result.EngagementStages) != 1 || result.EngagementStages[0].Name != "Open" ||
		len(result.AuditEvents) == 0 || len(result.Excluded) == 0 {
		t.Fatalf("export = %+v", result)
	}
	wantTargets := map[string]id.TypeCode{
		"transactions_entry":    id.TypeTransactionsEntry,
		"transactions_category": id.TypeTransactionsCategory,
		"user":                  id.TypeUser,
	}
	for _, event := range result.AuditEvents {
		code, ok := wantTargets[event.TargetType]
		if !ok || event.EventType != "test.target."+event.TargetType {
			continue
		}
		if event.TargetID != id.EncodeKey(code, 42) {
			t.Errorf("target %s = %q, want %q", event.TargetType, event.TargetID, id.EncodeKey(code, 42))
		}
		delete(wantTargets, event.TargetType)
	}
	if len(wantTargets) != 0 {
		t.Fatalf("missing audit targets: %v", wantTargets)
	}
	if !strings.Contains(string(encoded), `"clientTimelineEntriesExceptReviewCaseSources"`) {
		t.Fatal("export must disclose excluded client timeline entries")
	}
	for _, excluded := range []string{"privateAssistantConversations", "assistantConversationContent", "assistantDelegations"} {
		found := false
		for _, item := range result.Excluded {
			if item == excluded {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("export does not disclose exclusion %q: %v", excluded, result.Excluded)
		}
	}
	if strings.Contains(string(encoded), "PRIVATE_CONVERSATION_SENTINEL") || strings.Contains(string(encoded), "PRIVATE_MESSAGE_SENTINEL") {
		t.Fatal("export leaked private assistant conversation content")
	}
	if strings.Contains(string(encoded), token.Secret) || strings.Contains(string(encoded), "secret_hash") {
		t.Fatal("export contains credential material")
	}
	viewer, err := auth.Authorize(ctx, viewerID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Export(ctx, viewer, workspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer export error = %v", err)
	}
	wrongWorkspace := identity.WorkspaceID(workspaceID + 1000)
	if _, err := service.Export(ctx, actor, wrongWorkspace, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("wrong-workspace export error = %v", err)
	}
	limited := NewService(db, driver, auth, 1, 1024*1024, nil)
	if _, err := limited.Export(ctx, actor, workspaceID, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("limited export error = %v", err)
	}
	var success, failure int
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `
		SELECT COUNT(*) FROM audit_events
		WHERE workspace_id = ? AND action = 'workspace.export' AND outcome = 'success'
	`), workspaceID).Scan(&success); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `
		SELECT COUNT(*) FROM audit_events
		WHERE workspace_id = ? AND action = 'workspace.export' AND outcome = 'failure'
	`), workspaceID).Scan(&failure); err != nil {
		t.Fatal(err)
	}
	if success != 1 || failure != 1 {
		t.Fatalf("export audits = success:%d failure:%d", success, failure)
	}
}

func TestScopedExportRequiresOnlyExportAndRedactsAudit(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scoped-export@example.com", Password: "long-enough-password", WorkspaceName: "Private workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.RecordAudit(ctx, identity.AuditEvent{EventType: "test.private", ActorUserID: owner.UserID, WorkspaceID: owner.WorkspaceID, TargetType: "client", TargetKey: 42, Action: "test.private", Outcome: "success", Metadata: `{"name":"private audit payload"}`, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "scoped export", []identity.Permission{"exports:create", "audit:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := auth.AuthenticateAPIToken(ctx, token.Secret, "exports:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	exporter := NewService(db, config.SQLite, auth, 100, 1<<20, nil)
	data, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Private workspace") || strings.Contains(string(data), "scoped-export@example.com") || strings.Contains(string(data), "private audit payload") {
		t.Fatalf("scoped export leaked unreadable data: %s", data)
	}
	var result Export
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Members) != 0 || len(result.EngagementStages) != 0 || len(result.AuditEvents) == 0 {
		t.Fatalf("scoped export sections: %+v", result)
	}
	for _, event := range result.AuditEvents {
		if event.TargetID != "" || string(event.Metadata) != "{}" {
			t.Fatalf("scoped audit exposes target or metadata: %+v", event)
		}
	}
	if err := auth.UpdateAPITokenScopes(ctx, actor, token.ID, []identity.Permission{"exports:create"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	data, err = exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.AuditEvents) != 0 {
		t.Fatalf("export includes audit events after scope removal: %+v", result.AuditEvents)
	}
	if err := auth.UpdateAPITokenScopes(ctx, actor, token.ID, []identity.Permission{"audit:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("export after export scope removal: %v", err)
	}
	if err := auth.UpdateAPITokenScopes(ctx, actor, token.ID, []identity.Permission{"exports:create"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := auth.RevokeAPIToken(ctx, actor, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("export after token revocation: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("export after membership removal: %v", err)
	}
}

func TestEngagementExportRequiresVisibleValidStages(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stages-export@example.com", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var key int64
		if err := db.QueryRowContext(ctx, query, args...).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	stage := insert(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, owner.WorkspaceID)
	client := insert(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Client', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now)
	engagement := insert(`INSERT INTO engagements (workspace_id, client_id, stage_id) VALUES (?, ?, ?) RETURNING id`, owner.WorkspaceID, client, stage)
	otherWorkspace := insert(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Other', 'en', ?) RETURNING id`, now)
	otherStage := insert(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Other', 'open', 1) RETURNING id`, otherWorkspace)
	source := clientSourceFunc(func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int) (ClientExport, error) {
		return ClientExport{}, nil
	})
	exporter := NewService(db, config.SQLite, auth, 100, 1<<20, source)
	if _, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); err != nil {
		t.Fatalf("valid stage: %v", err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "no stages", []identity.Permission{"exports:create", "clients:read", "engagements:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := auth.AuthenticateAPIToken(ctx, token.Secret, "exports:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden stage: %v", err)
	}
	foreignFile := insert(`INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, 'foreign-file', 'document.txt', 1, 'ready', ?, ?) RETURNING id`, otherWorkspace, owner.UserID, now, now)
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET agreement_file_id = ? WHERE id = ?`, foreignFile, engagement); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign agreement file: %v", err)
	}
	if err := auth.UpdateAPITokenScopes(ctx, actor, token.ID, []identity.Permission{"exports:create", "clients:read", "engagements:read", "engagement_stages:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped, err = auth.AuthenticateAPIToken(ctx, token.Secret, "exports:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden foreign agreement file: %v", err)
	}
	localFile := insert(`INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, 'local-file', 'document.txt', 1, 'ready', ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now)
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET agreement_file_id = ? WHERE id = ?`, localFile, engagement); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden agreement file: %v", err)
	}
	data, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("visible agreement file: %v", err)
	}
	var result Export
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Engagements) != 1 || result.Engagements[0].AgreementFileID == nil || *result.Engagements[0].AgreementFileID != id.EncodeKey(id.TypeFile, localFile) {
		t.Fatalf("visible agreement file: %+v", result.Engagements)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET agreement_file_id = NULL WHERE id = ?`, engagement); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, scoped, owner.WorkspaceID, identity.AuditContext{}); err != nil {
		t.Fatalf("absent agreement file: %v", err)
	}
	// Simulate legacy rows written without the composite workspace foreign keys.
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET stage_id = ? WHERE id = ?`, otherStage, engagement); err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign stage: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagements SET stage_id = ? WHERE id = ?`, stage, engagement); err != nil {
		t.Fatal(err)
	}
	insert(`INSERT INTO engagement_stage_history (workspace_id, engagement_id, actor_user_id, from_stage_id, to_stage_id, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, engagement, owner.UserID, otherStage, stage, now)
	if _, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign history stage: %v", err)
	}
}

func TestEngagementExportFiltersParentsAndHistoryBeforeLimit(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "engagement-export@example.com", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var key int64
		if err := db.QueryRowContext(ctx, query, args...).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	other := identity.UserID(insert(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other-export@example.com", now))
	stage := insert(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, owner.WorkspaceID)
	hiddenClient := insert(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'hidden', 1, ?, ?) RETURNING id`, owner.WorkspaceID, other, now, now)
	visibleClient := insert(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'visible', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now)
	hiddenParent := insert(`INSERT INTO engagements (workspace_id, client_id, stage_id, assignee_id) VALUES (?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, hiddenClient, stage, owner.UserID)
	hiddenAssignee := insert(`INSERT INTO engagements (workspace_id, client_id, stage_id, assignee_id) VALUES (?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, visibleClient, stage, other)
	visible := insert(`INSERT INTO engagements (workspace_id, client_id, stage_id, assignee_id) VALUES (?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, visibleClient, stage, owner.UserID)
	for _, key := range []int64{hiddenParent, hiddenAssignee, visible} {
		insert(`INSERT INTO engagement_next_actions (workspace_id, engagement_id, action_text) VALUES (?, ?, 'action') RETURNING engagement_id`, owner.WorkspaceID, key)
		insert(`INSERT INTO engagement_action_history (workspace_id, engagement_id, action_text, outcome, created_at) VALUES (?, ?, 'history', 'cleared', ?) RETURNING id`, owner.WorkspaceID, key, now)
		insert(`INSERT INTO engagement_stage_history (workspace_id, engagement_id, actor_user_id, from_stage_id, to_stage_id, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, key, owner.UserID, stage, stage, now)
	}
	clientPlan := identity.ResourceAccessPlan{UserID: owner.UserID, Grants: [][]identity.RoleCondition{{identity.RoleConditionCreatedByCurrentMember}}}
	engagementPlan := identity.ResourceAccessPlan{UserID: owner.UserID, Grants: [][]identity.RoleCondition{{identity.RoleConditionAssignedToCurrentMember}}}
	filter, args := engagementExportFilter(clientPlan, engagementPlan)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	service := NewService(db, config.SQLite, auth, 1, 1<<20, nil)
	records, err := service.engagements(ctx, tx, owner.WorkspaceID, filter, args)
	if err != nil || len(records) != 1 || records[0].ID != id.EncodeKey(id.TypeEngagement, visible) {
		t.Fatalf("engagements = %+v, %v", records, err)
	}
	actions, err := service.engagementNextActions(ctx, tx, owner.WorkspaceID, filter, args)
	if err != nil || len(actions) != 1 || actions[0].EngagementID != records[0].ID {
		t.Fatalf("actions = %+v, %v", actions, err)
	}
	history, err := service.engagementActionHistory(ctx, tx, owner.WorkspaceID, filter, args)
	if err != nil || len(history) != 1 || history[0].EngagementID != records[0].ID {
		t.Fatalf("action history = %+v, %v", history, err)
	}
	stages, err := service.engagementStageHistory(ctx, tx, owner.WorkspaceID, filter, args)
	if err != nil || len(stages) != 1 || stages[0].EngagementID != records[0].ID {
		t.Fatalf("stage history = %+v, %v", stages, err)
	}
}
