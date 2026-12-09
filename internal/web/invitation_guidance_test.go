package web

import (
	"context"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestInvitationPageExplainsAccountAndRoleRequirements(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	principal, err := auth.Authorize(context.Background(), owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(context.Background(), principal, "invitee@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	path := "/invitations/" + invitation.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	body := page.Body.String()
	for _, want := range []string{
		"You are invited as Admin to workspace Example.",
		"Only the invited email address can accept this invitation. If you are signed in with another account, sign out and reopen this link.",
		"If you already have an account for the invited email, sign in instead of creating another account.",
		"Sign in, then accept",
		"/sign-in\" method=\"post\"",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("invitation page is missing account guidance %q (status %d)", want, page.Code)
		}
	}
	if strings.Contains(body, "/login?return_to=/invitations/") {
		t.Fatal("invitation page includes the invitation secret in the login return target")
	}
	if page.Header().Get("Cache-Control") != "private, no-store" || page.Header().Get("Referrer-Policy") != "no-referrer" ||
		page.Header().Get("X-Robots-Tag") != "noindex, nofollow, noarchive" {
		t.Fatalf("invitation page security headers = %+v", page.Header())
	}
	spanish := request(handler, http.MethodGet, path, nil, []*http.Cookie{{Name: "locale", Value: "es"}}, nil)
	if !strings.Contains(spanish.Body.String(), "Solo la dirección de correo invitada puede aceptar esta invitación.") ||
		!strings.Contains(spanish.Body.String(), "Si ya tienes una cuenta con el correo invitado") {
		t.Fatal("invitation guidance is not translated to Spanish")
	}
	if !strings.Contains(spanish.Body.String(), "al espacio de trabajo Example.") {
		t.Fatal("Spanish invitation does not show the workspace name")
	}

	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	adminPage := request(handler, http.MethodGet, "/workspaces/"+workspaceID.String()+"/settings/invitations", nil, cookies, nil)
	if adminPage.Code != http.StatusOK || !strings.Contains(adminPage.Body.String(), "Select at least one role for a non-admin.") {
		t.Fatalf("invitation management page = %d; role permissions missing", adminPage.Code)
	}
}

func TestInvitationSignInUsesBoundOpaqueReturnAndPreservesWrongAccountRecovery(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	principal, err := auth.Authorize(context.Background(), owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(context.Background(), principal, "invitee@example.com", identity.Member, time.Hour, identity.AuditContext{}, invitationTestWorkspaceRole(t, auth, principal))
	if err != nil {
		t.Fatal(err)
	}
	path := "/invitations/" + invitation.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "invitation_csrf").Value
	invalidCSRF := request(handler, http.MethodPost, path+"/sign-in", url.Values{"csrf": {"wrong"}}, []*http.Cookie{
		{Name: "invitation_csrf", Value: csrf},
	}, nil)
	if invalidCSRF.Code != http.StatusForbidden || responseCookie(invalidCSRF, "invitation_handoff").Value != "" {
		t.Fatalf("anonymous sign-in with invalid CSRF = %d, handoff issued=%v", invalidCSRF.Code, responseCookie(invalidCSRF, "invitation_handoff").Value != "")
	}
	started := request(handler, http.MethodPost, path+"/sign-in", url.Values{"csrf": {csrf}}, []*http.Cookie{{Name: "invitation_csrf", Value: csrf}}, nil)
	if started.Code != http.StatusSeeOther || started.Header().Get("Location") != invitationLoginLocation {
		t.Fatalf("handoff start = %d, expected fixed login return target; raw invitation secret exposed=%v", started.Code, strings.Contains(started.Header().Get("Location"), invitation.Secret))
	}
	if strings.Contains(started.Header().Get("Location"), invitation.Secret) {
		t.Fatal("handoff redirect exposes invitation secret")
	}
	handoffCookie := responseCookie(started, "invitation_handoff")
	bindingCookie := responseCookie(started, "invitation_handoff_binding")
	if handoffCookie.Value == "" || bindingCookie.Value == "" || handoffCookie.Value == invitation.Secret || bindingCookie.Value == invitation.Secret ||
		!handoffCookie.HttpOnly || !bindingCookie.HttpOnly || handoffCookie.SameSite != http.SameSiteLaxMode || bindingCookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("handoff cookies do not have opaque, browser-bound cookie properties")
	}
	loginCookies := []*http.Cookie{handoffCookie, bindingCookie}
	login := request(handler, http.MethodGet, invitationLoginLocation, nil, loginCookies, nil)
	if login.Code != http.StatusOK || !strings.Contains(login.Body.String(), `name="return_to" value="/invitations/continue"`) ||
		strings.Contains(login.Body.String(), invitation.Secret) {
		t.Fatalf("login return target status/body = %d, secret exposed=%v", login.Code, strings.Contains(login.Body.String(), invitation.Secret))
	}

	wrongSession, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	boundCookies := append(loginCookies, &http.Cookie{Name: "session", Value: wrongSession.Secret}, &http.Cookie{Name: "csrf", Value: wrongSession.CSRFSecret})
	continued := request(handler, http.MethodGet, invitationContinuePath, nil, boundCookies, nil)
	if continued.Code != http.StatusOK || !strings.Contains(continued.Body.String(), "invitee@example.com") {
		t.Fatalf("continue page = %d, invited email missing", continued.Code)
	}
	if !strings.Contains(continued.Body.String(), "to workspace Example.") || strings.Contains(continued.Body.String(), "to workspace "+workspaceID.String()+".") {
		t.Fatal("continuation does not show the workspace name")
	}
	wrongAccountPage := request(handler, http.MethodGet, path, nil, boundCookies, nil)
	if wrongAccountPage.Code != http.StatusOK || !strings.Contains(wrongAccountPage.Body.String(), `action="`+path+`/sign-in"`) {
		t.Fatalf("signed-in invitation page = %d, account recovery form missing", wrongAccountPage.Code)
	}
	invalidSessionCSRF := request(handler, http.MethodPost, path+"/sign-in", url.Values{"csrf": {"wrong"}}, boundCookies, nil)
	if invalidSessionCSRF.Code != http.StatusForbidden || responseCookie(invalidSessionCSRF, "invitation_handoff").Value != "" {
		t.Fatalf("signed-in recovery with invalid CSRF = %d, handoff issued=%v", invalidSessionCSRF.Code, responseCookie(invalidSessionCSRF, "invitation_handoff").Value != "")
	}
	recovery := request(handler, http.MethodPost, path+"/sign-in", url.Values{"csrf": {wrongSession.CSRFSecret}}, boundCookies, nil)
	if recovery.Code != http.StatusSeeOther || recovery.Header().Get("Location") != invitationLoginLocation ||
		responseCookie(recovery, "invitation_handoff").Value == "" {
		t.Fatalf("signed-in account recovery = %d, fixed target retained=%v, handoff issued=%v", recovery.Code, recovery.Header().Get("Location") == invitationLoginLocation, responseCookie(recovery, "invitation_handoff").Value != "")
	}
	wrongAccount := request(handler, http.MethodPost, invitationContinuePath, url.Values{"csrf": {wrongSession.CSRFSecret}}, boundCookies, nil)
	if wrongAccount.Code != http.StatusUnprocessableEntity || !strings.Contains(wrongAccount.Body.String(), "Only the invited email address can accept") {
		t.Fatalf("wrong account response = %d", wrongAccount.Code)
	}
	stillActive := request(handler, http.MethodGet, invitationContinuePath, nil, boundCookies, nil)
	if stillActive.Code != http.StatusOK {
		t.Fatalf("wrong account consumed handoff: status %d", stillActive.Code)
	}
	loggedOut := request(handler, http.MethodPost, "/logout", url.Values{"csrf": {wrongSession.CSRFSecret}}, boundCookies, nil)
	if loggedOut.Code != http.StatusSeeOther || loggedOut.Header().Get("Location") != invitationLoginLocation || strings.Contains(loggedOut.Header().Get("Location"), invitation.Secret) {
		t.Fatalf("wrong-account logout = %d, fixed return target correct=%v, raw invitation secret exposed=%v", loggedOut.Code, loggedOut.Header().Get("Location") == invitationLoginLocation, strings.Contains(loggedOut.Header().Get("Location"), invitation.Secret))
	}
	ordinarySession, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ordinaryLogout := request(handler, http.MethodPost, "/logout", url.Values{"csrf": {ordinarySession.CSRFSecret}}, []*http.Cookie{
		{Name: "session", Value: ordinarySession.Secret}, {Name: "csrf", Value: ordinarySession.CSRFSecret},
	}, nil)
	if ordinaryLogout.Code != http.StatusSeeOther || ordinaryLogout.Header().Get("Location") != "/login" {
		t.Fatalf("ordinary logout = %d; default login redirect preserved=%v", ordinaryLogout.Code, ordinaryLogout.Header().Get("Location") == "/login")
	}
}

func TestInvitationContinueRejectsInvalidOpaqueState(t *testing.T) {
	handler, _, _, _ := testWeb(t, 10)
	response := request(handler, http.MethodGet, invitationContinuePath, nil, []*http.Cookie{
		{Name: "invitation_handoff", Value: "invalid-state"},
		{Name: "invitation_handoff_binding", Value: "invalid-binding"},
	}, nil)
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "This invitation link is unavailable.") ||
		response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("invalid handoff response = %d headers=%+v", response.Code, response.Header())
	}
}

