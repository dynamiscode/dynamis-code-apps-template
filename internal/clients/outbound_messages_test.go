package clients

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func configureOutboundTest(t *testing.T, f fixture, provider *dispatchProvider) *jobs.Queue {
	t.Helper()
	if f.service.driver == config.Postgres {
		// The shared PostgreSQL test database keeps jobs from earlier tests.
		if _, err := f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, `UPDATE background_jobs SET status = 'failed', completed_at = ?, last_error = 'test-isolation' WHERE kind = ? AND status IN ('pending', 'running') AND workspace_id <> ?`), formatTime(time.Now().UTC()), EmailDispatchJobKind, f.workspaceID); err != nil {
			t.Fatal(err)
		}
	}
	queue := jobs.NewQueue(f.db, f.service.driver, nil)
	configureTestDispatch(f, provider, queue)
	if err := queue.Register(EmailDispatchJobKind, f.service.EmailDispatchHandler()); err != nil {
		t.Fatal(err)
	}
	return queue
}

func outboundInput(purpose, requestKey, subject, body string) OutboundMessageInput {
	return OutboundMessageInput{Purpose: purpose, Channel: OutboundMessageChannelEmail, Subject: subject, Body: body, RequestKey: requestKey, Confirmed: true}
}

func waitForQueueWork(t *testing.T, queue *jobs.Queue, ctx context.Context) {
	t.Helper()
	if _, err := queue.Process(ctx, 1); err != nil {
		t.Fatal(err)
	}
}

func TestOutboundMessageComposeSendReplayAndStatusSQLite(t *testing.T) {
	exerciseOutboundSend(t, newFixture(t), config.SQLite)
}

func TestOutboundMessageComposeSendReplayAndStatusPostgres(t *testing.T) {
	exerciseOutboundSend(t, newPostgresFixture(t), config.Postgres)
}

