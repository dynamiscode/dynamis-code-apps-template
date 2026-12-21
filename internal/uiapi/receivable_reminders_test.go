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

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestReceivableReminderRESTAuthorizationSettingsAndReconciliation(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "reminder-rest@example.com", Password: "long-enough-password", WorkspaceName: "Reminders"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone='UTC' WHERE id=?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, `[{"Permission":"clients:read"},{"Permission":"finance_accounts:read"}]`, owner.WorkspaceID); err != nil {
		// The test fixture does not seed default custom roles; a member without finance read is enough.
	}
	clientsSvc := appclients.NewService(db, config.SQLite, auth, 50)
	provider := &uiDispatchProvider{}
	queue := jobs.NewQueue(db, config.SQLite, nil)
	keys := secretbox.New(map[int][]byte{2: repeatByte(0x42, 32)}, 2)
	clientsSvc.ConfigureEmailDispatch(provider, "https://app.example", keys, queue)
	financeSvc := finance.NewService(db, auth)
	if err := financeSvc.ConfigureReceivableReminders(queue, clientsSvc); err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngagement(auth, engagement.NewService(db, config.SQLite, auth), "service-secret", "https://app.example", WithReceivables(financeSvc), WithClientDetail(clientsSvc))
	client, err := clientsSvc.Create(ctx, ownerActor, owner.WorkspaceID, appclients.Input{DisplayName: "Reminder Client", Email: "reminder-client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := clientsSvc.AttestEmail(ctx, ownerActor, owner.WorkspaceID, client.ID, "Checked identity"); err != nil {
		t.Fatal(err)
	}
	if _, err := clientsSvc.RecordCommunicationPreference(ctx, ownerActor, owner.WorkspaceID, client.ID, appclients.CommunicationPreferenceInput{
		Purpose: "operational", Channel: "email", Decision: "granted", Source: "Staff conversation",
		PolicyVersion: "v1", Wording: "Operational billing contact", ExpectedVersion: 0,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	send := func(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		if method != http.MethodGet {
			request.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			request.Header.Set("X-CSRF-Token", csrf)
		}
		if secret != "" {
			request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	workspacePath := fmt.Sprintf("/workspaces/%d", owner.WorkspaceID)
	settingsPath := workspacePath + "/settings/receivable-reminders"
	if response := send(http.MethodGet, settingsPath, "", session.Secret, ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"disabled"`) {
		t.Fatalf("initial settings: %d %s", response.Code, response.Body.String())
	}
	approve := `{"action":"approve","subject":"Outstanding balance","body":"Outstanding {{amount}} ({{currency}}) due {{dueDate}}.","lawfulBasis":"Owner approved deployment basis","revision":0}`
	if response := send(http.MethodPost, settingsPath, approve, session.Secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF settings: %d %s", response.Code, response.Body.String())
	}
	invalid := strings.Replace(approve, " {{amount}} ({{currency}}) due {{dueDate}}", "", 1)
	if response := send(http.MethodPost, settingsPath, invalid, session.Secret, session.CSRFSecret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid template: %d %s", response.Code, response.Body.String())
	}
	approved := send(http.MethodPost, settingsPath, approve, session.Secret, session.CSRFSecret)
	if approved.Code != http.StatusOK || !strings.Contains(approved.Body.String(), `"status":"approved"`) || !strings.Contains(approved.Body.String(), `"revision":1`) {
		t.Fatalf("approve settings: %d %s", approved.Code, approved.Body.String())
	}
	if response := send(http.MethodPost, settingsPath, approve, session.Secret, session.CSRFSecret); response.Code != http.StatusConflict {
		t.Fatalf("stale settings: %d %s", response.Code, response.Body.String())
	}
	if response := send(http.MethodGet, settingsPath, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated settings: %d %s", response.Code, response.Body.String())
	}
	var memberUser identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('reminder-member@example.com','2026-01-01T00:00:00Z') RETURNING id`).Scan(&memberUser); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', '2026-01-01T00:00:00Z')`, owner.WorkspaceID, memberUser); err != nil {
		t.Fatal(err)
	}
	memberSession, err := auth.CreateSession(ctx, memberUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := send(http.MethodGet, settingsPath, "", memberSession.Secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("member settings: %d %s", response.Code, response.Body.String())
	}

	receivableBody := fmt.Sprintf(`{"clientId":%d,"amount":"12.34","currency":"USD","issueOn":"2025-01-01","dueOn":"2025-01-02","reason":"Historical agreement","operationKey":"rest-reminder-create"}`, client.ID)
	created := send(http.MethodPost, workspacePath+"/finance/receivables", receivableBody, session.Secret, session.CSRFSecret)
	if created.Code != http.StatusCreated {
		t.Fatalf("create receivable: %d %s", created.Code, created.Body.String())
	}
	var createdBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil || createdBody.ID == "" {
		t.Fatalf("receivable create response: %s %v", created.Body.String(), err)
	}
	detail := send(http.MethodGet, workspacePath+"/finance/receivables/"+createdBody.ID, "", session.Secret, "")
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), `"reminder":{"receivableId":"`+createdBody.ID+`"`) || !strings.Contains(detail.Body.String(), `"status":"pending"`) || !strings.Contains(detail.Body.String(), `"eligible":true`) {
		t.Fatalf("receivable detail reminder: %d %s", detail.Code, detail.Body.String())
	}
	clientReminders := send(http.MethodGet, workspacePath+"/clients/"+client.ID.String()+"/receivable-reminders", "", session.Secret, "")
	if clientReminders.Code != http.StatusOK || !strings.Contains(clientReminders.Body.String(), `"status":"pending"`) {
		t.Fatalf("client reminders: %d %s", clientReminders.Code, clientReminders.Body.String())
	}
	if response := send(http.MethodGet, workspacePath+"/clients/"+client.ID.String()+"/receivable-reminders", "", memberSession.Secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("member client reminders: %d %s", response.Code, response.Body.String())
	}

	reconcilePath := workspacePath + "/finance/receivables/" + createdBody.ID + "/reminder/reconcile"
	if response := send(http.MethodPost, reconcilePath, `{"note":"Checked provider","confirmed":true}`, session.Secret, session.CSRFSecret); response.Code != http.StatusConflict {
		t.Fatalf("reconcile pending reminder: %d %s", response.Code, response.Body.String())
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var dispatchID int64
	if err := db.QueryRow(`INSERT INTO client_email_dispatches (workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version, request_key, recipient_address, grant_version, status, idempotency_key, request_hash, token_key_version, provider_message_id, last_error, requester_user_id, created_at, updated_at)
		VALUES (?, ?, 'operational', 'email', 'receivable-overdue-reminder', 'finance_receivable', 1, '1', 'rest-reminder-dispatch', 'reminder-client@example.com', 1, 'reconciliation', '', '', 0, '', 'reconciliation-required', ?, ?, ?) RETURNING id`, owner.WorkspaceID, client.ID, owner.UserID, now, now).Scan(&dispatchID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE finance_receivable_reminders SET dispatch_id=?, status='unknown', reason='reconciliation-required' WHERE workspace_id=? AND receivable_id=?`, dispatchID, owner.WorkspaceID, parseReceivableID(t, createdBody.ID)); err != nil {
		t.Fatal(err)
	}
	if response := send(http.MethodPost, reconcilePath, `{"note":"Checked provider: not sent","confirmed":true}`, session.Secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("reconcile missing CSRF: %d %s", response.Code, response.Body.String())
	}
	reconciled := send(http.MethodPost, reconcilePath, `{"note":"Checked provider: not sent","confirmed":true}`, session.Secret, session.CSRFSecret)
	if reconciled.Code != http.StatusOK || !strings.Contains(reconciled.Body.String(), `"status":"suppressed"`) || !strings.Contains(reconciled.Body.String(), `"reason":"reconciled-not-sent"`) {
		t.Fatalf("reconcile reminder: %d %s", reconciled.Code, reconciled.Body.String())
	}
	if response := send(http.MethodPost, reconcilePath, `{"note":"Checked provider: not sent","confirmed":true}`, session.Secret, session.CSRFSecret); response.Code != http.StatusConflict {
		t.Fatalf("reconcile again: %d %s", response.Code, response.Body.String())
	}
}

func parseReceivableID(t *testing.T, value string) int64 {
	t.Helper()
	var id int64
	if _, err := fmt.Sscan(value, &id); err != nil || id <= 0 {
		t.Fatalf("parse receivable id %q: %v", value, err)
	}
	return id
}

func repeatByte(value byte, count int) []byte {
	result := make([]byte, count)
	for i := range result {
		result[i] = value
	}
	return result
}
