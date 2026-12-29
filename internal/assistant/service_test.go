package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

var testKey = []byte("01234567890123456789012345678901")

type recordingDispatcher struct {
	mu        sync.Mutex
	requests  []DispatchRequest
	cancels   []int64
	err       error
	cancelErr error
	on        func(context.Context, DispatchRequest) error
}

func (d *recordingDispatcher) Dispatch(ctx context.Context, request DispatchRequest) error {
	d.mu.Lock()
	d.requests = append(d.requests, request)
	on := d.on
	err := d.err
	d.mu.Unlock()
	if on != nil {
		return on(ctx, request)
	}
	return err
}

func (d *recordingDispatcher) Cancel(_ context.Context, _ identity.WorkspaceID, runID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cancels = append(d.cancels, runID)
	return d.cancelErr
}

func (d *recordingDispatcher) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.requests)
}

func (d *recordingDispatcher) last() DispatchRequest {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.requests[len(d.requests)-1]
}

type fixture struct {
	service    *Service
	settings   *workspaceai.Service
	db         *sql.DB
	auth       *identity.Service
	dispatcher *recordingDispatcher
	owner      identity.Principal
	boot       identity.BootstrapResult
	session    identity.Session
	now        time.Time
	secrets    secretbox.Keyring
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureWithOptions(t)
}

func newFixtureWithOptions(t *testing.T, extra ...Option) *fixture {
	t.Helper()
	return newFixtureOnDB(t, testdb.SQLite(t), config.SQLite, extra...)
}

