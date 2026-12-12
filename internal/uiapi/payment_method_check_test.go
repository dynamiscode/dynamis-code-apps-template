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

func TestPaymentMethodCheckPeek(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	base := "/workspaces/" + wsID + "/settings/transactions/payment-methods"
	txn := transactions.NewService(db, service)
	handler := New(service, "service-secret", "https://app.example", WithPaymentMethods(txn))

	actor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "payment_methods:create")
	if err != nil {
		t.Fatal(err)
	}
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "viewer@example.com", "method-check-viewer", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	counts := func() (methods, audits int) {
		t.Helper()
		if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_payment_methods`).Scan(&methods); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&audits); err != nil {
			t.Fatal(err)
		}
		return methods, audits
	}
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

	// Unseeded workspace: a default name would collide once save seeds
	// it, and the peek itself must not seed (row count unchanged).
	beforeMethods, _ := counts()
	if out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":"cash"}`); out["available"] != false {
		t.Fatalf("peek unseeded default = %v, want available=false", out)
	}
	if methods, _ := counts(); methods != beforeMethods {
		t.Fatalf("peek seeded methods: %d->%d, want unchanged", beforeMethods, methods)
	}

	// Existing method, then disabled: duplicates count either way.
	created, err := txn.SaveMethod(ctx, actor, owner.WorkspaceID, "", "Bank transfer", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := txn.SaveMethod(ctx, actor, owner.WorkspaceID, "", "Second", true); err != nil {
		t.Fatal(err)
	}
	if _, err := txn.SaveMethod(ctx, actor, owner.WorkspaceID, created.ID, "Bank transfer", false); err != nil {
		t.Fatal(err)
	}
	beforeMethods, beforeAudits := counts()

	out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":" Bank transfer "}`)
	if out["available"] != false || out["name"] != "Bank transfer" {
		t.Fatalf("peek disabled duplicate = %v, want available=false name=Bank transfer", out)
	}
	if out := peek(ownerSession, ownerSession.CSRFSecret, `{"name":"Venmo"}`); out["available"] != true {
		t.Fatalf("peek free = %v, want available=true", out)
	}
	// Edit flow: the method itself does not count as a duplicate.
	out = peek(ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"name":"Bank transfer","id":%q}`, created.ID))
	if out["available"] != true {
		t.Fatalf("peek exclude-self = %v, want available=true", out)
	}
	// Validation parity with save: blank name is a 422 field.
	if response := do(ownerSession, ownerSession.CSRFSecret, `{"name":"  "}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"name"`) {
		t.Fatalf("peek blank name status = %d body %s, want 422 name field", response.Code, response.Body.String())
	}

	// Guards: session required, CSRF required, payment_methods:create required.
	if response := do(identity.NewSession{}, "", `{"name":"Venmo"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("peek signed-out status = %d, want 401", response.Code)
	}
	if response := do(ownerSession, "", `{"name":"Venmo"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without CSRF status = %d, want 403", response.Code)
	}
	if response := do(viewerSession, viewerSession.CSRFSecret, `{"name":"Venmo"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without payment_methods:create status = %d, want 403 (create parity)", response.Code)
	}

	// Wire shape is exactly {name, available}.
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(do(ownerSession, ownerSession.CSRFSecret, `{"name":"Venmo"}`).Body.Bytes(), &shape); err != nil {
		t.Fatal(err)
	}
	if len(shape) != 2 || shape["name"] == nil || shape["available"] == nil {
		t.Fatalf("peek shape = %v, want exactly {name, available}", shape)
	}
	// No peek created or audited anything — including denied peeks.
	afterMethods, afterAudits := counts()
	if afterMethods != beforeMethods || afterAudits != beforeAudits {
		t.Fatalf("peek wrote rows: methods %d->%d audits %d->%d", beforeMethods, afterMethods, beforeAudits, afterAudits)
	}
}
