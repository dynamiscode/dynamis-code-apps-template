package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestUXIdentityPasswordResetCannotBeReused(t *testing.T) {
	ctx := context.Background()
	handler, auth, _, _ := testWeb(t, 10)
	reset, err := auth.BeginPasswordReset(ctx, "owner@example.com", identity.AuditContext{})
	if err != nil || reset.Secret == "" {
		t.Fatal("could not create reset fixture", err)
	}
	path := "/password-reset/" + reset.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "reset_csrf")
	form := url.Values{"csrf": {csrf.Value}, "password": {"new-password-long-enough"}, "password_confirmation": {"new-password-long-enough"}}
	first := request(handler, http.MethodPost, path, form, []*http.Cookie{csrf}, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("reset completion status = %d", first.Code)
	}
	form.Set("password", "another-password-long-enough")
	form.Set("password_confirmation", "another-password-long-enough")
	replayed := request(handler, http.MethodPost, path, form, []*http.Cookie{csrf}, nil)
	if replayed.Code != http.StatusUnprocessableEntity || strings.Contains(replayed.Body.String(), reset.Secret) {
		t.Fatalf("reset replay status = %d or exposed reset secret", replayed.Code)
	}
	if _, err := auth.AuthenticateLocal(ctx, "owner@example.com", "new-password-long-enough"); err != nil {
		t.Fatal("replayed reset changed the password", err)
	}
}