func exerciseOutboundSend(t *testing.T, f fixture, driver config.DatabaseDriver) {
	t.Helper()
	_ = driver
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "message@example.com")

	compose, err := f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	if compose.Client.ID != client.ID.String() || compose.Client.Email != "message@example.com" || compose.Channel != OutboundMessageChannelEmail ||
		!compose.Verified || !compose.CanSend || len(compose.Purposes) != 2 || compose.Purposes[0].Current != nil || !compose.Purposes[0].Eligible || compose.Purposes[1].Eligible || compose.Purposes[1].Reason != "consent-missing" {
		t.Fatalf("compose context = %+v", compose)
	}
	for _, bad := range []OutboundMessageInput{
		outboundInput(EmailDispatchPurposeOperational, "", "Subject", "Body"),
		outboundInput(EmailDispatchPurposeOperational, "bad-1", "", "Body"),
		outboundInput(EmailDispatchPurposeOperational, "bad-2", strings.Repeat("s", 201), "Body"),
		outboundInput(EmailDispatchPurposeOperational, "bad-3", "Subject", strings.Repeat("b", 2001)),
		{Purpose: EmailDispatchPurposeOperational, Channel: OutboundMessageChannelEmail, Subject: "Subject", Body: "Body", RequestKey: "bad-4", Confirmed: false},
		{Purpose: EmailDispatchPurposeOperational, Channel: "sms", Subject: "Subject", Body: "Body", RequestKey: "bad-5", Confirmed: true},
	} {
		if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, bad, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid send %+v = %v", bad, err)
		}
	}
	var rows int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_outbound_messages WHERE workspace_id = ?`), f.workspaceID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("invalid sends created rows = %d, %v", rows, err)
	}
	body := "Hello from the workspace.\nSecond line."
	input := outboundInput(EmailDispatchPurposeOperational, "outbound-1", "A reviewed subject", body)
	message, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, input, identity.AuditContext{RequestID: "outbound-test"})
	if err != nil || !created || message.Status != EmailDispatchStatusQueued || message.Subject != input.Subject || message.Body != body ||
		message.RecipientAddress != "message@example.com" || message.Channel != OutboundMessageChannelEmail || message.DispatchID == "" {
		t.Fatalf("send = %+v, created %v, err %v", message, created, err)
	}
	if provider.count() != 0 {
		t.Fatalf("provider called before worker: %d", provider.count())
	}
	var messages, dispatches, jobRows int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_outbound_messages WHERE workspace_id = ?`), f.workspaceID).Scan(&messages); err != nil || messages != 1 {
		t.Fatalf("message rows = %d, %v", messages, err)
	}
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_email_dispatches WHERE workspace_id = ?`), f.workspaceID).Scan(&dispatches); err != nil || dispatches != 1 {
		t.Fatalf("dispatch rows = %d, %v", dispatches, err)
	}
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM background_jobs WHERE kind = ? AND workspace_id = ?`), EmailDispatchJobKind, f.workspaceID).Scan(&jobRows); err != nil || jobRows != 1 {
		t.Fatalf("job rows = %d, %v", jobRows, err)
	}
	replay, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, input, identity.AuditContext{})
	if err != nil || created || replay.ID != message.ID || replay.DispatchID != message.DispatchID {
		t.Fatalf("replay = %+v, created %v, err %v", replay, created, err)
	}
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM background_jobs WHERE kind = ? AND workspace_id = ?`), EmailDispatchJobKind, f.workspaceID).Scan(&jobRows); err != nil || jobRows != 1 {
		t.Fatalf("replay added jobs = %d, %v", jobRows, err)
	}
	conflict := input
	conflict.Body = "Changed body."
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, conflict, identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageConflict) {
		t.Fatalf("changed replay = %v", err)
	}

	compose, err = f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !compose.Purposes[0].Blocked || compose.Purposes[0].BlockedReason != "message-pending" || len(compose.Blocking) != 1 || compose.Blocking[0].Reason != "message-pending" || compose.Blocking[0].CanReconcile {
		t.Fatalf("blocked compose context = %+v", compose)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "outbound-2", "Second", "Body"), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("pending send block = %v", err)
	} else {
		var blocked *OutboundMessageBlockedError
		if !errors.As(err, &blocked) || blocked.Reason != "message-pending" {
			t.Fatalf("pending block reason = %v", err)
		}
	}

	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("provider calls = %d", provider.count())
	}
	call := provider.callSnapshot()[0]
	if call.recipient != "message@example.com" || call.subject != input.Subject || call.body != body || call.key == "" {
		t.Fatalf("provider call = %+v", call)
	}
	history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusAccepted || history[0].ProviderMessageID == "" || history[0].Body != body {
		t.Fatalf("history after worker = %+v, %v", history, err)
	}
	if err := f.service.RecordEmailDispatchDelivery(ctx, f.workspaceID, history[0].ProviderMessageID, "outbound-evt-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := f.service.RecordEmailDispatchDelivery(ctx, f.workspaceID, history[0].ProviderMessageID, "outbound-evt-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	history, err = f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || history[0].Status != EmailDispatchStatusDelivered {
		t.Fatalf("delivered history = %+v, %v", history, err)
	}
	var events int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_email_dispatch_events WHERE provider_event_id = 'outbound-evt-1'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("provider event dedupe = %d, %v", events, err)
	}
	compose, err = f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || compose.Purposes[0].Blocked || len(compose.Blocking) != 0 {
		t.Fatalf("completed message still blocks compose: %+v, %v", compose, err)
	}
	var audit int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'client.outbound_message_queued'`), f.workspaceID).Scan(&audit); err != nil || audit != 1 {
		t.Fatalf("outbound audit events = %d, %v", audit, err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 1<<20, f.service)
	exported, err := exporter.Export(ctx, f.owner, f.workspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var payload portability.Export
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.OutboundMessages) != 1 || payload.OutboundMessages[0].Subject != input.Subject || payload.OutboundMessages[0].Body != body || payload.OutboundMessages[0].Status != EmailDispatchStatusDelivered {
		t.Fatalf("export outbound messages = %+v", payload.OutboundMessages)
	}
	text := string(exported)
	for _, forbidden := range []string{"outbound-1", "client-message:", "client-email/", "requestKey", "request_key", "idempotencyKey", "idempotency_key"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("export leaked %q", forbidden)
		}
	}
}

