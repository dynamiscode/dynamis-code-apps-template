package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func invitationProofFixture(t *testing.T) (*identity.Service, *sql.DB, *identity.Principal, http.Handler) {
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
	return service, db, &owner, New(service, "service-secret", "https://app.example")
}

func invitationProofToken(t *testing.T, service *identity.Service, owner *identity.Principal, email string) string {
	t.Helper()
	ctx := context.Background()
	invitation, err := service.CreateInvitation(ctx, *owner, email, identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil || proof.Secret == "" {
		t.Fatalf("BeginInvitationEmailVerification() = %+v, %v", proof, err)
	}
	return proof.Secret
}

func TestInvitationProofCheckAndComplete(t *testing.T) {
	service, _, owner, handler := invitationProofFixture(t)
	ctx := context.Background()
	proof := invitationProofToken(t, service, owner, "invitee@example.com")

	var status struct {
		Valid bool   `json:"valid"`
		Email string `json:"email"`
	}
	// Unknown token: invalid, not an error, and no email disclosed.
	response := passwordResetTokenRequest(t, handler, "/invitations/proof/check", `{"token":"nope"}`)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid || status.Email != "" {
		t.Fatalf("invalid check = %d %s", response.Code, response.Body.String())
	}

	// Valid token: peeking reveals the invited email but consumes nothing.
	body, _ := json.Marshal(map[string]string{"token": proof})
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/check", string(body))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Valid || status.Email != "invitee@example.com" {
		t.Fatalf("valid check = %d %s", response.Code, response.Body.String())
	}
	if _, err := service.AuthenticateLocal(ctx, "invitee@example.com", "invitee-long-password"); err == nil {
		t.Fatal("check created the invited account early")
	}

	// Weak password: refused, and the proof token stays usable.
	weak, _ := json.Marshal(map[string]string{"token": proof, "password": "short"})
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/complete", string(weak))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-password-invalid"`) {
		t.Fatalf("weak complete = %d %s", response.Code, response.Body.String())
	}

	// Complete creates the account, accepts the invitation, and opens a session.
	complete, _ := json.Marshal(map[string]string{"token": proof, "password": "invitee-long-password"})
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/complete", string(complete))
	if response.Code != http.StatusOK {
		t.Fatalf("complete = %d %s", response.Code, response.Body.String())
	}
	var created struct {
		WorkspaceID   string `json:"workspaceId"`
		SessionSecret string `json:"sessionSecret"`
		CSRFSecret    string `json:"csrfSecret"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.WorkspaceID != owner.WorkspaceID.String() || created.SessionSecret == "" || created.CSRFSecret == "" {
		t.Fatalf("complete result = %+v, want workspace %s", created, owner.WorkspaceID)
	}
	session, err := service.AuthenticateSession(ctx, created.SessionSecret)
	if err != nil || session.UserID == owner.UserID {
		t.Fatalf("complete session = %+v, %v", session, err)
	}

	// Reuse: check says invalid and complete refuses.
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/check", string(body))
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("check after use = %d %s", response.Code, response.Body.String())
	}
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/complete", string(complete))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("reuse complete = %d %s", response.Code, response.Body.String())
	}
}

func TestInvitationProofExpiredAndUnknownCompleteRefused(t *testing.T) {
	service, db, owner, handler := invitationProofFixture(t)
	proof := invitationProofToken(t, service, owner, "expired-invitee@example.com")
	if _, err := db.Exec("UPDATE invitation_email_verifications SET expires_at = '2000-01-01T00:00:00Z'"); err != nil {
		t.Fatal(err)
	}
	var status struct {
		Valid bool `json:"valid"`
	}
	expiredBody, _ := json.Marshal(map[string]string{"token": proof})
	response := passwordResetTokenRequest(t, handler, "/invitations/proof/check", string(expiredBody))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("expired check = %d %s", response.Code, response.Body.String())
	}
	expiredComplete, _ := json.Marshal(map[string]string{"token": proof, "password": "invitee-long-password"})
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/complete", string(expiredComplete))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("expired complete = %d %s", response.Code, response.Body.String())
	}
	// Unknown token cannot complete an account.
	body, _ := json.Marshal(map[string]string{"token": "nope", "password": "invitee-long-password"})
	response = passwordResetTokenRequest(t, handler, "/invitations/proof/complete", string(body))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("unknown complete = %d %s", response.Code, response.Body.String())
	}
}
