package currency

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func currencyUseCaseFixture(t *testing.T) (*identity.Service, identity.Principal, identity.WorkspaceID, *usecases.Kernel) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "currency-usecase@example.com", Password: "long-enough-password", WorkspaceName: "Currency Money"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := NewService(db, auth).AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return auth, actor, owner.WorkspaceID, kernel
}

func TestCurrencySettingsUseCases(t *testing.T) {
	_, actor, workspace, kernel := currencyUseCaseFixture(t)
	ctx := context.Background()
	execute := func(id, input string) (usecases.Response, error) {
		return kernel.Execute(ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor, WorkspaceID: workspace, Input: []byte(input),
		})
	}
	get, err := execute("currency_settings_get_v1", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	view, ok := get.Data.(currencySettingsView)
	if !ok || !view.CanRead || !view.CanWrite || len(view.Currencies) != 1 || view.Currencies[0].Code != "USD" || len(view.Available) == 0 {
		t.Fatalf("initial currency settings = %#v", get.Data)
	}
	if view.Currencies[0].Legacy || view.Currencies[0].LegacyDefault {
		t.Fatalf("implicit USD marked legacy: %#v", view.Currencies[0])
	}

	firstSave := `{"revision":0,"current":[{"code":"USD","decimals":2,"default":true}],"defaultCode":"USD"}`
	proposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "currency_settings_save_v1", Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor: actor, WorkspaceID: workspace, Input: []byte(firstSave),
	})
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := proposal.(workspacetools.Proposal); !ok || typed.PreconditionHash == "" || typed.TargetType != "currency_settings" {
		t.Fatalf("currency save proposal = %#v", proposal)
	}
	saved, err := execute("currency_settings_save_v1", firstSave)
	if err != nil {
		t.Fatal(err)
	}
	view, ok = saved.Data.(currencySettingsView)
	if !ok || view.Revision == 0 || len(view.Currencies) != 1 || view.Currencies[0].Code != "USD" || !view.Currencies[0].Default {
		t.Fatalf("saved currency settings = %#v", saved.Data)
	}

	addEUR := `{"revision":` + strconv.FormatInt(view.Revision, 10) + `,"current":[{"code":"USD","decimals":2,"default":true}],"defaultCode":"__new","newCode":"EUR"}`
	added, err := execute("currency_settings_save_v1", addEUR)
	if err != nil {
		t.Fatal(err)
	}
	view, ok = added.Data.(currencySettingsView)
	if !ok || len(view.Currencies) != 2 {
		t.Fatalf("added currency settings = %#v", added.Data)
	}
	currencies := map[string]bool{}
	for _, row := range view.Currencies {
		currencies[row.Code] = row.Default
	}
	if defaultEUR, found := currencies["EUR"]; !found || !defaultEUR || currencies["USD"] {
		t.Fatalf("currencies after add = %#v", view.Currencies)
	}

	if _, err := execute("currency_settings_save_v1", firstSave); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale currency save err = %v", err)
	}
	invalid := `{"revision":` + strconv.FormatInt(view.Revision, 10) + `,"current":[{"code":"EUR","decimals":2,"default":true},{"code":"USD","decimals":2,"default":false}],"defaultCode":"ZZZ"}`
	if _, err := execute("currency_settings_save_v1", invalid); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid currency save err = %v", err)
	}
}
