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

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type currencySettingsFixture struct {
	handler    http.Handler
	withoutSvc http.Handler
	owner      identity.BootstrapResult
	secret     string
	csrf       string
	viewer     string
	viewerCSRF string
	writer     string
	writerCSRF string
	stranger   string
}

func newCurrencySettingsFixture(t *testing.T) currencySettingsFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	handler := New(service, "service-secret", "https://app.example",
		WithCurrencySettings(currency.NewService(db, service)))
	withoutSvc := New(service, "service-secret", "https://app.example")

	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatalf("inviter authorize: %v", err)
	}
	makeUser := func(email, roleID, grants string) (string, string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, ?, '[]', ?)`, owner.WorkspaceID, roleID, roleID, grants); err != nil {
			t.Fatalf("insert role %s: %v", roleID, err)
		}
		var user identity.UserID
		if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?, 'now') RETURNING id`, email).Scan(&user); err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		if err := service.AddMember(ctx, inviter, user, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID(roleID)); err != nil {
			t.Fatalf("add member %s: %v", email, err)
		}
		s, err := service.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatalf("session %s: %v", email, err)
		}
		return s.Secret, s.CSRFSecret
	}
	viewer, viewerCSRF := makeUser("viewer@example.com", "currency-viewer", `[{"Permission":"currencies:read"}]`)
	writer, writerCSRF := makeUser("writer@example.com", "currency-writer", `[{"Permission":"currencies:update"}]`)
	stranger, _ := makeUser("stranger@example.com", "currency-stranger", `[]`)
	return currencySettingsFixture{
		handler: handler, withoutSvc: withoutSvc, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewer: viewer, viewerCSRF: viewerCSRF,
		writer: writer, writerCSRF: writerCSRF,
		stranger: stranger,
	}
}

func (f currencySettingsFixture) requestOn(h http.Handler, method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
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
	h.ServeHTTP(rec, request)
	return rec
}

func (f currencySettingsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	return f.requestOn(f.handler, method, path, body, secret, csrf)
}

func (f currencySettingsFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/settings/currencies", f.owner.WorkspaceID)
}

type currencyTestJSON struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
}

type currencySettingsTestContext struct {
	WorkspaceID      int64              `json:"workspaceId"`
	CanRead          bool               `json:"canRead"`
	CanWrite         bool               `json:"canWrite"`
	CanReadWorkspace bool               `json:"canReadWorkspace"`
	Revision         int64              `json:"revision"`
	Currencies       []currencyTestJSON `json:"currencies"`
	Available        []currencyTestJSON `json:"available"`
}

func decodeCurrencyContext(t *testing.T, rec *httptest.ResponseRecorder) currencySettingsTestContext {
	t.Helper()
	var body currencySettingsTestContext
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode context: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func decodeCurrencyProblemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v (body %q)", err, rec.Body.String())
	}
	return problem.Code
}

func codes(list []currencyTestJSON) []string {
	out := make([]string, 0, len(list))
	for _, c := range list {
		out = append(out, c.Code)
	}
	return out
}

