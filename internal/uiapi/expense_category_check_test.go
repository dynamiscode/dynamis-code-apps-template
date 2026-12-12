package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestExpenseCategoryCheckPeek(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	base := "/workspaces/" + wsID + "/settings/transactions/categories"
	txn := transactions.NewService(db, service)
	handler := New(service, "service-secret", "https://app.example", WithExpenseCategories(txn))

	actor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "expense_categories:create")
	if err != nil {
		t.Fatal(err)
	}
	active, err := txn.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Travel", false)
	if err != nil {
		t.Fatal(err)
	}
	archived, err := txn.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Old", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := txn.ChangeCategory(ctx, actor, owner.WorkspaceID, archived.ID, "", true); err != nil {
		t.Fatal(err)
	}

	counts := func() (categories, audits int) {
		t.Helper()
		if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_expense_categories`).Scan(&categories); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&audits); err != nil {
			t.Fatal(err)
		}
		return categories, audits
	}
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "viewer@example.com", "cat-check-viewer", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	beforeCategories, beforeAudits := counts()
	do := func(sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, prefix+base+"/check", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		if sess.Secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: sess.Secret})
		}
		req.Header.Set("Origin", "https://app.example")
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	peek := func(sess identity.NewSession, csrf, body string) map[string]any {
		t.Helper()
		response := do(sess, csrf, body)
		if response.Code != http.StatusOK {
			t.Fatalf("peek status = %d: %s", response.Code, response.Body.String())
		}
		return decodeJSON(t, response)
	}

	// Active duplicate (trimmed): unavailable, echo is the trimmed name.
	out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":" Travel "}`)
	if out["available"] != false || out["name"] != "Travel" {
		t.Fatalf("peek active = %v, want available=false name=Travel", out)
	}
	// Free name and archived name: available (archived rows never collide).
	if out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":"Free"}`); out["available"] != true {
		t.Fatalf("peek free = %v, want available=true", out)
	}
	if out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":"Old"}`); out["available"] != true {
		t.Fatalf("peek archived = %v, want available=true", out)
	}
	// Rename flow: the category itself does not count as a duplicate.
	out = peek(ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"name":"Travel","categoryId":%q}`, active.ID.String()))
	if out["available"] != true {
		t.Fatalf("peek exclude-self = %v, want available=true", out)
	}
	// Validation parity with create: blank name / bad category id are 422 fields.
	if response := do(ownerSession, ownerSession.CSRFSecret, `{"name":"  "}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"name"`) {
		t.Fatalf("peek blank name status = %d body %s, want 422 name field", response.Code, response.Body.String())
	}
	if response := do(ownerSession, ownerSession.CSRFSecret, `{"name":"Free","categoryId":"nope"}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"categoryId"`) {
		t.Fatalf("peek bad category id status = %d body %s, want 422 categoryId field", response.Code, response.Body.String())
	}

	// Guards: session required, CSRF required, expense_categories:create required.
	if response := do(identity.NewSession{}, "", `{"name":"Free"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("peek signed-out status = %d, want 401", response.Code)
	}
	if response := do(ownerSession, "", `{"name":"Free"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without CSRF status = %d, want 403", response.Code)
	}
	if response := do(viewerSession, viewerSession.CSRFSecret, `{"name":"Free"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without expense_categories:create status = %d, want 403 (create parity)", response.Code)
	}

	// Wire shape is exactly {name, available}.
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(do(ownerSession, ownerSession.CSRFSecret, `{"name":"Free"}`).Body.Bytes(), &shape); err != nil {
		t.Fatal(err)
	}
	if len(shape) != 2 || shape["name"] == nil || shape["available"] == nil {
		t.Fatalf("peek shape = %v, want exactly {name, available}", shape)
	}
	// No peek created or audited anything — including denied peeks.
	afterCategories, afterAudits := counts()
	if afterCategories != beforeCategories || afterAudits != beforeAudits {
		t.Fatalf("peek wrote rows: categories %d->%d audits %d->%d", beforeCategories, afterCategories, beforeAudits, afterAudits)
	}
}
