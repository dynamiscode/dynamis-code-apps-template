package finance

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"modernc.org/sqlite"
)

func TestCardRaceSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "cards.db"), MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardRace(t, db, config.SQLite)
}

func TestCardRacePostgres(t *testing.T) {
	testCardRace(t, testdb.Postgres(t), config.Postgres)
}

func testCardRace(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-race@example.com", Password: "long-enough-password", WorkspaceName: "Card race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)

	// SQLite can reject a transaction upgrading a concurrent read to a write.
	retry := func(operation func() error) error {
		for attempt := 0; ; attempt++ {
			err := operation()
			var sqliteErr *sqlite.Error
			if driver != config.SQLite || attempt == 19 || !errors.As(err, &sqliteErr) || (sqliteErr.Code()&255 != 5 && sqliteErr.Code()&255 != 6) {
				return err
			}
			time.Sleep(time.Duration(attempt+1) * time.Millisecond)
		}
	}
	race := func(operation func(int) error) [2]error {
		var errs [2]error
		var wg sync.WaitGroup
		ready := make(chan struct{}, 2)
		start := make(chan struct{})
		for i := range errs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ready <- struct{}{}
				<-start
				errs[i] = retry(func() error { return operation(i) })
			}(i)
		}
		<-ready
		<-ready
		close(start)
		wg.Wait()
		return errs
	}

	opening := CardCreateInput{Name: "Card", Currency: "USD", Amount: "12.34", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening statement", Reason: "Onboarding", Attested: true, OperationKey: "race-open"}
	var created [2]Card
	errs := race(func(i int) error {
		var err error
		created[i], err = s.CreateCard(ctx, actor, owner.WorkspaceID, opening)
		return err
	})
	if errs[0] != nil || errs[1] != nil || created[0].ID == 0 || created[0].ID != created[1].ID {
		t.Fatalf("duplicate creates: cards=%+v errors=%v", created, errs)
	}
	cards, err := s.ListCards(ctx, actor, owner.WorkspaceID)
	if err != nil || len(cards) != 1 || cards[0].ID != created[0].ID {
		t.Fatalf("created cards: %+v, %v", cards, err)
	}

	first := CardCorrectionInput{Amount: "10.00", Locale: "en", EffectiveOn: "2020-02-01", Reason: "First correction", Revision: 1, OperationKey: "race-correction"}
	errs = race(func(int) error { return s.CorrectCard(ctx, actor, owner.WorkspaceID, created[0].ID, first) })
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("duplicate corrections: %v", errs)
	}
	card, history, err := s.GetCard(ctx, actor, owner.WorkspaceID, created[0].ID)
	if err != nil || card.OpeningAmountMinor != 1234 || card.Revision != 2 || len(history) != 1 || history[0].AmountMinor != -234 || history[0].EffectiveOn != first.EffectiveOn || history[0].Reason != first.Reason {
		t.Fatalf("duplicate correction history: card=%+v history=%+v error=%v", card, history, err)
	}
	originalHistory := history[0]

	inputs := [2]CardCorrectionInput{
		{Amount: "8.00", Locale: "en", EffectiveOn: "2020-03-01", Reason: "Correction A", Revision: 2, OperationKey: "race-competing-a"},
		{Amount: "7.00", Locale: "en", EffectiveOn: "2020-03-01", Reason: "Correction B", Revision: 2, OperationKey: "race-competing-b"},
	}
	errs = race(func(i int) error { return s.CorrectCard(ctx, actor, owner.WorkspaceID, created[0].ID, inputs[i]) })
	winner := 0
	if errs[0] != nil && errs[1] == nil {
		winner = 1
	}
	if errs[winner] != nil || !errors.Is(errs[1-winner], ErrConflict) {
		t.Fatalf("competing corrections: %v", errs)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, created[0].ID, inputs[winner]); err != nil {
		t.Fatalf("winning correction retry: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, created[0].ID, inputs[1-winner]); !errors.Is(err, ErrConflict) {
		t.Fatalf("losing correction retry: %v", err)
	}
	card, history, err = s.GetCard(ctx, actor, owner.WorkspaceID, created[0].ID)
	wantDelta := int64(-200)
	if winner == 1 {
		wantDelta = -300
	}
	if err != nil || card.Name != opening.Name || card.Currency != opening.Currency || card.OpeningAmountMinor != 1234 || card.OpeningOn != opening.OpeningOn || card.OpeningReference != opening.Reference || card.OpeningReason != opening.Reason || card.Revision != 3 || len(history) != 2 || history[0] != originalHistory || history[1].AmountMinor != wantDelta || history[1].EffectiveOn != inputs[winner].EffectiveOn || history[1].Reason != inputs[winner].Reason {
		t.Fatalf("competing correction history: card=%+v history=%+v error=%v", card, history, err)
	}
}
