package assistant

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

// TestPostgresProviderPrivacyGateAndInvalidation exercises owner review expiry,
// dispatch gating and serialized invalidation on PostgreSQL. It skips unless
// POSTGRES_TEST_URL is set.
func TestPostgresProviderPrivacyGateAndInvalidation(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.Postgres, URL: databaseURL, MaxOpenConns: 8, MaxIdleConns: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, $2) RETURNING id`,
		"assistant-privacy-"+suffix+"@example.com", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`,
		"Privacy Postgres", now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`,
		workspaceID, userID, now); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, userID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	secrets := secretbox.New(map[int][]byte{config.GeneralKeyVersion: testKey}, config.GeneralKeyVersion)
	settings := workspaceai.NewService(db, config.Postgres, auth, secrets, true)
	saved, err := settings.Save(ctx, owner, workspaceID, workspaceai.SaveInput{
		Provider: workspaceai.ProviderOpenAI, Model: "gpt-approved",
		Models: []workspaceai.ModelInput{{
			Model: "gpt-approved", MaxInputTokens: 1_000_000,
			InputPriceMicrosPerMillion: 1000, OutputPriceMicrosPerMillion: 1000,
		}},
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: "sk-provider-secret-key",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Enable(ctx, owner, workspaceID, saved.Revision, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	review := workspaceai.ProviderPrivacyInput{
		Provider: workspaceai.ProviderOpenAI, Model: "gpt-approved", ConnectionID: 0,
		Account: "postgres-account", EvidenceReference: "https://example.com/provider-evidence",
		RetainedContentExcluded: true, TrainingProhibited: true,
	}
	if err := settings.SaveProviderPrivacy(ctx, owner, workspaceID, review); err != nil {
		t.Fatal(err)
	}
	if status, err := settings.ProviderPrivacyStatus(ctx, workspaceID, workspaceai.ProviderOpenAI, "gpt-approved"); err != nil || status != workspaceai.ProviderPrivacyOwnerReviewed {
		t.Fatalf("initial privacy status = %q, %v", status, err)
	}
	// Expiry is strict: a review is expired at the 30-day instant.
	expired := time.Now().UTC().Add(-workspaceai.ProviderPrivacyReviewWindow - time.Second).Format(time.RFC3339Nano)
	if _, err := db.ExecContext(ctx, `UPDATE ai_provider_privacy_reviews SET reviewed_at = $1 WHERE workspace_id = $2 AND provider = $3 AND model = $4`,
		expired, workspaceID, workspaceai.ProviderOpenAI, "gpt-approved"); err != nil {
		t.Fatal(err)
	}
	if status, err := settings.ProviderPrivacyStatus(ctx, workspaceID, workspaceai.ProviderOpenAI, "gpt-approved"); err != nil || status != workspaceai.ProviderPrivacyExpired {
		t.Fatalf("expired privacy status = %q, %v", status, err)
	}
	if err := settings.SaveProviderPrivacy(ctx, owner, workspaceID, review); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	dispatcher := &recordingDispatcher{}
	service := NewService(db, config.Postgres, auth, settings, WithDispatcher(dispatcher))
	settings.SetPolicyEffects(service)
	view, err := service.SendMessage(ctx, owner, session.Session, workspaceID, 0, SendInput{
		Content: "Postgres privacy", ClientRequestID: "pg-privacy-" + suffix,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := dispatcher.last()
	if _, err := service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err != nil {
		t.Fatalf("initial dispatch gate: %v", err)
	}
	runKey, _ := ParseRunID(view.Run.ID)
	// Hold the dispatch gate transaction open while invalidation arrives. The
	// provider-config update and review invalidation must serialize on the review
	// row: after invalidation commits, the run is stopped and no further dispatch
	// is authorized.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.AuthorizeProviderDispatchTx(ctx, tx, workspaceID, workspaceai.ProviderOpenAI, "gpt-approved", "", time.Now().UTC()); err != nil {
		tx.Rollback()
		t.Fatalf("held dispatch gate: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- settings.SetWorkspaceModelEnabled(ctx, owner, workspaceID, workspaceai.ProviderOpenAI, "gpt-approved", false)
	}()
	time.Sleep(150 * time.Millisecond)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serialized invalidation: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("invalidation did not finish after dispatch gate commit")
	}
	var status, errorCode, outcomeState, budgetState string
	if err := db.QueryRowContext(ctx,
		`SELECT status, error_code, outcome_state, budget_state FROM ai_runs WHERE id = $1 AND workspace_id = $2`,
		runKey, workspaceID).Scan(&status, &errorCode, &outcomeState, &budgetState); err != nil {
		t.Fatal(err)
	}
	if status != RunStatusStopped || errorCode != PolicyReasonPrivacyReview || outcomeState != OutcomeUnknown || budgetState != BudgetHeld {
		t.Fatalf("revoked run = status %q code %q outcome %q budget %q", status, errorCode, outcomeState, budgetState)
	}
	if _, err := service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential)); err == nil {
		t.Fatal("post-invalidation dispatch gate succeeded")
	}
}
