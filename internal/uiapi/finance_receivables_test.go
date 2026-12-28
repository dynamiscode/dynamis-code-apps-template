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

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestReceivableOutstanding(t *testing.T) {
	for _, tc := range []struct {
		currency string
		balance  int64
		unknown  bool
		want     string
	}{
		{"USD", 345, false, "USD 3.45"},
		{"EUR", 0, false, "EUR 0.00"},
		{"USD", 0, true, ""},
	} {
		row := receivableJSON(finance.Receivable{AmountMinor: 1234, Currency: tc.currency, OutstandingMinor: tc.balance, ReconciliationRequired: tc.unknown}, "en")
		if row.Outstanding != tc.want || row.Amount != tc.currency+" 12.34" {
			t.Errorf("unexpected amounts for %+v: %+v", tc, row)
		}
	}
}

func TestReceivableRESTMoneyAndCSRF(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable@example.com", Password: "long-enough-password", WorkspaceName: "Receivables"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var client int64
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Client', 1, ?, ?) RETURNING id`, owner.WorkspaceID, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithReceivables(finance.NewService(db, auth)))
	path := fmt.Sprintf("%s/workspaces/%d/finance/receivables", prefix, owner.WorkspaceID)
	body := fmt.Sprintf(`{"clientId":%d,"amount":"12.34","currency":"USD","issueOn":"2026-01-01","dueOn":"2026-01-02","reason":"Historical agreement","operationKey":"rest-create"}`, client)
	send := func(method, path, body, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("X-CSRF-Token", csrf)
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := send("POST", path, body, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", response.Code)
	}
	created := send("POST", path, body, session.CSRFSecret)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.ID == "" {
		t.Fatalf("create response: %s (%v)", created.Body.String(), err)
	}
	if response := send("GET", path+"?asOf=2026-01-03", "", ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "12.34") || !strings.Contains(response.Body.String(), "overdue") {
		t.Fatalf("list: %d %s", response.Code, response.Body.String())
	}
	for query, want := range map[string]bool{"age=30&asOf=2026-01-31": true, "age=30&asOf=2026-01-30": false, "clientId=key:hdsy": true, "clientId=1": true, "clientId=hdsy": true, "clientId=hdsy&engagementId=4e3k": false, "engagementId=1": false} {
		response := send("GET", path+"?"+query, "", "")
		if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "12.34") != want {
			t.Errorf("filter %s: %d %s", query, response.Code, response.Body.String())
		}
	}
	publicBody := strings.Replace(body, `"clientId":1`, `"clientKey":"hdsy"`, 1)
	if replay := send("POST", path, publicBody, session.CSRFSecret); replay.Code != http.StatusCreated || replay.Body.String() != created.Body.String() {
		t.Fatalf("public-key replay: %d %s", replay.Code, replay.Body.String())
	}
	if response := send("GET", path+"?clientId=4e3k", "", ""); response.Code != http.StatusUnprocessableEntity {
		t.Errorf("wrong key type: %d", response.Code)
	}
	invalid := strings.Replace(strings.Replace(body, "12.34", "12.345", 1), "rest-create", "invalid-create", 1)
	if response := send("POST", path, invalid, session.CSRFSecret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("precision: %d %s", response.Code, response.Body.String())
	}
	detail := path + "/" + result.ID
	provider := detail + "/provider-collections"
	identified := `{"amount":"1.00","currency":"USD","collectedOn":"2026-01-03","provider":"manual","providerReference":"bank-reference","operationKey":"provider-identify"}`
	if response := send("POST", provider, identified, ""); response.Code != http.StatusForbidden {
		t.Fatalf("provider collection missing CSRF: %d", response.Code)
	}
	if response := send("GET", provider, "", ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"collections":[]`) {
		t.Fatalf("provider collection history: %d %s", response.Code, response.Body.String())
	}
	collection := detail + "/collection"
	schedule := `{"expectedOn":"2026-01-03","revision":0,"operationKey":"rest-schedule"}`
	if response := send("POST", collection, schedule, ""); response.Code != http.StatusForbidden {
		t.Fatalf("collection missing CSRF: %d", response.Code)
	}
	if response := send("POST", collection, strings.Replace(schedule, "2026-01-03", "2025-12-31", 1), session.CSRFSecret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("collection invalid date: %d %s", response.Code, response.Body.String())
	}
	if response := send("POST", collection, schedule, session.CSRFSecret); response.Code != http.StatusOK {
		t.Fatalf("schedule: %d %s", response.Code, response.Body.String())
	}
	if response := send("POST", collection, strings.Replace(schedule, "rest-schedule", "rest-stale", 1), session.CSRFSecret); response.Code != http.StatusConflict {
		t.Fatalf("stale collection: %d %s", response.Code, response.Body.String())
	}
	if response := send("GET", collection, "", ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"expectedOn":"2026-01-03"`) {
		t.Fatalf("collection: %d %s", response.Code, response.Body.String())
	}
	correction := `{"amount":"90071992547409.93","currency":"USD","issueOn":"2026-01-01","dueOn":"2026-01-02","correctionOn":"2026-01-03","reason":"Correction","revision":1,"operationKey":"rest-correction"}`
	for i := range 2 {
		response := send("POST", detail, correction, session.CSRFSecret)
		if response.Code != http.StatusOK {
			t.Fatalf("correction %d: %d %s", i, response.Code, response.Body.String())
		}
	}
	response := send("GET", detail, "", "")
	var record struct {
		History []struct {
			AmountMinor string `json:"amountMinor"`
		} `json:"history"`
	}
	if response.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &record); err != nil {
		t.Fatalf("history must contain decimal strings: %v; %s", err, response.Body.String())
	}
	if len(record.History) != 2 || (record.History[0].AmountMinor != "9007199254740993" && record.History[1].AmountMinor != "9007199254740993") {
		t.Fatalf("history after correction retry: %s", response.Body.String())
	}
	if _, err := db.Exec(`UPDATE finance_receivable_revisions SET correction_on=NULL WHERE workspace_id=? AND receivable_id=? AND revision=2`, owner.WorkspaceID, result.ID); err != nil {
		t.Fatal(err)
	}
	resolve := detail + "/revisions/2/resolve-date"
	if response := send("POST", resolve, `{"correctionOn":"2026-01-03","reason":"Verified"}`, ""); response.Code != http.StatusForbidden {
		t.Fatalf("resolution without CSRF: %d", response.Code)
	}
	if response := send("POST", resolve, `{"correctionOn":"2026-01-03","reason":"Verified"}`, session.CSRFSecret); response.Code != http.StatusOK {
		t.Fatalf("resolution: %d %s", response.Code, response.Body.String())
	}
	if response := send("GET", detail, "", ""); !strings.Contains(response.Body.String(), `"correctionOn":"2026-01-03"`) {
		t.Fatalf("resolved history: %d %s", response.Code, response.Body.String())
	}
}

func TestReceivableCreateCapabilityRequiresRead(t *testing.T) {
	f := newClientDetailFixture(t)
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"finance_accounts:create"}]' WHERE workspace_id = ? AND id = 'client-reader-plain'`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	handler := New(f.auth, "service-secret", "https://app.example", WithReceivables(finance.NewService(f.db, f.auth)))
	request := httptest.NewRequest("GET", fmt.Sprintf("%s/workspaces/%d/finance/receivables", prefix, f.owner.WorkspaceID), nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.plain})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"canCreate":false`) {
		t.Fatalf("create-only capability: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest("GET", fmt.Sprintf("%s/workspaces/%d/finance/receivables/1/collection", prefix, f.owner.WorkspaceID), nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.plain})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("collection without read permission: %d %s", response.Code, response.Body.String())
	}
}