func TestOutboundMessageEligibilityWithdrawalAddressSQLite(t *testing.T) {
	exerciseOutboundEligibility(t, newFixture(t))
}

func TestOutboundMessageEligibilityWithdrawalAddressPostgres(t *testing.T) {
	exerciseOutboundEligibility(t, newPostgresFixture(t))
}

func exerciseOutboundEligibility(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "promo@example.com", EmailDispatchPurposePromotional)
	sent, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposePromotional, "promo-1", "Thanks", "Thanks for visiting."), identity.AuditContext{})
	if err != nil || !created || sent.Status != EmailDispatchStatusQueued {
		t.Fatalf("queued promo = %+v, %v", sent, err)
	}
	token, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 0 {
		t.Fatalf("provider called after withdrawal = %d", provider.count())
	}
	history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusSuppressed || history[0].LastError != "withdrawn" {
		t.Fatalf("withdrawn history = %+v, %v", history, err)
	}
	replay, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposePromotional, "promo-1", "Thanks", "Thanks for visiting."), identity.AuditContext{})
	if err != nil || created || replay.ID != sent.ID || replay.Status != EmailDispatchStatusSuppressed {
		t.Fatalf("suppressed replay = %+v, created %v, err %v", replay, created, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposePromotional, "promo-2", "Again", "Body"), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("post-withdrawal send = %v", err)
	} else {
		var blocked *OutboundMessageBlockedError
		if !errors.As(err, &blocked) || blocked.Reason != "consent-withdrawn" {
			t.Fatalf("withdrawn block reason = %v", err)
		}
	}
	current, _, err := f.service.CurrentCommunicationPreferences(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, client.ID, CommunicationPreferenceInput{
		Purpose: EmailDispatchPurposePromotional, Channel: "email", Decision: "granted", Source: "Staff", PolicyVersion: "v2", Wording: "New consent", ExpectedVersion: current[EmailDispatchPurposePromotional].Version,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	queued, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposePromotional, "promo-3", "Follow up", "A future event."), identity.AuditContext{})
	if err != nil || !created || queued.Status != EmailDispatchStatusQueued {
		t.Fatalf("regrant send = %+v, %v", queued, err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("provider calls after regrant = %d", provider.count())
	}
	promoBody := provider.callSnapshot()[0].body
	match := withdrawalTokenPattern.FindStringSubmatch(promoBody)
	if len(match) != 2 {
		t.Fatalf("promotional body missing fragment withdrawal link: %q", promoBody)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, match[1]); err != nil {
		t.Fatal(err)
	}
	history, err = f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 2 || history[0].Status != EmailDispatchStatusAccepted || history[1].Status != EmailDispatchStatusSuppressed || history[1].LastError != "withdrawn" {
		t.Fatalf("regrant history = %+v, %v", history, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposePromotional, "promo-4", "No", "Body"), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("withdrawal after second grant = %v", err)
	}

	// Address change suppresses queued mail and blocks unverified contact.
	addressClient := verifiedClient(t, f, "before@example.com", EmailDispatchPurposePromotional)
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, addressClient.ID, outboundInput(EmailDispatchPurposePromotional, "addr-1", "Address", "Before change."), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	changed := "after@example.com"
	if _, err := f.service.Update(ctx, f.owner, f.workspaceID, addressClient.ID, addressClient.Version, UpdateInput{Email: &changed}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("address-changed dispatch called provider: %d", provider.count())
	}
	addressHistory, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, addressClient.ID, 20, 1)
	if err != nil || len(addressHistory) != 1 || addressHistory[0].Status != EmailDispatchStatusSuppressed || addressHistory[0].LastError != "address-changed" {
		t.Fatalf("address history = %+v, %v", addressHistory, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, addressClient.ID, outboundInput(EmailDispatchPurposePromotional, "addr-2", "After", "Body"), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("address-changed send = %v", err)
	} else {
		var blocked *OutboundMessageBlockedError
		if !errors.As(err, &blocked) || blocked.Reason != "email-unverified" {
			t.Fatalf("address block reason = %v", err)
		}
	}

	// Operational withdrawal also suppresses a queued operational message at dispatch.
	operationalClient := verifiedClient(t, f, "operations@example.com")
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, operationalClient.ID, outboundInput(EmailDispatchPurposeOperational, "op-1", "Operational", "Body."), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, operationalClient.ID, CommunicationPreferenceInput{
		Purpose: EmailDispatchPurposeOperational, Channel: "email", Decision: "withdrawn", Source: "Staff", PolicyVersion: "v1", Wording: "Withdrawn", ExpectedVersion: 0,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("withdrawn operational dispatch called provider: %d", provider.count())
	}
	opHistory, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, operationalClient.ID, 20, 1)
	if err != nil || len(opHistory) != 1 || opHistory[0].Status != EmailDispatchStatusSuppressed || opHistory[0].LastError != "consent-withdrawn" {
		t.Fatalf("operational withdrawal history = %+v, %v", opHistory, err)
	}
}

