package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestGroupCourtesyHTTPJourney(t *testing.T) {
	testGroupCourtesyHTTPJourney(t, newSchedulingFixture(t), config.SQLite)
}

func TestGroupCourtesyHTTPJourneyPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testGroupCourtesyHTTPJourney(t, newSchedulingFixtureFor(t, auth, db), config.Postgres)
}

func testGroupCourtesyHTTPJourney(t *testing.T, f schedulingFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	ownerActor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	svc := bookings.NewService(f.db, f.auth)
	resources := scheduling.NewService(f.db, f.auth)
	clientSvc := appclients.NewService(f.db, driver, f.auth, 50)
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithScheduling(resources, svc, nil, catalog.NewService(f.db, f.auth, nil)),
		WithGroupScheduling(svc), WithClientDetail(clientSvc))
	resource, err := resources.Create(ctx, ownerActor, f.owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetWorkingHours(ctx, ownerActor, f.owner.WorkspaceID, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	daysUntilMonday := (8 - int(now.Weekday())) % 7
	if daysUntilMonday == 0 {
		daysUntilMonday = 7
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, time.UTC).AddDate(0, 0, daysUntilMonday)
	session, err := svc.CreateGroupSession(ctx, ownerActor, f.owner.WorkspaceID, resource.ID, catalog.ParseEntryID(f.entryID), start, 2)
	if err != nil {
		t.Fatal(err)
	}
	otherSession, err := svc.CreateGroupSession(ctx, ownerActor, f.owner.WorkspaceID, resource.ID, catalog.ParseEntryID(f.entryID), start.Add(time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	client, err := clientSvc.Create(ctx, ownerActor, f.owner.WorkspaceID, appclients.Input{DisplayName: "Courtesy client", Email: "courtesy-customer@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := clientSvc.IssueCustomerGrant(ctx, ownerActor, f.owner.WorkspaceID, client.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	var customer identity.UserID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at, email_verified_at) VALUES ($1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, client.Email).Scan(&customer); err != nil {
		t.Fatal(err)
	}
	if err := clientSvc.AcceptCustomerGrant(ctx, customer, grant.Code); err != nil {
		t.Fatal(err)
	}
	customerSession, err := f.auth.CreateSession(ctx, customer, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ws := f.owner.WorkspaceID
	clientPath := fmt.Sprintf("/workspaces/%d/clients/%s/courtesy", ws, client.ID.String())
	customerBase := fmt.Sprintf("/workspaces/%d/customer", ws)
	staffBase := fmt.Sprintf("/workspaces/%d/scheduling/group-sessions/%s", ws, session.ID.String())

	rec := f.request(http.MethodGet, clientPath, "", f.secret, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"available"`) || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("initial staff status = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, customerBase+"/courtesy", "", f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("non-customer courtesy = %d", rec.Code)
	}
	workspaces := f.request(http.MethodGet, "/customer/workspaces", "", customerSession.Secret, "")
	if workspaces.Code != http.StatusOK || !strings.Contains(workspaces.Body.String(), fmt.Sprintf(`"id":"%d"`, ws)) {
		t.Fatalf("customer workspaces = %d %s", workspaces.Code, workspaces.Body.String())
	}
	listedBookings := f.request(http.MethodGet, customerBase+"/bookings", "", customerSession.Secret, "")
	if listedBookings.Code != http.StatusOK || !strings.Contains(listedBookings.Body.String(), session.ID.String()) {
		t.Fatalf("customer bookings = %d %s", listedBookings.Code, listedBookings.Body.String())
	}
	if rec := f.request(http.MethodGet, customerBase+"/courtesy", "", customerSession.Secret, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"available"`) {
		t.Fatalf("customer courtesy = %d %s", rec.Code, rec.Body.String())
	}
	reservePath := fmt.Sprintf("%s/bookings/%s/reservations", customerBase, session.ID.String())
	if rec := f.request(http.MethodPost, reservePath, `{"courtesy":true,"idempotencyKey":"http-key-1"}`, customerSession.Secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("reserve without CSRF = %d", rec.Code)
	}
	reserved := f.request(http.MethodPost, reservePath, `{"courtesy":true,"idempotencyKey":"http-key-1"}`, customerSession.Secret, customerSession.CSRFSecret)
	if reserved.Code != http.StatusCreated {
		t.Fatalf("reserve = %d %s", reserved.Code, reserved.Body.String())
	}
	var reservation struct {
		ID            string `json:"id"`
		CourtesyState string `json:"courtesyState"`
		Status        string `json:"status"`
	}
	if err := json.Unmarshal(reserved.Body.Bytes(), &reservation); err != nil || reservation.CourtesyState != "held" {
		t.Fatalf("reservation = %+v, %v", reservation, err)
	}
	codePath := fmt.Sprintf("%s/%s/check-in-code", reservePath, reservation.ID)
	if rec := f.request(http.MethodPost, codePath, `{}`, customerSession.Secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("check-in issuance without CSRF = %d", rec.Code)
	}
	issued := f.request(http.MethodPost, codePath, `{}`, customerSession.Secret, customerSession.CSRFSecret)
	var checkin struct {
		Code string `json:"code"`
	}
	if issued.Code != http.StatusOK || issued.Header().Get("Cache-Control") != "private, no-store" || json.Unmarshal(issued.Body.Bytes(), &checkin) != nil || checkin.Code == "" {
		t.Fatalf("check-in issuance = %d %s", issued.Code, issued.Body.String())
	}
	checkinBody := fmt.Sprintf(`{"code":%q}`, checkin.Code)
	resolved := f.request(http.MethodPost, staffBase+"/check-in/resolve", checkinBody, f.secret, f.csrf)
	if resolved.Code != http.StatusOK || !strings.Contains(resolved.Body.String(), `"reservationId":"`+reservation.ID+`"`) {
		t.Fatalf("check-in resolve = %d %s", resolved.Code, resolved.Body.String())
	}
	if rec := f.request(http.MethodPost, reservePath, `{"courtesy":true,"idempotencyKey":"http-key-1"}`, customerSession.Secret, customerSession.CSRFSecret); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), reservation.ID) {
		t.Fatalf("idempotent reserve = %d %s", rec.Code, rec.Body.String())
	}
	otherReservePath := fmt.Sprintf("%s/bookings/%s/reservations", customerBase, otherSession.ID.String())
	if rec := f.request(http.MethodPost, otherReservePath, `{"courtesy":true,"idempotencyKey":"http-key-2"}`, customerSession.Secret, customerSession.CSRFSecret); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "courtesy-held") {
		t.Fatalf("second hold = %d %s", rec.Code, rec.Body.String())
	}
	staffStatus := f.request(http.MethodGet, clientPath, "", f.secret, "")
	if staffStatus.Code != http.StatusOK || !strings.Contains(staffStatus.Body.String(), `"status":"reserved"`) || !strings.Contains(staffStatus.Body.String(), session.ID.String()) {
		t.Fatalf("reserved staff status = %d %s", staffStatus.Code, staffStatus.Body.String())
	}
	cancelPath := fmt.Sprintf("%s/%s/cancel", reservePath, reservation.ID)
	cancelled := f.request(http.MethodPost, cancelPath, `{"idempotencyKey":"cancel-key"}`, customerSession.Secret, customerSession.CSRFSecret)
	if cancelled.Code != http.StatusOK || !strings.Contains(cancelled.Body.String(), `"status":"cancelled"`) || !strings.Contains(cancelled.Body.String(), `"courtesyState":"released"`) {
		t.Fatalf("cancel = %d %s", cancelled.Code, cancelled.Body.String())
	}
	if rec := f.request(http.MethodPost, staffBase+"/check-in/confirm", checkinBody, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("cancelled reservation check-in = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, customerBase+"/courtesy", "", customerSession.Secret, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"available"`) {
		t.Fatalf("available after cancel = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, cancelPath, `{"idempotencyKey":"cancel-key"}`, customerSession.Secret, customerSession.CSRFSecret); rec.Code != http.StatusOK {
		t.Fatalf("repeated cancel = %d %s", rec.Code, rec.Body.String())
	}
	reserved = f.request(http.MethodPost, reservePath, `{"courtesy":true,"idempotencyKey":"http-key-3"}`, customerSession.Secret, customerSession.CSRFSecret)
	if reserved.Code != http.StatusCreated {
		t.Fatalf("reserve again = %d %s", reserved.Code, reserved.Body.String())
	}
	if err := json.Unmarshal(reserved.Body.Bytes(), &reservation); err != nil {
		t.Fatal(err)
	}
	roster := f.request(http.MethodGet, staffBase+"/roster", "", f.secret, "")
	if roster.Code != http.StatusOK || !strings.Contains(roster.Body.String(), reservation.ID) || !strings.Contains(roster.Body.String(), `"canAttend":true`) || !strings.Contains(roster.Body.String(), `"canCorrect":true`) {
		t.Fatalf("roster = %d %s", roster.Code, roster.Body.String())
	}
	attendancePath := fmt.Sprintf("%s/reservations/%s/attendance", staffBase, reservation.ID)
	if rec := f.request(http.MethodPost, attendancePath, `{"status":"absent"}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("attendance without CSRF = %d", rec.Code)
	}
	absent := f.request(http.MethodPost, attendancePath, `{"status":"absent"}`, f.secret, f.csrf)
	if absent.Code != http.StatusOK || !strings.Contains(absent.Body.String(), `"attendance":"absent"`) || !strings.Contains(absent.Body.String(), `"courtesyState":"released"`) {
		t.Fatalf("absent = %d %s", absent.Code, absent.Body.String())
	}
	if rec := f.request(http.MethodPost, attendancePath, `{"status":"attended"}`, f.secret, f.csrf); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "attendance-recorded") {
		t.Fatalf("re-record attendance = %d %s", rec.Code, rec.Body.String())
	}
	correctionPath := attendancePath + "/corrections"
	var recorded struct {
		AttendanceEvents []struct {
			ID string `json:"id"`
		} `json:"attendanceEvents"`
	}
	if err := json.Unmarshal(absent.Body.Bytes(), &recorded); err != nil || len(recorded.AttendanceEvents) != 1 {
		t.Fatalf("attendance events = %+v, %v", recorded, err)
	}
	if rec := f.request(http.MethodPost, correctionPath, `{"status":"attended","reason":"Arrived late"}`, f.secret, f.csrf); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "attendance-changed") {
		t.Fatalf("correction without review = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, correctionPath, `{"status":"attended","reason":""}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "correction-reason") {
		t.Fatalf("correction without reason = %d %s", rec.Code, rec.Body.String())
	}
	corrected := f.request(http.MethodPost, correctionPath, fmt.Sprintf(`{"status":"attended","reason":"Arrived late","idempotencyKey":"correct-http-1","expectedEventId":%q}`, recorded.AttendanceEvents[0].ID), f.secret, f.csrf)
	if corrected.Code != http.StatusOK || !strings.Contains(corrected.Body.String(), `"courtesyState":"used"`) || !strings.Contains(corrected.Body.String(), `"status":"absent"`) || !strings.Contains(corrected.Body.String(), `"status":"attended"`) || !strings.Contains(corrected.Body.String(), "Arrived late") {
		t.Fatalf("correction = %d %s", corrected.Code, corrected.Body.String())
	}
	stale := f.request(http.MethodPost, correctionPath, fmt.Sprintf(`{"status":"absent","reason":"Stale review","expectedEventId":%q}`, recorded.AttendanceEvents[0].ID), f.secret, f.csrf)
	if stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), "attendance-changed") {
		t.Fatalf("stale correction = %d %s", stale.Code, stale.Body.String())
	}
	if rec := f.request(http.MethodPost, correctionPath, fmt.Sprintf(`{"status":"absent","reason":"No CSRF","expectedEventId":%q}`, recorded.AttendanceEvents[0].ID), f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("correction without CSRF = %d", rec.Code)
	}
	usedStatus := f.request(http.MethodGet, clientPath, "", f.secret, "")
	if usedStatus.Code != http.StatusOK || !strings.Contains(usedStatus.Body.String(), `"status":"used"`) || !strings.Contains(usedStatus.Body.String(), session.ID.String()) {
		t.Fatalf("used staff status = %d %s", usedStatus.Code, usedStatus.Body.String())
	}
	if rec := f.request(http.MethodGet, clientPath, "", f.viewerSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer courtesy status = %d", rec.Code)
	}
}