func newFixtureOnDB(t *testing.T, db *sql.DB, driver config.DatabaseDriver, extra ...Option) *fixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	secrets := secretbox.New(map[int][]byte{config.GeneralKeyVersion: testKey}, config.GeneralKeyVersion)
	settings := workspaceai.NewService(db, driver, auth, secrets, true)
	saved, err := settings.Save(ctx, owner, boot.WorkspaceID, workspaceai.SaveInput{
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
	saved, err = settings.Enable(ctx, owner, boot.WorkspaceID, saved.Revision, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != workspaceai.StatusEnabled {
		t.Fatalf("settings status = %s", saved.Status)
	}
	session, err := auth.CreateSession(ctx, boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	dispatcher := &recordingDispatcher{}
	now := time.Now().UTC()
	f := &fixture{
		settings: settings, db: db, auth: auth, dispatcher: dispatcher,
		owner: owner, boot: boot, session: session.Session, now: now, secrets: secrets,
	}
	options := []Option{WithDispatcher(dispatcher), WithClock(func() time.Time { return f.now })}
	options = append(options, extra...)
	f.service = NewService(db, driver, auth, settings, options...)
	settings.SetPolicyEffects(f.service)
	seedProviderPrivacy(t, f)
	return f
}

// seedProviderPrivacy records a test-only owner review covering every enabled
// workspace model so behavior tests unrelated to privacy can exercise sends.
func seedProviderPrivacy(t *testing.T, f *fixture) {
	t.Helper()
	ctx := context.Background()
	current, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatalf("read settings for privacy seed: %v", err)
	}
	var connectionID int64
	for _, option := range current.Models {
		provider := option.Provider
		if provider == "" {
			provider = current.Provider
		}
		if err := f.settings.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, workspaceai.ProviderPrivacyInput{
			Provider: provider, Model: option.Model, ConnectionID: connectionID,
			Account: "test-account", EvidenceReference: "https://example.com/provider-evidence",
			RetainedContentExcluded: true, TrainingProhibited: true,
		}); err != nil {
			t.Fatalf("seed privacy review %s/%s: %v", provider, option.Model, err)
		}
	}
}

func assignReaderRole(t *testing.T, f *fixture, userID int64) {
	t.Helper()
	ctx := context.Background()
	var memberID int64
	if err := f.service.queryRow(ctx, f.db, `SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, userID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.exec(ctx, f.db, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'workspace-reader', 1, 'Workspace reader', '[]', ?)`,
		f.boot.WorkspaceID, `[{"Permission":"workspace:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.exec(ctx, f.db, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'workspace-reader')`, f.boot.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
}

func delegationRequest(req DispatchRequest, operation string) DelegationRequest {
	return DelegationRequest{
		Secret: req.DelegationSecret, WorkspaceID: req.WorkspaceID,
		ConversationID: req.ConversationID, RunID: req.RunID, Operation: operation,
	}
}

func TestSendCreatesDurableRunAndWorkerCompletesPersistedResponse(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	var workerContext WorkerRunContext
	var providerKey string
	f.dispatcher.on = func(ctx context.Context, req DispatchRequest) error {
		runCtx, err := f.service.WorkerRunContext(ctx, delegationRequest(req, OperationRunContext))
		if err != nil {
			return err
		}
		workerContext = runCtx
		config, err := f.service.WorkerProviderConfig(ctx, delegationRequest(req, OperationProviderCredential))
		if err != nil {
			return err
		}
		providerKey = config.APIKey
		if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "Hello "); err != nil {
			return err
		}
		if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "world"); err != nil {
			return err
		}
		return f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "")
	}
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Please help", ClientRequestID: "req-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Run == nil || view.Run.Status != RunStatusCompleted || view.Conversation.ActiveRunID != "" {
		t.Fatalf("run = %+v conversation = %+v", view.Run, view.Conversation)
	}
	if len(view.Messages) != 2 || view.Messages[0].Role != "user" || view.Messages[0].Content != "Please help" || view.Messages[1].Content != "Hello world" || view.Messages[1].Status != "complete" {
		t.Fatalf("messages = %+v", view.Messages)
	}
	if providerKey != "sk-provider-secret-key" {
		t.Fatalf("worker provider key = %q", providerKey)
	}
	if len(workerContext.Messages) != 2 || workerContext.Model != "gpt-approved" || workerContext.Mode != ModeRequireApproval {
		t.Fatalf("worker context = %+v", workerContext)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "sk-provider-secret-key") || strings.Contains(string(encoded), f.dispatcher.last().DelegationSecret) {
		t.Fatalf("browser view leaked secret: %s", encoded)
	}
	contextView, err := f.service.Context(ctx, f.owner, f.session, f.boot.WorkspaceID)
	if err != nil || !contextView.CanUse || contextView.Model != "gpt-approved" || contextView.Mode != ModeRequireApproval {
		t.Fatalf("context = %+v, %v", contextView, err)
	}
}