func TestInvitationSignInCSRFRejectionRetainsPrivateHeaders(t *testing.T) {
	handler, _, _, _ := testWeb(t, 10)
	response := request(handler, http.MethodPost, "/invitations/unavailable/sign-in",
		url.Values{"csrf": {"wrong-value"}}, nil, nil)
	if response.Code != http.StatusForbidden || response.Header().Get("Referrer-Policy") != "no-referrer" ||
		response.Header().Get("X-Robots-Tag") != "noindex, nofollow, noarchive" {
		t.Fatalf("invitation sign-in CSRF rejection did not retain privacy headers (status %d)", response.Code)
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "invitation_handoff" || cookie.Name == "invitation_handoff_binding" {
			t.Fatal("rejected sign-in issued a handoff cookie")
		}
	}
}

func TestInvitationReturnSurvivesMFAWithoutSecretReturnTarget(t *testing.T) {
	handler, auth, workspaceID, owner := testWebWithMFA(t, 10, true)
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, principal, "mfa-invitee@example.com", identity.Member, time.Hour, identity.AuditContext{}, invitationTestWorkspaceRole(t, auth, principal))
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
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
	cookies := []*http.Cookie{
		{Name: "invitation_handoff", Value: handoff.Token},
		{Name: "invitation_handoff_binding", Value: handoff.Binding},
	}
	loginPage := request(handler, http.MethodGet, invitationLoginLocation, nil, cookies, nil)
	loginCSRF := responseCookie(loginPage, "login_csrf").Value
	cookies = append(cookies, &http.Cookie{Name: "login_csrf", Value: loginCSRF})
	login := request(handler, http.MethodPost, "/login", url.Values{
		"csrf": {loginCSRF}, "email": {"owner@example.com"}, "password": {"long-enough-password"},
		"return_to": {invitationContinuePath},
	}, cookies, nil)
	if login.Code != http.StatusSeeOther || login.Header().Get("Location") != "/mfa" ||
		responseCookie(login, "mfa_return_to").Value != invitationContinuePath || strings.Contains(login.Header().Get("Location"), invitation.Secret) {
		t.Fatalf("invitation MFA return = %d, fixed target retained=%v, raw invitation secret exposed=%v", login.Code, responseCookie(login, "mfa_return_to").Value == invitationContinuePath, strings.Contains(login.Header().Get("Location"), invitation.Secret))
	}
}