func TestOutboundMessageRevokedAuthorityDuringPendingSendSQLite(t *testing.T) {
	exerciseOutboundRevokedAuthority(t, config.SQLite)
}

func TestOutboundMessageRevokedAuthorityDuringPendingSendPostgres(t *testing.T) {
	exerciseOutboundRevokedAuthority(t, config.Postgres)
}

func exerciseOutboundRevokedAuthority(t *testing.T, driver config.DatabaseDriver) {
	t.Helper()
	var f fixture
	var actor identity.Principal
	var roleID identity.WorkspaceRoleID
	if driver == config.Postgres {
		f = newPostgresFixture(t)
		ctx := context.Background()
		now := formatTime(time.Now().UTC())
		var userID identity.UserID
		if err := f.db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`), "sender-"+now+"@example.com", now).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		var memberID int64
		if err := f.db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?) RETURNING id`), f.workspaceID, userID, now).Scan(&memberID); err != nil {
			t.Fatal(err)
		}
		roleID = "message-sender"
		if _, err := f.db.ExecContext(ctx, database.Rebind(driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, 'Message sender', '[]', ?)`), f.workspaceID, roleID, `[{"Permission":"clients:read"},{"Permission":"communication_preferences:read"},{"Permission":"communication_preferences:create"}]`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(ctx, database.Rebind(driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`), f.workspaceID, memberID, roleID); err != nil {
			t.Fatal(err)
		}
		authorized, err := f.auth.Authorize(ctx, userID, f.workspaceID, clientRead)
		if err != nil {
			t.Fatal(err)
		}
		actor = authorized
	} else {
		var role identity.WorkspaceRole
		var err error
		f, actor, role = conditionalFixture(t, []identity.RoleGrant{
			{Permission: clientRead}, {Permission: "communication_preferences:read"}, {Permission: "communication_preferences:create"},
		})
		if err != nil {
			t.Fatal(err)
		}
		roleID = role.ID
	}
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "authority@example.com")
	if _, _, err := f.service.SendOutboundMessage(ctx, actor, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "authority-1", "Subject", "Body"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = ? AND id = ?`), f.workspaceID, roleID); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 0 {
		t.Fatalf("revoked authority called provider: %d", provider.count())
	}
	history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusSuppressed || history[0].LastError != "authority-revoked" {
		t.Fatalf("revoked authority history = %+v, %v", history, err)
	}
}

func TestOutboundMessageConcurrentDuplicateAndWithdrawalRaceSQLite(t *testing.T) {
	exerciseOutboundConcurrency(t, newFixture(t))
}

func TestOutboundMessageConcurrentDuplicateAndWithdrawalRacePostgres(t *testing.T) {
	exerciseOutboundConcurrency(t, newPostgresFixture(t))
}

func exerciseOutboundConcurrency(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "duplicate@example.com", EmailDispatchPurposePromotional)
	input := outboundInput(EmailDispatchPurposeOperational, "duplicate-1", "Duplicate", "One send only.")
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]struct {
		message OutboundMessage
		created bool
		err     error
	}, 4)
	for i := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			results[index].message, results[index].created, results[index].err = f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, input, identity.AuditContext{})
		}(i)
	}
	close(start)
	wg.Wait()
	firstID := ""
	createdCount := 0
	for _, result := range results {
		if result.err != nil {
			t.Fatalf("concurrent duplicate send = %v", result.err)
		}
		if firstID == "" {
			firstID = result.message.ID
		}
		if result.message.ID != firstID {
			t.Fatalf("concurrent requests made distinct messages: %q vs %q", result.message.ID, firstID)
		}
		if result.created {
			createdCount++
		}
	}
	if createdCount > 1 {
		t.Fatalf("created count = %d", createdCount)
	}
	var messages, dispatches, jobRows int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_outbound_messages WHERE workspace_id = ? AND request_key = 'duplicate-1'`), f.workspaceID).Scan(&messages); err != nil || messages != 1 {
		t.Fatalf("message rows = %d, %v", messages, err)
	}
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_email_dispatches WHERE workspace_id = ? AND request_key = 'client-message:duplicate-1'`), f.workspaceID).Scan(&dispatches); err != nil || dispatches != 1 {
		t.Fatalf("dispatch rows = %d, %v", dispatches, err)
	}
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM background_jobs WHERE kind = ? AND workspace_id = ?`), EmailDispatchJobKind, f.workspaceID).Scan(&jobRows); err != nil || jobRows != 1 {
		t.Fatalf("job rows = %d, %v", jobRows, err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("duplicate dispatch provider calls = %d", provider.count())
	}

	for i := range 4 {
		raceClient := verifiedClient(t, f, "race"+string(rune('a'+i))+"@example.com", EmailDispatchPurposePromotional)
		token, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, f.workspaceID, raceClient.ID)
		if err != nil {
			t.Fatal(err)
		}
		raceInput := outboundInput(EmailDispatchPurposePromotional, "race-"+string(rune('a'+i)), "Race", "Body.")
		raceStart := make(chan struct{})
		var raceWG sync.WaitGroup
		var sendErr, withdrawErr error
		raceWG.Add(2)
		go func() {
			defer raceWG.Done()
			<-raceStart
			_, _, sendErr = f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, raceClient.ID, raceInput, identity.AuditContext{})
		}()
		go func() {
			defer raceWG.Done()
			<-raceStart
			withdrawErr = f.service.WithdrawPromotionalPermission(ctx, token)
		}()
		close(raceStart)
		raceWG.Wait()
		if withdrawErr != nil {
			t.Fatalf("withdrawal race %d = %v", i, withdrawErr)
		}
		if sendErr != nil && !errors.Is(sendErr, ErrOutboundMessageBlocked) {
			t.Fatalf("send race %d = %v", i, sendErr)
		}
		if sendErr == nil {
			history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, raceClient.ID, 20, 1)
			if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusSuppressed || history[0].LastError != "withdrawn" {
				t.Fatalf("race history %d = %+v, %v", i, history, err)
			}
		}
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("race provider calls = %d, want only the duplicate send", provider.count())
	}
}

