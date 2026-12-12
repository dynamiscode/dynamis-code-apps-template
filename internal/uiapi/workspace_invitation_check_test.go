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
)

func TestWorkspaceInvitationCheckPeek(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	base := "/workspaces/" + wsID + "/settings/invitations"
	handler := New(service, "service-secret", "https://app.example")

	actor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.CreateInvitation(ctx, actor, "pending@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	expiring, err := service.CreateInvitation(ctx, actor, "stale@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE invitations SET expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), expiring.ID); err != nil {
		t.Fatal(err)
	}

	counts := func() (invitations, audits int) {
		t.Helper()
		if err := db.QueryRow(`SELECT COUNT(*) FROM invitations`).Scan(&invitations); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&audits); err != nil {
			t.Fatal(err)
		}
		return invitations, audits
	}
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "viewer@example.com", "inv-check-viewer", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	beforeInvitations, beforeAudits := counts()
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
	peek := func(sess identity.NewSession, csrf, body string) (map[string]any, *httptest.ResponseRecorder) {
		t.Helper()
		response := do(sess, csrf, body)
		if response.Code != http.StatusOK {
			return nil, response
		}
		return decodeJSON(t, response), response
	}

	// Active duplicate (case-insensitive): unavailable, and the response
	// carries no invitation id or secret.
	out, response := peek(ownerSession, ownerSession.CSRFSecret, `{"email":"Pending@Example.com"}`)
	if out == nil {
		t.Fatalf("peek active status = %d: %s", response.Code, response.Body.String())
	}
	if out["available"] != false || out["email"] != "pending@example.com" {
		t.Fatalf("peek active = %v, want available=false for pending@example.com", out)
	}
	if strings.Contains(response.Body.String(), pending.ID.String()) || strings.Contains(response.Body.String(), pending.Secret) {
		t.Fatalf("peek leaked invitation id/secret: %s", response.Body.String())
	}
	// Free email: available. Stale (past-expiry) row: available and untouched.
	out, _ = peek(ownerSession, ownerSession.CSRFSecret, `{"email":"free@example.com"}`)
	if out["available"] != true {
		t.Fatalf("peek free = %v, want available=true", out)
	}
	out, _ = peek(ownerSession, ownerSession.CSRFSecret, `{"email":"stale@example.com"}`)
	if out["available"] != true {
		t.Fatalf("peek stale = %v, want available=true", out)
	}
	var expiredAt *string
	if err := db.QueryRow(`SELECT expired_at FROM invitations WHERE id = ?`, expiring.ID).Scan(&expiredAt); err != nil {
		t.Fatal(err)
	}
	if expiredAt != nil {
		t.Fatalf("peek expired stale invitation: expired_at=%v, want NULL (peek writes nothing)", *expiredAt)
	}
	// Replace flow: the replaced invitation does not count as a duplicate.
	out, _ = peek(ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"email":"pending@example.com","replaceInvitationId":%q}`, pending.ID.String()))
	if out["available"] != true {
		t.Fatalf("peek replace-self = %v, want available=true", out)
	}
	// Validation parity with create: malformed email / replace id are 422 fields.
	if response := do(ownerSession, ownerSession.CSRFSecret, `{"email":"not-an-email"}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"email"`) {
		t.Fatalf("peek bad email status = %d body %s, want 422 email field", response.Code, response.Body.String())
	}
	if response := do(ownerSession, ownerSession.CSRFSecret, `{"email":"free@example.com","replaceInvitationId":"nope"}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"replaceInvitationId"`) {
		t.Fatalf("peek bad replace id status = %d body %s, want 422 replaceInvitationId field", response.Code, response.Body.String())
	}

	// Guards: session required, CSRF required, invitations:create required.
	if response := do(identity.NewSession{}, "", `{"email":"free@example.com"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("peek signed-out status = %d, want 401", response.Code)
	}
	if response := do(ownerSession, "", `{"email":"free@example.com"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without CSRF status = %d, want 403", response.Code)
	}
	if response := do(viewerSession, viewerSession.CSRFSecret, `{"email":"free@example.com"}`); response.Code != http.StatusForbidden {
		t.Fatalf("peek without invitations:create status = %d, want 403 (create parity)", response.Code)
	}

	// Wire shape is exactly {email, available}.
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(do(ownerSession, ownerSession.CSRFSecret, `{"email":"free@example.com"}`).Body.Bytes(), &shape); err != nil {
		t.Fatal(err)
	}
	if len(shape) != 2 || shape["email"] == nil || shape["available"] == nil {
		t.Fatalf("peek shape = %v, want exactly {email, available}", shape)
	}
	// No peek created, expired, or audited anything — including denied peeks.
	afterInvitations, afterAudits := counts()
	if afterInvitations != beforeInvitations || afterAudits != beforeAudits {
		t.Fatalf("peek wrote rows: invitations %d->%d audits %d->%d", beforeInvitations, afterInvitations, beforeAudits, afterAudits)
	}
}
