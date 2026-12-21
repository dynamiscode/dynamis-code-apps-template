package assistant

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

// TestPostgresApprovalLifecycle exercises the durable approval tables,
// conditional transactions and idempotent dispatch on PostgreSQL. It skips
// unless POSTGRES_TEST_URL is set.
func TestPostgresApprovalLifecycle(t *testing.T) {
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
	var ownerID identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, $2) RETURNING id`,
		"assistant-approval-"+suffix+"@example.com", now).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`,
		"Approval Postgres", now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`,
		workspaceID, ownerID, now); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, ownerID, workspaceID, identity.WorkspaceRead)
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
	if err := settings.SaveProviderPrivacy(ctx, owner, workspaceID, workspaceai.ProviderPrivacyInput{
		Provider: workspaceai.ProviderOpenAI, Model: "gpt-approved", ConnectionID: 0,
		Account: "test-account", EvidenceReference: "https://example.com/provider-evidence",
		RetainedContentExcluded: true, TrainingProhibited: true,
	}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, ownerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	dispatcher := &recordingDispatcher{}
	service := NewService(db, config.Postgres, auth, settings, WithDispatcher(dispatcher))
	state := "1"
	var executes int32
	service.RegisterTools(testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes))
	view, err := service.SendMessage(ctx, owner, session.Session, workspaceID, 0, SendInput{Content: "Update the record", ClientRequestID: "pg-approval-" + suffix}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := dispatcher.last()
	if req.ConversationID == 0 || req.RunID == 0 {
		t.Fatalf("dispatch request = %+v", req)
	}
	begin, err := service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", "records_update_v1",
		json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin = %+v, %v", begin, err)
	}
	conversationKey, _ := ParseConversationID(view.Conversation.ID)
	loaded, err := service.GetConversation(ctx, owner, workspaceID, conversationKey)
	if err != nil || len(loaded.Approvals) != 1 {
		t.Fatalf("loaded approvals = %+v, %v", loaded.Approvals, err)
	}
	key, err := ParseApprovalID(loaded.Approvals[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := service.DecideApproval(ctx, owner, session.Session, workspaceID, conversationKey, key, ApprovalDecisionApprove, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 || approved.Approvals[0].Status != ApprovalStatusCompleted {
		t.Fatalf("approved = %+v executes=%d", approved.Approvals, executes)
	}
	if _, err := service.DecideApproval(ctx, owner, session.Session, workspaceID, conversationKey, key, ApprovalDecisionApprove, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&executes) != 1 {
		t.Fatalf("duplicate decision executed again: %d", executes)
	}
}
