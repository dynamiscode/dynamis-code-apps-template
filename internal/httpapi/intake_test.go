package httpapi_test

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"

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
