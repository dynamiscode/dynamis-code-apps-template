package clients

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestReviewCaseExportOwnerRecoveryAndNonOwnerDenial(t *testing.T) {
	f := newFixture(t)
	audit := identity.AuditContext{}
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Restricted client"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	reviewCase, err := f.service.CreateReviewCase(f.ctx, f.owner, f.workspaceID, ReviewCaseInput{
		ClientID: client.ID, AssigneeID: f.owner.UserID, Reason: "Recoverable case", NextAction: "Call", RequestKey: "recovery",
	}, audit)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var manager identity.WorkspaceID
	if err := f.db.QueryRowContext(f.ctx, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Manager", now).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, manager, f.owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, f.workspaceID, manager, now, `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	managerActor, err := f.auth.Authorize(f.ctx, f.owner.UserID, manager, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.SetManagedFeatureRestriction(f.ctx, managerActor, f.workspaceID, "clients", true, audit); err != nil {
		t.Fatal(err)
	}

	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 4<<20, f.service)
	exporter.AddSource(f.service)
	exporter.AddSource(ReviewCasesExportSource{Service: f.service})
	payload, err := exporter.Export(f.ctx, f.owner, f.workspaceID, audit)
	if err != nil {
		t.Fatalf("owner recovery export: %v", err)
	}
	if !bytes.Contains(payload, []byte(reviewCase.ID.String())) || !bytes.Contains(payload, []byte("Recoverable case")) {
		t.Fatalf("owner recovery export omitted review case: %s", payload)
	}

	tx, err := f.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sections, count, err := (ReviewCasesExportSource{Service: f.service}).ExportSection(f.ctx, tx, f.member, f.workspaceID, 100)
	if !errors.Is(err, identity.ErrForbidden) || sections != nil || count != 0 {
		t.Fatalf("non-owner restricted review case export = %v, %d, %v; want forbidden", sections, count, err)
	}
}