func TestDuplicateStartReturnsSameRunAndReconnectDoesNotReplay(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "First", ClientRequestID: "same-request"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if f.dispatcher.count() != 1 {
		t.Fatalf("dispatch calls = %d", f.dispatcher.count())
	}
	duplicate, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "First", ClientRequestID: "same-request"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if duplicate.Conversation.ID != view.Conversation.ID || duplicate.Run.ID != view.Run.ID {
		t.Fatalf("duplicate = %+v, original = %+v", duplicate.Conversation, view.Conversation)
	}
	if f.dispatcher.count() != 1 {
		t.Fatalf("duplicate start dispatched again: %d", f.dispatcher.count())
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	reconnected, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
	if err != nil {
		t.Fatal(err)
	}
	if reconnected.Run.ID != view.Run.ID || len(reconnected.Messages) != 2 || f.dispatcher.count() != 1 {
		t.Fatalf("reconnect = %+v", reconnected)
	}
	events, err := f.service.EventsAfter(ctx, f.owner, f.boot.WorkspaceID, convKey, 0)
	if err != nil || len(events) == 0 || events[0].Type != "run.status" {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(f.dispatcher.last(), OperationRunComplete), "Done"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, SendInput{Content: "Second", ClientRequestID: "another"}, identity.AuditContext{}); err != nil {
		t.Fatalf("second send after completed = %v", err)
	}
	if f.dispatcher.count() != 2 {
		t.Fatalf("dispatch calls after new send = %d", f.dispatcher.count())
	}
}

func TestStopPreventsNewWorkButDoesNotUndoRecordedOperations(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Do work", ClientRequestID: "stop-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	if _, err := f.db.Exec(`CREATE TABLE test_local_effect (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	// A recorded local mutation through the delegation remains committed.
	result, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-1", Operation: "note.create", Arguments: json.RawMessage(`{"text":"hello"}`),
	}, func(ctx context.Context, tx *sql.Tx, _ identity.Principal) (AppliedOperation, error) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO test_local_effect DEFAULT VALUES`); err != nil {
			return AppliedOperation{}, err
		}
		return AppliedOperation{Outcome: "created"}, nil
	})
	if err != nil || result.Outcome != "created" || result.Replayed {
		t.Fatalf("operation = %+v, %v", result, err)
	}
	stopped, err := f.service.StopRun(ctx, f.owner, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Run.Status != RunStatusStopped || !stopped.StopDoesNotUndo || stopped.Run.ErrorCode != "stopped_by_user" {
		t.Fatalf("stopped = %+v", stopped.Run)
	}
	if len(f.dispatcher.cancels) == 0 {
		t.Fatal("stop did not request dispatch cancellation")
	}
	if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "more"); !errors.Is(err, ErrDelegationInvalid) && !errors.Is(err, ErrRunNotActive) {
		t.Fatalf("append after stop err = %v", err)
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM test_local_effect`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("committed action was undone or duplicated: %d, %v", count, err)
	}
	again, err := f.service.StopRun(ctx, f.owner, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{})
	if err != nil || again.Run.Status != RunStatusStopped {
		t.Fatalf("idempotent stop = %+v, %v", again.Run, err)
	}
}

func TestOperationIdempotencyConflictUnknownAndAuditFailureRollback(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Ops", ClientRequestID: "ops-1"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	if _, err := f.db.Exec(`CREATE TABLE test_op_effects (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	calls := 0
	apply := func(ctx context.Context, tx *sql.Tx, _ identity.Principal) (AppliedOperation, error) {
		calls++
		if _, err := tx.ExecContext(ctx, `INSERT INTO test_op_effects DEFAULT VALUES`); err != nil {
			return AppliedOperation{}, err
		}
		return AppliedOperation{Outcome: "ok"}, nil
	}
	input := OperationInput{OperationID: "op-same", Operation: "thing.create", Arguments: json.RawMessage(`{"a":1,"b":2}`)}
	first, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), input, apply)
	if err != nil || first.Replayed || calls != 1 {
		t.Fatalf("first = %+v err=%v calls=%d", first, err, calls)
	}
	second, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), input, apply)
	if err != nil || !second.Replayed || second.Outcome != "ok" || calls != 1 {
		t.Fatalf("duplicate = %+v err=%v calls=%d", second, err, calls)
	}
	changed := input
	changed.Arguments = json.RawMessage(`{"a":1,"b":3}`)
	if _, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), changed, apply); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("changed args err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("changed args applied mutation: calls=%d", calls)
	}

	unknownResult, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-unknown", Operation: "external.send", Arguments: json.RawMessage(`{}`),
	}, func(context.Context, *sql.Tx, identity.Principal) (AppliedOperation, error) {
		calls++
		return AppliedOperation{Outcome: "unconfirmed", State: OperationStateUnknown}, nil
	})
	if err != nil || unknownResult.State != OperationStateUnknown || calls != 2 {
		t.Fatalf("unknown = %+v err=%v calls=%d", unknownResult, err, calls)
	}
	replayedUnknown, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-unknown", Operation: "external.send", Arguments: json.RawMessage(`{}`),
	}, func(context.Context, *sql.Tx, identity.Principal) (AppliedOperation, error) {
		calls++
		return AppliedOperation{Outcome: "should not happen"}, nil
	})
	if err != nil || replayedUnknown.State != OperationStateUnknown || !replayedUnknown.Replayed || calls != 2 {
		t.Fatalf("unknown replay = %+v err=%v calls=%d", replayedUnknown, err, calls)
	}
	if _, err := f.db.Exec(`UPDATE ai_runs SET reserved_budget_cents = 25 WHERE id = ?`, req.RunID); err != nil {
		t.Fatal(err)
	}

	// Forced audit failure rolls back the local mutation and records no operation.
	if _, err := f.db.Exec(`CREATE TRIGGER fail_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	before := calls
	_, err = f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-audit-fail", Operation: "thing.create", Arguments: json.RawMessage(`{"x":1}`),
	}, apply)
	if err == nil {
		t.Fatal("operation succeeded despite audit failure")
	}
	var effectCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM test_op_effects`).Scan(&effectCount); err != nil || effectCount != 1 {
		t.Fatalf("audit failure did not roll back local mutation: count=%d err=%v", effectCount, err)
	}
	var operationCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_operations WHERE operation_id = 'op-audit-fail'`).Scan(&operationCount); err != nil || operationCount != 0 {
		t.Fatalf("audit failure left operation row: count=%d err=%v", operationCount, err)
	}
	if _, err := f.db.Exec(`DROP TRIGGER fail_audit`); err != nil {
		t.Fatal(err)
	}
	if calls != before+1 {
		t.Fatalf("failed audit callback calls = %d, want %d", calls, before+1)
	}
	retry, err := f.service.PerformOperation(ctx, delegationRequest(req, OperationRunOperation), OperationInput{
		OperationID: "op-audit-fail", Operation: "thing.create", Arguments: json.RawMessage(`{"x":1}`),
	}, apply)
	if err != nil || retry.Replayed || calls != before+2 {
		t.Fatalf("retry after audit restored = %+v err=%v calls=%d", retry, err, calls)
	}
}

func TestDelegationRotationExpirySessionAndExplicitResume(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Long task", ClientRequestID: "auth-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	first := f.dispatcher.last()
	convKey, _ := ParseConversationID(view.Conversation.ID)
	runKey, _ := ParseRunID(view.Run.ID)
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(first, OperationRunContext)); err != nil {
		t.Fatal(err)
	}
	// Same-session renewal rotates the secret; the old secret stops working.
	renewal, err := f.service.RenewDelegation(ctx, delegationRequest(first, OperationRunRenew))
	if err != nil {
		t.Fatal(err)
	}
	if renewal.ExpiresAt.After(f.now.Add(DelegationMaxLifetime + time.Second)) {
		t.Fatalf("renewal exceeds 15 minutes: %v", renewal.ExpiresAt)
	}
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(first, OperationRunContext)); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("old secret after rotation err = %v", err)
	}
	rotated := first
	rotated.DelegationSecret = renewal.DelegationSecret
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(rotated, OperationRunContext)); err != nil {
		t.Fatalf("rotated secret err = %v", err)
	}
	// Expiry pauses safely; expired secret cannot be renewed.
	f.now = f.now.Add(16 * time.Minute)
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(rotated, OperationRunContext)); !errors.Is(err, ErrDelegationExpired) {
		t.Fatalf("expired verification err = %v", err)
	}
	if _, err := f.service.RenewDelegation(ctx, delegationRequest(rotated, OperationRunRenew)); !errors.Is(err, ErrDelegationExpired) {
		t.Fatalf("expired renewal err = %v", err)
	}
	paused, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
	if err != nil {
		t.Fatal(err)
	}
	if paused.Run.Status != RunStatusStopped || paused.Run.ErrorCode != "authority_expired" {
		t.Fatalf("paused run = %+v", paused.Run)
	}
	// A new fresh session for the same user can explicitly resume the same run.
	fresh, err := f.auth.CreateSession(ctx, f.boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := f.service.ResumeRun(ctx, f.owner, fresh.Session, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Run.Status != RunStatusReconnecting && resumed.Run.Status != RunStatusConnecting {
		t.Fatalf("resumed status = %s", resumed.Run.Status)
	}
	if f.dispatcher.count() != 2 || f.dispatcher.last().RunID != first.RunID || f.dispatcher.last().StartIntentID != first.StartIntentID {
		t.Fatalf("resume dispatch = %+v count=%d", f.dispatcher.last(), f.dispatcher.count())
	}
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(f.dispatcher.last(), OperationRunContext)); err != nil {
		t.Fatalf("resumed delegation err = %v", err)
	}
	// Another workspace member cannot resume the author's run.
	var memberID int64
	if err := f.db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "member@example.com", "unused", stamp(f.now)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, f.boot.WorkspaceID, memberID, identity.Member, stamp(f.now)); err != nil {
		t.Fatal(err)
	}
	assignReaderRole(t, f, memberID)
	memberSession, err := f.auth.CreateSession(ctx, identity.UserID(memberID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	memberPrincipal, _ := f.auth.Authorize(ctx, identity.UserID(memberID), f.boot.WorkspaceID, identity.WorkspaceRead)
	if _, err := f.service.ResumeRun(ctx, memberPrincipal, memberSession.Session, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{}); !errors.Is(err, ErrRunNotResumable) && !errors.Is(err, ErrConversationNotFound) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member resume err = %v", err)
	}
}

func TestSessionRevocationMembershipRemovalAndAIDisablementBlockAuthority(t *testing.T) {
	t.Run("session revocation", func(t *testing.T) {
		ctx := context.Background()
		f := newFixture(t)
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Revoke", ClientRequestID: "rv-1"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if _, err := f.auth.RevokeSession(ctx, f.boot.UserID, f.session.ID, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); !errors.Is(err, ErrAuthorityRevoked) {
			t.Fatalf("verify after revoke err = %v", err)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		after, _ := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
		if after.Run.Status != RunStatusStopped || after.Run.ErrorCode != "authority_expired" {
			t.Fatalf("run after revoke = %+v", after.Run)
		}
	})
	t.Run("membership removal", func(t *testing.T) {
		ctx := context.Background()
		f := newFixture(t)
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Remove", ClientRequestID: "rm-1"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		if _, err := f.db.Exec(`DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.boot.WorkspaceID, f.boot.UserID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); !errors.Is(err, ErrDelegationInvalid) && !errors.Is(err, ErrAuthorityRevoked) {
			t.Fatalf("verify after membership removal err = %v", err)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); err == nil {
			t.Fatal("removed member could still read conversation")
		}
		var status string
		if err := f.db.QueryRow(`SELECT status FROM ai_runs WHERE conversation_id = ?`, convKey).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status == RunStatusGenerating || status == RunStatusConnecting {
			t.Fatalf("run remained active after membership removal: %s", status)
		}
	})
	t.Run("AI disablement", func(t *testing.T) {
		ctx := context.Background()
		f := newFixture(t)
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Disable", ClientRequestID: "dis-1"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		req := f.dispatcher.last()
		settings, err := f.settings.Get(ctx, f.owner, f.boot.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.settings.Disable(ctx, f.owner, f.boot.WorkspaceID, settings.Revision, true, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); !errors.Is(err, ErrAIUnavailable) {
			t.Fatalf("verify after disable err = %v", err)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		after, _ := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
		if after.Run.Status != RunStatusStopped || after.Run.ErrorCode != "ai_disabled" {
			t.Fatalf("run after disable = %+v", after.Run)
		}
	})
}

func TestForgedDelegationIdentityAndWorkspaceAreRejected(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Forge", ClientRequestID: "fg-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	forged := req
	forged.DelegationSecret = "not-the-real-delegation-secret"
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(forged, OperationRunContext)); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("forged secret err = %v", err)
	}
	wrongRun := delegationRequest(req, OperationRunContext)
	wrongRun.RunID++
	if _, err := f.service.VerifyDelegation(ctx, wrongRun); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("wrong run err = %v", err)
	}
	wrongConversation := delegationRequest(req, OperationRunContext)
	wrongConversation.ConversationID++
	if _, err := f.service.VerifyDelegation(ctx, wrongConversation); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("wrong conversation err = %v", err)
	}
	// A second workspace cannot be accessed with this delegation.
	var secondWorkspace int64
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Beta", "en", stamp(f.now)).Scan(&secondWorkspace); err != nil {
		t.Fatal(err)
	}
	wrongWorkspace := delegationRequest(req, OperationRunContext)
	wrongWorkspace.WorkspaceID = identity.WorkspaceID(secondWorkspace)
	if _, err := f.service.VerifyDelegation(ctx, wrongWorkspace); !errors.Is(err, ErrDelegationInvalid) {
		t.Fatalf("wrong workspace err = %v", err)
	}
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, "shell.exec")); !errors.Is(err, ErrOperationNotAllowed) {
		t.Fatalf("disallowed operation err = %v", err)
	}
	_ = view
}

