package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type followUpRESTFixture struct {
	clientDetailFixture
	bookings      *catalogclients.Service
	resource      scheduling.ResourceID
	entry         catalog.EntryID
	ownerActor    identity.Principal
	provider      *uiDispatchProvider
	queue         *jobs.Queue
	eventSequence int
}

func newFollowUpRESTFixture(t *testing.T) *followUpRESTFixture {
	t.Helper()
	base := newClientDetailFixture(t)
	ctx := context.Background()
	ownerActor, err := base.auth.Authorize(ctx, base.owner.UserID, base.owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(base.db, base.auth)
	resource, err := resources.Create(ctx, ownerActor, base.owner.WorkspaceID, "Follow-up Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	hours := make([]scheduling.WorkingHours, 0, 7)
	for weekday := range 7 {
		hours = append(hours, scheduling.WorkingHours{Weekday: weekday, Start: "00:00", End: "23:59"})
	}
	if err := resources.SetWorkingHours(ctx, ownerActor, base.owner.WorkspaceID, resource.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	catalogSvc := catalog.NewService(base.db, base.auth, nil)
	entry, err := catalogSvc.Create(ctx, ownerActor, base.owner.WorkspaceID, "Follow-up Session", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	bookings := bookingcatalog.NewService(base.db, base.auth)
	composite := catalogclients.NewService(base.db, base.auth, bookings)
	provider, queue := configureUIDispatch(t, base)
	composite.SetEmailDispatch(base.clientsSvc)
	base.clientsSvc.SetFollowUpSourceChecker(composite.CheckFollowUpSourceTx)
	base.handler = NewWithEngagement(base.auth, base.engSvc, "service-secret", "https://app.example",
		WithClientDetail(base.clientsSvc), WithFollowUps(composite),
		WithScheduling(resources, bookings, composite, catalogSvc), WithGroupScheduling(composite))
	if err := base.clientsSvc.AttestEmail(ctx, ownerActor, base.owner.WorkspaceID, base.client.ID, "Checked identity in person"); err != nil {
		t.Fatal(err)
	}
	if _, err := base.clientsSvc.RecordCommunicationPreference(ctx, ownerActor, base.owner.WorkspaceID, base.client.ID, appclients.CommunicationPreferenceInput{
		Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff conversation", PolicyVersion: "v1", Wording: "May we follow up?", ExpectedVersion: 0,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	return &followUpRESTFixture{clientDetailFixture: base, bookings: composite, resource: resource.ID, entry: entry.ID, ownerActor: ownerActor, provider: provider, queue: queue}
}

func (f *followUpRESTFixture) clientPath() string {
	return fmt.Sprintf("/workspaces/%d/clients/%s", f.owner.WorkspaceID, f.client.ID.String())
}

func (f *followUpRESTFixture) attendance(t *testing.T, keyPrefix string) int64 {
	t.Helper()
	ctx := context.Background()
	f.eventSequence++
	day := time.Now().UTC().Add(72 * time.Hour)
	start := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC).Add(time.Duration(f.eventSequence) * 3 * time.Hour)
	session, err := f.bookings.CreateGroupSession(ctx, f.ownerActor, f.owner.WorkspaceID, f.resource, f.entry, start, 5)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := f.bookings.ReserveGroupSession(ctx, f.ownerActor, f.owner.WorkspaceID, session.ID, f.client.ID, true, keyPrefix+"-reserve")
	if err != nil {
		t.Fatal(err)
	}
	reservationID, err := bookingcatalog.ParseGroupReservationID(reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.bookings.RecordGroupAttendance(ctx, f.ownerActor, f.owner.WorkspaceID, session.ID, reservationID, "attended", keyPrefix+"-attend"); err != nil {
		t.Fatal(err)
	}
	return int64(reservationID)
}

func followUpRequest(eventID int64, confirmed bool) string {
	return fmt.Sprintf(`{"eventType":"complimentary-attendance","eventId":"%d","purpose":"promotional","channel":"email","template":"complimentary-follow-up","confirmed":%t}`, eventID, confirmed)
}

func decodeProblemCode(t *testing.T, body []byte) string {
	t.Helper()
	var problem map[string]any
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("problem body = %q: %v", string(body), err)
	}
	code, _ := problem["code"].(string)
	return code
}

func TestFollowUpsUISettingsContextScheduleCancelAndAuthorization(t *testing.T) {
	f := newFollowUpRESTFixture(t)
	settingsPath := fmt.Sprintf("/workspaces/%d/settings/client-followups", f.owner.WorkspaceID)

	if got := f.request(http.MethodGet, settingsPath, "", f.secret, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"configured":false`) || !strings.Contains(got.Body.String(), `"canConfigure":true`) {
		t.Fatalf("initial settings = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, settingsPath, "", f.reader, ""); got.Code != http.StatusForbidden {
		t.Fatalf("staff settings read = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hello {client_name}","body":"Thanks for visiting {workspace_name} at {session_name}.","expectedRevision":0}`, f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("settings missing csrf = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"","body":"Body","expectedRevision":0}`, f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity || decodeProblemCode(t, got.Body.Bytes()) != "followup-settings-invalid" {
		t.Fatalf("invalid settings = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hello {client_name}","body":"Thanks for visiting {workspace_name} at {session_name}.","expectedRevision":0}`, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("staff settings update = %d %s", got.Code, got.Body.String())
	}
	updated := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hello {client_name}","body":"Thanks for visiting {workspace_name} at {session_name}.","expectedRevision":0}`, f.secret, f.csrf)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"revision":1`) || !strings.Contains(updated.Body.String(), `"enabled":true`) {
		t.Fatalf("update settings = %d %s", updated.Code, updated.Body.String())
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Stale","body":"Stale body","expectedRevision":0}`, f.secret, f.csrf); got.Code != http.StatusConflict || decodeProblemCode(t, got.Body.Bytes()) != "followup-settings-conflict" {
		t.Fatalf("stale settings = %d %s", got.Code, got.Body.String())
	}

	contextPath := f.clientPath() + "/follow-ups"
	initial := f.request(http.MethodGet, contextPath, "", f.secret, "")
	if initial.Code != http.StatusOK || !strings.Contains(initial.Body.String(), `"canSchedule":true`) || !strings.Contains(initial.Body.String(), `"decision":"granted"`) || !strings.Contains(initial.Body.String(), `"verified":true`) {
		t.Fatalf("initial context = %d %s", initial.Code, initial.Body.String())
	}
	if got := f.request(http.MethodGet, contextPath, "", f.plain, ""); got.Code != http.StatusForbidden {
		t.Fatalf("plain context = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, contextPath, "", f.stranger, ""); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("stranger context = %d %s", got.Code, got.Body.String())
	}
	eventID := f.attendance(t, "rest")
	afterAttendance := f.request(http.MethodGet, contextPath, "", f.secret, "")
	if afterAttendance.Code != http.StatusOK || !strings.Contains(afterAttendance.Body.String(), `"canSchedule":true`) || !strings.Contains(afterAttendance.Body.String(), `"eventId":"`+strconv.FormatInt(eventID, 10)+`"`) || !strings.Contains(afterAttendance.Body.String(), `"previewSubject":"Hello Ada Lovelace"`) {
		t.Fatalf("ready context = %d %s", afterAttendance.Code, afterAttendance.Body.String())
	}
	if got := f.request(http.MethodPost, contextPath, followUpRequest(eventID, false), f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity || decodeProblemCode(t, got.Body.Bytes()) != "followup-invalid" {
		t.Fatalf("unconfirmed schedule = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, contextPath, `{"eventType":"complimentary-attendance","eventId":"0","purpose":"promotional","channel":"email","template":"complimentary-follow-up","confirmed":true}`, f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity || decodeProblemCode(t, got.Body.Bytes()) != "followup-invalid" {
		t.Fatalf("invalid event schedule = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("schedule missing csrf = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("reader schedule = %d %s", got.Code, got.Body.String())
	}
	scheduled := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.secret, f.csrf)
	if scheduled.Code != http.StatusCreated || !strings.Contains(scheduled.Body.String(), `"status":"pending"`) || !strings.Contains(scheduled.Body.String(), `"subject":"Hello Ada Lovelace"`) {
		t.Fatalf("schedule = %d %s", scheduled.Code, scheduled.Body.String())
	}
	for _, forbidden := range []string{"requestKey", "request_key", "idempotency", "client-followup:", "grantVersion"} {
		if strings.Contains(scheduled.Body.String(), forbidden) {
			t.Fatalf("schedule response leaked %q: %s", forbidden, scheduled.Body.String())
		}
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(scheduled.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("schedule id = %+v, %v", created, err)
	}
	replay := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.secret, f.csrf)
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"id":"`+created.ID+`"`) {
		t.Fatalf("schedule replay = %d %s", replay.Code, replay.Body.String())
	}
	var followUps int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM client_follow_ups WHERE workspace_id = ? AND event_id = ?`, f.owner.WorkspaceID, eventID).Scan(&followUps); err != nil || followUps != 1 {
		t.Fatalf("follow-up rows = %d, %v", followUps, err)
	}
	readOnlyRole := `[{"Permission":"clients:read"},{"Permission":"communication_preferences:read"},{"Permission":"client_followups:read"}]`
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, readOnlyRole, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	readOnly := f.request(http.MethodGet, contextPath, "", f.reader, "")
	if readOnly.Code != http.StatusOK || !strings.Contains(readOnly.Body.String(), `"canSchedule":false`) {
		t.Fatalf("read-only context = %d %s", readOnly.Code, readOnly.Body.String())
	}
	if got := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("read-only schedule = %d %s", got.Code, got.Body.String())
	}
	cancelPath := contextPath + "/" + created.ID + "/cancel"
	if got := f.request(http.MethodPost, cancelPath, `{}`, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("read-only cancel = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, cancelPath, `{}`, f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("cancel missing csrf = %d %s", got.Code, got.Body.String())
	}
	// Another workspace cannot read or mutate this client.
	now := "2026-01-01T00:00:00Z"
	var otherUser identity.UserID
	if err := f.db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other-followup-owner@example.com", now).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	var otherWorkspace identity.WorkspaceID
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Other follow-up workspace", now).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, otherWorkspace, otherUser, now); err != nil {
		t.Fatal(err)
	}
	otherSession, err := f.auth.CreateSession(context.Background(), otherUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.request(http.MethodGet, contextPath, "", otherSession.Secret, ""); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace context = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, fmt.Sprintf("/workspaces/%d/clients/%s/follow-ups", otherWorkspace, f.client.ID.String()), followUpRequest(eventID, true), otherSession.Secret, otherSession.CSRFSecret); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace schedule = %d %s", got.Code, got.Body.String())
	}

	// Worker processes the follow-up and the context shows provider acceptance.
	if _, err := f.db.Exec(`UPDATE background_jobs SET available_at = '2000-01-01T00:00:00.000000000Z' WHERE workspace_id = ? AND kind = ? AND status = 'pending'`, f.owner.WorkspaceID, appclients.EmailDispatchJobKind); err != nil {
		t.Fatal(err)
	}
	if processed, err := f.queue.Process(context.Background(), 1); err != nil || processed != 1 {
		t.Fatalf("queue process = %d, %v", processed, err)
	}
	f.provider.mu.Lock()
	providerCalls := f.provider.calls
	f.provider.mu.Unlock()
	if providerCalls != 1 {
		t.Fatalf("provider calls = %d", providerCalls)
	}
	accepted := f.request(http.MethodGet, contextPath, "", f.secret, "")
	var acceptedBody struct {
		FollowUps []struct {
			Status    string `json:"status"`
			CanCancel bool   `json:"canCancel"`
		} `json:"followUps"`
	}
	if err := json.Unmarshal(accepted.Body.Bytes(), &acceptedBody); err != nil {
		t.Fatal(err)
	}
	if accepted.Code != http.StatusOK || len(acceptedBody.FollowUps) != 1 || acceptedBody.FollowUps[0].Status != "accepted" || acceptedBody.FollowUps[0].CanCancel {
		t.Fatalf("accepted context = %d %s", accepted.Code, accepted.Body.String())
	}
	if got := f.request(http.MethodPost, cancelPath, `{}`, f.secret, f.csrf); got.Code != http.StatusConflict || decodeProblemCode(t, got.Body.Bytes()) != "followup-not-cancelable" {
		t.Fatalf("cancel accepted follow-up = %d %s", got.Code, got.Body.String())
	}

}

func TestFollowUpsBookingContextScheduleStateAndSuppression(t *testing.T) {
	f := newFollowUpRESTFixture(t)
	settingsPath := fmt.Sprintf("/workspaces/%d/settings/client-followups", f.owner.WorkspaceID)
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hello {client_name}","body":"See you at {session_name}.","expectedRevision":0}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("settings = %d %s", got.Code, got.Body.String())
	}
	eventID := f.attendance(t, "booking-context")
	var bookingID bookingcatalog.BookingID
	if err := f.db.QueryRow(`SELECT booking_id FROM scheduling_group_reservations WHERE workspace_id = ? AND id = ?`, f.owner.WorkspaceID, eventID).Scan(&bookingID); err != nil {
		t.Fatal(err)
	}
	bookingsPath := fmt.Sprintf("/workspaces/%d/scheduling/clients/%s/bookings?period=upcoming&page=1&limit=20", f.owner.WorkspaceID, f.client.ID.String())
	list := f.request(http.MethodGet, bookingsPath, "", f.secret, "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"id":"`+bookingID.String()+`"`) || !strings.Contains(list.Body.String(), `"status":"group"`) {
		t.Fatalf("client bookings = %d %s", list.Code, list.Body.String())
	}
	contextPath := f.clientPath() + "/follow-ups"
	ctx := f.request(http.MethodGet, contextPath, "", f.secret, "")
	if ctx.Code != http.StatusOK || !strings.Contains(ctx.Body.String(), `"eventId":"`+strconv.FormatInt(eventID, 10)+`"`) || !strings.Contains(ctx.Body.String(), `"bookingId":"`+bookingID.String()+`"`) || !strings.Contains(ctx.Body.String(), `"canSchedule":true`) {
		t.Fatalf("booking context = %d %s", ctx.Code, ctx.Body.String())
	}
	scheduled := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.secret, f.csrf)
	if scheduled.Code != http.StatusCreated || !strings.Contains(scheduled.Body.String(), `"status":"pending"`) {
		t.Fatalf("schedule = %d %s", scheduled.Code, scheduled.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(scheduled.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("schedule id = %+v, %v", created, err)
	}
	replay := f.request(http.MethodPost, contextPath, followUpRequest(eventID, true), f.secret, f.csrf)
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"id":"`+created.ID+`"`) {
		t.Fatalf("schedule replay = %d %s", replay.Code, replay.Body.String())
	}
	var rows int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM client_follow_ups WHERE workspace_id = ? AND event_id = ?`, f.owner.WorkspaceID, eventID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("follow-up rows = %d, %v", rows, err)
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":false,"subject":"Hello {client_name}","body":"See you at {session_name}.","expectedRevision":1}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("disable = %d %s", got.Code, got.Body.String())
	}
	blocked := f.request(http.MethodGet, contextPath, "", f.secret, "")
	var blockedBody struct {
		FollowUps []struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"followUps"`
		CanSchedule bool `json:"canSchedule"`
	}
	if err := json.Unmarshal(blocked.Body.Bytes(), &blockedBody); err != nil {
		t.Fatal(err)
	}
	if blocked.Code != http.StatusOK || len(blockedBody.FollowUps) != 1 || blockedBody.FollowUps[0].Status != "suppressed" || blockedBody.FollowUps[0].Reason != "follow-ups-disabled" || blockedBody.CanSchedule {
		t.Fatalf("suppressed context = %d %s", blocked.Code, blocked.Body.String())
	}
	if got := f.request(http.MethodGet, bookingsPath, "", f.secret, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"id":"`+bookingID.String()+`"`) {
		t.Fatalf("bookings after suppression = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hello {client_name}","body":"See you at {session_name}.","expectedRevision":2}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("re-enable = %d %s", got.Code, got.Body.String())
	}
	after := f.request(http.MethodGet, contextPath, "", f.secret, "")
	if err := json.Unmarshal(after.Body.Bytes(), &blockedBody); err != nil {
		t.Fatal(err)
	}
	if after.Code != http.StatusOK || len(blockedBody.FollowUps) != 1 || blockedBody.FollowUps[0].Status != "suppressed" || blockedBody.FollowUps[0].Reason != "follow-ups-disabled" {
		t.Fatalf("suppressed not revived = %d %s", after.Code, after.Body.String())
	}
}

func TestFollowUpsUISecondClientCancelAndDisabledSettings(t *testing.T) {
	f := newFollowUpRESTFixture(t)
	settingsPath := fmt.Sprintf("/workspaces/%d/settings/client-followups", f.owner.WorkspaceID)
	if got := f.request(http.MethodPatch, settingsPath, `{"enabled":true,"subject":"Hi {client_name}","body":"See you at {session_name}.","expectedRevision":0}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("settings = %d %s", got.Code, got.Body.String())
	}
	ctx := context.Background()
	// Create a second client with verified promotional consent authored by the owner.
	ownerActor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.clientsSvc.Create(ctx, ownerActor, f.owner.WorkspaceID, appclients.Input{DisplayName: "Second Client", Email: "second-followup@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.clientsSvc.AttestEmail(ctx, ownerActor, f.owner.WorkspaceID, second.ID, "Checked identity in person"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.clientsSvc.RecordCommunicationPreference(ctx, ownerActor, f.owner.WorkspaceID, second.ID, appclients.CommunicationPreferenceInput{
		Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff conversation", PolicyVersion: "v1", Wording: "May we follow up?", ExpectedVersion: 0,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Add(96 * time.Hour)
	start := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	session, err := f.bookings.CreateGroupSession(ctx, f.ownerActor, f.owner.WorkspaceID, f.resource, f.entry, start, 5)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := f.bookings.ReserveGroupSession(ctx, f.ownerActor, f.owner.WorkspaceID, session.ID, second.ID, true, "second-reserve")
	if err != nil {
		t.Fatal(err)
	}
	reservationID, _ := bookingcatalog.ParseGroupReservationID(reservation.ID)
	if _, err := f.bookings.RecordGroupAttendance(ctx, f.ownerActor, f.owner.WorkspaceID, session.ID, reservationID, "attended", "second-attend"); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("/workspaces/%d/clients/%s/follow-ups", f.owner.WorkspaceID, second.ID.String())
	scheduled := f.request(http.MethodPost, base, followUpRequest(int64(reservationID), true), f.secret, f.csrf)
	if scheduled.Code != http.StatusCreated {
		t.Fatalf("second schedule = %d %s", scheduled.Code, scheduled.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(scheduled.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	canceled := f.request(http.MethodPost, base+"/"+created.ID+"/cancel", `{}`, f.secret, f.csrf)
	if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"status":"canceled"`) {
		t.Fatalf("cancel = %d %s", canceled.Code, canceled.Body.String())
	}
	replayCancel := f.request(http.MethodPost, base+"/"+created.ID+"/cancel", `{}`, f.secret, f.csrf)
	if replayCancel.Code != http.StatusOK || !strings.Contains(replayCancel.Body.String(), `"status":"canceled"`) {
		t.Fatalf("cancel replay = %d %s", replayCancel.Code, replayCancel.Body.String())
	}
	replayedSchedule := f.request(http.MethodPost, base, followUpRequest(int64(reservationID), true), f.secret, f.csrf)
	if replayedSchedule.Code != http.StatusOK || !strings.Contains(replayedSchedule.Body.String(), `"status":"canceled"`) {
		t.Fatalf("schedule after cancel = %d %s", replayedSchedule.Code, replayedSchedule.Body.String())
	}
	var jobsCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE workspace_id = ? AND kind = ?`, f.owner.WorkspaceID, appclients.EmailDispatchJobKind).Scan(&jobsCount); err != nil || jobsCount != 1 {
		t.Fatalf("jobs after cancel replay = %d, %v", jobsCount, err)
	}
	disabled := f.request(http.MethodPatch, settingsPath, `{"enabled":false,"subject":"Hi {client_name}","body":"See you at {session_name}.","expectedRevision":1}`, f.secret, f.csrf)
	if disabled.Code != http.StatusOK || !strings.Contains(disabled.Body.String(), `"enabled":false`) {
		t.Fatalf("disable = %d %s", disabled.Code, disabled.Body.String())
	}
	blocked := f.request(http.MethodGet, base, "", f.secret, "")
	if blocked.Code != http.StatusOK || !strings.Contains(blocked.Body.String(), `"follow-ups-disabled"`) || !strings.Contains(blocked.Body.String(), `"canSchedule":false`) {
		t.Fatalf("disabled context = %d %s", blocked.Code, blocked.Body.String())
	}
}
