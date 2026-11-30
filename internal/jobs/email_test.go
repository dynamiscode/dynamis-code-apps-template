package jobs

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type testEmailSender struct {
	calls                    int
	fail                     bool
	recipient, subject, body string
}

func (s *testEmailSender) Send(_ context.Context, recipient, subject, body string) error {
	s.calls++
	s.recipient, s.subject, s.body = recipient, subject, body
	if s.fail {
		return errors.New("private provider detail")
	}
	return nil
}

func TestEmailJobDeliveryAndRetries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failures int
		want     string
	}{{"success", 0, "succeeded"}, {"retry", 1, "succeeded"}, {"exhaustion", MaxAttempts, "failed"}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "jobs.db"), MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := database.Migrate(ctx, db, config.SQLite); err != nil {
				t.Fatal(err)
			}
			workspace := insertJobsWorkspace(t, db)
			queue := NewQueue(db, config.SQLite, nil)
			sender := &testEmailSender{}
			if err := queue.Register(EmailJobKind, EmailHandler(queue, sender, nil)); err != nil {
				t.Fatal(err)
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := EnqueueEmailTx(ctx, queue, tx, workspace, 1, Email{Recipient: "staff@example.com", Subject: "Alert", Body: "New request"}, time.Now()); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if sender.calls != 0 {
				t.Fatal("email sent before processing")
			}
			for attempt := 1; attempt <= tc.failures+1 && attempt <= MaxAttempts; attempt++ {
				sender.fail = attempt <= tc.failures
				if _, err := db.Exec("UPDATE background_jobs SET available_at = ?", stamp(time.Now().Add(-time.Second))); err != nil {
					t.Fatal(err)
				}
				if count, err := queue.Process(ctx, 1); err != nil || count != 1 {
					t.Fatalf("Process = %d, %v", count, err)
				}
				var status string
				var attempts int
				if err := db.QueryRow("SELECT status, attempt_count FROM background_jobs").Scan(&status, &attempts); err != nil {
					t.Fatal(err)
				}
				want := "pending"
				if attempt == tc.failures+1 || attempt == MaxAttempts {
					want = tc.want
				}
				if status != want || attempts != attempt {
					t.Fatalf("state = %s, %d; want %s, %d", status, attempts, want, attempt)
				}
			}
			if sender.recipient != "staff@example.com" || sender.subject != "Alert" || sender.body != "New request" {
				t.Fatal("message changed during delivery")
			}
		})
	}
}

type emailTestSender struct {
	err          error
	calls        int
	wrongMessage bool
}

func TestQueuedEmailRetriesAndExhausts(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "email.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	workspaceID := insertJobsWorkspace(t, db)
	queue := NewQueue(db, config.SQLite, nil)
	sender := &emailTestSender{err: errors.New("private error")}
	if err := queue.Register(EmailJobKind, EmailHandler(queue, sender, nil)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	message := Email{Recipient: "staff@example.com", Subject: "New request", Body: "Open record"}
	if err := EnqueueEmailTx(ctx, queue, tx, workspaceID, 1, message, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if sender.calls != 0 {
		t.Fatal("email sent inline")
	}
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		if _, err := db.Exec("UPDATE background_jobs SET available_at = ?", stamp(time.Now().Add(-time.Second))); err != nil {
			t.Fatal(err)
		}
		if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
			t.Fatalf("attempt %d: processed %d, error %v", attempt, n, err)
		}
		var status, category string
		if err := db.QueryRow("SELECT status, last_error FROM background_jobs").Scan(&status, &category); err != nil {
			t.Fatal(err)
		}
		want := "pending"
		if attempt == MaxAttempts {
			want = "failed"
		}
		if status != want || category != "email-delivery" {
			t.Fatalf("attempt %d: status %q, category %q", attempt, status, category)
		}
	}
	if sender.calls != MaxAttempts {
		t.Fatalf("calls = %d", sender.calls)
	}
	if sender.wrongMessage {
		t.Fatal("an attempt sent the wrong message")
	}
}

func (s *emailTestSender) Send(_ context.Context, recipient, subject, body string) error {
	s.calls++
	if recipient != "staff@example.com" || subject != "New request" || body != "Open record" {
		s.wrongMessage = true
	}
	return s.err
}