func TestDispatchFailureStatesRemainHonestAndUnknownHoldsOutcome(t *testing.T) {
	ctx := context.Background()
	t.Run("unavailable", func(t *testing.T) {
		f := newFixture(t)
		f.dispatcher.err = &DispatchError{Code: "dispatch_unavailable"}
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Fail", ClientRequestID: "df-1"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if view.Run.Status != RunStatusFailed || view.Run.DispatchState != DispatchUnknown || view.Run.ErrorCode != "dispatch_unavailable" {
			t.Fatalf("run = %+v", view.Run)
		}
	})
	t.Run("ambiguous", func(t *testing.T) {
		f := newFixture(t)
		f.dispatcher.err = &DispatchError{Code: "dispatch_unknown", Ambiguous: true}
		view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Ambiguous", ClientRequestID: "df-2"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if view.Run.Status != RunStatusOutcomeUnknown || view.Run.DispatchState != DispatchUnknown || view.Run.OutcomeState != OutcomeUnknown || view.Run.BudgetState != BudgetHeld {
			t.Fatalf("run = %+v", view.Run)
		}
		convKey, _ := ParseConversationID(view.Conversation.ID)
		// Stop cannot erase an unknown outcome.
		runKey, _ := ParseRunID(view.Run.ID)
		stopped, err := f.service.StopRun(ctx, f.owner, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{})
		if err != nil || stopped.Run.Status != RunStatusOutcomeUnknown {
			t.Fatalf("stop over unknown = %+v, %v", stopped.Run, err)
		}
	})
}

