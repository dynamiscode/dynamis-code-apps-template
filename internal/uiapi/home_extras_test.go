package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	catalogscheduling "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type homeExtrasEnv struct {
	db          *sql.DB
	auth        *identity.Service
	owner       identity.BootstrapResult
	ownerActor  identity.Principal
	secret      string
	eng         *engagement.Service
	clients     *clients.Service
	txns        *transactions.Service
	files       *appfiles.Service
	resources   *scheduling.Service
	bookings    *catalogscheduling.Service
	catalog     *catalog.Service
	handler     http.Handler
	workspaceID identity.WorkspaceID
}

type homeExtrasBody struct {
	ClientCount     *int `json:"clientCount"`
	EngagementCount *int `json:"engagementCount"`
	FileCount       *int `json:"fileCount"`
	MoneyMonth      *struct {
		NetMinor int64  `json:"netMinor"`
		Currency string `json:"currency"`
		Decimals *int   `json:"decimals"`
	} `json:"moneyMonth"`
	NextBooking *struct {
		ID              string `json:"id"`
		Title           string `json:"title"`
		StartInput      string `json:"startInput"`
		EndLabel        string `json:"endLabel"`
		ResourceName    string `json:"resourceName"`
		EngagementLabel string `json:"engagementLabel"`
	} `json:"nextBooking"`
}