func TestInvitationFailureExplainsWrongAccountAndRecovery(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	principal, err := auth.Authorize(context.Background(), owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(context.Background(), principal, "invitee@example.com", identity.Member, time.Hour, identity.AuditContext{}, invitationTestWorkspaceRole(t, auth, principal))
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/invitations/" + invitation.Secret

	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Only the invited email address can accept this invitation") ||
		!strings.Contains(page.Body.String(), `action="/logout"`) {
		t.Fatalf("authenticated invitation page = %d; account recovery guidance missing", page.Code)
	}

	response := request(handler, http.MethodPost, path, url.Values{"action": {"accept"}, "csrf": {session.CSRFSecret}}, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(response.Body.String(), "Only the invited email address can accept this invitation") ||
		!strings.Contains(response.Body.String(), "Sign in, then accept") {
		t.Fatalf("wrong-account acceptance response = %d; recovery guidance missing", response.Code)
	}
	const safeFailure = "This invitation cannot be accepted. Verify that your account email matches and is verified."
	if !strings.Contains(response.Body.String(), safeFailure) {
		t.Fatal("wrong-account response omitted the generic invitation failure")
	}
	expired := request(handler, http.MethodPost, "/invitations/unavailable-token", url.Values{
		"action": {"accept"}, "csrf": {session.CSRFSecret},
	}, cookies, nil)
	if expired.Code != http.StatusUnprocessableEntity || !strings.Contains(expired.Body.String(), safeFailure) {
		t.Fatal("unavailable-token acceptance did not keep the generic invitation failure")
	}
}

func TestUnavailableInvitationExplainsHowToRecover(t *testing.T) {
	handler, _, _, _ := testWeb(t, 10)
	response := request(handler, http.MethodGet, "/invitations/unavailable-token", nil, nil, nil)
	if response.Code != http.StatusNotFound ||
		!strings.Contains(response.Body.String(), "This invitation link is unavailable.") ||
		!strings.Contains(response.Body.String(), "Ask the inviter to review the access and send a new invitation.") {
		t.Fatalf("unavailable invitation response = %d; recovery guidance missing", response.Code)
	}
}

func TestInvitationManagementSelectsAndReplacesRoles(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	roleID := invitationTestWorkspaceRole(t, auth, principal)
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/invitations"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Invitation test role") {
		t.Fatalf("selectable invitation role missing: %d", page.Code)
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "email": {"person@example.com"}, "role": {"member"}, "role_ids": {string(roleID)}}
	created := request(handler, http.MethodPost, path, form, cookies, nil)
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), "Copy this invitation link") {
		t.Fatalf("create invitation: %d", created.Code)
	}
	invitations, err := auth.ListInvitations(ctx, principal)
	if err != nil || len(invitations) != 1 || len(invitations[0].RoleIDs) != 1 || invitations[0].RoleIDs[0] != roleID {
		t.Fatalf("offered roles: %v, %v", invitations, err)
	}
	form.Set("replace_invitation_id", invitations[0].ID.String())
	replaced := request(handler, http.MethodPost, path, form, cookies, nil)
	if replaced.Code != http.StatusOK || !strings.Contains(replaced.Body.String(), "Copy this invitation link") {
		t.Fatalf("replace invitation: %d", replaced.Code)
	}
}

