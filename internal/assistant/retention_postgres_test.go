package assistant

import (
	"context"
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

// TestPostgresRetentionTombstoneAndRestoreReplay exercises the durable
// tombstone and restore replay seam on PostgreSQL. It skips unless
// POSTGRES_TEST_URL is set.
func TestPostgresRetentionTombstoneAndRestoreReplay(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.Postgres, URL: databaseURL, MaxOpenConns: 4, MaxIdleConns: 2,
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
		"assistant-retention-"+suffix+"@example.com", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`,
		"Retention Postgres", now).Scan(&workspaceID); err != nil {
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
	settings := workspaceai.NewService(db, config.Postgres, auth,
		secretbox.New(map[int][]byte{config.GeneralKeyVersion: testKey}, config.GeneralKeyVersion), true)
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
	if err := settings.SaveProviderPrivacy(ctx, owner, workspaceID, workspaceai.ProviderPrivacyInput{
		Provider: workspaceai.ProviderOpenAI, Model: "gpt-approved", ConnectionID: 0,
		Account: "test-account", EvidenceReference: "https://example.com/provider-evidence",
		RetainedContentExcluded: true, TrainingProhibited: true,
	}); err != nil {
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
		Content: "Postgres retention", ClientRequestID: "pg-retention-" + suffix,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	req := dispatcher.last()
	if err := service.WorkerSettleModelRequest(ctx, delegationRequest(req, OperationBudgetSettle),
		ModelRequestKey(runKey, 1), workspaceai.BudgetSettlement{
			Outcome: workspaceai.BudgetOutcomeFailedNoCharge, Reason: "postgres test settlement",
		}); err != nil {
		t.Fatal(err)
	}
	if err := service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}
	deleted, err := service.DeleteConversation(ctx, owner, workspaceID, convKey, identity.AuditContext{})
	if err != nil || deleted.DeletionState != DeletionStateDeleted {
		t.Fatalf("delete = %+v, %v", deleted, err)
	}
	export, err := service.ExportTombstones(ctx)
	if err != nil || len(export.Tombstones) == 0 {
		t.Fatalf("export = %+v, %v", export, err)
	}
	var record Tombstone
	for _, item := range export.Tombstones {
		if item.WorkspaceID == workspaceID && item.ConversationID == convKey {
			record = item
			break
		}
	}
	if record.DeletionID == "" || record.State != TombstoneStateDeleted {
		t.Fatalf("matching tombstone = %+v", record)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ai_conversations SET deletion_state = 'active', title = 'Revived backup' WHERE id = $1 AND workspace_id = $2`,
		convKey, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ai_conversation_tombstones SET state = 'pending', completed_at = NULL WHERE workspace_id = $1 AND conversation_id = $2`,
		workspaceID, convKey); err != nil {
		t.Fatal(err)
	}
	gated := NewService(db, config.Postgres, auth, settings,
		WithDispatcher(dispatcher), WithRestoreReplay(true, "pg-restore-token"))
	settings.SetPolicyEffects(gated)
	if state, err := gated.RecoveryState(ctx); err != nil || !state.Unresolved {
		t.Fatalf("initial recovery = %+v, %v", state, err)
	}
	if _, err := gated.ListConversations(ctx, owner, workspaceID, ListConversationsInput{}); err == nil {
		t.Fatal("gated list succeeded before replay")
	}
	replayed, err := gated.ReplayTombstones(ctx, "pg-restore-token", []Tombstone{record})
	if err != nil || replayed.Deleted != 1 || !replayed.ReplayProven {
		t.Fatalf("replay = %+v, %v", replayed, err)
	}
	var state string
	if err := db.QueryRowContext(ctx, `SELECT deletion_state FROM ai_conversations WHERE id = $1 AND workspace_id = $2`, convKey, workspaceID).Scan(&state); err != nil || state != DeletionStateDeleted {
		t.Fatalf("conversation state after replay = %q, %v", state, err)
	}
	if _, err := gated.GetConversation(ctx, owner, workspaceID, convKey); err == nil {
		t.Fatal("replayed conversation was readable")
	}
	if recovered, err := gated.RecoveryState(ctx); err != nil || recovered.Unresolved || !recovered.ReplayProven {
		t.Fatalf("recovery after replay = %+v, %v", recovered, err)
	}
}
