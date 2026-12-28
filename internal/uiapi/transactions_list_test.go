package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type txnListFixture struct {
	handler http.Handler
	db      *sql.DB
	service *identity.Service
	txns    *transactions.Service
	owner   identity.BootstrapResult
	secret  string
	csrf    string
	// outsider: member of another workspace only
	outsiderSecret string
	outsiderCSRF   string
}

func newTxnListFixture(t *testing.T) txnListFixture {
	t.Helper()
	service, db := testIdentity(t)
	return newTxnListFixtureOn(t, service, db)
}

func newTxnListFixtureOn(t *testing.T, service *identity.Service, db *sql.DB) txnListFixture {
	t.Helper()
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
	// second user via invitation flow reused from members fixture pattern:
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := service.CreateInvitation(ctx, inviter, "outsider@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, inv.Secret)
	if err != nil {
		t.Fatal(err)
	}
	outUser, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "outsider-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if members, err := service.ListMembers(ctx, inviter); err == nil {
		for _, m := range members {
			if m.UserID == outUser {
				if err := service.ChangeMemberRole(ctx, inviter, m.ID, identity.Member, identity.AuditContext{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	outSession, err := service.CreateSession(ctx, outUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	txnSvc := transactions.NewService(db, service)
	clientSvc := clients.NewService(db, config.SQLite, service, 10)
	handler := New(service, "service-secret", "https://app.example",
		WithTransactions(txnSvc, clientSvc))
	return txnListFixture{handler: handler, db: db, service: service, txns: txnSvc, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		outsiderSecret: outSession.Secret, outsiderCSRF: outSession.CSRFSecret}
}

func (f txnListFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, prefix+path, reader)
	req.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f txnListFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/transactions%s", f.owner.WorkspaceID, suffix)
}

type txnSetupSpy struct {
	*transactions.Service
	calls int
	last  transactions.ListSetupRequest
}

func (s *txnSetupSpy) ListSetup(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request transactions.ListSetupRequest) (transactions.ListSetup, error) {
	s.calls++
	s.last = request
	return s.Service.ListSetup(ctx, actor, workspace, request)
}

type txnCtxJSON struct {
	WorkspaceID int64  `json:"workspaceId"`
	Mode        string `json:"mode"`
	Total       int    `json:"total"`
	Summary     []struct {
		Currency    string `json:"currency"`
		Direction   string `json:"direction"`
		Count       int64  `json:"count"`
		AmountMinor int64  `json:"amountMinor"`
	} `json:"summary"`
	Facets    map[string][]facetCountJSON `json:"facets"`
	Page      int                         `json:"page"`
	Limit     int                         `json:"limit"`
	CanCreate bool                        `json:"canCreate"`
	Entries   []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Direction   string `json:"direction"`
		AmountMinor int64  `json:"amountMinor"`
		Amount      string `json:"amountFormatted"`
		Currency    string `json:"currency"`
		MethodName  string `json:"paymentMethodName"`
		Revision    int64  `json:"revision"`
		RefundCount int    `json:"refundCount"`
		CanVoid     bool   `json:"canVoid"`
		CanUpdate   bool   `json:"canUpdate"`
		CreatedBy   int64  `json:"createdBy"`
	} `json:"entries"`
	Detail *struct {
		ID   string `json:"id"`
		Note string `json:"note"`
	} `json:"detail"`
	Today           string `json:"today"`
	DefaultCurrency string `json:"defaultCurrency"`
	Methods         []struct {
		ID string `json:"id"`
	} `json:"methods"`
	Currencies []struct {
		Code    string `json:"code"`
		Default bool   `json:"default"`
	} `json:"currencies"`
}

func TestTransactionsListSetupBatchesAndEmptyContext(t *testing.T) {
	f := newTxnListFixture(t)
	spy := &txnSetupSpy{Service: f.txns}
	f.handler = New(f.service, "service-secret", "https://app.example", WithTransactions(spy, nil))
	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("empty list: %d %s", rec.Code, rec.Body.String())
	}
	var got txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != "full" || got.Total != 0 || len(got.Entries) != 0 || len(got.Summary) != 0 || got.Today == "" || got.DefaultCurrency != "USD" || len(got.Currencies) == 0 || len(got.Methods) == 0 {
		t.Fatalf("empty context = %+v", got)
	}
	if spy.calls != 1 || !spy.last.Currencies || !spy.last.Methods || !spy.last.FilterMethods || !spy.last.Categories || !spy.last.UpdatePlan || !spy.last.VoidPlan {
		t.Fatalf("setup calls = %d, request = %+v", spy.calls, spy.last)
	}
}

func TestTransactionsContextExactLargeAmounts(t *testing.T) {
	f := newTxnListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Large receipt", Direction: "in", AmountMinor: 9007199254740993, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	response := f.request("GET", f.path("?details="+entry.ID.String()), "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context: %d %s", response.Code, response.Body.String())
	}
	var data struct {
		Entries []struct {
			AmountMinorExact string `json:"amountMinorExact"`
			AmountFormatted  string `json:"amountFormatted"`
		} `json:"entries"`
		Detail *struct {
			AmountMinorExact string `json:"amountMinorExact"`
			AmountFormatted  string `json:"amountFormatted"`
		} `json:"detail"`
		Summary []struct {
			AmountFormatted string `json:"amountFormatted"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	want := transactions.FormatAmount(9007199254740993, "USD", "en")
	if len(data.Entries) != 1 || data.Entries[0].AmountMinorExact != "9007199254740993" || data.Entries[0].AmountFormatted != want || data.Detail == nil || data.Detail.AmountMinorExact != "9007199254740993" || data.Detail.AmountFormatted != want || len(data.Summary) != 1 || data.Summary[0].AmountFormatted != want {
		t.Fatalf("large amount context: %+v", data)
	}
}

func TestTransactionsListScopedControls(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	svc := transactions.NewService(f.db, f.service)
	owner, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	own, err := svc.Create(ctx, owner, f.owner.WorkspaceID, transactions.Input{Description: "Own", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Create(ctx, owner, f.owner.WorkspaceID, transactions.Input{Description: "Other", Direction: "out", AmountMinor: 200, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	var userID, memberID int64
	if err := f.db.QueryRow(`SELECT u.id, m.id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.workspace_id = ?`, "viewer@example.com", f.owner.WorkspaceID).Scan(&userID, &memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, userID, own.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'txn-controls', 1, 'Transaction controls', '[]', '[{"Permission":"transactions:read"},{"Permission":"transactions:update","Conditions":["created_by_current_member"]},{"Permission":"transactions:void","Conditions":["created_by_current_member"]}]')`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'txn-controls')`, f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.service, "service-secret", "https://app.example", WithTransactions(svc, nil))
	rec := f.request(fmt.Sprintf("/workspaces/%d/transactions", f.owner.WorkspaceID), f.viewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var got txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 {
		t.Fatalf("entries: %s", rec.Body.String())
	}
	for _, entry := range got.Entries {
		want := entry.Description == "Own"
		if entry.CanUpdate != want || entry.CanVoid != want || entry.CreatedBy != 0 {
			t.Fatalf("controls for %s: update=%v void=%v createdBy=%d, want %v and redacted creator", entry.Description, entry.CanUpdate, entry.CanVoid, entry.CreatedBy, want)
		}
	}
	viewer, err := f.service.AuthenticateSessionForWorkspace(ctx, f.viewer, f.owner.WorkspaceID, "transactions:read")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, viewer, f.owner.WorkspaceID, other.ID, transactions.UpdateInput{ExpectedRevision: other.Revision, Field: "description", Value: "Denied", Kind: "non_refund"}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("other update: %v", err)
	}
	if _, err := svc.Void(ctx, viewer, f.owner.WorkspaceID, other.ID, "Denied", "non_refund"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("other void: %v", err)
	}
	var description string
	var voided bool
	if err := f.db.QueryRow(`SELECT description, voided_at IS NOT NULL FROM transactions_entries WHERE id = ?`, other.ID).Scan(&description, &voided); err != nil || description != "Other" || voided {
		t.Fatalf("other entry changed: description=%q voided=%v error=%v", description, voided, err)
	}
}

func TestTransactionsCreateOnlyRequiresMFA(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	service, err := identity.NewServiceWithMFA(f.db, config.SQLite, identity.MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"},
		DisplayName: "Dynamis Code", RequireForAdmins: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var workspaceID, memberID int64
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Create only', 'en', '2026-01-01') RETURNING id`).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, '2026-01-01') RETURNING id`, workspaceID, f.owner.UserID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'create-only', 1, 'Create only', '[]', '[{"Permission":"transactions:create"}]')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'create-only')`, workspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	spy := &txnSetupSpy{Service: transactions.NewService(f.db, service)}
	f.handler = New(service, "service-secret", "https://app.example", WithTransactions(spy, nil))
	path := fmt.Sprintf("/workspaces/%d/transactions", workspaceID)
	assertMode := func(secret string) {
		t.Helper()
		rec := f.request(path, secret)
		var got txnCtxJSON
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Mode != "create-only" || !got.CanCreate {
			t.Fatalf("create-only response: %d %s", rec.Code, rec.Body.String())
		}
	}
	assertMode(f.secret)
	if spy.calls != 1 || spy.last.FilterMethods || spy.last.Methods || spy.last.Currencies || spy.last.Categories || spy.last.UpdatePlan || spy.last.VoidPlan {
		t.Fatalf("create-only setup calls = %d, request = %+v", spy.calls, spy.last)
	}
	session, err := service.AuthenticateSession(ctx, f.secret)
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := service.BeginTOTPEnrollment(ctx, f.owner.UserID, session.ID, "owner-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, totpCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	rec := f.request(path, f.secret)
	if rec.Code != http.StatusForbidden || decodeJSON(t, rec)["code"] != "mfa-required" {
		t.Fatalf("password-only response: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(path, f.outsider)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outsider response: %d %s", rec.Code, rec.Body.String())
	}
	mfaSession, err := service.CreateMFASession(ctx, f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assertMode(mfaSession.Secret)
}

func TestTransactionMutationsRequireMFA(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	service, err := identity.NewServiceWithMFA(f.db, config.SQLite, identity.MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"},
		DisplayName: "Dynamis Code", RequireForAdmins: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "transactions:create")
	if err != nil {
		t.Fatal(err)
	}
	svc := transactions.NewService(f.db, service)
	entry, err := svc.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Original", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO mfa_totp (user_id, encrypted_secret, created_at, updated_at) VALUES (?, 'test', '2026-01-01', '2026-01-01')`, f.owner.UserID); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithTransactions(svc, nil))
	requests := txnListFixture{handler: handler, owner: f.owner}
	entryPath := requests.path("/" + entry.ID.String())
	actions := []struct {
		path, body string
		success    int
	}{
		{requests.path(""), `{"description":"Created","direction":"out","amount":"1","currency":"USD","paymentMethod":"cash"}`, http.StatusCreated},
		{entryPath + "/update-field", `{"version":1,"field":"note","value":"updated","kind":"non_refund"}`, http.StatusOK},
		{entryPath + "/void", `{"reason":"mistake","kind":"non_refund","confirm":true}`, http.StatusOK},
	}
	for _, action := range actions {
		rec := requests.request(http.MethodPost, action.path, action.body, session.Secret, session.CSRFSecret)
		if rec.Code != http.StatusForbidden || decodeJSON(t, rec)["code"] != "mfa-required" {
			t.Fatalf("pre-MFA %s: %d %s", action.path, rec.Code, rec.Body.String())
		}
	}
	var count int
	var note string
	var voided bool
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ?`, f.owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("pre-MFA count: %d %v", count, err)
	}
	if err := f.db.QueryRow(`SELECT note, voided_at IS NOT NULL FROM transactions_entries WHERE id = ?`, entry.ID).Scan(&note, &voided); err != nil || note != "" || voided {
		t.Fatalf("pre-MFA entry: note=%q voided=%v error=%v", note, voided, err)
	}
	mfaSession, err := service.CreateMFASession(ctx, f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range actions {
		rec := requests.request(http.MethodPost, action.path, action.body, mfaSession.Secret, mfaSession.CSRFSecret)
		if rec.Code != action.success {
			t.Fatalf("MFA %s: %d %s", action.path, rec.Code, rec.Body.String())
		}
	}
}

func TestTransactionsListScopedFacets(t *testing.T) {
	testTransactionsListScopedFacets(t, newClientsListFixture(t), config.SQLite)
}

func testTransactionsListScopedFacets(t *testing.T, f clientsListFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	svc := transactions.NewService(f.db, f.service)
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := svc.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Visible transaction", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Hidden transaction", Direction: "out", AmountMinor: 900, Currency: "USD", PaymentMethod: "transfer"}); err != nil {
		t.Fatal(err)
	}
	var userID, memberID int64
	if err := f.db.QueryRow(database.Rebind(driver, `SELECT u.id, m.id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.workspace_id = ?`), "viewer@example.com", f.owner.WorkspaceID).Scan(&userID, &memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `UPDATE transactions_entries SET created_by = ? WHERE id = ?`), userID, visible.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'txn-scope', 1, 'Transaction scope', '[]', '[{"Permission":"currencies:read"},{"Permission":"transactions:read","Conditions":["created_by_current_member"]}]')`), f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'txn-scope')`), f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.service, "service-secret", "https://app.example", WithTransactions(svc, nil))
	rec := f.request(fmt.Sprintf("/workspaces/%d/transactions?direction=out", f.owner.WorkspaceID), f.viewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped list: %d %s", rec.Code, rec.Body.String())
	}
	var got txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 0 || len(got.Entries) != 0 || len(got.Summary) != 0 || facetCountOf(got.Facets["direction"], "in") != 1 || facetCountOf(got.Facets["direction"], "out") != 0 || strings.Contains(rec.Body.String(), "Hidden transaction") {
		t.Fatalf("scoped filtered list = %s", rec.Body.String())
	}
	rec = f.request(fmt.Sprintf("/workspaces/%d/transactions", f.owner.WorkspaceID), f.viewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped list: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || len(got.Entries) != 1 || got.Entries[0].Description != "Visible transaction" || len(got.Summary) != 1 || got.Summary[0].AmountMinor != 100 || got.CanCreate {
		t.Fatalf("scoped list = %s", rec.Body.String())
	}
}

func TestTransactionsRelatedFieldsMaskedOrMissing(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	svc := transactions.NewService(f.db, f.service)
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	client, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Private client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	category, err := svc.ChangeCategory(ctx, actor, f.owner.WorkspaceID, 0, "Private category", false)
	if err != nil {
		t.Fatal(err)
	}
	input := transactions.Input{Description: "Linked", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", ClientID: &client.ID, CategoryID: &category.ID}
	linked, err := svc.Create(ctx, actor, f.owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Description, input.ClientID, input.CategoryID = "Missing", nil, nil
	missing, err := svc.Create(ctx, actor, f.owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	var memberID int64
	if err := f.db.QueryRow(`SELECT m.id FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = ? AND m.workspace_id = ?`, "viewer@example.com", f.owner.WorkspaceID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'transaction-reader', 1, 'Transaction reader', '[]', '[{"Permission":"transactions:read"}]')`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'transaction-reader')`, f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.service, "service-secret", "https://app.example", WithTransactions(svc, f.clients))
	type relatedFields struct {
		ClientID     string `json:"clientId"`
		ClientName   string `json:"clientName"`
		CategoryID   string `json:"categoryId"`
		CategoryName string `json:"categoryName"`
	}
	type entry struct {
		Description string `json:"description"`
		relatedFields
	}
	for _, tc := range []struct {
		name   string
		secret string
		linked relatedFields
	}{
		{"owner", f.secret, relatedFields{client.ID.String(), "Private client", category.ID.String(), "Private category"}},
		{"reader without related permissions", f.viewer, relatedFields{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, selected := range []struct {
				id   transactions.EntryID
				want relatedFields
			}{{linked.ID, tc.linked}, {missing.ID, relatedFields{}}} {
				path := fmt.Sprintf("/workspaces/%d/transactions?details=%s", f.owner.WorkspaceID, selected.id.String())
				rec := f.request(path, tc.secret)
				if rec.Code != http.StatusOK {
					t.Fatalf("transactions: %d %s", rec.Code, rec.Body.String())
				}
				var result struct {
					Entries []entry `json:"entries"`
					Detail  *entry  `json:"detail"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Detail == nil || result.Detail.relatedFields != selected.want {
					t.Fatalf("detail = %+v, want related fields %+v", result.Detail, selected.want)
				}
				if len(result.Entries) != 2 {
					t.Fatalf("entries = %+v", result.Entries)
				}
				for _, row := range result.Entries {
					want := relatedFields{}
					if row.Description == "Linked" {
						want = tc.linked
					} else if row.Description != "Missing" {
						t.Fatalf("unexpected transaction: %+v", row)
					}
					if row.relatedFields != want {
						t.Fatalf("%s related fields = %+v, want %+v", row.Description, row.relatedFields, want)
					}
				}
			}
		})
	}
}

