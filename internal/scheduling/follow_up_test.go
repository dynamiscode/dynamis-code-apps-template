package scheduling

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type followUpCall struct {
	recipient string
	subject   string
	body      string
	key       string
}

type followUpProvider struct {
	mu    sync.Mutex
	calls []followUpCall
	send  func(followUpCall) (appmail.ProviderReceipt, error)
	seq   int
}

func (p *followUpProvider) SecuritySenderFor(context.Context, identity.WorkspaceID) (appmail.Sender, error) {
	return p, nil
}

func (p *followUpProvider) Send(ctx context.Context, recipient, subject, body string) error {
	_, err := p.SendIdempotentResult(ctx, recipient, subject, body, "")
	return err
}

func (p *followUpProvider) SendIdempotentResult(_ context.Context, recipient, subject, body, key string) (appmail.ProviderReceipt, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	call := followUpCall{recipient: recipient, subject: subject, body: body, key: key}
	p.calls = append(p.calls, call)
	if p.send != nil {
		return p.send(call)
	}
	p.seq++
	return appmail.ProviderReceipt{MessageID: fmt.Sprintf("followup-msg-%d", p.seq)}, nil
}

func (p *followUpProvider) setSend(fn func(followUpCall) (appmail.ProviderReceipt, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.send = fn
}

func (p *followUpProvider) snapshot() []followUpCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]followUpCall(nil), p.calls...)
}

func (p *followUpProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

type followUpFixture struct {
	db         *sql.DB
	driver     config.DatabaseDriver
	auth       *identity.Service
	owner      identity.Principal
	workspace  identity.WorkspaceID
	bookings   *catalogclients.Service
	clients    *clients.Service
	resource   ResourceID
	entry      catalog.EntryID
	provider   *followUpProvider
	queue      *jobs.Queue
	eventCount int
}

func newFollowUpFixtureSQLite(t *testing.T) *followUpFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return newFollowUpFixture(t, db, config.SQLite, true)
}

func newFollowUpFixturePostgres(t *testing.T) *followUpFixture {
	t.Helper()
	return newFollowUpFixture(t, testdb.Postgres(t), config.Postgres, true)
}

func newFollowUpFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver, configure bool) *followUpFixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "followup-owner@example.com", Password: "long-enough-password", WorkspaceName: "Studio Follow Ups"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := NewService(db, auth)
	resource, err := resources.Create(ctx, owner, boot.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	hours := make([]WorkingHours, 0, 7)
	for weekday := range 7 {
		hours = append(hours, WorkingHours{Weekday: weekday, Start: "00:00", End: "23:59"})
	}
	if err := resources.SetWorkingHours(ctx, owner, boot.WorkspaceID, resource.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, boot.WorkspaceID, "Complimentary Session", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	bookings := bookingcatalog.NewService(db, auth)
	composite := catalogclients.NewService(db, auth, bookings)
	clientService := clients.NewService(db, driver, auth, 50)
	provider := &followUpProvider{}
	queue := jobs.NewQueue(db, driver, nil)
	keys := secretbox.New(map[int][]byte{2: bytes.Repeat([]byte{0x42}, 32)}, 2)
	clientService.ConfigureEmailDispatch(provider, "https://app.example", keys, queue)
	if err := queue.Register(clients.EmailDispatchJobKind, clientService.EmailDispatchHandler()); err != nil {
		t.Fatal(err)
	}
	composite.SetEmailDispatch(clientService)
	clientService.SetFollowUpSourceChecker(composite.CheckFollowUpSourceTx)
	f := &followUpFixture{
		db: db, driver: driver, auth: auth, owner: owner, workspace: boot.WorkspaceID,
		bookings: composite, clients: clientService, resource: resource.ID, entry: entry.ID,
		provider: provider, queue: queue,
	}
	if configure {
		f.saveSettings(t, true, 0, "Thank you, {client_name}", "Thank you for visiting {workspace_name}. We hope to see you again at {session_name}.", "template-save")
	}
	return f
}

func (f *followUpFixture) saveSettings(t *testing.T, enabled bool, expected int64, subject, body, key string) clients.FollowUpSettingsView {
	t.Helper()
	view, err := f.clients.SaveFollowUpSettings(context.Background(), f.owner, f.workspace, clients.FollowUpSettingsInput{Enabled: enabled, Subject: subject, Body: body, ExpectedRevision: expected}, identity.AuditContext{RequestID: key})
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func (f *followUpFixture) newClient(t *testing.T, name, email string, promotional bool) clients.Client {
	t.Helper()
	ctx := context.Background()
	client, err := f.clients.Create(ctx, f.owner, f.workspace, clients.Input{DisplayName: name, Email: email}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.clients.AttestEmail(ctx, f.owner, f.workspace, client.ID, "Checked identity in person"); err != nil {
		t.Fatal(err)
	}
	if promotional {
		f.grantPromotional(t, client.ID)
	}
	return client
}

func (f *followUpFixture) grantPromotional(t *testing.T, clientID clients.ClientID) {
	t.Helper()
	ctx := context.Background()
	current, _, err := f.clients.CurrentCommunicationPreferences(ctx, f.owner, f.workspace, clientID)
	if err != nil {
		t.Fatal(err)
	}
	var version int64
	if event, ok := current["promotional"]; ok {
		version = event.Version
	}
	if _, err := f.clients.RecordCommunicationPreference(ctx, f.owner, f.workspace, clientID, clients.CommunicationPreferenceInput{
		Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff conversation", PolicyVersion: "v1", Wording: "May we follow up?", ExpectedVersion: version,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
}

func (f *followUpFixture) withdrawPromotional(t *testing.T, clientID clients.ClientID) {
	t.Helper()
	ctx := context.Background()
	current, _, err := f.clients.CurrentCommunicationPreferences(ctx, f.owner, f.workspace, clientID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.RecordCommunicationPreference(ctx, f.owner, f.workspace, clientID, clients.CommunicationPreferenceInput{
		Purpose: "promotional", Channel: "email", Decision: "withdrawn", Source: "Staff conversation", PolicyVersion: "v1", Wording: "Withdraw permission", ExpectedVersion: current["promotional"].Version,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
}

func (f *followUpFixture) recordAttendance(t *testing.T, client clients.ClientID, keyPrefix string) (bookingcatalog.GroupReservation, bookingcatalog.BookingID, int64) {
	t.Helper()
	ctx := context.Background()
	f.eventCount++
	base := time.Now().UTC().Add(72 * time.Hour)
	start := time.Date(base.Year(), base.Month(), base.Day(), 1, 0, 0, 0, time.UTC).
		AddDate(0, 0, (f.eventCount-1)/6).
		Add(time.Duration((f.eventCount-1)%6) * 3 * time.Hour)
	session, err := f.bookings.CreateGroupSession(ctx, f.owner, f.workspace, f.resource, f.entry, start, 5)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, session.ID, client, true, keyPrefix+"-reserve")
	if err != nil {
		t.Fatal(err)
	}
	reservationID, err := bookingcatalog.ParseGroupReservationID(reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := f.bookings.RecordGroupAttendance(ctx, f.owner, f.workspace, session.ID, reservationID, "attended", keyPrefix+"-attend")
	if err != nil {
		t.Fatal(err)
	}
	return recorded, session.ID, mustInt64(t, reservation.ID)
}

func (f *followUpFixture) schedule(t *testing.T, actor identity.Principal, clientID clients.ClientID, reservationID int64, confirmed bool) (clients.FollowUp, bool, error) {
	t.Helper()
	return f.bookings.ScheduleFollowUp(context.Background(), actor, f.workspace, clientID, catalogclients.FollowUpScheduleRequest{
		EventType: clients.FollowUpEventComplimentaryAttendance, EventID: reservationID,
		Purpose: clients.FollowUpPurposePromotional, Channel: clients.FollowUpChannelEmail,
		Template: clients.FollowUpTemplateComplimentary, Confirmed: confirmed,
	}, identity.AuditContext{RequestID: "followup-test"})
}

func (f *followUpFixture) context(t *testing.T, actor identity.Principal, clientID clients.ClientID) clients.FollowUpContext {
	t.Helper()
	contextValue, err := f.bookings.FollowUpContext(context.Background(), actor, f.workspace, clientID)
	if err != nil {
		t.Fatal(err)
	}
	return contextValue
}

func (f *followUpFixture) processNextJob(t *testing.T) int {
	t.Helper()
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `UPDATE background_jobs SET available_at = ? WHERE workspace_id = ? AND kind = ? AND status = 'pending'`), "2000-01-01T00:00:00.000000000Z", f.workspace, clients.EmailDispatchJobKind); err != nil {
		t.Fatal(err)
	}
	processed, err := f.queue.Process(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	return processed
}

func (f *followUpFixture) countRows(t *testing.T, table string, extra string, args ...any) int {
	t.Helper()
	query := `SELECT COUNT(*) FROM ` + table + ` WHERE workspace_id = ?`
	queryArgs := []any{f.workspace}
	if extra != "" {
		query += ` AND ` + extra
		queryArgs = append(queryArgs, args...)
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), database.Rebind(f.driver, query), queryArgs...).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

var followUpWithdrawalPattern = regexp.MustCompile(`https://app\.example/unsubscribe#[A-Za-z0-9_-]{43}`)

func TestComplimentaryFollowUpLifecycleSQLite(t *testing.T) {
	exerciseComplimentaryFollowUpLifecycle(t, newFollowUpFixtureSQLite(t))
}

func TestComplimentaryFollowUpLifecyclePostgres(t *testing.T) {
	exerciseComplimentaryFollowUpLifecycle(t, newFollowUpFixturePostgres(t))
}

func exerciseComplimentaryFollowUpLifecycle(t *testing.T, f *followUpFixture) {
	t.Helper()
	ctx := context.Background()
	client := f.newClient(t, "Ada Lovelace", "ada@example.com", true)
	before := f.context(t, f.owner, client.ID)
	if !before.Settings.Configured || !before.Settings.Enabled || before.Settings.Revision != 1 || before.Settings.Template != clients.FollowUpTemplateComplimentary ||
		!before.Verified || before.Consent == nil || before.Consent.Decision != "granted" || !before.Eligible || !before.CanSchedule || len(before.Events) != 0 {
		t.Fatalf("initial context = %+v", before)
	}
	_, bookingID, reservationID := f.recordAttendance(t, client.ID, "lifecycle")
	ready := f.context(t, f.owner, client.ID)
	if len(ready.Events) != 1 || ready.Events[0].EventID != fmt.Sprintf("%d", reservationID) || ready.Events[0].BookingID != bookingID.String() ||
		ready.Events[0].EventLabel != "Complimentary Session" || !ready.Events[0].CanSchedule || ready.Events[0].PreviewSubject != "Thank you, Ada Lovelace" ||
		!strings.Contains(ready.Events[0].PreviewBody, "Studio Follow Ups") || !strings.Contains(ready.Events[0].PreviewBody, "Complimentary Session") {
		t.Fatalf("ready context = %+v", ready)
	}
	expectedScheduled := ready.Events[0].AttendanceRecordedAt.Add(24 * time.Hour)
	if !ready.Events[0].ScheduledAt.Equal(expectedScheduled) {
		t.Fatalf("scheduled = %v, want %v", ready.Events[0].ScheduledAt, expectedScheduled)
	}
	for _, request := range []catalogclients.FollowUpScheduleRequest{
		{EventType: clients.FollowUpEventComplimentaryAttendance, EventID: reservationID, Purpose: clients.FollowUpPurposePromotional, Channel: clients.FollowUpChannelEmail, Template: clients.FollowUpTemplateComplimentary, Confirmed: false},
		{EventType: clients.FollowUpEventComplimentaryAttendance, EventID: reservationID, Purpose: clients.FollowUpPurposePromotional, Channel: clients.FollowUpChannelEmail, Template: "other-template", Confirmed: true},
		{EventType: clients.FollowUpEventComplimentaryAttendance, EventID: reservationID, Purpose: "operational", Channel: clients.FollowUpChannelEmail, Template: clients.FollowUpTemplateComplimentary, Confirmed: true},
	} {
		if _, _, err := f.bookings.ScheduleFollowUp(ctx, f.owner, f.workspace, client.ID, request, identity.AuditContext{}); !errors.Is(err, clients.ErrInvalidInput) {
			t.Fatalf("invalid schedule %+v = %v", request, err)
		}
	}
	if f.countRows(t, "client_follow_ups", "") != 0 {
		t.Fatal("invalid schedule created follow-up rows")
	}
	followUp, created, err := f.schedule(t, f.owner, client.ID, reservationID, true)
	if err != nil || !created || followUp.ID == "" || followUp.Status != "pending" || !followUp.CanCancel ||
		followUp.Subject != "Thank you, Ada Lovelace" || !strings.Contains(followUp.Body, "Studio Follow Ups") ||
		followUp.RecipientAddress != "ada@example.com" || followUp.BookingID != bookingID.String() ||
		followUp.Purpose != clients.FollowUpPurposePromotional || followUp.Channel != clients.FollowUpChannelEmail ||
		followUp.Template != clients.FollowUpTemplateComplimentary || followUp.TemplateRevision != 1 ||
		!followUp.ScheduledAt.Equal(expectedScheduled) {
		t.Fatalf("schedule = %+v, created %v, err %v", followUp, created, err)
	}
	if f.countRows(t, "client_follow_ups", "") != 1 || f.countRows(t, "client_email_dispatches", "source_type = 'client_follow_up'") != 1 ||
		f.countRows(t, "background_jobs", "kind = ?", clients.EmailDispatchJobKind) != 1 {
		t.Fatalf("rows after schedule: followups=%d dispatches=%d jobs=%d",
			f.countRows(t, "client_follow_ups", ""), f.countRows(t, "client_email_dispatches", "source_type = 'client_follow_up'"), f.countRows(t, "background_jobs", "kind = ?", clients.EmailDispatchJobKind))
	}
	var availableAt string
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.driver, `SELECT available_at FROM background_jobs WHERE workspace_id = ? AND kind = ?`), f.workspace, clients.EmailDispatchJobKind).Scan(&availableAt); err != nil {
		t.Fatal(err)
	}
	due, err := time.Parse(time.RFC3339Nano, availableAt)
	if err != nil || !due.Equal(expectedScheduled) {
		t.Fatalf("job available_at = %q (%v), want %v", availableAt, err, expectedScheduled)
	}
	replay, replayCreated, err := f.schedule(t, f.owner, client.ID, reservationID, true)
	if err != nil || replayCreated || replay.ID != followUp.ID || replay.Status != "pending" {
		t.Fatalf("replay = %+v, created %v, err %v", replay, replayCreated, err)
	}
	if f.countRows(t, "client_follow_ups", "") != 1 || f.countRows(t, "background_jobs", "kind = ?", clients.EmailDispatchJobKind) != 1 {
		t.Fatal("replay created duplicate rows or jobs")
	}
	afterSchedule := f.context(t, f.owner, client.ID)
	if len(afterSchedule.FollowUps) != 1 || afterSchedule.FollowUps[0].Status != "pending" || !afterSchedule.FollowUps[0].CanCancel || len(afterSchedule.Events) != 1 || afterSchedule.Events[0].CanSchedule || afterSchedule.Events[0].ExistingFollowUpID != followUp.ID {
		t.Fatalf("context after schedule = %+v", afterSchedule)
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed jobs = %d", processed)
	}
	calls := f.provider.snapshot()
	if len(calls) != 1 || calls[0].recipient != "ada@example.com" || calls[0].subject != "Thank you, Ada Lovelace" || calls[0].key == "" || !strings.Contains(calls[0].body, "Studio Follow Ups") || !followUpWithdrawalPattern.MatchString(calls[0].body) {
		t.Fatalf("provider calls = %+v", calls)
	}
	var dispatchStatus, idempotency, providerMessage string
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.driver, `SELECT status, idempotency_key, provider_message_id FROM client_email_dispatches WHERE workspace_id = ? AND source_type = 'client_follow_up'`), f.workspace).Scan(&dispatchStatus, &idempotency, &providerMessage); err != nil {
		t.Fatal(err)
	}
	if dispatchStatus != clients.EmailDispatchStatusAccepted || idempotency == "" || providerMessage == "" {
		t.Fatalf("dispatch after send = %s key=%q provider=%q", dispatchStatus, idempotency, providerMessage)
	}
	accepted := f.context(t, f.owner, client.ID)
	if accepted.FollowUps[0].Status != clients.EmailDispatchStatusAccepted || accepted.FollowUps[0].Reason != "" || accepted.FollowUps[0].CanCancel || accepted.FollowUps[0].AttemptCount != 1 {
		t.Fatalf("accepted context = %+v", accepted.FollowUps[0])
	}
	if err := f.clients.RecordEmailDispatchDelivery(ctx, f.workspace, providerMessage, "followup-delivered-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := f.clients.RecordEmailDispatchDelivery(ctx, f.workspace, providerMessage, "followup-delivered-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	delivered := f.context(t, f.owner, client.ID)
	if delivered.FollowUps[0].Status != clients.EmailDispatchStatusDelivered || f.countRows(t, "client_email_dispatch_events", "provider_event_id = 'followup-delivered-1'") != 1 {
		t.Fatalf("delivered context = %+v", delivered.FollowUps[0])
	}
	replayAfterDelivery, created, err := f.schedule(t, f.owner, client.ID, reservationID, true)
	if err != nil || created || replayAfterDelivery.ID != followUp.ID || replayAfterDelivery.Status != clients.EmailDispatchStatusDelivered {
		t.Fatalf("replay after delivery = %+v created=%v err=%v", replayAfterDelivery, created, err)
	}
	if f.provider.count() != 1 || f.countRows(t, "client_follow_ups", "") != 1 {
		t.Fatal("replay after delivery duplicated work")
	}

	// A second eligible event can be scheduled and canceled before delivery.
	secondClient := f.newClient(t, "Grace Hopper", "grace@example.com", true)
	_, _, secondReservationID := f.recordAttendance(t, secondClient.ID, "cancel")
	second, created, err := f.schedule(t, f.owner, secondClient.ID, secondReservationID, true)
	if err != nil || !created || second.Status != "pending" {
		t.Fatalf("second schedule = %+v created=%v err=%v", second, created, err)
	}
	canceled, err := f.bookings.CancelFollowUp(ctx, f.owner, f.workspace, secondClient.ID, mustInt64(t, second.ID), identity.AuditContext{RequestID: "cancel"})
	if err != nil || canceled.Status != "canceled" || canceled.Reason != "canceled-by-staff" || canceled.CanCancel || canceled.CanceledAt == nil {
		t.Fatalf("cancel = %+v, err %v", canceled, err)
	}
	canceledAgain, err := f.bookings.CancelFollowUp(ctx, f.owner, f.workspace, secondClient.ID, mustInt64(t, second.ID), identity.AuditContext{})
	if err != nil || canceledAgain.Status != "canceled" {
		t.Fatalf("cancel replay = %+v, err %v", canceledAgain, err)
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed canceled job = %d", processed)
	}
	if f.provider.count() != 1 {
		t.Fatalf("canceled follow-up called provider: %d", f.provider.count())
	}
	if replayed, created, err := f.schedule(t, f.owner, secondClient.ID, secondReservationID, true); err != nil || created || replayed.Status != "canceled" {
		t.Fatalf("schedule after cancel revived work: %+v created=%v err=%v", replayed, created, err)
	}
	if f.countRows(t, "client_follow_ups", "client_id = ?", secondClient.ID) != 1 || f.countRows(t, "background_jobs", "kind = ?", clients.EmailDispatchJobKind) != 2 {
		t.Fatal("cancel/replay created duplicate work")
	}
}

func TestComplimentaryFollowUpSettingsSQLite(t *testing.T) {
	exerciseFollowUpSettings(t, newFollowUpFixtureSQLite(t))
}

func TestComplimentaryFollowUpSettingsPostgres(t *testing.T) {
	exerciseFollowUpSettings(t, newFollowUpFixturePostgres(t))
}

func exerciseFollowUpSettings(t *testing.T, f *followUpFixture) {
	t.Helper()
	ctx := context.Background()
	// The fixture already saved enabled template revision 1.
	if _, err := f.clients.SaveFollowUpSettings(ctx, f.owner, f.workspace, clients.FollowUpSettingsInput{Enabled: true, Subject: "", Body: "", ExpectedRevision: 1}, identity.AuditContext{}); !errors.Is(err, clients.ErrFollowUpSettingsInvalid) {
		t.Fatalf("empty enabled template = %v", err)
	}
	if _, err := f.clients.SaveFollowUpSettings(ctx, f.owner, f.workspace, clients.FollowUpSettingsInput{Enabled: true, Subject: strings.Repeat("s", 201), Body: "Body", ExpectedRevision: 1}, identity.AuditContext{}); !errors.Is(err, clients.ErrFollowUpSettingsInvalid) {
		t.Fatalf("long subject = %v", err)
	}
	if _, err := f.clients.SaveFollowUpSettings(ctx, f.owner, f.workspace, clients.FollowUpSettingsInput{Enabled: true, Subject: "Subject", Body: "Body", ExpectedRevision: 99}, identity.AuditContext{}); !errors.Is(err, clients.ErrFollowUpSettingsConflict) {
		t.Fatalf("stale save = %v", err)
	}
	view := f.saveSettings(t, true, 1, "Hello {client_name}", "Updated body for {session_name}", "template-update")
	if view.Settings.Revision != 2 || view.Settings.Subject != "Hello {client_name}" {
		t.Fatalf("updated settings = %+v", view)
	}
	client := f.newClient(t, "Pending Client", "pending-settings@example.com", true)
	_, _, reservationID := f.recordAttendance(t, client.ID, "settings")
	followUp, created, err := f.schedule(t, f.owner, client.ID, reservationID, true)
	if err != nil || !created || followUp.TemplateRevision != 2 {
		t.Fatalf("schedule = %+v created=%v err=%v", followUp, created, err)
	}
	// Changing the approved template suppresses pending work.
	changed := f.saveSettings(t, true, 2, "New subject", "New body", "template-change")
	if changed.Settings.Revision != 3 {
		t.Fatalf("template change = %+v", changed)
	}
	afterChange := f.context(t, f.owner, client.ID)
	if afterChange.FollowUps[0].Status != "suppressed" || afterChange.FollowUps[0].Reason != "template-changed" {
		t.Fatalf("template change follow-up = %+v", afterChange.FollowUps[0])
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed suppressed job = %d", processed)
	}
	if f.provider.count() != 0 {
		t.Fatalf("template-changed follow-up called provider %d times", f.provider.count())
	}
	// Disabling suppresses pending work from another event and blocks new scheduling.
	clientTwo := f.newClient(t, "Disabled Client", "disabled@example.com", true)
	_, _, reservationTwo := f.recordAttendance(t, clientTwo.ID, "settings-two")
	second, created, err := f.schedule(t, f.owner, clientTwo.ID, reservationTwo, true)
	if err != nil || !created || second.Status != "pending" {
		t.Fatalf("second schedule = %+v created=%v err=%v", second, created, err)
	}
	disabled := f.saveSettings(t, false, 3, "New subject", "New body", "disable")
	if disabled.Settings.Enabled || disabled.Settings.Revision != 4 {
		t.Fatalf("disable = %+v", disabled)
	}
	afterDisable := f.context(t, f.owner, clientTwo.ID)
	if afterDisable.FollowUps[0].Status != "suppressed" || afterDisable.FollowUps[0].Reason != "follow-ups-disabled" || afterDisable.EligibilityReason != "follow-ups-disabled" || afterDisable.CanSchedule {
		t.Fatalf("context after disable = %+v", afterDisable)
	}
	clientThree := f.newClient(t, "Blocked Client", "blocked@example.com", true)
	_, _, reservationThree := f.recordAttendance(t, clientThree.ID, "settings-three")
	if _, _, err := f.schedule(t, f.owner, clientThree.ID, reservationThree, true); !errors.Is(err, clients.ErrFollowUpBlocked) {
		t.Fatalf("disabled schedule = %v", err)
	}
	var blocked *clients.FollowUpBlockedError
	if _, _, err := f.schedule(t, f.owner, clientThree.ID, reservationThree, true); !errors.As(err, &blocked) || blocked.Reason != "follow-ups-disabled" {
		t.Fatalf("disabled reason = %v", err)
	}
	// Non-owner staff cannot change workspace settings.
	staffUser, err := f.addStaff(t, "settings-staff@example.com", `[{"Permission":"clients:read"},{"Permission":"client_followups:read","Conditions":["created_by_current_member"]}]`)
	if err != nil {
		t.Fatal(err)
	}
	staff, err := f.auth.Authorize(ctx, staffUser, f.workspace, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.SaveFollowUpSettings(ctx, staff, f.workspace, clients.FollowUpSettingsInput{Enabled: true, Subject: "x", Body: "y", ExpectedRevision: 4}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("staff save settings = %v", err)
	}
}

func (f *followUpFixture) addStaff(t *testing.T, email, grants string) (identity.UserID, error) {
	t.Helper()
	ctx := context.Background()
	roleID := "role-" + strings.Split(email, "@")[0]
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', ?)`), f.workspace, roleID, roleID, grants); err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.driver, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`), email, "2026-01-01T00:00:00Z").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`), f.workspace, userID, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, ? FROM workspace_members WHERE workspace_id = ? AND user_id = ?`), roleID, f.workspace, userID); err != nil {
		t.Fatal(err)
	}
	return userID, nil
}

func TestComplimentaryFollowUpSuppressionSQLite(t *testing.T) {
	exerciseComplimentaryFollowUpSuppression(t, newFollowUpFixtureSQLite(t))
}

func TestComplimentaryFollowUpSuppressionPostgres(t *testing.T) {
	exerciseComplimentaryFollowUpSuppression(t, newFollowUpFixturePostgres(t))
}

func exerciseComplimentaryFollowUpSuppression(t *testing.T, f *followUpFixture) {
	t.Helper()
	ctx := context.Background()

	// Promotional withdrawal suppresses pending work; re-grant does not revive it.
	withdrawn := f.newClient(t, "Withdraw Client", "withdraw@example.com", true)
	_, _, withdrawnReservation := f.recordAttendance(t, withdrawn.ID, "withdraw")
	withdrawnFollowUp, created, err := f.schedule(t, f.owner, withdrawn.ID, withdrawnReservation, true)
	if err != nil || !created {
		t.Fatalf("withdraw schedule = %+v created=%v err=%v", withdrawnFollowUp, created, err)
	}
	f.withdrawPromotional(t, withdrawn.ID)
	if got := f.context(t, f.owner, withdrawn.ID).FollowUps[0]; got.Status != "suppressed" || got.Reason != "withdrawn" {
		t.Fatalf("withdrawn follow-up = %+v", got)
	}
	f.grantPromotional(t, withdrawn.ID)
	if got := f.context(t, f.owner, withdrawn.ID).FollowUps[0]; got.Status != "suppressed" {
		t.Fatalf("re-grant revived follow-up: %+v", got)
	}
	if replayed, created, err := f.schedule(t, f.owner, withdrawn.ID, withdrawnReservation, true); err != nil || created || replayed.ID != withdrawnFollowUp.ID || replayed.Status != "suppressed" {
		t.Fatalf("schedule after re-grant = %+v created=%v err=%v", replayed, created, err)
	}
	if f.processNextJob(t) != 1 || f.provider.count() != 0 {
		t.Fatalf("withdrawn provider calls = %d", f.provider.count())
	}

	// An address change suppresses pending work and the old snapshot cannot send.
	changedAddress := f.newClient(t, "Address Client", "address-old@example.com", true)
	_, _, addressReservation := f.recordAttendance(t, changedAddress.ID, "address")
	if _, created, err := f.schedule(t, f.owner, changedAddress.ID, addressReservation, true); err != nil || !created {
		t.Fatalf("address schedule = %v", err)
	}
	newEmail := "address-new@example.com"
	if _, err := f.clients.Update(ctx, f.owner, f.workspace, changedAddress.ID, changedAddress.Version, clients.UpdateInput{Email: &newEmail}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got := f.context(t, f.owner, changedAddress.ID).FollowUps[0]; got.Status != "suppressed" || got.Reason != "address-changed" {
		t.Fatalf("address follow-up = %+v", got)
	}
	if f.processNextJob(t) != 1 || f.provider.count() != 0 {
		t.Fatalf("address provider calls = %d", f.provider.count())
	}

	// Attendance correction suppresses pending work; correcting back does not revive it.
	corrected := f.newClient(t, "Attendance Client", "attendance@example.com", true)
	recorded, attendanceBookingID, attendanceReservation := f.recordAttendance(t, corrected.ID, "attendance")
	reservationID := mustParseReservationID(t, recorded.ID)
	firstEventID := recorded.AttendanceEvents[len(recorded.AttendanceEvents)-1].ID
	if _, created, err := f.schedule(t, f.owner, corrected.ID, attendanceReservation, true); err != nil || !created {
		t.Fatalf("attendance schedule = %v", err)
	}
	absent, err := f.bookings.CorrectGroupAttendance(ctx, f.owner, f.workspace, attendanceBookingID, reservationID, "absent", "Corrected attendance", "attendance-correct-absent", firstEventID)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.context(t, f.owner, corrected.ID).FollowUps[0]; got.Status != "suppressed" || got.Reason != "attendance-changed" {
		t.Fatalf("attendance follow-up = %+v", got)
	}
	absentEventID := absent.AttendanceEvents[len(absent.AttendanceEvents)-1].ID
	if _, err := f.bookings.CorrectGroupAttendance(ctx, f.owner, f.workspace, attendanceBookingID, reservationID, "attended", "Restored attendance", "attendance-correct-attended", absentEventID); err != nil {
		t.Fatal(err)
	}
	afterRestore := f.context(t, f.owner, corrected.ID)
	if len(afterRestore.FollowUps) != 1 || afterRestore.FollowUps[0].Status != "suppressed" || len(afterRestore.Events) != 1 || afterRestore.Events[0].CanSchedule || afterRestore.Events[0].ExistingFollowUpID != afterRestore.FollowUps[0].ID {
		t.Fatalf("restored context = %+v", afterRestore)
	}
	if replayed, created, err := f.schedule(t, f.owner, corrected.ID, attendanceReservation, true); err != nil || created || replayed.Status != "suppressed" {
		t.Fatalf("schedule after attendance restore = %+v created=%v err=%v", replayed, created, err)
	}
	if f.processNextJob(t) != 1 || f.provider.count() != 0 {
		t.Fatalf("attendance provider calls = %d", f.provider.count())
	}

	// A booking time change blocks provider delivery at the source check.
	bookingChanged := f.newClient(t, "Booking Client", "booking@example.com", true)
	_, bookingChangedID, bookingReservation := f.recordAttendance(t, bookingChanged.ID, "booking")
	if _, created, err := f.schedule(t, f.owner, bookingChanged.ID, bookingReservation, true); err != nil || !created {
		t.Fatalf("booking schedule = %v", err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `UPDATE scheduling_bookings SET starts_at = ?, ends_at = ? WHERE workspace_id = ? AND id = ?`),
		time.Now().UTC().Add(200*time.Hour).Format("2006-01-02T15:04:05.000000000Z"), time.Now().UTC().Add(201*time.Hour).Format("2006-01-02T15:04:05.000000000Z"),
		f.workspace, int64(bookingChangedID)); err != nil {
		t.Fatal(err)
	}
	if f.processNextJob(t) != 1 || f.provider.count() != 0 {
		t.Fatalf("booking-changed provider calls = %d", f.provider.count())
	}
	if got := f.context(t, f.owner, bookingChanged.ID).FollowUps[0]; got.Status != "suppressed" || got.Reason != "booking-changed" {
		t.Fatalf("booking-changed follow-up = %+v", got)
	}

	// Losing the scheduling permission suppresses pending work without a provider call.
	authorityClient := f.newClient(t, "Authority Client", "authority@example.com", true)
	_, _, authorityReservation := f.recordAttendance(t, authorityClient.ID, "authority")
	staffID, err := f.addStaff(t, "authority-staff@example.com", `[
		{"Permission":"clients:read","Conditions":["created_by_current_member"]},
		{"Permission":"communication_preferences:read","Conditions":["created_by_current_member"]},
		{"Permission":"communication_preferences:create","Conditions":["created_by_current_member"]},
		{"Permission":"client_followups:read","Conditions":["created_by_current_member"]},
		{"Permission":"client_followups:create","Conditions":["created_by_current_member"]},
		{"Permission":"client_followups:cancel","Conditions":["created_by_current_member"]}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `UPDATE clients SET created_by_user_id = ? WHERE workspace_id = ? AND id = ?`), staffID, f.workspace, authorityClient.ID); err != nil {
		t.Fatal(err)
	}
	staff := identity.Principal{UserID: staffID, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, created, err := f.schedule(t, staff, authorityClient.ID, authorityReservation, true); err != nil || !created {
		t.Fatalf("staff schedule = %v", err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = ? AND id = 'role-authority-staff'`), f.workspace); err != nil {
		t.Fatal(err)
	}
	if f.processNextJob(t) != 1 || f.provider.count() != 0 {
		t.Fatalf("revoked authority provider calls = %d", f.provider.count())
	}
	if got := f.context(t, f.owner, authorityClient.ID).FollowUps[0]; got.Status != "suppressed" || got.Reason != "authority-revoked" {
		t.Fatalf("authority follow-up = %+v", got)
	}
}

func TestComplimentaryFollowUpRetryAndReconciliationSQLite(t *testing.T) {
	exerciseComplimentaryFollowUpRetry(t, newFollowUpFixtureSQLite(t))
}

func TestComplimentaryFollowUpRetryAndReconciliationPostgres(t *testing.T) {
	exerciseComplimentaryFollowUpRetry(t, newFollowUpFixturePostgres(t))
}

func exerciseComplimentaryFollowUpRetry(t *testing.T, f *followUpFixture) {
	t.Helper()
	ctx := context.Background()
	client := f.newClient(t, "Retry Client", "retry@example.com", true)
	_, _, reservationID := f.recordAttendance(t, client.ID, "retry")
	followUp, created, err := f.schedule(t, f.owner, client.ID, reservationID, true)
	if err != nil || !created {
		t.Fatalf("retry schedule = %+v created=%v err=%v", followUp, created, err)
	}
	attempts := 0
	f.provider.setSend(func(call followUpCall) (appmail.ProviderReceipt, error) {
		attempts++
		if attempts == 1 {
			return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
		}
		return appmail.ProviderReceipt{MessageID: "retry-msg"}, nil
	})
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed failed job = %d", processed)
	}
	calls := f.provider.snapshot()
	if len(calls) != 1 || calls[0].key == "" {
		t.Fatalf("first failed call = %+v", calls)
	}
	failed := f.context(t, f.owner, client.ID).FollowUps[0]
	if failed.Status != "failed" || failed.Reason != "provider-rejected" || failed.AttemptCount != 1 || !failed.CanCancel {
		t.Fatalf("failed follow-up = %+v", failed)
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed retry job = %d", processed)
	}
	calls = f.provider.snapshot()
	if len(calls) != 2 || calls[0].key != calls[1].key {
		t.Fatalf("retry keys = %+v", calls)
	}
	accepted := f.context(t, f.owner, client.ID).FollowUps[0]
	if accepted.Status != "accepted" || accepted.AttemptCount != 2 || f.countRows(t, "client_email_dispatches", "source_type = 'client_follow_up'") != 1 {
		t.Fatalf("accepted follow-up = %+v", accepted)
	}

	// An unknown outcome retries the same key within 24 hours.
	unknownClient := f.newClient(t, "Unknown Client", "unknown@example.com", true)
	_, _, unknownReservation := f.recordAttendance(t, unknownClient.ID, "unknown")
	if _, created, err := f.schedule(t, f.owner, unknownClient.ID, unknownReservation, true); err != nil || !created {
		t.Fatalf("unknown schedule = %v", err)
	}
	unknownAttempts := 0
	f.provider.setSend(func(call followUpCall) (appmail.ProviderReceipt, error) {
		unknownAttempts++
		if unknownAttempts == 1 {
			return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
		}
		return appmail.ProviderReceipt{MessageID: "unknown-msg"}, nil
	})
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed unknown job = %d", processed)
	}
	beforeUnknown := len(f.provider.snapshot())
	unknown := f.context(t, f.owner, unknownClient.ID).FollowUps[0]
	if unknown.Status != "unknown" || unknown.Reason != "provider-outcome-unknown" || unknown.CanCancel {
		t.Fatalf("unknown follow-up = %+v", unknown)
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed unknown retry job = %d", processed)
	}
	calls = f.provider.snapshot()
	if len(calls) != beforeUnknown+1 || calls[beforeUnknown-1].key != calls[beforeUnknown].key {
		t.Fatalf("unknown retry calls = %+v", calls)
	}
	if got := f.context(t, f.owner, unknownClient.ID).FollowUps[0]; got.Status != "accepted" {
		t.Fatalf("unknown retry result = %+v", got)
	}

	// An ambiguous outcome outside 24 hours requires reconciliation, not another send.
	expiredClient := f.newClient(t, "Expired Client", "expired@example.com", true)
	_, _, expiredReservation := f.recordAttendance(t, expiredClient.ID, "expired")
	if _, created, err := f.schedule(t, f.owner, expiredClient.ID, expiredReservation, true); err != nil || !created {
		t.Fatalf("expired schedule = %v", err)
	}
	expiredAttempts := 0
	f.provider.setSend(func(call followUpCall) (appmail.ProviderReceipt, error) {
		expiredAttempts++
		return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
	})
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed expired job = %d", processed)
	}
	beforeExpired := len(f.provider.snapshot())
	oldAttempt := time.Now().UTC().Add(-25 * time.Hour).Format("2006-01-02T15:04:05.000000000Z")
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.driver, `UPDATE client_email_dispatches SET first_attempt_at = ? WHERE workspace_id = ? AND client_id = ? AND source_type = 'client_follow_up'`), oldAttempt, f.workspace, expiredClient.ID); err != nil {
		t.Fatal(err)
	}
	if processed := f.processNextJob(t); processed != 1 {
		t.Fatalf("processed expired retry job = %d", processed)
	}
	if len(f.provider.snapshot()) != beforeExpired {
		t.Fatal("expired unknown outcome called provider again")
	}
	if got := f.context(t, f.owner, expiredClient.ID).FollowUps[0]; got.Status != "reconciliation" || got.Reason != "retry-window-expired" || got.CanCancel {
		t.Fatalf("expired follow-up = %+v", got)
	}
}

