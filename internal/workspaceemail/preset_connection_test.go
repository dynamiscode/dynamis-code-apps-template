package workspaceemail

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

func TestPresetConnectionSnapshotAndAuthority(t *testing.T) {
	ctx := context.Background()
	service, db, actor, seen := testService(t, &recordingSender{})
	var target identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", stamp(time.Now())).Scan(&target); err != nil {
		t.Fatal(err)
	}
	grants := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":true,"delegate":true}}`
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, actor.WorkspaceID, stamp(time.Now()), grants); err != nil {
		t.Fatal(err)
	}
	begin := func() *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	tx := begin()
	if _, err := service.CapturePresetConnection(ctx, tx, actor); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("capture copied instance fallback: %v", err)
	}
	tx.Rollback()
	if err := service.Save(ctx, actor, actor.WorkspaceID, validInput("original-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	tx = begin()
	snapshot, err := service.CapturePresetConnection(ctx, tx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(snapshot), "original-secret") {
		t.Fatal("snapshot exposed plaintext credential")
	}
	summary, err := service.DescribePresetConnection(snapshot)
	if err != nil || summary != (identity.PresetConnectionSummary{Provider: ProviderSMTP, SenderAddress: "mailer@example.com", SenderName: "Dynamis"}) {
		t.Fatalf("captured connection summary = %+v, %v", summary, err)
	}
	if _, err := service.DescribePresetConnection([]byte(`{}`)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid snapshot summary: %v", err)
	}
	if err := service.Save(ctx, actor, actor.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	tx = begin()
	if err := service.ApplyPresetConnection(ctx, tx, actor, target, snapshot, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if *seen != "original-secret" {
		t.Fatal("apply did not validate captured credential")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_email_connections WHERE workspace_id = ?`, target).Scan(&count); err != nil || count != 0 {
		t.Fatalf("caller rollback retained connection: %d, %v", count, err)
	}
	tx = begin()
	if err := service.ApplyPresetConnection(ctx, tx, actor, target, snapshot, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	service.fallback = nil
	tx = begin()
	if err := service.ResetPresetConnection(ctx, tx, actor, target, identity.AuditContext{}); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("reset without fallback: %v", err)
	}
	tx.Rollback()
	service.fallback = &recordingSender{}
	tx = begin()
	if err := service.ResetPresetConnection(ctx, tx, actor, target, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_email_connections WHERE workspace_id = ?`, target).Scan(&count); err != nil || count != 0 {
		t.Fatalf("reset retained connection: %d, %v", count, err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, `{"connections":{"exercise":false,"delegate":false}}`, target); err != nil {
		t.Fatal(err)
	}
	tx = begin()
	if err := service.ApplyPresetConnection(ctx, tx, actor, target, snapshot, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked authority applied snapshot: %v", err)
	}
	tx.Rollback()
}
