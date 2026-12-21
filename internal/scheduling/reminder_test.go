package scheduling

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func seedOperationalEmailApproval(t *testing.T, db *sql.DB, driver config.DatabaseDriver, userID identity.UserID, workspace identity.WorkspaceID) {
	t.Helper()
	categories, err := json.Marshal(workspaceemail.RequiredOperationalCategories())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO workspace_email_operational_approvals (
		workspace_id, status, lawful_basis, policy_version, categories, revision,
		approved_by_user_id, approved_at, withdrawn_by_user_id, withdrawn_at, updated_at
	) VALUES (?, 'approved', 'Scheduling test operational lawful basis', ?, ?, 1, ?, ?, NULL, NULL, ?)
	ON CONFLICT (workspace_id) DO UPDATE SET
		status = 'approved', lawful_basis = excluded.lawful_basis, policy_version = excluded.policy_version,
		categories = excluded.categories, revision = workspace_email_operational_approvals.revision + 1,
		approved_by_user_id = excluded.approved_by_user_id, approved_at = excluded.approved_at,
		withdrawn_by_user_id = NULL, withdrawn_at = NULL, updated_at = excluded.updated_at`),
		workspace, workspaceemail.OperationalEmailPolicyVersion, string(categories), userID, now, now); err != nil {
		t.Fatal(err)
	}
}

func seedReminderConsent(t *testing.T, ctx context.Context, clientService *clients.Service, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID) {
	t.Helper()
	// Operational reminders require a verified address and the approved workspace template/lawful basis; no per-client grant is required.
	if err := clientService.AttestEmail(ctx, actor, workspace, clientID, "Test evidence"); err != nil {
		t.Fatal(err)
	}
}

func TestBookingRequestsReminderAndReplacesOrCancelsIt(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedOperationalEmailApproval(t, db, config.SQLite, owner.UserID, owner.WorkspaceID)
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	token, err := auth.CreateAPIToken(ctx, actor, "reminders", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetReminderAuthority(ctx, actor, owner.WorkspaceID, owner.UserID, token.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReminderAuthority(ctx, actor, owner.WorkspaceID, owner.UserID+1, token.ID); err == nil {
		t.Fatal("designated another member's token")
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	clientService.SetEmailChangeHook(s.RefreshClientRemindersTx)
	testReminderDispatch = clientService
	t.Cleanup(func() { testReminderDispatch = nil })
	r, err := s.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	var hours []WorkingHours
	for day := 0; day < 7; day++ {
		hours = append(hours, WorkingHours{Weekday: day, Start: "00:00", End: "23:59"})
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Client", Email: "client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedReminderConsent(t, ctx, clientService, actor, owner.WorkspaceID, client.ID)
	es := engagement.NewService(db, config.SQLite, auth)
	stage, err := es.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := es.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: "Engagement", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Add(72 * time.Hour)
	start := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	b, err := s.BookWithEngagement(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start, &e.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, b.ID, start.Add(-24*time.Hour))
	// Simulate a booking created before reminder jobs were introduced.
	if _, err := db.Exec(`DELETE FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, b.ID); err != nil {
		t.Fatal(err)
	}
	var manager identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, owner.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	restrictedPayload, err := json.Marshal(notifications.BookingReminder{BookingID: int64(b.ID), EngagementID: int64(e.ID), Start: start})
	if err != nil {
		t.Fatal(err)
	}
	restrictedSender := &recordingReminderSender{}
	for _, feature := range []string{"clients", "catalog"} {
		if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?)`, owner.WorkspaceID, feature); err != nil {
			t.Fatal(err)
		}
		if err := s.ReconcileReminders(ctx); err != nil {
			t.Fatal(err)
		}
		assertNoReminderRequest(t, db, b.ID)
		if err := s.ReminderHandler(restrictedSender)(ctx, jobs.Job{WorkspaceID: owner.WorkspaceID, Payload: string(restrictedPayload)}); err == nil || restrictedSender.calls != 0 {
			t.Fatalf("reminder with %s restricted: calls=%d err=%v", feature, restrictedSender.calls, err)
		}
		if _, err := db.Exec(`DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = ?`, owner.WorkspaceID, feature); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReconcileReminders(ctx); err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, b.ID, start.Add(-24*time.Hour))
	if err := s.ReconcileReminders(ctx); err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, b.ID, start.Add(-24*time.Hour))
	payload, err := json.Marshal(notifications.BookingReminder{BookingID: int64(b.ID), Start: start})
	if err != nil {
		t.Fatal(err)
	}
	var jobID int64
	if err := db.QueryRow(`SELECT id FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, b.ID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	stale := jobs.Job{ID: jobID, WorkspaceID: owner.WorkspaceID, Payload: string(payload), LeaseToken: "old"}
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'running', lease_token = 'old' WHERE id = $1`, jobID); err != nil {
		t.Fatal(err)
	}
	sender := &recordingReminderSender{}
	if err := s.MoveBooking(ctx, actor, owner.WorkspaceID, r.ID, b.ID, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, b.ID, start.Add(-23*time.Hour))
	if err := s.ReminderHandler(sender)(ctx, stale); err != nil || sender.calls != 0 {
		t.Fatalf("stale reminder: calls=%d err=%v", sender.calls, err)
	}
	if err := s.SetBookingStatus(ctx, actor, owner.WorkspaceID, r.ID, b.ID, BookingCancelled); err != nil {
		t.Fatal(err)
	}
	assertNoReminderRequest(t, db, b.ID)
	if err := s.ReminderHandler(sender)(ctx, stale); err != nil || sender.calls != 0 {
		t.Fatalf("cancelled reminder: calls=%d err=%v", sender.calls, err)
	}

	for i, status := range []BookingStatus{BookingDone, BookingNoShow} {
		other, err := s.BookWithEngagement(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start.Add(time.Duration(i+2)*time.Hour), &e.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SetBookingStatus(ctx, actor, owner.WorkspaceID, r.ID, other.ID, status); err != nil {
			t.Fatal(err)
		}
		assertNoReminderRequest(t, db, other.ID)
	}
	withoutClient, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start.Add(5*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	assertNoReminderRequest(t, db, withoutClient.ID)
	noEmail, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "No email"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	noEmailEngagement, err := es.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: "No email", ClientID: noEmail.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetEngagement(ctx, actor, owner.WorkspaceID, withoutClient.ID, &noEmailEngagement.ID); err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, withoutClient.ID, start.Add(-19*time.Hour))
	queue := jobs.NewQueue(db, config.SQLite, nil)
	if err := queue.Register(notifications.BookingReminderKind, s.ReminderHandler(sender)); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"first@example.com", "second@example.com", "", "restored@example.com"} {
		noEmail, err = clientService.Update(ctx, actor, owner.WorkspaceID, noEmail.ID, noEmail.Version, clients.UpdateInput{Email: &email}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		assertReminderRequest(t, db, withoutClient.ID, start.Add(-19*time.Hour))
	}
	seedReminderConsent(t, ctx, clientService, actor, owner.WorkspaceID, noEmail.ID)
	if _, err := db.Exec(`UPDATE background_jobs SET available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, withoutClient.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.recipient != "restored@example.com" {
		t.Fatalf("changed email delivery = %d, %v, recipient %q", n, err, sender.recipient)
	}
	// Simulate a previously queued request whose recipient disappeared before delivery.
	if _, err := db.Exec(`UPDATE clients SET email = '' WHERE id = $1`, noEmail.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, withoutClient.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.calls != 1 {
		t.Fatalf("missing email delivery = %d, %v, calls %d", n, err, sender.calls)
	}
	address := "again@example.com"
	noEmail, err = clientService.Update(ctx, actor, owner.WorkspaceID, noEmail.ID, noEmail.Version, clients.UpdateInput{Email: &address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var reminderStatus string
	if err := db.QueryRow(`SELECT status FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, withoutClient.ID).Scan(&reminderStatus); err != nil || reminderStatus != "succeeded" {
		t.Fatalf("duplicate accepted reminder status = %q, %v", reminderStatus, err)
	}
	sender.calls = 0
	if err := s.SetEngagement(ctx, actor, owner.WorkspaceID, withoutClient.ID, &e.ID); err != nil {
		t.Fatal(err)
	}
	assertReminderRequest(t, db, withoutClient.ID, start.Add(-19*time.Hour))

	deliver, err := s.BookWithEngagement(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start.Add(6*time.Hour), &e.ID)
	if err != nil {
		t.Fatal(err)
	}
	var admittedJob jobs.Job
	if err := db.QueryRow(`SELECT id, payload FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, deliver.ID).Scan(&admittedJob.ID, &admittedJob.Payload); err != nil {
		t.Fatal(err)
	}
	admittedJob.WorkspaceID = owner.WorkspaceID
	admittedJob.LeaseToken = "admitted"
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'running', lease_token = 'admitted' WHERE id = $1`, admittedJob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'clients')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := s.ReminderHandler(sender)(ctx, admittedJob); err != (jobs.Failure{Category: "reminder-authorization"}) || sender.calls != 0 {
		t.Fatalf("restricted reminder: calls=%d err=%v", sender.calls, err)
	}
	if _, err := db.Exec(`DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = 'clients'`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending' WHERE id = $1`, admittedJob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE background_jobs SET available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
		t.Fatalf("process = %d, %v", n, err)
	}
	if sender.calls != 1 || sender.recipient != "client@example.com" {
		t.Fatalf("delivery = %+v", sender)
	}
	var auditActor identity.UserID
	var auditMethod, auditMetadata string
	if err := db.QueryRow(`SELECT actor_user_id, auth_method, metadata FROM audit_events WHERE event_type = 'booking.reminder_sent' AND workspace_id = $1 AND target_key = $2`, owner.WorkspaceID, deliver.ID).Scan(&auditActor, &auditMethod, &auditMetadata); err != nil {
		t.Fatal(err)
	}
	var auditToken struct {
		TokenID int64 `json:"tokenId"`
	}
	if err := json.Unmarshal([]byte(auditMetadata), &auditToken); err != nil || auditActor != owner.UserID || auditMethod != "api_token" || auditToken.TokenID != int64(token.ID) {
		t.Fatalf("reminder audit actor %v, method %q, metadata %q, error %v", auditActor, auditMethod, auditMetadata, err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 0 || sender.calls != 1 {
		t.Fatalf("reprocess = %d, %v, calls %d", n, err, sender.calls)
	}
	if err := s.SetEngagement(ctx, actor, owner.WorkspaceID, deliver.ID, &e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 0 || sender.calls != 1 {
		t.Fatalf("repeat request = %d, %v, calls %d", n, err, sender.calls)
	}
	changedEmail := "changed-after-delivery@example.com"
	if _, err := clientService.Update(ctx, actor, owner.WorkspaceID, client.ID, client.Version, clients.UpdateInput{Email: &changedEmail}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, deliver.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" {
		t.Fatalf("delivered reminder after email change = %q", status)
	}
	seedReminderConsent(t, ctx, clientService, actor, owner.WorkspaceID, client.ID)
	for _, scopes := range []string{"bookings:read engagements:read", "bookings:read engagements:read clients:read"} {
		if _, err := db.Exec(`UPDATE api_tokens SET scopes = $1 WHERE id = $2`, scopes, token.ID); err != nil {
			t.Fatal(err)
		}
		clearBookingDispatches(t, db, config.SQLite, owner.WorkspaceID, int64(deliver.ID))
		if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
			t.Fatal(err)
		}
		before := sender.calls
		if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
			t.Fatalf("scope change process = %d, %v", n, err)
		}
		if scopes == "bookings:read engagements:read" && sender.calls != before {
			t.Fatal("delivered after client scope was removed")
		}
		if scopes != "bookings:read engagements:read" && sender.calls != before+1 {
			t.Fatal("did not deliver after client scope was restored")
		}
	}
	if _, err := db.Exec(`UPDATE workspace_reminder_authority SET scopes = $1 WHERE workspace_id = $2`, "bookings:read engagements:read", owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	clearBookingDispatches(t, db, config.SQLite, owner.WorkspaceID, int64(deliver.ID))
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	beforeCeiling := sender.calls
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.calls != beforeCeiling {
		t.Fatalf("expanded token exceeds designated scope: %d, %v, calls %d", n, err, sender.calls)
	}
	if err := s.SetReminderAuthority(ctx, actor, owner.WorkspaceID, owner.UserID, token.ID); err != nil {
		t.Fatal(err)
	}
	key := sender.key
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || key == "" || sender.key != key {
		t.Fatalf("retry idempotency key = %q, want %q; process = %d, %v", sender.key, key, n, err)
	}
	grants, err := json.Marshal([]identity.RoleGrant{
		{Permission: "bookings:read"},
		{Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'reminder-test', 1, 'Reminder test', '[]', $2)`, owner.WorkspaceID, string(grants)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'reminder-test' FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = 'member' WHERE workspace_id = $1 AND user_id = $2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	for _, assigned := range []any{owner.UserID, nil} {
		if _, err := db.Exec(`UPDATE engagements SET assignee_id = $1 WHERE id = $2`, assigned, e.ID); err != nil {
			t.Fatal(err)
		}
		clearBookingDispatches(t, db, config.SQLite, owner.WorkspaceID, int64(deliver.ID))
		if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', attempt_count = 0, available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
			t.Fatal(err)
		}
		before := sender.calls
		if n, err := queue.Process(ctx, 1); err != nil || n != 1 {
			t.Fatalf("conditional grant process = %d, %v", n, err)
		}
		if assigned == nil && sender.calls != before || assigned != nil && sender.calls != before+1 {
			t.Fatalf("conditional grant delivery: assignee %v, calls before %d after %d", assigned, before, sender.calls)
		}
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = 'owner' WHERE workspace_id = $1 AND user_id = $2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET revoked_at = $1 WHERE id = $2`, time.Now().UTC().Format(time.RFC3339Nano), token.ID); err != nil {
		t.Fatal(err)
	}
	clearBookingDispatches(t, db, config.SQLite, owner.WorkspaceID, int64(deliver.ID))
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', attempt_count = 0, available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	before := sender.calls
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.calls != before {
		t.Fatalf("revoked token delivery = %d, %v, calls %d", n, err, sender.calls)
	}
	var failedStatus, failureCategory string
	if err := db.QueryRow(`SELECT status, last_error FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, deliver.ID).Scan(&failedStatus, &failureCategory); err != nil {
		t.Fatal(err)
	}
	if failedStatus != "pending" || failureCategory != "reminder-authorization" {
		t.Fatalf("authorization retry status %q, category %q", failedStatus, failureCategory)
	}
	var deniedActor identity.UserID
	var deniedTarget sql.NullInt64
	var deniedMetadata string
	if err := db.QueryRow(`SELECT actor_user_id, target_key, metadata FROM audit_events WHERE event_type = 'booking.reminder_denied' AND workspace_id = $1 ORDER BY id DESC LIMIT 1`, owner.WorkspaceID).Scan(&deniedActor, &deniedTarget, &deniedMetadata); err != nil {
		t.Fatal(err)
	}
	var deniedToken struct {
		TokenID int64 `json:"tokenId"`
	}
	if err := json.Unmarshal([]byte(deniedMetadata), &deniedToken); err != nil || deniedActor != owner.UserID || deniedTarget.Valid || deniedToken.TokenID != int64(token.ID) {
		t.Fatalf("denied reminder audit actor %v, target %v, metadata %q, error %v", deniedActor, deniedTarget, deniedMetadata, err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET revoked_at = NULL WHERE id = $1`, token.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE background_jobs SET available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.calls != before+1 {
		t.Fatalf("restored authorization delivery = %d, %v, calls %d", n, err, sender.calls)
	}
	if _, err := db.Exec(`DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	clearBookingDispatches(t, db, config.SQLite, owner.WorkspaceID, int64(deliver.ID))
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'pending', attempt_count = 0, available_at = $1 WHERE kind = $2 AND deduplication_key = $3`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), notifications.BookingReminderKind, deliver.ID); err != nil {
		t.Fatal(err)
	}
	before = sender.calls
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || sender.calls != before {
		t.Fatalf("removed member delivery = %d, %v, calls %d", n, err, sender.calls)
	}
	if _, err := db.Exec(`DROP TABLE managed_feature_restrictions`); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileReminders(ctx); err == nil {
		t.Fatal("reconciliation allowed when availability lookup failed")
	}
	if err := s.ReminderHandler(restrictedSender)(ctx, jobs.Job{WorkspaceID: owner.WorkspaceID, Payload: string(restrictedPayload)}); err == nil || restrictedSender.calls != 0 {
		t.Fatalf("reminder with failed availability lookup: calls=%d err=%v", restrictedSender.calls, err)
	}
}

func TestPostgresRestrictionDuringReminderDispatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "dispatch@example.com", Password: "long-enough-password", WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.CreateWorkspace(ctx, manager, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedOperationalEmailApproval(t, db, config.Postgres, owner.UserID, child)
	actor, err := auth.Authorize(ctx, owner.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES ($1, $2, $3, $4)`, child, owner.WorkspaceID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	token, err := auth.CreateAPIToken(ctx, actor, "reminders", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetReminderAuthority(ctx, actor, child, owner.UserID, token.ID); err != nil {
		t.Fatal(err)
	}
	resource, err := s.Create(ctx, actor, child, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Add(72 * time.Hour)
	start := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	if err := s.SetWorkingHours(ctx, actor, child, resource.ID, []WorkingHours{{Weekday: int(start.Weekday()), Start: "00:00", End: "23:59"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, child, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.Postgres, auth, 50)
	testReminderDispatch = clientService
	t.Cleanup(func() { testReminderDispatch = nil })
	client, err := clientService.Create(ctx, actor, child, clients.Input{DisplayName: "Client", Email: "client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	seedReminderConsent(t, ctx, clientService, actor, child, client.ID)
	es := engagement.NewService(db, config.Postgres, auth)
	stage, err := es.CreateStage(ctx, actor, child, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	eng, err := es.Create(ctx, actor, child, engagement.Input{Name: "Visit", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	booking, err := s.BookWithEngagement(ctx, actor, child, resource.ID, entry.ID, start, &eng.ID)
	if err != nil {
		t.Fatal(err)
	}
	var job jobs.Job
	if err := db.QueryRowContext(ctx, `SELECT id, payload FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, booking.ID).Scan(&job.ID, &job.Payload); err != nil {
		t.Fatal(err)
	}
	job.WorkspaceID, job.LeaseToken = child, "dispatch"
	if _, err := db.ExecContext(ctx, `UPDATE background_jobs SET status = 'running', lease_token = $1 WHERE id = $2`, job.LeaseToken, job.ID); err != nil {
		t.Fatal(err)
	}
	leaseChange := &dispatchRestrictionSender{restrict: func() error {
		_, err := db.ExecContext(ctx, `UPDATE background_jobs SET lease_token = 'replacement' WHERE id = $1`, job.ID)
		return err
	}}
	if err := s.ReminderHandler(leaseChange)(ctx, job); err != nil || leaseChange.calls != 1 {
		t.Fatalf("dispatch with replaced lease: calls=%d err=%v", leaseChange.calls, err)
	}
	var currentLease string
	if err := db.QueryRowContext(ctx, `SELECT lease_token FROM background_jobs WHERE id = $1`, job.ID).Scan(&currentLease); err != nil || currentLease != "replacement" {
		t.Fatalf("replacement lease was overwritten: %q %v", currentLease, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE background_jobs SET lease_token = $1 WHERE id = $2`, job.LeaseToken, job.ID); err != nil {
		t.Fatal(err)
	}
	sender := &dispatchRestrictionSender{restrict: func() error {
		return auth.SetManagedFeatureRestriction(ctx, manager, child, "catalog", true, identity.AuditContext{})
	}}
	clearBookingDispatches(t, db, config.Postgres, child, int64(booking.ID))
	if err := s.ReminderHandler(sender)(ctx, job); err != nil || sender.calls != 1 {
		t.Fatalf("dispatch admitted before restriction: calls=%d err=%v", sender.calls, err)
	}
	clearBookingDispatches(t, db, config.Postgres, child, int64(booking.ID))
	if err := s.ReminderHandler(sender)(ctx, job); err == nil || sender.calls != 1 {
		t.Fatalf("subsequent restricted dispatch: calls=%d err=%v", sender.calls, err)
	}
}

type dispatchRestrictionSender struct {
	restrict func() error
	calls    int
}

func (s *dispatchRestrictionSender) SecuritySenderFor(context.Context, identity.WorkspaceID) (mail.Sender, error) {
	return s, nil
}

func (s *dispatchRestrictionSender) SendIdempotentResult(ctx context.Context, recipient, subject, body, key string) (mail.ProviderReceipt, error) {
	return mail.ProviderReceipt{MessageID: "dispatch-restriction"}, s.Send(ctx, recipient, subject, body)
}

func (s *dispatchRestrictionSender) Send(_ context.Context, _, _, _ string) error {
	if err := s.restrict(); err != nil {
		return err
	}
	s.calls++
	return nil
}

type recordingReminderSender struct {
	calls     int
	recipient string
	key       string
	lastBody  string
}

func (s *recordingReminderSender) SecuritySenderFor(context.Context, identity.WorkspaceID) (mail.Sender, error) {
	return s, nil
}

func (s *recordingReminderSender) Send(_ context.Context, recipient, _, body string) error {
	s.calls++
	s.recipient = recipient
	s.lastBody = body
	return nil
}

func (s *recordingReminderSender) SendIdempotentResult(ctx context.Context, recipient, subject, body, key string) (mail.ProviderReceipt, error) {
	s.key = key
	return mail.ProviderReceipt{MessageID: "recording-reminder"}, s.Send(ctx, recipient, subject, body)
}

func (s *recordingReminderSender) SendIdempotent(ctx context.Context, recipient, subject, body, key string) error {
	_, err := s.SendIdempotentResult(ctx, recipient, subject, body, key)
	return err
}

func clearBookingDispatches(t *testing.T, db *sql.DB, driver config.DatabaseDriver, workspace identity.WorkspaceID, bookingID int64) {
	t.Helper()
	if _, err := db.Exec(database.Rebind(driver, `DELETE FROM client_email_dispatches WHERE workspace_id = ? AND source_type = 'booking' AND source_id = ?`), workspace, bookingID); err != nil {
		t.Fatal(err)
	}
}

func assertReminderRequest(t *testing.T, db *sql.DB, booking BookingID, due time.Time) {
	t.Helper()
	var value string
	if err := db.QueryRow(`SELECT available_at FROM background_jobs WHERE kind = $1 AND deduplication_key = $2 AND status = 'pending'`, notifications.BookingReminderKind, booking).Scan(&value); err != nil {
		t.Fatal(err)
	}
	got, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || !got.Equal(due) {
		t.Fatalf("reminder due = %v, %v; want %v", got, err, due)
	}
}

func assertNoReminderRequest(t *testing.T, db *sql.DB, booking BookingID) {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE kind = $1 AND deduplication_key = $2`, notifications.BookingReminderKind, booking).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("got %d reminder requests, want none", count)
	}
}
