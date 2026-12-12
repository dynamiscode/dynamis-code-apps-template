package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestEmailVerificationCheckAndComplete(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	// The bootstrap owner starts verified; reopen the unverified state.
	if _, err := db.ExecContext(ctx, "UPDATE users SET email_verified_at = NULL WHERE id = ?", owner.UserID); err != nil {
		t.Fatal(err)
	}
	verification, err := service.BeginEmailVerification(ctx, owner.UserID, identity.AuditContext{})
	if err != nil || verification.Secret == "" {
		t.Fatalf("BeginEmailVerification() = %+v, %v", verification, err)
	}
	handler := New(service, "service-secret", "https://app.example")

	var status struct {
		Valid bool `json:"valid"`
	}
	// Unknown token: invalid, not an error.
	response := passwordResetTokenRequest(t, handler, "/account/verify-email/check", `{"token":"nope"}`)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("invalid check = %d %s", response.Code, response.Body.String())
	}

	// Valid token: peeking must not consume it or verify the email.
	body, _ := json.Marshal(map[string]string{"token": verification.Secret})
	response = passwordResetTokenRequest(t, handler, "/account/verify-email/check", string(body))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Valid {
		t.Fatalf("valid check = %d %s", response.Code, response.Body.String())
	}
	profile, err := service.GetUserProfile(ctx, owner.UserID)
	if err != nil || profile.EmailVerifiedAt != nil {
		t.Fatalf("check verified email early: %+v, %v", profile, err)
	}

	// Complete consumes and verifies.
	response = passwordResetTokenRequest(t, handler, "/account/verify-email/complete", string(body))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"completed":true`) {
		t.Fatalf("complete = %d %s", response.Code, response.Body.String())
	}
	profile, err = service.GetUserProfile(ctx, owner.UserID)
	if err != nil || profile.EmailVerifiedAt == nil {
		t.Fatalf("complete did not verify email: %+v, %v", profile, err)
	}

	// Reuse: check says invalid and complete refuses.
	response = passwordResetTokenRequest(t, handler, "/account/verify-email/check", string(body))
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("check after use = %d %s", response.Code, response.Body.String())
	}
	response = passwordResetTokenRequest(t, handler, "/account/verify-email/complete", string(body))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"email-verification-token-invalid"`) {
		t.Fatalf("reuse complete = %d %s", response.Code, response.Body.String())
	}
	// Invalid token complete is the same refusal, never a success.
	response = passwordResetTokenRequest(t, handler, "/account/verify-email/complete", `{"token":"nope"}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"email-verification-token-invalid"`) {
		t.Fatalf("invalid complete = %d %s", response.Code, response.Body.String())
	}
}
