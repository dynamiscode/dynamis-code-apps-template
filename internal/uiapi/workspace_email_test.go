package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type fakeWorkspaceEmail struct {
	settings           workspaceemail.Settings
	saveErr            error
	saved              *workspaceemail.SaveInput
	getCalls           int
	approval           workspaceemail.OperationalApproval
	approvalErr        error
	savedApproval      *workspaceemail.OperationalApprovalInput
	savedApprovalAudit identity.AuditContext
	savedApprovalActor identity.Principal
}

func (f *fakeWorkspaceEmail) Get(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) (workspaceemail.Settings, error) {
	f.getCalls++
	return f.settings, nil
}

func (f *fakeWorkspaceEmail) Save(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, input workspaceemail.SaveInput, _ identity.AuditContext) error {
	saved := input
	f.saved = &saved
	return f.saveErr
}

func (f *fakeWorkspaceEmail) SaveOperationalApproval(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, input workspaceemail.OperationalApprovalInput, audit identity.AuditContext) (workspaceemail.OperationalApproval, error) {
	saved := input
	f.savedApproval = &saved
	f.savedApprovalActor = actor
	f.savedApprovalAudit = audit
	if f.approvalErr != nil {
		return workspaceemail.OperationalApproval{}, f.approvalErr
	}
	if f.approval.Status == "" {
		f.approval = workspaceemail.OperationalApproval{
			Status: workspaceemail.OperationalApprovalStatusApproved, Effective: true,
			LawfulBasis: input.LawfulBasis, PolicyVersion: workspaceemail.OperationalEmailPolicyVersion,
			RequiredPolicyVersion: workspaceemail.OperationalEmailPolicyVersion,
			Categories:            workspaceemail.RequiredOperationalCategories(), RequiredCategories: workspaceemail.RequiredOperationalCategories(),
			Revision: 1, ApprovedByUserID: &actor.UserID, CanManage: true,
		}
	}
	return f.approval, nil
}

type workspaceEmailFixture struct {
	handler http.Handler
	fake    *fakeWorkspaceEmail
	owner   identity.BootstrapResult
	secret  string
	csrf    string
	denied  string
}

func newWorkspaceEmailFixture(t *testing.T) workspaceEmailFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var otherID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "outsider@example.com", "unused-hash", now).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, identity.UserID(otherID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeWorkspaceEmail{settings: workspaceemail.Settings{
		Configured: true, Provider: "smtp", SenderAddress: "mailer@alpha.example", SenderName: "Alpha Mail",
		Host: "smtp.alpha.example", Port: 587, Username: "alpha-user", PasswordSet: true,
		DomainStatus:     "verified",
		ResendWebhookURL: "https://app.example/webhooks/resend/token", ResendWebhookSecretSet: true,
		Effective: workspaceemail.ConnectionSummary{Configured: true, Provider: "smtp", SenderAddress: "mailer@alpha.example", SenderName: "Alpha Mail"},
	}}
	return workspaceEmailFixture{
		handler: New(service, "service-secret", "https://app.example", WithWorkspaceEmail(fake)),
		fake:    fake, owner: owner, secret: ownerSession.Secret, csrf: ownerSession.CSRFSecret, denied: otherSession.Secret,
	}
}

func (f workspaceEmailFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/settings/email", f.owner.WorkspaceID)
}

