package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPublicPromotionalWithdrawalSQLite(t *testing.T) {
	f := newClientDetailFixture(t)
	exercisePublicPromotionalWithdrawal(t, f.db, config.SQLite, f.auth, f.owner, f.client)
}

func TestPublicPromotionalWithdrawalPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clientsSvc := appclients.NewService(db, config.Postgres, auth, 50)
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	client, err := clientsSvc.Create(ctx, ownerActor, owner.WorkspaceID, appclients.Input{DisplayName: "Ada", Email: "ada@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	exercisePublicPromotionalWithdrawal(t, db, config.Postgres, auth, owner, client)
}

func exercisePublicPromotionalWithdrawal(t *testing.T, db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, owner identity.BootstrapResult, client appclients.Client) {
	t.Helper()
	ctx := context.Background()
	clientsSvc := appclients.NewService(db, driver, auth, 50)
	handler := New(auth, "service-secret", "https://app.example", WithClientDetail(clientsSvc))
	ownerPrincipal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "communication_preferences:create")
	if err != nil {
		t.Fatal(err)
	}
	grant := appclients.CommunicationPreferenceInput{Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff", PolicyVersion: "v1", Wording: "Promotional email"}
	if _, err := clientsSvc.RecordCommunicationPreference(ctx, ownerPrincipal, owner.WorkspaceID, client.ID, grant, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	token, err := clientsSvc.IssuePromotionalWithdrawal(ctx, ownerPrincipal, owner.WorkspaceID, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	request := func(token string, origin string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"token": token})
		req := httptest.NewRequest(http.MethodPost, prefix+"/public/promotional-withdrawal", strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer service-secret")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if got := request(token, "https://evil.example"); got.Code != http.StatusForbidden || strings.Contains(got.Body.String(), token) {
		t.Fatalf("bad origin = %d %s", got.Code, got.Body.String())
	}
	if got := request("invalid", "https://app.example"); got.Code != http.StatusOK || got.Body.String() != "{\"accepted\":true}\n" {
		t.Fatalf("invalid token = %d %q", got.Code, got.Body.String())
	}
	results := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(index int) { defer wg.Done(); results[index] = request(token, "https://app.example") }(i)
	}
	wg.Wait()
	for _, got := range results {
		if got.Code != http.StatusOK || got.Body.String() != "{\"accepted\":true}\n" || strings.Contains(got.Body.String(), token) {
			t.Fatalf("concurrent withdrawal = %d %q", got.Code, got.Body.String())
		}
	}
	var withdrawals int
	if err := db.QueryRow(database.Rebind(driver, `SELECT COUNT(*) FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = 'promotional' AND decision = 'withdrawn' AND actor_id IS NULL AND source = 'Recipient unsubscribe link'`), owner.WorkspaceID, client.ID).Scan(&withdrawals); err != nil || withdrawals != 1 {
		t.Fatalf("withdrawal rows = %d %v", withdrawals, err)
	}
	var stored string
	if err := db.QueryRow(database.Rebind(driver, `SELECT token_hash FROM client_promotional_withdrawal_tokens WHERE client_id = ?`), client.ID).Scan(&stored); err != nil || strings.Contains(stored, token) {
		t.Fatalf("stored hash = %q %v", stored, err)
	}
}