func TestResumeDispatchFailureUpdatesRun(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, runKey, req := createRunConversation(t, f, "Pause and resume", "resume-dispatch-failure")
	f.now = f.now.Add(16 * time.Minute)
	if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); !errors.Is(err, ErrDelegationExpired) {
		t.Fatalf("expired delegation: %v", err)
	}
	fresh, err := f.auth.CreateSession(ctx, f.boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	f.dispatcher.err = &DispatchError{Code: "dispatch_unknown", Ambiguous: true}
	view, err := f.service.ResumeRun(ctx, f.owner, fresh.Session, f.boot.WorkspaceID, convKey, runKey, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Run.Status != RunStatusOutcomeUnknown || view.Run.DispatchState != DispatchUnknown || view.Run.BudgetState != BudgetHeld {
		t.Fatalf("resumed run = %+v", view.Run)
	}
}

func TestLateDispatchResultsLeaveNewResumePending(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"ambiguous", &DispatchError{Code: "dispatch_unknown", Ambiguous: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(t)
			started := make(chan DispatchRequest, 1)
			release := make(chan struct{})
			sent := make(chan error, 1)
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			f.dispatcher.on = func(_ context.Context, req DispatchRequest) error {
				started <- req
				<-release
				return tc.err
			}
			go func() {
				_, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{
					Content: "Pause while dispatching", ClientRequestID: "late-dispatch",
				}, identity.AuditContext{})
				sent <- err
			}()
			var first DispatchRequest
			select {
			case first = <-started:
			case err := <-sent:
				t.Fatalf("send did not dispatch: %v", err)
			}
			f.now = f.now.Add(16 * time.Minute)
			if _, err := f.service.VerifyDelegation(ctx, delegationRequest(first, OperationRunContext)); !errors.Is(err, ErrDelegationExpired) {
				t.Fatalf("expired delegation: %v", err)
			}
			fresh, err := f.auth.CreateSession(ctx, f.boot.UserID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			f.dispatcher.on = func(_ context.Context, req DispatchRequest) error {
				close(release)
				if err := <-sent; err != nil {
					t.Fatal(err)
				}
				view, err := f.service.GetConversation(ctx, f.owner, req.WorkspaceID, req.ConversationID)
				if err != nil {
					t.Fatal(err)
				}
				if view.Run.Status != RunStatusReconnecting || view.Run.DispatchState != DispatchPending ||
					view.Messages[len(view.Messages)-1].Status != "generating" {
					t.Fatalf("late result changed pending resume: run=%+v, messages=%+v", view.Run, view.Messages)
				}
				if _, err := f.service.VerifyDelegation(ctx, delegationRequest(req, OperationRunContext)); err != nil {
					t.Fatalf("late result revoked resumed delegation: %v", err)
				}
				return nil
			}
			resumed, err := f.service.ResumeRun(ctx, f.owner, fresh.Session, first.WorkspaceID, first.ConversationID, first.RunID, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			if resumed.Run.DispatchState != DispatchDispatched {
				t.Fatalf("resume dispatch state = %s", resumed.Run.DispatchState)
			}
		})
	}
}