func TestOutboundMessageAmbiguousRetryAndReconciliationSQLite(t *testing.T) {
	exerciseOutboundAmbiguous(t, newFixture(t))
}

func TestOutboundMessageAmbiguousRetryAndReconciliationPostgres(t *testing.T) {
	exerciseOutboundAmbiguous(t, newPostgresFixture(t))
}

func exerciseOutboundAmbiguous(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "ambiguous@example.com")
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }

	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
	})
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "retry-1", "Retry", "Same body."), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	if provider.count() != 1 {
		t.Fatalf("unknown provider calls = %d", provider.count())
	}
	history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusUnknown {
		t.Fatalf("unknown history = %+v, %v", history, err)
	}
	compose, err := f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || compose.Purposes[0].BlockedReason != "message-pending" || len(compose.Blocking) != 1 || compose.Blocking[0].CanReconcile {
		t.Fatalf("pending unknown compose = %+v, %v", compose, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "retry-2", "Second", "Body."), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("send while retry pending = %v", err)
	}
	provider.setSend(nil)
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE background_jobs SET available_at = ? WHERE kind = ? AND status = 'pending'`), formatTime(now.Add(-time.Second)), EmailDispatchJobKind); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	calls := provider.callSnapshot()
	if len(calls) != 2 || calls[0].key == "" || calls[0].key != calls[1].key {
		t.Fatalf("ambiguous retry calls = %+v", calls)
	}
	history, err = f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusAccepted {
		t.Fatalf("retried accepted history = %+v, %v", history, err)
	}

	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
	})
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "amb-1", "Older ambiguous", "Ambiguous body."), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	now = now.Add(24*time.Hour + time.Second)
	compose, err = f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || compose.Purposes[0].BlockedReason != "reconciliation-required" || len(compose.Blocking) != 1 || !compose.Blocking[0].CanReconcile {
		t.Fatalf("stale ambiguous compose = %+v, %v", compose, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "amb-2", "Blocked", "Blocked body."), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("stale ambiguous send = %v", err)
	} else {
		var blocked *OutboundMessageBlockedError
		if !errors.As(err, &blocked) || blocked.Reason != "reconciliation-required" {
			t.Fatalf("stale ambiguous reason = %v", err)
		}
	}
	history, err = f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 2 || history[0].Status != EmailDispatchStatusReconciliation || history[0].LastError != "retry-window-expired" {
		t.Fatalf("reconciliation history = %+v, %v", history, err)
	}
	messageID := parseOutboundID(history[0].ID)
	if _, err := f.service.ReconcileOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, messageID, OutboundMessageReconcileInput{Note: "", Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty reconciliation note = %v", err)
	}
	if _, err := f.service.ReconcileOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, parseOutboundID(history[1].ID), OutboundMessageReconcileInput{Note: "Checked", Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageNotReconcilable) {
		t.Fatalf("reconciling accepted message = %v", err)
	}
	reconciled, err := f.service.ReconcileOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, messageID, OutboundMessageReconcileInput{Note: "Checked provider; not accepted.", Confirmed: true}, identity.AuditContext{})
	if err != nil || reconciled.Status != EmailDispatchStatusCanceled || reconciled.LastError != "reconciled-not-sent" || reconciled.ReconciliationOutcome != "not-sent" || reconciled.ReconciliationNote != "Checked provider; not accepted." || reconciled.ReconciledAt == nil {
		t.Fatalf("reconciled message = %+v, %v", reconciled, err)
	}
	again, err := f.service.ReconcileOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, messageID, OutboundMessageReconcileInput{Note: "Checked provider; not accepted.", Confirmed: true}, identity.AuditContext{})
	if err != nil || again.Status != EmailDispatchStatusCanceled || again.ReconciledAt == nil {
		t.Fatalf("reconcile replay = %+v, %v", again, err)
	}
	provider.setSend(nil)
	next, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "amb-3", "New message", "After reconciliation."), identity.AuditContext{})
	if err != nil || !created || next.Status != EmailDispatchStatusQueued {
		t.Fatalf("send after reconciliation = %+v, created %v, err %v", next, created, err)
	}
	var audit int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'client.outbound_message_reconciled'`), f.workspaceID).Scan(&audit); err != nil || audit != 1 {
		t.Fatalf("reconciliation audit = %d, %v", audit, err)
	}
}