func TestTransactionsListSearchFilterPageAndDetail(t *testing.T) {
	f := newTxnListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Coffee beans", Direction: "out", AmountMinor: 1250, Currency: "USD", PaymentMethod: "cash", Note: "roaster"}); err != nil {
		t.Fatal(err)
	}
	second, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Invoice payment", Direction: "in", AmountMinor: 5000, Currency: "USD", PaymentMethod: "transfer"})
	if err != nil {
		t.Fatal(err)
	}
	// unfiltered
	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var c txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c.Mode != "full" || c.Total != 2 || len(c.Entries) != 2 || !c.CanCreate {
		t.Fatalf("context = %+v", c)
	}
	if len(c.Summary) != 2 || c.Summary[0].Currency != "USD" || c.Summary[0].Direction != "in" || c.Summary[0].Count != 1 || c.Summary[0].AmountMinor != 5000 || c.Summary[1].Direction != "out" || c.Summary[1].Count != 1 || c.Summary[1].AmountMinor != 1250 {
		t.Fatalf("summary = %+v", c.Summary)
	}
	if facetCountOf(c.Facets["direction"], "in") != 1 || facetCountOf(c.Facets["direction"], "out") != 1 || facetSumOf(c.Facets["direction"]) != 2 {
		t.Fatalf("direction facets = %+v", c.Facets["direction"])
	}
	if facetCountOf(c.Facets["payment_method"], "cash") != 1 || facetCountOf(c.Facets["payment_method"], "transfer") != 1 {
		t.Fatalf("payment facets = %+v", c.Facets["payment_method"])
	}
	if facetCountOf(c.Facets["category_id"], "") != 2 || facetCountOf(c.Facets["client_id"], "") != 2 {
		t.Fatalf("category/client facets = %+v", c.Facets)
	}
	if _, ok := c.Facets["currency"]; ok {
		t.Fatalf("unexpected currency facet = %+v", c.Facets)
	}
	foundMoney := false
	for _, e := range c.Entries {
		if e.AmountMinor == 1250 && e.Amount == "USD 12.50" {
			foundMoney = true
		}
		if !e.CanVoid || !e.CanUpdate {
			t.Fatalf("owner row caps = %+v", e)
		}
	}
	if !foundMoney {
		t.Fatalf("money formatting entries=%+v", c.Entries)
	}
	if c.Today == "" || c.DefaultCurrency != "USD" || len(c.Methods) == 0 || len(c.Currencies) == 0 {
		t.Fatalf("support facts today=%q curr=%+v methods=%d", c.Today, c.Currencies, len(c.Methods))
	}
	// search + direction filter
	rec = f.request(http.MethodGet, f.path("?q=coffee&direction=out"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d %s", rec.Code, rec.Body.String())
	}
	c = txnCtxJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("search body: %v %s", err, rec.Body.String())
	}
	if c.Total != 1 {
		t.Fatalf("search total=%d", c.Total)
	}
	if len(c.Summary) != 1 || c.Summary[0].Direction != "out" || c.Summary[0].AmountMinor != 1250 {
		t.Fatalf("filtered summary = %+v", c.Summary)
	}
	// Exclude-self: direction facets ignore the direction filter (search out
	// only matches the out entry, so in drops to zero and is omitted).
	if facetCountOf(c.Facets["direction"], "out") != 1 || facetCountOf(c.Facets["direction"], "in") != 0 || facetSumOf(c.Facets["direction"]) != 1 {
		t.Fatalf("filtered direction facets = %+v", c.Facets["direction"])
	}
	// Pure direction filter: direction facets sum to the unfiltered total,
	// payment facets keep the filter.
	rec = f.request(http.MethodGet, f.path("?direction=in"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("direction filter: %d %s", rec.Code, rec.Body.String())
	}
	c = txnCtxJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("direction filter body: %v %s", err, rec.Body.String())
	}
	if facetSumOf(c.Facets["direction"]) != 2 || facetSumOf(c.Facets["payment_method"]) != c.Total || facetCountOf(c.Facets["payment_method"], "transfer") != 1 {
		t.Fatalf("exclude-self facets = %+v total=%d", c.Facets, c.Total)
	}
	// pagination limit=1 page=2
	rec = f.request(http.MethodGet, f.path("?limit=1&page=2"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("page2: %d %s", rec.Code, rec.Body.String())
	}
	c = txnCtxJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("page2 body: %v %s", err, rec.Body.String())
	}
	if c.Total != 2 || len(c.Entries) != 1 || c.Page != 2 {
		t.Fatalf("page2 = %+v", c)
	}
	if len(c.Summary) != 2 {
		t.Fatalf("paged summary = %+v", c.Summary)
	}
	// sort amount asc
	rec = f.request(http.MethodGet, f.path("?sort=amount&order=asc"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("sort: %d %s", rec.Code, rec.Body.String())
	}
	c = txnCtxJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("sort body: %v %s", err, rec.Body.String())
	}
	if len(c.Entries) != 2 || c.Entries[0].AmountMinor != 1250 {
		t.Fatalf("sort = %+v", c.Entries)
	}
	// detail
	rec = f.request(http.MethodGet, f.path("?details="+second.ID.String()), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	c = txnCtxJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("detail body: %v %s", err, rec.Body.String())
	}
	if c.Detail == nil || c.Detail.ID != second.ID.String() {
		t.Fatalf("detail = %+v", c.Detail)
	}
	// invalid query
	for _, q := range []string{"?direction=sideways", "?sort=bogus", "?order=up", "?limit=101", "?page=0", "?from=2026-13-01", "?from=2026-02-02&to=2026-01-01", "?bogus=1", "?category_id=nope"} {
		if rec := f.request(http.MethodGet, f.path(q), "", f.secret, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
	}
	// denied outsider + signed out + no service cred
	if rec := f.request(http.MethodGet, f.path(""), "", f.outsiderSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider: %d %s", rec.Code, rec.Body.String())
	} else if strings.Contains(rec.Body.String(), `"summary"`) {
		t.Fatalf("outsider summary leak: %s", rec.Body.String())
	} else if strings.Contains(rec.Body.String(), `"facets"`) {
		t.Fatalf("outsider facets leak: %s", rec.Body.String())
	}
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out: %d", rec.Code)
	}
}