func TestConversationViewPreservesQueryError(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, _, _ := createRunConversation(t, f, "Read conversation", "conversation-query-error")
	if _, err := f.db.Exec(`ALTER TABLE ai_conversations RENAME COLUMN title TO unavailable_title`); err != nil {
		t.Fatal(err)
	}
	_, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
	if err == nil || errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("conversation query error = %v", err)
	}
}

func TestActivationGateClosedAndCrossWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	closed := workspaceai.NewService(f.db, config.SQLite, f.auth, secretbox.New(map[int][]byte{config.GeneralKeyVersion: testKey}, config.GeneralKeyVersion), false)
	closedService := NewService(f.db, config.SQLite, f.auth, closed, WithDispatcher(f.dispatcher), WithClock(func() time.Time { return f.now }))
	view, err := closedService.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Blocked", ClientRequestID: "gate-1"}, identity.AuditContext{})
	if !errors.Is(err, ErrActivationBlocked) {
		t.Fatalf("gate closed err = %v view=%+v", err, view)
	}
	var conversations int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_conversations`).Scan(&conversations); err != nil || conversations != 0 {
		t.Fatalf("closed gate created conversation: %d, %v", conversations, err)
	}
	// Another member in the same workspace cannot read the author's conversation.
	open, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Private", ClientRequestID: "pr-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var otherID int64
	if err := f.db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "other@example.com", "unused", stamp(f.now)).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, f.boot.WorkspaceID, otherID, identity.Member, stamp(f.now)); err != nil {
		t.Fatal(err)
	}
	assignReaderRole(t, f, otherID)
	other, otherErr := f.auth.Authorize(ctx, identity.UserID(otherID), f.boot.WorkspaceID, identity.WorkspaceRead)
	if otherErr != nil {
		t.Fatalf("authorize other member: %v", otherErr)
	}
	convKey, _ := ParseConversationID(open.Conversation.ID)
	if _, err := f.service.GetConversation(ctx, other, f.boot.WorkspaceID, convKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("other member read err = %v", err)
	}
	if list, err := f.service.ListConversations(ctx, other, f.boot.WorkspaceID, ListConversationsInput{}); err != nil || len(list.Conversations) != 0 {
		t.Fatalf("other member list = %+v, %v", list, err)
	}
}
