package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

func TestHTTPContracts(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)

	live := serve(handler, http.MethodGet, "/health/live", "", "")
	if live.Code != http.StatusOK || live.Header().Get("X-Request-ID") == "" ||
		live.Header().Get("X-Content-Type-Options") != "nosniff" ||
		live.Header().Get("Permissions-Policy") != "tools=(self)" ||
		live.Header().Get("Origin-Agent-Cluster") != "?1" {
		t.Fatalf("liveness response = %d, headers %v", live.Code, live.Header())
	}
	missing := serve(handler, http.MethodGet, "/missing", "", "")
	assertProblem(t, missing, http.StatusNotFound, "not-found")

	collection := "/api/v1/workspaces/" + workspaceID + "/clients"
	created := serveAuthorized(handler, http.MethodPost, collection, `{"displayName":"First"}`, token, nil)
	if created.Code != http.StatusCreated || created.Header().Get("ETag") != `"v1"` {
		t.Fatalf("create response = %d, %s", created.Code, created.Body.String())
	}
	var client clients.Client
	if err := json.Unmarshal(created.Body.Bytes(), &client); err != nil {
		t.Fatal(err)
	}
	exported := serveAuthorized(handler, http.MethodGet,
		"/api/v1/workspaces/"+workspaceID+"/export", "", token, nil)
	if exported.Code != http.StatusOK || exported.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(exported.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(exported.Body.String(), `"formatVersion":"dynamis-code.workspace/v1"`) ||
		strings.Contains(exported.Body.String(), token) {
		t.Fatalf("export response = %d, headers %v, body %s", exported.Code, exported.Header(), exported.Body.String())
	}
	searched := serveAuthorized(handler, http.MethodGet, collection+"?limit=1&sort=displayName&filter=displayName%3Acontains%3AFirst", "", token, nil)
	if searched.Code != http.StatusOK || !strings.Contains(searched.Body.String(), client.ID.String()) {
		t.Fatalf("search response = %d, %s", searched.Code, searched.Body.String())
	}

	resource := collection + "/" + client.ID.String()
	got := serveAuthorized(handler, http.MethodGet, resource, "", token, nil)
	if got.Code != http.StatusOK || got.Header().Get("ETag") != `"v1"` {
		t.Fatalf("get response = %d, %s", got.Code, got.Body.String())
	}
	withoutPrecondition := serveAuthorized(handler, http.MethodPatch, resource, `{"phone":"+1"}`, token, nil)
	assertProblem(t, withoutPrecondition, http.StatusPreconditionRequired, "precondition-required")
	updated := serveAuthorized(handler, http.MethodPatch, resource, `{"phone":"+1"}`, token, map[string]string{"If-Match": `"v1"`})
	if updated.Code != http.StatusOK || updated.Header().Get("ETag") != `"v2"` {
		t.Fatalf("update response = %d, %s", updated.Code, updated.Body.String())
	}
	stale := serveAuthorized(handler, http.MethodPatch, resource, `{"notes":"stale"}`, token, map[string]string{"If-Match": `"v1"`})
	assertProblem(t, stale, http.StatusPreconditionFailed, "precondition-failed")
	deleted := serveAuthorized(handler, http.MethodDelete, resource, "", token, map[string]string{"If-Match": `"v2"`})
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete response = %d, %s", deleted.Code, deleted.Body.String())
	}
	assertProblem(t, serveAuthorized(handler, http.MethodGet, resource, "", token, nil), http.StatusNotFound, "not-found")
	wrongWorkspace := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/00000000000000000000000000000000/clients", "", token, nil)
	assertProblem(t, wrongWorkspace, http.StatusNotFound, "not-found")

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ready := serve(handler, http.MethodGet, "/health/ready", "", "")
	if ready.Code != http.StatusServiceUnavailable || strings.Contains(ready.Body.String(), "sql") {
		t.Fatalf("readiness response = %d, %s", ready.Code, ready.Body.String())
	}
}