func TestUXIdentityVerificationLinkCannotBeReused(t *testing.T) {
	ctx := context.Background()
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	if _, err := db.ExecContext(ctx, "UPDATE users SET email_verified_at = NULL WHERE id = ?", owner.UserID); err != nil {
		t.Fatal(err)
	}
	verification, err := auth.BeginEmailVerification(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/account/verify-email/" + verification.Secret
	first := request(webHandler.Routes(), http.MethodGet, path, nil, nil, nil)
	second := request(webHandler.Routes(), http.MethodGet, path, nil, nil, nil)
	if first.Code != http.StatusOK || second.Code != http.StatusUnprocessableEntity {
		t.Fatalf("verification statuses = %d, %d", first.Code, second.Code)
	}
	for _, response := range []string{first.Body.String(), second.Body.String()} {
		if strings.Contains(response, verification.Secret) {
			t.Fatal("verification response exposed its secret")
		}
	}
}

func TestUXIdentityResetDeliveryFailureDoesNotDiscloseAccount(t *testing.T) {
	handler, _, _, _ := testWeb(t, 10, failingMailer{})
	for _, email := range []string{"owner@example.com", "missing@example.com"} {
		page := request(handler, http.MethodGet, "/password-reset", nil, nil, nil)
		csrf := responseCookie(page, "reset_csrf")
		response := request(handler, http.MethodPost, "/password-reset", url.Values{
			"csrf": {csrf.Value}, "email": {email},
		}, []*http.Cookie{csrf}, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "If an account exists") ||
			strings.Contains(response.Body.String(), "mail delivery failed") {
			t.Fatalf("reset request did not return generic delivery feedback: status %d", response.Code)
		}
	}
}

func TestUXIdentityConsentRejectsUnregisteredPostRedirect(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspaceID, owner := testWebConfigured(t, 10, false, func(h *Handler) {
		h.EnableMCPOAuth(consentResource)
	})
	client, err := auth.RegisterOAuthClient(ctx, "Example client", []string{consentRedirect}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	form := consentQuery(client.ClientID)
	form.Set("redirect_uri", "https://attacker.example/callback")
	form.Set("decision", "approve")
	form.Set("workspace_id", workspaceID.String())
	form.Set("csrf", csrf)
	response := request(handler, http.MethodPost, "/oauth/authorize", form, cookies, nil)
	if response.Code != http.StatusBadRequest || response.Header().Get("Location") != "" {
		t.Fatalf("unregistered consent redirect = %d, location %q", response.Code, response.Header().Get("Location"))
	}
}

func TestUXIdentityNotificationRecipientAndCursorIsolation(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspaceID, owner := testWebConfigured(t, 10, false, func(h *Handler) {
		h.cfg.SSEMaxLifetime = 30 * time.Millisecond
	})
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	other := fixtureInvitedUser(t, auth, principal, "recipient@example.com", identity.Member)
	foreign, err := auth.CreateNotification(ctx, PrincipalSystem(), identity.NotificationInput{
		RecipientUserID: other, WorkspaceID: workspaceID, NotificationType: "workspace", Title: "Private recipient marker", Body: "Private recipient body",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	page := request(handler, http.MethodGet, "/notifications", nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Private recipient marker") {
		t.Fatalf("recipient list status = %d or leaked foreign notification", page.Code)
	}
	mark := request(handler, http.MethodPost, "/notifications/"+foreign.ID.String(), url.Values{"csrf": {csrf}}, cookies, nil)
	if mark.Code != http.StatusForbidden {
		t.Fatalf("foreign mark-read status = %d", mark.Code)
	}
	stream := request(handler, http.MethodGet, "/notifications/events?after="+url.QueryEscape(foreign.ID.String()), nil, cookies, nil)
	if stream.Code != http.StatusOK || !strings.Contains(stream.Body.String(), "event: resync") || strings.Contains(stream.Body.String(), "Private recipient") {
		t.Fatalf("foreign cursor stream status = %d or leaked data or missed resync", stream.Code)
	}
	anonymous := request(handler, http.MethodGet, "/notifications/events", nil, nil, nil)
	if anonymous.Code != http.StatusSeeOther || anonymous.Header().Get("Location") != "/login" {
		t.Fatalf("anonymous stream = %d, location %q", anonymous.Code, anonymous.Header().Get("Location"))
	}
}

func TestUXIdentityInvitationExpiryAndRevocationInvalidateHandoff(t *testing.T) {
	for _, state := range []string{"expired", "revoked"} {
		t.Run(state, func(t *testing.T) {
			ctx := context.Background()
			webHandler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
			handler := webHandler.Routes()
			principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			invitation, err := auth.CreateInvitation(ctx, principal, "invitee@example.com", identity.Member, time.Hour, identity.AuditContext{}, invitationTestWorkspaceRole(t, auth, principal))
			if err != nil {
				t.Fatal(err)
			}
			path := "/invitations/" + invitation.Secret
			page := request(handler, http.MethodGet, path, nil, nil, nil)
			csrf := responseCookie(page, "invitation_csrf")
			started := request(handler, http.MethodPost, path+"/sign-in", url.Values{"csrf": {csrf.Value}}, []*http.Cookie{csrf}, nil)
			if started.Code != http.StatusSeeOther {
				t.Fatalf("starting handoff status = %d", started.Code)
			}
			cookies := []*http.Cookie{responseCookie(started, "invitation_handoff"), responseCookie(started, "invitation_handoff_binding")}
			if state == "revoked" {
				err = auth.RevokeInvitation(ctx, principal, invitation.ID, identity.AuditContext{})
			} else {
				_, err = db.ExecContext(ctx, "UPDATE invitations SET expires_at = ? WHERE id = ?", "2000-01-01T00:00:00Z", invitation.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{path, invitationContinuePath} {
				response := request(handler, http.MethodGet, target, nil, cookies, nil)
				if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "private, no-store" ||
					response.Header().Get("Referrer-Policy") != "no-referrer" || strings.Contains(response.Body.String(), invitation.Secret) {
					t.Fatalf("unavailable invitation status = %d or unsafe response", response.Code)
				}
			}
		})
	}
}

func TestUXIdentityManagedInvitationExpiryAndRevocationInvalidateHandoff(t *testing.T) {
	for _, state := range []string{"expired", "revoked"} {
		t.Run(state, func(t *testing.T) {
			ctx := context.Background()
			webHandler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
			handler := webHandler.Routes()
			principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "managed@example.com", identity.ManagementGrants{}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			path := "/managed-invitations/" + invitation.Secret
			started := request(handler, http.MethodGet, path, nil, nil, nil)
			if started.Code != http.StatusSeeOther || started.Header().Get("Location") != managedInvitationContinuePath {
				t.Fatalf("starting managed handoff status = %d", started.Code)
			}
			cookies := []*http.Cookie{responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding")}
			proof, err := auth.BeginManagedWorkspaceEmailVerification(ctx, cookies[0].Value, cookies[1].Value)
			if err != nil {
				t.Fatal(err)
			}
			if state == "revoked" {
				err = auth.RevokeManagedWorkspaceInvitation(ctx, principal, invitation.ID, identity.AuditContext{})
			} else {
				_, err = db.ExecContext(ctx, "UPDATE managed_workspace_invitations SET expires_at = ? WHERE id = ?", "2000-01-01T00:00:00Z", invitation.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{path, managedInvitationContinuePath} {
				response := request(handler, http.MethodGet, target, nil, cookies, nil)
				if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "private, no-store" ||
					response.Header().Get("Referrer-Policy") != "no-referrer" || strings.Contains(response.Body.String(), invitation.Secret) {
					t.Fatalf("unavailable managed invitation status = %d or unsafe response", response.Code)
				}
			}
			proofPath := "/managed-invitations/verify/" + proof.Secret
			proofPage := request(handler, http.MethodGet, proofPath, nil, nil, nil)
			csrf := responseCookie(proofPage, "managed_registration_csrf")
			registration := request(handler, http.MethodPost, proofPath, url.Values{"csrf": {csrf.Value}, "password": {"long-enough-password"}}, []*http.Cookie{csrf}, nil)
			if registration.Code != http.StatusOK || responseCookie(registration, "session").Value != "" ||
				!strings.Contains(registration.Body.String(), `role="alert"`) {
				t.Fatalf("unavailable managed registration status = %d or issued session or omitted error", registration.Code)
			}
		})
	}
}

func TestUXIdentityExpiredResetAndVerificationLinks(t *testing.T) {
	ctx := context.Background()
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := webHandler.Routes()
	reset, err := auth.BeginPasswordReset(ctx, "owner@example.com", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE password_resets SET expires_at = ? WHERE user_id = ?", "2000-01-01T00:00:00Z", owner.UserID); err != nil {
		t.Fatal(err)
	}
	path := "/password-reset/" + reset.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "reset_csrf")
	resetResponse := request(handler, http.MethodPost, path, url.Values{
		"csrf": {csrf.Value}, "password": {"new-password-long-enough"}, "password_confirmation": {"new-password-long-enough"},
	}, []*http.Cookie{csrf, {Name: "locale", Value: "es"}}, nil)
	if resetResponse.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(resetResponse.Body.String(), "El enlace de restablecimiento no es válido o venció.") ||
		strings.Contains(resetResponse.Body.String(), reset.Secret) {
		t.Fatalf("expired reset status = %d or missing localized recovery", resetResponse.Code)
	}
	if _, err := auth.AuthenticateLocal(ctx, "owner@example.com", "long-enough-password"); err != nil {
		t.Fatal("expired reset changed password", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE users SET email_verified_at = NULL WHERE id = ?", owner.UserID); err != nil {
		t.Fatal(err)
	}
	verification, err := auth.BeginEmailVerification(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE email_verifications SET expires_at = ? WHERE user_id = ?", "2000-01-01T00:00:00Z", owner.UserID); err != nil {
		t.Fatal(err)
	}
	expired := request(handler, http.MethodGet, "/account/verify-email/"+verification.Secret, nil, nil, nil)
	if expired.Code != http.StatusUnprocessableEntity || strings.Contains(expired.Body.String(), verification.Secret) ||
		expired.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expired verification status = %d or unsafe response", expired.Code)
	}
}

func TestUXIdentityOwnerCannotDeleteAccountBeforeTransfer(t *testing.T) {
	handler, auth, _, owner := testWeb(t, 10)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	cookies = append(cookies, &http.Cookie{Name: "locale", Value: "es"})
	saved := request(handler, http.MethodPost, "/account/profile", url.Values{
		"csrf": {csrf}, "display_name": {"Owner"}, "locale": {"es"}, "timezone": {"UTC"}, "theme": {"light"},
	}, cookies, nil)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("setting account locale status = %d", saved.Code)
	}
	response := request(handler, http.MethodPost, "/account/delete", url.Values{
		"csrf": {csrf}, "confirm_delete": {"yes"}, "password": {"long-enough-password"},
	}, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(response.Body.String(), "Transfiere la propiedad de los espacios de trabajo antes de eliminar esta cuenta.") ||
		!strings.Contains(response.Body.String(), `action="/account/delete"`) {
		t.Fatalf("owner deletion status = %d or missing localized recovery", response.Code)
	}
	if _, err := auth.AuthenticateLocal(context.Background(), "owner@example.com", "long-enough-password"); err != nil {
		t.Fatal("owner account was deleted", err)
	}
}

func TestUXIdentityMFALockedChallengeCannotSignIn(t *testing.T) {
	ctx := context.Background()
	handler, auth, _, owner := testWebWithMFA(t, 10, true)
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, webTOTPCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	challenge, err := auth.BeginMFALogin(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	challengeCookie := &http.Cookie{Name: "mfa_challenge", Value: challenge.Token}
	page := request(handler, http.MethodGet, "/mfa", nil, []*http.Cookie{challengeCookie}, nil)
	csrf := responseCookie(page, "mfa_csrf")
	cookies := []*http.Cookie{challengeCookie, csrf}
	for i := range 4 {
		response := request(handler, http.MethodPost, "/mfa/totp", url.Values{"csrf": {csrf.Value}, "code": {"invalid"}}, cookies, nil)
		if response.Code != http.StatusUnauthorized || responseCookie(response, "session").Value != "" {
			t.Fatalf("invalid attempt %d status = %d", i+1, response.Code)
		}
	}
	lastAttempt := request(handler, http.MethodPost, "/mfa/totp", url.Values{"csrf": {csrf.Value}, "code": {"invalid"}}, cookies, nil)
	if lastAttempt.Code != http.StatusSeeOther || lastAttempt.Header().Get("Location") != "/login?mfa=ended" || responseCookie(lastAttempt, "session").Value != "" {
		t.Fatalf("fifth invalid attempt = %d, %q or issued session", lastAttempt.Code, lastAttempt.Header().Get("Location"))
	}
	locked := request(handler, http.MethodPost, "/mfa/totp", url.Values{
		"csrf": {csrf.Value}, "code": {webTOTPCode(enrollment.Secret, time.Now())},
	}, cookies, nil)
	if locked.Code != http.StatusSeeOther || locked.Header().Get("Location") != "/login?mfa=ended" || responseCookie(locked, "session").Value != "" {
		t.Fatalf("locked challenge = %d, %q or issued session", locked.Code, locked.Header().Get("Location"))
	}
	expired := request(handler, http.MethodGet, "/mfa", nil, cookies, nil)
	if expired.Code != http.StatusSeeOther || expired.Header().Get("Location") != "/login?mfa=ended" {
		t.Fatalf("locked challenge recovery = %d, %q", expired.Code, expired.Header().Get("Location"))
	}
}

func TestUXIdentityNotificationStreamConnectionLimit(t *testing.T) {
	handler, auth, _, owner := testWebConfigured(t, 1, false, func(h *Handler) {
		h.cfg.SSEMaxLifetime = 5 * time.Second
	})
	cookies, _ := noJSSession(t, auth, owner.UserID)
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notifications/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	addCookies(first, cookies)
	stream, err := server.Client().Do(first)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("first stream status = %d", stream.StatusCode)
	}
	limited := request(handler, http.MethodGet, "/notifications/events", nil, cookies, nil)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "30" ||
		!strings.Contains(limited.Body.String(), `"code":"stream-limit"`) {
		t.Fatalf("connection limit status = %d", limited.Code)
	}
}

func TestUXIdentityNotificationStorageFailureDoesNotExposeDetails(t *testing.T) {
	ctx := context.Background()
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, _ := noJSSession(t, auth, owner.UserID)
	if _, err := db.ExecContext(ctx, "DROP TABLE notifications"); err != nil {
		t.Fatal(err)
	}
	response := request(webHandler.Routes(), http.MethodGet, "/notifications", nil, cookies, nil)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "no such table") {
		t.Fatalf("notification storage failure status = %d or exposed database details", response.Code)
	}
}

func TestUXIdentityAccountProfileValidationPreservesDraft(t *testing.T) {
	ctx := context.Background()
	handler, auth, _, owner := testWeb(t, 10)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	response := request(handler, http.MethodPost, "/account/profile", url.Values{
		"csrf": {csrf}, "display_name": {"Draft owner"}, "locale": {"es"},
		"timezone": {"Not/A_Timezone"}, "theme": {"dark"}, "current_password": {"not-for-redisplay"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `value="Draft owner"`) ||
		!strings.Contains(body, `value="Not/A_Timezone"`) || !strings.Contains(body, `role="alert"`) ||
		!strings.Contains(body, `action="/account/password"`) || strings.Contains(body, "not-for-redisplay") {
		t.Fatalf("invalid profile status = %d or draft, error, or password controls missing", response.Code)
	}
	profile, err := auth.GetUserProfile(ctx, owner.UserID)
	if err != nil || profile.DisplayName == "Draft owner" || profile.Timezone == "Not/A_Timezone" {
		t.Fatalf("invalid draft changed saved profile: %v", err)
	}
}

func TestUXIdentityInvalidProfileSelectsRetainSavedChoices(t *testing.T) {
	ctx := context.Background()
	handler, auth, _, owner := testWeb(t, 10)
	if err := auth.UpdateUserProfile(ctx, owner.UserID, identity.ProfileUpdateInput{
		Locale: "es", Timezone: "UTC", Theme: "dark",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	response := request(handler, http.MethodPost, "/account/profile", url.Values{
		"csrf": {csrf}, "display_name": {"Draft"}, "locale": {"invalid"}, "timezone": {"UTC"}, "theme": {"invalid"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `selected value="es"`) ||
		!strings.Contains(body, `selected value="dark"`) || !strings.Contains(body, `value="Draft"`) ||
		!strings.Contains(body, `role="alert"`) {
		t.Fatalf("invalid profile select status = %d or saved choices and error missing", response.Code)
	}
}
