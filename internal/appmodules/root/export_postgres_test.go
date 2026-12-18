package root

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPostgresComposedExportRestrictedOwnerRecovery(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	var databaseName string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	databaseURL, err := url.Parse(os.Getenv("POSTGRES_TEST_URL"))
	if err != nil {
		t.Fatal(err)
	}
	databaseURL.Path = "/" + databaseName
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.Postgres
	cfg.Database.URL = databaseURL.String()
	cfg.WorkspaceMode = config.WorkspaceModeMulti
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })

	audit := identity.AuditContext{}
	bootstrap, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "export-owner@example.com", Password: matrixPassword, WorkspaceName: "Export workspace",
	}, audit)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := app.Identity.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	workspace := bootstrap.WorkspaceID
	if _, err := clients.NewService(app.DB, config.Postgres, app.Identity, cfg.ClientFieldsMaxPerWorkspace).Create(ctx, owner, workspace, clients.Input{DisplayName: "Unrelated private client"}, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := transactions.NewService(app.DB, app.Identity).Create(ctx, owner, workspace, transactions.Input{
		Description: "Recoverable receipt", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01",
	}); err != nil {
		t.Fatal(err)
	}
	full, err := app.Identity.CreateAPIToken(ctx, owner, "recovery", []identity.Permission{
		"exports:create", "transactions:read", "payment_methods:read", "currencies:read", "members:read",
	}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	missingReference, err := app.Identity.CreateAPIToken(ctx, owner, "missing payment methods", []identity.Permission{
		"exports:create", "transactions:read", "currencies:read", "members:read",
	}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	managerID, err := app.Identity.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Manager"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := app.Identity.Authorize(ctx, bootstrap.UserID, managerID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES ($1, $2, $3, $4)`, workspace, managerID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	app.Identity.SetWorkspaceMode(config.WorkspaceModeSingle)
	if err := app.Identity.SetManagedFeatureRestriction(ctx, manager, workspace, "transactions", true, audit); err != nil {
		t.Fatal(err)
	}

	base := restBase(matrixWorkspace{id: workspace})
	actor := matrixActor{token: full.Secret}
	if response := serveMatrixREST(app.Handler, actor, matrixRequest{method: http.MethodGet, path: base + "/transactions/entries"}); response.Code != http.StatusForbidden {
		t.Fatalf("restricted transaction list = %d %s", response.Code, response.Body.String())
	}
	response := serveMatrixREST(app.Handler, actor, matrixRequest{method: http.MethodGet, path: base + "/export"})
	if response.Code != http.StatusOK {
		t.Fatalf("recovery export = %d %s", response.Code, response.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body["transactions"]), "Recoverable receipt") || !strings.Contains(string(body["transactionPaymentMethods"]), "cash") {
		t.Fatalf("recovery export lacks transaction or payment method: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "Unrelated private client") {
		t.Fatalf("export exposed inaccessible client: %s", response.Body.String())
	}
	if _, ok := body["catalogEntries"]; ok {
		t.Fatalf("export included inaccessible catalog: %s", response.Body.String())
	}
	response = serveMatrixREST(app.Handler, matrixActor{token: missingReference.Secret}, matrixRequest{method: http.MethodGet, path: base + "/export"})
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Recoverable receipt") {
		t.Fatalf("export with inaccessible required payment method = %d %s", response.Code, response.Body.String())
	}
}