func TestAuthenticatedSessionResponseIsNotCacheable(t *testing.T) {
	h := &handler{}
	writer := httptest.NewRecorder()
	h.writeAuthenticatedSession(writer, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil), identity.NewSession{
		Session: identity.Session{ExpiresAt: time.Now().Add(time.Hour)},
		Secret:  "session-secret", CSRFSecret: "csrf-secret",
	})
	if got := writer.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	found := map[string]bool{"session": false, "csrf": false}
	for _, cookie := range writer.Result().Cookies() {
		if _, ok := found[cookie.Name]; ok {
			if !cookie.Secure {
				t.Fatalf("%s cookie Secure = false", cookie.Name)
			}
			found[cookie.Name] = true
		}
	}
	if !found["session"] || !found["csrf"] {
		t.Fatalf("missing authentication cookies: %v", found)
	}
}

func TestMFAStatusResponseIsNotCacheable(t *testing.T) {
	handler, _, _, _ := testHandler(t)
	response := serve(handler, http.MethodGet, "/api/v1/auth/mfa/status", "", "")
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestHTTPBoundaries(t *testing.T) {
	handler, _, _, _ := testHandler(t)
	large := serve(handler, http.MethodPost, "/api/v1/auth/login", `{"email":"`+strings.Repeat("a", 2048)+`"}`, "application/json")
	assertProblem(t, large, http.StatusRequestEntityTooLarge, "body-too-large")

	limited := newRateLimiter(2, 1)
	limited.window = time.Minute
	next := requestIDMiddleware(rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), limited))
	if serve(next, http.MethodPost, "/api/v1/auth/login", "", "").Code != http.StatusNoContent {
		t.Fatal("first authentication request rejected")
	}
	rateLimited := serve(next, http.MethodPost, "/api/v1/auth/login", "", "")
	assertProblem(t, rateLimited, http.StatusTooManyRequests, "rate-limited")
	if rateLimited.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After missing")
	}
	publicLimiter := newRateLimiter(1, 1)
	publicNext := requestIDMiddleware(rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), publicLimiter))
	if serve(publicNext, http.MethodGet, "/share/public-token", "", "").Code != http.StatusNoContent {
		t.Fatal("first public share request rejected")
	}
	publicRateLimited := serve(publicNext, http.MethodGet, "/share/public-token", "", "")
	assertProblem(t, publicRateLimited, http.StatusTooManyRequests, "rate-limited")

	timed := requestIDMiddleware(timeoutMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}), time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil))))
	for i := 0; i < 5; i++ {
		assertProblem(t, serve(timed, http.MethodGet, "/slow", "", ""), http.StatusGatewayTimeout, "request-timeout")
	}
	panicked := requestIDMiddleware(timeoutMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("private failure")
	}), time.Second, slog.New(slog.NewTextHandler(io.Discard, nil))))
	result := serve(panicked, http.MethodGet, "/panic", "", "")
	assertProblem(t, result, http.StatusInternalServerError, "internal-error")
	if strings.Contains(result.Body.String(), "private failure") {
		t.Fatal("panic detail leaked")
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	concurrent := requestIDMiddleware(concurrencyMiddleware(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			writer.WriteHeader(http.StatusNoContent)
		},
	), 1))
	done := make(chan struct{})
	go func() {
		defer close(done)
		serve(concurrent, http.MethodGet, "/first", "", "")
	}()
	<-entered
	concurrencyLimited := serve(concurrent, http.MethodGet, "/second", "", "")
	assertProblem(t, concurrencyLimited, http.StatusTooManyRequests, "concurrency-limit")
	if concurrencyLimited.Header().Get("Retry-After") != "1" {
		t.Fatal("concurrency Retry-After missing")
	}
	close(release)
	<-done
}

