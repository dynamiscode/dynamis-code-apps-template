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
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type paymentMethodsFixture struct {
	handler      http.Handler
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	memberSecret string
}

func newPaymentMethodsFixture(t *testing.T) paymentMethodsFixture {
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
	handler := New(service, "service-secret", "https://app.example",
		WithPaymentMethods(transactions.NewService(db, service)))
	// A plain member (no payment_methods:* permissions) for the denied case.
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
	return paymentMethodsFixture{
		handler: handler, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		memberSecret: memberSession.Secret,
	}
}

func (f paymentMethodsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f paymentMethodsFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/transactions/payment-methods%s", f.owner.WorkspaceID, suffix)
}

type paymentMethodsContext struct {
	CanRead   bool `json:"canRead"`
	CanCreate bool `json:"canCreate"`
	CanUpdate bool `json:"canUpdate"`
	Methods   []transactions.Method
}

func (f paymentMethodsFixture) context(t *testing.T) paymentMethodsContext {
	t.Helper()
	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	var body paymentMethodsContext
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func (f paymentMethodsFixture) methodByID(methods []transactions.Method, id string) *transactions.Method {
	for i := range methods {
		if methods[i].ID == id {
			return &methods[i]
		}
	}
	return nil
}

func TestPaymentMethodsContextAndSave(t *testing.T) {
	f := newPaymentMethodsFixture(t)

	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	// Plain member holds no payment_methods:* permission.
	if rec := f.request(http.MethodGet, f.path(""), "", f.memberSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member GET = %d, want 403", rec.Code)
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Wire","enabled":true}`, f.memberSecret, f.csrf); rec.Code != http.StatusForbidden {
		t.Fatalf("member POST = %d, want 403", rec.Code)
	}

	ctxBody := f.context(t)
	if !ctxBody.CanRead || !ctxBody.CanCreate || !ctxBody.CanUpdate {
		t.Fatalf("owner capabilities = %+v", ctxBody)
	}
	if cash := f.methodByID(ctxBody.Methods, "cash"); cash == nil || !cash.Enabled {
		t.Fatalf("seeded cash method missing or disabled: %+v", ctxBody.Methods)
	}

	save := func(body string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	}
	// Missing CSRF is forbidden.
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Wire","enabled":true}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("save without CSRF = %d, want 403", rec.Code)
	}
	// Invalid names are 422 invalid.
	for _, body := range []string{
		`{"name":"","enabled":true}`,
		`{"name":"   ","enabled":true}`,
		`{"name":"cash","enabled":true}`,
		`{"id":"cash","name":"","enabled":true}`,
		`{"id":"cash","name":"x","enabled":true,"extra":1}`,
	} {
		rec := save(body)
		want := http.StatusUnprocessableEntity
		if strings.Contains(body, `"extra"`) {
			want = http.StatusBadRequest
		}
		if rec.Code != want {
			t.Fatalf("save %s = %d (%s), want %d", body, rec.Code, rec.Body.String(), want)
		}
		if want == http.StatusUnprocessableEntity {
			if got := decodeProblem(t, rec)["code"]; got != "payment-method-invalid" {
				t.Fatalf("save %s code = %v, want payment-method-invalid", body, got)
			}
		}
	}

	// Create persists an enabled method.
	rec := save(`{"name":"Wire","enabled":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Method *transactions.Method `json:"method"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Method == nil || created.Method.ID == "" || created.Method.Name != "Wire" || !created.Method.Enabled {
		t.Fatalf("created = %+v", created.Method)
	}
	if got := f.methodByID(f.context(t).Methods, created.Method.ID); got == nil || got.Name != "Wire" {
		t.Fatalf("created method not persisted: %+v", got)
	}

	// Rename + disable persists when another method stays enabled.
	rec = save(fmt.Sprintf(`{"id":%q,"name":"Wire transfer","enabled":false}`, created.Method.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("update = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := f.methodByID(f.context(t).Methods, created.Method.ID); got == nil || got.Name != "Wire transfer" || got.Enabled {
		t.Fatalf("updated method not persisted: %+v", got)
	}

	// Disabling every other method leaves cash as the last enabled one:
	// disabling it must be rejected and must not persist.
	for _, m := range f.context(t).Methods {
		if m.ID == "cash" || !m.Enabled {
			continue
		}
		rec = save(fmt.Sprintf(`{"id":%q,"name":%q,"enabled":false}`, m.ID, m.Name))
		if rec.Code != http.StatusOK {
			t.Fatalf("disable %s = %d (%s)", m.ID, rec.Code, rec.Body.String())
		}
	}
	rec = save(`{"id":"cash","name":"cash","enabled":false}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("disable last = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	if got := decodeProblem(t, rec)["code"]; got != "payment-method-last-enabled" {
		t.Fatalf("disable last code = %v, want payment-method-last-enabled", got)
	}
	if got := f.methodByID(f.context(t).Methods, "cash"); got == nil || !got.Enabled {
		t.Fatalf("last enabled method was disabled anyway: %+v", got)
	}
}