func TestInvitationCreateMissingRoleKeepsForm(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.InvitationsManage)
	writerSession := writeOnlySession(t, auth, owner, "invitations:create")
	roles, err := auth.ListWorkspaceRoles(ctx, principal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("invitation roles: %v, %v", roles, err)
	}
	roleID := roles[0].ID
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspaceID.String() + "/settings/invitations"
	for _, tc := range []struct {
		name    string
		session identity.NewSession
	}{
		{"owner", ownerSession},
		{"write only", writerSession},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cookies := []*http.Cookie{{Name: "session", Value: tc.session.Secret}, {Name: "csrf", Value: tc.session.CSRFSecret}}
			form := url.Values{"csrf": {tc.session.CSRFSecret}, "action": {"create"}, "email": {tc.name + "@example.com"}, "role": {"member"}, "lifetime": {"123"}}
			form.Set("email", strings.ReplaceAll(form.Get("email"), " ", ""))
			response := request(handler, http.MethodPost, path, form, cookies, nil)
			body := response.Body.String()
			for _, want := range []string{"Select at least one workspace role for a member.", `name="email"`, `value="` + form.Get("email") + `"`, `value="123"`, `name="role_ids"`, "Create invitation"} {
				if !strings.Contains(body, want) {
					t.Errorf("response missing %q", want)
				}
			}
			if response.Code != http.StatusUnprocessableEntity || strings.Contains(body, "The request was processed.") {
				t.Fatalf("missing role response = %d", response.Code)
			}
			form.Set("role_ids", string(roleID))
			created := request(handler, http.MethodPost, path, form, cookies, nil)
			if created.Code != http.StatusOK {
				t.Fatalf("corrected invitation response = %d", created.Code)
			}
			invitations, err := auth.ListInvitations(ctx, principal)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, invitation := range invitations {
				found = found || invitation.Email == form.Get("email")
			}
			if !found {
				t.Fatal("corrected invitation was not created")
			}
		})
	}
}

