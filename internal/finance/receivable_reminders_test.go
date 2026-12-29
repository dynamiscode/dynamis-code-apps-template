package finance

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

type reminderProviderSend struct {
	recipient, subject, body, key string
}

type reminderProvider struct {
	mu         sync.Mutex
	attempts   []reminderProviderSend
	accepted   map[string]int
	failNext   int
	failAlways bool
	sequence   int
}

func newReminderProvider() *reminderProvider {
	return &reminderProvider{accepted: map[string]int{}}
}

func (p *reminderProvider) SecuritySenderFor(context.Context, identity.WorkspaceID) (appmail.Sender, error) {
	return p, nil
}

func (p *reminderProvider) Send(ctx context.Context, recipient, subject, body string) error {
	_, err := p.SendIdempotentResult(ctx, recipient, subject, body, "")
	return err
}

func (p *reminderProvider) SendIdempotentResult(_ context.Context, recipient, subject, body, key string) (appmail.ProviderReceipt, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempts = append(p.attempts, reminderProviderSend{recipient: recipient, subject: subject, body: body, key: key})
	if p.failAlways || p.failNext > 0 {
		if p.failNext > 0 {
			p.failNext--
		}
		return appmail.ProviderReceipt{}, errors.New("provider outcome unknown")
	}
	if sequence, ok := p.accepted[key]; ok {
		return appmail.ProviderReceipt{MessageID: fmt.Sprintf("msg-%d", sequence)}, nil
	}
	p.sequence++
	p.accepted[key] = p.sequence
	return appmail.ProviderReceipt{MessageID: fmt.Sprintf("msg-%d", p.sequence)}, nil
}

func (p *reminderProvider) attemptsFor(recipient string) []reminderProviderSend {
	p.mu.Lock()
	defer p.mu.Unlock()
	var result []reminderProviderSend
	for _, attempt := range p.attempts {
		if attempt.recipient == recipient {
			result = append(result, attempt)
		}
	}
	return result
}

func (p *reminderProvider) distinctRecipients() map[string]int {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := map[string]int{}
	for _, attempt := range p.attempts {
		result[attempt.recipient]++
	}
	return result
}

type reminderFixture struct {
	t         *testing.T
	ctx       context.Context
	db        *sql.DB
	driver    config.DatabaseDriver
	auth      *identity.Service
	clients   *appclients.Service
	service   *Service
	provider  *reminderProvider
	queue     *jobs.Queue
	owner     identity.Principal
	workspace identity.WorkspaceID
	clock     time.Time
	account   Account
}