func newHomeExtrasEnv(t *testing.T) *homeExtrasEnv {
	t.Helper()
	auth, db := testIdentity(t)
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	store, err := appfiles.NewStore(ctx, config.Storage{Driver: config.StorageLocal, LocalPath: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	eng := engagement.NewService(db, config.SQLite, auth)
	clientSvc := clients.NewService(db, config.SQLite, auth, 50)
	txnSvc := transactions.NewService(db, auth)
	fileSvc := appfiles.NewService(db, config.SQLite, auth, store, 1<<20, 16<<20, 0, "home-extras-")
	resources := scheduling.NewService(db, auth)
	bookings := catalogscheduling.NewService(db, auth)
	catalogSvc := catalog.NewService(db, auth, nil)
	handler := NewWithEngagement(auth, eng, "service-secret", "https://app.example",
		WithClientsList(clientSvc),
		WithTransactions(txnSvc, nil),
		WithFiles(fileSvc),
		WithScheduling(resources, bookings, nil, catalogSvc))
	return &homeExtrasEnv{
		db: db, auth: auth, owner: owner, ownerActor: ownerActor, secret: session.Secret,
		eng: eng, clients: clientSvc, txns: txnSvc, files: fileSvc,
		resources: resources, bookings: bookings, catalog: catalogSvc,
		handler: handler, workspaceID: owner.WorkspaceID,
	}
}

func (e *homeExtrasEnv) path(workspaceID identity.WorkspaceID) string {
	return prefix + "/workspaces/" + strconv.FormatInt(int64(workspaceID), 10) + "/home/extras"
}

func (e *homeExtrasEnv) requestPath(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	e.handler.ServeHTTP(response, request)
	return response
}

func (e *homeExtrasEnv) get(secret string) *httptest.ResponseRecorder {
	return e.requestPath(e.path(e.workspaceID), secret)
}

func (e *homeExtrasEnv) getWorkspace(workspaceID identity.WorkspaceID, secret string) *httptest.ResponseRecorder {
	return e.requestPath(e.path(workspaceID), secret)
}

func decodeHomeExtras(t *testing.T, response *httptest.ResponseRecorder) homeExtrasBody {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("extras status = %d: %s", response.Code, response.Body.String())
	}
	var body homeExtrasBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func assertHomeExtrasInt(t *testing.T, name string, got, want *int) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func (e *homeExtrasEnv) setCurrencies(t *testing.T, currencies []currency.Currency) {
	t.Helper()
	if err := currency.NewService(e.db, e.auth).SetCurrencies(context.Background(), e.ownerActor, e.workspaceID, currencies); err != nil {
		t.Fatal(err)
	}
}

func (e *homeExtrasEnv) seedClientsAndEngagements(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	stage, err := e.eng.CreateStage(ctx, e.ownerActor, e.workspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Acme", "Beta"} {
		client, err := e.clients.Create(ctx, e.ownerActor, e.workspaceID, clients.Input{DisplayName: name}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.eng.Create(ctx, e.ownerActor, e.workspaceID, engagement.Input{Name: name + " Retainer", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *homeExtrasEnv) seedFiles(t *testing.T, count int) {
	t.Helper()
	for index := range count {
		if _, err := e.files.Upload(context.Background(), e.ownerActor, e.workspaceID, "file-"+strconv.Itoa(index)+".txt", strings.NewReader("hello"), identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *homeExtrasEnv) seedBooking(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	resource, err := e.resources.Create(ctx, e.ownerActor, e.workspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.resources.SetTimeZone(ctx, e.ownerActor, e.workspaceID, "UTC"); err != nil {
		t.Fatal(err)
	}
	catalogActor, err := e.auth.Authorize(ctx, e.owner.UserID, e.workspaceID, "catalog_entries:create")
	if err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := e.catalog.Create(ctx, catalogActor, e.workspaceID, "Consult", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'booked')`,
		e.workspaceID, resource.ID, entry.ID, "2099-01-01T10:00:00.000000000Z", "2099-01-01T11:00:00.000000000Z"); err != nil {
		t.Fatal(err)
	}
}

func (e *homeExtrasEnv) createTransaction(t *testing.T, description, direction, code string, amount int64, occurredOn string) {
	t.Helper()
	if _, err := e.txns.Create(context.Background(), e.ownerActor, e.workspaceID, transactions.Input{
		Description: description, Direction: direction, AmountMinor: amount, Currency: code, PaymentMethod: "cash", OccurredOn: occurredOn,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceHomeExtrasEmptyAndAuth(t *testing.T) {
	env := newHomeExtrasEnv(t)
	ctx := context.Background()

	if response := env.get(""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := env.get("not-a-session"); response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid session status = %d, want 401", response.Code)
	}
	if response := env.requestPath(prefix+"/workspaces/not-a-number/home/extras", env.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}
	if response := env.getWorkspace(env.workspaceID+999, env.secret); response.Code != http.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403", response.Code)
	}
	forbiddenID := insertHomeRoleMember(t, env.db, env.workspaceID, "no-read@example.com", "home-extras-no-read", nil)
	forbiddenSession, err := env.auth.CreateSession(ctx, forbiddenID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := env.get(forbiddenSession.Secret); response.Code != http.StatusForbidden {
		t.Fatalf("member without workspace:read status = %d, want 403", response.Code)
	}

	response := env.get(env.secret)
	body := decodeHomeExtras(t, response)
	assertHomeExtrasInt(t, "clientCount", body.ClientCount, new(0))
	assertHomeExtrasInt(t, "engagementCount", body.EngagementCount, new(0))
	assertHomeExtrasInt(t, "fileCount", body.FileCount, new(0))
	if body.MoneyMonth != nil || body.NextBooking != nil {
		t.Fatalf("empty extras = %+v", body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"clientCount", "engagementCount", "fileCount", "moneyMonth", "nextBooking"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("empty extras missing %q: %s", key, response.Body.String())
		}
	}
	if string(raw["moneyMonth"]) != "null" || string(raw["nextBooking"]) != "null" {
		t.Fatalf("empty extras null sections = %s", response.Body.String())
	}

	// Without optional services composed the sections stay unavailable (null).
	handler := NewWithEngagement(env.auth, env.eng, "service-secret", "https://app.example")
	env.handler = handler
	body = decodeHomeExtras(t, env.get(env.secret))
	assertHomeExtrasInt(t, "unavailable clientCount", body.ClientCount, nil)
	assertHomeExtrasInt(t, "unavailable engagementCount", body.EngagementCount, new(0))
	assertHomeExtrasInt(t, "unavailable fileCount", body.FileCount, nil)
	if body.MoneyMonth != nil || body.NextBooking != nil {
		t.Fatalf("unavailable extras = %+v", body)
	}
}

func TestWorkspaceHomeExtrasPopulatedMultiCurrencyAndBooking(t *testing.T) {
	env := newHomeExtrasEnv(t)
	env.setCurrencies(t, []currency.Currency{
		{Code: "USD", Decimals: 2, Default: true},
		{Code: "EUR", Decimals: 2},
		{Code: "GBP", Decimals: 2},
	})
	env.seedClientsAndEngagements(t)
	env.seedFiles(t, 2)
	env.seedBooking(t)
	today := time.Now().UTC().Format("2006-01-02")

	env.createTransaction(t, "EUR sale", "in", "EUR", 500, today)
	env.createTransaction(t, "EUR cost", "out", "EUR", 100, today)
	body := decodeHomeExtras(t, env.get(env.secret))
	assertHomeExtrasInt(t, "clientCount", body.ClientCount, new(2))
	assertHomeExtrasInt(t, "engagementCount", body.EngagementCount, new(2))
	assertHomeExtrasInt(t, "fileCount", body.FileCount, new(2))
	if body.MoneyMonth == nil || body.MoneyMonth.Currency != "EUR" || body.MoneyMonth.NetMinor != 400 || body.MoneyMonth.Decimals == nil || *body.MoneyMonth.Decimals != 2 {
		t.Fatalf("single non-default currency moneyMonth = %+v", body.MoneyMonth)
	}
	if body.NextBooking == nil || body.NextBooking.ID == "" || body.NextBooking.Title != "Consult" || body.NextBooking.StartInput != "2099-01-01T10:00" ||
		body.NextBooking.EndLabel != "11:00" || body.NextBooking.ResourceName != "Room" {
		t.Fatalf("nextBooking = %+v", body.NextBooking)
	}

	env.createTransaction(t, "GBP sale", "in", "GBP", 100, today)
	body = decodeHomeExtras(t, env.get(env.secret))
	if body.MoneyMonth != nil {
		t.Fatalf("multi-currency without default currency row moneyMonth = %+v, want null", body.MoneyMonth)
	}

	env.createTransaction(t, "USD sale", "in", "USD", 1000, today)
	env.createTransaction(t, "USD cost", "out", "USD", 250, today)
	body = decodeHomeExtras(t, env.get(env.secret))
	if body.MoneyMonth == nil || body.MoneyMonth.Currency != "USD" || body.MoneyMonth.NetMinor != 750 || body.MoneyMonth.Decimals == nil || *body.MoneyMonth.Decimals != 2 {
		t.Fatalf("multi-currency default moneyMonth = %+v", body.MoneyMonth)
	}
}

func TestWorkspaceHomeExtrasPartialPermissions(t *testing.T) {
	env := newHomeExtrasEnv(t)
	env.setCurrencies(t, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}})
	env.seedClientsAndEngagements(t)
	env.seedFiles(t, 2)
	env.seedBooking(t)
	env.createTransaction(t, "USD sale", "in", "USD", 1000, time.Now().UTC().Format("2006-01-02"))
	env.createTransaction(t, "USD cost", "out", "USD", 250, time.Now().UTC().Format("2006-01-02"))

	type expectation struct {
		name        string
		roleID      string
		permissions []identity.Permission
		client      *int
		engagement  *int
		file        *int
		money       *int64
		booking     bool
	}
	cases := []expectation{
		{"clients", "home-extras-clients", []identity.Permission{identity.WorkspaceRead, "clients:read"}, new(2), nil, nil, nil, false},
		{"engagements", "home-extras-engagements", []identity.Permission{identity.WorkspaceRead, "clients:read", "engagements:read", "engagement_stages:read"}, new(2), new(2), nil, nil, false},
		{"files", "home-extras-files", []identity.Permission{identity.WorkspaceRead, "files:read"}, nil, nil, new(2), nil, false},
		{"money", "home-extras-money", []identity.Permission{identity.WorkspaceRead, "transactions:read", "currencies:read"}, nil, nil, nil, new(int64(750)), false},
		{"booking", "home-extras-booking", []identity.Permission{identity.WorkspaceRead, "bookings:read", "scheduling_resources:read", "catalog_entries:read"}, nil, nil, nil, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			grants := make([]identity.RoleGrant, 0, len(tc.permissions))
			for _, permission := range tc.permissions {
				grants = append(grants, identity.RoleGrant{Permission: permission})
			}
			userID := insertHomeRoleMember(t, env.db, env.workspaceID, tc.name+"@example.com", tc.roleID, grants)
			session, err := env.auth.CreateSession(context.Background(), userID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			body := decodeHomeExtras(t, env.get(session.Secret))
			assertHomeExtrasInt(t, "clientCount", body.ClientCount, tc.client)
			assertHomeExtrasInt(t, "engagementCount", body.EngagementCount, tc.engagement)
			assertHomeExtrasInt(t, "fileCount", body.FileCount, tc.file)
			assertHomeExtrasInt64(t, "moneyMonth", body.MoneyMonthNet(), tc.money)
			if (body.NextBooking != nil) != tc.booking {
				t.Fatalf("nextBooking present = %t, want %t", body.NextBooking != nil, tc.booking)
			}
		})
	}
}

type homeExtrasMoneyStub struct {
	*transactions.Service
	rows []transactions.SummaryRow
}

func (s *homeExtrasMoneyStub) Summary(context.Context, identity.Principal, identity.WorkspaceID, transactions.ListFilter) ([]transactions.SummaryRow, error) {
	return s.rows, nil
}

func (s *homeExtrasMoneyStub) ListSetup(context.Context, identity.Principal, identity.WorkspaceID, transactions.ListSetupRequest) (transactions.ListSetup, error) {
	return transactions.ListSetup{}, identity.ErrForbidden
}

func TestWorkspaceHomeExtrasMoneyMonthCurrenciesDenied(t *testing.T) {
	env := newHomeExtrasEnv(t)
	stub := &homeExtrasMoneyStub{Service: env.txns, rows: []transactions.SummaryRow{
		{Currency: "EUR", Direction: "in", AmountMinor: 500},
		{Currency: "EUR", Direction: "out", AmountMinor: 100},
	}}
	env.handler = NewWithEngagement(env.auth, env.eng, "service-secret", "https://app.example", WithTransactions(stub, nil))
	body := decodeHomeExtras(t, env.get(env.secret))
	if body.MoneyMonth == nil || body.MoneyMonth.Currency != "EUR" || body.MoneyMonth.NetMinor != 400 || body.MoneyMonth.Decimals != nil {
		t.Fatalf("currencies denied moneyMonth = %+v", body.MoneyMonth)
	}
	stub.rows = append(stub.rows, transactions.SummaryRow{Currency: "USD", Direction: "in", AmountMinor: 1000})
	body = decodeHomeExtras(t, env.get(env.secret))
	if body.MoneyMonth != nil {
		t.Fatalf("currencies denied multi-currency moneyMonth = %+v, want null", body.MoneyMonth)
	}
}

func assertHomeExtrasInt64(t *testing.T, name string, got, want *int64) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func (b homeExtrasBody) MoneyMonthNet() *int64 {
	if b.MoneyMonth == nil {
		return nil
	}
	value := b.MoneyMonth.NetMinor
	return &value
}
