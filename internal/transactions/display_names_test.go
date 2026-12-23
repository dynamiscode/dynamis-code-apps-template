package transactions

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestUserDisplayNamesBatchesLookup(t *testing.T) {
	ctx := context.Background()
	db, counted := countingSQLite(t)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insertUser := func(email, displayName string) identity.UserID {
		t.Helper()
		var id int64
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at, display_name) VALUES (?, ?, ?) RETURNING id`, email, now, displayName).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return identity.UserID(id)
	}
	alpha := insertUser("alpha@example.com", "Alpha Name")
	beta := insertUser("beta@example.com", "Beta Name")
	nameless := insertUser("nameless@example.com", "")
	service := NewService(db, nil)

	counted.queries.Store(0)
	names, err := service.UserDisplayNames(ctx, []identity.UserID{alpha, beta, beta, nameless, 999999})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[alpha] != "Alpha Name" || names[beta] != "Beta Name" {
		t.Fatalf("names = %+v", names)
	}
	if counted.queries.Load() != 1 {
		t.Fatalf("queries = %d, want 1 batched lookup", counted.queries.Load())
	}

	counted.queries.Store(0)
	empty, err := service.UserDisplayNames(ctx, nil)
	if err != nil || len(empty) != 0 || counted.queries.Load() != 0 {
		t.Fatalf("empty = %+v, err = %v, queries = %d", empty, err, counted.queries.Load())
	}
	if _, err := service.UserDisplayNames(ctx, []identity.UserID{0}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero id error = %v", err)
	}
	tooMany := make([]identity.UserID, 101)
	for i := range tooMany {
		tooMany[i] = identity.UserID(i + 1)
	}
	if _, err := service.UserDisplayNames(ctx, tooMany); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("101 ids error = %v", err)
	}
}
