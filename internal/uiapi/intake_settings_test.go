package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

type intakeSettingsResponse struct {
	WorkspaceID            int64  `json:"workspaceId"`
	Active                 bool   `json:"active"`
	HasOpenStage           bool   `json:"hasOpenStage"`
	StageAvailabilityKnown bool   `json:"stageAvailabilityKnown"`
	ConsentText            string `json:"consentText"`
	PublicLink             string `json:"publicLink"`
	LinkState              string `json:"linkState"`
}

func decodeIntakeSettings(t *testing.T, body string) intakeSettingsResponse {
	t.Helper()
	var decoded intakeSettingsResponse
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return decoded
}

func TestIntakeSettingsLifecycleAndDenied(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var otherID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "outsider@example.com", "unused-hash", now).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, identity.UserID(otherID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	intakeService := intake.NewService(db, config.SQLite, service)
	intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	handler := New(service, "service-secret", "https://app.example", WithIntake(intakeService))
	base := fmt.Sprintf("/workspaces/%d/settings/intake", owner.WorkspaceID)
	csrf := session.CSRFSecret

	// Initial honest state: disabled, no open stage, no consent yet.
	read := intakeAuthorityRequest(handler, http.MethodGet, base, session.Secret, "", "")
	if read.Code != http.StatusOK {
		t.Fatalf("read = %d %s", read.Code, read.Body.String())
	}
	initial := decodeIntakeSettings(t, read.Body.String())
	if initial.WorkspaceID != int64(owner.WorkspaceID) || initial.Active || initial.HasOpenStage || !initial.StageAvailabilityKnown || initial.ConsentText != "" || initial.PublicLink != "" || initial.LinkState != "none" {
		t.Fatalf("initial = %+v", initial)
	}
	if denied := intakeAuthorityRequest(handler, http.MethodGet, base, otherSession.Secret, "", ""); denied.Code != http.StatusForbidden {
		t.Fatalf("outsider read = %d %s", denied.Code, denied.Body.String())
	}
	if anon := intakeAuthorityRequest(handler, http.MethodGet, base, "", "", ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon read = %d", anon.Code)
	}

	post := func(suffix, body, token string) *httptest.ResponseRecorder {
		return intakeAuthorityRequest(handler, http.MethodPost, base+suffix, session.Secret, token, body)
	}
	// No CSRF blocks.
	if blocked := post("/create", `{"consentText":"Please agree."}`, ""); blocked.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF = %d %s", blocked.Code, blocked.Body.String())
	}
	// Empty consent is invalid and creates nothing.
	invalid := post("/create", `{"consentText":"  "}`, csrf)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), "intake-consent-invalid") {
		t.Fatalf("empty consent = %d %s", invalid.Code, invalid.Body.String())
	}
	if after := decodeIntakeSettings(t, intakeAuthorityRequest(handler, http.MethodGet, base, session.Secret, "", "").Body.String()); after.Active {
		t.Fatalf("link created despite invalid consent: %+v", after)
	}
	// Create persists consent and returns the Go-built public link.
	created := post("/create", `{"consentText":"Please agree."}`, csrf)
	if created.Code != http.StatusOK {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	createdView := decodeIntakeSettings(t, created.Body.String())
	if !createdView.Active || createdView.ConsentText != "Please agree." || createdView.LinkState != "available" || !strings.HasPrefix(createdView.PublicLink, "https://app.example/intake#") || len(createdView.PublicLink) <= len("https://app.example/intake#") {
		t.Fatalf("created = %+v", createdView)
	}
	// Second create conflicts.
	if again := post("/create", `{"consentText":"Please agree."}`, csrf); again.Code != http.StatusConflict {
		t.Fatalf("second create = %d %s", again.Code, again.Body.String())
	}
	// Consent update persists on the returned link view.
	consent := post("/consent", `{"consentText":"Updated consent."}`, csrf)
	if consent.Code != http.StatusOK {
		t.Fatalf("consent = %d %s", consent.Code, consent.Body.String())
	}
	if view := decodeIntakeSettings(t, consent.Body.String()); view.ConsentText != "Updated consent." || view.PublicLink != createdView.PublicLink {
		t.Fatalf("consent view = %+v", view)
	}
	// Rotate requires confirmation, then yields a new link.
	if unconfirmed := post("/rotate", `{"consentText":"Updated consent.","confirmed":false}`, csrf); unconfirmed.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed rotate = %d %s", unconfirmed.Code, unconfirmed.Body.String())
	}
	rotated := post("/rotate", `{"consentText":"Rotated consent.","confirmed":true}`, csrf)
	if rotated.Code != http.StatusOK {
		t.Fatalf("rotate = %d %s", rotated.Code, rotated.Body.String())
	}
	rotatedView := decodeIntakeSettings(t, rotated.Body.String())
	if rotatedView.PublicLink == createdView.PublicLink || rotatedView.ConsentText != "Rotated consent." {
		t.Fatalf("rotated = %+v", rotatedView)
	}
	// Disable requires confirmation, then clears the link; repeating conflicts.
	if unconfirmed := post("/disable", `{"confirmed":false}`, csrf); unconfirmed.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed disable = %d %s", unconfirmed.Code, unconfirmed.Body.String())
	}
	disabled := post("/disable", `{"confirmed":true}`, csrf)
	if disabled.Code != http.StatusOK {
		t.Fatalf("disable = %d %s", disabled.Code, disabled.Body.String())
	}
	if view := decodeIntakeSettings(t, disabled.Body.String()); view.Active || view.PublicLink != "" || view.LinkState != "none" {
		t.Fatalf("disabled = %+v", view)
	}
	if again := post("/disable", `{"confirmed":true}`, csrf); again.Code != http.StatusConflict {
		t.Fatalf("second disable = %d %s", again.Code, again.Body.String())
	}
	// Outsiders cannot mutate either.
	outsiderPost := intakeAuthorityRequest(handler, http.MethodPost, base+"/create", otherSession.Secret, otherSession.CSRFSecret, `{"consentText":"Please agree."}`)
	if outsiderPost.Code != http.StatusForbidden {
		t.Fatalf("outsider create = %d %s", outsiderPost.Code, outsiderPost.Body.String())
	}
	// Without the intake service the operation is unavailable (404), like legacy.
	noIntake := New(service, "service-secret", "https://app.example")
	if missing := intakeAuthorityRequest(noIntake, http.MethodGet, base, session.Secret, "", ""); missing.Code != http.StatusNotFound {
		t.Fatalf("unavailable = %d %s", missing.Code, missing.Body.String())
	}
}

func TestIntakeSettingsReadPostgresWithCatalog(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	service, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(ctx, boot.UserID, boot.WorkspaceID, "public_intake:manage")
	if err != nil {
		t.Fatal(err)
	}
	intakeService := intake.NewService(db, config.Postgres, service)
	intakeService.ConfigureCatalog()
	entry, err := catalog.NewService(db, service, nil).Create(ctx, actor, boot.WorkspaceID, "Consultation", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := intakeService.SetOfferingPublished(ctx, actor, boot.WorkspaceID, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithIntake(intakeService))
	base := fmt.Sprintf("/workspaces/%d/settings/intake", boot.WorkspaceID)
	read := intakeAuthorityRequest(handler, http.MethodGet, base, session.Secret, "", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"name":"Consultation"`) {
		t.Fatalf("read = %d %s", read.Code, read.Body.String())
	}
}