func TestOutboundMessageFailedRetryPendingBlocksManualSendSQLite(t *testing.T) {
	exerciseOutboundFailedRetryBlock(t, newFixture(t))
}

func TestOutboundMessageFailedRetryPendingBlocksManualSendPostgres(t *testing.T) {
	exerciseOutboundFailedRetryBlock(t, newPostgresFixture(t))
}

func exerciseOutboundFailedRetryBlock(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	queue := configureOutboundTest(t, f, provider)
	ctx := f.ctx
	client := verifiedClient(t, f, "retry-blocked@example.com", EmailDispatchPurposeOperational)
	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
	})
	first, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "retry-block-1", "First attempt", "Will fail once."), identity.AuditContext{})
	if err != nil || !created || first.Status != EmailDispatchStatusQueued {
		t.Fatalf("first send = %+v, created %v, err %v", first, created, err)
	}
	waitForQueueWork(t, queue, ctx)
	history, err := f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusFailed {
		t.Fatalf("failed history = %+v, %v", history, err)
	}
	var jobStatus string
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT status FROM background_jobs WHERE workspace_id = ? AND kind = ? AND deduplication_key = ?`), f.workspaceID, EmailDispatchJobKind, parseOutboundID(history[0].DispatchID)).Scan(&jobStatus); err != nil || jobStatus != "pending" {
		t.Fatalf("retry job status = %q, %v", jobStatus, err)
	}
	compose, err := f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || !compose.Purposes[0].Blocked || compose.Purposes[0].BlockedReason != "message-pending" || len(compose.Blocking) != 1 || compose.Blocking[0].Reason != "message-pending" || compose.Blocking[0].CanReconcile {
		t.Fatalf("failed retry compose = %+v, %v", compose, err)
	}
	if _, _, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "retry-block-2", "Second", "Manual duplicate."), identity.AuditContext{}); !errors.Is(err, ErrOutboundMessageBlocked) {
		t.Fatalf("manual send while retry pending = %v", err)
	} else {
		var blocked *OutboundMessageBlockedError
		if !errors.As(err, &blocked) || blocked.Reason != "message-pending" {
			t.Fatalf("retry block reason = %v", err)
		}
	}
	var count int
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT COUNT(*) FROM client_outbound_messages WHERE workspace_id = ? AND client_id = ?`), f.workspaceID, client.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("manual duplicate message rows = %d, %v", count, err)
	}
	provider.setSend(nil)
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE background_jobs SET available_at = ? WHERE workspace_id = ? AND kind = ? AND status = 'pending'`), formatTime(time.Now().Add(-time.Second).UTC()), f.workspaceID, EmailDispatchJobKind); err != nil {
		t.Fatal(err)
	}
	waitForQueueWork(t, queue, ctx)
	history, err = f.service.ListOutboundMessages(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(history) != 1 || history[0].Status != EmailDispatchStatusAccepted || history[0].AttemptCount != 2 {
		t.Fatalf("retried accepted history = %+v, %v", history, err)
	}
	next, created, err := f.service.SendOutboundMessage(ctx, f.owner, f.workspaceID, client.ID, outboundInput(EmailDispatchPurposeOperational, "retry-block-3", "After retry", "New message."), identity.AuditContext{})
	if err != nil || !created || next.Status != EmailDispatchStatusQueued {
		t.Fatalf("send after retry = %+v, created %v, err %v", next, created, err)
	}
}

func parseOutboundID(value string) int64 {
	var id int64
	for _, character := range value {
		if character < '0' || character > '9' {
			return 0
		}
		id = id*10 + int64(character-'0')
	}
	return id
}