func (f workspaceEmailFixture) request(method, secret, csrf, body string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+f.path(), reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

const validEmailBody = `{"provider":"smtp","senderName":"Alpha Mail","senderAddress":"mailer@alpha.example","host":"smtp.alpha.example","port":587,"username":"alpha-user","password":"submitted-secret-value","accountToken":""}`

func TestWorkspaceEmailSettingsRedactedReadAndGates(t *testing.T) {
	fixture := newWorkspaceEmailFixture(t)
	response := fixture.request(http.MethodGet, fixture.secret, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("owner read = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{`"canRead":true`, `"canUpdate":true`, `"configured":true`, `"provider":"smtp"`, `"senderAddress":"mailer@alpha.example"`, `"host":"smtp.alpha.example"`, `"passwordSet":true`, `"accountTokenSet":false`, `"resendWebhookURL":"https://app.example/webhooks/resend/token"`, `"resendWebhookSecretSet":true`, `"locked":false`, `"operationalApproval"`, `"status":"not_configured"`, `"reason":"operational-basis-missing"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("owner read missing %s: %s", want, body)
		}
	}
	if response := fixture.request(http.MethodGet, fixture.denied, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("outsider read = %d, want 403", response.Code)
	}
	if response := fixture.request(http.MethodGet, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out read = %d, want 401", response.Code)
	}
	if response := fixture.request(http.MethodPatch, fixture.secret, "", validEmailBody); response.Code != http.StatusForbidden {
		t.Fatalf("save without CSRF = %d, want 403", response.Code)
	}
	if fixture.fake.saved != nil {
		t.Fatal("save without CSRF reached the email service")
	}
}

func TestWorkspaceEmailOperationalApprovalEndpoint(t *testing.T) {
	fixture := newWorkspaceEmailFixture(t)
	path := prefix + fixture.path() + "/operational-approval"
	request := func(method, secret, csrf, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}
	if got := request(http.MethodPatch, fixture.secret, "", `{"action":"approve","lawfulBasis":"Deployment lawful basis","expectedRevision":0}`); got.Code != http.StatusForbidden {
		t.Fatalf("approval without CSRF = %d %s", got.Code, got.Body.String())
	}
	if got := request(http.MethodPatch, fixture.secret, fixture.csrf, `{"action":"approve","lawfulBasis":"Deployment lawful basis","expectedRevision":0}`); got.Code != http.StatusOK || fixture.fake.savedApproval == nil || fixture.fake.savedApproval.Action != "approve" || fixture.fake.savedApproval.LawfulBasis != "Deployment lawful basis" {
		t.Fatalf("approval save = %d %s saved=%+v", got.Code, got.Body.String(), fixture.fake.savedApproval)
	}
	if got := request(http.MethodPatch, "", "", `{}`); got.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out approval = %d %s", got.Code, got.Body.String())
	}
	fixture.fake.approvalErr = workspaceemail.ErrOperationalApprovalInvalid
	if got := request(http.MethodPatch, fixture.secret, fixture.csrf, `{"action":"approve","lawfulBasis":"","expectedRevision":1}`); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "email-operational-invalid") {
		t.Fatalf("invalid approval = %d %s", got.Code, got.Body.String())
	}
	fixture.fake.approvalErr = workspaceemail.ErrOperationalApprovalConflict
	if got := request(http.MethodPatch, fixture.secret, fixture.csrf, `{"action":"withdraw","expectedRevision":0}`); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "email-operational-stale") {
		t.Fatalf("stale approval = %d %s", got.Code, got.Body.String())
	}
}

