package scheduling

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type groupReminderFixture struct {
	db          *sql.DB
	driver      config.DatabaseDriver
	auth        *identity.Service
	owner       identity.Principal
	workspace   identity.WorkspaceID
	bookings    *catalogclients.Service
	clients     *clients.Service
	resource    ResourceID
	entry       catalog.EntryID
	client      clients.Client
	clientTwo   clients.Client
	clientThree clients.Client
	clientFour  clients.Client
	start       time.Time
	session     BookingID
	reservation string
}

func newGroupReminderSQLite(t *testing.T) *groupReminderFixture {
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
	return newGroupReminderFixture(t, db, config.SQLite)
}

func newGroupReminderPostgres(t *testing.T) *groupReminderFixture {
	t.Helper()
	return newGroupReminderFixture(t, testdb.Postgres(t), config.Postgres)
}

func newGroupReminderFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver) *groupReminderFixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "group-reminder@example.com", Password: "long-enough-password", WorkspaceName: "Group reminders"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspace := boot.WorkspaceID
	seedOperationalEmailApproval(t, db, driver, boot.UserID, workspace)
	actor, err := auth.Authorize(ctx, boot.UserID, workspace, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := NewService(db, auth)
	resource, err := resources.Create(ctx, actor, workspace, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	hours := make([]WorkingHours, 0, 7)
	for weekday := range 7 {
		hours = append(hours, WorkingHours{Weekday: weekday, Start: "00:00", End: "23:59"})
	}
	if err := resources.SetWorkingHours(ctx, actor, workspace, resource.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, workspace, "Session", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	bookings := bookingcatalog.NewService(db, auth)
	composite := catalogclients.NewService(db, auth, bookings)
	clientService := clients.NewService(db, driver, auth, 50)
	composite.SetEmailDispatch(clientService)
	token, err := auth.CreateAPIToken(ctx, actor, "group-reminders", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := composite.SetReminderAuthority(ctx, actor, workspace, boot.UserID, token.ID); err != nil {
		t.Fatal(err)
	}
	makeClient := func(name string) clients.Client {
		client, err := clientService.Create(ctx, actor, workspace, clients.Input{DisplayName: name, Email: strings.ToLower(strings.ReplaceAll(name, " ", "-")) + "@example.com"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		seedReminderConsent(t, ctx, clientService, actor, workspace, client.ID)
		return client
	}
	f := &groupReminderFixture{
		db: db, driver: driver, auth: auth, owner: actor, workspace: workspace,
		bookings: composite, clients: clientService, resource: resource.ID, entry: entry.ID,
		client: makeClient("Client One"), clientTwo: makeClient("Client Two"),
		clientThree: makeClient("Client Three"), clientFour: makeClient("Client Four"),
	}
	day := time.Now().UTC().Add(72 * time.Hour)
	f.start = time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	session, err := composite.CreateGroupSession(ctx, actor, workspace, f.resource, f.entry, f.start, 5)
	if err != nil {
		t.Fatal(err)
	}
	f.session = session.ID
	reservation, err := composite.ReserveGroupSession(ctx, actor, workspace, session.ID, f.client.ID, false, "group-reminder-reserve")
	if err != nil {
		t.Fatal(err)
	}
	f.reservation = reservation.ID
	return f
}

type groupReminderJob struct {
	id      int64
	payload string
	status  string
	due     string
}

func readGroupReminderJob(t *testing.T, db *sql.DB, reservationID string) groupReminderJob {
	t.Helper()
	var job groupReminderJob
	if err := db.QueryRow(`SELECT id, payload, status, available_at FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.GroupReservationReminderKind, reservationID).Scan(&job.id, &job.payload, &job.status, &job.due); err != nil {
		t.Fatal(err)
	}
	return job
}

func parseGroupReminderPayload(t *testing.T, payload string) notifications.GroupReservationReminder {
	t.Helper()
	var reminder notifications.GroupReservationReminder
	if err := json.Unmarshal([]byte(payload), &reminder); err != nil {
		t.Fatal(err)
	}
	return reminder
}

func runGroupReminderJob(t *testing.T, f *groupReminderFixture, job groupReminderJob, lease string, sender mail.Sender) error {
	t.Helper()
	if _, err := f.db.Exec(`UPDATE background_jobs SET status = 'running', lease_token = $1 WHERE id = $2`, lease, job.id); err != nil {
		t.Fatal(err)
	}
	return f.bookings.GroupReservationReminderHandler(sender)(context.Background(), jobs.Job{
		ID: job.id, WorkspaceID: f.workspace, Payload: job.payload, LeaseToken: lease, AttemptCount: 1,
	})
}

func TestGroupReservationRemindersSQLite(t *testing.T) {
	testGroupReservationReminders(t, newGroupReminderSQLite(t))
}
func TestGroupReservationRemindersPostgres(t *testing.T) {
	testGroupReservationReminders(t, newGroupReminderPostgres(t))
}

func testGroupReservationReminders(t *testing.T, f *groupReminderFixture) {
	t.Helper()
	ctx := context.Background()
	job := readGroupReminderJob(t, f.db, f.reservation)
	if job.status != "pending" {
		t.Fatalf("initial reminder status = %q", job.status)
	}
	payload := parseGroupReminderPayload(t, job.payload)
	if !payload.Start.Equal(f.start) || payload.ReservationID == 0 {
		t.Fatalf("initial reminder payload = %+v", payload)
	}
	expectedDue := f.start.Add(-24 * time.Hour)
	due, err := time.Parse(time.RFC3339Nano, job.due)
	if err != nil || !due.Equal(expectedDue) {
		t.Fatalf("initial due = %v, %v; want %v", due, err, expectedDue)
	}

	// Moving the session replaces the pending reminder atomically and keeps one job.
	movedStart := f.start.Add(2 * time.Hour)
	version := int64(2) // created at 1, reservation bumped to 2
	moved, err := f.bookings.MoveGroupSession(ctx, f.owner, f.workspace, f.session, f.resource, movedStart, version, "group-reminder-move")
	if err != nil {
		t.Fatal(err)
	}
	if moved.Version != version+1 {
		t.Fatalf("moved version = %d", moved.Version)
	}
	oldJob := job
	job = readGroupReminderJob(t, f.db, f.reservation)
	payload = parseGroupReminderPayload(t, job.payload)
	if job.status != "pending" || !payload.Start.Equal(movedStart) || payload.ReservationID == 0 {
		t.Fatalf("moved reminder = %+v", job)
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.GroupReservationReminderKind, f.reservation).Scan(&count); err != nil || count != 1 {
		t.Fatalf("reminder job count = %d, %v", count, err)
	}
	// A stale worker holding the old payload and lease cannot send.
	sender := &recordingReminderSender{}
	if err := f.bookings.GroupReservationReminderHandler(sender)(ctx, jobs.Job{ID: oldJob.id, WorkspaceID: f.workspace, Payload: oldJob.payload, LeaseToken: "stale-lease", AttemptCount: 1}); err != nil || sender.calls != 0 {
		t.Fatalf("stale reminder send calls=%d err=%v", sender.calls, err)
	}
	if err := runGroupReminderJob(t, f, oldJob, "current-lease", sender); err != nil || sender.calls != 0 {
		t.Fatalf("stale payload with current lease calls=%d err=%v", sender.calls, err)
	}
	job = readGroupReminderJob(t, f.db, f.reservation)
	// Current reminder sends through the verified consent-aware boundary.
	if err := runGroupReminderJob(t, f, job, "lease-one", sender); err != nil || sender.calls != 1 {
		t.Fatalf("sent reminder calls=%d err=%v", sender.calls, err)
	}
	if sender.recipient != f.client.Email || !strings.Contains(sender.lastBody, movedStart.UTC().Format(time.RFC3339)) {
		t.Fatalf("reminder recipient=%q body=%q", sender.recipient, sender.lastBody)
	}
	var dispatchStatus, sourceType string
	var sourceID int64
	if err := f.db.QueryRow(`SELECT status, source_type, source_id FROM client_email_dispatches WHERE workspace_id = $1 AND source_type = 'group-reservation' ORDER BY id DESC LIMIT 1`, f.workspace).Scan(&dispatchStatus, &sourceType, &sourceID); err != nil {
		t.Fatal(err)
	}
	if dispatchStatus != clients.EmailDispatchStatusAccepted || sourceType != "group-reservation" || sourceID != mustInt64(t, f.reservation) {
		t.Fatalf("dispatch = %s %s %d", dispatchStatus, sourceType, sourceID)
	}
	var auditCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = $1 AND event_type = 'group_reservation.reminder_sent' AND outcome = 'success'`, f.workspace).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("reminder audit = %d %v", auditCount, err)
	}
	// Moving again after acceptance schedules a fresh reminder for the new time.
	finalStart := f.start.Add(3 * time.Hour)
	if _, err := f.bookings.MoveGroupSession(ctx, f.owner, f.workspace, f.session, f.resource, finalStart, moved.Version, "group-reminder-move-two"); err != nil {
		t.Fatal(err)
	}
	job = readGroupReminderJob(t, f.db, f.reservation)
	if job.status != "pending" || !parseGroupReminderPayload(t, job.payload).Start.Equal(finalStart) {
		t.Fatalf("second move reminder = %+v", job)
	}
	if err := runGroupReminderJob(t, f, job, "lease-two", sender); err != nil || sender.calls != 2 {
		t.Fatalf("second reminder calls=%d err=%v", sender.calls, err)
	}
	// Cancelling the reservation removes any pending reminder.
	if _, err := f.bookings.CancelGroupReservation(ctx, f.owner, f.workspace, f.session, mustParseReservationID(t, f.reservation), "group-reminder-cancel"); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE kind = $1 AND deduplication_key = $2 AND status IN ('pending','running')`, notifications.GroupReservationReminderKind, f.reservation).Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending reminder after cancel = %d, %v", count, err)
	}

	// Moving a reservation to another session replaces its reminder time.
	targetStart := f.start.Add(5 * time.Hour)
	target, err := f.bookings.CreateGroupSession(ctx, f.owner, f.workspace, f.resource, f.entry, targetStart, 4)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, f.session, f.clientTwo.ID, false, "group-reminder-reserve-two")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.bookings.MoveGroupReservation(ctx, f.owner, f.workspace, f.session, target.ID, mustParseReservationID(t, second.ID), "group-reminder-reservation-move"); err != nil {
		t.Fatal(err)
	}
	movedJob := readGroupReminderJob(t, f.db, second.ID)
	if !parseGroupReminderPayload(t, movedJob.payload).Start.Equal(targetStart) || movedJob.status != "pending" {
		t.Fatalf("moved reservation reminder = %+v", movedJob)
	}

	// Withdrawal suppresses a pending reminder without calling the provider.
	withheld, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, target.ID, f.clientThree.ID, false, "group-reminder-reserve-three")
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := f.clients.CurrentCommunicationPreferences(ctx, f.owner, f.workspace, f.clientThree.ID)
	if err != nil {
		t.Fatal(err)
	}
	var expectedVersion int64
	if event, ok := current["operational"]; ok {
		expectedVersion = event.Version
	}
	if _, err := f.clients.RecordCommunicationPreference(ctx, f.owner, f.workspace, f.clientThree.ID, clients.CommunicationPreferenceInput{
		Purpose: "operational", Channel: "email", Decision: "withdrawn", Source: "Test", PolicyVersion: "v1", Wording: "Withdraw operational", ExpectedVersion: expectedVersion,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	before := sender.calls
	withheldJob := readGroupReminderJob(t, f.db, withheld.ID)
	if err := runGroupReminderJob(t, f, withheldJob, "lease-withdrawn", sender); err != nil || sender.calls != before {
		t.Fatalf("withdrawn reminder calls=%d err=%v", sender.calls-before, err)
	}
	if err := f.db.QueryRow(`SELECT status, last_error FROM client_email_dispatches WHERE workspace_id = $1 AND source_type = 'group-reservation' ORDER BY id DESC LIMIT 1`, f.workspace).Scan(&dispatchStatus, &sourceType); err != nil {
		t.Fatal(err)
	}
	if dispatchStatus != clients.EmailDispatchStatusSuppressed {
		t.Fatalf("withdrawn dispatch = %s %s", dispatchStatus, sourceType)
	}

	// Address changes invalidate the current verified address and suppress delivery.
	changedAddress := "changed-group@example.com"
	if _, err := f.clients.Update(ctx, f.owner, f.workspace, f.clientThree.ID, f.clientThree.Version, clients.UpdateInput{Email: &changedAddress}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	changed, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, target.ID, f.clientFour.ID, false, "group-reminder-reserve-four")
	if err != nil {
		t.Fatal(err)
	}
	clientFour, err := f.clients.Get(ctx, f.owner, f.workspace, f.clientFour.ID)
	if err != nil {
		t.Fatal(err)
	}
	newEmail := "moved-address@example.com"
	clientFour, err = f.clients.Update(ctx, f.owner, f.workspace, clientFour.ID, clientFour.Version, clients.UpdateInput{Email: &newEmail}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	before = sender.calls
	changedJob := readGroupReminderJob(t, f.db, changed.ID)
	if err := runGroupReminderJob(t, f, changedJob, "lease-address", sender); err != nil || sender.calls != before {
		t.Fatalf("address-changed reminder calls=%d err=%v", sender.calls-before, err)
	}

	// Unknown provider outcomes retry with the same idempotency key and one dispatch record.
	unknownClient := f.clientTwo
	unknownReservation, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, target.ID, unknownClient.ID, false, "group-reminder-unknown")
	if err != nil {
		// target may be full from moved reservation; create a fresh session.
		fresh, createErr := f.bookings.CreateGroupSession(ctx, f.owner, f.workspace, f.resource, f.entry, f.start.Add(7*time.Hour), 2)
		if createErr != nil {
			t.Fatal(createErr)
		}
		unknownReservation, err = f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, fresh.ID, unknownClient.ID, false, "group-reminder-unknown")
		if err != nil {
			t.Fatal(err)
		}
	}
	unknownSender := &unknownThenAcceptedSender{}
	unknownJob := readGroupReminderJob(t, f.db, unknownReservation.ID)
	if err := runGroupReminderJob(t, f, unknownJob, "lease-unknown-one", unknownSender); err == nil {
		t.Fatal("unknown provider outcome did not fail the job")
	}
	if unknownSender.calls != 1 || len(unknownSender.keys) != 1 {
		t.Fatalf("unknown first attempt calls=%d keys=%v", unknownSender.calls, unknownSender.keys)
	}
	if err := runGroupReminderJob(t, f, unknownJob, "lease-unknown-two", unknownSender); err != nil || unknownSender.calls != 2 {
		t.Fatalf("unknown retry calls=%d err=%v", unknownSender.calls, err)
	}
	if len(unknownSender.keys) != 2 || unknownSender.keys[0] != unknownSender.keys[1] {
		t.Fatalf("retry idempotency keys differ: %v", unknownSender.keys)
	}
	var unknownDispatches int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM client_email_dispatches WHERE workspace_id = $1 AND source_type = 'group-reservation' AND source_id = $2`, f.workspace, mustInt64(t, unknownReservation.ID)).Scan(&unknownDispatches); err != nil || unknownDispatches != 1 {
		t.Fatalf("unknown dispatch rows = %d, %v", unknownDispatches, err)
	}
	var unknownStatus string
	if err := f.db.QueryRow(`SELECT status FROM client_email_dispatches WHERE workspace_id = $1 AND source_type = 'group-reservation' AND source_id = $2 ORDER BY id DESC LIMIT 1`, f.workspace, mustInt64(t, unknownReservation.ID)).Scan(&unknownStatus); err != nil || unknownStatus != clients.EmailDispatchStatusAccepted {
		t.Fatalf("unknown retry status = %q, %v", unknownStatus, err)
	}

	// Concurrent move and cancellation leave no orphan pending reminder.
	raceStart := f.start.Add(9 * time.Hour)
	raceSession, err := f.bookings.CreateGroupSession(ctx, f.owner, f.workspace, f.resource, f.entry, raceStart, 2)
	if err != nil {
		t.Fatal(err)
	}
	raceReservation, err := f.bookings.ReserveGroupSession(ctx, f.owner, f.workspace, raceSession.ID, f.client.ID, false, "group-reminder-race-reserve")
	if err != nil {
		t.Fatal(err)
	}
	var raceWait sync.WaitGroup
	raceResults := make(chan error, 2)
	raceGate := make(chan struct{})
	raceWait.Add(2)
	go func() {
		defer raceWait.Done()
		<-raceGate
		_, err := f.bookings.MoveGroupSession(ctx, f.owner, f.workspace, raceSession.ID, f.resource, raceStart.Add(time.Hour), 2, "group-reminder-race-move")
		raceResults <- err
	}()
	go func() {
		defer raceWait.Done()
		<-raceGate
		_, err := f.bookings.CancelGroupReservation(ctx, f.owner, f.workspace, raceSession.ID, mustParseReservationID(t, raceReservation.ID), "group-reminder-race-cancel")
		raceResults <- err
	}()
	close(raceGate)
	raceWait.Wait()
	close(raceResults)
	for err := range raceResults {
		if err != nil && !errors.Is(err, bookingcatalog.ErrSessionStale) {
			t.Fatalf("move/cancel race = %v", err)
		}
	}
	var raceStatus string
	if err := f.db.QueryRow(`SELECT status FROM scheduling_group_reservations WHERE id = $1`, mustInt64(t, raceReservation.ID)).Scan(&raceStatus); err != nil || raceStatus != "cancelled" {
		t.Fatalf("race reservation status = %q, %v", raceStatus, err)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE kind = $1 AND deduplication_key = $2 AND status IN ('pending','running')`, notifications.GroupReservationReminderKind, raceReservation.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("racing reminder jobs = %d, %v", count, err)
	}

	// Reconciliation restores a missing pending reminder without duplicating completed ones.
	if _, err := f.db.Exec(`DELETE FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.GroupReservationReminderKind, unknownReservation.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.bookings.ReconcileReminders(ctx); err != nil {
		t.Fatal(err)
	}
	reconciled := readGroupReminderJob(t, f.db, unknownReservation.ID)
	if reconciled.status != "pending" {
		t.Fatalf("reconciled reminder = %+v", reconciled)
	}
}

func mustInt64(t *testing.T, raw string) int64 {
	t.Helper()
	var value int64
	if _, err := fmt.Sscan(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func mustParseReservationID(t *testing.T, raw string) bookingcatalog.GroupReservationID {
	t.Helper()
	id, err := bookingcatalog.ParseGroupReservationID(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type unknownThenAcceptedSender struct {
	calls int
	keys  []string
}

func (s *unknownThenAcceptedSender) SecuritySenderFor(context.Context, identity.WorkspaceID) (mail.Sender, error) {
	return s, nil
}

func (s *unknownThenAcceptedSender) Send(context.Context, string, string, string) error {
	return nil
}

func (s *unknownThenAcceptedSender) SendIdempotent(ctx context.Context, recipient, subject, body, key string) error {
	_, err := s.SendIdempotentResult(ctx, recipient, subject, body, key)
	return err
}

func (s *unknownThenAcceptedSender) SendIdempotentResult(ctx context.Context, recipient, subject, body, key string) (mail.ProviderReceipt, error) {
	s.calls++
	s.keys = append(s.keys, key)
	if s.calls == 1 {
		return mail.ProviderReceipt{}, mail.ErrProviderUnknown
	}
	return mail.ProviderReceipt{MessageID: "unknown-retry"}, nil
}
