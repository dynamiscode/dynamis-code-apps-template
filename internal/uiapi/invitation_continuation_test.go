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

	"example.com/dynamis-code/apps-template/internal/identity"
)

type invitationContinuationFixture struct {
	service *identity.Service
	db      *sql.DB
	handler http.Handler
	owner   *identity.Principal
}

func newInvitationContinuationFixture(t *testing.T) invitationContinuationFixture {
	t.Helper()
	service, db, owner, handler := invitationProofFixture(t)
	return invitationContinuationFixture{service: service, db: db, handler: handler, owner: owner}
}

func (f invitationContinuationFixture) request(method, path, body, sessionSecret, csrf string) *httptest.ResponseRecorder {
	return continuationRequest(f.handler, method, path, body, sessionSecret, csrf)
}

func continuationRequest(handler http.Handler, method, path, body, sessionSecret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	if sessionSecret != "" {
		request.Header.Set("Cookie", "session="+sessionSecret)
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// verifiedUser inserts a verified local user with the invited email and
// opens a session directly, mirroring a completed sign-in.
func (f invitationContinuationFixture) verifiedUser(t *testing.T, email string) identity.NewSession {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	if err := f.db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) VALUES (?, ?, ?, ?) RETURNING id`, email, "x", now, now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	session, err := f.service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func (f invitationContinuationFixture) handoff(t *testing.T, email string) (token, binding, secret string) {
	t.Helper()
	ctx := context.Background()
	invitation, err := f.service.CreateInvitation(ctx, *f.owner, email, identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := f.service.BeginInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return h.Token, h.Binding, invitation.Secret
}

func handoffBody(token, binding string) string {
	body, _ := json.Marshal(map[string]string{"handoffToken": token, "handoffBinding": binding})
	return string(body)
}

func TestInvitationContinuationCheckOfferAndSignedOut(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	token, binding, _ := f.handoff(t, "invitee@example.com")
	session := f.verifiedUser(t, "invitee@example.com")

	// Signed-in invitee sees the offer without consuming the handoff.
	response := f.request(http.MethodPost, "/invitations/continue/check", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("check = %d %s", response.Code, response.Body.String())
	}
	var offer struct {
		Email         string `json:"email"`
		WorkspaceName string `json:"workspaceName"`
		Role          string `json:"role"`
		WorkspaceID   string `json:"workspaceId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &offer); err != nil {
		t.Fatal(err)
	}
	if offer.Email != "invitee@example.com" || offer.WorkspaceName != "Workspace" || offer.Role != "admin" || offer.WorkspaceID != f.owner.WorkspaceID.String() {
		t.Fatalf("offer = %+v", offer)
	}

	// Signed-out: 401 so the BFF can redirect to sign-in with a safe return.
	response = f.request(http.MethodPost, "/invitations/continue/check", handoffBody(token, binding), "", "")
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), `"code":"session-invalid"`) {
		t.Fatalf("signed-out check = %d %s", response.Code, response.Body.String())
	}

	// Unknown handoff: unavailable before any session question.
	response = f.request(http.MethodPost, "/invitations/continue/check", handoffBody("nope", "nope"), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"invitation-unavailable"`) {
		t.Fatalf("unknown check = %d %s", response.Code, response.Body.String())
	}
}

func TestInvitationContinuationBeginAndAccept(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	ctx := context.Background()
	invitation, err := f.service.CreateInvitation(ctx, *f.owner, "invitee@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	// Begin issues an opaque handoff for a live invitation secret.
	body, _ := json.Marshal(map[string]string{"token": invitation.Secret})
	response := f.request(http.MethodPost, "/invitations/continue/begin", string(body), "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("begin = %d %s", response.Code, response.Body.String())
	}
	var begun struct {
		HandoffToken   string    `json:"handoffToken"`
		HandoffBinding string    `json:"handoffBinding"`
		ExpiresAt      time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &begun); err != nil {
		t.Fatal(err)
	}
	if begun.HandoffToken == "" || begun.HandoffBinding == "" || begun.HandoffToken == begun.HandoffBinding || !begun.ExpiresAt.After(time.Now().UTC()) {
		t.Fatalf("begin result = %+v", begun)
	}

	// Unknown secret: refused, no handoff.
	response = f.request(http.MethodPost, "/invitations/continue/begin", `{"token":"nope"}`, "", "")
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invitation-token-invalid"`) {
		t.Fatalf("unknown begin = %d %s", response.Code, response.Body.String())
	}

	session := f.verifiedUser(t, "invitee@example.com")

	// Bad CSRF refuses and does not join.
	response = f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(begun.HandoffToken, begun.HandoffBinding), session.Secret, "wrong")
	if response.Code != http.StatusForbidden {
		t.Fatalf("accept bad csrf = %d %s", response.Code, response.Body.String())
	}
	if principal, err := f.service.Authorize(ctx, session.UserID, f.owner.WorkspaceID, identity.WorkspaceRead); err == nil {
		t.Fatalf("bad-csrf accept joined: %+v", principal)
	}

	// Correct accept joins the workspace exactly once.
	response = f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(begun.HandoffToken, begun.HandoffBinding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("accept = %d %s", response.Code, response.Body.String())
	}
	var accepted struct {
		WorkspaceID        string `json:"workspaceId"`
		NotificationFailed bool   `json:"notificationFailed"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.WorkspaceID != f.owner.WorkspaceID.String() || accepted.NotificationFailed {
		t.Fatalf("accepted = %+v", accepted)
	}
	if _, err := f.service.Authorize(ctx, session.UserID, f.owner.WorkspaceID, identity.WorkspaceRead); err != nil {
		t.Fatalf("accepted invitee cannot read workspace: %v", err)
	}

	// Replay: the consumed handoff is unavailable, no second join attempt.
	response = f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(begun.HandoffToken, begun.HandoffBinding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"invitation-unavailable"`) {
		t.Fatalf("replay accept = %d %s", response.Code, response.Body.String())
	}
}

func TestInvitationContinuationWrongAccountDeniedWithoutJoin(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	ctx := context.Background()
	token, binding, _ := f.handoff(t, "invitee@example.com")
	other := f.verifiedUser(t, "other@example.com")

	response := f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(token, binding), other.Secret, other.CSRFSecret)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"invitation-accept-failed"`) {
		t.Fatalf("wrong-account accept = %d %s", response.Code, response.Body.String())
	}
	if _, err := f.service.Authorize(ctx, other.UserID, f.owner.WorkspaceID, identity.WorkspaceRead); err == nil {
		t.Fatal("wrong account joined the workspace")
	}
	// The handoff stays usable by the invited account.
	invitee := f.verifiedUser(t, "invitee@example.com")
	response = f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(token, binding), invitee.Secret, invitee.CSRFSecret)
	if response.Code != http.StatusOK {
		t.Fatalf("invitee accept after denial = %d %s", response.Code, response.Body.String())
	}
}

func TestInvitationContinuationStaleHandoffUnavailable(t *testing.T) {
	f := newInvitationContinuationFixture(t)
	token, binding, _ := f.handoff(t, "invitee@example.com")
	if _, err := f.db.Exec(`UPDATE invitation_return_handoffs SET expires_at = '2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	session := f.verifiedUser(t, "invitee@example.com")
	response := f.request(http.MethodPost, "/invitations/continue/check", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"invitation-unavailable"`) {
		t.Fatalf("stale check = %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, "/invitations/continue/accept", handoffBody(token, binding), session.Secret, session.CSRFSecret)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"invitation-unavailable"`) {
		t.Fatalf("stale accept = %d %s", response.Code, response.Body.String())
	}
}
