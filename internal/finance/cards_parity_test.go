package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCardParitySQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardParity(t, db, config.SQLite)
}

func TestCardParityPostgres(t *testing.T) {
	testCardParity(t, testdb.Postgres(t), config.Postgres)
}

func testCardParity(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-parity@example.com", Password: "long-enough-password", WorkspaceName: "Cards"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	input := CardCreateInput{Name: "Card", Currency: "USD", Amount: "90071992547409.93", Locale: "en", OpeningOn: "2020-01-01", Reference: "Statement", Reason: "Opening", Attested: true, OperationKey: "card-open"}
	correction := CardCorrectionInput{Amount: "90071992547409.91", Locale: "en", EffectiveOn: "2020-02-01", Reason: "Correction", Revision: 1, OperationKey: "card-correct"}

	installCardAuditFailure(t, db, driver)
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, input); err == nil || !strings.Contains(err.Error(), "injected card audit failure") {
		t.Fatalf("create did not reach audit failure: %v", err)
	}
	cards, err := s.ListCards(ctx, actor, owner.WorkspaceID)
	if err != nil || len(cards) != 0 {
		t.Fatalf("failed create left cards: %+v %v", cards, err)
	}
	assertCardAuditCount(t, db, owner.WorkspaceID, 0)
	dropCardAuditFailure(t, db, driver)
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, input)
	if err != nil || card.OpeningAmountMinor != 9007199254740993 || card.Revision != 1 {
		t.Fatalf("retry create: %+v %v", card, err)
	}
	if retry, err := s.CreateCard(ctx, actor, owner.WorkspaceID, input); err != nil || retry.ID != card.ID || retry.OpeningAmountMinor != 9007199254740993 {
		t.Fatalf("create replay: %+v %v", retry, err)
	}
	changed := input
	changed.Amount = "90071992547409.94"
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("create key with different amount: %v", err)
	}

	installCardAuditFailure(t, db, driver)
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err == nil || !strings.Contains(err.Error(), "injected card audit failure") {
		t.Fatalf("correction did not reach audit failure: %v", err)
	}
	detail, history, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.Revision != 1 || detail.OpeningAmountMinor != 9007199254740993 || len(history) != 0 {
		t.Fatalf("failed correction left changes: %+v %+v %v", detail, history, err)
	}
	assertCardAuditCount(t, db, owner.WorkspaceID, 1)
	dropCardAuditFailure(t, db, driver)
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err != nil {
		t.Fatalf("retry correction: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err != nil {
		t.Fatalf("correction replay: %v", err)
	}
	changedCorrection := correction
	changedCorrection.Amount = "90071992547409.90"
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, changedCorrection); !errors.Is(err, ErrConflict) {
		t.Fatalf("correction key with different amount: %v", err)
	}
	detail, history, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.Revision != 2 || detail.OpeningAmountMinor != 9007199254740993 || len(history) != 1 || history[0].AmountMinor != -2 {
		t.Fatalf("correction state: %+v %+v %v", detail, history, err)
	}

	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('card-parity-admin@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020')`, owner.WorkspaceID, user, identity.Admin); err != nil {
		t.Fatal(err)
	}
	otherAdmin := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := s.CreateCard(ctx, otherAdmin, owner.WorkspaceID, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("another actor reused create key: %v", err)
	}
	if err := s.CorrectCard(ctx, otherAdmin, owner.WorkspaceID, card.ID, correction); !errors.Is(err, ErrConflict) {
		t.Fatalf("another actor reused correction key: %v", err)
	}

	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetCard(ctx, otherActor, other, card.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace read: %v", err)
	}
	if err := s.CorrectCard(ctx, otherActor, other, card.ID, correction); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace correction: %v", err)
	}
	otherCard, err := s.CreateCard(ctx, otherActor, other, input)
	if err != nil || otherCard.ID == card.ID || otherCard.OpeningAmountMinor != 9007199254740993 {
		t.Fatalf("same create key in other workspace: %+v %v", otherCard, err)
	}
	if err := s.CorrectCard(ctx, otherActor, other, otherCard.ID, correction); err != nil {
		t.Fatalf("same correction key in other workspace: %v", err)
	}
	otherDetail, otherHistory, err := s.GetCard(ctx, otherActor, other, otherCard.ID)
	if err != nil || otherDetail.Revision != 2 || len(otherHistory) != 1 || otherHistory[0].AmountMinor != -2 {
		t.Fatalf("other workspace state: %+v %+v %v", otherDetail, otherHistory, err)
	}
	assertCardAuditCount(t, db, owner.WorkspaceID, 2)
	assertCardAuditCount(t, db, other, 2)
	for _, item := range []struct {
		workspace identity.WorkspaceID
		id        int64
	}{{owner.WorkspaceID, card.ID}, {other, otherCard.ID}} {
		var created, corrected int
		err := db.QueryRowContext(ctx, `SELECT SUM(CASE WHEN event_type='finance.card.created' AND action='finance.card.create' THEN 1 ELSE 0 END), SUM(CASE WHEN event_type='finance.card.corrected' AND action='finance.card.correct' THEN 1 ELSE 0 END) FROM audit_events WHERE workspace_id=$1 AND actor_user_id=$2 AND target_type='finance_card' AND target_key=$3 AND outcome='success'`, item.workspace, owner.UserID, item.id).Scan(&created, &corrected)
		if err != nil || created != 1 || corrected != 1 {
			t.Fatalf("card audit identity: created=%d corrected=%d err=%v", created, corrected, err)
		}
	}

	maxInput := input
	maxInput.Amount = "92233720368547758.07"
	maxInput.OperationKey = "card-max"
	maxCard, err := s.CreateCard(ctx, actor, owner.WorkspaceID, maxInput)
	if err != nil {
		t.Fatal(err)
	}
	future := CardCorrectionInput{Amount: "0", Locale: "en", EffectiveOn: "2099-01-01", Reason: "Future", Revision: 1, OperationKey: "max-future"}
	preview, err := s.PreviewCardCorrection(ctx, actor, owner.WorkspaceID, maxCard.ID, future)
	if err != nil || preview.Original != 9223372036854775807 || preview.Delta != -9223372036854775807 || preview.BeforeEffective != preview.Original || preview.AfterEffective != 0 {
		t.Fatalf("future preview: %+v %v", preview, err)
	}
	before, historyBefore, err := s.GetCard(ctx, actor, owner.WorkspaceID, maxCard.ID)
	if err != nil || before.Revision != 1 || len(historyBefore) != 0 {
		t.Fatalf("preview mutated state: %+v %+v %v", before, historyBefore, err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, maxCard.ID, future); err != nil {
		t.Fatal(err)
	}
	after, historyAfter, err := s.GetCard(ctx, actor, owner.WorkspaceID, maxCard.ID)
	if err != nil || after.Revision != 2 || len(historyAfter) != 1 || historyAfter[0].AmountMinor != preview.Delta || historyAfter[0].EffectiveOn != preview.EffectiveOn {
		t.Fatalf("preview differs from commit: %+v %+v %v", after, historyAfter, err)
	}
	backdated := CardCorrectionInput{Amount: "1", Locale: "en", EffectiveOn: "2021-01-01", Reason: "Backdated", Revision: 2, OperationKey: "max-backdated"}
	if _, err := s.PreviewCardCorrection(ctx, actor, owner.WorkspaceID, maxCard.ID, backdated); !errors.Is(err, ErrConflict) {
		t.Fatalf("backdated preview did not fail closed: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, maxCard.ID, backdated); !errors.Is(err, ErrConflict) {
		t.Fatalf("backdated commit did not fail closed: %v", err)
	}
	backdated.EffectiveOn = "2099-01-01"
	preview, err = s.PreviewCardCorrection(ctx, actor, owner.WorkspaceID, maxCard.ID, backdated)
	if err != nil || preview.BeforeEffective != 0 || preview.AfterEffective != 100 || preview.Delta != 100 {
		t.Fatalf("same-date preview: %+v %v", preview, err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, maxCard.ID, backdated); err != nil {
		t.Fatal(err)
	}
	_, historyAfter, err = s.GetCard(ctx, actor, owner.WorkspaceID, maxCard.ID)
	if err != nil || len(historyAfter) != 2 || historyAfter[1].AmountMinor != preview.Delta {
		t.Fatalf("same-date commit differs: %+v %v", historyAfter, err)
	}
	stale := CardCorrectionInput{Amount: "2", Locale: "en", EffectiveOn: "2100-01-01", Reason: "Stale", Revision: 2, OperationKey: "stale"}
	if _, err := s.PreviewCardCorrection(ctx, actor, owner.WorkspaceID, maxCard.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale preview: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, maxCard.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale commit: %v", err)
	}
	if _, err := s.PreviewCardCorrection(ctx, otherActor, other, maxCard.ID, stale); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace preview: %v", err)
	}
}

func assertCardAuditCount(t *testing.T, db *sql.DB, workspace identity.WorkspaceID, want int) {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND event_type IN ('finance.card.created','finance.card.corrected')`, workspace).Scan(&count); err != nil || count != want {
		t.Fatalf("card audit count: got %d want %d: %v", count, want, err)
	}
}

func installCardAuditFailure(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	if driver == config.SQLite {
		if _, err := db.Exec(`CREATE TRIGGER fail_card_audit BEFORE INSERT ON audit_events WHEN NEW.event_type IN ('finance.card.created','finance.card.corrected') BEGIN SELECT RAISE(ABORT, 'injected card audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		return
	}
	if _, err := db.Exec(`CREATE OR REPLACE FUNCTION fail_card_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type IN ('finance.card.created','finance.card.corrected') THEN RAISE EXCEPTION 'injected card audit failure'; END IF; RETURN NEW; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_card_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION fail_card_audit()`); err != nil {
		t.Fatal(err)
	}
}

func dropCardAuditFailure(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	query := `DROP TRIGGER fail_card_audit`
	if driver == config.Postgres {
		query += ` ON audit_events`
	}
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}