func TestIdentityRESTContracts(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID

	members := serveAuthorized(handler, http.MethodGet, base+"/members", "", token, nil)
	if members.Code != http.StatusOK || !strings.Contains(members.Body.String(), "owner@example.com") {
		t.Fatalf("members = %d, %s", members.Code, members.Body.String())
	}
	var userID int64
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, NULL, ?) RETURNING id`, "zmember@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, identity.ParseWorkspaceIDOrZero(workspaceID), userID, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	members = serveAuthorized(handler, http.MethodGet, base+"/members", "", token, nil)
	if members.Code != http.StatusOK || !strings.Contains(members.Body.String(), "zmember@example.com") || strings.Contains(members.Body.String(), "nextCursor") {
		t.Fatalf("default members response = %d %s", members.Code, members.Body.String())
	}
	var firstPage struct {
		Members []memberResponse `json:"members"`
		Total   int              `json:"total"`
		Page    int              `json:"page"`
	}
	paged := serveAuthorized(handler, http.MethodGet, base+"/members?limit=1", "", token, nil)
	if paged.Code != http.StatusOK || json.Unmarshal(paged.Body.Bytes(), &firstPage) != nil || len(firstPage.Members) != 1 || firstPage.Total < 2 || firstPage.Page != 1 {
		t.Fatalf("first members page = %d, %+v: %s", paged.Code, firstPage, paged.Body.String())
	}
	secondPage := serveAuthorized(handler, http.MethodGet, base+"/members?limit=1&page=2", "", token, nil)
	if secondPage.Code != http.StatusOK || !strings.Contains(secondPage.Body.String(), "zmember@example.com") {
		t.Fatalf("second members page = %d: %s", secondPage.Code, secondPage.Body.String())
	}
	for _, query := range []string{"?page=bad", "?page=0", "?limit=0", "?limit=1&limit=2"} {
		assertProblem(t, serveAuthorized(handler, http.MethodGet, base+"/members"+query, "", token, nil), http.StatusBadRequest, "invalid-request")
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'invite-role', 1, 'Invitation role', '[]', '[]')`, identity.ParseWorkspaceIDOrZero(workspaceID)); err != nil {
		t.Fatal(err)
	}
	invitation := serveAuthorized(handler, http.MethodPost, base+"/invitations", `{"email":"invitee@example.com","role":"member","roleIds":["invite-role"],"lifetimeSeconds":3600}`, token, nil)
	if invitation.Code != http.StatusCreated || !strings.Contains(invitation.Body.String(), "invitationUrl") || strings.Contains(invitation.Body.String(), "secret") {
		t.Fatalf("invitation response status = %d", invitation.Code)
	}
	var invite struct {
		Invitation struct {
			ID string `json:"id"`
		} `json:"invitation"`
		URL string `json:"invitationUrl"`
	}
	if err := json.Unmarshal(invitation.Body.Bytes(), &invite); err != nil || invite.Invitation.ID == "" || invite.URL == "" {
		t.Fatalf("invitation response missing id or link: %v", err)
	}
	invitations := serveAuthorized(handler, http.MethodGet, base+"/invitations", "", token, nil)
	if invitations.Code != http.StatusOK || !strings.Contains(invitations.Body.String(), "invitee@example.com") || !strings.Contains(invitations.Body.String(), `"availableRoles"`) || !strings.Contains(invitations.Body.String(), `"invite-role"`) {
		t.Fatalf("invitations = %d, %s", invitations.Code, invitations.Body.String())
	}
	createdToken := serveAuthorized(handler, http.MethodPost, base+"/tokens", `{"name":"machine","scopes":["resources:read"]}`, token, nil)
	if createdToken.Code != http.StatusCreated || !strings.Contains(createdToken.Body.String(), "secret") {
		t.Fatalf("token create = %d, %s", createdToken.Code, createdToken.Body.String())
	}
	var tokenResponse struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(createdToken.Body.Bytes(), &tokenResponse); err != nil || tokenResponse.Secret == "" {
		t.Fatal("token secret missing")
	}
	tokens := serveAuthorized(handler, http.MethodGet, base+"/tokens", "", token, nil)
	if tokens.Code != http.StatusOK || strings.Contains(tokens.Body.String(), tokenResponse.Secret) {
		t.Fatalf("token list leaked secret: %d, %s", tokens.Code, tokens.Body.String())
	}
	login := serve(handler, http.MethodPost, "/api/v1/auth/login", `{"email":"owner@example.com","password":"long-enough-password"}`, "application/json")
	if login.Code != http.StatusOK {
		t.Fatalf("session login = %d, %s", login.Code, login.Body.String())
	}
	sessions := serveAuthorized(handler, http.MethodGet, "/api/v1/sessions", "", token, nil)
	if sessions.Code != http.StatusOK || strings.Contains(sessions.Body.String(), "csrf") || strings.Contains(sessions.Body.String(), tokenResponse.Secret) {
		t.Fatalf("sessions = %d, %s", sessions.Code, sessions.Body.String())
	}
	var sessionPage struct {
		Sessions []struct {
			ID string `json:"id"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(sessions.Body.Bytes(), &sessionPage); err != nil || len(sessionPage.Sessions) == 0 {
		t.Fatalf("session response = %+v, %v", sessionPage, err)
	}
	if revoked := serveAuthorized(handler, http.MethodDelete, "/api/v1/sessions/"+sessionPage.Sessions[0].ID, "", token, nil); revoked.Code != http.StatusNoContent {
		t.Fatalf("session revoke = %d, %s", revoked.Code, revoked.Body.String())
	}
	var newUser int64
	if err := db.QueryRow("INSERT INTO users (email, password_hash, created_at) VALUES (?, NULL, ?) RETURNING id", "member@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&newUser); err != nil {
		t.Fatal(err)
	}
	workspaceKey, err := identity.ParseWorkspaceID(workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var memberKey int64
	if err := db.QueryRow("INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id", workspaceKey, newUser, "member", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberKey); err != nil {
		t.Fatal(err)
	}
	memberPath := base + "/members/" + identity.MemberID(memberKey).String()
	viewer := serveAuthorized(handler, http.MethodPatch, memberPath, `{"role":"viewer"}`, token, nil)
	if viewer.Code != http.StatusBadRequest {
		t.Fatalf("viewer status = %d", viewer.Code)
	}
	changed := serveAuthorized(handler, http.MethodPatch, memberPath, `{"role":"admin"}`, token, nil)
	if changed.Code != http.StatusNoContent {
		t.Fatalf("member role = %d, %s", changed.Code, changed.Body.String())
	}
	removed := serveAuthorized(handler, http.MethodDelete, memberPath, "", token, nil)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("member remove = %d, %s", removed.Code, removed.Body.String())
	}
}

func testHandler(t *testing.T) (http.Handler, *sql.DB, string, string) {
	t.Helper()
	return testHandlerWithStorage(t, nil)
}

// testHandlerWithStorage adjusts the storage configuration before the file
// service starts, for tests that need a different object store driver.
func testHandlerWithStorage(t *testing.T, storage func(*config.Storage)) (http.Handler, *sql.DB, string, string) {
	return testHandlerWithBodyLimit(t, storage, "1024")
}

func testHandlerWithBodyLimit(t *testing.T, storage func(*config.Storage), bodyLimit string) (http.Handler, *sql.DB, string, string) {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(key string) (string, bool) {
		if key == "HTTP_MAX_BODY_BYTES" {
			return bodyLimit, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.Storage.LocalPath = t.TempDir()
	if storage != nil {
		storage(&cfg.Storage)
	}
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, principal, "test", []identity.Permission{
		identity.WorkspaceRead, identity.WorkspaceUpdate, identity.WorkspaceExport, "exports:create",
		identity.OwnershipTransfer, identity.MembersRead, identity.MembersManage,
		identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign,
		"invitations:read", "invitations:create", "invitations:resend", "invitations:delete", "members:delete", identity.WebhooksRead, identity.WebhooksManage, "webhooks:create", "webhooks:delete", "webhooks:rotate",
		identity.ResourcesRead, identity.ResourcesWrite, identity.SCIMManage,
		"files:read", "files:create",
		"scheduling_resources:read", "scheduling_resources:create", "scheduling_resources:update",
		"working_hours:read", "working_hours:update", "bookings:read", "bookings:create", "bookings:update",
		"catalog_entries:read", "catalog_entries:create", "catalog_entries:update", "catalog_entries:archive", "catalog_entries:restore", "catalog_entries:delete",
		"prices:read", "prices:create", "prices:update", "prices:delete", "currencies:read", "currencies:update",
		"engagements:read", "engagements:create", "engagements:update", "engagements:delete",
		"engagement_stages:read", "engagement_stages:create", "engagement_stages:update", "engagement_stages:archive",
		"clients:read", "clients:create", "clients:update", "clients:archive", "clients:restore", "clients:delete",
		"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete",
		"transactions:read", "transactions:create", "transactions:update", "transactions:void", "transaction_totals:read",
		"payment_methods:read", "payment_methods:create", "payment_methods:update",
		"expense_categories:read", "expense_categories:create", "expense_categories:update", "expense_categories:archive",
	}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	oidc, err := identity.NewOIDCRegistry(ctx, cfg.OIDC)
	if err != nil {
		t.Fatal(err)
	}
	jobQueue := jobs.NewQueue(db, cfg.Database.Driver, nil)
	webhookService := webhooks.NewService(db, cfg.Database.Driver, auth, secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion), jobQueue)
	if err := jobQueue.Register(webhooks.JobKind, webhookService.HandleJob); err != nil {
		t.Fatal(err)
	}
	if err := jobQueue.RegisterExhausted(webhooks.JobKind, webhookService.HandleExhaustedJob); err != nil {
		t.Fatal(err)
	}
	objectStore, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	fileService := appfiles.NewService(db, cfg.Database.Driver, auth, objectStore,
		cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, cfg.Storage.S3Prefix)
	handler, err := NewHandlerWithEngagement(db, auth,
		portability.NewService(db, cfg.Database.Driver, auth, cfg.Data.ExportMaxRecords, cfg.Data.ExportMaxBytes, nil),
		oidc, cfg.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), webhookService, fileService, "", nil, engagement.NewService(db, cfg.Database.Driver, auth),
		clients.NewService(db, cfg.Database.Driver, auth, cfg.Data.ClientFieldsMaxPerWorkspace, webhookService))
	if err != nil {
		t.Fatal(err)
	}
	return handler, db, owner.WorkspaceID.String(), token.Secret
}

func serve(handler http.Handler, method, target, body, contentType string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func serveAuthorized(handler http.Handler, method, target, body, token string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if response.Code != status || response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("problem response = %d %s, %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	var value problem
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if value.Status != status || value.Code != code || value.RequestID == "" || value.Type == "" || value.Instance == "" {
		t.Fatalf("problem = %+v", value)
	}
}

func TestPublicSharePathIsRedactedFromLogs(t *testing.T) {
	if got := logPath("/share/secret-token"); got != "/share/[redacted]" {
		t.Fatalf("logPath() = %q", got)
	}
	if got := logPath("/workspaces/example/items"); got != "/workspaces/example/items" {
		t.Fatalf("ordinary logPath() = %q", got)
	}
	for path, want := range map[string]string{
		"/intake/intake-secret":                    "/intake/[redacted]",
		"/api/v1/intake/intake-secret":             "/api/v1/intake/[redacted]",
		"/invitations/invite-secret":               "/invitations/[redacted]",
		"/invitations/invite-secret/sign-in":       "/invitations/[redacted]/sign-in",
		"/invitations/proof-secret/verify":         "/invitations/[redacted]",
		"/invitations/continue":                    "/invitations/continue",
		"/invitations/continue/unexpected":         "/invitations/[redacted]",
		"/invitations/another-secret/register":     "/invitations/[redacted]/register",
		"/managed-invitations/invite-secret":       "/managed-invitations/[redacted]",
		"/managed-invitations/verify/proof-secret": "/managed-invitations/verify/[redacted]",
		"/managed-invitations/continue":            "/managed-invitations/continue",
	} {
		if got := logPath(path); got != want {
			t.Errorf("logPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestTimeoutMiddlewareContextDoneRace(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	timed := requestIDMiddleware(timeoutMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}), time.Nanosecond, logger))

	var wg sync.WaitGroup
	for worker := 0; worker < 20; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				req := httptest.NewRequest(http.MethodGet, "/slow", nil).WithContext(ctx)
				rec := httptest.NewRecorder()
				timed.ServeHTTP(rec, req)
				assertProblem(t, rec, http.StatusGatewayTimeout, "request-timeout")
			}
		}()
	}
	wg.Wait()
}