func TestInvitationMissingRolePreservesReplacementAndConcealsBlindTarget(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.InvitationsManage)
	writer := writeOnlySession(t, auth, owner, "invitations:create")
	roles, err := auth.ListWorkspaceRoles(ctx, principal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("invitation roles: %v, %v", roles, err)
	}
	roleID := roles[0].ID
	invitation, err := auth.CreateInvitation(ctx, principal, "existing@example.com", identity.Member, time.Hour, identity.AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspaceID.String() + "/settings/invitations"
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "email": {"existing@example.com"}, "role": {"member"}, "lifetime": {"60"}, "replace_invitation_id": {invitation.ID.String()}}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	response := request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `value="`+invitation.ID.String()+`" selected`) {
		t.Fatalf("replacement form not preserved: %d", response.Code)
	}
	form.Set("csrf", writer.CSRFSecret)
	cookies = []*http.Cookie{{Name: "session", Value: writer.Secret}, {Name: "csrf", Value: writer.CSRFSecret}}
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "Select at least one workspace role for a member.") {
		t.Fatalf("blind replacement disclosed validation: %d", response.Code)
	}
}

func TestInvitationNewAccountRequiresEmailedProof(t *testing.T) {
	mailer := &recordingMailer{}
	raw, auth, workspaceID, owner := testWebRaw(t, 10, mailer)
	mux := http.NewServeMux()
	raw.registerInvitationProofRoutes(mux)
	mux.Handle("/", raw.Routes())
	handler := raw.localeMiddleware(mux)
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	roleID := invitationTestWorkspaceRole(t, auth, principal)
	invitation, err := auth.CreateInvitation(ctx, principal, "new-person@example.com", identity.Member, time.Hour, identity.AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/invitations/" + invitation.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "invitation_csrf")
	response := request(handler, http.MethodPost, path, url.Values{"csrf": {csrf.Value}, "action": {"register"}, "password": {"attacker-chosen-password"}}, []*http.Cookie{csrf}, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Check your email") {
		t.Fatalf("request verification: %d", response.Code)
	}
	if _, err := auth.AuthenticateLocal(ctx, "new-person@example.com", "attacker-chosen-password"); err == nil {
		t.Fatal("password was accepted before email proof")
	}
	link := strings.TrimPrefix(mailer.body, "Verify your email with this link: ")
	parsed, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(parsed.Path, "/invitations/") || !strings.HasSuffix(parsed.Path, "/verify") {
		t.Fatal("email did not contain a valid verification link")
	}
	proofPage := request(handler, http.MethodGet, parsed.Path, nil, nil, nil)
	if proofPage.Code != http.StatusOK || proofPage.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("verification page: %d", proofPage.Code)
	}
	proofCSRF := responseCookie(proofPage, "invitation_csrf")
	completed := request(handler, http.MethodPost, parsed.Path, url.Values{"csrf": {proofCSRF.Value}, "password": {"recipient-long-password"}}, []*http.Cookie{proofCSRF}, nil)
	if completed.Code != http.StatusSeeOther {
		t.Fatalf("verified registration: %d", completed.Code)
	}
	if _, err := auth.AuthenticateLocal(ctx, "new-person@example.com", "recipient-long-password"); err != nil {
		t.Fatalf("verified account login: %v", err)
	}
	replay := request(handler, http.MethodPost, parsed.Path, url.Values{"csrf": {proofCSRF.Value}, "password": {"recipient-long-password"}}, []*http.Cookie{proofCSRF}, nil)
	if replay.Code != http.StatusNotFound {
		t.Fatalf("replayed verification: %d", replay.Code)
	}
}