func TestTransactionsCreateVoidUpdateField(t *testing.T) {
	f := newTxnListFixture(t)
	body := `{"description":"Tea","direction":"out","amount":"3.25","amountMode":"decimal","amountLocale":"en-US","currency":"USD","paymentMethod":"cash","occurredOn":"2026-01-15","note":""}`
	rec := f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		OK    bool `json:"ok"`
		Entry *struct {
			ID          string `json:"id"`
			AmountMinor int64  `json:"amountMinor"`
			Amount      string `json:"amountFormatted"`
			Revision    int64  `json:"revision"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Entry == nil {
		t.Fatalf("create body: %v %s", err, rec.Body.String())
	}
	if created.Entry.AmountMinor != 325 || created.Entry.Amount != "USD 3.25" {
		t.Fatalf("created = %+v", created.Entry)
	}
	entryPath := fmt.Sprintf("/workspaces/%d/transactions/%s", f.owner.WorkspaceID, created.Entry.ID)
	// CSRF required
	rec = f.request(http.MethodPost, entryPath+"/update-field", `{"version":1,"field":"note","value":"x","kind":"non_refund"}`, f.secret, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("csrf: %d %s", rec.Code, rec.Body.String())
	}
	// update-field note
	rec = f.request(http.MethodPost, entryPath+"/update-field", `{"version":1,"field":"note","value":"restock","kind":"non_refund"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	// stale revision -> 409
	rec = f.request(http.MethodPost, entryPath+"/update-field", `{"version":1,"field":"note","value":"again","kind":"non_refund"}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale update: %d %s", rec.Code, rec.Body.String())
	}
	// void requires confirm
	rec = f.request(http.MethodPost, entryPath+"/void", `{"reason":"mistake","kind":"non_refund","confirm":false}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("void no-confirm: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, entryPath+"/void", `{"reason":"mistake","kind":"non_refund","confirm":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("void: %d %s", rec.Code, rec.Body.String())
	}
	// persisted as voided in list
	rec = f.request(http.MethodGet, f.path("?q=Tea"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("after void list: %d %s", rec.Code, rec.Body.String())
	}
	var c txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("after void body: %v %s", err, rec.Body.String())
	}
	if c.Total != 1 {
		t.Fatalf("after void total=%d body=%s", c.Total, rec.Body.String())
	}
	// invalid amount -> 422
	rec = f.request(http.MethodPost, f.path(""), `{"description":"Bad","direction":"in","amount":"1.234","amountMode":"decimal","currency":"USD","paymentMethod":"cash"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad amount: %d %s", rec.Code, rec.Body.String())
	}
	// outsider create denied
	rec = f.request(http.MethodPost, f.path(""), body, f.outsiderSecret, f.outsiderCSRF)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outsider create: %d %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionReceiptValidation(t *testing.T) {
	const key = `"requestId":"740a726b-77a4-43ed-a7f1-fd6c94dd0e9a"`
	for _, invalid := range []string{
		`{` + key + `,"RequestId":"740a726b-77a4-43ed-a7f1-fd6c94dd0e9b"}`,
		`{` + key + `,"CheckOnly":false}`, `{"Amount":"1"}`,
		`{"checkOnly":true}`, `{` + key + `,"checkOnly":false}`, `{` + key + `,"checkOnly":true,"note":""}`, `{"requestId":""}`, `{"requestId":"bad"}`,
		`{"cancelIfUncommitted":true}`, `{` + key + `,"cancelIfUncommitted":false}`, `{` + key + `,"cancelIfUncommitted":null}`,
		`{` + key + `,"cancelIfUncommitted":true,"checkOnly":true}`, `{` + key + `,"cancelIfUncommitted":true,"amount":"1"}`,
		`{` + key + `,"cancelIfUncommitted":false,"cancelIfUncommitted":true}`, `{` + key + `,"cancelIfUncommitted":true} {}`,
	} {
		if _, err := decodeCreateBody(strings.NewReader(invalid)); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}

func TestTransactionReceiptCancellation(t *testing.T) {
	f := newTxnListFixture(t)
	const key = `"requestId":"740a726b-77a4-43ed-a7f1-fd6c94dd0e9a"`
	for _, operation := range []string{"cancelIfUncommitted", "cancelIfUncommitted", "checkOnly"} {
		rec := f.request(http.MethodPost, f.path(""), `{`+key+`,"`+operation+`":true}`, f.secret, f.csrf)
		if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"canceled":true`) || !strings.Contains(rec.Body.String(), `"committed":false`) {
			t.Fatalf("%s: %d %s", operation, rec.Code, rec.Body.String())
		}
	}
	rec := f.request(http.MethodPost, f.path(""), `{`+key+`,"description":"Sale","direction":"in","amount":"1","amountMode":"minor","currency":"USD","paymentMethod":"cash"}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("late create: %d %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionsRefundAndReplaceViaCreate(t *testing.T) {
	f := newTxnListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Sale", Direction: "in", AmountMinor: 1000, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"requestId":"ad77da38-9dbd-48e4-9f6d-5c988b9dc32d","description":"Refund","direction":"out","amount":"6.00","amountMode":"decimal","currency":"USD","paymentMethod":"cash","refundOfEntryId":%q}`, receipt.ID.String())
	rec := f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("refund create: %d %s", rec.Code, rec.Body.String())
	}
	check := f.request(http.MethodPost, f.path(""), `{"requestId":"ad77da38-9dbd-48e4-9f6d-5c988b9dc32d","checkOnly":true}`, f.secret, f.csrf)
	if check.Code != http.StatusCreated || !strings.Contains(check.Body.String(), `"committed":true`) {
		t.Fatalf("refund check: %d %s", check.Code, check.Body.String())
	}
	replay := f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	if replay.Code != http.StatusCreated || replay.Body.String() != rec.Body.String() {
		t.Fatalf("refund replay: %d %s", replay.Code, replay.Body.String())
	}
	conflict := f.request(http.MethodPost, f.path(""), strings.Replace(body, "6.00", "1.00", 1), f.secret, f.csrf)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("refund conflict: %d %s", conflict.Code, conflict.Body.String())
	}
	// refund exceeding remaining -> 422 refund-limit
	body = fmt.Sprintf(`{"description":"Too much","direction":"out","amount":"99.00","amountMode":"decimal","currency":"USD","paymentMethod":"cash","refundOfEntryId":%q}`, receipt.ID.String())
	rec = f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("refund limit: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "refund-limit") {
		t.Fatalf("refund limit body=%s", rec.Body.String())
	}
}

