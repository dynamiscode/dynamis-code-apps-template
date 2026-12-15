package engagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func newStageConfigurationFixture(t *testing.T) (context.Context, *sql.DB, *identity.Service, *Service, identity.Principal, identity.BootstrapResult) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db, auth, NewService(db, config.SQLite, auth), owner, boot
}

func stageAuditCount(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, eventType string) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = ?`, workspaceID, eventType).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestCreateStageConfigurationAtomicRetryAndStale(t *testing.T) {
	ctx, db, _, svc, owner, boot := newStageConfigurationFixture(t)
	archived, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Archived seed", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveStage(ctx, owner, boot.WorkspaceID, archived.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var archivedPosition int
	if err := db.QueryRowContext(ctx, `SELECT position FROM engagement_stages WHERE workspace_id = ? AND id = ?`, boot.WorkspaceID, archived.ID).Scan(&archivedPosition); err != nil {
		t.Fatal(err)
	}
	invalid := [][]StageInput{
		nil,
		{{Name: "Won only", Kind: "won"}},
		{{Name: "Bad kind", Kind: "other"}},
		{{Name: "  ", Kind: "open"}},
		{{Name: strings.Repeat("界", 201), Kind: "open"}},
		{{Name: string([]byte{0xff}), Kind: "open"}},
	}
	for _, inputs := range invalid {
		if _, err := svc.CreateStageConfiguration(ctx, owner, boot.WorkspaceID, inputs, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid configuration %+v = %v, want ErrInvalidInput", inputs, err)
		}
	}
	// A failed insert mid-batch rolls the whole transaction back.
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_stage_config BEFORE INSERT ON engagement_stages WHEN NEW.name = 'Explode' BEGIN SELECT RAISE(ABORT, 'stage failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateStageConfiguration(ctx, owner, boot.WorkspaceID, []StageInput{{Name: "Keep", Kind: "open"}, {Name: "Explode", Kind: "open"}}, identity.AuditContext{}); err == nil {
		t.Fatal("failing batch insert succeeded")
	}
	if _, err := db.ExecContext(ctx, `DROP TRIGGER fail_stage_config`); err != nil {
		t.Fatal(err)
	}
	stages, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil || len(stages) != 1 || stages[0].ID != archived.ID || !stages[0].Archived {
		t.Fatalf("after failed batch stages = %+v, %v", stages, err)
	}
	if got := stageAuditCount(t, db, boot.WorkspaceID, "engagement_stage.created"); got != 1 {
		t.Fatalf("audit count after failed batch = %d, want 1", got)
	}
	var positionAfterFailure int
	if err := db.QueryRowContext(ctx, `SELECT position FROM engagement_stages WHERE workspace_id = ? AND id = ?`, boot.WorkspaceID, archived.ID).Scan(&positionAfterFailure); err != nil || positionAfterFailure != archivedPosition {
		t.Fatalf("archived position after failure = %d, %v, want %d", positionAfterFailure, err, archivedPosition)
	}

	request := []StageInput{{Name: "Open A", Kind: "open"}, {Name: "Open B", Kind: "open"}, {Name: "Won C", Kind: "won"}}
	created, err := svc.CreateStageConfiguration(ctx, owner, boot.WorkspaceID, request, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != len(request) {
		t.Fatalf("created = %+v, want %d stages", created, len(request))
	}
	for i, stage := range created {
		if stage.Name != request[i].Name || stage.Kind != request[i].Kind || stage.Archived {
			t.Fatalf("created[%d] = %+v, want %+v active", i, stage, request[i])
		}
	}
	stages, err = svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil || len(stages) != 4 {
		t.Fatalf("stages after batch = %+v, %v", stages, err)
	}
	for i, wantID := range []StageID{archived.ID, created[0].ID, created[1].ID, created[2].ID} {
		if stages[i].ID != wantID {
			t.Fatalf("stage order[%d] = %s, want %s", i, stages[i].ID, wantID)
		}
	}
	var archivedPositionAfter int
	if err := db.QueryRowContext(ctx, `SELECT position FROM engagement_stages WHERE workspace_id = ? AND id = ?`, boot.WorkspaceID, archived.ID).Scan(&archivedPositionAfter); err != nil || archivedPositionAfter != archivedPosition {
		t.Fatalf("archived position after batch = %d, %v, want %d", archivedPositionAfter, err, archivedPosition)
	}
	if got := stageAuditCount(t, db, boot.WorkspaceID, "engagement_stage.created"); got != 4 {
		t.Fatalf("audit count after batch = %d, want 4", got)
	}

	retried, err := svc.CreateStageConfiguration(ctx, owner, boot.WorkspaceID, request, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(retried) != len(created) {
		t.Fatalf("retry = %+v, want %d stages", retried, len(created))
	}
	for i := range created {
		if retried[i].ID != created[i].ID || retried[i].Name != created[i].Name || retried[i].Kind != created[i].Kind {
			t.Fatalf("retry[%d] = %+v, want %+v", i, retried[i], created[i])
		}
	}
	if got := stageAuditCount(t, db, boot.WorkspaceID, "engagement_stage.created"); got != 4 {
		t.Fatalf("audit count after retry = %d, want 4", got)
	}
	for _, stale := range [][]StageInput{
		{{Name: "Open B", Kind: "open"}, {Name: "Open A", Kind: "open"}, {Name: "Won C", Kind: "won"}},
		{{Name: "Open A", Kind: "open"}, {Name: "Open B", Kind: "open"}, {Name: "Won C", Kind: "open"}},
		{{Name: "Open A", Kind: "open"}},
	} {
		if _, err := svc.CreateStageConfiguration(ctx, owner, boot.WorkspaceID, stale, identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
			t.Fatalf("stale configuration %+v = %v, want ErrStaleStages", stale, err)
		}
	}
	if got := stageAuditCount(t, db, boot.WorkspaceID, "engagement_stage.created"); got != 4 {
		t.Fatalf("audit count after stale = %d, want 4", got)
	}
	var stageCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM engagement_stages WHERE workspace_id = ?`, boot.WorkspaceID).Scan(&stageCount); err != nil || stageCount != 4 {
		t.Fatalf("stage row count = %d, %v, want 4", stageCount, err)
	}
	if _, err := svc.CreateStageConfiguration(ctx, identity.Principal{}, boot.WorkspaceID, request, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized batch = %v, want forbidden", err)
	}
}