func TestCurrencySettings(t *testing.T) {
	f := newCurrencySettingsFixture(t)

	if rec := f.requestOn(f.withoutSvc, http.MethodGet, f.path(), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without service = %d, want 404", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path(), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path(), "", f.stranger, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("stranger GET = %d, want 403", rec.Code)
	}

	rec := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	ctx := decodeCurrencyContext(t, rec)
	if !ctx.CanRead || !ctx.CanWrite || !ctx.CanReadWorkspace {
		t.Fatalf("owner facts = %+v, want read+write+workspace read", ctx)
	}
	if len(ctx.Currencies) != 1 || ctx.Currencies[0].Code != "USD" || !ctx.Currencies[0].Default || ctx.Currencies[0].Decimals != 2 {
		t.Fatalf("owner currencies = %+v, want implicit USD default", ctx.Currencies)
	}
	byCode := map[string]currencyTestJSON{}
	for _, c := range ctx.Available {
		byCode[c.Code] = c
	}
	if byCode["EUR"].Decimals != 2 || byCode["BHD"].Decimals != 3 || byCode["JPY"].Decimals != 0 {
		t.Fatalf("available precision facts wrong: EUR=%+v BHD=%+v JPY=%+v", byCode["EUR"], byCode["BHD"], byCode["JPY"])
	}
	if _, ok := byCode["NOTACURRENCY"]; ok {
		t.Fatal("available must not contain unsupported codes")
	}
	initialRevision := ctx.Revision
	usdOnly := `[{"code":"USD","decimals":2,"default":true}]`

	// Viewer read-only: POST denied.
	rec = f.request(http.MethodGet, f.path(), "", f.viewer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	if v := decodeCurrencyContext(t, rec); !v.CanRead || v.CanWrite {
		t.Fatalf("viewer facts = %+v, want read-only", v)
	}
	if rec := f.request(http.MethodPost, f.path(), `{"revision":0,"current":`+usdOnly+`,"defaultCode":"__new","newCode":"EUR"}`, f.viewer, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer POST = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	// Bad CSRF denied.
	if rec := f.request(http.MethodPost, f.path(), `{"revision":0,"current":`+usdOnly+`,"defaultCode":"USD"}`, f.secret, "bogus"); rec.Code != http.StatusForbidden {
		t.Fatalf("bad CSRF POST = %d, want 403", rec.Code)
	}

	// Owner adds EUR as new default.
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(initialRevision)+`,"current":`+usdOnly+`,"defaultCode":"__new","newCode":"EUR"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner add EUR = %d (%s)", rec.Code, rec.Body.String())
	}
	ctx = decodeCurrencyContext(t, rec)
	if len(ctx.Currencies) != 2 {
		t.Fatalf("after add = %+v, want USD+EUR", ctx.Currencies)
	}
	defaults := 0
	for _, c := range ctx.Currencies {
		if c.Default {
			defaults++
			if c.Code != "EUR" {
				t.Fatalf("default = %s, want EUR", c.Code)
			}
		}
	}
	if defaults != 1 {
		t.Fatalf("defaults = %d, want exactly 1", defaults)
	}
	currentBoth := `[{"code":"EUR","decimals":2,"default":true},{"code":"USD","decimals":2,"default":false}]`

	// Invalid new code: 422, unchanged.
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(ctx.Revision)+`,"current":`+currentBoth+`,"defaultCode":"EUR","newCode":"NOTACURRENCY"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || decodeCurrencyProblemCode(t, rec) != "currency-invalid" {
		t.Fatalf("invalid code POST = %d (%s)", rec.Code, rec.Body.String())
	}
	// Removing the default while keeping it default: 422, unchanged.
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(ctx.Revision)+`,"current":`+currentBoth+`,"defaultCode":"EUR","removeCodes":["EUR"]}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("remove-default POST = %d (%s)", rec.Code, rec.Body.String())
	}
	// Stale snapshot/revision: 409, newer default preserved.
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(initialRevision)+`,"current":`+usdOnly+`,"defaultCode":"USD"}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeCurrencyProblemCode(t, rec) != "currency-conflict" {
		t.Fatalf("stale POST = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path(), "", f.secret, "")
	if got := decodeCurrencyContext(t, rec); len(got.Currencies) != 2 {
		t.Fatalf("invalid/stale saves changed currencies: %+v", got.Currencies)
	}

	// Update-only writer: list concealed, revision/c available exposed, blind add works.
	rec = f.request(http.MethodGet, f.path(), "", f.writer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("writer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	w := decodeCurrencyContext(t, rec)
	if w.CanRead || !w.CanWrite || len(w.Currencies) != 0 {
		t.Fatalf("writer facts = %+v, want write-only concealed list", w)
	}
	if len(w.Available) == 0 {
		t.Fatal("writer must see available currency choices")
	}
	if rec := f.request(http.MethodPost, f.path(), `{"newCode":"GBP"}`, f.writer, f.writerCSRF); rec.Code != http.StatusConflict {
		t.Fatalf("writer missing-revision POST = %d, want 409", rec.Code)
	}
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(w.Revision)+`,"newCode":"GBP","defaultCode":"USD"}`, f.writer, f.writerCSRF)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("writer existing-default POST = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path(), `{"revision":`+fmt.Sprint(w.Revision)+`,"newCode":"GBP","defaultCode":"__new"}`, f.writer, f.writerCSRF)
	if rec.Code != http.StatusOK {
		t.Fatalf("writer add GBP = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := decodeCurrencyContext(t, rec); len(got.Currencies) != 0 {
		t.Fatalf("writer result must stay concealed: %+v", got.Currencies)
	}
	rec = f.request(http.MethodGet, f.path(), "", f.secret, "")
	got := decodeCurrencyContext(t, rec)
	foundGBPDefault := false
	for _, c := range got.Currencies {
		if c.Code == "GBP" && c.Default {
			foundGBPDefault = true
		}
	}
	if !foundGBPDefault || len(got.Currencies) != 3 {
		t.Fatalf("owner after writer add = %+v, want GBP default among 3", got.Currencies)
	}
	_ = codes
}
