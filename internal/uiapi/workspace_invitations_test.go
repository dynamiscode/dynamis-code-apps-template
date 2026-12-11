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

type invitationListItem struct {
	ID        string   `json:"id"`
	Email     string   `json:"email"`
	Role      string   `json:"role"`
	RoleIDs   []string `json:"roleIds"`
	Status    string   `json:"status"`
	ExpiresAt string   `json:"expiresAt"`
}

type invitationAdminContext struct {
	WorkspaceID   int64                `json:"workspaceId"`
	WorkspaceName string               `json:"workspaceName"`
	Role          string               `json:"role"`
	CanRead       bool                 `json:"canRead"`
	CanCreate     bool                 `json:"canCreate"`
	CanResend     bool                 `json:"canResend"`
	CanDelete     bool                 `json:"canDelete"`
	CanAdmin      bool                 `json:"canAdmin"`
	Invitations   []invitationListItem `json:"invitations"`
	Roles         []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"roles"`
}

func TestWorkspaceInvitationAdministrationListCreateResendRevoke(t *testing.T) {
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
	expiring, err := service.CreateInvitation(ctx, actor, "expiring@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE invitations SET expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), expiring.ID); err != nil {
		t.Fatal(err)
	}
	pending, err := service.CreateInvitation(ctx, actor, "pending@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target string, sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, prefix+target, strings.NewReader(body))
		} else {
			req = httptest.NewRequest(method, prefix+target, nil)
		}
		req.Header.Set("Authorization", "Bearer service-secret")
		if sess.Secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: sess.Secret})
		}
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	adminContext := func() invitationAdminContext {
		t.Helper()
		response := do(http.MethodGet, base, ownerSession, "", "")
		if response.Code != http.StatusOK {
			t.Fatalf("GET invitations status = %d: %s", response.Code, response.Body.String())
		}
		var out invitationAdminContext
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	statusByEmail := func() map[string]string {
		out := map[string]string{}
		for _, item := range adminContext().Invitations {
			out[item.Email] = item.Status
		}
		return out
	}

	// Signed out: 401.
	if response := do(http.MethodGet, base, identity.NewSession{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out list status = %d, want 401", response.Code)
	}
	// Viewer member without any invitation permission: denied everywhere.
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "viewer@example.com", "inv-viewer", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := do(http.MethodGet, base, viewerSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("viewer list status = %d, want 403", response.Code)
	}
	if response := do(http.MethodPost, base+"/revoke", viewerSession, viewerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q,"confirm":true}`, pending.ID.String())); response.Code != http.StatusForbidden {
		t.Fatalf("viewer revoke status = %d, want 403", response.Code)
	}

	// Owner: full facts, pending + expired states computed by Go.
	facts := adminContext()
	if !facts.CanRead || !facts.CanCreate || !facts.CanResend || !facts.CanDelete || !facts.CanAdmin || facts.Role != string(identity.Owner) || facts.WorkspaceName != "Alpha" {
		t.Fatalf("owner facts: %+v", facts)
	}
	for _, item := range facts.Invitations {
		if item.Email == "pending@example.com" && item.ID != pending.ID.String() {
			t.Fatalf("invitation ID = %q", item.ID)
		}
	}
	statuses := statusByEmail()
	if statuses["pending@example.com"] != "pending" || statuses["expiring@example.com"] != "expired" {
		t.Fatalf("statuses = %v, want pending+expired", statuses)
	}

	// Create guards: no CSRF 403, member without roles 422, duplicate 409.
	createBody := `{"email":"created@example.com","role":"admin","lifetimeMinutes":120}`
	if response := do(http.MethodPost, base+"/create", ownerSession, "", createBody); response.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF status = %d, want 403", response.Code)
	}
	if response := do(http.MethodPost, base+"/create", ownerSession, ownerSession.CSRFSecret, `{"email":"member@example.com","role":"member"}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"roleIds"`) {
		t.Fatalf("member without roles status = %d body %s, want 422 roleIds field", response.Code, response.Body.String())
	}
	if response := do(http.MethodPost, base+"/create", ownerSession, ownerSession.CSRFSecret, `{"email":"pending@example.com","role":"admin"}`); response.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want 409: %s", response.Code, response.Body.String())
	}
	// Create succeeds and persists with a copyable link.
	response := do(http.MethodPost, base+"/create", ownerSession, ownerSession.CSRFSecret, createBody)
	if response.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", response.Code, response.Body.String())
	}
	created := decodeJSON(t, response)
	link, _ := created["link"].(string)
	if !strings.Contains(link, "/invitations/") {
		t.Fatalf("create link = %q, want invitation link", link)
	}
	if statusByEmail()["created@example.com"] != "pending" {
		t.Fatalf("created invitation not listed pending: %v", statusByEmail())
	}

	// Resend the expired invitation: new link, old secret dead, state pending.
	response = do(http.MethodPost, base+"/resend", ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q}`, expiring.ID.String()))
	if response.Code != http.StatusOK {
		t.Fatalf("resend expired status = %d: %s", response.Code, response.Body.String())
	}
	resent := decodeJSON(t, response)
	if resentLink, _ := resent["link"].(string); !strings.Contains(resentLink, "/invitations/") {
		t.Fatalf("resend link = %q", resentLink)
	}
	if _, err := service.InvitationForSecret(ctx, expiring.Secret); err == nil {
		t.Fatal("old invitation link still usable after resend")
	}
	if statusByEmail()["expiring@example.com"] != "pending" {
		t.Fatalf("resent invitation not pending: %v", statusByEmail())
	}

	// Revoke guards: confirmation required, unknown id 404.
	if response := do(http.MethodPost, base+"/revoke", ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q,"confirm":false}`, pending.ID.String())); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed revoke status = %d, want 422", response.Code)
	}
	if statusByEmail()["pending@example.com"] != "pending" {
		t.Fatalf("unconfirmed revoke changed state: %v", statusByEmail())
	}
	if response := do(http.MethodPost, base+"/revoke", ownerSession, ownerSession.CSRFSecret, `{"invitationId":"nope","confirm":true}`); response.Code != http.StatusNotFound {
		t.Fatalf("unknown revoke status = %d, want 404", response.Code)
	}
	// Confirmed revoke persists; repeat revoke and resend of revoked are honest 409s.
	if response := do(http.MethodPost, base+"/revoke", ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q,"confirm":true}`, pending.ID.String())); response.Code != http.StatusOK {
		t.Fatalf("revoke status = %d: %s", response.Code, response.Body.String())
	}
	if statusByEmail()["pending@example.com"] != "revoked" {
		t.Fatalf("revoked invitation not listed revoked: %v", statusByEmail())
	}
	if response := do(http.MethodPost, base+"/revoke", ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q,"confirm":true}`, pending.ID.String())); response.Code != http.StatusConflict {
		t.Fatalf("repeat revoke status = %d, want 409", response.Code)
	}
	if response := do(http.MethodPost, base+"/resend", ownerSession, ownerSession.CSRFSecret, fmt.Sprintf(`{"invitationId":%q}`, pending.ID.String())); response.Code != http.StatusConflict {
		t.Fatalf("resend revoked status = %d, want 409", response.Code)
	}
}