func TestInvitationEmailDeliveryFailureCanRetry(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10, failingMailer{})
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	roleID := invitationTestWorkspaceRole(t, auth, principal)
	invitation, err := auth.CreateInvitation(ctx, principal, "retry@example.com", identity.Member, time.Hour, identity.AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/invitations/" + invitation.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "invitation_csrf")
	failed := request(handler, http.MethodPost, path, url.Values{"csrf": {csrf.Value}, "action": {"register"}}, []*http.Cookie{csrf}, nil)
	if failed.Code != http.StatusServiceUnavailable || !strings.Contains(failed.Body.String(), "Try again") {
		t.Fatalf("verification delivery failure: %d", failed.Code)
	}
	if _, err := auth.InvitationForSecret(ctx, invitation.Secret); err != nil {
		t.Fatalf("delivery failure invalidated invitation: %v", err)
	}
}

func TestInvitationExistingAccountVerificationReturnsToHandoff(t *testing.T) {
	mailer := &recordingMailer{}
	raw, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false, mailer)
	handler := raw.Routes()
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, principal, "owner@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET email_verified_at = NULL WHERE id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/invitations/" + invitation.Secret
	handoff := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"verify"}}, cookies, nil)
	if handoff.Code != http.StatusSeeOther || handoff.Header().Get("Location") != "/account" {
		t.Fatalf("verification handoff: %d", handoff.Code)
	}
	cookies = append(cookies, responseCookie(handoff, "invitation_handoff"), responseCookie(handoff, "invitation_handoff_binding"))
	sent := request(handler, http.MethodPost, "/account/verify-email", url.Values{"csrf": {session.CSRFSecret}}, cookies, nil)
	if sent.Code != http.StatusSeeOther {
		t.Fatalf("request account verification: %d", sent.Code)
	}
	parsed, err := url.Parse(strings.TrimPrefix(mailer.body, "Verify your email with this link: "))
	if err != nil || !strings.HasPrefix(parsed.Path, "/account/verify-email/") {
		t.Fatal("account verification link missing")
	}
	verified := request(handler, http.MethodGet, parsed.Path, nil, cookies, nil)
	if verified.Code != http.StatusOK || !strings.Contains(verified.Body.String(), `href="/invitations/continue"`) {
		t.Fatalf("verification did not preserve handoff: %d", verified.Code)
	}
	accepted := request(handler, http.MethodPost, "/invitations/continue", url.Values{"csrf": {session.CSRFSecret}}, cookies, nil)
	if accepted.Code != http.StatusSeeOther {
		t.Fatalf("accept existing membership: %d", accepted.Code)
	}
	if _, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.OwnershipTransfer); err != nil {
		t.Fatalf("existing owner status changed: %v", err)
	}
}

func invitationTestWorkspaceRole(t *testing.T, auth *identity.Service, actor identity.Principal) identity.WorkspaceRoleID {
	t.Helper()
	ctx := context.Background()
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Invitation test role"}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, actor)
	if err != nil || len(roles) != 1 {
		t.Fatalf("invitation role: %v, %v", roles, err)
	}
	return roles[0].ID
}
