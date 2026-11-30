package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestClientEventsAreAcceptedAsSubscriptions(t *testing.T) {
	events := []string{"client.created", "client.updated", "client.archived", "client.deleted"}
	if _, err := validateEvents(events); err != nil {
		t.Fatalf("validateEvents(%v) = %v", events, err)
	}
}
func TestDeletedWebhookRechecksCreatorAndCurrentAuthority(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name: "Own client webhook", Grants: []identity.RoleGrant{
			{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
			{Permission: "clients:create"}, {Permission: "webhooks:create"},
		},
	}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "creator@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	token, err := auth.CreateAPIToken(ctx, actor, "delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		received = append(received, string(payload))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	queue := jobs.NewQueue(db, config.SQLite, nil)
	service := NewService(db, config.SQLite, auth, testKeyring(), queue)
	service.client = server.Client()
	hook, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "deleted", URL: server.URL, Events: []string{"client.deleted"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clientsService := clients.NewService(db, config.SQLite, auth, 50, service)
	createAndDelete := func(creator identity.Principal, name string) (int64, string) {
		t.Helper()
		client, err := clientsService.Create(ctx, creator, owner.WorkspaceID, clients.Input{DisplayName: name}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if err := clientsService.Delete(ctx, owner, owner.WorkspaceID, client.ID, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		var delivery int64
		var payload string
		if err := db.QueryRow(`SELECT id, payload FROM webhook_deliveries WHERE webhook_id = ? ORDER BY id DESC LIMIT 1`, hook.ID).Scan(&delivery, &payload); err != nil {
			t.Fatal(err)
		}
		return delivery, payload
	}
	ownDelivery, ownPayload := createAndDelete(actor, "Own client")
	var tombstone int64
	if err := db.QueryRow(`SELECT MAX(id) FROM client_events WHERE workspace_id = ? AND event_type = 'deleted'`, owner.WorkspaceID).Scan(&tombstone); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x + 1 FROM n WHERE x < 1001)
		INSERT INTO client_events (workspace_id, client_id, event_type, client_version, occurred_at, created_by_user_id)
		SELECT ?, x + 100000, 'updated', 1, '2099-01-01T00:00:00.000000000Z', ? FROM n`, owner.WorkspaceID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := clientsService.Create(ctx, owner, owner.WorkspaceID, clients.Input{DisplayName: "Trigger retention"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var retained int
	if err := db.QueryRow(`SELECT COUNT(*) FROM client_events WHERE id = ?`, tombstone).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("old deletion retained = %d, %v", retained, err)
	}
	if err := service.deliverOne(ctx, owner.WorkspaceID, ownDelivery, 1); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || strings.Contains(received[0], "_deletedClient") || !strings.Contains(received[0], "Own client") {
		t.Fatalf("delivered payload = %v", received)
	}
	_, otherPayload := createAndDelete(owner, "Other client")
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(hook.ID), otherPayload); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("other creator authorized: %v", err)
	}
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(hook.ID), ownPayload); err != nil {
		t.Fatalf("authorized deletion after pruning: %v", err)
	}
	_, pending := createAndDelete(actor, "Pending client")
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(hook.ID), pending); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked authority authorized: %v", err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = ?`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(hook.ID), pending); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("deleted creator authorized: %v", err)
	}
}
func TestBrowserCreateConcurrentReplayAndExpiry(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	tokenID := webhookTestToken(t, auth, owner)
	nonce, err := service.BrowserForm("session", owner.WorkspaceID, "create", 0)
	if err != nil {
		t.Fatal(err)
	}
	input := CreateInput{Name: "hook", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: tokenID, Browser: &BrowserMutation{Token: nonce, SessionID: "session"}}
	wrongSession := input
	wrongSession.Browser = &BrowserMutation{Token: nonce, SessionID: "other-session"}
	if _, err := service.Create(ctx, owner, owner.WorkspaceID, wrongSession, identity.AuditContext{}); !errors.Is(err, ErrBrowserReplay) {
		t.Fatalf("other session = %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Create(ctx, owner, owner.WorkspaceID, input, identity.AuditContext{})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success, replay := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrBrowserReplay) {
			replay++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || replay != 1 {
		t.Fatalf("concurrent create: success=%d replay=%d", success, replay)
	}
	registered, err := service.List(ctx, owner, owner.WorkspaceID)
	if err != nil || len(registered) != 1 {
		t.Fatalf("registered webhooks = %d, %v", len(registered), err)
	}

	data, err := json.Marshal(browserForm{Session: "session", Workspace: owner.WorkspaceID, Action: "create", Expires: time.Now().Add(-time.Second).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	sealed, version, err := service.secrets.Seal(string(data))
	if err != nil {
		t.Fatal(err)
	}
	input.Browser = &BrowserMutation{Token: fmt.Sprintf("%d.%s", version, sealed), SessionID: "session"}
	if _, err := service.Create(ctx, owner, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, ErrBrowserReplay) {
		t.Fatalf("expired create = %v", err)
	}
}

func TestBrowserRotateConcurrentReplay(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	created, err := service.Create(ctx, owner, owner.WorkspaceID, CreateInput{Name: "hook", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: webhookTestToken(t, auth, owner)}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := service.BrowserForm("session", owner.WorkspaceID, "rotate", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	browser := BrowserMutation{Token: nonce, SessionID: "session"}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.RotateSecretFromBrowser(ctx, owner, owner.WorkspaceID, created.ID, identity.AuditContext{}, browser)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success, replay := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrBrowserReplay) {
			replay++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || replay != 1 {
		t.Fatalf("concurrent rotate: success=%d replay=%d", success, replay)
	}
}

func TestPostgresBrowserMutationConcurrentReplay(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: databaseURL, MaxOpenConns: 8, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, $2) RETURNING id`, "webhook-replay-"+now.Format("20060102150405.000000000")+"@example.com", now.Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, user) })
	var workspace identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Webhook replay", now.Format(time.RFC3339Nano)).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = $1`, workspace) })
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, workspace, user, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, "webhooks:create")
	if err != nil {
		t.Fatal(err)
	}
	actor.AuthMethod = "test"
	token, err := auth.CreateAPIToken(ctx, actor, "delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	services := [2]*Service{
		NewService(db, config.Postgres, auth, testKeyring(), nil),
		NewService(db, config.Postgres, auth, testKeyring(), nil),
	}
	nonce, err := services[0].BrowserForm("session", workspace, "create", 0)
	if err != nil {
		t.Fatal(err)
	}
	input := CreateInput{Name: "hook", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID, Browser: &BrowserMutation{Token: nonce, SessionID: "session"}}
	type result struct {
		id     WebhookID
		secret string
		err    error
	}
	race := func(run func(*Service) result) []result {
		t.Helper()
		start := make(chan struct{})
		ready := make(chan struct{}, 2)
		results := make(chan result, 2)
		for _, service := range services {
			go func(service *Service) {
				ready <- struct{}{}
				<-start
				results <- run(service)
			}(service)
		}
		<-ready
		<-ready
		close(start)
		return []result{<-results, <-results}
	}
	checkRace := func(results []result) result {
		t.Helper()
		var winner result
		successes := 0
		for _, got := range results {
			if got.err == nil {
				successes++
				winner = got
				if got.secret == "" {
					t.Fatal("successful mutation did not return its secret")
				}
				continue
			}
			if got.secret != "" {
				t.Fatal("rejected mutation returned a secret")
			}
			var state interface{ SQLState() string }
			if !errors.Is(got.err, ErrBrowserReplay) && !(errors.As(got.err, &state) && state.SQLState() == "40001") {
				t.Fatalf("unexpected concurrent mutation error: %v", got.err)
			}
		}
		if successes != 1 {
			t.Fatalf("successful mutations = %d, want 1", successes)
		}
		return winner
	}
	created := checkRace(race(func(service *Service) result {
		hook, err := service.Create(ctx, actor, workspace, input, identity.AuditContext{})
		return result{id: hook.ID, secret: hook.Secret, err: err}
	}))
	if created.id == 0 {
		t.Fatal("created webhook ID is missing")
	}
	if replayed, err := services[1].Create(ctx, actor, workspace, input, identity.AuditContext{}); !errors.Is(err, ErrBrowserReplay) || replayed.Secret != "" {
		t.Fatalf("create replay returned error %v and secret present %t", err, replayed.Secret != "")
	}
	changed := input
	changed.Name = "changed"
	if replayed, err := services[1].Create(ctx, actor, workspace, changed, identity.AuditContext{}); !errors.Is(err, ErrBrowserReplay) || replayed.Secret != "" {
		t.Fatalf("changed create replay returned error %v and secret present %t", err, replayed.Secret != "")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM webhooks WHERE workspace_id = $1`, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created webhook count = %d, %v", count, err)
	}
	rotateNonce, err := services[0].BrowserForm("session", workspace, "rotate", created.id)
	if err != nil {
		t.Fatal(err)
	}
	browser := BrowserMutation{Token: rotateNonce, SessionID: "session"}
	rotated := checkRace(race(func(service *Service) result {
		secret, err := service.RotateSecretFromBrowser(ctx, actor, workspace, created.id, identity.AuditContext{}, browser)
		return result{secret: secret, err: err}
	}))
	if rotated.secret == created.secret {
		t.Fatal("rotation did not replace the secret")
	}
	if secret, err := services[1].RotateSecretFromBrowser(ctx, actor, workspace, created.id, identity.AuditContext{}, browser); !errors.Is(err, ErrBrowserReplay) || secret != "" {
		t.Fatalf("rotate replay returned error %v and secret present %t", err, secret != "")
	}
	if secret, err := services[1].RotateSecretFromBrowser(ctx, actor, workspace, created.id+1, identity.AuditContext{}, browser); !errors.Is(err, ErrBrowserReplay) || secret != "" {
		t.Fatalf("changed target replay returned error %v and secret present %t", err, secret != "")
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = $1 AND event_type = 'webhook.secret.rotated'`, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("rotation count = %d, %v", count, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, workspace, user); err != nil {
		t.Fatal(err)
	}
	if secret, err := services[0].RotateSecretFromBrowser(ctx, actor, workspace, created.id, identity.AuditContext{}, browser); !errors.Is(err, identity.ErrForbidden) || secret != "" {
		t.Fatalf("revoked authority returned error %v and secret present %t", err, secret != "")
	}
}

func TestWebhookTokenScopeSnapshotAndDeliveryRechecks(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	token, err := auth.CreateAPIToken(ctx, owner, "trigger", []identity.Permission{"webhooks:create", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.AuthenticateAPIToken(ctx, token.Secret, "webhooks:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"webhooks:create", "clients:read", "client_fields:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "snapshot", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Example', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"data": map[string]any{"id": id.EncodeKey(id.TypeClient, client), "customValues": map[string]string{"field": "private"}}})
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(created.ID), string(payload))
	if err != nil || strings.Contains(filtered, "private") {
		t.Fatalf("scope added after authentication exposed custom fields: %v", err)
	}
	fullActor, err := auth.AuthenticateAPIToken(ctx, token.Secret, "webhooks:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := service.Create(ctx, fullActor, owner.WorkspaceID, CreateInput{Name: "full snapshot", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	fullPayload, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(full.ID), string(payload))
	if err != nil || !strings.Contains(fullPayload, "private") {
		t.Fatalf("originally authorized custom fields were omitted: %v", err)
	}
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"webhooks:create", "client_fields:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(created.ID), string(payload)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("narrowed trigger allowed delivery: %v", err)
	}
	if err := auth.RevokeAPIToken(ctx, owner, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.authorizedPayload(ctx, owner.WorkspaceID, int64(created.ID), string(payload)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked trigger allowed delivery: %v", err)
	}
}

func TestWebhookSessionCanOnlyDesignateOwnCredential(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	ownToken := webhookTestToken(t, auth, owner)
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.AuthenticateSessionForWorkspace(ctx, session.Secret, owner.WorkspaceID, "webhooks:create")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var otherUser identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other@example.com", now).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'admin', ?)`, owner.WorkspaceID, otherUser, now); err != nil {
		t.Fatal(err)
	}
	other, err := auth.Authorize(ctx, otherUser, owner.WorkspaceID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := auth.CreateAPIToken(ctx, other, "other member", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	input := CreateInput{Name: "session", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: otherToken.ID}
	if value, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || value.Secret != "" {
		t.Fatalf("session designated another member's token: %v", err)
	}
	input.TokenID = ownToken
	if value, err := service.Create(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); err != nil || value.Secret == "" {
		t.Fatalf("session could not designate its own token: %v", err)
	}
}
