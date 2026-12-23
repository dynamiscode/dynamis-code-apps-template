package identity

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCreateSessionConcurrentLimitSQLite(t *testing.T) {
	service, db := newTestService(t)
	db.SetMaxOpenConns(4)
	owner := bootstrapOwner(t, service)
	verifyConcurrentSessionLimit(t, service, db, owner)
}

func TestCreateSessionConcurrentLimitPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32}
	owner := bootstrapOwner(t, service)
	verifyConcurrentSessionLimit(t, service, db, owner)
}

func verifyConcurrentSessionLimit(t *testing.T, service *Service, db *sql.DB, owner BootstrapResult) {
	t.Helper()
	const attempts = 24
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan error, attempts)
	for range attempts {
		go func() {
			<-start
			_, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, AuditContext{})
			results <- err
		}()
	}
	close(start)
	for range attempts {
		if err := <-results; err != nil {
			t.Fatalf("CreateSession error = %v", err)
		}
	}
	var active int
	if err := service.queryRow(ctx, db, `
		SELECT COUNT(*) FROM sessions
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
	`, owner.UserID, timestamp(service.now())).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != maxActiveSessionsPerUser {
		t.Fatalf("active sessions = %d, want %d", active, maxActiveSessionsPerUser)
	}
}

func TestCreateSessionTimeoutLeavesNoSessionSQLite(t *testing.T) {
	service, db := newTestService(t)
	db.SetMaxOpenConns(2)
	owner := bootstrapOwner(t, service)
	holder, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.ExecContext(context.Background(),
		`UPDATE users SET display_name = display_name WHERE id = ?`, owner.UserID,
	); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, AuditContext{}); err == nil {
		t.Fatal("CreateSession succeeded while SQLite write lock was held")
	}
	if elapsed := time.Since(started); elapsed > 6*time.Second {
		t.Fatalf("CreateSession timeout took %s, want bounded", elapsed)
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	var sessions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, owner.UserID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("sessions after timeout = %d, want 0", sessions)
	}
}

func TestPostgresCreateSessionLockTimeoutRollsBack(t *testing.T) {
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32}
	owner := bootstrapOwner(t, service)
	ctx := context.Background()
	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	value := uint64(owner.UserID)
	if _, err := holder.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock($1, $2)`, int32(value>>32), int32(value),
	); err != nil {
		t.Fatal(err)
	}
	createCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	if _, err := service.CreateSession(createCtx, owner.UserID, "local", "", time.Hour, AuditContext{}); err == nil {
		t.Fatal("CreateSession succeeded while session lock was held")
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("CreateSession waited %s, want bounded by lock timeout", elapsed)
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	var sessions int
	if err := service.queryRow(ctx, db, `SELECT COUNT(*) FROM sessions WHERE user_id = ?`, owner.UserID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("sessions after lock timeout = %d, want 0", sessions)
	}
}

func TestPostgresCreateSessionNotBlockedByUserUpdate(t *testing.T) {
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32}
	owner := bootstrapOwner(t, service)
	ctx := context.Background()
	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.ExecContext(ctx,
		`UPDATE users SET display_name = 'locked' WHERE id = $1`, owner.UserID,
	); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, AuditContext{})
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("CreateSession error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CreateSession blocked on an unrelated users row update")
	}
}