func TestRenameStageValidationPermissionsAndAudit(t *testing.T) {
	ctx, db, _, svc, owner, boot := newStageConfigurationFixture(t)
	active, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Old", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveStage(ctx, owner, boot.WorkspaceID, archived.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "   ", strings.Repeat("界", 201), string([]byte{0xff})} {
		if _, err := svc.RenameStage(ctx, owner, boot.WorkspaceID, active.ID, name, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid rename %q = %v, want ErrInvalidInput", name, err)
		}
	}
	if _, err := svc.RenameStage(ctx, identity.Principal{}, boot.WorkspaceID, active.ID, "Denied", identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized rename = %v, want forbidden", err)
	}
	if _, err := svc.RenameStage(ctx, owner, boot.WorkspaceID, archived.ID, "Old renamed", identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("archived rename = %v, want ErrStaleStages", err)
	}
	if _, err := svc.RenameStage(ctx, owner, boot.WorkspaceID, StageID(999999), "Missing", identity.AuditContext{}); !errors.Is(err, ErrStaleStages) {
		t.Fatalf("missing rename = %v, want ErrStaleStages", err)
	}
	renamed, err := svc.RenameStage(ctx, owner, boot.WorkspaceID, active.ID, "  Qualified  ", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if renamed.ID != active.ID || renamed.Name != "Qualified" || renamed.Kind != "open" || renamed.Archived {
		t.Fatalf("renamed = %+v", renamed)
	}
	stages, err := svc.ListStages(ctx, owner, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range stages {
		if stage.ID == active.ID && stage.Name != "Qualified" {
			t.Fatalf("active stage = %+v, want Qualified", stage)
		}
		if stage.ID == archived.ID && stage.Name != "Old" || stage.ID == archived.ID && !stage.Archived {
			t.Fatalf("archived stage = %+v, want Old archived", stage)
		}
	}
	if got := stageAuditCount(t, db, boot.WorkspaceID, "engagement_stage.renamed"); got != 1 {
		t.Fatalf("rename audit count = %d, want 1", got)
	}

}

func TestStageEngagementCountsMap(t *testing.T) {
	ctx, db, auth, svc, owner, boot := newStageConfigurationFixture(t)
	open, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Second", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, stageID := range []StageID{open.ID, open.ID, second.ID} {
		if _, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Engagement", ClientID: client.ID, StageID: stageID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	counts, err := svc.StageEngagementCounts(ctx, owner, boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 2 || counts[open.ID] != 2 || counts[second.ID] != 1 {
		t.Fatalf("counts = %+v, want open=2 second=1", counts)
	}
	if _, err := svc.StageEngagementCounts(ctx, identity.Principal{}, boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized counts = %v, want forbidden", err)
	}
}
