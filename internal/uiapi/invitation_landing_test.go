package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type landingFixture struct {
	service *identity.Service
	db      *sql.DB
	handler http.Handler
	owner   *identity.Principal
	mailer  *recordingMailer
}

func invitationLandingFixture(t *testing.T, deliver bool) landingFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	boot, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	handler := New(service, "service-secret", "https://app.example",
		WithPresetInvitationDelivery(mailer, catalog, "https://app.example", deliver))
	return landingFixture{service: service, db: db, handler: handler, owner: &owner, mailer: mailer}
}

func (f landingFixture) invite(t *testing.T, email string) string {
	t.Helper()
	invitation, err := f.service.CreateInvitation(context.Background(), *f.owner, email, identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return invitation.Secret
}

func landingRequest(handler http.Handler, path, body, session string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	if session != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: session})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

type landingStatus struct {
	Valid         bool   `json:"valid"`
	Email         string `json:"email"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
	ExpiresAt     string `json:"expiresAt"`
	Authenticated bool   `json:"authenticated"`
}

func TestInvitationLandingCheckPeeksWithoutConsuming(t *testing.T) {
	f := invitationLandingFixture(t, true)
	secret := f.invite(t, "invitee@example.com")
	ctx := context.Background()
	ownerSession, err := f.service.CreateSession(ctx, f.owner.UserID, "local", "", 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	var status landingStatus
	// Unknown token: invalid, not an error, and nothing disclosed.
	response := landingRequest(f.handler, "/invitations/landing/check", `{"token":"nope"}`, "")
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid || status.Email != "" {
		t.Fatalf("unknown check = %d %s", response.Code, response.Body.String())
	}

	body, _ := json.Marshal(map[string]string{"token": secret})
	response = landingRequest(f.handler, "/invitations/landing/check", string(body), "")
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil ||
		!status.Valid || status.Email != "invitee@example.com" || status.WorkspaceName != "Workspace" ||
		status.Role != "admin" || status.Authenticated || status.ExpiresAt == "" {
		t.Fatalf("valid check = %d %+v", response.Code, status)
	}
	if strings.Contains(response.Body.String(), secret) {
		t.Fatal("check response leaks the invitation secret")
	}

	// A valid forwarded session marks the page authenticated; a stale one does not.
	response = landingRequest(f.handler, "/invitations/landing/check", string(body), ownerSession.Secret)
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Authenticated {
		t.Fatalf("session check = %d %+v", response.Code, status)
	}
	response = landingRequest(f.handler, "/invitations/landing/check", string(body), "stale-session")
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Authenticated {
		t.Fatalf("stale session check = %d %+v", response.Code, status)
	}

	// Peeking consumed nothing: the invitation still yields a proof email.
	response = landingRequest(f.handler, "/invitations/landing/register", string(body), "")
	if response.Code != http.StatusOK {
		t.Fatalf("register after peek = %d %s", response.Code, response.Body.String())
	}
}

func TestInvitationLandingExpiredRefused(t *testing.T) {
	f := invitationLandingFixture(t, true)
	secret := f.invite(t, "invitee@example.com")
	if _, err := f.db.Exec("UPDATE invitations SET expires_at = '2000-01-01T00:00:00Z'"); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"token": secret})
	response := landingRequest(f.handler, "/invitations/landing/check", string(body), "")
	var status landingStatus
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("expired check = %d %s", response.Code, response.Body.String())
	}
	response = landingRequest(f.handler, "/invitations/landing/register", string(body), "")
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("expired register = %d %s", response.Code, response.Body.String())
	}
	if len(f.mailer.sends) != 0 {
		t.Fatalf("expired register sent %d emails", len(f.mailer.sends))
	}
}

func TestInvitationLandingRegisterSendsProofEmail(t *testing.T) {
	f := invitationLandingFixture(t, true)
	secret := f.invite(t, "invitee@example.com")
	body, _ := json.Marshal(map[string]string{"token": secret})
	response := landingRequest(f.handler, "/invitations/landing/register", string(body), "")
	if response.Code != http.StatusOK {
		t.Fatalf("register = %d %s", response.Code, response.Body.String())
	}
	var result struct {
		Sent  bool   `json:"sent"`
		Email string `json:"email"`
	}
	if json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.Sent || result.Email != "invitee@example.com" {
		t.Fatalf("register result = %+v", result)
	}
	if len(f.mailer.sends) != 1 || f.mailer.sends[0].to != "invitee@example.com" {
		t.Fatalf("sends = %+v", f.mailer.sends)
	}
	sentBody := f.mailer.sends[0].body
	if !strings.Contains(sentBody, "/invitations/") || !strings.Contains(sentBody, "/verify") {
		t.Fatalf("verification email body = %q, want a proof link", sentBody)
	}
	if strings.Contains(sentBody, secret) {
		t.Fatal("verification email leaks the invitation secret instead of a proof secret")
	}

	response = landingRequest(f.handler, "/invitations/landing/register", `{"token":"nope"}`, "")
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("unknown register = %d %s", response.Code, response.Body.String())
	}
	if len(f.mailer.sends) != 1 {
		t.Fatalf("unknown register sent extra mail: %+v", f.mailer.sends)
	}
}

func TestInvitationLandingRegisterDeliveryUnavailable(t *testing.T) {
	f := invitationLandingFixture(t, false)
	secret := f.invite(t, "invitee@example.com")
	body, _ := json.Marshal(map[string]string{"token": secret})
	response := landingRequest(f.handler, "/invitations/landing/register", string(body), "")
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"invitation-delivery-failed"`) {
		t.Fatalf("register without delivery = %d %s", response.Code, response.Body.String())
	}
	if len(f.mailer.sends) != 0 {
		t.Fatalf("sends = %+v", f.mailer.sends)
	}
}