func TestComplimentaryFollowUpRaceSQLite(t *testing.T) {
	exerciseComplimentaryFollowUpRace(t, newFollowUpFixtureSQLite(t))
}

func TestComplimentaryFollowUpRacePostgres(t *testing.T) {
	exerciseComplimentaryFollowUpRace(t, newFollowUpFixturePostgres(t))
}

func exerciseComplimentaryFollowUpRace(t *testing.T, f *followUpFixture) {
	t.Helper()
	client := f.newClient(t, "Race Client", "race@example.com", true)
	_, _, reservationID := f.recordAttendance(t, client.ID, "race")
	var wait sync.WaitGroup
	results := make(chan operationResult, 2)
	gate := make(chan struct{})
	wait.Add(2)
	for range 2 {
		go func() {
			defer wait.Done()
			<-gate
			followUp, created, err := f.schedule(t, f.owner, client.ID, reservationID, true)
			results <- operationResult{id: followUp.ID, created: created, err: err}
		}()
	}
	close(gate)
	wait.Wait()
	close(results)
	createdCount, ids := 0, map[string]bool{}
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent schedule = %v", result.err)
		}
		if result.created {
			createdCount++
		}
		ids[result.id] = true
	}
	if createdCount != 1 || len(ids) != 1 || f.countRows(t, "client_follow_ups", "client_id = ?", client.ID) != 1 || f.countRows(t, "background_jobs", "kind = ?", clients.EmailDispatchJobKind) != 1 {
		t.Fatalf("concurrent schedule created=%d ids=%v", createdCount, ids)
	}
}

type operationResult struct {
	id      string
	created bool
	err     error
}
