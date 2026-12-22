package publiclimits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

const (
	maxBuckets       = 8
	maxKeyLength     = 128
	maxLimit         = 1_000_000
	maxWindowSeconds = 86400
)

var ErrInvalidBucket = errors.New("public rate limit bucket is invalid")

type Bucket struct {
	Key           string `json:"key"`
	Limit         int    `json:"limit"`
	WindowSeconds int    `json:"windowSeconds"`
}

type Result struct {
	Allowed           bool `json:"allowed"`
	RetryAfterSeconds int  `json:"retryAfterSeconds,omitempty"`
}

type Service struct {
	db     *sql.DB
	driver config.DatabaseDriver
	now    func() time.Time
}

func New(db *sql.DB, driver config.DatabaseDriver) *Service {
	return &Service{db: db, driver: driver, now: time.Now}
}

func validateBuckets(buckets []Bucket) error {
	if len(buckets) == 0 || len(buckets) > maxBuckets {
		return ErrInvalidBucket
	}
	seen := make(map[string]bool, len(buckets))
	for _, bucket := range buckets {
		if bucket.Key == "" || len(bucket.Key) > maxKeyLength {
			return ErrInvalidBucket
		}
		if bucket.Limit < 1 || bucket.Limit > maxLimit {
			return ErrInvalidBucket
		}
		if bucket.WindowSeconds < 1 || bucket.WindowSeconds > maxWindowSeconds {
			return ErrInvalidBucket
		}
		if seen[bucket.Key] {
			return ErrInvalidBucket
		}
		seen[bucket.Key] = true
	}
	return nil
}

// Consume atomically increments every bucket or none. A denied request reports
// when the limiting window resets; storage errors are returned for the caller
// to fail closed.
func (s *Service) Consume(ctx context.Context, buckets []Bucket) (Result, error) {
	if err := validateBuckets(buckets); err != nil {
		return Result{}, err
	}
	sorted := append([]Bucket(nil), buckets...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Key < sorted[j].Key })
	now := s.now().UTC().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `DELETE FROM public_rate_limit_windows WHERE expires_at <= ?`), now); err != nil {
		return Result{}, fmt.Errorf("prune public rate limits: %w", err)
	}
	for _, bucket := range sorted {
		windowSeconds := int64(bucket.WindowSeconds)
		started := (now / windowSeconds) * windowSeconds
		expires := started + windowSeconds
		query := database.Rebind(s.driver, `INSERT INTO public_rate_limit_windows (key_hash, window_start, count, expires_at)
			VALUES (?, ?, 1, ?)
			ON CONFLICT (key_hash) DO UPDATE SET
				count = CASE WHEN public_rate_limit_windows.window_start < excluded.window_start THEN 1 ELSE public_rate_limit_windows.count + 1 END,
				window_start = excluded.window_start,
				expires_at = excluded.expires_at
			WHERE public_rate_limit_windows.window_start < excluded.window_start OR public_rate_limit_windows.count < ?
			RETURNING window_start`)
		var currentStart int64
		err := tx.QueryRowContext(ctx, query, bucket.Key, started, expires, bucket.Limit).Scan(&currentStart)
		if errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			return Result{Allowed: false, RetryAfterSeconds: retryAfter(ctx, s.db, s.driver, bucket.Key, started, windowSeconds, now)}, nil
		}
		if err != nil {
			return Result{}, fmt.Errorf("consume public rate limit: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Result{}, err
	}
	return Result{Allowed: true}, nil
}

func retryAfter(ctx context.Context, db *sql.DB, driver config.DatabaseDriver, key string, fallbackStart, windowSeconds, now int64) int {
	started := fallbackStart
	query := database.Rebind(driver, `SELECT window_start FROM public_rate_limit_windows WHERE key_hash = ?`)
	var current int64
	if err := db.QueryRowContext(ctx, query, key).Scan(&current); err == nil && current > 0 {
		started = current
	}
	retry := started + windowSeconds - now
	if retry < 1 {
		retry = 1
	}
	return int(retry)
}
