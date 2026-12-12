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

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type txnListFixture struct {
	handler http.Handler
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
	return txnListFixture{handler: handler, service: service, txns: txnSvc, owner: owner,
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
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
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
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	if facetSumOf(c.Facets["direction"]) != 2 || facetSumOf(c.Facets["payment_method"]) != c.Total || facetCountOf(c.Facets["payment_method"], "transfer") != 1 {
		t.Fatalf("exclude-self facets = %+v total=%d", c.Facets, c.Total)
	}
	// pagination limit=1 page=2
	rec = f.request(http.MethodGet, f.path("?limit=1&page=2"), "", f.secret, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	if c.Total != 2 || len(c.Entries) != 1 || c.Page != 2 {
		t.Fatalf("page2 = %+v", c)
	}
	if len(c.Summary) != 2 {
		t.Fatalf("paged summary = %+v", c.Summary)
	}
	// sort amount asc
	rec = f.request(http.MethodGet, f.path("?sort=amount&order=asc"), "", f.secret, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	if len(c.Entries) != 2 || c.Entries[0].AmountMinor != 1250 {
		t.Fatalf("sort = %+v", c.Entries)
	}
	// detail
	rec = f.request(http.MethodGet, f.path("?details="+second.ID.String()), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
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
	var c txnCtxJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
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
	body := fmt.Sprintf(`{"description":"Refund","direction":"out","amount":"4.00","amountMode":"decimal","currency":"USD","paymentMethod":"cash","refundOfEntryId":%q}`, receipt.ID.String())
	rec := f.request(http.MethodPost, f.path(""), body, f.secret, f.csrf)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("refund create: %d %s", rec.Code, rec.Body.String())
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
