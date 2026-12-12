package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (f invitationContinuationFixture) managedHandoff(t *testing.T, email string) (string, string) {
	t.Helper()
	secret := managedInvitationSecret(t, f.service, f.owner, email)
	handoff, err := f.service.BeginManagedWorkspaceInvitationReturn(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	return handoff.Token, handoff.Binding
}

type managedContinuationOfferJSON struct {
	Available             bool                               `json:"available"`
	Email                 string                             `json:"email"`
	ManagingWorkspaceName string                             `json:"managingWorkspaceName"`
	ModeEnabled           bool                               `json:"modeEnabled"`
	Controls              *identity.ManagementPresetControls `json:"controls,omitempty"`
}

func TestManagedInvitationContinuationCheckStates(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	token, binding := f.managedHandoff(t, "invitee@example.com")
	invited := f.verifiedUser(t, "invitee@example.com")
	other := f.verifiedUser(t, "other@example.com")

	// Unknown handoff: unavailable before any session question.
	response := f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody("nope", "nope"), "", "")
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"managed-invitation-unavailable"`) {
		t.Fatalf("unknown check = %d %s", response.Code, response.Body.String())
	}

	// Signed-out: 401 so the BFF redirects to sign-in with a safe return.
	response = f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody(token, binding), "", "")
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), `"code":"session-invalid"`) {
		t.Fatalf("signed-out check = %d %s", response.Code, response.Body.String())
	}

	// Signed-in wrong account: available=false (identity required), no offer detail.
	response = f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody(token, binding), other.Secret, other.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("wrong-account check = %d %s", response.Code, response.Body.String())
	}
	var denied managedContinuationOfferJSON
	if err := json.Unmarshal(response.Body.Bytes(), &denied); err != nil {
		t.Fatal(err)
	}
	if denied.Available || denied.Email != "" || denied.ManagingWorkspaceName != "" {
		t.Fatalf("wrong-account offer = %+v", denied)
	}

	// Invited account: offer without consuming the handoff.
	response = f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody(token, binding), invited.Secret, invited.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("invited check = %d %s", response.Code, response.Body.String())
	}
	var offer managedContinuationOfferJSON
	if err := json.Unmarshal(response.Body.Bytes(), &offer); err != nil {
		t.Fatal(err)
	}
	if !offer.Available || offer.Email != "invitee@example.com" || offer.ManagingWorkspaceName != "Workspace" {
		t.Fatalf("offer = %+v", offer)
	}
	if !f.service.ManagedWorkspaceInvitationReturnActive(context.Background(), token, binding) {
		t.Fatal("check consumed the handoff")
	}
}

func TestManagedInvitationContinuationAcceptAndReplay(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	token, binding := f.managedHandoff(t, "invitee@example.com")
	session := f.verifiedUser(t, "invitee@example.com")
	acceptBody := func(name string) string {
		body, _ := json.Marshal(map[string]string{
			"handoffToken": token, "handoffBinding": binding, "name": name, "locale": "en",
		})
		return string(body)
	}

	// CSRF is required for the mutation.
	response := f.request(http.MethodPost, "/managed-invitations/continue/accept", acceptBody("New Workspace"), session.Secret, "")
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), `"code":"csrf-invalid"`) {
		t.Fatalf("accept without csrf = %d %s", response.Code, response.Body.String())
	}

	// Invalid workspace name is a 400, handoff stays live.
	response = f.request(http.MethodPost, "/managed-invitations/continue/accept", acceptBody(""), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid-workspace"`) {
		t.Fatalf("accept invalid name = %d %s", response.Code, response.Body.String())
	}

	response = f.request(http.MethodPost, "/managed-invitations/continue/accept", acceptBody("New Workspace"), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("accept = %d %s", response.Code, response.Body.String())
	}
	var accepted struct {
		WorkspaceID int64 `json:"workspaceId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.WorkspaceID == 0 {
		t.Fatalf("accept result = %+v", accepted)
	}
	// The accepted workspace is visible to the invitee as owner.
	var role string
	if err := f.db.QueryRow(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, accepted.WorkspaceID, session.UserID).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "owner" {
		t.Fatalf("membership role = %q", role)
	}

	// Replay: the consumed handoff is unavailable for check and accept alike.
	response = f.request(http.MethodPost, "/managed-invitations/continue/accept", acceptBody("Again"), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"managed-invitation-unavailable"`) {
		t.Fatalf("replay accept = %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound {
		t.Fatalf("replay check = %d %s", response.Code, response.Body.String())
	}
}

func TestManagedInvitationContinuationDecline(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	token, binding := f.managedHandoff(t, "invitee@example.com")
	session := f.verifiedUser(t, "invitee@example.com")

	response := f.request(http.MethodPost, "/managed-invitations/continue/decline", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("decline = %d %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"declined":true`) {
		t.Fatalf("decline body = %s", response.Body.String())
	}

	// After decline the handoff is gone: check reports unavailable.
	response = f.request(http.MethodPost, "/managed-invitations/continue/check", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"managed-invitation-unavailable"`) {
		t.Fatalf("post-decline check = %d %s", response.Code, response.Body.String())
	}
}
