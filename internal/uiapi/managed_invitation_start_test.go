package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedInvitationStartResponse struct {
	Valid        bool      `json:"valid"`
	HandoffToken string    `json:"handoffToken,omitempty"`
	Binding      string    `json:"binding,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
}

func managedInvitationSecret(t *testing.T, service *identity.Service, owner *identity.Principal, email string) string {
	t.Helper()
	invitation, err := service.CreateManagedWorkspaceInvitation(context.Background(), *owner, email, identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return invitation.Secret
}

func TestManagedInvitationStartValidAndUnavailable(t *testing.T) {
	service, db, owner, handler := invitationProofFixture(t)
	ctx := context.Background()
	post := func(token string) *managedInvitationStartResponse {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"token": token})
		response := passwordResetTokenRequest(t, handler, "/managed-invitations/start", string(body))
		if response.Code != http.StatusOK {
			t.Fatalf("start = %d %s", response.Code, response.Body.String())
		}
		var status managedInvitationStartResponse
		if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		return &status
	}

	// Unknown token: unavailable, and no handoff secret leaks.
	if status := post("nope"); status.Valid || status.HandoffToken != "" || status.Binding != "" {
		t.Fatalf("unknown start = %+v", status)
	}

	secret := managedInvitationSecret(t, service, owner, "recipient@example.com")
	status := post(secret)
	if !status.Valid || status.HandoffToken == "" || status.Binding == "" || status.ExpiresAt.IsZero() {
		t.Fatalf("valid start = %+v", status)
	}
	if !service.ManagedWorkspaceInvitationReturnActive(ctx, status.HandoffToken, status.Binding) {
		t.Fatal("start handoff is not active for the continuation")
	}
	// Peeking must not consume the invitation: a second start still works.
	if again := post(secret); !again.Valid {
		t.Fatalf("repeat start = %+v", again)
	}

	// Expired invitation: unavailable.
	expired := managedInvitationSecret(t, service, owner, "expired@example.com")
	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02T15:04:05.000000000Z")
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = ? WHERE secret_hash = ?`, past, identity.SecretHash(expired)); err != nil {
		t.Fatal(err)
	}
	if status := post(expired); status.Valid || status.HandoffToken != "" {
		t.Fatalf("expired start = %+v", status)
	}

	// Already-used (accepted) invitation: unavailable.
	used := managedInvitationSecret(t, service, owner, "used@example.com")
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET accepted_at = ? WHERE secret_hash = ?`, past, identity.SecretHash(used)); err != nil {
		t.Fatal(err)
	}
	if status := post(used); status.Valid || status.HandoffToken != "" {
		t.Fatalf("used start = %+v", status)
	}
}