func TestWorkspaceEmailSaveValidationAndSecretHandling(t *testing.T) {
	fixture := newWorkspaceEmailFixture(t)

	badSender := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, strings.Replace(validEmailBody, "mailer@alpha.example", "not-an-address", 1))
	if badSender.Code != http.StatusUnprocessableEntity || !strings.Contains(badSender.Body.String(), `"senderAddress"`) {
		t.Fatalf("bad sender = %d, body=%s", badSender.Code, badSender.Body.String())
	}
	if fixture.fake.saved != nil {
		t.Fatal("invalid sender reached the email service")
	}

	badPort := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, strings.Replace(validEmailBody, `"port":587`, `"port":0`, 1))
	if badPort.Code != http.StatusUnprocessableEntity || !strings.Contains(badPort.Body.String(), `"port"`) {
		t.Fatalf("bad port = %d, body=%s", badPort.Code, badPort.Body.String())
	}

	badWebhook := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, `{"provider":"resend","senderAddress":"mailer@alpha.example","password":"re_good","resendWebhookSecret":"not-a-secret"}`)
	if badWebhook.Code != http.StatusUnprocessableEntity || !strings.Contains(badWebhook.Body.String(), `"resendWebhookSecret"`) {
		t.Fatalf("bad webhook secret = %d, body=%s", badWebhook.Code, badWebhook.Body.String())
	}
	if fixture.fake.saved != nil {
		t.Fatal("invalid webhook secret reached the email service")
	}
	fixture.fake.saveErr = nil
	validWebhook := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, `{"provider":"resend","senderAddress":"mailer@alpha.example","password":"re_good","resendWebhookSecret":"`+"whsec_MDEyMzQ1Njc4OTAx"+"MjM0NTY3ODkwMTIzNDU2Nzg5MDE="+`"}`)
	if validWebhook.Code != http.StatusOK || fixture.fake.saved == nil || fixture.fake.saved.ResendWebhookSecret == "" {
		t.Fatalf("valid webhook secret = %d, body=%s", validWebhook.Code, validWebhook.Body.String())
	}
	if strings.Contains(validWebhook.Body.String(), "whsec_") {
		t.Fatalf("valid webhook response leaked secret: %s", validWebhook.Body.String())
	}

	fixture.fake.saveErr = &workspaceemail.LoginError{Reason: "dial tcp: connection refused"}
	login := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, validEmailBody)
	if login.Code != http.StatusUnprocessableEntity || !strings.Contains(login.Body.String(), "SMTP login test failed") || !strings.Contains(login.Body.String(), "connection refused") {
		t.Fatalf("login failure = %d, body=%s", login.Code, login.Body.String())
	}
	if strings.Contains(login.Body.String(), "submitted-secret-value") {
		t.Fatalf("login failure leaked secret: %s", login.Body.String())
	}

	fixture.fake.saveErr = workspaceemail.ErrPasswordRequired
	required := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, validEmailBody)
	if required.Code != http.StatusUnprocessableEntity || !strings.Contains(required.Body.String(), "email-password-required") {
		t.Fatalf("password required = %d, body=%s", required.Code, required.Body.String())
	}

	fixture.fake.saveErr = nil
	fixture.fake.saved = nil
	saved := fixture.request(http.MethodPatch, fixture.secret, fixture.csrf, validEmailBody)
	if saved.Code != http.StatusOK {
		t.Fatalf("valid save = %d, body=%s", saved.Code, saved.Body.String())
	}
	if fixture.fake.saved == nil || fixture.fake.saved.Password != "submitted-secret-value" || fixture.fake.saved.Provider != "smtp" {
		t.Fatalf("service input = %+v", fixture.fake.saved)
	}
	if strings.Contains(saved.Body.String(), "submitted-secret-value") {
		t.Fatalf("save response leaked secret: %s", saved.Body.String())
	}
}

func TestWorkspaceEmailWriteOnlyConcealsStoredSettings(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name:   "Email writer",
		Grants: []identity.RoleGrant{{Permission: "workspace_email:update"}},
	}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, principal, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, principal, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, principal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	invitation, err := service.CreateInvitation(ctx, principal, "writer@example.com", identity.Member, time.Hour, identity.AuditContext{}, roles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeWorkspaceEmail{settings: workspaceemail.Settings{
		Configured: true, Provider: "smtp", SenderAddress: "private@alpha.example",
		Host: "private-smtp.example", Port: 587, Username: "private-user", PasswordSet: true,
	}}
	handler := New(service, "service-secret", "https://app.example", WithWorkspaceEmail(fake))
	path := prefix + fmt.Sprintf("/workspaces/%d/settings/email", owner.WorkspaceID)
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("write-only read = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if fake.getCalls != 0 {
		t.Fatal("write-only read called Get and would leak stored settings")
	}
	for _, leaked := range []string{"private@alpha.example", "private-smtp.example", "private-user"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("write-only read leaked %q: %s", leaked, body)
		}
	}
	for _, want := range []string{`"canRead":false`, `"canUpdate":true`, `"configured":false`} {
		if !strings.Contains(body, want) {
			t.Fatalf("write-only read missing %s: %s", want, body)
		}
	}
}