func newReminderFixture(t *testing.T, driver config.DatabaseDriver) *reminderFixture {
	t.Helper()
	ctx := context.Background()
	var db *sql.DB
	if driver == config.Postgres {
		db = testdb.Postgres(t)
	} else {
		db = testdb.SQLite(t)
	}
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "reminders-owner@example.com", Password: "long-enough-password", WorkspaceName: "Reminders"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone='UTC', locale='en' WHERE id=$1`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	queue := jobs.NewQueue(db, driver, nil)
	provider := newReminderProvider()
	clientService := appclients.NewService(db, driver, auth, 50)
	keys := secretbox.New(map[int][]byte{2: bytes.Repeat([]byte{0x42}, 32)}, 2)
	clientService.ConfigureEmailDispatch(provider, "https://app.example", keys, queue)
	service := NewService(db, auth)
	f := &reminderFixture{t: t, ctx: ctx, db: db, driver: driver, auth: auth, clients: clientService, service: service, provider: provider, queue: queue, owner: owner, workspace: boot.WorkspaceID}
	f.setClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	if err := service.ConfigureReceivableReminders(queue, clientService); err != nil {
		t.Fatal(err)
	}
	if err := queue.Register(ReceivableReminderJobKind, service.ReceivableReminderHandler()); err != nil {
		t.Fatal(err)
	}
	f.account, err = service.Create(ctx, owner, boot.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "1000.00", Locale: "en", OpeningOn: "2026-01-01", OpeningReference: "Opening", OperationKey: "reminder-opening"})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *reminderFixture) setClock(at time.Time) {
	f.clock = at.UTC()
	f.service.clock = func() time.Time { return f.clock }
}

func (f *reminderFixture) createClient(name, email string) appclients.Client {
	f.t.Helper()
	client, err := f.clients.Create(f.ctx, f.owner, f.workspace, appclients.Input{DisplayName: name, Email: email}, identity.AuditContext{})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.clients.AttestEmail(f.ctx, f.owner, f.workspace, client.ID, "Checked identity out of band"); err != nil {
		f.t.Fatal(err)
	}
	return client
}

func (f *reminderFixture) setOperationalDecision(clientID appclients.ClientID, decision string) {
	f.t.Helper()
	current, _, err := f.clients.CurrentCommunicationPreferences(f.ctx, f.owner, f.workspace, clientID)
	if err != nil {
		f.t.Fatal(err)
	}
	var version int64
	if event, ok := current["operational"]; ok {
		version = event.Version
	}
	if _, err := f.clients.RecordCommunicationPreference(f.ctx, f.owner, f.workspace, clientID, appclients.CommunicationPreferenceInput{
		Purpose: "operational", Channel: "email", Decision: decision, Source: "Staff conversation",
		PolicyVersion: "v1", Wording: "Operational billing contact", ExpectedVersion: version,
	}, identity.AuditContext{}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *reminderFixture) approveSettings() ReceivableReminderSettingsView {
	f.t.Helper()
	view, err := f.service.SaveReceivableReminderSettings(f.ctx, f.owner, f.workspace, ReceivableReminderSettingsInput{
		Action: "approve", Subject: "Outstanding balance reminder",
		Body:             "Hello {{clientName}}, outstanding {{amount}} ({{currency}}) was due {{dueDate}}.",
		LawfulBasis:      "Deployment lawful basis approved by the workspace owner for billing operations.",
		ExpectedRevision: 1,
	}, identity.AuditContext{RequestID: "settings-request"})
	if err != nil {
		f.t.Fatal(err)
	}
	return view
}

func (f *reminderFixture) firstApproveSettings() ReceivableReminderSettingsView {
	f.t.Helper()
	view, err := f.service.SaveReceivableReminderSettings(f.ctx, f.owner, f.workspace, ReceivableReminderSettingsInput{
		Action: "approve", Subject: "Outstanding balance reminder",
		Body:             "Hello {{clientName}}, outstanding {{amount}} ({{currency}}) was due {{dueDate}}.",
		LawfulBasis:      "Deployment lawful basis approved by the workspace owner for billing operations.",
		ExpectedRevision: 0,
	}, identity.AuditContext{RequestID: "settings-request"})
	if err != nil {
		f.t.Fatal(err)
	}
	return view
}

func (f *reminderFixture) createReceivable(clientID int64, amount, issueOn, dueOn, key string) Receivable {
	f.t.Helper()
	receivable, err := f.service.CreateReceivable(f.ctx, f.owner, f.workspace, ReceivableInput{
		ClientID: clientID, Amount: amount, Currency: "USD", Locale: "en", IssueOn: issueOn, DueOn: dueOn, Reason: "Test receivable", OperationKey: key,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return receivable
}

func (f *reminderFixture) releaseJobs() {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.ctx, `UPDATE background_jobs SET available_at='2000-01-01T00:00:00Z' WHERE workspace_id=$1 AND kind=$2 AND status='pending'`, f.workspace, ReceivableReminderJobKind); err != nil {
		f.t.Fatal(err)
	}
}

func (f *reminderFixture) process() int {
	f.t.Helper()
	f.releaseJobs()
	processed, err := f.queue.Process(f.ctx, 20)
	if err != nil {
		f.t.Fatal(err)
	}
	return processed
}

type reminderRecord struct {
	ID           int64
	ReceivableID int64
	ClientID     int64
	DueOn        string
	ScheduledFor string
	Status       string
	Reason       string
	RequestKey   string
	DispatchID   sql.NullInt64
	AttemptCount int
}

func (f *reminderFixture) reminderFor(receivableID ReceivableID) reminderRecord {
	f.t.Helper()
	var row reminderRecord
	err := f.db.QueryRowContext(f.ctx, `SELECT id,receivable_id,client_id,due_on,scheduled_for,status,reason,request_key,dispatch_id,attempt_count FROM finance_receivable_reminders WHERE workspace_id=$1 AND receivable_id=$2`, f.workspace, receivableID).Scan(
		&row.ID, &row.ReceivableID, &row.ClientID, &row.DueOn, &row.ScheduledFor, &row.Status, &row.Reason, &row.RequestKey, &row.DispatchID, &row.AttemptCount)
	if err != nil {
		f.t.Fatal(err)
	}
	return row
}

func TestReceivableReminderTimeResolution(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// Ambiguous fall-back local time uses the earlier occurrence.
	ambiguous := resolveLocalWallTime(2026, time.November, 1, 1, 30, newYork)
	if got, want := ambiguous.UTC(), time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("ambiguous local time = %s, want earlier occurrence %s", got, want)
	}
	// Nonexistent spring-forward local time uses the first valid later time.
	nonexistent := resolveLocalWallTime(2026, time.March, 8, 2, 30, newYork)
	if got, want := nonexistent.UTC(), time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("nonexistent local time = %s, want first valid later time %s", got, want)
	}
	if local := nonexistent.In(newYork); local.Hour() != 3 || local.Minute() != 0 {
		t.Fatalf("nonexistent local result = %s", local)
	}
	// A whole skipped local day (Apia 2011-12-30) resolves to the first valid time after 09:00.
	apia, err := time.LoadLocation("Pacific/Apia")
	if err != nil {
		t.Fatal(err)
	}
	skipped := resolveLocalWallTime(2011, time.December, 30, 9, 0, apia)
	if local := skipped.In(apia); local.Year() != 2011 || local.Month() != time.December || local.Day() != 31 || local.Hour() != 0 || local.Minute() != 0 {
		t.Fatalf("skipped day local result = %s", local)
	}
	scheduled, err := nextReceivableReminderTime("2026-01-11", newYork)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 12, 14, 0, 0, 0, time.UTC); !scheduled.Equal(want) {
		t.Fatalf("next reminder time = %s, want %s", scheduled, want)
	}
	if _, err := nextReceivableReminderTime("not-a-date", newYork); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid due date error = %v", err)
	}
}

func TestReceivableReminderLifecycleSQLite(t *testing.T) {
	exerciseReceivableReminderLifecycle(t, newReminderFixture(t, config.SQLite))
}

func TestReceivableReminderLifecyclePostgres(t *testing.T) {
	exerciseReceivableReminderLifecycle(t, newReminderFixture(t, config.Postgres))
}

func exerciseReceivableReminderLifecycle(t *testing.T, f *reminderFixture) {
	ctx := f.ctx
	// Approval is required before any reminder work is scheduled.
	clientZero := f.createClient("Before Approval", "before@example.com")
	receivableZero := f.createReceivable(int64(clientZero.ID), "50.00", "2026-01-10", "2026-01-11", "r-before-approval")
	if rows, err := f.db.QueryContext(ctx, `SELECT 1 FROM finance_receivable_reminders WHERE workspace_id=$1 AND receivable_id=$2`, f.workspace, receivableZero.ID); err != nil {
		t.Fatal(err)
	} else {
		if rows.Next() {
			t.Fatal("reminder scheduled before approval")
		}
		rows.Close()
	}

	view := f.firstApproveSettings()
	if view.Status != receivableReminderSettingsApproved || view.Revision != 1 || view.ApprovedAt == nil || view.EligibleCount != 1 || view.PendingCount != 1 {
		t.Fatalf("approved settings = %+v", view)
	}
	// Approval schedules existing eligible receivables.
	scheduled := f.reminderFor(receivableZero.ID)
	if scheduled.Status != ReceivableReminderStatusPending || scheduled.ScheduledFor != "2026-01-12T09:00:00Z" || scheduled.DueOn != "2026-01-11" {
		t.Fatalf("scheduled reminder = %+v", scheduled)
	}
	if scheduled.RequestKey != fmt.Sprintf("receivable-overdue-reminder:%d", receivableZero.ID) {
		t.Fatalf("request key = %q", scheduled.RequestKey)
	}
	reminderView, err := f.service.GetReceivableReminder(ctx, f.owner, f.workspace, receivableZero.ID)
	if err != nil || reminderView.Status != ReceivableReminderStatusPending || !reminderView.Eligible || reminderView.ScheduledFor == nil || !reminderView.ScheduledFor.Equal(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("reminder view = %+v, %v", reminderView, err)
	}
	if reminderView.Recipient != "" || reminderView.RecipientReason != "grant-unconfirmed" {
		t.Fatal("unconfirmed recipient offered for delivery")
	}
	f.setOperationalDecision(clientZero.ID, "granted")
	confirmed, err := f.service.GetReceivableReminder(ctx, f.owner, f.workspace, receivableZero.ID)
	if err != nil || confirmed.Recipient != clientZero.Email || confirmed.RecipientReason != "" {
		t.Fatalf("verified recipient missing: %v", err)
	}
	// Changing the expected collection date alone does not reschedule or suppress the reminder.
	if err := f.service.ScheduleCollection(ctx, f.owner, f.workspace, receivableZero.ID, "2026-02-20", 0, "collection-1"); err != nil {
		t.Fatal(err)
	}
	afterCollection := f.reminderFor(receivableZero.ID)
	if afterCollection.ScheduledFor != scheduled.ScheduledFor || afterCollection.Status != ReceivableReminderStatusPending || afterCollection.DueOn != scheduled.DueOn {
		t.Fatalf("expected collection date changed reminder: %+v", afterCollection)
	}

	// Dispatch at 09:00 workspace-local time sends once.
	f.setClock(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC))
	if processed := f.process(); processed != 1 {
		t.Fatalf("processed first reminder = %d", processed)
	}
	accepted := f.reminderFor(receivableZero.ID)
	if accepted.Status != ReceivableReminderStatusAccepted || accepted.Reason != "" || accepted.DispatchID.Int64 == 0 || accepted.AttemptCount != 1 {
		t.Fatalf("accepted reminder = %+v", accepted)
	}
	sends := f.provider.attemptsFor("before@example.com")
	if len(sends) != 1 {
		t.Fatalf("provider sends = %+v", sends)
	}
	if !strings.Contains(sends[0].subject, "Outstanding balance reminder") ||
		!strings.Contains(sends[0].body, "USD 50.00") ||
		!strings.Contains(sends[0].body, "USD") ||
		!strings.Contains(sends[0].body, "2026-01-11") ||
		!strings.Contains(sends[0].body, "Before Approval") {
		t.Fatalf("rendered reminder = %+v", sends[0])
	}
	var dispatchStatus, idempotencyKey, requestKey string
	if err := f.db.QueryRowContext(ctx, `SELECT status,idempotency_key,request_key FROM client_email_dispatches WHERE workspace_id=$1 AND id=$2`, f.workspace, accepted.DispatchID.Int64).Scan(&dispatchStatus, &idempotencyKey, &requestKey); err != nil {
		t.Fatal(err)
	}
	if dispatchStatus != "accepted" || idempotencyKey == "" || requestKey != scheduled.RequestKey {
		t.Fatalf("dispatch accepted row = %s %q %q", dispatchStatus, idempotencyKey, requestKey)
	}
	// Replay does not send a second automatic reminder.
	if processed := f.process(); processed != 0 {
		t.Fatalf("replayed jobs processed = %d", processed)
	}
	if len(f.provider.attemptsFor("before@example.com")) != 1 {
		t.Fatal("replay sent a second reminder")
	}
	acceptedView, err := f.service.GetReceivableReminder(ctx, f.owner, f.workspace, receivableZero.ID)
	if err != nil || acceptedView.Status != ReceivableReminderStatusAccepted || acceptedView.AttemptCount != 1 {
		t.Fatalf("accepted view = %+v, %v", acceptedView, err)
	}

	// Payment before dispatch suppresses obsolete work.
	paidClient := f.createClient("Paid Client", "paid@example.com")
	paidReceivable := f.createReceivable(int64(paidClient.ID), "123.45", "2026-01-10", "2026-01-11", "r-paid")
	paidReminder := f.reminderFor(paidReceivable.ID)
	if paidReminder.Status != ReceivableReminderStatusPending {
		t.Fatalf("paid scenario reminder = %+v", paidReminder)
	}
	receipt, err := f.service.RecordReceipt(ctx, f.owner, f.workspace, ReceiptInput{
		ReceivableID: paidReceivable.ID, AccountID: f.account.ID, Amount: "123.45", Locale: "en",
		EffectiveOn: "2026-01-10", PaymentMethod: "cash", Reference: "paid-full", Reason: "Paid in full", OperationKey: "receipt-paid-full",
		ExpectedOutstandingMinor: "12345", ExpectedBalanceMinor: "100000", ExpectedRevision: "1",
	})
	if err != nil {
		t.Fatalf("record full receipt: %v", err)
	}
	_ = receipt
	paidAfter := f.reminderFor(paidReceivable.ID)
	if paidAfter.Status != ReceivableReminderStatusSuppressed || paidAfter.Reason != "receivable-paid" {
		t.Fatalf("paid reminder = %+v", paidAfter)
	}
	var pendingJobs int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND deduplication_key=$3 AND status IN ('pending','running')`, f.workspace, ReceivableReminderJobKind, int64(paidReceivable.ID)).Scan(&pendingJobs); err != nil || pendingJobs != 0 {
		t.Fatalf("paid reminder pending jobs = %d, %v", pendingJobs, err)
	}
	if processed := f.process(); processed != 0 {
		t.Fatalf("processed paid reminder job = %d", processed)
	}
	if len(f.provider.attemptsFor("paid@example.com")) != 0 {
		t.Fatal("paid reminder reached the provider")
	}
	paidAgain := f.reminderFor(paidReceivable.ID)
	if paidAgain.Status != ReceivableReminderStatusSuppressed || paidAgain.Reason != "receivable-paid" {
		t.Fatalf("paid dispatch reminder = %+v", paidAgain)
	}
	// Even if stale pending work survives, dispatch rechecks the current balance atomically.
	txReplay, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := txReplay.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='pending', reason='', completed_at=NULL, dispatch_id=NULL WHERE workspace_id=$1 AND id=$2`, f.workspace, paidAgain.ID); err != nil {
		txReplay.Rollback()
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]int64{"reminderId": paidAgain.ID, "receivableId": int64(paidReceivable.ID)})
	if err := f.queue.EnqueueTx(ctx, txReplay, f.workspace, ReceivableReminderJobKind, int64(paidReceivable.ID), string(payload), time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		txReplay.Rollback()
		t.Fatal(err)
	}
	if err := txReplay.Commit(); err != nil {
		t.Fatal(err)
	}
	if processed := f.process(); processed != 1 {
		t.Fatalf("processed stale paid reminder = %d", processed)
	}
	if len(f.provider.attemptsFor("paid@example.com")) != 0 {
		t.Fatal("stale paid reminder reached the provider")
	}
	paidRace := f.reminderFor(paidReceivable.ID)
	if paidRace.Status != ReceivableReminderStatusSuppressed || paidRace.Reason != "receivable-paid" || paidRace.DispatchID.Int64 == 0 {
		t.Fatalf("paid race reminder = %+v", paidRace)
	}

	// Cancellation suppresses pending work.
	canceledClient := f.createClient("Canceled Client", "canceled@example.com")
	canceledReceivable := f.createReceivable(int64(canceledClient.ID), "70.00", "2026-01-10", "2026-01-11", "r-canceled")
	if _, err := f.service.CorrectReceivable(ctx, f.owner, f.workspace, canceledReceivable.ID, ReceivableCorrection{
		Amount: "70.00", Currency: "USD", Locale: "en", IssueOn: "2026-01-10", DueOn: "2026-01-11",
		CorrectionOn: "2026-01-10", Reason: "Canceled in error", OperationKey: "cancel-receivable", Cancel: true, ExpectedRevision: 1,
	}); err != nil {
		t.Fatal(err)
	}
	canceledReminder := f.reminderFor(canceledReceivable.ID)
	if canceledReminder.Status != ReceivableReminderStatusSuppressed || canceledReminder.Reason != "receivable-canceled" {
		t.Fatalf("canceled reminder = %+v", canceledReminder)
	}

	// Withdrawal suppresses the queued reminder, and re-grant does not revive it.
	withdrawnClient := f.createClient("Withdrawn Client", "withdrawn@example.com")
	withdrawnReceivable := f.createReceivable(int64(withdrawnClient.ID), "80.00", "2026-01-10", "2026-01-11", "r-withdrawn")
	f.setOperationalDecision(withdrawnClient.ID, "withdrawn")
	withdrawnReminder := f.reminderFor(withdrawnReceivable.ID)
	if withdrawnReminder.Status != ReceivableReminderStatusSuppressed || withdrawnReminder.Reason != "consent-withdrawn" {
		t.Fatalf("withdrawn reminder = %+v", withdrawnReminder)
	}
	f.setOperationalDecision(withdrawnClient.ID, "granted")
	f.setClock(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC))
	f.process()
	if len(f.provider.attemptsFor("withdrawn@example.com")) != 0 {
		t.Fatal("withdrawn reminder reached the provider")
	}
	withdrawnAgain := f.reminderFor(withdrawnReceivable.ID)
	if withdrawnAgain.Status != ReceivableReminderStatusSuppressed {
		t.Fatalf("re-grant revived reminder: %+v", withdrawnAgain)
	}

	// Unknown provider outcome retries with the same idempotency key and records acceptance once.
	retryClient := f.createClient("Retry Client", "retry@example.com")
	retryReceivable := f.createReceivable(int64(retryClient.ID), "90.00", "2026-01-10", "2026-01-11", "r-retry")
	f.provider.mu.Lock()
	f.provider.failNext = 1
	f.provider.mu.Unlock()
	f.setClock(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC))
	f.process()
	retryUnknown := f.reminderFor(retryReceivable.ID)
	if retryUnknown.Status != ReceivableReminderStatusUnknown || retryUnknown.Reason != "provider-outcome-unknown" {
		t.Fatalf("unknown reminder = %+v", retryUnknown)
	}
	f.process()
	retryAccepted := f.reminderFor(retryReceivable.ID)
	if retryAccepted.Status != ReceivableReminderStatusAccepted || retryAccepted.AttemptCount != 2 {
		t.Fatalf("retried reminder = %+v", retryAccepted)
	}
	retryAttempts := f.provider.attemptsFor("retry@example.com")
	if len(retryAttempts) != 2 || retryAttempts[0].key == "" || retryAttempts[0].key != retryAttempts[1].key {
		t.Fatalf("retry attempts = %+v", retryAttempts)
	}
	if len(f.provider.accepted) != 2 {
		t.Fatalf("accepted idempotency keys = %d", len(f.provider.accepted))
	}

	// Ambiguous outcome outside the retry window requires reconciliation and never sends again.
	ambiguousClient := f.createClient("Ambiguous Client", "ambiguous@example.com")
	ambiguousReceivable := f.createReceivable(int64(ambiguousClient.ID), "95.00", "2026-01-10", "2026-01-11", "r-ambiguous")
	f.provider.mu.Lock()
	f.provider.failNext = 1
	f.provider.mu.Unlock()
	f.setClock(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC))
	f.process()
	ambiguousAttempts := f.provider.attemptsFor("ambiguous@example.com")
	if len(ambiguousAttempts) != 1 {
		t.Fatalf("ambiguous first attempts = %d", len(ambiguousAttempts))
	}
	firstAttempt := time.Now().UTC().Add(-25 * time.Hour).Format(time.RFC3339Nano)
	if _, err := f.db.ExecContext(ctx, `UPDATE client_email_dispatches SET first_attempt_at=$1 WHERE workspace_id=$2 AND client_id=$3 AND request_key=$4`, firstAttempt, f.workspace, ambiguousClient.ID, fmt.Sprintf("receivable-overdue-reminder:%d", ambiguousReceivable.ID)); err != nil {
		t.Fatal(err)
	}
	f.setClock(time.Now().UTC().Add(time.Hour))
	f.process()
	if len(f.provider.attemptsFor("ambiguous@example.com")) != 1 {
		t.Fatal("reminder retried outside provider window")
	}
	ambiguousReminder := f.reminderFor(ambiguousReceivable.ID)
	if ambiguousReminder.Status != ReceivableReminderStatusUnknown || ambiguousReminder.Reason != "reconciliation-required" {
		t.Fatalf("ambiguous reminder = %+v", ambiguousReminder)
	}
	// A failed dispatch can still be reconciled once its retry window expires.
	if _, err := f.db.ExecContext(ctx, `UPDATE client_email_dispatches SET status='failed' WHERE workspace_id=$1 AND id=$2`, f.workspace, ambiguousReminder.DispatchID.Int64); err != nil {
		t.Fatal(err)
	}
	ambiguousView, err := f.service.GetReceivableReminder(ctx, f.owner, f.workspace, ambiguousReceivable.ID)
	if err != nil || !ambiguousView.ReconciliationRequired || !ambiguousView.CanReconcile || ambiguousView.Status != ReceivableReminderStatusUnknown {
		t.Fatalf("ambiguous view = %+v, %v", ambiguousView, err)
	}
	listed, err := f.service.ListClientReceivableReminders(ctx, f.owner, f.workspace, int64(ambiguousClient.ID))
	if err != nil || len(listed) != 1 || listed[0].ReceivableID != ambiguousReceivable.ID.String() || !listed[0].ReconciliationRequired || !listed[0].CanReconcile {
		t.Fatalf("client reminder views = %+v, %v", listed, err)
	}
	reconciled, err := f.service.ReconcileReceivableReminder(ctx, f.owner, f.workspace, ambiguousReceivable.ID, ReceivableReminderReconcileInput{Note: "Checked provider: not sent", Confirmed: true}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if reconciled.Status != ReceivableReminderStatusSuppressed || reconciled.Reason != "reconciled-not-sent" || reconciled.ReconciliationNote != "Checked provider: not sent" || reconciled.CanReconcile {
		t.Fatalf("reconciled view = %+v", reconciled)
	}

	// Disabling reminders suppresses pending work and later approval does not revive it.
	disabledClient := f.createClient("Disabled Client", "disabled@example.com")
	disabledReceivable := f.createReceivable(int64(disabledClient.ID), "99.00", "2026-01-10", "2026-01-11", "r-disabled")
	settingsView, err := f.service.SaveReceivableReminderSettings(ctx, f.owner, f.workspace, ReceivableReminderSettingsInput{Action: "disable", ExpectedRevision: 1}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if settingsView.Status != receivableReminderSettingsDisabled || settingsView.Revision != 2 {
		t.Fatalf("disabled settings = %+v", settingsView)
	}
	disabledReminder := f.reminderFor(disabledReceivable.ID)
	if disabledReminder.Status != ReceivableReminderStatusSuppressed || disabledReminder.Reason != "reminders-disabled" {
		t.Fatalf("disabled reminder = %+v", disabledReminder)
	}
	if _, err := f.service.SaveReceivableReminderSettings(ctx, f.owner, f.workspace, ReceivableReminderSettingsInput{
		Action: "approve", Subject: "Outstanding balance reminder",
		Body:        "Hello {{clientName}}, outstanding {{amount}} ({{currency}}) was due {{dueDate}}.",
		LawfulBasis: "Deployment lawful basis approved by the workspace owner for billing operations.", ExpectedRevision: 2,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	reapproved := f.reminderFor(disabledReceivable.ID)
	if reapproved.Status != ReceivableReminderStatusSuppressed || reapproved.Reason != "reminders-disabled" {
		t.Fatalf("re-approval revived disabled reminder: %+v", reapproved)
	}

	// Export includes authorized reminder history and settings without queue or provider secrets.
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := f.service.exportAccounts(ctx, tx, f.owner, f.workspace, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	exported, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	text := string(exported)
	for _, expected := range []string{"financeReceivableReminders", "financeReceivableReminderSettings", "reconciled-not-sent"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("export missing %q: %s", expected, text)
		}
	}
	for _, forbidden := range []string{"request_key", "receivable-overdue-reminder:", "idempotency", "provider-outcome", "providerMessageId", "token"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("export leaked %q: %s", forbidden, text)
		}
	}
	if _, err := f.service.ReconcileReceivableReminder(ctx, f.owner, f.workspace, receivableZero.ID, ReceivableReminderReconcileInput{Note: "not applicable", Confirmed: true}, identity.AuditContext{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("reconcile accepted reminder error = %v", err)
	}
}
