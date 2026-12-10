package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

type webhooksFixture struct {
	handler      http.Handler
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	tokenID      string
	memberSecret string
}

func newWebhooksFixture(t *testing.T, encrypt bool) webhooksFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateAPIToken(ctx, principal, "webhook authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var keys map[int][]byte
	primary := 0
	if encrypt {
		keys = map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}
		primary = config.GeneralKeyVersion
	}
	wh := webhooks.NewService(db, config.SQLite, service, secretbox.New(keys, primary), nil)
	handler := New(service, "service-secret", "https://app.example", WithWebhooks(wh))
	// A plain member (no webhooks:* permissions) for the denied case.
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateInvitation(ctx, inviter, "member@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	memberID, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "member-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	members, err := service.ListMembers(ctx, inviter)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.UserID == memberID {
			if err := service.ChangeMemberRole(ctx, inviter, m.ID, identity.Member, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	memberSession, err := service.CreateSession(ctx, memberID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return webhooksFixture{
		handler: handler, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		tokenID: token.ID.String(), memberSecret: memberSession.Secret,
	}
}

func (f webhooksFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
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
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, request)
	return rec
}

func (f webhooksFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/webhooks%s", f.owner.WorkspaceID, suffix)
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v (body %q)", err, rec.Body.String())
	}
	if problem.Code == "" {
		t.Fatalf("problem code empty (body %q)", rec.Body.String())
	}
	return map[string]any{"code": problem.Code, "detail": problem.Detail}
}

func TestWebhooksContextAndCRUD(t *testing.T) {
	f := newWebhooksFixture(t, true)

	// Signed-out is unauthorized.
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	// Plain member holds no webhooks:* permission.
	if rec := f.request(http.MethodGet, f.path(""), "", f.memberSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member GET = %d, want 403", rec.Code)
	}

	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	var ctxBody struct {
		CanCreate           bool             `json:"canCreate"`
		CanRead             bool             `json:"canRead"`
		CanDelete           bool             `json:"canDelete"`
		CanRotate           bool             `json:"canRotate"`
		SecretKeyConfigured bool             `json:"secretKeyConfigured"`
		SupportedEvents     []string         `json:"supportedEvents"`
		Webhooks            []map[string]any `json:"webhooks"`
		Tokens              []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ctxBody); err != nil {
		t.Fatal(err)
	}
	if !ctxBody.CanCreate || !ctxBody.CanRead || !ctxBody.CanDelete || !ctxBody.CanRotate {
		t.Fatalf("owner capabilities = %+v", ctxBody)
	}
	if !ctxBody.SecretKeyConfigured {
		t.Fatal("secretKeyConfigured = false, want true")
	}
	if len(ctxBody.SupportedEvents) != len(webhooks.SupportedEvents) {
		t.Fatalf("supportedEvents = %v", ctxBody.SupportedEvents)
	}
	if len(ctxBody.Tokens) != 1 || ctxBody.Tokens[0].ID != f.tokenID {
		t.Fatalf("tokens = %+v", ctxBody.Tokens)
	}
	if strings.Contains(rec.Body.String(), `"secret"`) {
		t.Fatal("context leaks a secret field")
	}

	create := func(body string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, f.path("/create"), body, f.secret, f.csrf)
	}
	// Per-field validation.
	cases := []struct{ body, code string }{
		{fmt.Sprintf(`{"name":"","url":"https://example.com/hook","events":["client.created"],"tokenId":%q}`, f.tokenID), "webhook-name-invalid"},
		{fmt.Sprintf(`{"name":"Hook","url":"http://example.com/hook","events":["client.created"],"tokenId":%q}`, f.tokenID), "webhook-url-invalid"},
		{fmt.Sprintf(`{"name":"Hook","url":"https://example.com/hook","events":[],"tokenId":%q}`, f.tokenID), "webhook-events-invalid"},
		{fmt.Sprintf(`{"name":"Hook","url":"https://example.com/hook","events":["bogus"],"tokenId":%q}`, f.tokenID), "webhook-events-invalid"},
		{`{"name":"Hook","url":"https://example.com/hook","events":["client.created"],"tokenId":""}`, "webhook-token-invalid"},
		{`{"name":"Hook","url":"https://example.com/hook","events":["client.created"],"tokenId":"nope"}`, "webhook-token-invalid"},
	}
	for _, tc := range cases {
		rec := create(tc.body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("create %s = %d (%s), want 422", tc.body, rec.Code, rec.Body.String())
		}
		if got := decodeProblem(t, rec)["code"]; got != tc.code {
			t.Fatalf("create %s code = %v, want %s", tc.body, got, tc.code)
		}
	}
	// Missing CSRF is forbidden.
	rec = f.request(http.MethodPost, f.path("/create"), `{}`, f.secret, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}

	rec = create(fmt.Sprintf(`{"name":"Hook","url":"https://example.com/hook","events":["client.created","client.deleted"],"tokenId":%q}`, f.tokenID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Webhook struct {
			ID     string   `json:"id"`
			Name   string   `json:"name"`
			Events []string `json:"events"`
		} `json:"webhook"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Webhook.ID == "" || created.Secret == "" {
		t.Fatalf("created = %+v", created)
	}
	webhookPath := f.path("/" + created.Webhook.ID)

	// List readback never repeats the secret.
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), created.Secret) || strings.Contains(rec.Body.String(), `"secret"`) {
		t.Fatalf("readback leaks secret: %d %s", rec.Code, rec.Body.String())
	}

	// Rotate returns a fresh secret once.
	rec = f.request(http.MethodPost, webhookPath+"/rotate", `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate = %d (%s)", rec.Code, rec.Body.String())
	}
	var rotated struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.Secret == "" || rotated.Secret == created.Secret {
		t.Fatalf("rotated secret = %q", rotated.Secret)
	}
	// Unknown webhook rotate is 404.
	rec = f.request(http.MethodPost, f.path("/missing/rotate"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("rotate missing = %d, want 404", rec.Code)
	}

	// Delete requires confirmation.
	rec = f.request(http.MethodPost, webhookPath+"/delete", `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("delete unconfirmed = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := decodeProblem(t, rec)["code"]; got != "webhook-delete-confirmation-required" {
		t.Fatalf("delete code = %v", got)
	}
	rec = f.request(http.MethodPost, webhookPath+"/delete", `{"confirm":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	var after struct {
		Webhooks []map[string]any `json:"webhooks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Webhooks) != 0 {
		t.Fatalf("webhooks after delete = %v", after.Webhooks)
	}
}

func TestWebhooksMissingEncryptionKey(t *testing.T) {
	f := newWebhooksFixture(t, false)
	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d (%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		SecretKeyConfigured bool `json:"secretKeyConfigured"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.SecretKeyConfigured {
		t.Fatal("secretKeyConfigured = true, want false without key")
	}
	rec = f.request(http.MethodPost, f.path("/create"),
		fmt.Sprintf(`{"name":"Hook","url":"https://example.com/hook","events":["client.created"],"tokenId":%q}`, f.tokenID),
		f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create without key = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := decodeProblem(t, rec)["code"]; got != "webhook-secret-key-missing" {
		t.Fatalf("code = %v, want webhook-secret-key-missing", got)
	}
}
