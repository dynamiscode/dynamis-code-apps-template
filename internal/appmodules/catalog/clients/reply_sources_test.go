package clients

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/replysources"
)

type ReplySourceInput = replysources.ReplySourceInput
type PriceOption = catalog.PriceOption
type catalogService = catalog.Service
type replyService = replysources.Service
type testSources struct {
	*catalogService
	*replyService
}

var ErrReplySourceConflict = replysources.ErrReplySourceConflict

func TestReplySourcesSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "sources.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testReplySources(t, db, config.SQLite)
}

func TestReplySourcesPostgres(t *testing.T) { testReplySources(t, testdb.Postgres(t), config.Postgres) }

func testReplySources(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "sources@example.com", Password: "long-enough-password", WorkspaceName: "Sources"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	replies := replysources.NewService(db, auth)
	replies.SetCatalogFacts(replyFacts{})
	service := testSources{catalog.NewService(db, auth, nil), replies}
	input := ReplySourceInput{Kind: "answer", Question: "When?", Answer: "Today."}
	id, err := service.SaveReplySource(ctx, actor, owner.WorkspaceID, 0, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	var member identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, '2026-01-01T00:00:00Z') RETURNING id`, "member-sources@example.com").Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'source-reader', 1, 'Reader', '[]', '[{"Permission":"workspace:read"},{"Permission":"clients:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, member, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("source-reader")); err != nil {
		t.Fatal(err)
	}
	memberActor, err := auth.Authorize(ctx, member, owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewReplySource(ctx, memberActor, owner.WorkspaceID, id); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member preview: %v", err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewReplySource(ctx, otherActor, other, id); !errors.Is(err, replysources.ErrNotFound) {
		t.Fatalf("foreign preview: %v", err)
	}
	preview, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || preview.Status != "Draft" {
		t.Fatalf("draft: %+v %v", preview, err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, preview); err != nil {
		t.Fatal(err)
	}
	approved, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || approved.Status != "Approved" {
		t.Fatalf("approved: %+v %v", approved, err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	content, err := replies.EligibleInTx(ctx, tx, actor, owner.WorkspaceID, id)
	if err != nil || content != approved.Content {
		t.Fatalf("eligible: %q %v", content, err)
	}
	_ = tx.Rollback()
	input.Answer = "Tomorrow."
	if _, err := service.SaveReplySource(ctx, actor, owner.WorkspaceID, id, approved.Revision, input); err != nil {
		t.Fatal(err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, approved); !errors.Is(err, ErrReplySourceConflict) {
		t.Fatalf("stale approval: %v", err)
	}
	stale, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || stale.Status != "Stale" {
		t.Fatalf("stale: %+v %v", stale, err)
	}
	tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replies.EligibleInTx(ctx, tx, actor, owner.WorkspaceID, id); !errors.Is(err, ErrReplySourceConflict) {
		t.Fatalf("stale eligibility: %v", err)
	}
	_ = tx.Rollback()
	if err := service.ArchiveReplySource(ctx, actor, owner.WorkspaceID, id, stale.Revision); err != nil {
		t.Fatal(err)
	}
	archived, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, id)
	if err != nil || archived.Status != "Archived" {
		t.Fatalf("archived: %+v %v", archived, err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, stale); !errors.Is(err, ErrReplySourceConflict) {
		t.Fatalf("archived approval: %v", err)
	}

	entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Class", nil, []PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	entryID, priceID := int64(entry.ID), int64(entry.Prices[0].ID)
	priceSource, err := service.SaveReplySource(ctx, actor, owner.WorkspaceID, 0, 0, ReplySourceInput{Kind: "catalog_price", EntryID: &entryID, PriceID: &priceID})
	if err != nil {
		t.Fatal(err)
	}
	pricePreview, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, pricePreview); err != nil {
		t.Fatal(err)
	}
	if err := service.SetArchived(ctx, actor, owner.WorkspaceID, entry.ID, true); err != nil {
		t.Fatal(err)
	}
	hidden, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil || hidden.Status != "Stale" {
		t.Fatalf("archived fact: %+v %v", hidden, err)
	}
	if err := service.SetArchived(ctx, actor, owner.WorkspaceID, entry.ID, false); err != nil {
		t.Fatal(err)
	}
	pricePreview, err = service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil || pricePreview.Status != "Stale" {
		t.Fatalf("restored fact: %+v %v", pricePreview, err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, pricePreview); err != nil {
		t.Fatal(err)
	}
	if err := service.UpdatePrice(ctx, actor, owner.WorkspaceID, entry.ID, entry.Prices[0].ID, PriceOption{Mode: "manual", Currency: "USD", Variant: "Changed"}); err != nil {
		t.Fatal(err)
	}
	if err := service.UpdatePrice(ctx, actor, owner.WorkspaceID, entry.ID, entry.Prices[0].ID, PriceOption{Mode: "manual", Currency: "USD", Variant: "Standard"}); err != nil {
		t.Fatal(err)
	}
	changed, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil || changed.Status != "Stale" {
		t.Fatalf("price ABA: %+v %v", changed, err)
	}
	if err := service.ApproveReplySource(ctx, actor, owner.WorkspaceID, pricePreview); !errors.Is(err, ErrReplySourceConflict) {
		t.Fatalf("price stale approval: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM catalog_prices WHERE id=$1`, priceID); err != nil {
		t.Fatal(err)
	}
	deleted, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil || deleted.Status != "Stale" {
		t.Fatalf("deleted price: %+v %v", deleted, err)
	}
	insert := `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) VALUES ($1,$2,'manual',NULL,'USD','Standard','')`
	if driver == config.Postgres {
		insert = `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) OVERRIDING SYSTEM VALUE VALUES ($1,$2,'manual',NULL,'USD','Standard','')`
	}
	if _, err := db.ExecContext(ctx, insert, priceID, entryID); err != nil {
		t.Fatal(err)
	}
	replaced, err := service.PreviewReplySource(ctx, actor, owner.WorkspaceID, priceSource)
	if err != nil || replaced.Status != "Stale" {
		t.Fatalf("replacement: %+v %v", replaced, err)
	}

	tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	section, count, err := (replysources.ReplySourceExport{Service: replies}).ExportSection(ctx, tx, actor, owner.WorkspaceID, 100)
	if err != nil || count != 5 || section["replySources"] == nil || section["replySourceApprovals"] == nil {
		t.Fatalf("export: count=%d section=%v err=%v", count, section, err)
	}
	limited, count, err := (replysources.ReplySourceExport{Service: replies}).ExportSection(ctx, tx, actor, owner.WorkspaceID, 1)
	if err != nil || count != 1 || limited != nil {
		t.Fatalf("bounded export: count=%d section=%v err=%v", count, limited, err)
	}
	_ = tx.Rollback()

	raceID, err := replies.SaveReplySource(ctx, actor, owner.WorkspaceID, 0, 0, ReplySourceInput{Kind: "answer", Question: "Race?", Answer: "Before"})
	if err != nil {
		t.Fatal(err)
	}
	racePreview, err := replies.PreviewReplySource(ctx, actor, owner.WorkspaceID, raceID)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	approvalResult := make(chan error, 1)
	editResult := make(chan error, 1)
	go func() {
		<-start
		approvalResult <- replies.ApproveReplySource(ctx, actor, owner.WorkspaceID, racePreview)
	}()
	go func() {
		<-start
		_, err := replies.SaveReplySource(ctx, actor, owner.WorkspaceID, raceID, racePreview.Revision, ReplySourceInput{Kind: "answer", Question: "Race?", Answer: "After"})
		editResult <- err
	}()
	close(start)
	approveErr, editErr := <-approvalResult, <-editResult
	if approveErr != nil && editErr != nil {
		t.Fatalf("both concurrent operations failed: approval=%v edit=%v", approveErr, editErr)
	}
	final, err := replies.PreviewReplySource(ctx, actor, owner.WorkspaceID, raceID)
	if err != nil {
		t.Fatal(err)
	}
	if editErr == nil && final.Status == "Approved" {
		t.Fatalf("changed source stayed approved: %+v", final)
	}
	if final.Status == "Approved" && final.Content != racePreview.Content {
		t.Fatalf("approval covers unreviewed content: %+v", final)
	}
}
