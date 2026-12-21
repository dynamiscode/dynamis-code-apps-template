package publiclimits

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func newSQLite(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "limits.db"), MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestConsumeSQLite(t *testing.T) { exerciseConsume(t, newSQLite(t), config.SQLite) }

func TestConsumePostgres(t *testing.T) {
	db := testdb.Postgres(t)
	exerciseConsume(t, db, config.Postgres)
}

func exerciseConsume(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	service := New(db, driver)
	now := time.Unix(1_800_000_000, 0).UTC()
	service.now = func() time.Time { return now }
	buckets := []Bucket{
		{Key: "source-key", Limit: 2, WindowSeconds: 60},
		{Key: "target-key", Limit: 2, WindowSeconds: 60},
		{Key: "global-key", Limit: 100, WindowSeconds: 60},
	}
	for i := range 2 {
		result, err := service.Consume(ctx, buckets)
		if err != nil || !result.Allowed {
			t.Fatalf("consume %d = %+v %v", i, result, err)
		}
	}
	result, err := service.Consume(ctx, buckets)
	if err != nil || result.Allowed || result.RetryAfterSeconds < 1 || result.RetryAfterSeconds > 60 {
		t.Fatalf("over limit = %+v %v", result, err)
	}
	// A denied request increments no bucket atomically: the other key is still
	// at 2, and the next window starts fresh.
	now = now.Add(60 * time.Second)
	result, err = service.Consume(ctx, buckets)
	if err != nil || !result.Allowed {
		t.Fatalf("next window = %+v %v", result, err)
	}
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM public_rate_limit_windows`).Scan(&rows); err != nil || rows != 3 {
		t.Fatalf("stored rows = %d %v", rows, err)
	}
	if _, err := service.Consume(ctx, []Bucket{{Key: "x", Limit: 1, WindowSeconds: 1}, {Key: "x", Limit: 1, WindowSeconds: 1}}); err == nil {
		t.Fatal("duplicate bucket key accepted")
	}
}

func TestConsumeConcurrentSQLite(t *testing.T) {
	exerciseConcurrent(t, newSQLite(t), config.SQLite)
}

func TestConsumeConcurrentPostgres(t *testing.T) {
	exerciseConcurrent(t, testdb.Postgres(t), config.Postgres)
}

func exerciseConcurrent(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	service := New(db, driver)
	now := time.Unix(1_800_000_000, 0).UTC()
	service.now = func() time.Time { return now }
	buckets := []Bucket{{Key: "shared-source", Limit: 5, WindowSeconds: 60}}
	var wg sync.WaitGroup
	results := make(chan Result, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := service.Consume(ctx, buckets)
			if err != nil {
				t.Errorf("consume: %v", err)
				return
			}
			results <- result
		}()
	}
	wg.Wait()
	close(results)
	allowed := 0
	for result := range results {
		if result.Allowed {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("allowed = %d, want 5", allowed)
	}
}
