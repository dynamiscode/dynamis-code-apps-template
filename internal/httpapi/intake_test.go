package httpapi_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	httpclients "example.com/dynamis-code/apps-template/internal/httpapi/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestPublicIntakeSubmission(t *testing.T) {
	_, db, _, _ := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members LIMIT 1`).Scan(&user, &workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(db, config.SQLite, auth).CreateStage(ctx, actor, workspace, engagement.StageInput{Name: "New", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(db, config.SQLite, auth)
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	token, err := svc.Create(ctx, actor, workspace, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	router := intakeHandler(t, db, auth, svc, config.SQLite)
	path := "/api/v1/intake/" + token
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES (?, 0)`, workspace); err != nil {
		t.Fatal(err)
	}
	blocked := serve(router, http.MethodPost, path, `{"name":"Visitor","email":"visitor@example.com","consent":true}`, "application/json")
	if blocked.Code != http.StatusServiceUnavailable || !strings.Contains(blocked.Body.String(), `"code":"intake-unavailable"`) {
		t.Fatalf("quota rejection: %d %s", blocked.Code, blocked.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	uncertain := serve(router, http.MethodPost, path, `{"name":"Visitor","email":"visitor@example.com","consent":true}`, "application/json")
	var audits int
	if uncertain.Code != http.StatusServiceUnavailable {
		t.Fatalf("uncertain capacity: %d %s", uncertain.Code, uncertain.Body.String())
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = ?`, workspace).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("uncertainty audit: %d %v", audits, err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET client_limit = NULL WHERE workspace_id = ?`, workspace); err != nil {
		t.Fatal(err)
	}
	response := serve(router, http.MethodPost, path, `{"name":"Visitor","email":"visitor@example.com","consent":true}`, "application/json")
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("submit: %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("submit headers = %v", response.Header())
	}
	response = serve(router, http.MethodPost, path, `{"website":"spam"}`, "application/json")
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM clients`).Scan(&count); err != nil || response.Code != http.StatusNoContent || response.Body.Len() != 0 || count != 1 {
		t.Fatalf("honeypot: status %d, clients %d, error %v", response.Code, count, err)
	}
	response = serve(router, http.MethodPost, path, `{"name":"Visitor","consent":false}`, "application/json")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid: %d", response.Code)
	}
	response = serve(router, http.MethodPost, path, `{"name":"Visitor","consent":true}`, "text/plain")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("content type: %d %s", response.Code, response.Body.String())
	}
	response = serve(router, http.MethodPost, path, `{"name":"Visitor","consent":true,"token":"body-token"}`, "application/json")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("body token: %d %s", response.Code, response.Body.String())
	}
	oversized := `{"name":"` + strings.Repeat("a", 1<<20) + `","consent":true}`
	response = serve(router, http.MethodPost, path, oversized, "application/json")
	if response.Code != http.StatusRequestEntityTooLarge || !strings.Contains(response.Body.String(), `"code":"body-too-large"`) {
		t.Fatalf("oversized: %d %s", response.Code, response.Body.String())
	}
	response = serve(router, http.MethodPost, "/api/v1/intake/unknown", `not-json`, "text/plain")
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown: %d %s", response.Code, response.Body.String())
	}
}

func TestPublicOfferingRESTDiscoveryAndConsent(t *testing.T) {
	_, db, _, _ := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members LIMIT 1`).Scan(&user, &workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(db, config.SQLite, auth).CreateStage(ctx, actor, workspace, engagement.StageInput{Name: "New", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(db, config.SQLite, auth)
	svc.ConfigureCatalog()
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	token, err := svc.Create(ctx, actor, workspace, "Displayed consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, workspace, "Published", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOfferingPublished(ctx, actor, workspace, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	router := intakeHandler(t, db, auth, svc, config.SQLite)
	path := "/api/v1/intake/" + token
	discovery := serve(router, http.MethodGet, path, "", "")
	var body struct {
		ConsentText    string            `json:"consentText"`
		ConsentVersion string            `json:"consentVersion"`
		Offerings      []intake.Offering `json:"offerings"`
	}
	if discovery.Code != http.StatusOK || json.Unmarshal(discovery.Body.Bytes(), &body) != nil || body.ConsentText != "Displayed consent" || body.ConsentVersion != intake.ConsentVersion(body.ConsentText) || len(body.Offerings) != 1 || body.Offerings[0].Name != "Published" {
		t.Fatalf("discovery: %d %s", discovery.Code, discovery.Body.String())
	}
	if discovery.Header().Get("Cache-Control") != "no-store" || strings.Contains(discovery.Body.String(), "workspace") {
		t.Fatalf("discovery privacy: %v %s", discovery.Header(), discovery.Body.String())
	}
	o := body.Offerings[0]
	submission := map[string]any{"name": "Visitor", "email": "visitor@example.com", "consent": true, "entryId": o.EntryID, "priceId": o.PriceID, "entryRevision": o.EntryRevision, "priceRevision": o.PriceRevision, "requestKey": strings.Repeat("0123456789abcdef", 2)}
	send := func() *httptest.ResponseRecorder {
		raw, err := json.Marshal(submission)
		if err != nil {
			t.Fatal(err)
		}
		return serve(router, http.MethodPost, path, string(raw), "application/json")
	}
	if got := send(); got.Code != http.StatusConflict {
		t.Fatalf("missing version: %d %s", got.Code, got.Body.String())
	}
	submission["consentVersion"] = "stale"
	if got := send(); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), `"code":"intake-consent-changed"`) {
		t.Fatalf("stale version: %d %s", got.Code, got.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM clients`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale created client: %d %v", count, err)
	}
	submission["consentVersion"] = body.ConsentVersion
	if got := send(); got.Code != http.StatusNoContent {
		t.Fatalf("valid offering: %d %s", got.Code, got.Body.String())
	}
	var text, version string
	if err := db.QueryRow(`SELECT intake_consent_text, intake_consent_version FROM clients`).Scan(&text, &version); err != nil || text != body.ConsentText || version != body.ConsentVersion {
		t.Fatalf("consent snapshot: %q %q %v", text, version, err)
	}
	var engagementID, entryID, priceID int64
	if err := db.QueryRow(`SELECT engagement_id, entry_id, price_id FROM intake_offering_requests`).Scan(&engagementID, &entryID, &priceID); err != nil || entryID != o.EntryID || priceID != o.PriceID {
		t.Fatalf("offering snapshot: %d %d %d %v", engagementID, entryID, priceID, err)
	}
	if got := send(); got.Code != http.StatusNoContent {
		t.Fatalf("retry: %d %s", got.Code, got.Body.String())
	}
	if got := serve(router, http.MethodGet, "/api/v1/intake/unknown", "", ""); got.Code != http.StatusNotFound {
		t.Fatalf("unknown discovery: %d", got.Code)
	}
	generic := serve(router, http.MethodPost, path, `{"name":"Generic","email":"generic@example.com","consent":true}`, "application/json")
	if generic.Code != http.StatusNoContent {
		t.Fatalf("generic submission: %d %s", generic.Code, generic.Body.String())
	}
	staleGeneric := serve(router, http.MethodPost, path, `{"name":"Stale","email":"stale@example.com","consent":true,"consentVersion":"stale"}`, "application/json")
	if staleGeneric.Code != http.StatusConflict {
		t.Fatalf("stale generic consent: %d %s", staleGeneric.Code, staleGeneric.Body.String())
	}
	if _, err := db.Exec(`UPDATE catalog_entries SET archived_at = '2026-01-01' WHERE id = ?`, entry.ID); err != nil {
		t.Fatal(err)
	}
	submission["requestKey"] = "0123456789abcdef0123456789abcdeg"
	if got := send(); got.Code != http.StatusNotFound {
		t.Fatalf("archived offering: %d %s", got.Code, got.Body.String())
	}
}

func TestPostgresPublicOfferingRESTDiscoveryAndConsent(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(db, config.Postgres, auth).CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "New", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(db, config.Postgres, auth)
	svc.ConfigureCatalog()
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	token, err := svc.Create(ctx, actor, owner.WorkspaceID, "Displayed consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	amount := "42.00"
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Published", nil, []catalog.PriceOption{{Mode: "fixed", Amount: &amount, Currency: "USD", Variant: "Standard", Eligibility: "Adults"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOfferingPublished(ctx, actor, owner.WorkspaceID, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	router := intakeHandler(t, db, auth, svc, config.Postgres)
	path := "/api/v1/intake/" + token
	discovery := serve(router, http.MethodGet, path, "", "")
	var body struct {
		ConsentVersion string            `json:"consentVersion"`
		Offerings      []intake.Offering `json:"offerings"`
	}
	if discovery.Code != http.StatusOK || json.Unmarshal(discovery.Body.Bytes(), &body) != nil || len(body.Offerings) != 1 || body.Offerings[0].Amount == nil || *body.Offerings[0].Amount != "42.00" {
		t.Fatalf("postgres discovery: %d %s", discovery.Code, discovery.Body.String())
	}
	offering := body.Offerings[0]
	payload, err := json.Marshal(map[string]any{"name": "Visitor", "email": "visitor@example.com", "consent": true, "consentVersion": body.ConsentVersion, "entryId": offering.EntryID, "priceId": offering.PriceID, "entryRevision": offering.EntryRevision, "priceRevision": offering.PriceRevision, "requestKey": "postgres-request-key-0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	response := serve(router, http.MethodPost, path, string(payload), "application/json")
	if response.Code != http.StatusNoContent {
		t.Fatalf("postgres offering submit: %d %s", response.Code, response.Body.String())
	}
	var clients, engagements, snapshots int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM clients), (SELECT COUNT(*) FROM engagements), (SELECT COUNT(*) FROM intake_offering_requests WHERE offering_name = 'Published' AND price_amount = '42.00')`).Scan(&clients, &engagements, &snapshots); err != nil || clients != 1 || engagements != 1 || snapshots != 1 {
		t.Fatalf("postgres counts: %d %d %d %v", clients, engagements, snapshots, err)
	}
}

func TestPostgresPublicIntakeQuotaRecovery(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(db, config.Postgres, auth).CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "New", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(db, config.Postgres, auth)
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	token, err := svc.Create(ctx, actor, owner.WorkspaceID, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	router := intakeHandler(t, db, auth, svc, config.Postgres)
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 0)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/intake/" + token
	body := `{"name":"Visitor","email":"visitor@example.com","consent":true}`
	blocked := serve(router, http.MethodPost, path, body, "application/json")
	if blocked.Code != http.StatusServiceUnavailable || !strings.Contains(blocked.Body.String(), `"code":"intake-unavailable"`) {
		t.Fatalf("quota rejection: %d %s", blocked.Code, blocked.Body.String())
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET client_limit = NULL WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	result := serve(router, http.MethodPost, path, body, "application/json")
	if result.Code != http.StatusNoContent {
		t.Fatalf("submit after limit removal: %d %s", result.Code, result.Body.String())
	}
}
func intakeHandler(t *testing.T, db *sql.DB, auth *identity.Service, service *intake.Service, driver config.DatabaseDriver) http.Handler {
	t.Helper()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(httpapi.Core{DB: db, Identity: auth, Config: cfg.HTTP})
	services := httpclients.Services{
		Clients:    appclients.NewService(db, driver, auth, 50),
		Engagement: engagement.NewService(db, driver, auth),
		Intake:     service,
	}
	if err := httpclients.Register(router, services); err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	if err := httpapi.MountUseCaseAPIRoutes(router, registry, kernel, usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
	return router.Handler()
}