func TestEmailJobOutcomes(t *testing.T) {
	sender := &emailTestSender{}
	handler := EmailHandler(nil, sender, nil)
	job := Job{Payload: `{"recipient":"staff@example.com","subject":"New request","body":"Open record"}`}
	if err := handler(context.Background(), job); err != nil || sender.calls != 1 {
		t.Fatalf("delivery = %v, calls = %d; want successful send", err, sender.calls)
	}
	sender.err = errors.New("private provider error")
	err := handler(context.Background(), job)
	now := time.Now()
	if got := EvaluateJobOutcome(1, MaxAttempts, err, now); got.Status != JobPending || got.FailureCategory != "email-delivery" {
		t.Fatalf("retry = %+v", got)
	}
	if got := EvaluateJobOutcome(MaxAttempts, MaxAttempts, err, now); got.Status != JobFailed || !got.Exhausted {
		t.Fatalf("exhaustion = %+v", got)
	}
	if sender.wrongMessage {
		t.Fatal("an attempt sent the wrong message")
	}
}

func TestEmailJobSendsEachRecipientEvenWhenOneFails(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "batch.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	workspace := insertJobsWorkspace(t, db)
	queue := NewQueue(db, config.SQLite, nil)
	sender := &batchSender{}
	if err := queue.Register(EmailJobKind, EmailHandler(queue, sender, nil)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnqueueEmailTx(ctx, queue, tx, workspace, 1, Email{Recipients: []string{"first@example.com", "second@example.com"}, Subject: "New request", Body: "Open record"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
		t.Fatalf("first attempt: %d %v", n, err)
	}
	if _, err := db.Exec("UPDATE background_jobs SET available_at = ?", stamp(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
		t.Fatalf("retry: %d %v", n, err)
	}
	if len(sender.recipients) != 3 || sender.recipients[0] != "first@example.com" || sender.recipients[1] != "second@example.com" || sender.recipients[2] != "first@example.com" {
		t.Fatalf("recipients = %v", sender.recipients)
	}
}

type batchSender struct{ recipients []string }

func (s *batchSender) Send(_ context.Context, recipient, _, _ string) error {
	s.recipients = append(s.recipients, recipient)
	if recipient == "first@example.com" {
		return errors.New("delivery failed")
	}
	return nil
}

func TestIntakeEmailRechecksCapabilityAndAuthority(t *testing.T) {
	for _, tc := range []struct {
		name, before, change string
		wantCalls            int
	}{
		{"active", "", "", 1},
		{"disabled link", "", `UPDATE public_intake_links SET token_hash = NULL`, 0},
		{"rotated link", "", `UPDATE public_intake_links SET token_hash = 'rotated'`, 0},
		{"revoked token", "", `UPDATE api_tokens SET revoked_at = '2020-01-01T00:00:00Z'`, 0},
		{"expired token", "", `UPDATE api_tokens SET expires_at = '2020-01-01T00:00:00Z'`, 0},
		{"lost scope", "", `UPDATE api_tokens SET scopes = ''`, 0},
		{"widened scope", `UPDATE api_tokens SET scopes = ''`, `UPDATE api_tokens SET scopes = 'clients:read'`, 0},
		{"lost member", "", `DELETE FROM workspace_members`, 0},
		{"replaced designation", "", `DELETE FROM workspace_intake_email_authority`, 0},
		{"archived client", "", `UPDATE clients SET archived_at = '2020-01-01T00:00:00Z'`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "intake.db"), MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := database.Migrate(ctx, db, config.SQLite); err != nil {
				t.Fatal(err)
			}
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:read")
			if err != nil {
				t.Fatal(err)
			}
			token, err := auth.CreateAPIToken(ctx, actor, "intake delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			hash := strings.Repeat("ab", 32)
			if _, err := db.Exec(`INSERT INTO public_intake_links (workspace_id, token_hash, consent_text) VALUES (?, ?, 'consent')`, owner.WorkspaceID, hash); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_intake_email_authority (workspace_id, user_id, token_id) VALUES (?, ?, ?)`, owner.WorkspaceID, owner.UserID, token.ID); err != nil {
				t.Fatal(err)
			}
			now := stamp(time.Now())
			var client int64
			if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Client', 1, ?, ?) RETURNING id`, owner.WorkspaceID, now, now).Scan(&client); err != nil {
				t.Fatal(err)
			}
			queue := NewQueue(db, config.SQLite, nil)
			sender := &testEmailSender{}
			if err := queue.Register(EmailJobKind, EmailHandler(queue, sender, auth)); err != nil {
				t.Fatal(err)
			}
			if tc.before != "" {
				if _, err := db.Exec(tc.before); err != nil {
					t.Fatal(err)
				}
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := EnqueueIntakeEmailTx(ctx, queue, tx, owner.WorkspaceID, client, hash, Email{Recipient: "owner@example.com", Subject: "New intake", Body: "Open record"}, time.Now()); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if tc.change != "" {
				if _, err := db.Exec(tc.change); err != nil {
					t.Fatal(err)
				}
			}
			if count, err := queue.Process(ctx, 1); err != nil || count != 1 {
				t.Fatalf("Process = %d, %v", count, err)
			}
			if sender.calls != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", sender.calls, tc.wantCalls)
			}
			var auditUser int64
			var auditMethod, outcome, metadata string
			var target sql.NullInt64
			if err := db.QueryRow(`SELECT actor_user_id, auth_method, outcome, metadata, target_key FROM audit_events WHERE event_type = 'intake.email.delivery'`).Scan(&auditUser, &auditMethod, &outcome, &metadata, &target); err != nil {
				t.Fatal(err)
			}
			wantOutcome := "denied"
			if tc.wantCalls != 0 {
				wantOutcome = "success"
			}
			if auditUser != int64(owner.UserID) || auditMethod != "api_token" || outcome != wantOutcome || metadata != `{"tokenId":`+strconv.FormatInt(int64(token.ID), 10)+`}` {
				t.Fatalf("audit = %d %q %q %q", auditUser, auditMethod, outcome, metadata)
			}
			if (tc.wantCalls == 0 && target.Valid) || (tc.wantCalls != 0 && (!target.Valid || target.Int64 != client)) {
				t.Fatalf("audit target = %+v", target)
			}
			if tc.name == "lost scope" {
				for range MaxAttempts - 1 {
					if _, err := db.Exec(`UPDATE background_jobs SET available_at = ?`, stamp(time.Now().Add(-time.Second))); err != nil {
						t.Fatal(err)
					}
					if count, err := queue.Process(ctx, 1); err != nil || count != 1 {
						t.Fatalf("denied retry = %d, %v", count, err)
					}
				}
				var status string
				var attempts int
				if err := db.QueryRow(`SELECT status, attempt_count FROM background_jobs`).Scan(&status, &attempts); err != nil {
					t.Fatal(err)
				}
				if status != "failed" || attempts != MaxAttempts || sender.calls != 0 {
					t.Fatalf("denied state = %q, %d, sends %d", status, attempts, sender.calls)
				}
				if _, err := db.Exec(`INSERT INTO background_jobs (workspace_id, kind, deduplication_key, payload, status, attempt_count, available_at, created_at, last_error) SELECT workspace_id, kind, deduplication_key + 1000, '{}', 'failed', attempt_count, available_at, created_at, last_error FROM background_jobs`); err != nil {
					t.Fatal(err)
				}
				ids, err := ListFailedIntakeEmails(ctx, queue, auth, actor, owner.WorkspaceID)
				if err != nil || len(ids) != 1 {
					t.Fatalf("failed intake emails = %v, %v", ids, err)
				}
				if _, err := ListFailedIntakeEmails(ctx, queue, auth, identity.Principal{}, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
					t.Fatalf("unauthorized list = %v", err)
				}
				if err := RetryIntakeEmail(ctx, queue, auth, actor, owner.WorkspaceID, ids[0]); !errors.Is(err, identity.ErrForbidden) {
					t.Fatalf("retry without scope = %v", err)
				}
				if err := RetryIntakeEmail(ctx, queue, auth, identity.Principal{}, owner.WorkspaceID, ids[0]); !errors.Is(err, identity.ErrForbidden) {
					t.Fatalf("unauthorized retry = %v", err)
				}
				if err := RetryIntakeEmail(ctx, queue, auth, actor, owner.WorkspaceID+1, ids[0]); !errors.Is(err, identity.ErrForbidden) {
					t.Fatalf("cross-workspace retry = %v", err)
				}
				if _, err := db.Exec(`UPDATE api_tokens SET scopes = 'clients:read'`); err != nil {
					t.Fatal(err)
				}
				if err := RetryIntakeEmail(ctx, queue, auth, actor, owner.WorkspaceID, ids[0]); err != nil {
					t.Fatal(err)
				}
				if count, err := queue.Process(ctx, 1); err != nil || count != 1 || sender.calls != 1 {
					t.Fatalf("reauthorized = %d, %v, sends %d", count, err, sender.calls)
				}
			}
		})
	}
}
