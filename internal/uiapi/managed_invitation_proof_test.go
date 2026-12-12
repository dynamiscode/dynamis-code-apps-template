package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func managedProofToken(t *testing.T, service *identity.Service, owner *identity.Principal, email string) string {
	t.Helper()
	ctx := context.Background()
	secret := managedInvitationSecret(t, service, owner, email)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
	if err != nil || proof.Secret == "" {
		t.Fatalf("BeginManagedWorkspaceEmailVerification() = %+v, %v", proof, err)
	}
	return proof.Secret
}

func TestManagedInvitationProofCheckAndComplete(t *testing.T) {
	service, _, owner, handler := invitationProofFixture(t)
	ctx := context.Background()
	proof := managedProofToken(t, service, owner, "recipient@example.com")

	var status struct {
		Valid bool   `json:"valid"`
		Email string `json:"email"`
	}
	// Unknown token: invalid, not an error, and no email disclosed.
	response := passwordResetTokenRequest(t, handler, "/managed-invitations/proof/check", `{"token":"nope"}`)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid || status.Email != "" {
		t.Fatalf("invalid check = %d %s", response.Code, response.Body.String())
	}

	// Valid token: peeking reveals the invited email but consumes nothing.
	body, _ := json.Marshal(map[string]string{"token": proof})
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/check", string(body))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Valid || status.Email != "recipient@example.com" {
		t.Fatalf("valid check = %d %s", response.Code, response.Body.String())
	}
	if _, err := service.AuthenticateLocal(ctx, "recipient@example.com", "recipient-long-password"); err == nil {
		t.Fatal("check created the invited account early")
	}

	// Weak password: refused, and the proof token stays usable.
	weak, _ := json.Marshal(map[string]string{"token": proof, "password": "short"})
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/complete", string(weak))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"managed-invitation-password-invalid"`) {
		t.Fatalf("weak complete = %d %s", response.Code, response.Body.String())
	}

	// Complete creates the account, mints a continuation handoff, and opens a session.
	complete, _ := json.Marshal(map[string]string{"token": proof, "password": "recipient-long-password"})
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/complete", string(complete))
	if response.Code != http.StatusOK {
		t.Fatalf("complete = %d %s", response.Code, response.Body.String())
	}
	var created struct {
		HandoffToken     string    `json:"handoffToken"`
		Binding          string    `json:"binding"`
		HandoffExpiresAt time.Time `json:"handoffExpiresAt"`
		SessionSecret    string    `json:"sessionSecret"`
		CSRFSecret       string    `json:"csrfSecret"`
		SessionExpiresAt time.Time `json:"sessionExpiresAt"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.HandoffToken == "" || created.Binding == "" || created.HandoffExpiresAt.IsZero() || created.SessionSecret == "" || created.CSRFSecret == "" || created.SessionExpiresAt.IsZero() {
		t.Fatalf("complete result = %+v", created)
	}
	if !service.ManagedWorkspaceInvitationReturnActive(ctx, created.HandoffToken, created.Binding) {
		t.Fatal("complete handoff is not active for the continuation")
	}
	session, err := service.AuthenticateSession(ctx, created.SessionSecret)
	if err != nil || session.UserID == owner.UserID {
		t.Fatalf("complete session = %+v, %v", session, err)
	}

	// Reuse: check invalid, complete refused.
	status = struct {
		Valid bool   `json:"valid"`
		Email string `json:"email"`
	}{}
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/check", string(body))
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid || status.Email != "" {
		t.Fatalf("check after use = %d %s", response.Code, response.Body.String())
	}
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/complete", string(complete))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"managed-invitation-token-invalid"`) {
		t.Fatalf("reuse complete = %d %s", response.Code, response.Body.String())
	}
}

func TestManagedInvitationProofExpiredCompleteRefused(t *testing.T) {
	service, db, owner, handler := invitationProofFixture(t)
	proof := managedProofToken(t, service, owner, "expired-recipient@example.com")
	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02T15:04:05.000000000Z")
	if _, err := db.Exec(`UPDATE managed_workspace_invitation_verifications SET expires_at = ?`, past); err != nil {
		t.Fatal(err)
	}
	var status struct {
		Valid bool `json:"valid"`
	}
	body, _ := json.Marshal(map[string]string{"token": proof})
	response := passwordResetTokenRequest(t, handler, "/managed-invitations/proof/check", string(body))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("expired check = %d %s", response.Code, response.Body.String())
	}
	complete, _ := json.Marshal(map[string]string{"token": proof, "password": "recipient-long-password"})
	response = passwordResetTokenRequest(t, handler, "/managed-invitations/proof/complete", string(complete))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"managed-invitation-token-invalid"`) {
		t.Fatalf("expired complete = %d %s", response.Code, response.Body.String())
	}
}
