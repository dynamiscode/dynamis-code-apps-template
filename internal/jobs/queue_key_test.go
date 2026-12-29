package jobs

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

// A deduplication key names an entity row, so only a positive integer key is valid.
func TestEnqueueRejectsNonPositiveDedupKey(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	workspaceID := insertJobsWorkspace(t, db)
	queue := NewQueue(db, config.SQLite, nil)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, key := range []int64{0, -1} {
		if err := queue.EnqueueTx(ctx, tx, workspaceID, "keys", key, `{"value":1}`, time.Now()); err == nil {
			t.Fatalf("EnqueueTx(key %d) error = nil; want rejection", key)
		}
	}
}