func TestTransactionsListEnrichesNamesSourcesRefundsAndClients(t *testing.T) {
	count := &atomic.Int64{}
	service, db := countingIdentity(t, count)
	f := newTxnListFixtureOn(t, service, db)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insertUser := func(email, displayName string) identity.UserID {
		t.Helper()
		var id int64
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, password_hash, created_at, display_name) VALUES (?, ?, ?, ?) RETURNING id`, email, "unused-hash", now, displayName).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return identity.UserID(id)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET display_name = 'Owner Display' WHERE id = ?`, f.owner.UserID); err != nil {
		t.Fatal(err)
	}
	formerA := insertUser("former-a@example.com", "Former Alpha")
	formerB := insertUser("former-b@example.com", "Former Beta")
	nameless := insertUser("nameless@example.com", "")
	clientSvc := clients.NewService(db, config.SQLite, f.service, 10)
	acme, err := clientSvc.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Acme Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	create := func(input transactions.Input) transactions.Entry {
		t.Helper()
		entry, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, input)
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	receipt := create(transactions.Input{Description: "Receipt", Direction: "in", AmountMinor: 1000, Currency: "USD", PaymentMethod: "cash", ClientID: &acme.ID})
	refundA := create(transactions.Input{Description: "Refund A", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", RefundOfEntryID: receipt.ID})
	refundB := create(transactions.Input{Description: "Refund B", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", RefundOfEntryID: receipt.ID})
	voidable := create(transactions.Input{Description: "Voided source", Direction: "out", AmountMinor: 50, Currency: "USD", PaymentMethod: "cash", ClientID: &acme.ID})
	if _, err := f.txns.Void(ctx, actor, f.owner.WorkspaceID, voidable.ID, "duplicate", "non_refund"); err != nil {
		t.Fatal(err)
	}
	replacement := create(transactions.Input{Description: "Replacement", Direction: "out", AmountMinor: 50, Currency: "USD", PaymentMethod: "cash", ClientID: &acme.ID, ReplacesEntryID: voidable.ID})
	create(transactions.Input{Description: "Owner entry", Direction: "out", AmountMinor: 200, Currency: "USD", PaymentMethod: "cash"})
	otherWorkspace, err := f.service.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.service.Authorize(ctx, f.owner.UserID, otherWorkspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherEntry, err := f.txns.Create(ctx, otherActor, otherWorkspace, transactions.Input{Description: "Foreign source", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	foreignLinked := create(transactions.Input{Description: "Missing source", Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash"})
	for _, update := range []struct {
		query string
		args  []any
	}{
		{`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, []any{formerA, receipt.ID}},
		{`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, []any{formerB, refundA.ID}},
		{`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, []any{nameless, refundB.ID}},
		{`UPDATE transactions_entries SET created_by = ?, voided_by = ? WHERE id = ?`, []any{nameless, formerB, voidable.ID}},
		{`UPDATE transactions_entries SET created_by = ? WHERE id = ?`, []any{formerA, replacement.ID}},
		{`UPDATE transactions_entries SET replaces_entry_id = ? WHERE id = ?`, []any{otherEntry.ID, foreignLinked.ID}},
	} {
		if _, err := db.ExecContext(ctx, update.query, update.args...); err != nil {
			t.Fatal(err)
		}
	}

	rec := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Entries      []transactionEntryJSON `json:"entries"`
		Detail       *transactionEntryJSON  `json:"detail"`
		DetailSource *transactionEntryJSON  `json:"detailSource"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	byDescription := map[string]transactionEntryJSON{}
	for _, entry := range got.Entries {
		byDescription[entry.Description] = entry
	}
	if len(byDescription) != 7 {
		t.Fatalf("entries = %d, want 7: %s", len(byDescription), rec.Body.String())
	}
	if e := byDescription["Owner entry"]; e.AuthorName != "owner@example.com" || e.VoiderName != "" {
		t.Fatalf("member name = %+v, want member email parity", e)
	}
	if e := byDescription["Receipt"]; e.AuthorName != "Former Alpha" || e.ClientName != "Acme Client" || e.RefundCount != 2 {
		t.Fatalf("receipt = %+v", e)
	}
	if e := byDescription["Refund A"]; e.AuthorName != "Former Beta" || e.RefundOfEntryID != receipt.ID.String() {
		t.Fatalf("refund A = %+v", e)
	}
	if e := byDescription["Refund B"]; e.AuthorName != "" || e.RefundOfEntryID != receipt.ID.String() {
		t.Fatalf("refund B = %+v", e)
	}
	if e := byDescription["Voided source"]; e.AuthorName != "" || e.VoiderName != "Former Beta" || e.ClientName != "Acme Client" {
		t.Fatalf("voided source = %+v", e)
	}
	if e := byDescription["Replacement"]; e.AuthorName != "Former Alpha" || e.ReplacesEntryID != voidable.ID.String() || e.ClientName != "Acme Client" {
		t.Fatalf("replacement = %+v", e)
	}
	if e := byDescription["Missing source"]; e.ReplacesEntryID != "" {
		t.Fatalf("forbidden linked source should be hidden: %+v", e)
	}

	detailPath := func(id transactions.EntryID) string {
		return f.path("?details=" + id.String())
	}
	for _, tc := range []struct {
		name     string
		id       transactions.EntryID
		sourceID transactions.EntryID
		want     transactionEntryJSON
	}{
		{
			name: "replacement source", id: replacement.ID, sourceID: voidable.ID,
			want: transactionEntryJSON{AuthorName: "", VoiderName: "Former Beta", ClientName: "Acme Client"},
		},
		{
			name: "refund source", id: refundA.ID, sourceID: receipt.ID,
			want: transactionEntryJSON{AuthorName: "Former Alpha", ClientName: "Acme Client", RefundCount: 2},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.request(http.MethodGet, detailPath(tc.id), "", f.secret, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
			}
			var detail struct {
				Detail       *transactionEntryJSON `json:"detail"`
				DetailSource *transactionEntryJSON `json:"detailSource"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
				t.Fatal(err)
			}
			if detail.Detail == nil || detail.Detail.ID != tc.id.String() || detail.DetailSource == nil || detail.DetailSource.ID != tc.sourceID.String() {
				t.Fatalf("detail/source = %+v / %+v", detail.Detail, detail.DetailSource)
			}
			if detail.DetailSource.AuthorName != tc.want.AuthorName || detail.DetailSource.VoiderName != tc.want.VoiderName || detail.DetailSource.ClientName != tc.want.ClientName || detail.DetailSource.RefundCount != tc.want.RefundCount {
				t.Fatalf("source = %+v, want fields %+v", detail.DetailSource, tc.want)
			}
		})
	}
	rec = f.request(http.MethodGet, detailPath(foreignLinked.ID), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("missing source detail: %d %s", rec.Code, rec.Body.String())
	}
	got = struct {
		Entries      []transactionEntryJSON `json:"entries"`
		Detail       *transactionEntryJSON  `json:"detail"`
		DetailSource *transactionEntryJSON  `json:"detailSource"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Detail == nil || got.Detail.ID != foreignLinked.ID.String() || got.Detail.ReplacesEntryID != "" || got.DetailSource != nil {
		t.Fatalf("missing source detail/source = %+v / %+v", got.Detail, got.DetailSource)
	}
}

func TestTransactionsListNameLookupQueryCountBounded(t *testing.T) {
	count := &atomic.Int64{}
	service, db := countingIdentity(t, count)
	f := newTxnListFixtureOn(t, service, db)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, config.SQLite, service, 100)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	creators := make([]identity.UserID, 6)
	for i := range creators {
		var id int64
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, password_hash, created_at, display_name) VALUES (?, ?, ?, ?) RETURNING id`, fmt.Sprintf("former-%d@example.com", i), "unused-hash", now, fmt.Sprintf("Former %d", i)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		creators[i] = identity.UserID(id)
	}
	createBundle := func(i int) {
		t.Helper()
		client, err := clientSvc.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: fmt.Sprintf("Client %d", i)}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		source, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: fmt.Sprintf("Source %d", i), Direction: "in", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash", ClientID: &client.ID})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.txns.Void(ctx, actor, f.owner.WorkspaceID, source.ID, "duplicate", "non_refund"); err != nil {
			t.Fatal(err)
		}
		replacement, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: fmt.Sprintf("Entry %d", i), Direction: "out", AmountMinor: 10, Currency: "USD", PaymentMethod: "cash", ClientID: &client.ID, ReplacesEntryID: source.ID})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []transactions.EntryID{source.ID, replacement.ID} {
			if _, err := db.ExecContext(ctx, `UPDATE transactions_entries SET created_by = ? WHERE id = ?`, creators[i], id); err != nil {
				t.Fatal(err)
			}
		}
	}
	list := func() (int64, map[string]transactionEntryJSON) {
		t.Helper()
		count.Store(0)
		rec := f.request(http.MethodGet, f.path("?direction=out&limit=100"), "", f.secret, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
		queries := count.Load()
		var got struct {
			Entries []transactionEntryJSON `json:"entries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		byDescription := map[string]transactionEntryJSON{}
		for _, entry := range got.Entries {
			byDescription[entry.Description] = entry
		}
		return queries, byDescription
	}
	createBundle(0)
	oneQueries, oneEntries := list()
	if entry := oneEntries["Entry 0"]; entry.AuthorName != "Former 0" || entry.ClientName != "Client 0" {
		t.Fatalf("one bundle entry = %+v", entry)
	}
	for i := 1; i < len(creators); i++ {
		createBundle(i)
	}
	sixQueries, sixEntries := list()
	for i := range creators {
		entry := sixEntries[fmt.Sprintf("Entry %d", i)]
		if entry.AuthorName != fmt.Sprintf("Former %d", i) || entry.ClientName != fmt.Sprintf("Client %d", i) {
			t.Fatalf("bundle %d entry = %+v", i, entry)
		}
	}
	if oneQueries != sixQueries {
		t.Fatalf("queries depend on entry count: 1 bundle=%d, 6 bundles=%d", oneQueries, sixQueries)
	}
	if sixQueries > 150 {
		t.Fatalf("query count = %d, want bounded <= 150", sixQueries)
	}
	t.Logf("enrichment queries = %d for 1 and 6 bundles with creators, clients and linked sources", sixQueries)
}
